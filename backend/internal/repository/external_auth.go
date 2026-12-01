package repository

import (
	"gorm.io/gorm/clause"
	"time"
	"yingce/backend/internal/model"
)

func (r *Repository) CreateExternalChallenge(v *model.ExternalAuthChallenge) error {
	return r.db.Create(v).Error
}
func (r *Repository) ExternalChallenge(field, value string, lock bool) (*model.ExternalAuthChallenge, error) {
	q := r.db
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var v model.ExternalAuthChallenge
	// Column names are fixed by callers, never interpolated from HTTP input.
	if field != "device_hash" {
		field = "user_code"
	}
	err := q.Where(field+" = ?", value).First(&v).Error
	return &v, err
}
func (r *Repository) SaveExternalChallenge(v *model.ExternalAuthChallenge) error {
	return r.db.Save(v).Error
}
func (r *Repository) CreateExternalGrant(v *model.ExternalClientGrant) error {
	return r.db.Create(v).Error
}
func (r *Repository) ExternalGrant(id string, lock bool) (*model.ExternalClientGrant, error) {
	q := r.db
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var v model.ExternalClientGrant
	err := q.Where("id = ?", id).First(&v).Error
	return &v, err
}
func (r *Repository) RevokeExternalGrant(id, userID string, now time.Time) error {
	return r.db.Model(&model.ExternalClientGrant{}).Where("id = ? AND user_id = ?", id, userID).Update("revoked_at", now).Error
}
func (r *Repository) TouchExternalGrant(id string, now time.Time) error {
	return r.db.Model(&model.ExternalClientGrant{}).Where("id = ?", id).Update("last_used_at", now).Error
}
func (r *Repository) ExternalGrants(userID string) ([]model.ExternalClientGrant, error) {
	v := []model.ExternalClientGrant{}
	err := r.db.Where("user_id = ?", userID).Order("created_at DESC").Limit(100).Find(&v).Error
	return v, err
}
func (r *Repository) CreateExternalToken(v *model.ExternalClientToken) error {
	return r.db.Create(v).Error
}
func (r *Repository) ExternalToken(hash, kind string) (*model.ExternalClientToken, error) {
	var v model.ExternalClientToken
	err := r.db.Where("hash = ? AND kind = ?", hash, kind).First(&v).Error
	return &v, err
}
func (r *Repository) UseExternalToken(hash, requestID string) error {
	return r.db.Model(&model.ExternalClientToken{}).Where("hash = ?", hash).Update("used_by", requestID).Error
}
func (r *Repository) CreateExternalExchange(v *model.ExternalAuthExchange) error {
	return r.db.Create(v).Error
}
func (r *Repository) ExternalExchange(id string) (*model.ExternalAuthExchange, error) {
	var v model.ExternalAuthExchange
	err := r.db.Where("id = ?", id).First(&v).Error
	return &v, err
}
func (r *Repository) PruneExternalExchanges(now time.Time) error {
	return r.db.Where("expires_at < ?", now).Delete(&model.ExternalAuthExchange{}).Error
}

func (r *Repository) PruneExternalAuth(now time.Time) error {
	if err := r.PruneExternalExchanges(now); err != nil {
		return err
	}
	if err := r.db.Where("expires_at < ?", now).Delete(&model.ExternalClientToken{}).Error; err != nil {
		return err
	}
	return r.db.Where("expires_at < ?", now.Add(-24*time.Hour)).Delete(&model.ExternalAuthChallenge{}).Error
}
