package repository

import (
	"time"

	"gorm.io/gorm"
	"yingce/backend/internal/model"
)

var activeBatchStates = []string{"running", "paused", "cancelling"}

func (r *Repository) NarrationBatch(project, id, key string, activeOnly bool) (*model.NarrationAssetBatch, error) {
	q := r.db.Where("project_id = ?", project)
	if id != "" {
		q = q.Where("id = ?", id)
	}
	if key != "" {
		q = q.Where("request_key = ?", key)
	}
	if activeOnly {
		q = q.Where("status IN ?", activeBatchStates)
	}
	var batch model.NarrationAssetBatch
	result := q.Order("created_at DESC, id DESC").Limit(1).Find(&batch)
	if result.Error != nil || result.RowsAffected == 0 {
		return nil, result.Error
	}
	return &batch, nil
}

// Serialize plan acceptance and cancellation with image admission, including across workers.
func lockNarrationBatchProject(tx *gorm.DB, user, project string) error {
	gate := tx.Model(&model.NarrationProject{}).Where("id=? AND user_id=?", project, user).UpdateColumn("updated_at", gorm.Expr("updated_at"))
	if gate.Error != nil {
		return gate.Error
	}
	if gate.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *Repository) CreateNarrationBatch(user string, b *model.NarrationAssetBatch, jobs []model.NarrationJob) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := lockNarrationBatchProject(tx, user, b.ProjectID); err != nil {
			return err
		}
		scoped := &Repository{db: tx}
		prior, err := scoped.NarrationBatch(b.ProjectID, "", b.RequestKey, false)
		if err != nil {
			return err
		}
		if prior != nil {
			if prior.RequestHash != b.RequestHash {
				return ErrNarrationRevision
			}
			*b = *prior
			return nil
		}
		current, err := scoped.NarrationBatch(b.ProjectID, "", "", true)
		if err != nil {
			return err
		}
		if current != nil {
			return ErrNarrationRevision
		}
		if err := tx.Create(b).Error; err != nil {
			return err
		}
		return tx.CreateInBatches(&jobs, 500).Error
	})
}

type NarrationBatchRow struct {
	model.NarrationJob
	BoundID           string
	BoundRevision     int64
	CurrentRevision   int64
	Applied           bool
	ApplyError        string
	TaskStatus        model.TaskStatus
	TaskError         string
	Stage             string
	MediaStage        string
	ProviderRequestID string
}

func (r *Repository) NarrationBatchRows(user, project, id string) ([]NarrationBatchRow, error) {
	var rows []NarrationBatchRow
	err := r.db.Table("narration_jobs j").Select(`j.id,j.batch_id,j.status,j.regenerate,j.kind,j.updated_at,j.target_id,j.asset_name,j.asset_version,j.parent_id,j.episode_id,j.revision,j.task_id,j.error,j.cancel_requested,j.created_at,
 n.task_id AS bound_id,n.revision AS bound_revision,n.applied,n.apply_error,e.revision AS current_revision,
 t.status AS task_status,t.error AS task_error,t.stage,t.media_stage,t.provider_request_id`).
		Joins("LEFT JOIN narration_tasks n ON n.request_key = j.id AND n.kind='image' AND n.target_id=j.target_id AND n.episode_id=j.episode_id").
		Joins("LEFT JOIN narration_episodes e ON e.id=n.episode_id AND e.project_id=j.project_id AND e.user_id=?", user).
		Joins("LEFT JOIN tasks t ON t.id=n.task_id AND t.user_id=e.user_id").
		Where("j.project_id=? AND j.batch_id=?", project, id).Order("j.created_at,j.id").Scan(&rows).Error
	return rows, err
}

func (r *Repository) ControlNarrationBatch(user, project, id, action string, ids []string, keepLooks bool) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := lockNarrationBatchProject(tx, user, project); err != nil {
			return err
		}
		b, err := (&Repository{db: tx}).NarrationBatch(project, id, "", false)
		if err != nil {
			return err
		}
		if b == nil {
			return gorm.ErrRecordNotFound
		}
		q := tx.Model(b)
		if action == "pause" || action == "resume" {
			from, to := "running", "paused"
			if action == "resume" {
				from, to = to, from
			}
			if b.Status == to {
				return nil
			}
			if b.Status != from {
				return ErrNarrationRevision
			}
			return q.Where("status=?", from).Update("status", to).Error
		}
		if b.FinishedAt != nil {
			return nil
		}
		if len(ids) == 0 {
			if err := q.Update("status", "cancelling").Error; err != nil {
				return err
			}
		}
		jobs := tx.Model(&model.NarrationJob{}).Where("project_id=? AND batch_id=?", project, id)
		if len(ids) > 0 {
			if keepLooks {
				jobs = jobs.Where("id IN ?", ids)
			} else {
				parents := tx.Model(&model.NarrationJob{}).Select("target_id").Where("batch_id=? AND id IN ? AND status IN ?", id, ids, []string{"waiting", "dispatching", "submitted"})
				jobs = jobs.Where("(id IN ? OR (parent_id IN (?) AND status='waiting'))", ids, parents)
			}
		}
		return jobs.Where("status IN ?", []string{"waiting", "dispatching", "submitted"}).Updates(map[string]any{
			"status": gorm.Expr("CASE WHEN status='waiting' THEN 'cancelled' ELSE status END"), "cancel_requested": true,
		}).Error
	})
}

func (r *Repository) RecordNarrationCancelFailure(j model.NarrationJob, message string) error {
	return r.db.Model(&model.NarrationJob{}).Where("batch_id=? AND id=? AND cancel_requested=? AND status IN ?", j.BatchID, j.ID, true, []string{"dispatching", "submitted"}).Updates(map[string]any{"cancel_requested": false, "error": "未能取消：" + message}).Error
}
func (r *Repository) ClaimNarrationBatchItem(j *model.NarrationJob) (bool, error) {
	res := r.db.Model(&model.NarrationJob{}).Where("id=? AND status='waiting' AND cancel_requested=? AND batch_id IN (?)", j.ID, false,
		r.db.Model(&model.NarrationAssetBatch{}).Select("id").Where("id=? AND status='running'", j.BatchID)).
		Updates(map[string]any{"status": "dispatching", "episode_id": j.EpisodeID, "revision": j.Revision})
	return res.RowsAffected == 1, res.Error
}

func (r *Repository) SetNarrationBatchItem(j model.NarrationJob, from string) error {
	return r.db.Model(&model.NarrationJob{}).Where("id=? AND batch_id=? AND status=?", j.ID, j.BatchID, from).
		Updates(map[string]any{"status": gorm.Expr("CASE WHEN cancel_requested AND ? IN ('waiting','failed') AND task_id='' THEN 'cancelled' ELSE ? END", j.Status, j.Status), "task_id": j.TaskID, "error": j.Error}).Error
}

func (r *Repository) FinishNarrationBatch(b *model.NarrationAssetBatch, status string) error {
	return r.db.Model(b).Where("status=?", b.Status).Updates(map[string]any{"status": status, "finished_at": time.Now()}).Error
}

// Only episodes with active writing or video tasks need their shot references checked.
type NarrationImageConflict struct {
	EpisodeID string
	Kind      string
	TargetID  string
	StateJSON string
}

func (r *Repository) NarrationImageConflicts(user, project string) ([]NarrationImageConflict, error) {
	var rows []NarrationImageConflict
	err := r.db.Table("narration_tasks n").
		Select("n.episode_id, n.kind, n.target_id, CASE WHEN n.target_id <> '' THEN e.state_json ELSE '' END AS state_json").
		Joins("JOIN narration_episodes e ON e.id=n.episode_id AND e.revision=n.revision").
		Joins("LEFT JOIN tasks t ON t.id=n.task_id AND t.user_id=e.user_id").
		Where("e.project_id=? AND e.user_id=? AND n.kind <> 'image' AND n.applied=? AND COALESCE(n.apply_error,'')=''", project, user, false).
		Where("n.task_id='' OR t.status IN ?", []string{"queued", "running", "succeeded"}).
		Where(latestNarrationBinding).Scan(&rows).Error
	return rows, err
}
