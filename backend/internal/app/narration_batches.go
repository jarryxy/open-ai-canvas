package app

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"gorm.io/gorm"
	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
	"yingce/backend/internal/production"
	"yingce/backend/internal/repository"
)

type NarrationBatchRequest struct {
	IDs         []string                              `json:"ids"`
	Mode        string                                `json:"mode"`
	Concurrency int                                   `json:"concurrency"`
	Models      map[string]model.NarrationModelChoice `json:"models"`
	RequestKey  string                                `json:"requestKey"`
	PreviewHash string                                `json:"previewHash"`
}
type NarrationBatchControl struct {
	IDs       []string `json:"ids"`
	KeepLooks bool     `json:"keepLooks"`
	All       bool     `json:"all"`
}
type narrationImagePlan struct {
	Count   int            `json:"count"`
	Added   []string       `json:"added"`
	Skipped map[string]int `json:"skipped"`
	Hash    string         `json:"hash"`
	Amount  int64          `json:"amount"`
	Known   bool           `json:"known"`
}

func imageSkip(a NarrationAssetView, mode string) string {
	switch {
	case a.ID == "":
		return "资产不存在"
	case a.Locked:
		return "已锁定"
	case a.Status == "busy" || a.Status == "pending":
		return "生成或保存中"
	case a.WriteFailed && mode != "regenerate":
		return "回写失败，请重试保存"
	case mode == "missing" && a.ResourceID != "":
		return "已有参考图"
	case mode == "failed" && a.Status != "failed":
		return "没有生成失败"
	case strings.TrimSpace(a.Description) == "":
		return "缺少外观描述"
	}
	return ""
}

func (s *Service) batchConflicts(user, project string) (func(NarrationAssetView) bool, error) {
	rows, err := s.repo.NarrationImageConflicts(user, project)
	if err != nil {
		return nil, err
	}
	blocked, planning, references := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, r := range rows {
		if r.Kind == "plan" {
			planning[r.EpisodeID] = true
			continue
		}
		if r.TargetID == "" {
			blocked[r.EpisodeID] = true
			continue
		}
		var state struct {
			Shots []narration.Shot `json:"shots"`
		}
		if err := json.Unmarshal([]byte(r.StateJSON), &state); err != nil {
			return nil, err
		}
		found := false
		for _, shot := range state.Shots {
			if shot.ID == r.TargetID {
				found = true
				for _, id := range narration.ShotAssetIDs(shot) {
					references[id] = true
				}
				break
			}
		}
		if !found {
			blocked[r.EpisodeID] = true
		}
	}
	return func(a NarrationAssetView) bool {
		return blocked[a.EpisodeID] || references[a.ID] || (planning[a.EpisodeID] && a.Kind != "character")
	}, nil
}

func (s *Service) PlanNarrationBatch(user, id string, req NarrationBatchRequest, preview bool) (any, error) {
	p, err := s.repo.NarrationGenerationProject(user, id)
	if err != nil {
		return nil, narrationError(err)
	}
	normalizeNarrationProject(p)
	if len(req.IDs) == 0 || len(req.IDs) > 500 || req.Concurrency < 1 || req.Concurrency > 4 || (req.Mode != "missing" && req.Mode != "failed" && req.Mode != "regenerate") {
		return nil, BadAuthRequest("请选择 1–500 个资产、生成方式和 1–4 的并发数")
	}
	digest := narrationDigest(req)
	if !preview {
		if strings.TrimSpace(req.RequestKey) == "" || len(req.RequestKey) > 80 {
			return nil, BadAuthRequest("缺少有效请求标识")
		}
		prior, err := s.repo.NarrationBatch(id, "", req.RequestKey, false)
		if err != nil {
			return nil, err
		}
		if prior != nil {
			if prior.RequestHash != digest {
				return nil, narrationError(repository.ErrNarrationRevision)
			}
			return s.NarrationImageBatch(user, id, prior.ID)
		}
	}
	for key := range req.Models {
		if key != "characterImage" && key != "propImage" && key != "sceneImage" {
			return nil, BadAuthRequest("仅可调整参考图模型")
		}
	}
	if len(req.Models) > 0 {
		overrides := model.NarrationSettings{Concurrency: req.Concurrency, Models: req.Models, Assets: p.Settings.Assets}
		if err := s.validateNarrationSettings(user, &overrides, p.AspectRatio); err != nil {
			return nil, err
		}
		for k, c := range overrides.Models {
			p.Settings.Models[k] = c
		}
	}
	views, err := s.selectedNarrationAssets(user, id, req.IDs, true)
	if err != nil {
		return nil, err
	}
	assets := map[string]NarrationAssetView{}
	for _, a := range views {
		assets[a.ID] = a
	}
	parents := []string{}
	for _, a := range views {
		if a.ParentID != "" && assets[a.ParentID].ID == "" {
			parents = append(parents, a.ParentID)
		}
	}
	extra, err := s.selectedNarrationAssets(user, id, parents, true)
	if err != nil {
		return nil, err
	}
	for _, a := range extra {
		assets[a.ID] = a
	}
	conflicts, err := s.batchConflicts(user, id)
	if err != nil {
		return nil, err
	}
	plan := narrationImagePlan{Added: []string{}, Skipped: map[string]int{}, Known: true}
	jobs := []model.NarrationJob{}
	included := map[string]bool{}
	type price struct {
		value int64
		known bool
	}
	prices := map[string]price{}
	add := func(a NarrationAssetView) error {
		if included[a.ID] {
			return nil
		}
		c := p.Settings.Models[a.Kind+"Image"]
		if !narrationChoicePresent(c) {
			c = p.Settings.Models["image"]
		}
		if !narrationChoicePresent(c) {
			return BadAuthRequest("请为「" + a.Name + "」选择参考图模型")
		}
		if preview {
			group := a.Kind
			if a.ParentID != "" {
				group = "look"
			}
			q, ok := prices[group]
			if !ok {
				intent := *dramaModelIntent("image")
				if a.ParentID != "" {
					intent.Operation = "image_to_image"
					intent.Inputs = map[string]int{"image": 1}
				}
				choice := DramaModelChoice{LogicalModelID: c.LogicalModelID, ChannelID: stringValue(c.Config["channelId"]), ModelKey: c.Model}
				ratio := production.AssetImageRatio
				if a.Kind == "character" {
					ratio = p.Settings.Assets.CharacterRatio
				}
				image := s.dramaImageRequestFor(choice, ratio, p.Settings.Assets.ResolutionFor(a.Kind))
				if image.Issue != "" {
					return BadAuthRequest(image.Issue)
				}
				intent.Options = map[string]any{}
				image.apply(intent.Options)
				q.value, q.known = s.quoteDramaChoice(user, choice, intent)
				prices[group] = q
			}
			plan.Amount += q.value
			plan.Known = plan.Known && q.known
		}
		included[a.ID] = true
		jobs = append(jobs, model.NarrationJob{ProjectID: id, Kind: "image", TargetID: a.ID, AssetVersion: a.Version, AssetName: a.Name, EpisodeID: a.EpisodeID, ParentID: a.ParentID, Status: "waiting", Regenerate: req.Mode == "regenerate"})
		return nil
	}
	seen := map[string]bool{}
	for _, key := range req.IDs {
		if seen[key] {
			continue
		}
		seen[key] = true
		a := assets[key]
		if conflicts(a) {
			plan.Skipped["有关联任务进行中"]++
			continue
		}
		if reason := imageSkip(a, req.Mode); reason != "" {
			plan.Skipped[reason]++
			continue
		}
		if a.ParentID != "" {
			parent := assets[a.ParentID]
			if conflicts(parent) || parent.Status == "busy" || parent.Status == "pending" || parent.WriteFailed {
				plan.Skipped["角色主图尚未就绪"]++
				continue
			}
			if parent.ResourceID == "" && !included[parent.ID] {
				if imageSkip(parent, "missing") != "" || parent.ParentID != "" {
					plan.Skipped["角色主图不可用"]++
					continue
				}
				if err := add(parent); err != nil {
					return nil, err
				}
				if imageSkip(parent, req.Mode) != "" || !slices.Contains(req.IDs, parent.ID) {
					plan.Added = append(plan.Added, parent.Name)
				}
			}
		}
		if err := add(a); err != nil {
			return nil, err
		}
	}
	plan.Count = len(jobs)
	if plan.Count > 500 {
		return nil, BadAuthRequest("包含角色主图后超过 500 张，请分批提交")
	}
	plan.Hash = narrationDigest(id, p.Style, p.AspectRatio, p.Settings, req.Mode, req.Concurrency, req.IDs, assets, jobs)
	if preview {
		return plan, nil
	}
	if len(jobs) == 0 || plan.Hash != req.PreviewHash {
		return nil, &AppError{Status: 409, Code: 409, Message: "资产或设置已变化，请重新确认预览", Reason: "narration_batch_changed"}
	}
	b := &model.NarrationAssetBatch{ID: newID(), ProjectID: id, Mode: req.Mode, Concurrency: req.Concurrency, RequestKey: req.RequestKey, RequestHash: digest, SettingsJSON: narrationJSON(p), Status: "running"}
	for i := range jobs {
		jobs[i].ID = newID()
		jobs[i].SlotKey = newID()
		jobs[i].BatchID = b.ID
	}
	if err := s.repo.CreateNarrationBatch(user, b, jobs); err != nil {
		return nil, narrationError(err)
	}
	return s.NarrationImageBatch(user, id, b.ID)
}

type narrationBatchItem struct {
	model.NarrationJob
	CanCancel bool `json:"canCancel"`
}
type narrationBatchView struct {
	*model.NarrationAssetBatch
	Items []narrationBatchItem `json:"items"`
}

func batchItem(row repository.NarrationBatchRow) narrationBatchItem {
	v := narrationBatchItem{NarrationJob: row.NarrationJob}
	if row.BoundID != "" {
		v.TaskID = row.BoundID
		switch {
		case row.Applied:
			v.Status = "done"
			v.Error = ""
		case row.TaskStatus == "cancelled":
			v.Status = "cancelled"
		case row.TaskStatus == "failed":
			v.Status = "failed"
			v.Error = row.TaskError
		case row.ApplyError != "":
			v.Status = "write_failed"
			v.Error = row.ApplyError
		case row.BoundRevision != row.CurrentRevision:
			v.Status = "failed"
			v.Error = "分集已更新，旧任务结果无法采用"
		case row.TaskStatus == "succeeded":
			v.Status = "saving"
		case row.TaskStatus == "queued" || row.TaskStatus == "running":
			v.Status = string(row.TaskStatus)
			v.CanCancel = row.Error == "" && !taskUpstreamSubmitted(&model.Task{Status: row.TaskStatus, Stage: row.Stage, MediaStage: row.MediaStage, ProviderRequestID: row.ProviderRequestID})
		default:
			v.Status = "failed"
			v.Error = "关联任务不存在"
		}
	} else if row.Status == "waiting" || row.Status == "dispatching" {
		v.CanCancel = true
	}
	if row.CancelRequested && v.CanCancel {
		v.Status = "cancelling"
		v.CanCancel = false
	}
	return v
}
func (s *Service) NarrationImageBatch(user, project, id string) (*narrationBatchView, error) {
	if _, err := s.repo.NarrationGenerationProject(user, project); err != nil {
		return nil, narrationError(err)
	}
	b, err := s.repo.NarrationBatch(project, id, "", false)
	if err != nil || b == nil {
		return nil, err
	}
	rows, err := s.repo.NarrationBatchRows(user, project, b.ID)
	if err != nil {
		return nil, err
	}
	out := &narrationBatchView{NarrationAssetBatch: b, Items: []narrationBatchItem{}}
	for _, r := range rows {
		out.Items = append(out.Items, batchItem(r))
	}
	return out, nil
}
func (s *Service) CancelNarrationImage(ctx context.Context, user, project, id, task string) (any, error) {
	if id == "" || task == "" {
		return nil, BadAuthRequest("缺少资产或任务标识")
	}
	rows, err := s.repo.NarrationProjectImageStatuses(user, project, id)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if r.TaskID == task {
			_, err = s.CancelTask(ctx, user, task)
			return err == nil, err
		}
	}
	return nil, narrationError(gorm.ErrRecordNotFound)
}
func (s *Service) ControlNarrationImages(ctx context.Context, user, project, id, action string, req NarrationBatchControl) (*narrationBatchView, error) {
	if id == "" || (action != "pause" && action != "resume" && action != "cancel") || (action == "cancel" && (req.All == (len(req.IDs) > 0) || len(req.IDs) > 500)) {
		return nil, BadAuthRequest("请明确指定批次操作与取消范围")
	}
	if err := s.repo.ControlNarrationBatch(user, project, id, action, req.IDs, req.KeepLooks); err != nil {
		return nil, narrationError(err)
	}
	if action == "cancel" {
		rows, err := s.repo.NarrationBatchRows(user, project, id)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			if r.CancelRequested && r.BoundID != "" && batchItem(r).Status == "cancelling" {
				if err := s.cancelBatchTask(ctx, user, r); err != nil {
					return nil, err
				}
			}
		}
	}
	return s.NarrationImageBatch(user, project, id)
}

// Recheck the public task at cancellation time. Its provider may already have accepted it.
func (s *Service) cancelBatchTask(ctx context.Context, user string, row repository.NarrationBatchRow) error {
	if _, err := s.CancelTask(ctx, user, row.BoundID); err != nil {
		if saveErr := s.repo.RecordNarrationCancelFailure(row.NarrationJob, err.Error()); saveErr != nil {
			return saveErr
		}
		return err
	}
	return nil
}

func (s *Service) advanceImageBatch(ctx context.Context, user string, p *model.NarrationProject) error {
	b, err := s.repo.NarrationBatch(p.ID, "", "", true)
	if err != nil || b == nil {
		return err
	}
	rows, err := s.repo.NarrationBatchRows(user, p.ID, b.ID)
	if err != nil {
		return err
	}
	var snapshot model.NarrationProject
	if err := json.Unmarshal([]byte(b.SettingsJSON), &snapshot); err != nil {
		return err
	}
	snapshot.UserID = user
	states := map[string]string{}
	waiting := []model.NarrationJob{}
	active, failed, cancelled := 0, 0, 0
	for _, r := range rows {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		v := batchItem(r)
		states[r.TargetID] = v.Status
		switch v.Status {
		case "waiting":
			waiting = append(waiting, r.NarrationJob)
			continue
		case "dispatching", "cancelling":
			active++
			if r.BoundID != "" {
				if err := s.cancelBatchTask(ctx, user, r); err != nil {
					return err
				}
			} else if err := s.recoverImageDispatch(user, r.NarrationJob); err != nil {
				return err
			}
			continue
		case "done":
		case "failed", "write_failed":
			failed++
		case "cancelled":
			cancelled++
		default:
			active++
			v.Status = "submitted"
		}
		if r.Status != v.Status {
			if err := s.repo.SetNarrationBatchItem(v.NarrationJob, r.Status); err != nil {
				return err
			}
		}
	}
	if active == 0 && len(waiting) == 0 {
		status := "done"
		if failed > 0 {
			status = "failed"
		} else if cancelled > 0 {
			status = "cancelled"
		}
		return s.repo.FinishNarrationBatch(b, status)
	}
	if b.Status != "running" || len(waiting) == 0 || active >= b.Concurrency {
		return nil
	}
	total, err := s.repo.NarrationActiveTaskCount(user, p.ID)
	if err != nil {
		return err
	}
	available := min(p.Settings.Concurrency-total, b.Concurrency-active)
	if available <= 0 {
		return nil
	}
	conflicts, err := s.batchConflicts(user, p.ID)
	if err != nil {
		return err
	}
	for _, j := range waiting {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if available <= 0 {
			break
		}
		parent := states[j.ParentID]
		if parent != "" && parent != "done" && parent != "cancelled" {
			if parent == "failed" || parent == "write_failed" {
				j.Status, j.Error = "failed", "角色主图未生成，请先处理主图"
				if err := s.repo.SetNarrationBatchItem(j, "waiting"); err != nil {
					return err
				}
			}
			continue
		}
		if err := s.dispatchImageBatchItem(user, &snapshot, j, conflicts); err != nil {
			return err
		}
		available--
	}
	return nil
}

// A crash between billing and saving the receipt must never cause a second charge.
func (s *Service) recoverImageDispatch(user string, j model.NarrationJob) error {
	binding, err := s.repo.NarrationTaskForRequest(j.EpisodeID, j.ID)
	if err != nil {
		return err
	}
	if binding == nil {
		j.Status = "waiting"
		return s.repo.SetNarrationBatchItem(j, "dispatching")
	}
	if binding.TaskID == "" {
		task, err := s.repo.RecoverNarrationTask(user, j.EpisodeID, j.ID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			if err := s.repo.RemoveNarrationClaim(binding.ID); err != nil {
				return err
			}
			j.Status, j.Error = "failed", "未找到提交回执，请检查后手动重试"
			return s.repo.SetNarrationBatchItem(j, "dispatching")
		}
		if err != nil {
			return err
		}
		return s.repo.BindNarrationTask(binding.ID, task.ID)
	}
	return nil
}

func (s *Service) dispatchImageBatchItem(user string, p *model.NarrationProject, j model.NarrationJob, conflicts func(NarrationAssetView) bool) error {
	fail := func(err error) error {
		j.Status, j.Error = "failed", err.Error()
		return s.repo.SetNarrationBatchItem(j, "waiting")
	}
	a, err := s.narrationGenerationAsset(user, p.ID, j.TargetID, j.EpisodeID)
	if err != nil {
		return fail(err)
	}
	if a != nil && conflicts(*a) {
		return nil
	}
	if a == nil || a.Version != j.AssetVersion || a.ParentID != j.ParentID || a.Locked || a.Status == "busy" || a.Status == "pending" || (!j.Regenerate && a.WriteFailed) {
		return fail(errors.New("资产已变更或占用，请重新确认"))
	}
	j.EpisodeID = a.EpisodeID
	if j.EpisodeID == "" {
		j.EpisodeID, err = s.linkNarrationImage(user, p, a.Asset)
		if err != nil {
			return fail(err)
		}
		if j.EpisodeID == "" {
			return fail(errors.New("请先新增分集"))
		}
	}
	e, err := s.repo.NarrationImageEpisode(user, p.ID, j.EpisodeID, j.TargetID)
	if err != nil {
		return fail(err)
	}
	var current struct {
		Version int64 `json:"version"`
	}
	if err := json.Unmarshal([]byte(e.AssetJSON), &current); err != nil || current.Version != j.AssetVersion {
		return fail(errors.New("资产已变更，请重新确认"))
	}
	j.Revision = e.Revision
	ok, err := s.repo.ClaimNarrationBatchItem(&j)
	if err != nil || !ok {
		return err
	}
	task, err := s.createNarrationTaskFromSnapshot(user, p, &e.NarrationEpisode, NarrationGenerationRequest{Revision: j.Revision, Kind: "image", TargetID: j.TargetID, IdempotencyKey: j.ID, batchItemID: j.ID}, true, e.AssetJSON)
	if err != nil {
		binding, readErr := s.repo.NarrationTaskForRequest(j.EpisodeID, j.ID)
		if readErr != nil || binding != nil {
			return readErr
		}
		current, readErr := s.repo.NarrationBatch(p.ID, j.BatchID, "", false)
		if readErr != nil {
			return readErr
		}
		if current != nil && current.Status == "paused" {
			j.Status = "waiting"
		} else {
			j.Status, j.Error = "failed", err.Error()
		}
	} else {
		j.Status, j.TaskID = "submitted", task.ID
	}
	return s.repo.SetNarrationBatchItem(j, "dispatching")
}
