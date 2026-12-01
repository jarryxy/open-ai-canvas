package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"yingce/backend/internal/authoring"
	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"
)

type ExternalDramaCreateRequest struct {
	OperationID string             `json:"operationId"`
	Input       CreateDramaRequest `json:"input"`
}
type ExternalDramaCommandRequest struct {
	OperationID  string          `json:"operationId"`
	Kind         string          `json:"kind"`
	ID           string          `json:"id,omitempty"`
	ExpectedHash string          `json:"expectedHash,omitempty"`
	Input        json.RawMessage `json:"input,omitempty"`
}
type ExternalDramaObject struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
	Hash string `json:"hash"`
	Data any    `json:"data"`
}
type ExternalDramaReceipt struct {
	OperationID string               `json:"operationId"`
	DramaID     string               `json:"dramaId"`
	ProjectID   string               `json:"projectId"`
	Status      string               `json:"status"`
	Object      *ExternalDramaObject `json:"object,omitempty"`
}

func (s *Service) externalDramaAccess(ctx context.Context, p *ExternalPrincipal, scope string) error {
	if err := s.ExternalAuthorize(ctx, p, scope, ""); err != nil {
		return err
	}
	return s.RequireFeature(FeatureShortDrama)
}
func (s *Service) ExternalDramaList(ctx context.Context, p *ExternalPrincipal, req DramaListRequest) (map[string]any, error) {
	if err := s.externalDramaAccess(ctx, p, "drama.read"); err != nil {
		return nil, err
	}
	if req.Page < 1 {
		req.Page = 1
	}
	req.PageSize = externalLimit(req.PageSize)
	return s.ListDramas(p.UserID, req)
}
func (s *Service) ExternalDramaShow(ctx context.Context, p *ExternalPrincipal, id string) (DramaSummary, error) {
	if err := s.externalDramaAccess(ctx, p, "drama.read"); err != nil {
		return DramaSummary{}, err
	}
	return s.DramaSummary(p.UserID, id)
}
func externalDramaObject(kind, id string, data any) ExternalDramaObject {
	return ExternalDramaObject{Kind: kind, ID: id, Hash: authoring.Hash(data), Data: data}
}
func (s *Service) ExternalDramaObjects(ctx context.Context, p *ExternalPrincipal, id, kind, episodeID, after string, limit int) (ExternalPage[ExternalDramaObject], error) {
	result := ExternalPage[ExternalDramaObject]{Items: []ExternalDramaObject{}}
	if err := s.externalDramaAccess(ctx, p, "drama.read"); err != nil {
		return result, err
	}
	if _, _, err := s.dramaForUser(p.UserID, id); err != nil {
		return result, err
	}
	all := []ExternalDramaObject{}
	switch kind {
	case "cast":
		rows, err := s.repo.DramaCasts(id)
		if err != nil {
			return result, err
		}
		for _, row := range rows {
			all = append(all, externalDramaObject(kind, row.ID, row))
		}
	case "episode":
		rows, err := s.repo.DramaEpisodes(id)
		if err != nil {
			return result, err
		}
		for _, row := range rows {
			all = append(all, externalDramaObject(kind, row.ID, row))
		}
	case "chapter":
		rows, err := s.repo.ProjectUnits(id)
		if err != nil {
			return result, err
		}
		for _, row := range rows {
			if row.Kind == model.ProjectUnitKindChapter {
				all = append(all, externalDramaObject(kind, row.ID, row))
			}
		}
	case "shot":
		if _, err := s.repo.DramaEpisode(id, episodeID); err != nil {
			return result, externalNotFound(err)
		}
		rows, err := s.repo.DramaShots(episodeID)
		if err != nil {
			return result, err
		}
		for _, row := range rows {
			all = append(all, externalDramaObject(kind, row.ID, row))
		}
	default:
		return result, BadAuthRequest("kind 必须为 chapter、episode、cast 或 shot")
	}
	sort.Slice(all, func(i, j int) bool { return all[i].ID < all[j].ID })
	limit = externalLimit(limit)
	for _, row := range all {
		if row.ID <= after {
			continue
		}
		if len(result.Items) == limit {
			result.NextCursor = result.Items[len(result.Items)-1].ID
			break
		}
		result.Items = append(result.Items, row)
	}
	return result, nil
}
func externalDramaLogicalModels(models DramaModels) error {
	for _, m := range []DramaModelChoice{models.Text, models.Image, models.Video, models.BibleText, models.ScriptText, models.PromptText, models.CharacterImage, models.PropImage, models.SceneImage} {
		if m.ChannelID != "" || m.ModelKey != "" {
			return BadAuthRequest("外部客户端只接受托管逻辑模型")
		}
	}
	return nil
}
func (s *Service) externalDramaMutation(ctx context.Context, p *ExternalPrincipal, id, operationID, kind string, input any, fn func(*repository.Repository) (*ExternalDramaObject, string, error)) (ExternalDramaReceipt, error) {
	var result ExternalDramaReceipt
	if err := s.externalDramaAccess(ctx, p, "drama.write"); err != nil {
		return result, err
	}
	if err := authoring.ValidateOperationID(operationID); err != nil {
		return result, err
	}
	requestHash := authoring.Hash(map[string]any{"dramaId": id, "kind": kind, "input": input})
	err := s.repo.WithContext(ctx).Transaction(func(tx *repository.Repository) error {
		if err := s.ExternalAuthorizeRepository(ctx, tx, p, "drama.write", ""); err != nil {
			return err
		}
		op := model.AuthoringOperation{UserID: p.UserID, ID: operationID, GrantID: p.GrantID, ClientID: p.ClientID, Kind: "drama." + kind, RequestHash: requestHash, Status: "accepted"}
		created, err := tx.TryCreateAuthoringOperation(&op)
		if err != nil {
			return err
		}
		if !created {
			return replayExternalOperation(tx, p.UserID, operationID, requestHash, &result)
		}
		if id != "" {
			if err = tx.LockDramaCastImportTarget(p.UserID, id); err != nil {
				return externalNotFound(err)
			}
		}
		object, dramaID, err := fn(tx)
		if err != nil {
			return err
		}
		result = ExternalDramaReceipt{OperationID: operationID, DramaID: dramaID, ProjectID: dramaID, Status: "completed", Object: object}
		return finishExternalOperation(tx, &op, result)
	})
	return result, err
}
func (s *Service) ExternalCreateDrama(ctx context.Context, p *ExternalPrincipal, req ExternalDramaCreateRequest) (ExternalDramaReceipt, error) {
	if req.Input.Start {
		return ExternalDramaReceipt{}, BadAuthRequest("建档只保存草稿；请在制作台审核预算后开始制作")
	}
	if err := externalDramaLogicalModels(req.Input.Settings.Models); err != nil {
		return ExternalDramaReceipt{}, err
	}
	if err := s.externalDramaAccess(ctx, p, "drama.write"); err != nil {
		return ExternalDramaReceipt{}, err
	}
	if err := authoring.ValidateOperationID(req.OperationID); err != nil {
		return ExternalDramaReceipt{}, err
	}
	requestHash := authoring.Hash(map[string]any{"dramaId": "", "kind": "create", "input": req.Input})
	if _, err := s.repo.WithContext(ctx).AuthoringOperation(p.UserID, req.OperationID); err == nil {
		var result ExternalDramaReceipt
		err = replayExternalOperation(s.repo.WithContext(ctx), p.UserID, req.OperationID, requestHash, &result)
		return result, err
	}
	creation, err := s.prepareDramaCreation(p.UserID, newID(), req.Input)
	if err != nil {
		return ExternalDramaReceipt{}, err
	}
	return s.externalDramaMutation(ctx, p, "", req.OperationID, "create", req.Input, func(tx *repository.Repository) (*ExternalDramaObject, string, error) {
		if err = tx.CreateDramaProject(&creation.project, creation.chapters, &creation.production, creation.episodes...); err != nil {
			if errors.Is(err, repository.ErrProjectNameConflict) {
				return nil, "", dramaNameConflict()
			}
			return nil, "", err
		}
		return nil, creation.project.ID, nil
	})
}
func decodeExternalDramaInput(raw json.RawMessage, out any) error {
	if len(raw) == 0 {
		raw = json.RawMessage(`{}`)
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(out); err != nil {
		return BadAuthRequest("短剧命令参数无效")
	}
	if err := d.Decode(&struct{}{}); err != io.EOF {
		return BadAuthRequest("短剧命令参数无效")
	}
	return nil
}
func (s *Service) ExternalDramaCommand(ctx context.Context, p *ExternalPrincipal, id string, req ExternalDramaCommandRequest) (ExternalDramaReceipt, error) {
	return s.externalDramaMutation(ctx, p, id, req.OperationID, req.Kind, req, func(tx *repository.Repository) (*ExternalDramaObject, string, error) {
		production, err := tx.LockExternalDramaProduction(id)
		if err != nil {
			return nil, "", externalNotFound(err)
		}
		if req.Kind == "pause" {
			if production.Status == model.DramaStatusRunning {
				if err = tx.UpdateDramaProduction(id, map[string]any{"status": model.DramaStatusPaused}); err != nil {
					return nil, "", err
				}
			}
			return nil, id, nil
		}
		if production.Status != model.DramaStatusDraft && production.Status != model.DramaStatusPaused {
			return nil, "", &AppError{Status: 409, Code: 409, Reason: "drama_edit_requires_pause", Message: "请先暂停作品，再修改草稿"}
		}
		active, err := tx.ExternalDramaActiveJobs(id)
		if err != nil {
			return nil, "", err
		}
		if active != 0 {
			return nil, "", &AppError{Status: 409, Code: 409, Reason: "drama_jobs_active", Message: "作品仍有生成作业，请等待完成或取消后再修改"}
		}
		kind := strings.TrimSuffix(req.Kind, ".update")
		if req.Kind != "cast.create" {
			if kind != "cast" && kind != "chapter" && kind != "episode" {
				return nil, "", BadAuthRequest("不支持的短剧草稿命令")
			}
			if req.ID == "" || req.ExpectedHash == "" {
				return nil, "", BadAuthRequest("更新需要 id 和 expectedHash")
			}
			before, err := tx.LockExternalDramaObject(id, kind, req.ID)
			if err != nil {
				return nil, "", externalNotFound(err)
			}
			if authoring.Hash(before) != req.ExpectedHash {
				return nil, "", &AppError{Status: 409, Code: 409, Reason: "sync_conflict", Message: "远端内容已变化，请重新读取后合并"}
			}
			if episode, ok := before.(model.DramaEpisode); ok && (episode.Approved || episode.MediaReleased) {
				return nil, "", &AppError{Status: 409, Code: 409, Reason: "drama_revision_required", Message: "已批准内容需在制作台创建新修订"}
			}
		}
		// These four existing leaf actions only validate and persist drafts; they
		// neither submit tasks nor reopen completed productions.
		draftService := &Service{repo: tx, dataDir: s.dataDir}
		var data any
		var objectID string
		switch req.Kind {
		case "cast.create":
			var input CreateDramaCastRequest
			if err = decodeExternalDramaInput(req.Input, &input); err == nil {
				var row model.DramaCast
				row, err = draftService.CreateDramaCast(p.UserID, id, input)
				data, objectID = row, row.ID
				kind = "cast"
			}
		case "cast.update":
			var input UpdateDramaCastRequest
			if err = decodeExternalDramaInput(req.Input, &input); err == nil {
				data, err = draftService.UpdateDramaCast(p.UserID, id, req.ID, input)
				objectID = req.ID
			}
		case "episode.update":
			var input UpdateDramaEpisodeRequest
			if err = decodeExternalDramaInput(req.Input, &input); err == nil {
				data, err = draftService.UpdateDramaEpisode(p.UserID, id, req.ID, input)
				objectID = req.ID
			}
		case "chapter.update":
			var input UpdateDramaChapterRequest
			if err = decodeExternalDramaInput(req.Input, &input); err == nil {
				data, err = draftService.UpdateDramaChapter(p.UserID, id, req.ID, input)
				objectID = req.ID
			}
		default:
			err = fmt.Errorf("unreachable external drama command")
		}
		if err != nil {
			return nil, "", err
		}
		object := externalDramaObject(kind, objectID, data)
		return &object, id, nil
	})
}
func (s *Service) ExternalDramaArchive(ctx context.Context, p *ExternalPrincipal, id, format, episodeID string) (*DramaArchive, error) {
	if err := s.externalDramaAccess(ctx, p, "drama.read"); err != nil {
		return nil, err
	}
	if err := s.ExternalAuthorize(ctx, p, "resource.read", ""); err != nil {
		return nil, err
	}
	switch format {
	case "assets":
		ids := []string{}
		if episodeID != "" {
			ids = append(ids, episodeID)
		}
		return s.PrepareDramaAssetPackage(p.UserID, id, DramaAssetPackageRequest{EpisodeIDs: ids, Media: true, Prompts: true})
	case "jianying":
		if episodeID == "" {
			return nil, BadAuthRequest("剪映导出需要 episodeId")
		}
		return s.PrepareDramaJianyingDraft(p.UserID, id, episodeID, DramaJianyingDraftRequest{})
	default:
		return nil, BadAuthRequest("导出格式必须为 assets 或 jianying")
	}
}
