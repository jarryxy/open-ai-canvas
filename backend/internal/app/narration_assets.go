package app

import (
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"reflect"
	"strings"
	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
	"yingce/backend/internal/production"
	"yingce/backend/internal/repository"
)

type NarrationAssetUsage struct {
	EpisodeID    string `json:"episodeId"`
	EpisodeTitle string `json:"episodeTitle"`
	ShotID       string `json:"shotId"`
	Stale        bool   `json:"stale"`
}
type NarrationAssetView struct {
	TaskID      string `json:"taskId,omitempty"`
	CanCancel   bool   `json:"canCancel,omitempty"`
	WriteFailed bool   `json:"writeFailed,omitempty"`
	narration.Asset
	Usage     []NarrationAssetUsage `json:"usage"`
	EpisodeID string                `json:"episodeId"`
	Status    string                `json:"status"`
	Error     string                `json:"error,omitempty"`
}
type NarrationVoiceSelection struct {
	VoiceProfileID   string `json:"voiceProfileId"`
	SampleResourceID string `json:"sampleResourceId"`
	VoiceName        string `json:"voiceName"`
	Clear            bool   `json:"clear"`
}
type NarrationAssetRequest struct {
	Voice           *NarrationVoiceSelection `json:"voice"`
	TargetAssetID   string                   `json:"targetAssetId"`
	Action          string                   `json:"action"`
	EpisodeID       string                   `json:"episodeId"`
	Asset           narration.Asset          `json:"asset"`
	VersionID       string                   `json:"versionId"`
	SourceProjectID string                   `json:"sourceProjectId"`
	SourceAssetID   string                   `json:"sourceAssetId"`
	Regenerate      bool                     `json:"regenerate"`
}

func (s *Service) validateNarrationAssetEdits(user, project string, assets []narration.Asset) error {
	catalogue, err := s.repo.NarrationAssetCatalogue(user, project)
	if err != nil {
		return narrationError(err)
	}
	pool := map[string]narration.Asset{}
	for _, a := range catalogue {
		pool[a.ID] = a
	}
	for _, a := range assets {
		pool[a.ID] = a
	}
	lookCounts := map[string]int{}
	for _, a := range pool {
		if strings.TrimSpace(a.Name) == "" || len([]rune(a.Name)) > 120 || len([]rune(a.Category)) > 32 || len(a.Aliases) > 30 || len(a.ImageStyle) > 4000 {
			return BadAuthRequest("资产名称、分类或风格无效")
		}
		for _, alias := range a.Aliases {
			if strings.TrimSpace(alias) == "" || len([]rune(alias)) > 120 {
				return BadAuthRequest("角色别名不能为空，且不能超过120字")
			}
		}
		if len([]rune(a.VoiceInstructions)) > 1000 || (a.VoiceInstructions != "" && (a.Kind != "character" || a.ParentID != "")) {
			return BadAuthRequest("只有基础角色可以设置声线，最多 1000 字")
		}
		if a.Kind != "character" && a.Kind != "scene" && a.Kind != "prop" {
			return BadAuthRequest("资产类型无效")
		}
		if a.Locked && a.ResourceID == "" {
			return BadAuthRequest("没有参考图的资产不能锁定")
		}
		if a.ParentID != "" {
			parent, ok := pool[a.ParentID]
			if !ok || parent.ID == a.ID || parent.Kind != "character" || parent.ParentID != "" || a.Kind != "character" {
				return BadAuthRequest("造型必须属于本作品的基础角色")
			}
			lookCounts[a.ParentID]++
			if lookCounts[a.ParentID] > production.MaxCharacterLooks {
				return BadAuthRequest("每个角色最多 6 套造型")
			}
		}
	}
	return nil
}

func (s *Service) NarrationAssets(user, project string) ([]NarrationAssetView, error) {
	p, err := s.narrationOwnedProject(user, project)
	if err != nil {
		return nil, err
	}
	episodes, err := s.repo.NarrationEpisodes(user, project)
	if err != nil {
		return nil, err
	}
	var catalogue []narration.Asset
	if p.AssetsJSON != "" {
		if err := json.Unmarshal([]byte(p.AssetsJSON), &catalogue); err != nil {
			return nil, err
		}
	}
	states := make([]NarrationState, len(episodes))
	migrated := false
	// One-time import of existing per-episode assets. Preserve identity; different
	// assets that happened to use the same model-generated ID are kept separate.
	{
		seen := map[string]bool{}
		for _, a := range catalogue {
			seen[a.ID] = true
		}
		for i, e := range episodes {
			var state NarrationState
			if e.StateJSON != "" {
				if err := json.Unmarshal([]byte(e.StateJSON), &state); err != nil {
					return nil, err
				}
			}
			legacy := false
			for _, a := range state.Assets {
				if a.Version == 0 {
					legacy = true
				}
			}
			if !legacy {
				cues, _, _ := narration.ParseSRT(e.SRT)
				normalizeNarrationShots(&state, cues)
				for j := range state.Shots {
					refreshNarrationVideoReview(&state.Shots[j], state.Assets, cues)
				}
				states[i] = state
				continue
			}
			state = narrationState(&e)
			narrationUpgradeFinal(p, &e, &state)
			migrated = true
			for i, a := range state.Assets {
				if a.Version > 0 {
					continue
				}
				if seen[a.ID] {
					next := newID()
					for j := range state.Shots {
						narration.RemapShotAsset(&state.Shots[j], a.ID, next)
					}
					state.Assets[i].ID = next
				}
				seen[state.Assets[i].ID] = true
			}
			previous := e.StateJSON
			e.StateJSON = narrationJSON(state)
			if err := s.repo.UpdateNarrationEpisode(&e, e.Revision, newID(), previous, "迁移"); err != nil {
				return nil, err
			}
		}
	}
	if migrated {
		catalogue, err = s.repo.NarrationAssetCatalogue(user, project)
		if err != nil {
			return nil, err
		}
		episodes, err = s.repo.NarrationEpisodes(user, project)
		if err != nil {
			return nil, err
		}
		states = make([]NarrationState, len(episodes))
		for i := range episodes {
			states[i] = narrationState(&episodes[i])
		}
	}
	out := make([]NarrationAssetView, len(catalogue))
	byID := make(map[string]*NarrationAssetView, len(catalogue))
	for i, a := range catalogue {
		view := &out[i]
		*view = NarrationAssetView{Asset: a, Usage: []NarrationAssetUsage{}, Status: "draft"}
		if a.ResourceID != "" {
			view.Status = "ready"
		}
		byID[a.ID] = view
	}
	rows, err := s.repo.NarrationProjectImageStatuses(user, project)
	if err != nil {
		return nil, err
	}
	byEpisode := make(map[string][]repository.NarrationImageStatus)
	for _, row := range rows {
		byEpisode[row.EpisodeID] = append(byEpisode[row.EpisodeID], row)
	}
	for i, e := range episodes {
		local := make(map[string]*NarrationAssetView, len(states[i].Assets))
		for _, a := range states[i].Assets {
			if view := byID[a.ID]; view != nil {
				local[a.ID] = view
				if view.EpisodeID == "" {
					view.EpisodeID = e.ID
				}
			}
		}
		for _, shot := range states[i].Shots {
			for _, id := range narration.ShotAssetIDs(shot) {
				if view := local[id]; view != nil {
					view.Usage = append(view.Usage, NarrationAssetUsage{e.ID, e.Title, shot.ID, shot.AssetsStale})
				}
			}
		}
		for _, row := range byEpisode[e.ID] {
			if view := local[row.TargetID]; view != nil && row.Revision == e.Revision {
				if err := applyNarrationImageRow(view, row); err != nil {
					return nil, err
				}
			}
		}
	}
	return out, nil
}

func applyNarrationImageRow(v *NarrationAssetView, row repository.NarrationImageStatus) error {
	if row.Status == nil {
		if row.TaskID != "" {
			return gorm.ErrRecordNotFound
		}
		v.Status = "busy"
		return nil
	}
	previous := v.Status
	applyNarrationImageResult(v, row.ApplyError, *row.Status, row.InputJSON)
	if previous != v.Status || v.Status == "failed" && row.ApplyError != "" {
		v.TaskID = row.TaskID
		v.CanCancel = v.Status == "busy" && !taskUpstreamSubmitted(&model.Task{Status: model.TaskStatus(*row.Status), Stage: row.Stage, MediaStage: row.MediaStage, ProviderRequestID: row.ProviderRequestID})
		v.WriteFailed = v.Status == "failed" && row.ApplyError != ""
	}
	return nil
}

func applyNarrationImageResult(v *NarrationAssetView, applyError, status, inputJSON string) {
	if inputJSON != "" {
		var input struct {
			Version *int64 `json:"narrationAssetVersion"`
		}
		_ = json.Unmarshal([]byte(inputJSON), &input)
		if input.Version != nil && *input.Version != v.Version {
			return
		}
	}
	if applyError == "" && (status == "queued" || status == "running") {
		v.Status, v.Error = "busy", ""
	} else if v.Status != "busy" && v.Status != "pending" {
		switch {
		case applyError != "":
			v.Status, v.Error = "failed", applyError
		case status == "succeeded":
			v.Status, v.Error = "pending", ""
		case status == "failed":
			v.Status, v.Error = "failed", "参考图任务失败，请在待处理中查看任务详情"
		}
	}
}

func (s *Service) narrationGenerationAsset(user, project, id, episodeID string) (*NarrationAssetView, error) {
	asset, linked, err := s.repo.NarrationGenerationAsset(user, project, id, episodeID)
	if err != nil || asset == nil {
		return nil, err
	}
	view := &NarrationAssetView{Asset: *asset, EpisodeID: linked, Status: "draft"}
	if asset.ResourceID != "" {
		view.Status = "ready"
	}
	rows, err := s.repo.NarrationProjectImageStatuses(user, project, id)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if err := applyNarrationImageRow(view, row); err != nil {
			return nil, err
		}
	}
	return view, nil
}

func (s *Service) NarrationSelectedAssetStates(user, project string, ids []string) ([]NarrationAssetView, error) {
	if _, err := s.repo.NarrationGenerationProject(user, project); err != nil {
		return nil, narrationError(err)
	}
	return s.selectedNarrationAssets(user, project, ids, false)
}

func (s *Service) selectedNarrationAssets(user, project string, ids []string, links bool) ([]NarrationAssetView, error) {
	if len(ids) == 0 {
		return []NarrationAssetView{}, nil
	}
	assets, episodes, err := s.repo.NarrationSelectedAssets(user, project, ids, links)
	if err != nil {
		return nil, err
	}
	rows, err := s.repo.NarrationProjectImageStatuses(user, project, ids...)
	if err != nil {
		return nil, err
	}
	views := make([]NarrationAssetView, len(assets))
	byID := map[string]*NarrationAssetView{}
	for i, a := range assets {
		v := &views[i]
		*v = NarrationAssetView{Asset: a, EpisodeID: episodes[a.ID], Status: "draft"}
		if a.ResourceID != "" {
			v.Status = "ready"
		}
		byID[a.ID] = v
	}
	for _, r := range rows {
		v := byID[r.TargetID]
		if v == nil {
			continue
		}
		if err := applyNarrationImageRow(v, r); err != nil {
			return nil, err
		}
	}
	return views, nil
}

func onlyVoiceInstructionsChanged(a, b narration.Asset) bool {
	if a.VoiceInstructions == b.VoiceInstructions {
		return false
	}
	a.VoiceInstructions = b.VoiceInstructions
	return reflect.DeepEqual(a, b)
}

func (s *Service) MutateNarrationAsset(user, project string, req NarrationAssetRequest) (*NarrationDetail, error) {
	if _, err := s.narrationOwnedProject(user, project); err != nil {
		return nil, err
	}
	var d *NarrationDetail
	var err error
	if req.EpisodeID != "" {
		d, err = s.NarrationEpisode(user, req.EpisodeID)
		if err != nil {
			return nil, err
		}
		if d.Episode.ProjectID != project {
			return nil, BadAuthRequest("资产和分集不属于同一作品")
		}
	}
	resultDetail := func() (*NarrationDetail, error) {
		if d == nil {
			return nil, nil
		}
		return s.NarrationEpisode(user, req.EpisodeID)
	}
	catalogue, err := s.repo.NarrationAssetCatalogue(user, project)
	if err != nil {
		return nil, err
	}
	current := narration.Asset{}
	for _, a := range catalogue {
		if a.ID == req.Asset.ID {
			current = a
		}
	}
	a := req.Asset
	var linkedParent *narration.Asset
	var linkedLooks []narration.Asset
	switch req.Action {
	case "create":
		a.ID = newID()
		a.Version = 0
		a.Versions = nil
		a.VoiceProfileID, a.VoiceSampleResourceID = "", ""
		a.ResourceID = ""
		a.Locked = false
		a.SourceProjectID, a.SourceAssetID = "", ""
	case "link":
		if _, err := s.narrationOwnedProject(user, req.SourceProjectID); err != nil {
			return nil, err
		}
		source, err := s.repo.NarrationAssetCatalogue(user, req.SourceProjectID)
		if err != nil {
			return nil, err
		}
		found := false
		for _, v := range source {
			if v.ID == req.SourceAssetID {
				a = v
				found = true
				break
			}
		}
		if !found {
			return nil, BadAuthRequest("来源资产不存在")
		}
		if req.SourceProjectID != project {
			if a.ParentID != "" {
				var parent narration.Asset
				for _, v := range source {
					if v.ID == a.ParentID {
						parent = v
						break
					}
				}
				if parent.ID == "" {
					return nil, BadAuthRequest("来源造型缺少所属角色")
				}
				parent.SourceProjectID = req.SourceProjectID
				parent.SourceAssetID = parent.ID
				parent.ID = newID()
				parent.Version = 0
				parent.Versions = nil
				parent.Locked = parent.ResourceID != ""
				for _, v := range catalogue {
					if v.SourceProjectID == req.SourceProjectID && v.SourceAssetID == a.ParentID {
						parent = v
						break
					}
				}
				linkedParent = &parent
				a.ParentID = parent.ID
			}
			a.SourceProjectID = req.SourceProjectID
			a.SourceAssetID = a.ID
			a.ID = newID()
			a.Version = 0
			a.Versions = nil
			a.Locked = a.ResourceID != ""
			for _, v := range catalogue {
				if v.SourceProjectID == req.SourceProjectID && v.SourceAssetID == req.SourceAssetID {
					a = v
					break
				}
			}
		}
		if a.Kind == "character" && a.ParentID == "" {
			for _, look := range source {
				if look.ParentID != req.SourceAssetID {
					continue
				}
				if req.SourceProjectID != project {
					look.SourceProjectID, look.SourceAssetID = req.SourceProjectID, look.ID
					look.ID, look.ParentID = newID(), a.ID
					look.Version, look.Versions = 0, nil
					look.Locked = look.ResourceID != ""
					for _, existing := range catalogue {
						if existing.SourceProjectID == look.SourceProjectID && existing.SourceAssetID == look.SourceAssetID {
							look = existing
							break
						}
					}
				}
				linkedLooks = append(linkedLooks, look)
			}
		}
	case "save", "adopt", "restore", "delete", "merge", "voice":
		if current.ID == "" {
			return nil, BadAuthRequest("资产不存在")
		}
		if current.Version != a.Version {
			return nil, narrationError(repository.ErrNarrationRevision)
		}
		a.SourceProjectID, a.SourceAssetID = current.SourceProjectID, current.SourceAssetID
		a.VoiceProfileID, a.VoiceSampleResourceID = current.VoiceProfileID, current.VoiceSampleResourceID
		if req.Action == "voice" {
			v := req.Voice
			if current.Kind != "character" || current.ParentID != "" || v == nil || req.Regenerate {
				return nil, BadAuthRequest("请为基础角色指定音色")
			}
			a = current
			if v.Clear {
				if v.SampleResourceID != "" || v.VoiceProfileID != "" {
					return nil, BadAuthRequest("清除声音时不能同时指定样本")
				}
				a.VoiceProfileID, a.VoiceSampleResourceID = "", ""
			} else {
				if (v.SampleResourceID == "") == (v.VoiceProfileID == "") {
					return nil, BadAuthRequest("请选择一个声音或上传样本")
				}
				profile, err := s.resolveVoiceProfile(user, v.VoiceProfileID, v.SampleResourceID, firstNonEmpty(v.VoiceName, a.Name+"的声音"))
				if err != nil {
					return nil, err
				}
				a.VoiceProfileID, a.VoiceSampleResourceID = profile.ID, profile.SampleResourceID
				if a.VoiceSampleResourceID == "" {
					return nil, BadAuthRequest("所选声音没有可试听的样本")
				}
			}
		}
		if req.Action == "adopt" {
			resourceID := strings.TrimSpace(a.ResourceID)
			if resourceID == "" {
				return nil, BadAuthRequest("请先上传或选择图片")
			}
			// Adoption only changes the selected image; an editor snapshot cannot
			// replace identity or other fields through this command.
			a = current
			a.ResourceID, a.Locked = resourceID, true
		}
		if req.Action == "merge" {
			var target narration.Asset
			for _, v := range catalogue {
				if v.ID == req.TargetAssetID {
					target = v
					break
				}
			}
			if current.Locked {
				return nil, BadAuthRequest("请先解除待合并资产的锁定")
			}
			if target.ID == "" || target.ID == current.ID || target.Kind != current.Kind || target.ParentID != current.ParentID {
				return nil, BadAuthRequest("只能合并到同类型、同所属角色的其他资产")
			}
			if err := s.repo.MergeNarrationAsset(user, project, current, target); err != nil {
				return nil, narrationError(err)
			}
			return resultDetail()
		}
		if req.Action == "delete" {
			if err := s.repo.DeleteNarrationAsset(user, project, a.ID, a.Version); err != nil {
				if errors.Is(err, repository.ErrNarrationRevision) || errors.Is(err, gorm.ErrRecordNotFound) {
					return nil, narrationError(err)
				}
				return nil, BadAuthRequest(err.Error())
			}
			result, err := resultDetail()
			if result != nil && err == nil && req.Regenerate && current.ParentID != "" {
				result.AssetOperation = s.regenerateNarrationAssetShots(user, project, current.ParentID)
			}
			return result, err
		}
		if req.Action == "restore" {
			a = current
			found := false
			for _, v := range a.Versions {
				if v.ID == req.VersionID {
					a.ResourceID = v.ResourceID
					found = true
					break
				}
			}
			if !found {
				return nil, BadAuthRequest("历史版本不存在")
			}
			a.Locked = true
		}
	default:
		return nil, BadAuthRequest("未知的资产操作")
	}
	if a.ParentID != "" {
		a.LookName = a.Name
	}
	catalogueOnly := d == nil || req.Action == "voice" || (req.Action == "save" && onlyVoiceInstructionsChanged(a, current))
	var assets []narration.Asset
	if !catalogueOnly {
		assets = append(assets, d.Assets...)
	}
	if linkedParent != nil {
		present := false
		for _, v := range assets {
			if v.ID == linkedParent.ID {
				present = true
			}
		}
		if !present {
			assets = append(assets, *linkedParent)
		}
	}
	found := false
	for i, v := range assets {
		if v.ID == a.ID {
			assets[i] = a
			found = true
		}
	}
	if !found {
		assets = append(assets, a)
	}
	for _, look := range linkedLooks {
		present := false
		for _, existing := range assets {
			present = present || existing.ID == look.ID
		}
		if !present {
			assets = append(assets, look)
		}
	}
	if a.ParentID != "" {
		hasParent := false
		for _, v := range assets {
			if v.ID == a.ParentID {
				hasParent = true
			}
		}
		if !hasParent {
			for _, v := range catalogue {
				if v.ID == a.ParentID {
					assets = append(assets, v)
				}
			}
		}
	}
	source := "上传或编辑"
	if req.Action == "adopt" || req.Action == "restore" {
		source = "手动采用"
	}
	if catalogueOnly {
		if err := s.validateNarrationAssetEdits(user, project, assets); err != nil {
			return nil, err
		}
		if err := s.validateNarrationResources(user, NarrationState{Assets: assets}); err != nil {
			return nil, err
		}
		if err := s.repo.UpdateNarrationCatalogue(user, project, assets, source); err != nil {
			return nil, narrationError(err)
		}
		return resultDetail()
	}
	if req.Action == "link" && narrationJSON(assets) == narrationJSON(d.Assets) {
		return d, nil
	}
	result, err := s.PatchNarrationEpisode(user, d.Episode.ID, NarrationPatch{Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, Assets: &assets, AssetSource: source})
	if err != nil {
		return nil, err
	}
	if req.Regenerate {
		result.AssetOperation = s.regenerateNarrationAssetShots(user, project, a.ID)
	}
	return result, nil
}

func (s *Service) mergeNarrationExtractedAssets(user, project string, existing, extracted []narration.Asset) ([]narration.Asset, error) {
	assets, _, err := s.resolveNarrationExtractedAssets(user, project, existing, extracted)
	return assets, err
}

func (s *Service) resolveNarrationExtractedAssets(user, project string, existing, extracted []narration.Asset) ([]narration.Asset, map[string]string, error) {
	catalogue, err := s.repo.NarrationAssetCatalogue(user, project)
	if err != nil {
		return nil, nil, err
	}
	assets, ids, err := narration.MergeExtractedAssets(catalogue, existing, extracted)
	if err != nil {
		return nil, nil, BadAuthRequest(err.Error())
	}
	if err := s.validateNarrationAssetEdits(user, project, assets); err != nil {
		return nil, nil, err
	}
	return assets, ids, nil
}

func (s *Service) regenerateNarrationAssetShots(user, project, id string) *NarrationAssetBatchResult {
	result := &NarrationAssetBatchResult{Failed: []string{}}
	p, err := s.narrationOwnedProject(user, project)
	if err != nil {
		result.Failed = append(result.Failed, err.Error())
		return result
	}
	episodes, err := s.repo.NarrationEpisodes(user, project)
	if err != nil {
		result.Failed = append(result.Failed, err.Error())
		return result
	}
	for _, e := range episodes {
		d, err := s.NarrationEpisode(user, e.ID)
		if err != nil {
			result.Failed = append(result.Failed, err.Error())
			continue
		}
		for _, shot := range d.Shots {
			for _, ref := range narration.ShotAssetIDs(shot) {
				if ref == id && shot.AssetsStale {
					choice := narrationChoiceFor(p, d, "video", shot.ID)
					if _, err := s.CreateNarrationTask(user, e.ID, NarrationGenerationRequest{Revision: d.Episode.Revision, Kind: "video", TargetID: shot.ID, LogicalModelID: choice.LogicalModelID, Provider: choice.Provider, Model: choice.Model, Config: choice.Config, IdempotencyKey: newID()}); err != nil {
						result.Failed = append(result.Failed, e.Title+" · "+shot.ID+"："+err.Error())
					} else {
						result.Queued++
					}
					break
				}
			}
		}
	}
	return result
}

type NarrationAssetBatch struct {
	IDs       []string `json:"ids"`
	Mode      string   `json:"mode"`
	EpisodeID string   `json:"episodeId,omitempty"`
}
type NarrationAssetBatchResult struct {
	TaskID    string   `json:"taskId,omitempty"`
	CanCancel bool     `json:"canCancel,omitempty"`
	QueuedIDs []string `json:"queuedIds,omitempty"`
	Queued    int      `json:"queued"`
	Skipped   int      `json:"skipped"`
	Failed    []string `json:"failed"`
}

func (s *Service) GenerateNarrationAssets(user, project string, req NarrationAssetBatch) (*NarrationAssetBatchResult, error) {
	if req.Mode != "missing" && req.Mode != "failed" && req.Mode != "regenerate" {
		return nil, BadAuthRequest("生成范围无效")
	}
	if len(req.IDs) == 0 || len(req.IDs) > 500 {
		return nil, BadAuthRequest("请选择 1–500 个资产")
	}
	p, err := s.repo.NarrationGenerationProject(user, project)
	if err != nil {
		return nil, narrationError(err)
	}
	normalizeNarrationProject(p)
	if p.Status == "paused" && len(req.IDs) != 1 {
		return nil, BadAuthRequest("请先恢复作品再生成")
	}
	var views []NarrationAssetView
	if len(req.IDs) == 1 {
		var view *NarrationAssetView
		view, err = s.narrationGenerationAsset(user, project, req.IDs[0], req.EpisodeID)
		if view != nil {
			views = append(views, *view)
		}
	} else {
		views, err = s.selectedNarrationAssets(user, project, req.IDs, true)
	}
	if err != nil {
		return nil, err
	}
	requested := map[string]bool{}
	for _, id := range req.IDs {
		requested[id] = true
	}
	result := &NarrationAssetBatchResult{Failed: []string{}}
	for _, a := range views {
		if !requested[a.ID] {
			continue
		}
		delete(requested, a.ID)
		if a.Locked || a.Status == "busy" || a.Status == "pending" || (a.WriteFailed && req.Mode != "regenerate") || (req.Mode == "missing" && a.ResourceID != "") || (req.Mode == "failed" && a.Status != "failed") {
			result.Skipped++
			continue
		}
		if a.EpisodeID == "" {
			episodeID, readErr := s.linkNarrationImage(user, p, a.Asset)
			if readErr != nil {
				result.Failed = append(result.Failed, a.Name+"："+readErr.Error())
				continue
			}
			if episodeID == "" {
				result.Failed = append(result.Failed, a.Name+"：请先新增分集")
				continue
			}
			a.EpisodeID = episodeID
		}
		e, readErr := s.repo.NarrationImageEpisode(user, project, a.EpisodeID, a.ID)
		if readErr != nil {
			result.Failed = append(result.Failed, a.Name+"："+readErr.Error())
			continue
		}
		task, generateErr := s.createNarrationTaskFromSnapshot(user, p, &e.NarrationEpisode, NarrationGenerationRequest{Revision: e.Revision, Kind: "image", TargetID: a.ID, IdempotencyKey: newID()}, len(req.IDs) == 1, e.AssetJSON)
		if generateErr != nil {
			result.Failed = append(result.Failed, a.Name+"："+generateErr.Error())
		} else {
			result.Queued++
			result.QueuedIDs = append(result.QueuedIDs, a.ID)
			if len(req.IDs) == 1 {
				result.TaskID = task.ID
				result.CanCancel = !taskUpstreamSubmitted(task)
			}
		}
	}
	for id := range requested {
		result.Failed = append(result.Failed, id+"：资产不存在")
	}
	return result, nil
}
func (s *Service) linkNarrationImage(user string, p *model.NarrationProject, asset narration.Asset) (string, error) {
	return s.repo.LinkNarrationGenerationAsset(user, p.ID, asset, newID(), func(e *model.NarrationEpisode, family []narration.Asset) error {
		before := narrationState(e)
		state := narrationState(e)
		narrationUpgradeFinal(p, e, &state)
		present := map[string]bool{}
		for _, existing := range state.Assets {
			present[existing.ID] = true
		}
		for _, member := range family {
			if !present[member.ID] {
				state.Assets = append(state.Assets, member)
			}
		}
		cues, _, err := narration.ParseSRT(e.SRT)
		if err != nil {
			return err
		}
		normalizeNarrationEdit(before, &state, cues, NarrationPatch{})
		if err := narration.ValidatePlan(cues, state.Assets, state.Shots); err != nil {
			return err
		}
		e.Released, state.Approved, state.MediaReleased, state.SampleApproved = false, false, false, false
		state.AssetsPrepared = true
		refreshNarrationReviews(&state, cues)
		e.StateJSON = narrationJSON(state)
		if len(e.StateJSON) > 2<<20 {
			return BadAuthRequest("本集编辑数据过大")
		}
		return nil
	})
}
