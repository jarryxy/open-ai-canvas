package app

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"
)

type NarrationCanvasAssetInput struct {
	ResourceID string `json:"resourceId"`
	Title      string `json:"title"`
	Category   string `json:"category"`
}

// PrepareNarrationCanvasGeneration shares the production request rules without
// creating a task or charging credits. Continuation preparation may extract a frame.
func (s *Service) PrepareNarrationCanvasGeneration(user, id, kind, target string, revision int64) (any, error) {
	e, err := s.narrationOwnedEpisode(user, id)
	if err != nil {
		return nil, err
	}
	if e.Revision != revision {
		return nil, narrationError(repository.ErrNarrationRevision)
	}
	p, err := s.narrationOwnedProject(user, e.ProjectID)
	if err != nil {
		return nil, err
	}
	state := narrationState(e)
	found := false
	if kind == "image" {
		for i, a := range state.Assets {
			if a.ID == target {
				found = true
				// Preparing a canvas node does not replace a locked production asset.
				state.Assets[i].Locked = false
			}
		}
	}
	if kind == "video" {
		for _, shot := range state.Shots {
			if shot.ID == target {
				found = true
			}
		}
	}
	if !found {
		return nil, BadAuthRequest("精修生成目标不存在")
	}
	choice := narrationChoiceFor(p, &NarrationDetail{NarrationState: state}, kind, target)
	return s.prepareNarrationGeneration(user, p, e, state, NarrationGenerationRequest{Revision: revision, Kind: kind, TargetID: target, UseCurrentPrompt: true, LogicalModelID: choice.LogicalModelID, Provider: choice.Provider, Model: choice.Model, Config: choice.Config})
}

type NarrationCanvasAdoptRequest struct {
	Revision          int64  `json:"revision"`
	ExpectedStateHash string `json:"expectedStateHash"`
	CanvasID          string `json:"canvasId"`
	NodeID            string `json:"nodeId"`
	ResourceID        string `json:"resourceId"`
	Kind              string `json:"kind"`
	TargetID          string `json:"targetId"`
}

func (s *Service) NarrationCanvas(user, id string) (map[string]any, error) {
	p, err := s.narrationOwnedProject(user, id)
	if err != nil {
		return nil, err
	}
	canvasID := p.CanvasID
	if canvasID != "" {
		if _, err = s.repo.CanvasProjectForUser(user, canvasID); err != nil {
			canvasID = ""
		}
	}
	return map[string]any{"canvasId": canvasID}, nil
}

func (s *Service) BindNarrationCanvas(user, id, canvasID string) (map[string]any, error) {
	p, err := s.narrationOwnedProject(user, id)
	if err != nil {
		return nil, err
	}
	canvas, err := s.repo.CanvasProjectForUser(user, canvasID)
	if err != nil {
		return nil, narrationError(err)
	}
	if canvas.ProjectID != "" {
		return nil, BadAuthRequest("请使用文案解说独立精修画布")
	}
	if p.CanvasID != "" && p.CanvasID != canvasID {
		if _, err = s.repo.CanvasProjectForUser(user, p.CanvasID); err == nil {
			return map[string]any{"canvasId": p.CanvasID}, nil
		}
	}
	if err = s.repo.BindNarrationCanvas(user, id, p.CanvasID, canvasID); err != nil {
		return nil, narrationError(err)
	}
	return map[string]any{"canvasId": canvasID}, nil
}

func (s *Service) NarrationCanvasAssets(user, id string, inputs []NarrationCanvasAssetInput) (map[string]any, error) {
	p, err := s.narrationOwnedProject(user, id)
	if err != nil {
		return nil, err
	}
	if len(inputs) == 0 || len(inputs) > 64 {
		return nil, BadAuthRequest("每次登记 1–64 个媒体")
	}
	items := []map[string]string{}
	for _, input := range inputs {
		r, err := s.repo.ResourceForUser(user, input.ResourceID)
		if err != nil {
			return nil, narrationError(err)
		}
		if r.Status != model.ResourceStatusReady || (r.Kind != "image" && r.Kind != "video" && r.Kind != "audio") {
			return nil, BadAuthRequest("画布素材必须是已就绪的图片、视频或音频")
		}
		assetID := "narration-" + r.ID
		now := time.Now()
		title := truncateRunes(strings.TrimSpace(input.Title), 120)
		if title == "" {
			title = p.Name
		}
		fileURL := "/api/resources/" + r.ID + "/file"
		category := model.NormalizeAssetCategory(model.AssetCategory(input.Category), r.Kind)
		data := map[string]any{"storageKey": "resource:" + r.ID, "mimeType": r.MimeType, "bytes": r.Size, "width": r.Width, "height": r.Height}
		cover := fileURL
		if r.Kind == "image" {
			data["dataUrl"] = fileURL
		} else {
			data["url"] = fileURL
			data["durationMs"] = r.DurationMs
			cover = ""
		}
		payload := map[string]any{"id": assetID, "kind": r.Kind, "category": category, "status": model.AssetVersionStatusConfirmed, "title": title, "coverUrl": cover, "tags": []string{}, "source": "文案解说", "createdAt": now.UTC().Format(time.RFC3339Nano), "updatedAt": now.UTC().Format(time.RFC3339Nano), "data": data, "metadata": map[string]any{"source": "narration", "narrationProjectId": p.ID, "resourceKey": "resource:" + r.ID}}
		asset := &model.Asset{ID: assetID, UserID: user, Kind: r.Kind, Category: category, Status: model.AssetVersionStatusConfirmed, Title: title, PayloadJSON: narrationJSON(payload), CreatedAt: now, UpdatedAt: now}
		matched := false
		for attempt := 0; attempt < 5; attempt++ {
			payload["id"] = asset.ID
			asset.PayloadJSON = narrationJSON(payload)
			stored, createErr := s.repo.CreateNarrationCanvasAsset(asset)
			if createErr != nil {
				return nil, createErr
			}
			var saved struct {
				Data struct {
					StorageKey string `json:"storageKey"`
				} `json:"data"`
			}
			if json.Unmarshal([]byte(stored.PayloadJSON), &saved) == nil && stored.Kind == r.Kind && saved.Data.StorageKey == "resource:"+r.ID {
				items = append(items, map[string]string{"resourceId": r.ID, "assetId": stored.ID})
				matched = true
				break
			}
			// A deterministic alternative preserves the user's replaced library item
			// and can be reused by later projections of the original resource.
			sum := sha256.Sum256([]byte(stored.ID + stored.PayloadJSON))
			asset.ID = assetID + "-" + fmt.Sprintf("%x", sum[:6])
		}
		if !matched {
			return nil, BadAuthRequest("素材正在变化，请刷新后重新投送")
		}
	}
	return map[string]any{"assets": items}, nil
}

func (s *Service) AdoptNarrationCanvas(user, id string, req NarrationCanvasAdoptRequest) (*NarrationDetail, error) {
	e, err := s.narrationOwnedEpisode(user, id)
	if err != nil {
		return nil, err
	}
	if req.Revision != e.Revision {
		return nil, narrationError(repository.ErrNarrationRevision)
	}
	if req.ExpectedStateHash == "" {
		return nil, BadAuthRequest("请先读取当前集的素材版本")
	}
	p, err := s.narrationOwnedProject(user, e.ProjectID)
	if err != nil {
		return nil, err
	}
	if req.CanvasID == "" || p.CanvasID != req.CanvasID {
		return nil, BadAuthRequest("画布不属于当前文案解说作品")
	}
	canvas, err := s.repo.CanvasProjectForUser(user, req.CanvasID)
	if err != nil {
		return nil, narrationError(err)
	}
	var payload struct {
		Nodes []struct {
			ID       string `json:"id"`
			Metadata struct {
				StorageKey string `json:"storageKey"`
				Locked     bool   `json:"locked"`
				Status     string `json:"status"`
				FileUpload string `json:"fileUpload"`
			} `json:"metadata"`
		} `json:"nodes"`
	}
	if err = json.Unmarshal([]byte(canvas.PayloadJSON), &payload); err != nil {
		return nil, err
	}
	found := false
	for _, node := range payload.Nodes {
		if node.ID == req.NodeID && node.Metadata.StorageKey == "resource:"+req.ResourceID {
			if node.Metadata.Locked || node.Metadata.Status == "loading" || node.Metadata.FileUpload == "uploading" {
				return nil, BadAuthRequest("节点已锁定或正在生成、上传，暂不能采用")
			}
			found = true
			break
		}
	}
	if !found {
		return nil, BadAuthRequest("请先保存画布，采用的媒体必须与所选节点当前资源一致")
	}
	r, err := s.repo.ResourceForUser(user, req.ResourceID)
	if err != nil {
		return nil, narrationError(err)
	}
	if r.Status != model.ResourceStatusReady {
		return nil, BadAuthRequest("素材尚未就绪")
	}
	state := narrationState(e)
	if state.NeedsReview {
		return nil, BadAuthRequest("请先按最新 SRT 重新规划分镜")
	}
	patch := NarrationPatch{Revision: req.Revision, ExpectedStateHash: req.ExpectedStateHash}
	found = false
	switch req.Kind {
	case "asset":
		if r.Kind != "image" {
			return nil, BadAuthRequest("资产需要图片素材")
		}
		for i := range state.Assets {
			if state.Assets[i].ID == req.TargetID {
				state.Assets[i].ResourceID = r.ID
				state.Assets[i].Locked = true
				found = true
			}
		}
		patch.Assets = &state.Assets
		patch.AssetSource = "画布采用"
	case "shot":
		if r.Kind != "video" {
			return nil, BadAuthRequest("镜头需要视频素材")
		}
		for i := range state.Shots {
			if state.Shots[i].ID == req.TargetID {
				shot := &state.Shots[i]
				if r.DurationMs <= 0 || r.DurationMs < shot.EndMs-shot.StartMs {
					return nil, BadAuthRequest("视频时长不足以覆盖该镜头，请先补全视频")
				}
				shot.ResourceID = r.ID
				shot.AssetsStale = false
				shot.SourceInMs = 0
				found = true
			}
		}
		if trims, ok := state.Cut["trims"].(map[string]any); ok {
			delete(trims, req.TargetID)
		}
		patch.Shots = &state.Shots
		patch.Cut = &state.Cut
	default:
		return nil, BadAuthRequest("采用目标无效")
	}
	if !found {
		return nil, BadAuthRequest("采用目标已变化，请刷新后重试")
	}
	patch.VideoSource = "canvas"
	return s.PatchNarrationEpisode(user, id, patch)
}
