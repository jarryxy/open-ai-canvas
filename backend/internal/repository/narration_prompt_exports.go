package repository

import (
	"time"

	"gorm.io/gorm"
	"yingce/backend/internal/model"
)

func (r *Repository) CreateNarrationPromptExport(row *model.NarrationPromptExport) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := lockNarrationBatchProject(tx, row.UserID, row.ProjectID); err != nil {
			return err
		}
		gate := tx.Model(&model.NarrationEpisode{}).Where("id=? AND user_id=? AND project_id=? AND revision=?", row.EpisodeID, row.UserID, row.ProjectID, row.Revision).UpdateColumn("updated_at", gorm.Expr("updated_at"))
		if gate.Error != nil {
			return gate.Error
		}
		if gate.RowsAffected != 1 {
			return ErrNarrationRevision
		}
		if err := tx.Create(row).Error; err != nil {
			return err
		}
		var expired []string
		if err := tx.Model(row).Where("episode_id=? AND user_id=? AND kind=?", row.EpisodeID, row.UserID, row.Kind).Order("created_at DESC, id DESC").Offset(20).Pluck("id", &expired).Error; err != nil {
			return err
		}
		if len(expired) > 0 {
			return tx.Where("id IN ?", expired).Delete(&model.NarrationPromptExport{}).Error
		}
		return nil
	})
}

func (r *Repository) NarrationPromptExports(user, episode, kind string) ([]model.NarrationPromptExport, error) {
	rows := []model.NarrationPromptExport{}
	err := r.db.Omit("Prompt").Where("user_id=? AND episode_id=? AND kind=?", user, episode, kind).Order("created_at DESC, id DESC").Find(&rows).Error
	return rows, err
}

func (r *Repository) NarrationPromptExport(user, episode, id string) (*model.NarrationPromptExport, error) {
	var row model.NarrationPromptExport
	err := r.db.Where("user_id=? AND episode_id=? AND id=?", user, episode, id).First(&row).Error
	return &row, err
}

type NarrationImport struct {
	ExportID, ResultHash string
	Project              *model.NarrationProject
}

// Lock in task admission order. The receipt is consumed in the same transaction
// as the revision and catalogue so a failed save remains retryable.
func (in *NarrationImport) claim(tx *gorm.DB, e *model.NarrationEpisode, change NarrationResult) (bool, error) {
	p := in.Project
	gate := tx.Model(&model.NarrationProject{}).Where("id=? AND user_id=? AND revision=? AND style=? AND aspect_ratio=? AND COALESCE(assets_json,'')=?", e.ProjectID, e.UserID, p.Revision, p.Style, p.AspectRatio, p.AssetsJSON).UpdateColumn("updated_at", gorm.Expr("updated_at"))
	if gate.Error != nil {
		return false, gate.Error
	}
	if gate.RowsAffected != 1 {
		return false, ErrNarrationRevision
	}
	var portraits []string
	if change.PromptTargets == nil {
		portraits = change.PlannedCharacters
	}
	active, err := narrationPromptGate(tx, e, change.Previous, change.PromptTargets, false, portraits...)
	if err != nil {
		return false, err
	}
	if active {
		if change.PromptTargets == nil {
			return false, ErrNarrationPromptBusy
		}
		var targets []string
		for id := range change.PromptTargets {
			targets = append(targets, id)
		}
		var count int64
		if err := tx.Model(&model.NarrationJob{}).Where("episode_id=? AND revision=? AND kind='video' AND target_id IN ? AND status IN ?", e.ID, e.Revision, targets, []string{"queued", "dispatching"}).Count(&count).Error; err != nil {
			return false, err
		}
		if count > 0 {
			return false, ErrNarrationPromptBusy
		}
	}
	receipt := tx.Model(&model.NarrationPromptExport{}).Where("id=? AND user_id=? AND project_id=? AND episode_id=? AND applied_at IS NULL", in.ExportID, e.UserID, e.ProjectID, e.ID).Updates(map[string]any{"applied_at": time.Now(), "result_hash": in.ResultHash})
	if receipt.Error != nil {
		return false, receipt.Error
	}
	if receipt.RowsAffected != 1 {
		return false, ErrNarrationRevision
	}
	return active, nil
}
