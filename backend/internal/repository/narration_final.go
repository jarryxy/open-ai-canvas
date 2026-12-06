package repository

import (
	"gorm.io/gorm"
	"time"
	"yingce/backend/internal/model"
)

// 成片元数据不推进分镜版本；项目与分集一起 CAS，防止上传期间设置或素材变化。
func (r *Repository) SaveNarrationFinalState(e *model.NarrationEpisode, previous string, projectRevision int64) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		gate := tx.Model(&model.NarrationProject{}).Where("id = ? AND user_id = ? AND revision = ?", e.ProjectID, e.UserID, projectRevision).UpdateColumn("updated_at", time.Now())
		if gate.Error != nil {
			return gate.Error
		}
		if gate.RowsAffected != 1 {
			return ErrNarrationRevision
		}
		result := tx.Model(&model.NarrationEpisode{}).Where("id = ? AND user_id = ? AND revision = ? AND state_json = ?", e.ID, e.UserID, e.Revision, previous).Updates(map[string]any{"state_json": e.StateJSON, "updated_at": time.Now()})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrNarrationRevision
		}
		return nil
	})
}
