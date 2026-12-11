package app

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"time"
	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
)

type NarrationVideoTake struct {
	TailDependency    *string `json:"tailDependency,omitempty"`
	SourceHash        string  `json:"sourceHash,omitempty"`
	IntentHash        string  `json:"intentHash,omitempty"`
	ReviewHash        string  `json:"reviewHash,omitempty"`
	Model             string  `json:"model,omitempty"`
	ContentDurationMs int64   `json:"contentDurationMs,omitempty"`
	ID                string  `json:"id"`
	ResourceID        string  `json:"resourceId"`
	Source            string  `json:"source"`
	TaskID            string  `json:"taskId,omitempty"`
	DurationMs        int64   `json:"durationMs"`
	CreatedAt         string  `json:"createdAt"`
}

func (s *Service) narrationStudioSource(user, id string, req NarrationGenerationRequest) (*model.NarrationProject, *model.NarrationEpisode, error) {
	e, err := s.narrationOwnedEpisode(user, id)
	if err != nil {
		return nil, nil, err
	}
	if e.Revision != req.Revision || req.ExpectedStateHash == "" || req.ExpectedStateHash != fmt.Sprintf("%x", sha256.Sum256([]byte(e.StateJSON))) {
		return nil, nil, BadAuthRequest("本集已更新，请刷新后重试")
	}
	p, err := s.narrationOwnedProject(user, e.ProjectID)
	return p, e, err
}

// The studio edits a candidate through its normal text task. This read only
// prepares the same directing context, without running a task or adopting it.
func (s *Service) PrepareNarrationPromptRewrite(user, id string, req NarrationGenerationRequest) (map[string]string, error) {
	p, e, err := s.narrationStudioSource(user, id, req)
	if err != nil {
		return nil, err
	}
	if req.TargetID == "" {
		return nil, BadAuthRequest("请选择要修改的目标段")
	}
	if req.RewriteMode == "smart" || req.RewriteMode == "redesign" {
		return s.prepareNarrationDirectionRewrite(user, p, e, req)
	}
	if req.RewriteMode != "" && req.RewriteMode != "prompt" {
		return nil, BadAuthRequest("请选择有效的本段修改范围")
	}
	prepared, err := s.prepareNarrationGeneration(user, p, e, narrationState(e), NarrationGenerationRequest{
		Kind: "prompts", TargetID: req.TargetID, Preview: true,
	})
	if err != nil {
		return nil, err
	}
	return map[string]string{"prompt": prepared.Prompt, "thinkingLevel": firstNonEmpty(p.Settings.TextThinking["prompt"], ThinkingIntentAuto)}, nil
}

// Preparation and submission use the same protocol builder without creating a task.
func (s *Service) PrepareNarrationStudio(user, id string, req NarrationGenerationRequest) (*narrationPreparedGeneration, error) {
	p, e, err := s.narrationStudioSource(user, id, req)
	if err != nil {
		return nil, err
	}
	state := narrationState(e)
	found := false
	for _, shot := range state.Shots {
		if shot.ID == req.TargetID {
			found = true
		}
	}
	if req.Kind != "video" || !found {
		return nil, BadAuthRequest("视频生成目标不存在")
	}
	if req.LogicalModelID == "" && req.Model == "" && req.Provider == "" {
		choice := narrationChoiceFor(p, &NarrationDetail{NarrationState: state}, req.Kind, req.TargetID)
		req.LogicalModelID, req.Provider, req.Model, req.Config = choice.LogicalModelID, choice.Provider, choice.Model, choice.Config
	}
	req.Preview = true
	return s.prepareNarrationGeneration(user, p, e, state, req)
}

// History is maintained by the server, never accepted from episode patches.
func (s *Service) recordNarrationVideoTakes(user string, before NarrationState, after *NarrationState, source, taskID string) error {
	if after.VideoTakes == nil {
		after.VideoTakes = map[string][]NarrationVideoTake{}
	}
	for _, shot := range append(append([]narration.Shot(nil), before.Shots...), after.Shots...) {
		if shot.ResourceID == "" {
			continue
		}
		found := false
		for _, take := range after.VideoTakes[shot.ID] {
			if take.ResourceID == shot.ResourceID {
				found = true
				break
			}
		}
		if found {
			continue
		}
		r, err := s.repo.ResourceForUser(user, shot.ResourceID)
		if err != nil {
			return err
		}
		takeSource, takeTask := source, taskID
		for _, old := range before.Shots {
			if old.ID == shot.ID && old.ResourceID == shot.ResourceID {
				takeSource, takeTask = "existing", ""
			}
		}
		var tailDependency *string
		modelName, sourceHash := "", ""
		if takeTask != "" {
			task, err := s.repo.TaskForUser(user, takeTask)
			if err != nil {
				return err
			}
			modelName = task.Model
			var input struct {
				Source string `json:"narrationVideoSourceHash"`
				Tail   string `json:"narrationPredecessor"`
			}
			_ = json.Unmarshal([]byte(task.InputJSON), &input)
			sourceHash = input.Source
			input.Tail = narrationCompactTailDependency(input.Tail)
			tailDependency = &input.Tail
		}
		after.VideoTakes[shot.ID] = append(after.VideoTakes[shot.ID], NarrationVideoTake{ID: newID(), ResourceID: r.ID, Source: takeSource, TaskID: takeTask, DurationMs: r.DurationMs, ContentDurationMs: shot.EndMs - shot.StartMs, Model: modelName, IntentHash: shot.VideoSourceHash, ReviewHash: shot.VideoReviewHash, SourceHash: sourceHash, TailDependency: tailDependency, CreatedAt: time.Now().UTC().Format(time.RFC3339Nano)})
	}
	return nil
}

type NarrationRestoreTakeRequest struct {
	Revision          int64  `json:"revision"`
	ExpectedStateHash string `json:"expectedStateHash"`
	TargetID          string `json:"targetId"`
	TakeID            string `json:"takeId"`
}

func (s *Service) RestoreNarrationVideoTake(user, id string, req NarrationRestoreTakeRequest) (*NarrationDetail, error) {
	e, err := s.narrationOwnedEpisode(user, id)
	if err != nil {
		return nil, err
	}
	state := narrationState(e)
	rows, err := s.repo.NarrationTasks(id)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if row.Applied || row.Revision != e.Revision || row.Kind != "video" || row.TargetID != req.TargetID || row.TaskID == "" {
			continue
		}
		task, readErr := s.repo.TaskForUser(user, row.TaskID)
		if readErr != nil {
			return nil, readErr
		}
		if task.Status == "queued" || task.Status == "running" || task.Status == "succeeded" && row.ApplyError == "" {
			return nil, BadAuthRequest("本段仍有视频任务处理中，请等待完成后切换版本")
		}
	}
	if req.ExpectedStateHash == "" || state.NeedsReview {
		return nil, BadAuthRequest("请先读取并核对当前分镜")
	}
	for _, take := range state.VideoTakes[req.TargetID] {
		if take.ID != req.TakeID {
			continue
		}
		for i := range state.Shots {
			shot := &state.Shots[i]
			if shot.ID != req.TargetID {
				continue
			}
			r, err := s.repo.ResourceForUser(user, take.ResourceID)
			if err != nil {
				return nil, err
			}
			if r.DurationMs < shot.EndMs-shot.StartMs {
				return nil, BadAuthRequest("该版本时长不足以覆盖当前段")
			}
			shot.ResourceID, shot.SourceInMs, shot.AssetsStale = take.ResourceID, 0, false
			if trims, ok := state.Cut["trims"].(map[string]any); ok {
				delete(trims, shot.ID)
			}
			return s.PatchNarrationEpisode(user, id, NarrationPatch{Revision: req.Revision, ExpectedStateHash: req.ExpectedStateHash, Shots: &state.Shots, Cut: &state.Cut})
		}
	}
	return nil, BadAuthRequest("视频版本不存在或不属于当前段")
}
