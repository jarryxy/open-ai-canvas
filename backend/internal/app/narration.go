package app

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"gorm.io/gorm"
	"math"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
	"yingce/backend/internal/repository"
)

type NarrationProjectRequest struct {
	Name        string `json:"name"`
	Style       string `json:"style"`
	AspectRatio string `json:"aspectRatio"`
}
type NarrationSRTRequest struct {
	AnchorEpisodeID string `json:"anchorEpisodeId"`
	Position        string `json:"position"`
	Title           string `json:"title"`
	FileName        string `json:"fileName"`
	SRT             string `json:"srt"`
	Revision        int64  `json:"revision"`
}
type NarrationState struct {
	VideoTakes     map[string][]NarrationVideoTake `json:"videoTakes,omitempty"`
	Approved       bool                            `json:"approved"`
	Final          *NarrationFinal                 `json:"final,omitempty"`
	FinalHistory   []NarrationFinal                `json:"finalHistory,omitempty"`
	MediaReleased  bool                            `json:"mediaReleased"`
	SampleApproved bool                            `json:"sampleApproved"`
	AssetsPrepared bool                            `json:"assetsPrepared"`
	Assets         []narration.Asset               `json:"assets"`
	Shots          []narration.Shot                `json:"shots"`
	Cut            map[string]any                  `json:"cut"`
	NeedsReview    bool                            `json:"needsReview"`
}
type NarrationPromptEdit struct {
	TargetID    string  `json:"targetId"`
	VideoPrompt *string `json:"videoPrompt"`
}
type NarrationPatch struct {
	PromptEdit        *NarrationPromptEdit `json:"promptEdit,omitempty"`
	Rewrite           *NarrationRewrite    `json:"rewrite,omitempty"`
	VoiceSamples      map[string]string    `json:"voiceSamples,omitempty"`
	AssetSource       string               `json:"-"`
	VideoSource       string               `json:"-"`
	Revision          int64                `json:"revision"`
	ExpectedStateHash string               `json:"expectedStateHash"`
	Title             *string              `json:"title"`
	Assets            *[]narration.Asset   `json:"assets"`
	Shots             *[]narration.Shot    `json:"shots"`
	Cut               *map[string]any      `json:"cut"`
}
type NarrationTaskView struct {
	TargetIDs []string `json:"targetIds,omitempty"`
	model.NarrationTask
	Task    *model.Task         `json:"task,omitempty"`
	Billing *TaskBillingSummary `json:"billing"`
}
type NarrationDetail struct {
	VideoRequestSeconds   map[string]int64             `json:"videoRequestSeconds,omitempty"`
	VideoDialogueWarnings map[string]string            `json:"videoDialogueWarnings,omitempty"`
	MentionNames          map[string]map[string]string `json:"mentionNames,omitempty"`
	AssetOperation        *NarrationAssetBatchResult   `json:"assetOperation,omitempty"`
	RenderHash            string                       `json:"renderHash"`
	FinalStale            bool                         `json:"finalStale"`
	Episode               *model.NarrationEpisode      `json:"episode"`
	StateHash             string                       `json:"stateHash"`
	Cues                  []narration.Cue              `json:"cues"`
	Warnings              []string                     `json:"warnings"`
	NarrationState
	VideoPredecessors map[string]string            `json:"videoPredecessors,omitempty"`
	ContinuityPlan    map[string]narrationDecision `json:"continuityPlan,omitempty"`
	Tasks             []NarrationTaskView          `json:"tasks"`
}
type NarrationGenerationRequest struct {
	queuedSoundMode     string
	videoJobID          string
	videoParentID       *string
	batchItemID         string
	TargetIDs           []string `json:"targetIds,omitempty"`
	IncludeProtected    bool     `json:"includeProtected,omitempty"`
	UseCurrentPrompt    bool     `json:"useCurrentPrompt,omitempty"`
	RewriteMode         string   `json:"rewriteMode,omitempty"`
	checkReferencesOnly bool
	Preview             bool           `json:"-"`
	FillMissing         bool           `json:"fillMissing,omitempty"`
	Instruction         string         `json:"instruction,omitempty"`
	ExpectedStateHash   string         `json:"expectedStateHash,omitempty"`
	ExpectedSoundMode   string         `json:"expectedSoundMode,omitempty"`
	Revision            int64          `json:"revision"`
	Kind                string         `json:"kind"`
	TargetID            string         `json:"targetId"`
	LogicalModelID      string         `json:"logicalModelId"`
	Provider            string         `json:"provider"`
	Model               string         `json:"model"`
	Config              map[string]any `json:"config"`
	IdempotencyKey      string         `json:"idempotencyKey"`
}

func narrationError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, repository.ErrNarrationRevision) {
		return &AppError{Status: 409, Code: 409, Message: err.Error()}
	}
	if errors.Is(err, narration.ErrAssetLocked) {
		return &AppError{Status: 409, Code: 409, Reason: "narration_asset_locked", Message: err.Error()}
	}
	if errors.Is(err, narration.ErrAssetLookLimit) {
		return BadAuthRequest(err.Error())
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &AppError{Status: 404, Code: 404, Message: "文案解说内容不存在或无权访问", Reason: "not_found"}
	}
	return err
}
func (s *Service) narrationOwnedProject(user, id string) (*model.NarrationProject, error) {
	v, err := s.repo.NarrationProject(user, id)
	if err == nil {
		normalizeNarrationProject(v)
	}
	return v, narrationError(err)
}
func (s *Service) narrationOwnedEpisode(user, id string) (*model.NarrationEpisode, error) {
	v, err := s.repo.NarrationEpisode(user, id)
	return v, narrationError(err)
}
func narrationState(e *model.NarrationEpisode) NarrationState {
	state := NarrationState{Assets: []narration.Asset{}, Shots: []narration.Shot{}, Cut: map[string]any{}}
	_ = json.Unmarshal([]byte(e.StateJSON), &state)
	if state.Assets == nil {
		state.Assets = []narration.Asset{}
	}
	if state.Shots == nil {
		state.Shots = []narration.Shot{}
	}
	if state.Cut == nil {
		state.Cut = map[string]any{}
	}
	cues, _, _ := narration.ParseSRT(e.SRT)
	normalizeNarrationShots(&state, cues)
	refreshNarrationReviews(&state, cues)
	return state
}
func narrationJSON(v any) string { b, _ := json.Marshal(v); return string(b) }

type NarrationProjectListItem struct {
	model.NarrationProject
	CoverResourceIDs  []string `json:"coverResourceIds,omitempty"`
	EpisodeCount      int      `json:"episodeCount"`
	DoneCount         int      `json:"doneCount"`
	SpentMicrocredits int64    `json:"spentMicrocredits"`
	HeldMicrocredits  int64    `json:"heldMicrocredits"`
}

func (s *Service) NarrationProjects(user string) ([]NarrationProjectListItem, error) {
	projects, err := s.repo.NarrationProjects(user)
	if err != nil {
		return nil, err
	}
	out := make([]NarrationProjectListItem, 0, len(projects))
	ids := make([]string, 0, len(projects))
	for _, project := range projects {
		ids = append(ids, project.ID)
	}
	episodes, err := s.repo.NarrationListEpisodes(user, ids)
	if err != nil {
		return nil, err
	}
	byProject := make(map[string][]model.NarrationEpisode)
	for _, episode := range episodes {
		byProject[episode.ProjectID] = append(byProject[episode.ProjectID], episode)
	}
	totals, err := s.repo.NarrationBillingTotals(user, ids)
	if err != nil {
		return nil, err
	}
	billing := make(map[string]repository.NarrationBillingTotal)
	for _, total := range totals {
		billing[total.ProjectID] = total
	}
	for i := range projects {
		normalizeNarrationProject(&projects[i])
		item := NarrationProjectListItem{NarrationProject: projects[i]}
		item.EpisodeCount = len(byProject[item.ID])
		item.SpentMicrocredits = billing[item.ID].SpentMicrocredits
		item.HeldMicrocredits = billing[item.ID].HeldMicrocredits
		for _, episode := range byProject[item.ID] {
			var state NarrationState
			if err := json.Unmarshal([]byte(episode.StateJSON), &state); err != nil {
				return nil, err
			}
			state = narrationState(&episode)
			narrationUpgradeFinal(&projects[i], &episode, &state)
			if state.Final != nil && state.Final.ResourceID != "" && !state.NeedsReview && state.Final.RenderHash == narrationRenderHash(&projects[i], &episode, state) {
				item.DoneCount++
			}
		}
		var assets []narration.Asset
		if projects[i].AssetsJSON != "" {
			if err := json.Unmarshal([]byte(projects[i].AssetsJSON), &assets); err != nil {
				return nil, err
			}
		}
		for _, asset := range assets {
			if asset.Kind == "character" && asset.ResourceID != "" {
				item.CoverResourceIDs = append(item.CoverResourceIDs, asset.ResourceID)
				if len(item.CoverResourceIDs) == 4 {
					break
				}
			}
		}
		out = append(out, item)
	}
	return out, nil
}
func (s *Service) SaveNarrationProject(user, id string, req NarrationProjectRequest) (*model.NarrationProject, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" || utf8.RuneCountInString(name) > 160 || len(req.Style) > 6000 {
		return nil, BadAuthRequest("作品名称必填且不超过 160 字，风格不超过 6000 字节")
	}
	if req.AspectRatio == "" {
		req.AspectRatio = "16:9"
	}
	if req.AspectRatio != "16:9" && req.AspectRatio != "9:16" && req.AspectRatio != "1:1" {
		return nil, BadAuthRequest("画幅无效")
	}
	v := &model.NarrationProject{
		ID: newID(), UserID: user, Revision: 1, Status: "idle", CreatedAt: time.Now(),
		Settings: model.NarrationSettings{
			Models: map[string]model.NarrationModelChoice{}, Concurrency: 2, VideoContinuity: "smart", SoundMode: narrationSilent,
			Skills: map[string]*model.NarrationSkillRef{
				"bible":  narrationDefaultSkill(narrationSilent, "bible"),
				"script": narrationDefaultSkill(narrationSilent, "script"),
				"prompt": narrationDefaultSkill(narrationSilent, "prompt"),
			},
		},
	}
	if id != "" {
		var err error
		v, err = s.narrationOwnedProject(user, id)
		if err != nil {
			return nil, err
		}
		if v.AspectRatio != req.AspectRatio && len(v.Settings.Models) > 0 {
			if err = s.validateNarrationSettings(user, &v.Settings, req.AspectRatio); err != nil {
				return nil, err
			}
		}
	}
	v.Name, v.Style, v.AspectRatio, v.UpdatedAt = name, req.Style, req.AspectRatio, time.Now()
	if id != "" {
		if err := s.repo.UpdateNarrationProjectIdentity(v); err != nil {
			return nil, err
		}
		return s.narrationOwnedProject(user, id)
	}
	return v, s.repo.SaveNarrationProject(v)
}
func (s *Service) NarrationProject(user, id string) (any, error) {
	p, err := s.narrationOwnedProject(user, id)
	if err != nil {
		return nil, err
	}
	episodes, err := s.repo.NarrationEpisodes(user, id)
	return map[string]any{"project": p, "episodes": episodes}, err
}
func (s *Service) DeleteNarrationProject(user, id string) error {
	if _, err := s.narrationOwnedProject(user, id); err != nil {
		return err
	}
	episodes, err := s.repo.NarrationEpisodes(user, id)
	if err != nil {
		return err
	}
	if len(episodes) > 0 {
		return BadAuthRequest("请先删除作品内的集")
	}
	return s.repo.DeleteNarrationProject(user, id)
}
func (s *Service) CreateNarrationEpisode(user, project string, req NarrationSRTRequest) (*NarrationDetail, error) {
	if _, err := s.narrationOwnedProject(user, project); err != nil {
		return nil, err
	}
	if (req.AnchorEpisodeID == "" && req.Position != "") || (req.AnchorEpisodeID != "" && req.Position != "before" && req.Position != "after") {
		return nil, BadAuthRequest("请指定有效的插入位置")
	}
	if req.AnchorEpisodeID != "" {
		anchor, err := s.narrationOwnedEpisode(user, req.AnchorEpisodeID)
		if err != nil {
			return nil, err
		}
		if anchor.ProjectID != project {
			return nil, BadAuthRequest("插入位置不属于当前作品")
		}
	}
	cues, _, err := narration.ParseSRT(req.SRT)
	if err != nil {
		return nil, BadAuthRequest(err.Error())
	}
	name := filepath.Base(strings.TrimSpace(req.FileName))
	if name == "." || !strings.EqualFold(filepath.Ext(name), ".srt") || len(name) > 255 {
		return nil, BadAuthRequest("请选择有效的 SRT 文件")
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = strings.TrimSuffix(name, filepath.Ext(name))
	}
	if utf8.RuneCountInString(title) > 160 {
		return nil, BadAuthRequest("集名称过长")
	}
	e := &model.NarrationEpisode{ID: newID(), UserID: user, ProjectID: project, Title: title, FileName: name, Revision: 1, DurationMs: narration.Duration(cues), SRT: req.SRT, StateJSON: narrationJSON(NarrationState{Assets: []narration.Asset{}, Shots: []narration.Shot{}, Cut: map[string]any{}}), CreatedAt: time.Now(), UpdatedAt: time.Now()}
	if err = s.repo.CreateNarrationEpisode(e, req.AnchorEpisodeID, req.Position); err != nil {
		return nil, narrationError(err)
	}
	return s.NarrationEpisode(user, e.ID)
}
func (s *Service) NarrationEpisode(user, id string) (*NarrationDetail, error) {
	e, err := s.narrationOwnedEpisode(user, id)
	if err != nil {
		return nil, err
	}
	cues, warnings, err := narration.ParseSRT(e.SRT)
	if err != nil {
		return nil, err
	}
	rows, err := s.repo.NarrationTasks(id)
	if err != nil {
		return nil, err
	}
	out := &NarrationDetail{Episode: e, StateHash: fmt.Sprintf("%x", sha256.Sum256([]byte(e.StateJSON))), Cues: cues, Warnings: warnings, NarrationState: narrationState(e), Tasks: []NarrationTaskView{}}
	project, err := s.narrationOwnedProject(user, e.ProjectID)
	if err != nil {
		return nil, err
	}
	narrationUpgradeFinal(project, e, &out.NarrationState)
	pool := make(map[string]narration.Asset, len(out.Assets))
	for _, a := range out.Assets {
		pool[a.ID] = a
	}
	out.MentionNames = make(map[string]map[string]string, len(out.Shots))
	out.ContinuityPlan = make(map[string]narrationDecision, len(out.Shots))
	out.VideoPredecessors = map[string]string{}
	video := project.Settings.Models["video"]
	if len(out.Shots) > 0 && narrationChoicePresent(video) {
		if selectSeconds, resolveErr := s.narrationDurationSelector(video); resolveErr == nil {
			out.VideoRequestSeconds = make(map[string]int64, len(out.Shots))
			for _, shot := range out.Shots {
				seconds, _ := selectSeconds.forVideo(shot, project.Settings)
				out.VideoRequestSeconds[shot.ID] = seconds
				if warning := narrationDialogueWarning(project.Settings.SoundMode, shot, seconds); warning != "" {
					if out.VideoDialogueWarnings == nil {
						out.VideoDialogueWarnings = make(map[string]string)
					}
					out.VideoDialogueWarnings[shot.ID] = warning
				}
			}
		}
	}
	var profile *dramaVideoProfile
	if len(out.Shots) > 1 {
		profile = s.narrationProjectProfile(project)
	}
	for i, shot := range out.Shots {
		smart := narrationDecideAt(out.NarrationState, i, "smart")
		decision := smart
		if mode := firstNonEmpty(shot.Continuity, project.Settings.VideoContinuity); mode != "smart" {
			decision = narrationDecideAt(out.NarrationState, i, mode)
		}
		if profile != nil {
			smart = smart.forModel(*profile)
			decision = decision.forModel(*profile)
		}
		out.ContinuityPlan[shot.ID] = smart
		if decision.previous != nil {
			out.VideoPredecessors[shot.ID] = decision.previous.ID
		}
		out.MentionNames[shot.ID] = narrationMentionNames(shot, pool)
	}
	out.RenderHash = narrationRenderHash(project, e, out.NarrationState)
	out.FinalStale = out.Final != nil && (out.NeedsReview || out.Final.RenderHash != out.RenderHash)
	for i := range rows {
		row := &rows[i]
		if row.TaskID == "" {
			if task, recoverErr := s.repo.RecoverNarrationTask(user, id, row.RequestKey); recoverErr == nil {
				row.TaskID = task.ID
				if saveErr := s.repo.BindNarrationTask(row.ID, row.TaskID); saveErr != nil {
					return nil, saveErr
				}
			}
		}
	}
	tasks, err := s.repo.NarrationEpisodeTasks(user, id)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]*model.Task, len(tasks))
	var billable, missing []string
	for i := range tasks {
		task := &tasks[i]
		byID[task.ID] = task
		if task.BillingOrderID != "" {
			billable = append(billable, task.ID)
		}
	}
	orders, err := s.repo.BillingOrdersByTaskIDs(user, billable)
	if err != nil {
		return nil, err
	}
	for i := range tasks {
		task := &tasks[i]
		if task.ProviderRequestID == "" {
			task.ProviderRequestID = strings.TrimSpace(orders[task.ID].ProviderRequestID)
			if task.ProviderRequestID == "" {
				missing = append(missing, task.ID)
			}
		}
	}
	providers, _ := s.repo.LatestProviderRequestIDsForTasks(missing)
	for _, row := range rows {
		view := NarrationTaskView{NarrationTask: row}
		raw := byID[row.TaskID]
		if raw != nil {
			if raw.ProviderRequestID == "" {
				raw.ProviderRequestID = providers[raw.ID]
			}
			view.Task = taskForOutput(*raw)
			if order, ok := orders[raw.ID]; ok {
				view.Billing = taskBillingSummary(order)
			}
		}
		task := view.Task
		if task != nil && row.Kind == "prompts" && row.TargetID == "" {
			var snapshot struct {
				Targets map[string]bool `json:"narrationPromptTargets"`
			}
			if json.Unmarshal([]byte(raw.InputJSON), &snapshot) == nil {
				for id := range snapshot.Targets {
					view.TargetIDs = append(view.TargetIDs, id)
				}
				sort.Strings(view.TargetIDs)
			}
		}
		out.Tasks = append(out.Tasks, view)
	}
	return out, nil
}
func (s *Service) NarrationSRT(user, id string) (string, string, error) {
	e, err := s.narrationOwnedEpisode(user, id)
	if err != nil {
		return "", "", err
	}
	return e.FileName, e.SRT, nil
}
func (s *Service) ReplaceNarrationSRT(user, id string, req NarrationSRTRequest) (*NarrationDetail, error) {
	e, err := s.narrationOwnedEpisode(user, id)
	if err != nil {
		return nil, err
	}
	if req.Revision != e.Revision {
		return nil, narrationError(repository.ErrNarrationRevision)
	}
	cues, _, err := narration.ParseSRT(req.SRT)
	if err != nil {
		return nil, BadAuthRequest(err.Error())
	}
	name := filepath.Base(req.FileName)
	if !strings.EqualFold(filepath.Ext(name), ".srt") || len(name) > 255 {
		return nil, BadAuthRequest("请选择 SRT 文件")
	}
	old, _, _ := narration.ParseSRT(e.SRT)
	if narrationJSON(old) == narrationJSON(cues) {
		e.SRT, e.FileName = req.SRT, name
		if err = s.repo.RenameNarrationSRT(e); err != nil {
			return nil, narrationError(err)
		}
		return s.NarrationEpisode(user, id)
	}
	state := narrationState(e)
	if narrationJSON(old) != narrationJSON(cues) {
		state.NeedsReview = len(state.Shots) > 0
		state.Approved, state.MediaReleased, state.SampleApproved = false, false, false
	}
	previous := e.StateJSON
	e.SRT, e.FileName, e.DurationMs, e.StateJSON, e.Released = req.SRT, name, narration.Duration(cues), narrationJSON(state), false
	if err = s.repo.UpdateNarrationEpisode(e, req.Revision, newID(), previous); err != nil {
		return nil, narrationError(err)
	}
	return s.NarrationEpisode(user, id)
}
func (s *Service) validateNarrationResources(user string, state NarrationState) error {
	check := func(id, kind string) error {
		if id == "" {
			return nil
		}
		r, err := s.repo.ResourceForUser(user, id)
		if err != nil {
			return BadAuthRequest("素材不存在或不属于当前用户")
		}
		if r.Status != model.ResourceStatusReady || (kind != "" && r.Kind != kind) {
			return BadAuthRequest("素材尚未就绪或媒体类型不符")
		}
		return nil
	}
	for _, a := range state.Assets {
		if a.VoiceProfileID != "" || a.VoiceSampleResourceID != "" {
			if a.Kind != "character" || a.ParentID != "" || a.VoiceProfileID == "" || a.VoiceSampleResourceID == "" {
				return BadAuthRequest("请为基础角色选择带样本的声音")
			}
			profile, err := s.repo.VoiceProfileForUser(user, a.VoiceProfileID)
			if err != nil || profile == nil || profile.SampleResourceID != a.VoiceSampleResourceID {
				return BadAuthRequest("声音样本与所选音色不匹配")
			}
			if err := check(a.VoiceSampleResourceID, "audio"); err != nil {
				return err
			}
		}
		if err := check(a.ResourceID, "image"); err != nil {
			return err
		}
	}
	for _, shot := range state.Shots {
		if err := check(shot.ResourceID, "video"); err != nil {
			return err
		}
	}
	var walk func(any) error
	walk = func(v any) error {
		switch x := v.(type) {
		case map[string]any:
			for k, item := range x {
				if strings.HasSuffix(strings.ToLower(k), "resourceid") {
					id, ok := item.(string)
					if !ok {
						return BadAuthRequest("资源 ID 格式无效")
					}
					kind := ""
					if k == "audioResourceId" {
						kind = "audio"
					}
					if err := check(id, kind); err != nil {
						return err
					}
				} else if err := walk(item); err != nil {
					return err
				}
			}
		case []any:
			for _, item := range x {
				if err := walk(item); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return walk(state.Cut)
}
func (s *Service) PatchNarrationEpisode(user, id string, req NarrationPatch) (*NarrationDetail, error) {
	e, err := s.narrationOwnedEpisode(user, id)
	if err != nil {
		return nil, err
	}
	if req.Revision != e.Revision {
		return nil, narrationError(repository.ErrNarrationRevision)
	}
	previous := e.StateJSON
	if req.ExpectedStateHash != "" && req.ExpectedStateHash != fmt.Sprintf("%x", sha256.Sum256([]byte(previous))) {
		return nil, &AppError{Status: 409, Code: 409, Reason: "narration_state_conflict", Message: "本集素材已更新，请重新载入后保存"}
	}
	project, err := s.narrationOwnedProject(user, e.ProjectID)
	if err != nil {
		return nil, err
	}
	state := narrationState(e)
	narrationUpgradeFinal(project, e, &state)
	if edit := req.PromptEdit; edit != nil {
		if req.ExpectedStateHash == "" || edit.TargetID == "" || edit.VideoPrompt == nil || req.Rewrite != nil || req.Title != nil || req.Assets != nil || req.Cut != nil || req.Shots != nil || req.VoiceSamples != nil {
			return nil, BadAuthRequest("请单独提交目标段提示词与当前内容摘要")
		}
		if state.NeedsReview {
			return nil, BadAuthRequest("请先确认本集分镜")
		}
		for i := range state.Shots {
			if state.Shots[i].ID == edit.TargetID {
				state.Shots[i].VideoPrompt = *edit.VideoPrompt
				req.Shots = &state.Shots
				break
			}
		}
		if req.Shots == nil {
			return nil, BadAuthRequest("目标段不存在")
		}
	}
	if req.Rewrite != nil {
		if err := req.validateRewrite(); err != nil {
			return nil, err
		}
		p, err := s.narrationOwnedProject(user, e.ProjectID)
		if err != nil {
			return nil, err
		}
		if _, err = s.checkNarrationRewrite(user, p, e, &state, *req.Rewrite); err != nil {
			return nil, err
		}
		detail, err := s.NarrationEpisode(user, id)
		if err != nil {
			return nil, err
		}
		for _, row := range narrationLatestTasks(detail) {
			if row.Applied {
				continue
			}
			if row.Task == nil || row.Task.Status == model.TaskStatusQueued || row.Task.Status == model.TaskStatusRunning || row.Task.Status == model.TaskStatusSucceeded {
				return nil, NewAppError(409, "本集仍有生成结果待写入，请稍后再采用候选")
			}
		}
	}
	if req.Title != nil {
		title := strings.TrimSpace(*req.Title)
		if title == "" || utf8.RuneCountInString(title) > 160 {
			return nil, BadAuthRequest("集名称无效")
		}
		e.Title = title
	}
	if len(req.VoiceSamples) > 0 {
		if req.Assets == nil {
			return nil, BadAuthRequest("请指定音色对应的角色")
		}
		matched := 0
		for i := range *req.Assets {
			a := &(*req.Assets)[i]
			sample, ok := req.VoiceSamples[a.ID]
			if !ok {
				continue
			}
			if sample == "" || a.Kind != "character" || a.ParentID != "" {
				return nil, BadAuthRequest("音色只能绑定到基础角色")
			}
			profile, err := s.resolveVoiceProfile(user, "", sample, a.Name+"的声音")
			if err != nil {
				return nil, err
			}
			a.VoiceProfileID, a.VoiceSampleResourceID = profile.ID, profile.SampleResourceID
			matched++
		}
		if matched != len(req.VoiceSamples) {
			return nil, BadAuthRequest("未找到音色对应的角色")
		}
	}
	if req.Assets != nil {
		if err := s.validateNarrationAssetEdits(user, e.ProjectID, *req.Assets); err != nil {
			return nil, err
		}
		state.Assets = *req.Assets
	}
	cues, _, _ := narration.ParseSRT(e.SRT)
	if req.Shots != nil {
		state.Shots = append([]narration.Shot(nil), (*req.Shots)...)
		before := narrationState(e)
		normalizeNarrationEdit(before, &state, cues, req)
		if err = s.recordNarrationVideoTakes(user, before, &state, firstNonEmpty(req.VideoSource, "uploaded"), ""); err != nil {
			return nil, err
		}
	}
	if req.Cut != nil {
		if err = s.validateNarrationCut(user, *req.Cut, e.DurationMs, false); err != nil {
			return nil, err
		}
		if narrationJSON(state.Cut) != narrationJSON(*req.Cut) {
			state.SampleApproved = false
		}
		state.Cut = *req.Cut
	}
	previousState := narrationState(e)
	if req.Shots == nil && (req.Rewrite != nil || req.Assets != nil) {
		normalizeNarrationEdit(previousState, &state, cues, req)
	}
	if req.Shots != nil || req.Rewrite != nil {
		s.bindNarrationEditedReferences(user, project, e, previousState, &state)
	}
	visualsChanged := req.Assets != nil && narrationJSON(narration.VisualAssets(previousState.Assets)) != narrationJSON(narration.VisualAssets(state.Assets))
	shotsChanged := (req.Shots != nil || req.Rewrite != nil) && narrationJSON(previousState.Shots) != narrationJSON(state.Shots)
	if visualsChanged || shotsChanged {
		if narrationPlanChanged(previousState, state) {
			e.Released = false
			state.Approved, state.MediaReleased = false, false
		}
		state.SampleApproved = false
		state.AssetsPrepared = true
	}
	if req.Shots != nil || req.Assets != nil {
		if err = narration.ValidatePlan(cues, state.Assets, state.Shots); err != nil {
			return nil, BadAuthRequest(err.Error())
		}
		if req.Shots != nil {
			state.NeedsReview = false
		}
	}
	if err = s.validateNarrationResources(user, state); err != nil {
		return nil, err
	}
	e.StateJSON = narrationJSON(state)
	// A local rewrite only marks the adopted take stale. Its actual tail is
	// unchanged until the user replaces the video, so leave neighbors alone.
	if req.Shots != nil || req.Assets != nil {
		if err = s.invalidateNarrationContinuations(user, previousState, &state); err != nil {
			return nil, err
		}
		refreshNarrationReviews(&state, cues)
		e.StateJSON = narrationJSON(state)
	}
	if len(e.StateJSON) > 2<<20 {
		return nil, BadAuthRequest("本集编辑数据过大")
	}
	if req.PromptEdit != nil {
		err = s.repo.SaveNarrationPrompt(e, previous, newID(), req.PromptEdit.TargetID)
		if errors.Is(err, repository.ErrNarrationPromptBusy) {
			return nil, NewAppError(409, "当前段仍有生成任务或本集有其他内容待写入，请刷新后重试")
		}
	} else {
		err = s.repo.UpdateNarrationEpisode(e, req.Revision, newID(), previous, firstNonEmpty(req.AssetSource, "上传或编辑"))
	}
	if err != nil {
		return nil, narrationError(err)
	}
	return s.NarrationEpisode(user, id)
}
func (s *Service) DeleteNarrationEpisode(user, id string) error {
	if _, err := s.narrationOwnedEpisode(user, id); err != nil {
		return err
	}
	rows, err := s.repo.NarrationTasks(id)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.TaskID == "" {
			return &AppError{Status: 409, Code: 409, Message: "任务提交状态尚待确认，请刷新任务状态后再删除"}
		}
		t, err := s.Task(user, row.TaskID)
		if err != nil {
			return err
		}
		if t.Status == model.TaskStatusQueued || t.Status == model.TaskStatusRunning {
			return BadAuthRequest("本集仍有生成任务，请先取消或等待完成")
		}
	}
	e, err := s.narrationOwnedEpisode(user, id)
	if err != nil {
		return err
	}
	jobs, err := s.repo.NarrationJobs(e.ProjectID)
	if err != nil {
		return err
	}
	p, err := s.narrationOwnedProject(user, e.ProjectID)
	if err != nil {
		return err
	}
	for _, job := range jobs {
		if job.EpisodeID == id && (job.Status == "dispatching" || (job.Status == "queued" && p.Status != "paused")) {
			return BadAuthRequest("本集仍有待派发任务，请先暂停作品并等待任务状态收敛")
		}
	}
	return s.repo.DeleteNarrationEpisode(user, id)
}

type narrationPreparedGeneration struct {
	promptTargets   map[string]bool
	Header          string                     `json:"header,omitempty"`
	Prompt          string                     `json:"prompt"`
	Mode            string                     `json:"mode"`
	Config          map[string]any             `json:"config"`
	References      []any                      `json:"references"`
	ReferenceAudios []any                      `json:"referenceAudios,omitempty"`
	Choice          model.NarrationModelChoice `json:"choice"`
}

func (s *Service) prepareNarrationGeneration(user string, p *model.NarrationProject, e *model.NarrationEpisode, state NarrationState, req NarrationGenerationRequest) (*narrationPreparedGeneration, error) {
	if req.Kind == "video" && req.ExpectedSoundMode != "" && req.ExpectedSoundMode != firstNonEmpty(p.Settings.SoundMode, narrationSilent) {
		return nil, &AppError{Status: 409, Code: 409, Reason: "narration_settings_revision_conflict", Message: "作品声音模式已改变，请刷新后重新核对请求和费用"}
	}
	var cues []narration.Cue
	if req.Kind != "image" {
		cues, _, _ = narration.ParseSRT(e.SRT)
	}
	config := map[string]any{}
	for key, value := range req.Config {
		config[key] = value
	}
	config["aspectRatio"] = p.AspectRatio
	config["size"] = p.AspectRatio
	prompt, mode, body := "", "", ""
	refs := []any{}
	var promptTargets map[string]bool
	var videoAssets []narrationVideoAsset
	var audios []any
	switch req.Kind {
	case "assets":
		mode = "text"
		prompt = narrationAssetDirection + "\n风格：" + p.Style + "。字幕：" + narrationJSON(cues)
		catalogue, err := s.repo.NarrationAssetCatalogue(user, p.ID)
		if err != nil {
			return nil, err
		}
		prompt += "。已有项目资产：" + narrationJSON(narrationVisuals(catalogue, nil, p.Settings.SoundMode))
	case "prompts":
		if utf8.RuneCountInString(req.Instruction) > 4000 {
			return nil, BadAuthRequest("修改要求不能超过 4000 字")
		}
		mode = "text"
		scope, err := narrationWritingScope(state, req.TargetID)
		if err != nil {
			return nil, err
		}
		if req.TargetIDs != nil {
			if len(req.TargetIDs) == 0 || req.TargetID != "" || req.FillMissing || req.ExpectedStateHash == "" {
				return nil, BadAuthRequest("请选择本次提示词更新范围并携带内容摘要")
			}
			promptTargets = make(map[string]bool, len(req.TargetIDs))
			shotsByID := map[string]narration.Shot{}
			for _, s := range state.Shots {
				shotsByID[s.ID] = s
			}
			for _, id := range req.TargetIDs {
				s, ok := shotsByID[id]
				if !ok || promptTargets[id] {
					return nil, BadAuthRequest("目标段不存在或重复")
				}
				if s.VideoPrompt != "" && s.PromptSource != "ai" && !req.IncludeProtected {
					return nil, BadAuthRequest("请求包含受保护的提示词，请明确选择后再更新")
				}
				promptTargets[id] = true
			}
			scope.missing = promptTargets
		} else if req.FillMissing {
			if req.TargetID != "" {
				return nil, BadAuthRequest("补全缺失提示词不能指定单段")
			}
			promptTargets = map[string]bool{}
			for _, shot := range state.Shots {
				if strings.TrimSpace(shot.VideoPrompt) == "" && shot.ResourceID == "" {
					promptTargets[shot.ID] = true
				}
			}
			if len(promptTargets) == 0 {
				return nil, BadAuthRequest("没有需要补全的提示词")
			}
			scope.missing = promptTargets
		} else if req.TargetID == "" && req.IdempotencyKey != "" {
			promptTargets = map[string]bool{}
			for _, shot := range state.Shots {
				if shot.ResourceID == "" && (shot.PromptStatus == "missing" || (shot.PromptStatus == "review" && shot.PromptSource == "ai")) {
					promptTargets[shot.ID] = true
				}
			}
			if len(promptTargets) == 0 {
				return nil, BadAuthRequest("没有需要更新的非保护正文，请明确选择目标段")
			}
			scope.missing = promptTargets
		}
		// Resolve the actual opening against the full timeline before limiting
		// resource checks to the target. A rewrite never needs adjacent media.
		scope.profile = s.narrationProjectProfile(p)
		prompt = scope.videoWritingPrompt(p, state, cues, req)
		if video := p.Settings.Models["video"]; narrationChoicePresent(video) && !req.Preview {
			profile, profileErr := s.dramaVideoProfile(DramaModelChoice{LogicalModelID: video.LogicalModelID, ChannelID: stringValue(video.Config["channelId"]), ModelKey: video.Model})
			if profileErr == nil && profile.PromptMaxChars > 0 {
				prompt += fmt.Sprintf("\n每段正文建议控制在 %d 字以内，给实发参考图和拍摄要求预留空间。优先保留人物身份、动作到位时刻、切点和道具可见面，先删重复环境与修饰语。", profile.PromptMaxChars*2/3)
			}
		}
		state.Shots = scope.targets
		if promptTargets != nil {
			state.Shots = nil
			for _, shot := range scope.targets {
				if promptTargets[shot.ID] {
					state.Shots = append(state.Shots, shot)
				}
			}
		}
	case "plan":
		mode = "text"
		prompt = narrationPlanDirection(p.Settings.SoundMode) + "\n风格：" + p.Style + "，画幅：" + p.AspectRatio + "。目标总时长（毫秒）：" + fmt.Sprint(e.DurationMs) + "。字幕：\n" + narrationJSON(cues)
	case "image":
		mode = "image"
		episodeAssets := state.Assets
		state = NarrationState{}
		for _, a := range episodeAssets {
			if a.ID == req.TargetID {
				if a.Locked {
					return nil, BadAuthRequest("资产已锁定，请先解除锁定")
				}
				if strings.TrimSpace(a.Description) == "" {
					return nil, BadAuthRequest("请先填写外观描述")
				}
				narrationImageParameters(p.Settings, a.Kind, a.Name, a.Description, firstNonEmpty(a.ImageStyle, p.Style), config)
				state.Assets = []narration.Asset{a}
				if a.ParentID != "" {
					parents, err := s.selectedNarrationAssets(user, p.ID, []string{a.ParentID}, false)
					if err != nil {
						return nil, err
					}
					if len(parents) != 1 || parents[0].Status != "ready" {
						return nil, BadAuthRequest("请先生成或上传角色本体参考图")
					}
					parent := parents[0]
					state.Assets = append(state.Assets, parent.Asset)
					refs = append(refs, map[string]any{"id": parent.ID, "name": parent.Name, "storageKey": "resource:" + parent.ResourceID})
				}
				prompt = buildNarrationAssetImagePrompt(p, a, state.Assets...)
				imageRequest := s.dramaImageRequestFor(DramaModelChoice{LogicalModelID: req.LogicalModelID, ChannelID: stringValue(config["channelId"]), ModelKey: req.Model}, stringValue(config["size"]), p.Settings.Assets.Normalized().ResolutionFor(a.Kind))
				if imageRequest.Issue != "" {
					return nil, BadAuthRequest(imageRequest.Issue)
				}
				imageRequest.apply(config)
				break
			}
		}
		prompt = strings.TrimSpace(prompt)
	case "video":
		if state.NeedsReview {
			return nil, BadAuthRequest("字幕已更新，请先重新确认分镜")
		}
		mode = "video"
		sceneRefs := map[string]bool{}
		assets := make(map[string]narration.Asset, len(state.Assets))
		for _, shot := range state.Shots {
			if shot.ID != req.TargetID {
				continue
			}
			if strings.TrimSpace(shot.VideoPrompt) == "" && !req.Preview {
				return nil, BadAuthRequest("请先填写本段视频提示词")
			}
			if !req.Preview && shot.PromptReferenceHash != "" && narrationReferencePlan(shot.PromptReferenceHash) != narrationLogicalReferences(shot, state.Assets) && narration.ValidateReferenceNumbers(shot.VideoPrompt, 0) != nil {
				return nil, BadAuthRequest("实发参考图顺序已变化，请先核对正文中的参考图编号")
			}
			if !req.Preview && shot.PromptStatus == "review" && !req.UseCurrentPrompt {
				return nil, BadAuthRequest("本段视频提示词待核对，请确认或更新正文")
			}
			if conflict := narrationSoundConflict(p.Settings.SoundMode, shot.VideoPrompt); conflict != "" {
				if !req.Preview {
					return nil, BadAuthRequest(conflict)
				}
				config["narrationSoundConflict"] = conflict
			}
			prompt = narrationVideoHeader(p, shot)
			{
				video := model.NarrationModelChoice{LogicalModelID: req.LogicalModelID, Model: req.Model, Config: config}
				selector, durationErr := s.narrationDurationSelector(video)
				if durationErr != nil {
					return nil, durationErr
				}
				seconds, durationErr := selector.forVideo(shot, p.Settings)
				if durationErr != nil {
					return nil, durationErr
				}
				config["videoSeconds"] = fmt.Sprint(seconds)
				if req.Preview {
					if warning := narrationDialogueWarning(p.Settings.SoundMode, shot, seconds); warning != "" {
						config["narrationDialogueWarning"] = warning
					}
				}
			}
			seconds, parseErr := strconv.ParseFloat(fmt.Sprint(config["videoSeconds"]), 64)
			if parseErr != nil || math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds*1000 < float64(shot.EndMs-shot.StartMs) {
				return nil, BadAuthRequest("生成时长不能短于镜头计划时长")
			}
			referenceIDs := narration.VideoReferenceIDs(shot)
			for _, a := range state.Assets {
				assets[a.ID] = a
			}
			// Explicit references can include off-screen characters or style samples.
			visible := shot
			visible.ReferenceAssetIDs = nil
			onScreen := make(map[string]bool)
			for _, id := range narration.ShotAssetIDs(visible) {
				onScreen[id] = true
			}
			hasCharacter, hasProp := false, false
			for _, id := range narration.ShotAssetIDs(shot) {
				a, ok := assets[id]
				if !ok {
					continue
				}
				hasCharacter = hasCharacter || (onScreen[id] && a.Kind == "character")
				hasProp = hasProp || (onScreen[id] && a.Kind == "prop")
				name := narrationAssetIdentity(a, assets)
				if !onScreen[id] {
					name = "仅作参考，不增加出镜主体：" + name
				}
				videoAssets = append(videoAssets, narrationVideoAsset{id: a.ID, label: fmt.Sprintf("\n%s（%s）", name, a.ID), description: strings.TrimSpace(a.Description)})
			}
			if hasCharacter && p.Settings.SoundMode != narrationAudible {
				prompt += "\n仅正文明确发言的人物在对应时段做无声嘴型，其余人物保持沉默，不对镜口播。"
			}
			if hasProp {
				prompt += "\n仅在正文要求辨认道具时，让镜头正对待辨认的一面。本人查看时从其视线一侧取景，避开手指遮挡和反光，特征清晰后稳住。多视图只呈现同一件实物。"
			}
			for _, aid := range referenceIDs {
				a := assets[aid]
				if a.ResourceID == "" {
					continue
				}
				resource, resourceErr := s.repo.ResourceForUser(user, a.ResourceID)
				if resourceErr != nil {
					return nil, resourceErr
				}
				name := narrationAssetIdentity(a, assets)
				sceneRefs[a.ID] = a.Kind == "scene"
				refs = append(refs, map[string]any{"id": a.ID, "name": name, "type": resource.MimeType, "mimeType": resource.MimeType, "storageKey": "resource:" + resource.ID, "bytes": resource.Size, "width": resource.Width, "height": resource.Height})
			}
			break
		}
		config["videoGenerateAudio"] = strconv.FormatBool(p.Settings.SoundMode == narrationAudible)
		operation, nextRefs, videoErr := s.narrationVideoSettings(user, p, state, req, config, refs)
		if videoErr != nil {
			return nil, videoErr
		}
		refs = nextRefs
		for _, shot := range state.Shots {
			if shot.ID == req.TargetID {
				if !req.Preview && !narrationActualReferencesMatch(shot, refs) {
					return nil, BadAuthRequest("实发参考图顺序已变化，请先修改正文中的图号")
				}
				if err := narration.ValidateReferenceNumbers(shot.VideoPrompt, len(refs)); err != nil && !req.Preview {
					return nil, BadAuthRequest(err.Error())
				}
				body = narrationRenderMentions(shot, assets, refs, p.Settings.SoundMode)
				if p.Settings.SoundMode == narrationAudible {
					voices, samples, err := s.narrationVideoVoices(user, req, shot, assets, operation, len(refs) > 0)
					if err != nil {
						return nil, err
					}
					prompt += voices
					audios = samples
				}
			}
		}
		for i, raw := range refs {
			if ref, ok := raw.(map[string]any); ok {
				name := firstNonEmpty(stringValue(ref["name"]), "上一同场景段尾帧")
				if sceneRefs[stringValue(ref["id"])] {
					name += "（参考环境布局、光线和色调，保持正文景别，不扩大取景）"
				}
				prompt += fmt.Sprintf("\n参考图%d：%s。", i+1, name)
			}
		}
		config["narrationOperation"] = operation
		if p.Settings.VideoResolution != "" {
			config["videoResolution"] = p.Settings.VideoResolution
		}
	default:
		return nil, BadAuthRequest("生成步骤无效")
	}
	if strings.TrimSpace(prompt) == "" {
		return nil, BadAuthRequest("请先填写有效的素材或镜头提示词")
	}
	if req.Kind == "plan" {
		prompt += "\n时间合同：严格以 SRT 的 startMs/endMs 为准，不按动作长度自行累加时间，不按模型生成档位延长时间轴。cueIds 必须原样引用输入字幕且与镜头时间有交集；分组切点使用下一组首条字幕开始时间，同一字幕可在其实际区间内拆镜；首镜从 0 开始，末镜结束必须等于目标总时长。"
		prompt += "\n" + narrationPlanAssets + "\n已确认资产：" + narrationJSON(narrationVisuals(state.Assets, nil, p.Settings.SoundMode))
		var grouping narrationGrouping
		if choice := p.Settings.Models["video"]; narrationChoicePresent(choice) {
			profile, profileErr := s.dramaVideoProfile(DramaModelChoice{LogicalModelID: choice.LogicalModelID, ChannelID: stringValue(choice.Config["channelId"]), ModelKey: choice.Model})
			if profileErr != nil {
				return nil, profileErr
			}
			prompt += "\n视频模型可请求时长（秒）：" + narrationJSON(profile.Durations) + "。每镜必须有能完整覆盖它的可用档位，同时遵守生成时长规则。"
			grouping = narrationGroupingFor(narrationStoryboard(p.Settings.Storyboard), profile, p.Settings.ReferenceLimit)
		}
		prompt += grouping.guide()
	}
	if req.Kind != "image" {
		prompt = narrationWorkflowPrompt(p.Settings, req.Kind, prompt)
	}
	var err error
	prompt, err = s.narrationWritingPrompt(user, p.Settings, req.Kind, prompt, config)
	if err != nil {
		return nil, err
	}
	if err = s.validateNarrationResources(user, state); err != nil {
		return nil, err
	}
	header := ""
	if req.Kind == "video" {
		prompt += narrationContinuity(p, state, req.TargetID).direction(stringValue(config["narrationContinuity"]))
		const ending = "\n动作和表演以拍摄正文为准。\n拍摄正文："
		limit, _ := config["narrationPromptMaxChars"].(int)
		available := math.MaxInt
		if limit > 0 {
			available = limit - utf8.RuneCountInString(prompt+ending) - 2 - max(utf8.RuneCountInString(body), limit*2/3)
		}
		header = prompt + narrationVideoDescriptions(videoAssets, refs, available) + ending
		prompt = header + "\n\n" + body
		if !req.Preview && limit > 0 && utf8.RuneCountInString(prompt) > limit {
			return nil, BadAuthRequest(fmt.Sprintf("本段完整视频提示词超过模型上限 %d 字，请精简正文或减少参考素材", limit))
		}
	}
	return &narrationPreparedGeneration{promptTargets: promptTargets, Header: header, Prompt: prompt, Mode: mode, Config: config, References: refs, ReferenceAudios: audios, Choice: model.NarrationModelChoice{LogicalModelID: req.LogicalModelID, Provider: req.Provider, Model: req.Model, Config: map[string]any{"channelId": config["channelId"]}}}, nil
}

func (s *Service) CreateNarrationTask(user, id string, req NarrationGenerationRequest) (*model.Task, error) {
	return s.createNarrationTask(user, id, req, req.TargetID != "" && (req.Kind == "video" || req.Kind == "prompts"))
}

func (s *Service) createNarrationTask(user, id string, req NarrationGenerationRequest, runWhilePaused bool) (*model.Task, error) {
	e, err := s.narrationOwnedEpisode(user, id)
	if err != nil {
		return nil, err
	}
	p, err := s.narrationOwnedProject(user, e.ProjectID)
	if err != nil {
		return nil, err
	}
	if req.queuedSoundMode != "" {
		previous := p.Settings.SoundMode
		p.Settings.SoundMode = req.queuedSoundMode
		applyNarrationSound(&p.Settings, previous)
	}
	return s.createNarrationEpisodeTask(user, p, e, req, runWhilePaused)
}

func (s *Service) createNarrationEpisodeTask(user string, p *model.NarrationProject, e *model.NarrationEpisode, req NarrationGenerationRequest, runWhilePaused bool) (*model.Task, error) {
	return s.createNarrationTaskFromSnapshot(user, p, e, req, runWhilePaused, "")
}

func (s *Service) createNarrationTaskFromSnapshot(user string, p *model.NarrationProject, e *model.NarrationEpisode, req NarrationGenerationRequest, runWhilePaused bool, assetSnapshot string) (*model.Task, error) {
	if e.ProjectID != p.ID || e.Revision != req.Revision {
		return nil, narrationError(repository.ErrNarrationRevision)
	}
	id := e.ID
	requestHash := fmt.Sprintf("%x", sha256.Sum256([]byte(narrationJSON(req))))
	var state NarrationState
	if assetSnapshot != "" {
		var asset narration.Asset
		if err := json.Unmarshal([]byte(assetSnapshot), &asset); err != nil {
			return nil, err
		}
		state.Assets = []narration.Asset{asset}
	} else if req.Kind == "image" {
		var snapshot struct {
			Assets []narration.Asset `json:"assets"`
		}
		if err := json.Unmarshal([]byte(e.StateJSON), &snapshot); err != nil {
			return nil, err
		}
		state.Assets = snapshot.Assets
	} else {
		state = narrationState(e)
	}
	if req.ExpectedStateHash != "" && req.ExpectedStateHash != fmt.Sprintf("%x", sha256.Sum256([]byte(e.StateJSON))) {
		return nil, BadAuthRequest("本集素材已更新，请刷新后重试")
	}
	if req.LogicalModelID == "" && req.Provider == "" && req.Model == "" {
		choice := narrationChoiceFor(p, &NarrationDetail{NarrationState: state}, req.Kind, req.TargetID)
		req.LogicalModelID, req.Provider, req.Model = choice.LogicalModelID, choice.Provider, choice.Model
		merged := map[string]any{}
		for key, value := range choice.Config {
			merged[key] = value
		}
		for key, value := range req.Config {
			merged[key] = value
		}
		req.Config = merged
	}
	if req.Kind != "prompts" && req.TargetIDs != nil {
		return nil, BadAuthRequest("只有提示词任务可以选择批量目标")
	}
	if req.UseCurrentPrompt && (req.Kind != "video" || !runWhilePaused || req.TargetID == "" || req.ExpectedStateHash == "") {
		return nil, BadAuthRequest("仅手动单段生成可确认使用当前版本提示词")
	}
	if strings.TrimSpace(req.IdempotencyKey) == "" || len(req.IdempotencyKey) > 100 {
		return nil, BadAuthRequest("生成请求需要有效的幂等标识")
	}
	// Catalogue submissions allocate a new key on the server. Only caller-supplied
	// keys can replay an earlier submission; the claim still enforces uniqueness.
	if assetSnapshot == "" {
		row, err := s.repo.NarrationTaskForRequest(id, req.IdempotencyKey)
		if err != nil {
			return nil, err
		}
		if row != nil {
			if row.Revision != req.Revision || row.Kind != req.Kind || row.TargetID != req.TargetID || row.RequestHash != requestHash {
				return nil, BadAuthRequest("幂等标识已用于其他生成请求")
			}
			if row.TaskID != "" {
				return s.Task(user, row.TaskID)
			}
			if recovered, recoverErr := s.repo.RecoverNarrationTask(user, id, row.RequestKey); recoverErr == nil {
				row.TaskID = recovered.ID
				if err = s.repo.BindNarrationTask(row.ID, row.TaskID); err != nil {
					return nil, err
				}
				return s.Task(user, row.TaskID)
			}
			return nil, &AppError{Status: 409, Code: 409, Message: "该生成请求正在提交，请稍后刷新"}
		}
	}
	prepared, err := s.prepareNarrationGeneration(user, p, e, state, req)
	if err != nil {
		return nil, err
	}
	prompt, mode, config, refs := prepared.Prompt, prepared.Mode, prepared.Config, prepared.References
	link := model.NarrationTask{ID: newID(), EpisodeID: id, Revision: e.Revision, Kind: req.Kind, TargetID: req.TargetID, RequestKey: req.IdempotencyKey, RequestHash: requestHash, CreatedAt: time.Now()}
	if p.Status == "paused" && !runWhilePaused {
		return nil, narrationSettingsError(repository.ErrNarrationPaused)
	}
	if req.Kind == "plan" && !state.AssetsPrepared {
		return nil, BadAuthRequest("请先提取并采用资产")
	}
	snapshot := repository.NarrationAdmissionSnapshot{BatchItemID: req.batchItemID, StateJSON: e.StateJSON, AssetJSON: assetSnapshot, PromptTargets: prepared.promptTargets, Concurrency: p.Settings.Concurrency, VideoJobID: req.videoJobID}
	if assetSnapshot != "" && state.Assets[0].ParentID != "" {
		snapshot.EpisodeUpdatedAt = &e.UpdatedAt
	}
	if err = s.repo.ClaimNarrationTaskForProject(&link, user, p.ID, runWhilePaused, snapshot); err != nil {
		if errors.Is(err, repository.ErrNarrationConcurrency) {
			return nil, &AppError{Status: 409, Code: 409, Reason: "narration_concurrency", Message: err.Error()}
		}
		if errors.Is(err, repository.ErrNarrationPaused) {
			return nil, narrationSettingsError(err)
		}
		if errors.Is(err, repository.ErrNarrationRevision) {
			if req.videoJobID != "" {
				return nil, &AppError{Status: 409, Code: 409, Reason: "narration_admission_changed", Message: err.Error()}
			}
			return nil, narrationError(err)
		}
		return nil, &AppError{Status: 409, Code: 409, Message: "生成请求已提交，请刷新任务状态"}
	}
	input := map[string]any{"mode": mode, "prompt": prompt, "config": config, "metadata": map[string]any{"source": "narration", "narrationEpisodeId": id, "narrationRevision": e.Revision, "narrationRequestKey": req.IdempotencyKey, "kind": req.Kind, "targetId": req.TargetID}, "referenceImages": refs}
	input["narrationSoundMode"] = firstNonEmpty(p.Settings.SoundMode, narrationSilent)
	if req.Kind == "image" {
		for _, a := range state.Assets {
			if a.ID == req.TargetID {
				input["narrationAssetVersion"] = a.Version
			}
		}
	}
	if req.Kind == "video" {
		if len(prepared.ReferenceAudios) > 0 {
			input["referenceAudios"] = prepared.ReferenceAudios
		}
		versions := map[string]int64{}
		for _, shot := range state.Shots {
			if shot.ID == req.TargetID {
				for _, id := range narration.ShotAssetIDs(shot) {
					for _, a := range state.Assets {
						if a.ID == id {
							versions[id] = a.Version
						}
					}
				}
			}
		}
		input["narrationAssetVersions"] = versions
	}
	buildNarrationTextSnapshot(p, e, state, req, prepared.promptTargets).attach(input, req.IncludeProtected)
	if options, ok := config["textOptions"]; ok {
		input["textOptions"] = options
		delete(config, "textOptions")
	}
	create := s.CreateTask
	if s.narrationTaskHook != nil {
		create = s.narrationTaskHook
	}
	operation := stringValue(config["narrationOperation"])
	delete(config, "narrationOperation")
	delete(config, "narrationContinuity")
	delete(config, "narrationContinuityReason")
	if predecessor, ok := config["narrationPredecessor"]; ok {
		input["narrationPredecessor"] = predecessor
		delete(config, "narrationPredecessor")
	}
	if req.Kind == "video" {
		input["narrationVideoSourceHash"] = narrationDigest(prompt, operation, refs, req.LogicalModelID, req.Provider, req.Model, config, input["narrationPredecessor"])
		if len(prepared.ReferenceAudios) > 0 {
			input["narrationVideoSourceHash"] = narrationDigest(input["narrationVideoSourceHash"], prepared.ReferenceAudios)
		}
	}
	task, err := create(user, CreateTaskRequest{Type: "canvas_" + mode, Operation: operation, Prompt: prompt, Provider: req.Provider, Model: req.Model, LogicalModelID: req.LogicalModelID, Input: input})
	if err != nil {
		_ = s.repo.RemoveNarrationClaim(link.ID)
		return nil, err
	}
	if err = s.repo.BindNarrationTask(link.ID, task.ID); err != nil {
		return nil, err
	}
	return task, nil
}

type narrationDurationSelector func(minimum int64) (int64, error)

// 一次读取模型声明，整集卡片、单段预览和任务提交共用同一选档逻辑。
func (s *Service) narrationDurationSelector(choice model.NarrationModelChoice) (narrationDurationSelector, error) {
	if logicalID := choice.LogicalModelID; logicalID != "" {
		m, err := s.repo.LogicalModel(logicalID)
		if err != nil {
			return nil, err
		}
		revision, err := s.repo.LogicalModelRevision(m.ActiveRevisionID)
		if err != nil {
			return nil, err
		}
		var spec CapabilitySpec
		if err = json.Unmarshal([]byte(revision.CapabilitySpecJSON), &spec); err != nil {
			return nil, err
		}
		d, ok := spec.Options["videoSeconds"]
		if !ok {
			return nil, BadAuthRequest("视频模型未声明可用时长")
		}
		return func(minimum int64) (int64, error) { return logicalNarrationSeconds(d, minimum) }, nil
	}
	channel, modelKey := stringValue(choice.Config["channelId"]), choice.Model
	if channel == "" || modelKey == "" {
		return nil, InvalidModelSelection("缺少视频模型或渠道信息，请重新选择视频模型")
	}
	row, err := s.repo.ChannelModelByKey(channel, modelKey)
	if err != nil {
		return nil, InvalidModelSelection("视频模型不存在")
	}
	capability, err := normalizedChannelModelCapability(row, s.protocolRegistry())
	if err != nil {
		return nil, err
	}
	if capability == nil || capability.Video == nil {
		return nil, InvalidModelSelection("模型未声明视频能力")
	}
	return func(minimum int64) (int64, error) { return channelNarrationSeconds(capability.Video.Duration, minimum) }, nil
}

func logicalNarrationSeconds(d OptionConstraint, minimum int64) (int64, error) {
	selected := int64(0)
	for _, value := range d.Values {
		seconds, err := strconv.ParseFloat(fmt.Sprint(value), 64)
		if err == nil && !math.IsNaN(seconds) && !math.IsInf(seconds, 0) && seconds >= float64(minimum) && (selected == 0 || int64(seconds) < selected) {
			selected = int64(seconds)
		}
	}
	if len(d.Values) == 0 && d.Min != nil && d.Max != nil {
		step := float64(1)
		if d.Step != nil && *d.Step > 0 {
			step = *d.Step
		}
		value := *d.Min
		if value < float64(minimum) {
			value += math.Ceil((float64(minimum)-value)/step) * step
		}
		if value <= *d.Max && value >= float64(minimum) {
			selected = int64(math.Ceil(value))
		}
	}
	if selected < minimum {
		return 0, BadAuthRequest("镜头时长超出模型能力，请拆分镜头或更换模型")
	}
	return selected, nil
}

func channelNarrationSeconds(d VideoDurationConfig, minimum int64) (int64, error) {
	var selected int64
	if d.Selection == "enum" {
		for _, value := range d.Values {
			if int64(value) >= minimum && (selected == 0 || int64(value) < selected) {
				selected = int64(value)
			}
		}
	} else if d.Min > 0 && d.Max >= d.Min {
		step := int64(max(d.Step, 1))
		selected = int64(d.Min)
		if minimum > selected {
			selected += ((minimum - selected + step - 1) / step) * step
		}
		if selected > int64(d.Max) {
			selected = 0
		}
	}
	if selected == 0 {
		return 0, BadAuthRequest("镜头时长超出模型能力，请拆分镜头或更换模型")
	}
	return selected, nil
}

// 旧任务完成时曾丢弃目标快照。只能从原请求恢复空稿范围，不能用模型返回的 ID 授权写入。
func (s *Service) recoverNarrationPromptTargets(prompt string, project *model.NarrationProject, state NarrationState, cues []narration.Cue) (map[string]bool, error) {
	const marker = "\n目标段："
	failure := BadAuthRequest("无法核对原任务的目标段或分镜内容，请重新选择未撰写的片场")
	_, raw, ok := strings.Cut(prompt, marker)
	if !ok || strings.Contains(raw, marker) {
		return nil, failure
	}
	var shots []struct {
		ID string `json:"id"`
	}
	if json.NewDecoder(strings.NewReader(raw)).Decode(&shots) != nil || len(shots) == 0 {
		return nil, failure
	}
	targets := make(map[string]bool, len(shots))
	for _, shot := range shots {
		if shot.ID == "" || targets[shot.ID] {
			return nil, failure
		}
		targets[shot.ID] = true
	}
	for _, shot := range state.Shots {
		if targets[shot.ID] && (strings.TrimSpace(shot.VideoPrompt) != "" || shot.ResourceID != "") {
			return nil, failure
		}
	}
	// 比对系统生成的整段上下文，包括字幕、资产、段内切镜和相邻接戏信息。
	scope := narrationWritingContext{targets: state.Shots, missing: targets, profile: s.narrationProjectProfile(project)}
	expected := scope.videoWritingPrompt(project, state, cues, NarrationGenerationRequest{})
	if !strings.Contains(prompt, expected+"\n") && !strings.HasSuffix(prompt, expected) {
		return nil, failure
	}
	return targets, nil
}

func (s *Service) ApplyNarrationTask(user, id, taskID string, revision int64) (*NarrationDetail, error) {
	return s.applyNarrationTask(user, id, taskID, revision, false)
}

func (s *Service) applyNarrationTask(user, id, taskID string, revision int64, requireLatest bool) (detail *NarrationDetail, applyErr error) {
	e, err := s.narrationOwnedEpisode(user, id)
	if err != nil {
		return nil, err
	}
	binding, err := s.repo.NarrationTaskBinding(id, taskID)
	if err != nil {
		return nil, err
	}
	if binding == nil {
		return nil, BadAuthRequest("任务不属于本集")
	}
	// The scheduler only needs confirmation of the write. The HTTP caller also
	// needs the updated editor state.
	afterApply := func() (*NarrationDetail, error) {
		if requireLatest {
			return nil, nil
		}
		return s.NarrationEpisode(user, id)
	}
	if binding.Applied {
		return afterApply()
	}
	if e.Revision != revision || binding.Revision != revision {
		return nil, narrationError(repository.ErrNarrationRevision)
	}
	task, err := s.Task(user, taskID)
	if err != nil {
		return nil, err
	}
	if task.Status != model.TaskStatusSucceeded {
		return nil, BadAuthRequest("任务尚未成功完成")
	}
	defer func() {
		if applyErr != nil {
			if saveErr := s.repo.SetNarrationApplyError(binding.ID, applyErr.Error()); saveErr != nil {
				applyErr = errors.Join(applyErr, saveErr)
			}
		}
	}()
	var result map[string]any
	if json.Unmarshal([]byte(task.ResultJSON), &result) != nil {
		return nil, BadAuthRequest("任务结果格式无效")
	}
	state := narrationState(e)
	project, projectErr := s.narrationOwnedProject(user, e.ProjectID)
	if projectErr != nil {
		return nil, projectErr
	}
	narrationUpgradeFinal(project, e, &state)
	cues, _, _ := narration.ParseSRT(e.SRT)
	change := repository.NarrationResult{TaskID: taskID, RequireLatest: requireLatest}
	if narrationExportKind(binding.Kind) {
		var snapshot narrationTextSnapshot
		if binding.Kind != "assets" {
			raw, readErr := s.repo.TaskForUser(user, taskID)
			if readErr != nil {
				return nil, readErr
			}
			if raw.InputJSON != "" && json.Unmarshal([]byte(raw.InputJSON), &snapshot) != nil {
				return nil, BadAuthRequest("无法核对任务范围")
			}
			if binding.Kind == "prompts" && binding.TargetID == "" && snapshot.Targets == nil && snapshot.Bases == nil && raw.InputJSON != "" {
				snapshot.Targets, err = s.recoverNarrationPromptTargets(raw.Prompt, project, state, cues)
				if err != nil {
					return nil, err
				}
			}
		}
		text := strings.TrimSpace(stringValue(result["text"]))
		text = strings.TrimPrefix(strings.TrimPrefix(text, "```json"), "```")
		text = strings.TrimSuffix(strings.TrimSpace(text), "```")
		if err = s.prepareNarrationTextResult(user, project, e, state, binding.Kind, binding.TargetID, text, snapshot, &change); err != nil {
			return nil, err
		}
	} else {
		resourceID := dramaTaskResource(task)
		if resourceID == "" {
			return nil, BadAuthRequest("任务未返回已保存的媒体资源")
		}
		found := false
		if binding.Kind == "image" {
			for i := range state.Assets {
				if state.Assets[i].ID == binding.TargetID {
					if state.Assets[i].Locked {
						return nil, BadAuthRequest("资产已锁定，未覆盖当前参考图")
					}
					var captured struct {
						Version *int64 `json:"narrationAssetVersion"`
					}
					rawTask, readErr := s.repo.TaskForUser(user, taskID)
					if readErr != nil {
						return nil, readErr
					}
					if json.Unmarshal([]byte(rawTask.InputJSON), &captured) == nil && captured.Version != nil && *captured.Version != state.Assets[i].Version {
						return nil, BadAuthRequest("资产已修改，旧任务结果未覆盖当前版本")
					}
					project, err := s.narrationOwnedProject(user, e.ProjectID)
					if err != nil {
						return nil, err
					}
					ratio := "16:9"
					if state.Assets[i].Kind == "character" {
						ratio = project.Settings.Assets.Normalized().CharacterRatio
					}
					if err := s.productionImageResultIssue(user, resourceID, ratio); err != nil {
						return nil, err
					}
					state.Assets[i].ResourceID = resourceID
					found = true
					break
				}
			}
		} else {
			for i := range state.Shots {
				if state.Shots[i].ID == binding.TargetID {
					raw, readErr := s.repo.TaskForUser(user, taskID)
					if readErr != nil {
						return nil, readErr
					}
					var input map[string]any
					_ = json.Unmarshal([]byte(raw.InputJSON), &input)
					var captured struct {
						Versions map[string]int64 `json:"narrationAssetVersions"`
					}
					if json.Unmarshal([]byte(raw.InputJSON), &captured) == nil && captured.Versions != nil {
						for _, a := range state.Assets {
							if version, ok := captured.Versions[a.ID]; ok && version != a.Version {
								return nil, BadAuthRequest("镜头引用的资产已修改，旧视频结果未覆盖当前版本")
							}
						}
					}
					if frozen := stringValue(input["narrationPredecessor"]); frozen != "" && !narrationSameTailDependency(frozen, narrationPreviousShot(state, binding.TargetID)) {
						return nil, BadAuthRequest("前镜头已变化，请重新生成续接视频")
					}
					state.SampleApproved = false
					state.Shots[i].ResourceID = resourceID
					state.Shots[i].SourceInMs = 0
					if trims, ok := state.Cut["trims"].(map[string]any); ok {
						delete(trims, binding.TargetID)
					}
					state.Shots[i].AssetsStale = false
					state.Shots[i].VideoSourceHash, state.Shots[i].VideoReviewHash = "", ""
					found = true
					break
				}
			}
		}
		if !found {
			return nil, BadAuthRequest("任务目标已不存在")
		}
		if err = s.finishNarrationResult(user, project, e, state, binding.Kind, cues, false, &change); err != nil {
			return nil, err
		}
	}
	if err = s.repo.ApplyNarrationResult(e, change); err != nil {
		return nil, narrationError(err)
	}
	return afterApply()
}
