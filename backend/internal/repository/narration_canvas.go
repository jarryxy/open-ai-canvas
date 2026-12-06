package repository

import (
	"gorm.io/gorm/clause"
	"time"
	"yingce/backend/internal/model"
)

// A library edit must never be overwritten by repeat canvas projection.
func (r *Repository) CreateNarrationCanvasAsset(asset *model.Asset) (*model.Asset, error) {
	if err := r.db.Clauses(clause.OnConflict{DoNothing: true}).Create(asset).Error; err != nil {
		return nil, err
	}
	var stored model.Asset
	err := r.db.Where("id = ? AND user_id = ?", asset.ID, asset.UserID).First(&stored).Error
	return &stored, err
}

// The association is independent of the ordinary project/drama foreign key.
func (r *Repository) BindNarrationCanvas(user, project, previous, canvas string) error {
	result := r.db.Model(&model.NarrationProject{}).Where("id = ? AND user_id = ? AND (canvas_id = ? OR (canvas_id IS NULL AND ? = ''))", project, user, previous, previous).Updates(map[string]any{"canvas_id": canvas, "updated_at": time.Now()})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrNarrationRevision
	}
	return nil
}
