package repository

import (
	"errors"
	"gorm.io/gorm"
	"time"
	"yingce/backend/internal/model"
)

var ErrExternalWorkflowLease = errors.New("workflow lease lost")

func (r *Repository) AuthoringWorkflow(userID, id string) (*model.AuthoringWorkflow, error) {
	var row model.AuthoringWorkflow
	err := r.db.Where("user_id = ? AND id = ?", userID, id).First(&row).Error
	return &row, err
}
func (r *Repository) LockAuthoringWorkflow(userID, id string) (*model.AuthoringWorkflow, error) {
	if err := r.db.Model(&model.AuthoringWorkflow{}).Where("user_id = ? AND id = ?", userID, id).UpdateColumn("status", gorm.Expr("status")).Error; err != nil {
		return nil, err
	}
	return r.AuthoringWorkflow(userID, id)
}
func (r *Repository) AuthoringWorkflowItems(id string) ([]model.AuthoringWorkflowItem, error) {
	rows := []model.AuthoringWorkflowItem{}
	err := r.db.Where("workflow_id = ?", id).Order("key ASC").Find(&rows).Error
	return rows, err
}
func (r *Repository) SaveAuthoringWorkflow(row *model.AuthoringWorkflow) error {
	return r.db.Save(row).Error
}
func (r *Repository) PendingAuthoringWorkflows(limit int) ([]model.AuthoringWorkflow, error) {
	rows := []model.AuthoringWorkflow{}
	err := r.db.Where("status IN ?", []string{"running", "cancelling"}).Order("updated_at ASC").Limit(limit).Find(&rows).Error
	return rows, err
}
func (r *Repository) ClaimAuthoringWorkflow(userID, id, owner string, now time.Time) (bool, error) {
	res := r.db.Model(&model.AuthoringWorkflow{}).Where("user_id = ? AND id = ? AND status IN ? AND (lease_expires_at IS NULL OR lease_expires_at < ?)", userID, id, []string{"running", "cancelling"}, now).Updates(map[string]any{"lease_owner": owner, "lease_expires_at": now.Add(time.Minute)})
	return res.RowsAffected == 1, res.Error
}
func (r *Repository) ReleaseAuthoringWorkflow(userID, id, owner string) error {
	return r.db.Model(&model.AuthoringWorkflow{}).Where("user_id = ? AND id = ? AND lease_owner = ?", userID, id, owner).Updates(map[string]any{"lease_owner": "", "lease_expires_at": nil}).Error
}
func (r *Repository) UpdateAuthoringWorkflowItem(userID, owner string, item *model.AuthoringWorkflowItem) error {
	return r.Transaction(func(tx *Repository) error {
		wf, err := tx.LockAuthoringWorkflow(userID, item.WorkflowID)
		if err != nil {
			return err
		}
		if wf.LeaseOwner != owner || wf.LeaseExpiresAt == nil || !wf.LeaseExpiresAt.After(time.Now().UTC()) {
			return ErrExternalWorkflowLease
		}
		if err := tx.db.Save(item).Error; err != nil {
			return err
		}
		return tx.db.Model(wf).Update("lease_expires_at", time.Now().UTC().Add(time.Minute)).Error
	})
}
