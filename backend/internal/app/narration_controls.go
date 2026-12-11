package app

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"
)

type NarrationSettingsRequest struct {
	ExpectedRevision int64                   `json:"expectedRevision"`
	Settings         model.NarrationSettings `json:"settings"`
	Name             *string                 `json:"name"`
	Style            *string                 `json:"style"`
	AspectRatio      *string                 `json:"aspectRatio"`
}

type NarrationRunRequest struct {
	ExpectedRevision int64  `json:"expectedRevision"`
	Scope            string `json:"scope"`
}

type NarrationInboxItem struct {
	ID           string `json:"id"`
	EpisodeID    string `json:"episodeId"`
	EpisodeTitle string `json:"episodeTitle"`
	Kind         string `json:"kind"`
	Stage        string `json:"stage"`
	Title        string `json:"title"`
	Message      string `json:"message"`
	TaskID       string `json:"taskId,omitempty"`
	JobID        string `json:"jobId,omitempty"`
	TargetID     string `json:"targetId,omitempty"`
	Revision     int64  `json:"revision"`
}

type NarrationCounts struct {
	Queued         int `json:"queued"`
	Running        int `json:"running"`
	Failed         int `json:"failed"`
	AwaitingReview int `json:"awaitingReview"`
}

type NarrationWorkbench struct {
	Project  *model.NarrationProject  `json:"project"`
	Episodes []model.NarrationEpisode `json:"episodes"`
	Inbox    []NarrationInboxItem     `json:"inbox"`
	Counts   NarrationCounts          `json:"counts"`
	Jobs     []model.NarrationJob     `json:"jobs"`
}

func normalizeNarrationProject(p *model.NarrationProject) {
	if p.Settings.ReviewMode == "" || p.Settings.ReviewMode == "step" {
		p.Settings.ReviewMode = "every"
	}
	p.Settings.Assets = p.Settings.Assets.Normalized()
	if p.Settings.Models == nil {
		p.Settings.Models = map[string]model.NarrationModelChoice{}
	}
	if p.Settings.Concurrency == 0 {
		p.Settings.Concurrency = 2
	}
}

func narrationSettingsError(err error) error {
	if errors.Is(err, repository.ErrNarrationSettingsRevision) {
		return &AppError{Status: 409, Code: 409, Message: err.Error(), Reason: "narration_settings_revision_conflict"}
	}
	if errors.Is(err, repository.ErrNarrationPaused) {
		return &AppError{Status: 409, Code: 409, Message: err.Error(), Reason: "narration_paused"}
	}
	return narrationError(err)
}

func narrationChoicePresent(choice model.NarrationModelChoice) bool {
	return choice.LogicalModelID != "" || choice.Model != "" || stringValue(choice.Config["channelId"]) != ""
}

func narrationChoiceFor(p *model.NarrationProject, d *NarrationDetail, kind, target string) model.NarrationModelChoice {
	key := kind
	if step := narrationTextStep(kind); step != "" {
		if choice := p.Settings.Models[step+"Text"]; narrationChoicePresent(choice) {
			return choice
		}
		key = "text"
	}
	if kind == "image" {
		for _, asset := range d.Assets {
			if asset.ID == target {
				if special := p.Settings.Models[asset.Kind+"Image"]; narrationChoicePresent(special) {
					return special
				}
				break
			}
		}
	}
	return p.Settings.Models[key]
}

func (s *Service) validateNarrationSettings(user string, settings *model.NarrationSettings, aspectRatio string) error {
	if err := s.validateNarrationSteps(user, settings); err != nil {
		return err
	}
	if settings.Models == nil {
		settings.Models = map[string]model.NarrationModelChoice{}
	}
	if settings.Concurrency < 1 || settings.Concurrency > 4 {
		return BadAuthRequest("同时生成数必须为 1–4")
	}
	capabilities := map[string]string{"text": "text", "bibleText": "text", "scriptText": "text", "promptText": "text", "image": "image", "video": "video", "characterImage": "image", "sceneImage": "image", "propImage": "image"}
	allowedConfig := map[string]bool{"channelId": true, "model": true, "videoSeconds": true, "videoResolution": true, "imageResolution": true, "resolution": true, "reasoningEffort": true}
	for key, choice := range settings.Models {
		if capabilities[key] == "" {
			return BadAuthRequest("未知的制作模型类型")
		}
		if !narrationChoicePresent(choice) {
			delete(settings.Models, key)
			continue
		}
		if len(choice.LogicalModelID) > 80 || len(choice.Model) > 160 || utf8.RuneCountInString(choice.Label) > 180 {
			return BadAuthRequest("模型设置字段过长")
		}
		for k, value := range choice.Config {
			if !allowedConfig[k] {
				return BadAuthRequest("模型设置包含不支持的参数：" + k)
			}
			switch value.(type) {
			case string, float64, int, int64, bool:
			default:
				return BadAuthRequest("模型参数必须为普通值")
			}
			if len(fmt.Sprint(value)) > 180 {
				return BadAuthRequest("模型参数过长")
			}
		}
		if choice.LogicalModelID != "" {
			if choice.Provider != "" || choice.Model != "" || choice.Config["channelId"] != nil || choice.Config["model"] != nil {
				return BadAuthRequest("逻辑模型不能同时指定渠道模型")
			}
		} else if choice.Provider != "system" || choice.Model == "" || stringValue(choice.Config["channelId"]) == "" || stringValue(choice.Config["model"]) != choice.Model {
			return BadAuthRequest("请选择完整的系统渠道模型")
		}
	}
	if len(settings.Models) == 0 {
		return nil
	}
	access, err := s.userGroupAccess(user)
	if err != nil {
		return err
	}
	catalog, err := s.ModelCatalog(access, nil)
	if err != nil {
		return err
	}
	var logical []PublicLogicalModel
	for _, choice := range settings.Models {
		if choice.LogicalModelID != "" {
			logical, err = s.PublicLogicalModels(access, nil)
			break
		}
	}
	if err != nil {
		return err
	}
	for key, choice := range settings.Models {
		valid := false
		ratio := aspectRatio
		if capabilities[key] == "image" {
			ratio = "16:9"
			if key == "characterImage" {
				ratio = settings.Assets.CharacterRatio
			}
		}
		for _, m := range logical {
			if m.ID == choice.LogicalModelID && m.Capability == capabilities[key] && m.Available {
				if err := narrationAspectIssue(m.CapabilitySpec, ratio); err != nil {
					return err
				}
				valid = true
			}
		}
		if choice.LogicalModelID == "" {
			for _, c := range catalog.Channels {
				if c.ID == stringValue(choice.Config["channelId"]) {
					for _, m := range c.Models {
						if m.ModelKey == choice.Model && m.Capability == capabilities[key] && m.Available {
							var config ModelCapabilityConfig
							if err := json.Unmarshal([]byte(narrationJSON(m.CapabilityConfig)), &config); err != nil {
								return err
							}
							spec, err := CapabilitySpecFromModelCapabilityConfig(&config, m.Capability)
							if err != nil {
								return err
							}
							if err := narrationAspectIssue(spec, ratio); err != nil {
								return err
							}
							valid = true
						}
					}
				}
			}
		}
		if !valid {
			return InvalidModelSelection("所选" + map[string]string{"text": "文本", "image": "图片", "video": "视频"}[capabilities[key]] + "模型已不可用或无权使用，请重新选择")
		}
	}
	models := DramaModels{}
	if choice := settings.Models["video"]; narrationChoicePresent(choice) && settings.Storyboard != nil {
		if _, err := s.narrationRuleVideoSeconds(choice.LogicalModelID, choice.Config, 1, settings.Storyboard); err != nil {
			return err
		}
	}
	for _, kind := range []string{"character", "scene", "prop"} {
		choice := settings.Models[kind+"Image"]
		if !narrationChoicePresent(choice) {
			choice = settings.Models["image"]
		}
		converted := DramaModelChoice{LogicalModelID: choice.LogicalModelID, ChannelID: stringValue(choice.Config["channelId"]), ModelKey: choice.Model}
		switch kind {
		case "character":
			models.CharacterImage = converted
		case "scene":
			models.SceneImage = converted
		case "prop":
			models.PropImage = converted
		}
	}
	if choice := settings.Models["video"]; narrationChoicePresent(choice) && (settings.VideoResolution != "" || settings.VideoContinuity == "scene_tail") {
		profile, err := s.dramaVideoProfile(DramaModelChoice{LogicalModelID: choice.LogicalModelID, ChannelID: stringValue(choice.Config["channelId"]), ModelKey: choice.Model})
		if err != nil {
			return err
		}
		if settings.VideoContinuity == "scene_tail" && !profile.supportsTailFrame() {
			return BadAuthRequest("当前视频模型不支持同场景续接")
		}
		if screen := profile.screen(aspectRatio, settings.VideoResolution); screen.Issue != "" {
			return BadAuthRequest(screen.Issue)
		}
	}
	return s.validateDramaImageSettings(models, settings.Assets)
}

func narrationAspectIssue(spec CapabilitySpec, ratio string) error {
	// 图片在 validateDramaImageSettings 中按参考图种类、画幅与分辨率换算后校验，
	// 不能把比例字符串直接与模型声明的像素尺寸比较。
	if spec.Capability != "video" {
		return nil
	}
	match := MatchCapability(spec, ModelRequestIntent{Capability: spec.Capability, Options: map[string]any{"size": ratio}})
	for _, issue := range match.Issues {
		if issue.Name == "size" || issue.Name == "aspectRatio" {
			return BadAuthRequest("所选" + map[string]string{"image": "图片", "video": "视频"}[spec.Capability] + "模型不支持当前 " + ratio + " 画幅")
		}
	}
	return nil
}

func (s *Service) SaveNarrationSettings(user, id string, req NarrationSettingsRequest) (*NarrationWorkbench, error) {
	p, err := s.narrationOwnedProject(user, id)
	if err != nil {
		return nil, err
	}
	if p.Revision != req.ExpectedRevision {
		return nil, narrationSettingsError(repository.ErrNarrationSettingsRevision)
	}
	if req.Name != nil {
		p.Name = strings.TrimSpace(*req.Name)
	}
	if req.Style != nil {
		p.Style = *req.Style
	}
	if req.AspectRatio != nil {
		p.AspectRatio = *req.AspectRatio
	}
	if p.Name == "" || utf8.RuneCountInString(p.Name) > 160 || len(p.Style) > 6000 {
		return nil, BadAuthRequest("作品名称或风格长度无效")
	}
	if p.AspectRatio != "16:9" && p.AspectRatio != "9:16" && p.AspectRatio != "1:1" {
		return nil, BadAuthRequest("画幅无效")
	}
	if err = s.validateNarrationSettings(user, &req.Settings, p.AspectRatio); err != nil {
		return nil, err
	}
	p.Settings = req.Settings
	if err = s.repo.UpdateNarrationProjectSettings(p, req.ExpectedRevision); err != nil {
		return nil, narrationSettingsError(err)
	}
	return s.NarrationWorkbench(user, id)
}

func narrationTaskSlot(kind, target string) string { return kind + ":" + target }
func narrationJobSlot(episode string, revision int64, kind, target string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%s:%d:%s:%s", episode, revision, kind, target))))
}
func narrationStage(kind string) string {
	if kind == "image" {
		return "assets"
	}
	if kind == "video" {
		return "studio"
	}
	return "copy"
}
func narrationKindLabel(kind string) string {
	return map[string]string{"assets": "资产提取", "plan": "分镜拆分", "prompts": "视频提示词", "image": "参考图", "video": "镜头视频"}[kind]
}

func narrationLatestTasks(d *NarrationDetail) map[string]NarrationTaskView {
	out := map[string]NarrationTaskView{}
	for _, row := range d.Tasks {
		if row.Revision != d.Episode.Revision {
			continue
		}
		key := narrationTaskSlot(row.Kind, row.TargetID)
		if _, found := out[key]; !found {
			out[key] = row
		}
	}
	return out
}

func (s *Service) NarrationWorkbench(user, id string) (*NarrationWorkbench, error) {
	p, err := s.narrationOwnedProject(user, id)
	if err != nil {
		return nil, err
	}
	normalizeNarrationProject(p)
	episodes, err := s.repo.NarrationEpisodes(user, id)
	if err != nil {
		return nil, err
	}
	jobs, err := s.repo.NarrationJobs(id)
	if err != nil {
		return nil, err
	}
	out := &NarrationWorkbench{Project: p, Episodes: episodes, Inbox: []NarrationInboxItem{}, Jobs: jobs}
	for _, e := range episodes {
		d, err := s.NarrationEpisode(user, e.ID)
		if err != nil {
			return nil, err
		}
		base := NarrationInboxItem{EpisodeID: e.ID, EpisodeTitle: e.Title, Revision: e.Revision}
		if !d.NeedsReview && len(d.Shots) > 0 {
			ready := true
			finished := true
			for _, shot := range d.Shots {
				ready = ready && (shot.VideoPrompt != "" || shot.ResourceID != "") && shot.PromptStatus != "review"
				finished = finished && shot.ResourceID != ""
			}
			if ready && !finished && !narrationMediaAllowed(p, d, "video") {
				item := base
				item.ID = "media-review:" + e.ID
				item.Kind = "review"
				item.Stage = "copy"
				item.Title = "本集待生成"
				item.Message = "开始生成本集所需参考图与镜头视频"
				if narrationNeedsApproval(p, d) {
					item.ID = "episode-review:" + e.ID
					item.Title = "本集待审阅"
					item.Message = "核对分镜和视频提示词后，通过本集审阅"
				}
				out.Inbox = append(out.Inbox, item)
				out.Counts.AwaitingReview++
			}
			if ready && finished && d.hasCurrentFinal() && p.Settings.ReviewMode == "sample" && e.ID == episodes[0].ID && !d.SampleApproved {
				item := base
				item.ID = "sample-review:" + e.ID
				item.Kind = "review"
				item.Stage = "final"
				item.Title = "首集样片待确认"
				item.Message = "确认本集样片后继续其他集"
				out.Inbox = append(out.Inbox, item)
				out.Counts.AwaitingReview++
			}
		}
		latest := narrationLatestTasks(d)
		for _, row := range d.Tasks {
			if row.Task != nil && (row.Task.Status == model.TaskStatusQueued || row.Task.Status == model.TaskStatusRunning) {
				out.Counts.Running++
			}
		}
		if d.NeedsReview {
			item := base
			item.ID, item.Kind, item.Stage, item.Title, item.Message = "review:"+e.ID, "review", "copy", "字幕更新待复核", "确认分镜与当前 SRT 一致后继续制作"
			out.Inbox = append(out.Inbox, item)
			out.Counts.AwaitingReview++
		}
		pendingSlots := map[string]bool{}
		for _, job := range jobs {
			if job.EpisodeID != e.ID || job.Revision != e.Revision || job.Status == "stale" {
				continue
			}
			key := narrationTaskSlot(job.Kind, job.TargetID)
			if row, ok := latest[key]; ok && row.RequestKey != fmt.Sprintf("%s:%d", job.ID, job.Attempt) && row.CreatedAt.After(job.UpdatedAt) {
				continue
			}
			if job.Status == "queued" || job.Status == "dispatching" {
				pendingSlots[key] = true
				out.Counts.Queued++
				if job.Status == "dispatching" && job.Error != "" {
					item := base
					item.ID, item.Kind, item.Stage, item.Title, item.Message, item.JobID = "submission:"+job.ID, "review", narrationStage(job.Kind), "任务提交待确认", job.Error, job.ID
					out.Inbox = append(out.Inbox, item)
					out.Counts.AwaitingReview++
				}
			} else if job.Status == "failed" && job.TaskID == "" {
				pendingSlots[key] = true
				item := base
				item.ID, item.Kind, item.Stage, item.Title, item.Message, item.JobID, item.TargetID = "job:"+job.ID, "failed", narrationStage(job.Kind), narrationKindLabel(job.Kind)+"提交失败", job.Error, job.ID, job.TargetID
				out.Inbox = append(out.Inbox, item)
				out.Counts.Failed++
			}
		}
		for key, row := range latest {
			if row.Applied || row.Task == nil || pendingSlots[key] {
				continue
			}
			item := base
			item.ID, item.Stage, item.TaskID, item.TargetID = "task:"+row.TaskID, narrationStage(row.Kind), row.TaskID, row.TargetID
			switch row.Task.Status {
			case model.TaskStatusFailed, model.TaskStatusCancelled:
				item.Kind, item.Title, item.Message = "failed", narrationKindLabel(row.Kind)+"未完成", row.Task.Error
				if item.Message == "" {
					item.Message = "生成任务已取消，可以重试"
				}
				out.Inbox = append(out.Inbox, item)
				out.Counts.Failed++
			case model.TaskStatusSucceeded:
				item.Kind, item.Title, item.Message = "result", narrationKindLabel(row.Kind)+"结果待保存", "结果保存后才算完成；若持续未完成，请检查结果及字幕复核状态"
				if row.ApplyError != "" {
					item.Title, item.Message = narrationKindLabel(row.Kind)+"回写失败", row.ApplyError
				}
				out.Inbox = append(out.Inbox, item)
				out.Counts.AwaitingReview++
			}
		}
	}
	sort.Slice(out.Inbox, func(i, j int) bool { return out.Inbox[i].ID < out.Inbox[j].ID })
	return out, nil
}

func (s *Service) SetNarrationRunning(user, id string, req NarrationRunRequest, running bool) (*NarrationWorkbench, error) {
	p, err := s.narrationOwnedProject(user, id)
	if err != nil {
		return nil, err
	}
	if p.Revision != req.ExpectedRevision {
		return nil, narrationSettingsError(repository.ErrNarrationSettingsRevision)
	}
	if running {
		episodes, err := s.repo.NarrationEpisodes(user, id)
		if err != nil {
			return nil, err
		}
		if len(episodes) == 0 {
			return nil, BadAuthRequest("请先上传本集 SRT")
		}
		for _, e := range episodes {
			d, err := s.NarrationEpisode(user, e.ID)
			if err != nil {
				return nil, err
			}
			for _, candidate := range narrationCandidates(d) {
				if !narrationChoicePresent(narrationChoiceFor(p, d, candidate.kind, candidate.target)) {
					return nil, BadAuthRequest("请先设置" + narrationKindLabel(candidate.kind) + "使用的模型")
				}
			}
		}
	}
	if err = s.repo.SetNarrationRunning(user, id, req.ExpectedRevision, running, running); err != nil {
		return nil, narrationSettingsError(err)
	}
	return s.NarrationWorkbench(user, id)
}

func newNarrationJob(p *model.NarrationProject, d *NarrationDetail, kind, target string) model.NarrationJob {
	choice := narrationChoiceFor(p, d, kind, target)
	req := NarrationGenerationRequest{Revision: d.Episode.Revision, Kind: kind, TargetID: target, LogicalModelID: choice.LogicalModelID, Provider: choice.Provider, Model: choice.Model, Config: choice.Config}
	return model.NarrationJob{ID: newID(), ProjectID: p.ID, EpisodeID: d.Episode.ID, SlotKey: narrationJobSlot(d.Episode.ID, d.Episode.Revision, kind, target), Revision: d.Episode.Revision, Kind: kind, TargetID: target, Status: "queued", Attempt: 1, RequestJSON: narrationJSON(req), CreatedAt: time.Now(), UpdatedAt: time.Now()}
}

func (s *Service) RetryFailedNarration(user, id string, req NarrationRunRequest) (*NarrationWorkbench, error) {
	p, err := s.narrationOwnedProject(user, id)
	if err != nil {
		return nil, err
	}
	if p.Revision != req.ExpectedRevision {
		return nil, narrationSettingsError(repository.ErrNarrationSettingsRevision)
	}
	if req.Scope == "" {
		req.Scope = "all"
	}
	kindForScope := map[string]string{"all": "", "images": "image", "videos": "video", "plan": "plan"}
	kind, valid := kindForScope[req.Scope]
	if !valid {
		return nil, BadAuthRequest("重试范围无效")
	}
	episodes, err := s.repo.NarrationEpisodes(user, id)
	if err != nil {
		return nil, err
	}
	existing, err := s.repo.NarrationJobs(id)
	if err != nil {
		return nil, err
	}
	retry := []model.NarrationJob{}
	for _, e := range episodes {
		d, err := s.NarrationEpisode(user, e.ID)
		if err != nil {
			return nil, err
		}
		latest := narrationLatestTasks(d)
		seen := map[string]bool{}
		for _, job := range existing {
			if job.EpisodeID != e.ID || job.Revision != e.Revision {
				continue
			}
			key := narrationTaskSlot(job.Kind, job.TargetID)
			if job.Status == "queued" || job.Status == "dispatching" {
				seen[key] = true
				continue
			}
			if job.Status == "failed" && job.TaskID == "" && (kind == "" || kind == job.Kind) {
				if row, ok := latest[key]; ok && row.Task != nil && (row.Task.Status == model.TaskStatusQueued || row.Task.Status == model.TaskStatusRunning || row.Task.Status == model.TaskStatusSucceeded) {
					continue
				}
				if narrationTargetExists(d, job.Kind, job.TargetID) {
					next := newNarrationJob(p, d, job.Kind, job.TargetID)
					next.Regenerate = true
					next.RequestJSON = job.RequestJSON
					retry = append(retry, next)
					seen[key] = true
				}
			}
		}
		for key, row := range latest {
			if seen[key] || row.Applied || row.Task == nil || (kind != "" && kind != row.Kind) || (row.Task.Status != model.TaskStatusFailed && row.Task.Status != model.TaskStatusCancelled) || !narrationTargetExists(d, row.Kind, row.TargetID) {
				continue
			}
			job := newNarrationJob(p, d, row.Kind, row.TargetID)
			job.Regenerate = true
			// The latest project selection wins. Without one, retain the original
			// public task's sanitized model configuration for a faithful retry.
			if !narrationChoicePresent(narrationChoiceFor(p, d, row.Kind, row.TargetID)) {
				rawTask, readErr := s.repo.TaskForUser(user, row.TaskID)
				if readErr != nil {
					return nil, readErr
				}
				var input struct {
					Config map[string]any `json:"config"`
				}
				if json.Unmarshal([]byte(rawTask.InputJSON), &input) != nil {
					return nil, BadAuthRequest("原任务参数无法读取，请先设置模型")
				}
				choice := model.NarrationModelChoice{LogicalModelID: row.Task.LogicalModelID, Provider: row.Task.Provider, Model: row.Task.Model, Config: narrationSafeRetryConfig(input.Config)}
				if choice.LogicalModelID != "" {
					choice.Provider, choice.Model = "", ""
					delete(choice.Config, "channelId")
					delete(choice.Config, "model")
				}
				job.RequestJSON = narrationJSON(NarrationGenerationRequest{Revision: e.Revision, Kind: row.Kind, TargetID: row.TargetID, LogicalModelID: choice.LogicalModelID, Provider: choice.Provider, Model: choice.Model, Config: choice.Config})
			}
			if row.Kind == "prompts" && row.TargetID == "" && len(row.TargetIDs) > 0 {
				raw, err := s.repo.TaskForUser(user, row.TaskID)
				if err != nil {
					return nil, err
				}
				var original struct {
					Protected bool              `json:"narrationIncludeProtected"`
					Bases     map[string]string `json:"narrationPromptBases"`
				}
				if err = json.Unmarshal([]byte(raw.InputJSON), &original); err != nil {
					return nil, err
				}
				var request NarrationGenerationRequest
				if err = json.Unmarshal([]byte(job.RequestJSON), &request); err != nil {
					return nil, err
				}
				request.IncludeProtected = original.Protected
				request.ExpectedStateHash = d.StateHash
				request.TargetIDs = []string{}
				for i, shot := range d.Shots {
					if base, ok := original.Bases[shot.ID]; ok && base == narrationDigest(narrationPromptBasis(d.NarrationState, i, d.Cues), shot.VideoPrompt, shot.PromptSource) && (shot.VideoPrompt == "" || shot.PromptSource == "ai" || original.Protected) {
						request.TargetIDs = append(request.TargetIDs, shot.ID)
					}
				}
				if len(request.TargetIDs) == 0 {
					continue
				}
				job.RequestJSON = narrationJSON(request)
			}
			retry = append(retry, job)
		}
	}
	if len(retry) == 0 {
		return s.NarrationWorkbench(user, id)
	}
	if err = s.repo.RetryNarrationJobs(user, id, req.ExpectedRevision, retry); err != nil {
		return nil, narrationSettingsError(err)
	}
	return s.NarrationWorkbench(user, id)
}
