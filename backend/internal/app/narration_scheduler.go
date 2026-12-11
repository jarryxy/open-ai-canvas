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

type narrationCandidate struct{ kind, target string }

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

// Only explicitly released episodes enter the pipeline. Results are validated
// and adopted before downstream stages can use their media or structured data.
func narrationCandidates(d *NarrationDetail) []narrationCandidate {
	if !d.AssetsPrepared {
		return []narrationCandidate{{kind: "assets"}}
	}
	if d.NeedsReview || len(d.Shots) == 0 {
		return []narrationCandidate{{kind: "plan"}}
	}
	for _, shot := range d.Shots {
		if strings.TrimSpace(shot.VideoPrompt) == "" && shot.ResourceID == "" {
			// Adopting text advances the episode revision. Keep all gaps in one
			// request so sibling prompt jobs cannot invalidate each other.
			return []narrationCandidate{{kind: "prompts"}}
		}
	}
	items := []narrationCandidate{}
	for _, asset := range d.Assets {
		if asset.ResourceID == "" && !asset.Locked {
			items = append(items, narrationCandidate{kind: "image", target: asset.ID})
		}
	}
	if len(items) > 0 {
		return items
	}
	for _, shot := range d.Shots {
		if shot.ResourceID == "" && shot.PromptStatus != "review" {
			items = append(items, narrationCandidate{kind: "video", target: shot.ID})
		}
	}
	return items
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

// 和短剧一样，先回写已付费任务的结果，再由运行/审核状态决定是否提交下一步。
func (s *Service) syncNarrationResults(user, projectID string) error {
	episodes, err := s.repo.NarrationEpisodes(user, projectID)
	if err != nil {
		return err
	}
	var resultErr error
	for _, episode := range episodes {
		detail, err := s.NarrationEpisode(user, episode.ID)
		if err != nil {
			resultErr = err
			continue
		}
		latest := narrationLatestTasks(detail)
		for _, row := range detail.Tasks {
			if row.Revision != detail.Episode.Revision || latest[narrationTaskSlot(row.Kind, row.TargetID)].ID != row.ID || row.Applied || row.Task == nil || row.Task.Status != model.TaskStatusSucceeded {
				continue
			}
			if !narrationTargetExists(detail, row.Kind, row.TargetID) || (detail.NeedsReview && row.Kind != "assets" && row.Kind != "plan") {
				continue
			}
			if _, err := s.applyNarrationTask(user, episode.ID, row.TaskID, detail.Episode.Revision, true); err != nil {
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
	p, err := s.narrationOwnedProject(user, id)
	if err != nil {
		return err
	}
	normalizeNarrationProject(p)
	if err := s.syncNarrationResults(user, id); err != nil {
		slog.Warn("narration result sync", "projectId", id, "error", err)
	}
	if p.Status != "running" {
		return nil
	}
	episodes, err := s.repo.NarrationEpisodes(user, id)
	if err != nil {
		return err
	}
	jobs, err := s.repo.NarrationJobs(id)
	if err != nil {
		return err
	}
	jobSlots := map[string]bool{}
	for _, job := range jobs {
		jobSlots[job.SlotKey] = true
	}
	details := map[string]*NarrationDetail{}
	active := 0
	complete := true
	sampleApproved := p.Settings.ReviewMode != "sample"
	if len(episodes) > 0 && !sampleApproved {
		first, readErr := s.NarrationEpisode(user, episodes[0].ID)
		if readErr != nil {
			return readErr
		}
		sampleApproved = first.SampleApproved
	}
	for _, e := range episodes {
		d, err := s.NarrationEpisode(user, e.ID)
		if err != nil {
			return err
		}
		details[e.ID] = d
		for _, row := range d.Tasks {
			if row.Task != nil && (row.Task.Status == model.TaskStatusQueued || row.Task.Status == model.TaskStatusRunning) {
				active++
			}
		}
		if !e.Released {
			continue
		}
		if d.NeedsReview {
			complete = false
			continue
		}
		if !sampleApproved && e.ID != episodes[0].ID {
			complete = false
			continue
		}
		for _, shot := range d.Shots {
			if shot.PromptStatus == "review" && shot.ResourceID == "" {
				complete = false
			}
		}
		if len(narrationCandidates(d)) > 0 {
			complete = false
		}
		latest := narrationLatestTasks(d)
		for _, candidate := range narrationCandidates(d) {
			if (candidate.kind == "image" || candidate.kind == "video") && !narrationMediaAllowed(p, d, candidate.kind) {
				continue
			}
			if candidate.kind == "video" && narrationUsesContinuation(p, d.NarrationState, candidate.target) {
				if prev := narrationPreviousShot(d.NarrationState, candidate.target); prev != nil && prev.ResourceID == "" {
					continue
				}
			}
			if _, found := latest[narrationTaskSlot(candidate.kind, candidate.target)]; found {
				continue
			}
			job := newNarrationJob(p, d, candidate.kind, candidate.target)
			if jobSlots[job.SlotKey] {
				continue
			}
			if err := s.repo.EnqueueNarrationJob(&job); err != nil {
				return err
			}
			jobSlots[job.SlotKey] = true
		}
	}
	jobs, err = s.repo.NarrationJobs(id)
	if err != nil {
		return err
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
		if d == nil || d.Episode.Revision != job.Revision || !narrationTargetExists(d, job.Kind, job.TargetID) || (!job.Regenerate && narrationTargetFilled(d, job.Kind, job.TargetID)) {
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
		// A manual request made while this job was queued takes precedence.
		if row, found := narrationLatestTasks(d)[narrationTaskSlot(job.Kind, job.TargetID)]; found && row.RequestKey != fmt.Sprintf("%s:%d", job.ID, job.Attempt) && row.Task != nil && (row.Task.Status == model.TaskStatusQueued || row.Task.Status == model.TaskStatusRunning || row.Task.Status == model.TaskStatusSucceeded) {
			old := job.Status
			job.Status = "stale"
			job.Error = "已有较新的任务，请处理其结果"
			if _, err := s.repo.UpdateNarrationJob(&job, old); err != nil {
				return err
			}
			continue
		}
		if active >= p.Settings.Concurrency {
			break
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
		if d.NeedsReview || !d.Episode.Released || (!sampleApproved && d.Episode.ID != episodes[0].ID) {
			continue
		}
		if !job.Regenerate && (job.Kind == "image" || job.Kind == "video") && !narrationMediaAllowed(latestProject, d, job.Kind) {
			continue
		}
		if job.Kind == "video" && narrationUsesContinuation(latestProject, d.NarrationState, job.TargetID) {
			if prev := narrationPreviousShot(d.NarrationState, job.TargetID); prev != nil && prev.ResourceID == "" {
				continue
			}
		}
		hasPending = true
		if job.Status == "queued" {
			choice := narrationChoiceFor(latestProject, d, job.Kind, job.TargetID)
			if narrationChoicePresent(choice) {
				var retry NarrationGenerationRequest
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
		var req NarrationGenerationRequest
		if err = json.Unmarshal([]byte(job.RequestJSON), &req); err != nil {
			return err
		}
		req.IdempotencyKey = fmt.Sprintf("%s:%d", job.ID, job.Attempt)
		if job.Kind == "prompts" && req.TargetIDs == nil && job.TargetID == "" && !narrationTargetFilled(d, "prompts", "") {
			req.FillMissing = true
		}
		task, submitErr := s.createNarrationTask(user, job.EpisodeID, req, false)
		if submitErr != nil {
			var appErr *AppError
			if errors.As(submitErr, &appErr) && appErr.Reason == "narration_paused" {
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
	if complete && active == 0 && !hasPending {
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
