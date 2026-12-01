package repository

import (
	"gorm.io/gorm"
	"yingce/backend/internal/model"
)

func (r *Repository) AuthoringQuote(userID, id string) (*model.AuthoringQuote, error) {
	var item model.AuthoringQuote
	err := r.db.First(&item, "id = ? AND user_id = ?", id, userID).Error
	return &item, err
}

// Lock before reading so two processes cannot consume the same quote.
func (r *Repository) LockAuthoringQuote(userID, id string) (*model.AuthoringQuote, error) {
	result := r.db.Model(&model.AuthoringQuote{}).Where("id = ? AND user_id = ?", id, userID).UpdateColumn("task_id", gorm.Expr("task_id"))
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected != 1 {
		return nil, gorm.ErrRecordNotFound
	}
	return r.AuthoringQuote(userID, id)
}

func (r *Repository) AuthoringGenerationByTask(userID, taskID string) (*model.AuthoringGeneration, error) {
	var item model.AuthoringGeneration
	err := r.db.First(&item, "user_id = ? AND task_id = ?", userID, taskID).Error
	return &item, err
}

func (r *Repository) PendingAuthoringGenerations(limit int) ([]model.AuthoringGeneration, error) {
	items := []model.AuthoringGeneration{}
	err := r.db.Where("writeback_state = ?", "pending").Order("created_at").Limit(limit).Find(&items).Error
	return items, err
}

func (r *Repository) SetAuthoringWriteback(id, state string) error {
	return r.db.Model(&model.AuthoringGeneration{}).Where("id = ? AND writeback_state = ?", id, "pending").Update("writeback_state", state).Error
}
