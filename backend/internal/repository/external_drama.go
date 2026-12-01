package repository

import (
	"gorm.io/gorm/clause"
	"yingce/backend/internal/model"
)

func (r *Repository) LockExternalDramaProduction(projectID string) (*model.DramaProduction, error) {
	var row model.DramaProduction
	err := r.db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("project_id = ?", projectID).First(&row).Error
	return &row, err
}
func (r *Repository) ExternalDramaActiveJobs(projectID string) (int64, error) {
	var count int64
	err := r.db.Model(&model.DramaJob{}).Where("project_id = ? AND status IN ?", projectID, []string{model.DramaJobRunning, model.DramaJobQueued}).Count(&count).Error
	return count, err
}
func (r *Repository) LockExternalDramaObject(projectID, kind, id string) (any, error) {
	q := r.db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("project_id = ? AND id = ?", projectID, id)
	switch kind {
	case "cast":
		var row model.DramaCast
		err := q.First(&row).Error
		return row, err
	case "chapter":
		var row model.ProjectUnit
		err := q.Where("kind = ?", model.ProjectUnitKindChapter).First(&row).Error
		return row, err
	case "episode":
		var row model.DramaEpisode
		err := q.First(&row).Error
		return row, err
	}
	return nil, ErrTaskStateConflict
}
