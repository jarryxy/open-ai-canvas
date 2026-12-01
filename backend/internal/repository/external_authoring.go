package repository

import (
	"gorm.io/gorm/clause"
	"time"
	"yingce/backend/internal/model"
)

func (r *Repository) TryCreateAuthoringOperation(row *model.AuthoringOperation) (bool, error) {
	res := r.db.Clauses(clause.OnConflict{DoNothing: true}).Create(row)
	return res.RowsAffected == 1, res.Error
}
func (r *Repository) AuthoringOperation(userID, id string) (*model.AuthoringOperation, error) {
	var row model.AuthoringOperation
	err := r.db.Where("user_id = ? AND id = ?", userID, id).First(&row).Error
	return &row, err
}
func (r *Repository) FinishAuthoringOperation(row *model.AuthoringOperation) error {
	return r.db.Model(&model.AuthoringOperation{}).Where("user_id = ? AND id = ?", row.UserID, row.ID).Updates(map[string]any{"status": row.Status, "receipt_json": row.ReceiptJSON, "canvas_id": row.CanvasID, "updated_at": time.Now().UTC()}).Error
}
func (r *Repository) AuthoringOperations(userID, after string, limit int) ([]model.AuthoringOperation, error) {
	var rows []model.AuthoringOperation
	q := r.db.Where("user_id = ?", userID)
	if after != "" {
		q = q.Where("id > ?", after)
	}
	err := q.Order("id ASC").Limit(limit).Find(&rows).Error
	return rows, err
}
func (r *Repository) CanvasObjectKeys(userID, canvasID string) ([]model.CanvasObjectKey, error) {
	var rows []model.CanvasObjectKey
	err := r.db.Where("user_id = ? AND canvas_id = ?", userID, canvasID).Find(&rows).Error
	return rows, err
}
func (r *Repository) CreateCanvasObjectKey(row *model.CanvasObjectKey) error {
	return r.db.Create(row).Error
}
func (r *Repository) TombstoneCanvasObjectKey(userID, canvasID, nodeID string) error {
	return r.db.Model(&model.CanvasObjectKey{}).Where("user_id = ? AND canvas_id = ? AND object_id = ? AND deleted_at IS NULL", userID, canvasID, nodeID).Updates(map[string]any{"deleted_at": time.Now().UTC(), "binding_revision": clause.Expr{SQL: "binding_revision + 1"}}).Error
}
func (r *Repository) ExternalUpload(userID, id string) (*model.ExternalUploadSession, error) {
	var row model.ExternalUploadSession
	err := r.db.Where("user_id = ? AND id = ?", userID, id).First(&row).Error
	return &row, err
}
func (r *Repository) ExternalUploadByOperation(userID, id string) (*model.ExternalUploadSession, error) {
	var row model.ExternalUploadSession
	err := r.db.Where("user_id = ? AND operation_id = ?", userID, id).First(&row).Error
	return &row, err
}

func (r *Repository) ExternalUploadResourceInCanvas(userID, canvasID, resourceID string) (bool, error) {
	var count int64
	err := r.db.Model(&model.ExternalUploadSession{}).Where("user_id = ? AND canvas_id = ? AND resource_id = ?", userID, canvasID, resourceID).Count(&count).Error
	return count > 0, err
}
func (r *Repository) CreateExternalUpload(row *model.ExternalUploadSession) error {
	return r.db.Create(row).Error
}
func (r *Repository) CompleteExternalUpload(userID, id, resourceID string) error {
	return r.db.Model(&model.ExternalUploadSession{}).Where("user_id = ? AND id = ? AND (resource_id = '' OR resource_id = ?)", userID, id, resourceID).Updates(map[string]any{"resource_id": resourceID, "updated_at": time.Now().UTC()}).Error
}

func (r *Repository) ExpiredExternalUploadIDs(userID string, now time.Time) ([]string, error) {
	var ids []string
	err := r.db.Model(&model.ExternalUploadSession{}).Where("user_id = ? AND expires_at <= ? AND spool_cleaned_at IS NULL", userID, now).Order("expires_at ASC").Limit(64).Pluck("id", &ids).Error
	return ids, err
}

func (r *Repository) MarkExternalUploadSpoolCleaned(userID, id string) error {
	return r.db.Model(&model.ExternalUploadSession{}).Where("user_id = ? AND id = ?", userID, id).Update("spool_cleaned_at", time.Now().UTC()).Error
}

func (r *Repository) HasUploadReservation(userID, id string) (bool, error) {
	var count int64
	err := r.db.Model(&model.UploadReservation{}).Where("user_id = ? AND id = ? AND expires_at > ?", userID, id, time.Now()).Count(&count).Error
	return count > 0, err
}
func (r *Repository) ExternalUploadChunks(id string) ([]model.ExternalUploadChunk, error) {
	var rows []model.ExternalUploadChunk
	err := r.db.Where("upload_id = ?", id).Order("\"index\" ASC").Find(&rows).Error
	return rows, err
}
func (r *Repository) TryCreateExternalUploadChunk(row *model.ExternalUploadChunk) (bool, error) {
	res := r.db.Clauses(clause.OnConflict{DoNothing: true}).Create(row)
	return res.RowsAffected == 1, res.Error
}
