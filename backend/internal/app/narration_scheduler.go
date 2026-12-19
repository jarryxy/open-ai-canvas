package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"yingce/backend/internal/model"
)

func narrationTargetExists(d *NarrationDetail, kind, target string) bool {
	if kind == "prompts" && target != "" {
		for _, shot := range d.Shots {
			if shot.ID == target {
				return true
			}
		}
		return false
	}
	if kind == "plan" || kind == "prompts" || kind == "assets" {
		return target == ""
	}
	if kind == "image" {
		for _, asset := range d.Assets {
			if asset.ID == target {
				return true
			}
		}
	}
	if kind == "video" {
		for _, shot := range d.Shots {
			if shot.ID == target {
				return true
			}
		}
	}
	return false
}

func narrationTargetFilled(d *NarrationDetail, kind, target string) bool {
	if kind == "assets" {
		return d.AssetsPrepared && !d.NeedsReview
	}
	if kind == "prompts" {
		matched := false
		for _, shot := range d.Shots {
			if target != "" && shot.ID != target {
				continue
			}
			if strings.TrimSpace(shot.VideoPrompt) == "" && shot.ResourceID == "" {
				return false
			}
			matched = true
		}
		return matched
	}
	if kind == "plan" {
		return len(d.Shots) > 0 && !d.NeedsReview
	}
	if kind == "image" {
		for _, asset := range d.Assets {
			if asset.ID == target {
				return asset.ResourceID != ""
			}
		}
	}
	if kind == "video" {
		for _, shot := range d.Shots {
			if shot.ID == target {
				return shot.ResourceID != ""
			}
		}
	}
	return false
}

func narrationImageParentReady(d *NarrationDetail, target string) bool {
	for _, asset := range d.Assets {
		if asset.ID != target || asset.ParentID == "" {
			continue
		}
		for _, parent := range d.Assets {
			if parent.ID != asset.ParentID {
				continue
			}
			if parent.ResourceID == "" {
				return false
			}
			if row, ok := narrationLatestTasks(d)[narrationTaskSlot("image", parent.ID)]; ok && !row.Applied {
				return false
			}
			return true
		}
		return false
	}
	return true
}

func (s *Service) startNarrationScheduler() {
	s.runWorkerLoop(func(ctx context.Context) {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			if err := s.advanceNarrationProjects(ctx); err != nil && ctx.Err() == nil {
				slog.Warn("narration scheduler", "error", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	})
}

func (s *Service) advanceNarrationProjects(ctx context.Context) error {
	projects, err := s.repo.NarrationProjectsToSync()
	if err != nil {
		return err
	}
	for _, p := range projects {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		owner := newID()
		claimed, err := s.repo.ClaimNarrationProjectLease(p.ID, owner, time.Now())
		if err != nil {
			return err
		}
		if !claimed {
			continue
		}
		err = s.advanceNarrationProject(ctx, p.UserID, p.ID)
		releaseErr := s.repo.ReleaseNarrationProjectLease(p.ID, owner)
		if err != nil {
			slog.Warn("narration project dispatch", "projectId", p.ID, "error", err)
		}
		if releaseErr != nil {
			return releaseErr
		}
	}
	return nil
}

// 回写已提交的结果，后续制作步骤由用户单独发起。
func (s *Service) syncNarrationResults(user, projectID string) error {
	episodes, err := s.repo.NarrationSyncEpisodes(user, projectID)
	if err != nil {
		return err
	}
	var resultErr error
	for _, episode := range episodes {
		detail, err := s.NarrationEpisode(user, episode)
		if err != nil {
			resultErr = err
			continue
		}
		latest := narrationLatestTasks(detail)
		for _, row := range detail.Tasks {
			if row.Revision != detail.Episode.Revision || latest[narrationTaskSlot(row.Kind, row.TargetID)].ID != row.ID || row.Applied || row.ApplyError != "" || row.Task == nil || row.Task.Status != model.TaskStatusSucceeded {
				continue
			}
			if !narrationTargetExists(detail, row.Kind, row.TargetID) || (detail.NeedsReview && row.Kind != "assets" && row.Kind != "plan") {
				continue
			}
			if _, err := s.applyNarrationTask(user, episode, row.TaskID, detail.Episode.Revision, true); err != nil {
				resultErr = err
				continue
			}
			// 文字结果会推进版本；下一轮重新读取，避免使用旧快照覆盖其他结果。
			if row.Kind == "assets" || row.Kind == "plan" || row.Kind == "prompts" {
				break
			}
		}
	}
	return resultErr
}

func (s *Service) advanceNarrationProject(ctx context.Context, user, id string) error {
	p, err := s.repo.NarrationGenerationProject(user, id)
	if err != nil {
		return err
	}
	normalizeNarrationProject(p)
	if err := s.syncNarrationResults(user, id); err != nil {
		slog.Warn("narration result sync", "projectId", id, "error", err)
	}
	if err := s.advanceImageBatch(ctx, user, p); err != nil {
		return err
	}
	if p.Status != "running" {
		return nil
	}
	jobs, err := s.repo.NarrationJobs(id)
	if err != nil {
		return err
	}
	details := map[string]*NarrationDetail{}
	active, err := s.repo.NarrationActiveTaskCount(user, id)
	if err != nil {
		return err
	}
	// 只处理用户明确入队的视频批次与重试作业。
	selected := []string{}
	seen := map[string]bool{}
	for _, job := range jobs {
		if job.Regenerate && (job.Status == "queued" || job.Status == "dispatching") && !seen[job.EpisodeID] {
			selected = append(selected, job.EpisodeID)
			seen[job.EpisodeID] = true
		}
	}
	states, err := s.repo.NarrationDispatchStates(user, id, selected)
	if err != nil {
		return err
	}
	for i := range states {
		e := &states[i]
		details[e.ID] = &NarrationDetail{Episode: e, NarrationState: narrationState(e)}
	}
	if len(selected) > 0 {
		rows, err := s.repo.NarrationSummaryTasks(user, id, selected...)
		if err != nil {
			return err
		}
		for _, r := range rows {
			d := details[r.EpisodeID]
			if d == nil {
				continue
			}
			v := NarrationTaskView{NarrationTask: r.NarrationTask}
			if r.Status != "" {
				v.Task = &model.Task{ID: r.TaskID, Status: r.Status}
			}
			d.Tasks = append(d.Tasks, v)
		}
	}
	jobsByEpisode := narrationJobsByEpisode(jobs)
	queues := make(map[string]narrationVideoQueue, len(details))
	for episode, d := range details {
		queues[episode] = narrationVideoQueueFor(d, jobsByEpisode[episode])
	}
	hasPending := false
	for _, job := range jobs {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if job.Status != "queued" && job.Status != "dispatching" {
			continue
		}
		d := details[job.EpisodeID]
		if d != nil && job.Status == "dispatching" {
			for _, row := range d.Tasks {
				if row.RequestKey == fmt.Sprintf("%s:%d", job.ID, job.Attempt) && row.TaskID != "" {
					job.Status, job.TaskID, job.Error = "submitted", row.TaskID, ""
					if _, err := s.repo.UpdateNarrationJob(&job, "dispatching"); err != nil {
						return err
					}
					break
				}
			}
			if job.Status == "submitted" {
				continue
			}
		}
		queue := queues[job.EpisodeID]
		exists := queue.positions[job.TargetID] != 0
		if job.Kind != "video" && d != nil {
			exists = narrationTargetExists(d, job.Kind, job.TargetID)
		}
		if !job.Regenerate || d == nil || d.Episode.Revision != job.Revision || !exists {
			old := job.Status
			job.Status = "stale"
			job.Error = "内容已变化，未继续提交旧版本任务"
			if _, err := s.repo.UpdateNarrationJob(&job, old); err != nil {
				return err
			}
			continue
		}
		if job.Kind == "video" && d.NeedsReview {
			old := job.Status
			job.Status = "stale"
			job.Error = "字幕已变化，请先确认分镜"
			if _, err := s.repo.UpdateNarrationJob(&job, old); err != nil {
				return err
			}
			continue
		}
		latest := queue.latest
		batchVideo := job.Kind == "video" && job.BatchID != ""
		// 已采用的旧任务不能阻止用户明确要求的重拍。
		if row, found := latest[narrationTaskSlot(job.Kind, job.TargetID)]; found && (!batchVideo || row.CreatedAt.After(job.CreatedAt)) && row.RequestKey != fmt.Sprintf("%s:%d", job.ID, job.Attempt) && row.Task != nil && (row.Task.Status == model.TaskStatusQueued || row.Task.Status == model.TaskStatusRunning || row.Task.Status == model.TaskStatusSucceeded) {
			old := job.Status
			job.Status = "stale"
			job.Error = "已有较新的任务，请处理其结果"
			if _, err := s.repo.UpdateNarrationJob(&job, old); err != nil {
				return err
			}
			continue
		}
		if batchVideo && job.Status == "queued" {
			wait, failed := queue.dependency(job)
			if wait != "" {
				if failed {
					job.Status, job.Error = "failed", wait
					if _, err := s.repo.UpdateNarrationJob(&job, "queued"); err != nil {
						return err
					}
				}
				continue
			}
		}
		if active >= p.Settings.Concurrency {
			continue
		}
		if job.Kind == "image" && !narrationImageParentReady(d, job.TargetID) {
			continue
		}
		latestProject, err := s.narrationOwnedProject(user, id)
		if err != nil {
			return err
		}
		if latestProject.Status != "running" {
			return nil
		}
		if d.NeedsReview && job.Kind != "image" {
			continue
		}
		if job.Kind == "video" && !batchVideo {
			decision := narrationContinuity(latestProject, d.NarrationState, job.TargetID)
			if decision.previous != nil && decision.previous.ResourceID == "" {
				choice := narrationChoiceFor(latestProject, d, job.Kind, job.TargetID)
				profile, err := s.dramaVideoProfile(DramaModelChoice{LogicalModelID: choice.LogicalModelID, ChannelID: stringValue(choice.Config["channelId"]), ModelKey: choice.Model})
				if err == nil && decision.forModel(profile).previous != nil {
					continue
				}
			}
		}
		hasPending = true
		if job.Status == "queued" {
			choice := narrationChoiceFor(latestProject, d, job.Kind, job.TargetID)
			if job.Kind != "video" && narrationChoicePresent(choice) {
				var retry narrationQueuedRequest
				if err := json.Unmarshal([]byte(job.RequestJSON), &retry); err != nil {
					return err
				}
				retry.LogicalModelID, retry.Provider, retry.Model, retry.Config = choice.LogicalModelID, choice.Provider, choice.Model, choice.Config
				job.RequestJSON = narrationJSON(retry)
			}
			job.Status = "dispatching"
			claimed, err := s.repo.UpdateNarrationJob(&job, "queued")
			if err != nil {
				return err
			}
			if !claimed {
				continue
			}
		}
		var queued narrationQueuedRequest
		if err = json.Unmarshal([]byte(job.RequestJSON), &queued); err != nil {
			return err
		}
		req := queued.NarrationGenerationRequest
		req.queuedSoundMode = firstNonEmpty(queued.SoundMode, narrationSilent)
		req.IdempotencyKey = fmt.Sprintf("%s:%d", job.ID, job.Attempt)
		if job.Kind == "video" {
			req.videoJobID = job.ID
			if batchVideo {
				req.videoParentID = &job.ParentID
			}
		}
		if job.Kind == "prompts" && req.TargetIDs == nil && job.TargetID == "" && !narrationTargetFilled(d, "prompts", "") {
			req.FillMissing = true
		}
		task, submitErr := s.createNarrationTask(user, job.EpisodeID, req, false)
		if submitErr != nil {
			var appErr *AppError
			if errors.As(submitErr, &appErr) && appErr.Reason == "active_task_limit" && job.Kind == "video" {
				job.Status, job.Error = "queued", narrationVideoAccountWait
			} else if errors.As(submitErr, &appErr) && (appErr.Reason == "narration_paused" || appErr.Reason == "narration_concurrency" || appErr.Reason == "narration_admission_changed") {
				job.Status = "queued"
				job.Error = ""
			} else if errors.As(submitErr, &appErr) && appErr.Status == 409 {
				// A durable claim without a task receipt is uncertain. Preserve its
				// request key; a later scan may recover the receipt without rebilling.
				job.Status = "dispatching"
				job.Error = submitErr.Error()
			} else {
				job.Status = "failed"
				job.Error = submitErr.Error()
			}
		} else {
			job.Status = "submitted"
			job.TaskID = task.ID
			job.Error = ""
			active++
		}
		if _, err = s.repo.UpdateNarrationJob(&job, "dispatching"); err != nil {
			return err
		}
		if job.Status == "queued" {
			return nil
		}
	}
	if active == 0 && !hasPending && len(selected) == 0 {
		return s.repo.CompleteNarrationRun(user, id, p.Revision)
	}
	return nil
}

func narrationSafeRetryConfig(input map[string]any) map[string]any {
	out := map[string]any{}
	for _, key := range []string{"channelId", "model", "videoSeconds", "videoResolution", "imageResolution", "resolution", "reasoningEffort"} {
		if value, ok := input[key]; ok {
			out[key] = value
		}
	}
	return out
}
