package repository

import (
	"yingce/backend/internal/model"
)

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
