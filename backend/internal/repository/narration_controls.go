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
func (r *Repository) ApplyNarrationWorkflow(v *model.NarrationEpisode, previous string, projectRevision int64) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		project := tx.Model(&model.NarrationProject{}).Where("id = ? AND user_id = ? AND revision = ?", v.ProjectID, v.UserID, projectRevision).
			Updates(map[string]any{"status": "running", "revision": projectRevision + 1, "updated_at": time.Now()})
		if project.Error != nil {
			return project.Error
		}
		if project.RowsAffected != 1 {
			return ErrNarrationSettingsRevision
		}
		result := tx.Model(&model.NarrationEpisode{}).Where("id = ? AND user_id = ? AND revision = ? AND state_json = ?", v.ID, v.UserID, v.Revision, previous).
			Updates(map[string]any{"state_json": v.StateJSON, "released": true, "updated_at": time.Now()})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrNarrationRevision
		}
		return nil
	})
}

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

func (r *Repository) SetNarrationRunning(user, id string, expected int64, running, release bool) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		status := "paused"
		if running {
			status = "running"
		}
		result := tx.Model(&model.NarrationProject{}).Where("id = ? AND user_id = ? AND revision = ?", id, user, expected).
			Updates(map[string]any{"status": status, "revision": expected + 1, "updated_at": time.Now()})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrNarrationSettingsRevision
		}
		if release {
			return tx.Model(&model.NarrationEpisode{}).Where("project_id = ? AND user_id = ?", id, user).Update("released", true).Error
		}
		return nil
	})
}

func (r *Repository) NarrationJobs(project string) ([]model.NarrationJob, error) {
	rows := []model.NarrationJob{}
	return rows, r.db.Where("project_id = ?", project).Order("created_at asc, id asc").Find(&rows).Error
}

func (r *Repository) EnqueueNarrationJob(job *model.NarrationJob) error {
	return r.db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "slot_key"}}, DoNothing: true}).Create(job).Error
}

func (r *Repository) UpdateNarrationJob(job *model.NarrationJob, oldStatus string) (bool, error) {
	result := r.db.Model(&model.NarrationJob{}).Where("id = ? AND status = ?", job.ID, oldStatus).
		Updates(map[string]any{"status": job.Status, "task_id": job.TaskID, "error": job.Error, "attempt": job.Attempt, "request_json": job.RequestJSON, "updated_at": time.Now()})
	return result.RowsAffected == 1, result.Error
}

// 已提交任务的结果回写不受作品暂停或自动制作开关影响。
func (r *Repository) NarrationProjectsToSync() ([]model.NarrationProject, error) {
	rows := []model.NarrationProject{}
	err := r.db.Where(`status = ? OR id IN (
		SELECT e.project_id FROM narration_episodes e
		JOIN narration_tasks n ON n.episode_id = e.id AND n.revision = e.revision
		JOIN tasks t ON t.id = n.task_id
		WHERE n.applied = ? AND t.status = ?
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

func (r *Repository) ClaimNarrationTaskForProject(v *model.NarrationTask, user, project string, runWhilePaused bool, expectedState ...string) error {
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
		if len(expectedState) > 0 {
			episode = episode.Where("state_json = ?", expectedState[0])
		}
		episode = episode.UpdateColumn("updated_at", gorm.Expr("updated_at"))
		if episode.Error != nil {
			return episode.Error
		}
		if episode.RowsAffected != 1 {
			return ErrNarrationRevision
		}
		if v.Kind == "image" {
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
			// A writing result advances the whole episode revision. Two concurrent
			// writing requests cannot both be adopted even for distinct segments.
			q := tx.Table("narration_tasks AS n").Joins("LEFT JOIN tasks t ON t.id = n.task_id").Where("n.episode_id = ? AND n.revision = ? AND n.kind = ? AND n.applied = ? AND (n.task_id = ? OR t.status IN ? OR (t.status = ? AND COALESCE(n.apply_error,'') = ''))", v.EpisodeID, v.Revision, v.Kind, false, "", []string{"queued", "running"}, "succeeded")
			if v.Kind == "video" {
				q = q.Where("n.target_id = ?", v.TargetID)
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

func (r *Repository) RetryNarrationJobs(user, project string, expected int64, jobs []model.NarrationJob) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		changed := tx.Model(&model.NarrationProject{}).Where("id = ? AND user_id = ? AND revision = ?", project, user, expected).
			Updates(map[string]any{"status": gorm.Expr("CASE WHEN status = ? THEN ? ELSE ? END", "paused", "paused", "running"), "revision": expected + 1, "updated_at": time.Now()})
		if changed.Error != nil {
			return changed.Error
		}
		if changed.RowsAffected != 1 {
			return ErrNarrationSettingsRevision
		}
		for _, job := range jobs {
			var current model.NarrationEpisode
			if err := tx.Where("id = ? AND user_id = ? AND project_id = ? AND revision = ?", job.EpisodeID, user, project, job.Revision).First(&current).Error; err != nil {
				return err
			}
			var prior model.NarrationJob
			err := tx.Where("slot_key = ?", job.SlotKey).First(&prior).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				if err := tx.Create(&job).Error; err != nil {
					return err
				}
			} else if err != nil {
				return err
			} else {
				if prior.Status == "queued" || prior.Status == "dispatching" {
					continue
				}
				if err := tx.Model(&prior).Updates(map[string]any{"status": "queued", "attempt": prior.Attempt + 1, "regenerate": true, "task_id": "", "error": "", "request_json": job.RequestJSON, "updated_at": time.Now()}).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func (r *Repository) CompleteNarrationRun(user, id string, expected int64) error {
	return r.db.Model(&model.NarrationProject{}).Where("id = ? AND user_id = ? AND revision = ? AND status = ?", id, user, expected, "running").
		Updates(map[string]any{"status": "idle", "revision": expected + 1, "updated_at": time.Now()}).Error
}
