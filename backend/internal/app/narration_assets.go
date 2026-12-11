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
	catalogue, err := s.repo.NarrationAssetCatalogue(user, project)
	if err != nil {
		return nil, err
	}
	// One-time import of existing per-episode assets. Preserve identity; different
	// assets that happened to use the same model-generated ID are kept separate.
	{
		seen := map[string]bool{}
		for _, a := range catalogue {
			seen[a.ID] = true
		}
		for _, e := range episodes {
			state := narrationState(&e)
			narrationUpgradeFinal(p, &e, &state)
			legacy := false
			for _, a := range state.Assets {
				if a.Version == 0 {
					legacy = true
				}
			}
			if !legacy {
				continue
			}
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
		catalogue, err = s.repo.NarrationAssetCatalogue(user, project)
		if err != nil {
			return nil, err
		}
		episodes, err = s.repo.NarrationEpisodes(user, project)
		if err != nil {
			return nil, err
		}
	}
	out := make([]NarrationAssetView, 0, len(catalogue))
	tasksByEpisode := map[string][]model.NarrationTask{}
	for _, e := range episodes {
		tasks, err := s.repo.NarrationTasks(e.ID)
		if err != nil {
			return nil, err
		}
		tasksByEpisode[e.ID] = tasks
	}
	for _, a := range catalogue {
		v := NarrationAssetView{Asset: a, Usage: []NarrationAssetUsage{}, Status: "draft"}
		if a.ResourceID != "" {
			v.Status = "ready"
		}
		for _, e := range episodes {
			state := narrationState(&e)
			belongs := false
			for _, local := range state.Assets {
				if local.ID == a.ID {
					belongs = true
					if v.EpisodeID == "" {
						v.EpisodeID = e.ID
					}
					break
				}
			}
			if !belongs {
				continue
			}
			for _, shot := range state.Shots {
				for _, id := range narration.ShotAssetIDs(shot) {
					if id == a.ID {
						v.Usage = append(v.Usage, NarrationAssetUsage{e.ID, e.Title, shot.ID, shot.AssetsStale})
						break
					}
				}
			}
			tasks := tasksByEpisode[e.ID]
			for _, t := range tasks {
				if t.Kind != "image" || t.TargetID != a.ID || t.Revision != e.Revision {
					continue
				}
				if !t.Applied {
					if t.TaskID != "" {
						raw, err := s.repo.TaskForUser(user, t.TaskID)
						if err != nil {
							return nil, err
						}
						var input struct {
							Version *int64 `json:"narrationAssetVersion"`
						}
						_ = json.Unmarshal([]byte(raw.InputJSON), &input)
						if input.Version != nil && *input.Version != a.Version {
							break
						}
					}
					if t.ApplyError != "" {
						if v.Status != "busy" && v.Status != "pending" {
							v.Status = "failed"
							v.Error = t.ApplyError
						}
					} else if t.TaskID != "" {
						task, readErr := s.repo.TaskForUser(user, t.TaskID)
						if readErr != nil {
							return nil, readErr
						}
						switch task.Status {
						case model.TaskStatusQueued, model.TaskStatusRunning:
							v.Status = "busy"
							v.Error = ""
						case model.TaskStatusSucceeded:
							if v.Status != "busy" {
								v.Status = "pending"
								v.Error = ""
							}
						case model.TaskStatusFailed, model.TaskStatusCancelled:
							if v.Status != "busy" && v.Status != "pending" {
								v.Status = "failed"
								v.Error = "参考图任务失败，请在待处理中查看任务详情"
							}
						}
					}
				}
				break
			}
		}
		out = append(out, v)
	}
	return out, nil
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
	IDs  []string `json:"ids"`
	Mode string   `json:"mode"`
}
type NarrationAssetBatchResult struct {
	Queued  int      `json:"queued"`
	Skipped int      `json:"skipped"`
	Failed  []string `json:"failed"`
}

func (s *Service) GenerateNarrationAssets(user, project string, req NarrationAssetBatch) (*NarrationAssetBatchResult, error) {
	if req.Mode != "missing" && req.Mode != "failed" && req.Mode != "regenerate" {
		return nil, BadAuthRequest("生成范围无效")
	}
	if len(req.IDs) == 0 || len(req.IDs) > 500 {
		return nil, BadAuthRequest("请选择 1–500 个资产")
	}
	p, err := s.narrationOwnedProject(user, project)
	if err != nil {
		return nil, err
	}
	if p.Status == "paused" {
		return nil, BadAuthRequest("请先恢复作品再生成")
	}
	views, err := s.NarrationAssets(user, project)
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
		if a.Locked || a.Status == "busy" || a.Status == "pending" || (req.Mode == "missing" && a.ResourceID != "") || (req.Mode == "failed" && a.Status != "failed") {
			result.Skipped++
			continue
		}
		if a.EpisodeID == "" {
			episodes, readErr := s.repo.NarrationEpisodes(user, project)
			if readErr != nil {
				result.Failed = append(result.Failed, a.Name+"："+readErr.Error())
				continue
			}
			if len(episodes) == 0 {
				result.Failed = append(result.Failed, a.Name+"：请先新增分集")
				continue
			}
			if _, linkErr := s.MutateNarrationAsset(user, project, NarrationAssetRequest{Action: "link", EpisodeID: episodes[0].ID, SourceProjectID: project, SourceAssetID: a.ID}); linkErr != nil {
				result.Failed = append(result.Failed, a.Name+"："+linkErr.Error())
				continue
			}
			a.EpisodeID = episodes[0].ID
		}
		d, readErr := s.NarrationEpisode(user, a.EpisodeID)
		if readErr != nil {
			result.Failed = append(result.Failed, a.Name+"："+readErr.Error())
			continue
		}
		choice := narrationChoiceFor(p, d, "image", a.ID)
		_, generateErr := s.CreateNarrationTask(user, d.Episode.ID, NarrationGenerationRequest{Revision: d.Episode.Revision, Kind: "image", TargetID: a.ID, LogicalModelID: choice.LogicalModelID, Provider: choice.Provider, Model: choice.Model, Config: choice.Config, IdempotencyKey: newID()})
		if generateErr != nil {
			result.Failed = append(result.Failed, a.Name+"："+generateErr.Error())
		} else {
			result.Queued++
		}
	}
	for id := range requested {
		result.Failed = append(result.Failed, id+"：资产不存在")
	}
	return result, nil
}
