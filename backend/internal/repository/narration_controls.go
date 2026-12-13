package repository

import (
	"encoding/json"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"yingce/backend/internal/model"
)

var ErrNarrationSettingsRevision = errors.New("作品设置已更新，请重新载入后保存")
var ErrNarrationPaused = errors.New("作品已暂停，请先继续制作")

// Review annotations do not advance creative revisions or resume production.
func (r *Repository) UpdateNarrationReview(e *model.NarrationEpisode, previous string) error {
	res := r.db.Model(&model.NarrationEpisode{}).Where("id = ? AND user_id = ? AND revision = ? AND state_json = ?", e.ID, e.UserID, e.Revision, previous).Updates(map[string]any{"state_json": e.StateJSON, "updated_at": time.Now()})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return ErrNarrationRevision
	}
	return nil
}

// Resume the scheduler and release only this episode in the same transaction.
func (r *Repository) UpdateNarrationProjectSettings(v *model.NarrationProject, expected int64) error {
	settings, err := json.Marshal(v.Settings)
	if err != nil {
		return err
	}
	result := r.db.Model(&model.NarrationProject{}).Where("id = ? AND user_id = ? AND revision = ?", v.ID, v.UserID, expected).
		Updates(map[string]any{"name": v.Name, "style": v.Style, "aspect_ratio": v.AspectRatio, "settings": string(settings), "revision": expected + 1, "updated_at": time.Now()})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrNarrationSettingsRevision
	}
	return nil
}

// Basic project edits must never write back a stale scheduler/settings snapshot.
func (r *Repository) UpdateNarrationProjectIdentity(v *model.NarrationProject) error {
	return r.db.Model(&model.NarrationProject{}).Where("id = ? AND user_id = ?", v.ID, v.UserID).
		Updates(map[string]any{"name": v.Name, "style": v.Style, "aspect_ratio": v.AspectRatio, "revision": gorm.Expr("revision + 1"), "updated_at": time.Now()}).Error
}

func (r *Repository) NarrationJobs(project string) ([]model.NarrationJob, error) {
	rows := []model.NarrationJob{}
	return rows, r.db.Where("project_id = ? AND (batch_id = '' OR kind = 'video')", project).Order("created_at asc, id asc").Find(&rows).Error
}

func (r *Repository) NarrationWorkbenchJobs(project string) ([]model.NarrationJob, error) {
	rows := []model.NarrationJob{}
	err := r.db.Omit("RequestJSON").Where("project_id = ? AND (batch_id = '' OR kind = 'video')", project).Order("created_at asc, id asc").Find(&rows).Error
	return rows, err
}

func (r *Repository) EnqueueNarrationJob(job *model.NarrationJob) error {
	return r.db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "slot_key"}}, DoNothing: true}).Create(job).Error
}

func (r *Repository) UpdateNarrationJob(job *model.NarrationJob, oldStatus string) (bool, error) {
	result := r.db.Model(&model.NarrationJob{}).Where("id = ? AND status = ? AND attempt = ?", job.ID, oldStatus, job.Attempt).
		Updates(map[string]any{"status": job.Status, "task_id": job.TaskID, "error": job.Error, "attempt": job.Attempt, "request_json": job.RequestJSON, "updated_at": time.Now()})
	return result.RowsAffected == 1, result.Error
}

func (r *Repository) NarrationSyncEpisodes(user, project string) ([]string, error) {
	var ids []string
	err := r.db.Table("narration_tasks AS n").Distinct("n.episode_id").
		Joins("JOIN narration_episodes e ON e.id = n.episode_id AND e.revision = n.revision").
		Joins("LEFT JOIN tasks t ON t.id = n.task_id AND t.user_id = e.user_id").
		Where("e.project_id = ? AND e.user_id = ? AND n.applied = ? AND (t.status = ? OR n.task_id = '')", project, user, false, model.TaskStatusSucceeded).
		Where("COALESCE(n.apply_error, '') = ''").Where(latestNarrationBinding).Pluck("n.episode_id", &ids).Error
	return ids, err
}

func (r *Repository) NarrationDispatchStates(user, project string, ids []string) ([]model.NarrationEpisode, error) {
	var rows []model.NarrationEpisode
	if len(ids) == 0 {
		return rows, nil
	}
	err := r.db.Where("user_id=? AND project_id=? AND id IN ?", user, project, ids).Find(&rows).Error
	return rows, err
}

func (r *Repository) NarrationActiveTaskCount(user, project string) (int, error) {
	var count int64
	err := r.db.Table("narration_tasks AS n").Joins("JOIN narration_episodes e ON e.id = n.episode_id").Joins("JOIN tasks t ON t.id = n.task_id AND t.user_id = e.user_id").Where("e.user_id = ? AND e.project_id = ? AND t.status IN ?", user, project, []model.TaskStatus{model.TaskStatusQueued, model.TaskStatusRunning}).Count(&count).Error
	return int(count), err
}

// 已提交任务的结果回写不受作品暂停或自动制作开关影响。
func (r *Repository) NarrationProjectsToSync() ([]model.NarrationProject, error) {
	rows := []model.NarrationProject{}
	err := r.db.Select("id,user_id").Where(`status = ? OR id IN (SELECT project_id FROM narration_asset_batches WHERE status IN ('running','cancelling') OR (status='paused' AND (EXISTS (SELECT 1 FROM narration_jobs j WHERE j.batch_id=narration_asset_batches.id AND j.status IN ('dispatching','submitted')) OR NOT EXISTS (SELECT 1 FROM narration_jobs j WHERE j.batch_id=narration_asset_batches.id AND j.status='waiting')))) OR id IN (
		SELECT e.project_id FROM narration_episodes e
		JOIN narration_tasks n ON n.episode_id = e.id AND n.revision = e.revision
		JOIN tasks t ON t.id = n.task_id
		WHERE n.applied = ? AND t.status = ? AND COALESCE(n.apply_error, '') = ''
		AND NOT EXISTS (SELECT 1 FROM narration_tasks newer
			WHERE newer.episode_id = n.episode_id AND newer.revision = n.revision
			AND newer.kind = n.kind AND newer.target_id = n.target_id
			AND (newer.created_at > n.created_at OR (newer.created_at = n.created_at AND newer.id > n.id)))
	)`, "running", false, model.TaskStatusSucceeded).Order("updated_at asc").Find(&rows).Error
	return rows, err
}

func (r *Repository) ClaimNarrationProjectLease(id, owner string, now time.Time) (bool, error) {
	until := now.Add(2 * time.Minute)
	result := r.db.Model(&model.NarrationProject{}).Where("id = ? AND (lease_until IS NULL OR lease_until < ?)", id, now).
		Updates(map[string]any{"lease_owner": owner, "lease_until": until})
	return result.RowsAffected == 1, result.Error
}

func (r *Repository) ReleaseNarrationProjectLease(id, owner string) error {
	return r.db.Model(&model.NarrationProject{}).Where("id = ? AND lease_owner = ?", id, owner).
		Updates(map[string]any{"lease_owner": "", "lease_until": nil}).Error
}

type NarrationAdmissionSnapshot struct {
	Concurrency   int
	VideoJobID    string
	PromptTargets map[string]bool
	BatchItemID   string
	StateJSON     string
	AssetJSON     string
	// A look also uses its parent reference. A concurrent update to that episode
	// snapshot must invalidate the prepared image prompt before it is admitted.
	EpisodeUpdatedAt *time.Time
}

func (r *Repository) ClaimNarrationTaskForProject(v *model.NarrationTask, user, project string, runWhilePaused bool, expected ...NarrationAdmissionSnapshot) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		// Serialize automatic admission with pause; explicit single-shot work
		// may proceed without resuming the project's automatic scheduler.
		query := tx.Model(&model.NarrationProject{}).Where("id = ? AND user_id = ?", project, user)
		if !runWhilePaused {
			query = query.Where("status <> ?", "paused")
		}
		gate := query.UpdateColumn("updated_at", gorm.Expr("updated_at"))
		if gate.Error != nil {
			return gate.Error
		}
		if gate.RowsAffected != 1 {
			return ErrNarrationPaused
		}
		episode := tx.Model(&model.NarrationEpisode{}).Where("id = ? AND user_id = ? AND project_id = ? AND revision = ?", v.EpisodeID, user, project, v.Revision)
		if len(expected) != 0 {
			snapshot := expected[0]
			if snapshot.AssetJSON != "" {
				episode = episode.Where(narrationEpisodeAssetSQL(tx)+" = ?", v.TargetID, snapshot.AssetJSON)
			} else {
				episode = episode.Where("state_json = ?", snapshot.StateJSON)
			}
			if snapshot.EpisodeUpdatedAt != nil {
				episode = episode.Where("updated_at = ?", *snapshot.EpisodeUpdatedAt)
			}
		}
		episode = episode.UpdateColumn("updated_at", gorm.Expr("updated_at"))
		if episode.Error != nil {
			return episode.Error
		}
		if episode.RowsAffected != 1 {
			return ErrNarrationRevision
		}
		if v.Kind == "video" && len(expected) > 0 {
			snap := expected[0]
			var queued []model.NarrationJob
			if err := tx.Select("id,status").Where("episode_id=? AND revision=? AND target_id=? AND kind='video' AND status IN ?", v.EpisodeID, v.Revision, v.TargetID, []string{"queued", "dispatching"}).Find(&queued).Error; err != nil {
				return err
			}
			if snap.VideoJobID != "" {
				if len(queued) != 1 || queued[0].ID != snap.VideoJobID || queued[0].Status != "dispatching" {
					return ErrNarrationRevision
				}
			} else if len(queued) > 0 {
				return ErrNarrationRevision
			}
			if snap.Concurrency > 0 {
				var count int64
				if err := tx.Table("narration_tasks n").Joins("JOIN narration_episodes e ON n.episode_id=e.id").Joins("LEFT JOIN tasks t ON t.id=n.task_id").Where("e.project_id=? AND e.user_id=? AND (t.status IN ? OR (n.task_id='' AND n.revision=e.revision))", project, user, []string{"running", "queued"}).Count(&count).Error; err != nil {
					return err
				}
				if count >= int64(snap.Concurrency) {
					return ErrNarrationConcurrency
				}
			}
		}
		if v.Kind == "image" {
			var reserved int64
			jobs := tx.Model(&model.NarrationJob{}).Where("project_id=? AND target_id=? AND batch_id<>'' AND kind='image'", project, v.TargetID)
			if len(expected) > 0 && expected[0].BatchItemID != "" {
				if err := jobs.Where("id=? AND status='dispatching' AND cancel_requested=? AND batch_id IN (SELECT id FROM narration_asset_batches WHERE status='running')", expected[0].BatchItemID, false).Count(&reserved).Error; err != nil {
					return err
				}
				if reserved != 1 {
					return ErrNarrationRevision
				}
			} else {
				if err := jobs.Where("status IN ?", []string{"waiting", "dispatching", "submitted"}).Count(&reserved).Error; err != nil {
					return err
				}
				if reserved != 0 {
					return ErrNarrationRevision
				}
			}
			var count int64
			err := tx.Table("narration_tasks AS n").Joins("JOIN narration_episodes e ON e.id = n.episode_id").Joins("LEFT JOIN tasks t ON t.id = n.task_id").
				Where("e.project_id = ? AND e.user_id = ? AND n.kind = 'image' AND n.target_id = ? AND n.revision = e.revision AND n.applied = ?", project, user, v.TargetID, false).
				Where("n.task_id = '' OR t.status IN ? OR (t.status = 'succeeded' AND COALESCE(n.apply_error,'') = '' AND "+latestNarrationBinding+")", []string{"queued", "running"}).
				Count(&count).Error
			if err != nil {
				return err
			}
			if count > 0 {
				return ErrNarrationRevision
			}
		}
		if v.Kind == "video" || v.Kind == "prompts" {
			q := tx.Table("narration_tasks AS n").Joins("LEFT JOIN tasks t ON t.id = n.task_id").Where("n.episode_id = ? AND n.revision = ? AND n.applied = ? AND (n.task_id = ? OR t.status IN ? OR (t.status = ? AND COALESCE(n.apply_error,'') = ''))", v.EpisodeID, v.Revision, false, "", []string{"queued", "running"}, "succeeded")
			if v.Kind == "video" {
				q = q.Where("(n.kind = 'video' AND n.target_id = ?) OR (n.kind = 'prompts' AND n.target_id IN ?)", v.TargetID, []string{"", v.TargetID})
			} else {
				targets := []string{v.TargetID}
				if len(expected) > 0 {
					for id := range expected[0].PromptTargets {
						targets = append(targets, id)
					}
				}
				q = q.Where("n.kind = 'prompts' OR (n.kind = 'video' AND n.target_id IN ?)", targets)
			}
			var count int64
			if err := q.Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				return ErrNarrationRevision
			}
		}
		return tx.Create(v).Error
	})
}

var ErrNarrationConcurrency = errors.New("作品同时生成数已满")

func (r *Repository) CancelNarrationVideos(user string, e *model.NarrationEpisode, batch, job string) (int64, error) {
	query := r.db.Model(&model.NarrationJob{}).Where("project_id=? AND episode_id=? AND batch_id=? AND kind='video' AND status='queued' AND episode_id IN (SELECT id FROM narration_episodes WHERE user_id=?)", e.ProjectID, e.ID, batch, user)
	if job != "" {
		query = query.Where("id=?", job)
	}
	result := query.Updates(map[string]any{"status": "cancelled", "error": ""})
	return result.RowsAffected, result.Error
}

func (r *Repository) EnqueueNarrationJobs(user, project string, expected int64, jobs []model.NarrationJob, video *model.NarrationEpisode) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		changed := tx.Model(&model.NarrationProject{}).Where("id = ? AND user_id = ? AND revision = ?", project, user, expected).
			Updates(map[string]any{"status": "running", "revision": expected + 1, "updated_at": time.Now()})
		if changed.Error != nil {
			return changed.Error
		}
		if changed.RowsAffected != 1 {
			return ErrNarrationSettingsRevision
		}
		if video != nil {
			gate := tx.Model(&model.NarrationEpisode{}).Where("id=? AND user_id=? AND project_id=? AND revision=? AND state_json=?", video.ID, user, project, video.Revision, video.StateJSON).UpdateColumn("updated_at", gorm.Expr("updated_at"))
			if gate.Error != nil {
				return gate.Error
			}
			if gate.RowsAffected != 1 {
				return ErrNarrationRevision
			}
			var count int64
			if err := tx.Model(&model.NarrationJob{}).Where("episode_id=? AND revision=? AND kind='video' AND status IN ?", video.ID, video.Revision, []string{"queued", "dispatching"}).Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				return ErrNarrationRevision
			}
			ids := make([]string, 0, len(jobs))
			for _, j := range jobs {
				ids = append(ids, j.TargetID)
			}
			if err := tx.Table("narration_tasks n").Joins("LEFT JOIN tasks t ON t.id=n.task_id").
				Where("n.episode_id=? AND n.revision=? AND n.applied=?", video.ID, video.Revision, false).
				Where("n.kind IN ('assets','plan') OR (n.kind='prompts' AND n.target_id='') OR (n.kind IN ('video','prompts') AND n.target_id IN ?)", ids).
				Where("n.task_id='' OR t.status IN ? OR (t.status='succeeded' AND COALESCE(n.apply_error,'')='' AND "+latestNarrationBinding+")", []string{"queued", "running"}).Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				return ErrNarrationRevision
			}
		}
		slots := make([]string, len(jobs))
		for i := range jobs {
			slots[i] = jobs[i].SlotKey
		}
		var existing []model.NarrationJob
		if err := tx.Select("id,slot_key,status,attempt").Where("project_id=? AND slot_key IN ?", project, slots).Find(&existing).Error; err != nil {
			return err
		}
		bySlot := make(map[string]model.NarrationJob, len(existing))
		for _, prior := range existing {
			bySlot[prior.SlotKey] = prior
		}
		var inserts []model.NarrationJob
		for i, job := range jobs {
			var current model.NarrationEpisode
			if video == nil {
				if err := tx.Where("id = ? AND user_id = ? AND project_id = ? AND revision = ?", job.EpisodeID, user, project, job.Revision).First(&current).Error; err != nil {
					return err
				}
			}
			if prior, found := bySlot[job.SlotKey]; !found {
				inserts = append(inserts, job)
			} else {
				if prior.Status == "queued" || prior.Status == "dispatching" {
					continue
				}
				jobs[i].ID, jobs[i].Attempt = prior.ID, prior.Attempt+1
				updates := map[string]any{"status": "queued", "attempt": prior.Attempt + 1, "regenerate": true, "task_id": "", "error": "", "request_json": job.RequestJSON, "updated_at": time.Now()}
				if video != nil {
					updates["batch_id"] = job.BatchID
				}
				if job.Kind == "video" {
					updates["parent_id"] = job.ParentID
					updates["created_at"] = job.CreatedAt
				}
				if err := tx.Model(&prior).Updates(updates).Error; err != nil {
					return err
				}
			}
		}
		if len(inserts) > 0 {
			return tx.CreateInBatches(&inserts, 40).Error
		}
		return nil
	})
}

func (r *Repository) CompleteNarrationRun(user, id string, expected int64) error {
	return r.db.Model(&model.NarrationProject{}).Where("id = ? AND user_id = ? AND revision = ? AND status = ?", id, user, expected, "running").
		Updates(map[string]any{"status": "idle", "revision": expected + 1, "updated_at": time.Now()}).Error
}
