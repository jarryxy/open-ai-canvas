package repository

import (
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"strings"
	"time"
	"yingce/backend/internal/model"
)

var ErrNarrationRevision = errors.New("本集已修改，请刷新后重试")

func (r *Repository) SetNarrationApplyError(id, message string) error {
	return r.db.Model(&model.NarrationTask{}).Where("id = ? AND applied = ?", id, false).UpdateColumn("apply_error", message).Error
}

func (r *Repository) NarrationProjects(user string) ([]model.NarrationProject, error) {
	out := []model.NarrationProject{}
	err := r.db.Where("user_id = ?", user).Order("updated_at desc").Find(&out).Error
	return out, err
}
func (r *Repository) NarrationProject(user, id string) (*model.NarrationProject, error) {
	var v model.NarrationProject
	err := r.db.Where("user_id = ? AND id = ?", user, id).First(&v).Error
	return &v, err
}
func (r *Repository) SaveNarrationProject(v *model.NarrationProject) error { return r.db.Save(v).Error }
func (r *Repository) NarrationEpisodes(user, project string) ([]model.NarrationEpisode, error) {
	out := []model.NarrationEpisode{}
	err := r.db.Where("user_id = ? AND project_id = ?", user, project).Order("sort_order asc, created_at asc, id asc").Find(&out).Error
	return out, err
}
func (r *Repository) NarrationEpisode(user, id string) (*model.NarrationEpisode, error) {
	var v model.NarrationEpisode
	err := r.db.Where("user_id = ? AND id = ?", user, id).First(&v).Error
	return &v, err
}
func (r *Repository) CreateNarrationEpisode(v *model.NarrationEpisode, anchorID, position string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		// Serialize inserts within a project before reading and shifting its order.
		gate := tx.Model(&model.NarrationProject{}).Where("id = ? AND user_id = ?", v.ProjectID, v.UserID).UpdateColumn("updated_at", time.Now())
		if gate.Error != nil {
			return gate.Error
		}
		if gate.RowsAffected != 1 {
			return gorm.ErrRecordNotFound
		}
		var rows []model.NarrationEpisode
		if err := tx.Where("project_id = ? AND user_id = ?", v.ProjectID, v.UserID).Order("sort_order asc, created_at asc, id asc").Find(&rows).Error; err != nil {
			return err
		}
		index := len(rows)
		if anchorID != "" {
			index = -1
			for i, row := range rows {
				if row.ID == anchorID {
					index = i
					if position == "after" {
						index++
					}
					break
				}
			}
			if index < 0 {
				return gorm.ErrRecordNotFound
			}
		}
		for i, row := range rows {
			order := i + 1
			if i >= index {
				order++
			}
			if err := tx.Model(&model.NarrationEpisode{}).Where("id = ? AND user_id = ?", row.ID, v.UserID).UpdateColumn("sort_order", order).Error; err != nil {
				return err
			}
		}
		v.SortOrder = index + 1
		return tx.Create(v).Error
	})
}
func (r *Repository) RenameNarrationSRT(v *model.NarrationEpisode) error {
	res := r.db.Model(&model.NarrationEpisode{}).Where("id = ? AND user_id = ? AND revision = ?", v.ID, v.UserID, v.Revision).Updates(map[string]any{"srt": v.SRT, "file_name": v.FileName, "updated_at": time.Now()})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return ErrNarrationRevision
	}
	return nil
}
func (r *Repository) UpdateNarrationEpisode(v *model.NarrationEpisode, expected int64, snapshotID, previousState string, assetSources ...string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		var old model.NarrationEpisode
		if err := tx.Where("id = ? AND user_id = ?", v.ID, v.UserID).First(&old).Error; err != nil {
			return err
		}
		if old.Revision != expected || old.StateJSON != previousState {
			return ErrNarrationRevision
		}
		source := "上传或编辑"
		if len(assetSources) > 0 {
			source = assetSources[0]
		}
		if err := syncNarrationAssets(tx, v.UserID, v.ProjectID, v.ID, &v.StateJSON, previousState, source); err != nil {
			return err
		}
		v.Revision = expected + 1
		v.UpdatedAt = time.Now()
		res := tx.Model(&model.NarrationEpisode{}).Where("id = ? AND user_id = ? AND revision = ? AND state_json = ?", v.ID, v.UserID, expected, previousState).Updates(map[string]any{"title": v.Title, "file_name": v.FileName, "revision": v.Revision, "duration_ms": v.DurationMs, "srt": v.SRT, "state_json": v.StateJSON, "released": v.Released, "updated_at": v.UpdatedAt})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return ErrNarrationRevision
		}
		return tx.Create(&model.NarrationRevision{ID: snapshotID, EpisodeID: v.ID, Revision: expected, SRT: old.SRT, StateJSON: old.StateJSON, CreatedAt: time.Now()}).Error
	})
}
func (r *Repository) DeleteNarrationEpisode(user, id string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		var v model.NarrationEpisode
		if err := tx.Where("user_id = ? AND id = ?", user, id).First(&v).Error; err != nil {
			return err
		}
		if err := tx.Where("episode_id = ?", id).Delete(&model.NarrationTask{}).Error; err != nil {
			return err
		}
		if err := tx.Where("episode_id = ?", id).Delete(&model.NarrationRevision{}).Error; err != nil {
			return err
		}
		if err := tx.Where("episode_id = ?", id).Delete(&model.NarrationJob{}).Error; err != nil {
			return err
		}
		return tx.Delete(&v).Error
	})
}
func (r *Repository) DeleteNarrationProject(user, id string) error {
	return r.db.Where("user_id = ? AND id = ?", user, id).Delete(&model.NarrationProject{}).Error
}
func (r *Repository) NarrationTasks(episode string) ([]model.NarrationTask, error) {
	rows := []model.NarrationTask{}
	err := r.db.Where("episode_id = ?", episode).Order("created_at desc, id desc").Find(&rows).Error
	return rows, err
}
func (r *Repository) SaveNarrationTask(v *model.NarrationTask) error  { return r.db.Save(v).Error }
func (r *Repository) ClaimNarrationTask(v *model.NarrationTask) error { return r.db.Create(v).Error }
func (r *Repository) RemoveNarrationClaim(id string) error {
	return r.db.Where("id = ? AND task_id = ?", id, "").Delete(&model.NarrationTask{}).Error
}
func (r *Repository) RecoverNarrationTask(user, episode, key string) (*model.Task, error) {
	var tasks []model.Task
	if err := r.db.Where("user_id = ? AND input_json LIKE ? AND input_json LIKE ?", user, `%"narrationEpisodeId":"`+episode+`"%`, `%"narrationRequestKey":"`+key+`"%`).Order("created_at desc").Limit(20).Find(&tasks).Error; err != nil {
		return nil, err
	}
	for _, t := range tasks {
		var input struct {
			Metadata struct {
				Episode string `json:"narrationEpisodeId"`
				Key     string `json:"narrationRequestKey"`
			} `json:"metadata"`
		}
		if json.Unmarshal([]byte(t.InputJSON), &input) == nil && input.Metadata.Episode == episode && input.Metadata.Key == key {
			return &t, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

// Media results preserve the input revision so independent targets can finish in
// parallel. Replacing a plan creates a revision boundary for all its old targets.
func (r *Repository) BindNarrationTask(id, taskID string) error {
	res := r.db.Model(&model.NarrationTask{}).Where("id = ? AND (task_id = '' OR task_id = ?)", id, taskID).UpdateColumn("task_id", taskID)
	if res.Error == nil && res.RowsAffected != 1 {
		return ErrNarrationRevision
	}
	return res.Error
}

const latestNarrationBinding = "n.id = (SELECT latest.id FROM narration_tasks latest WHERE latest.episode_id = n.episode_id AND latest.revision = n.revision AND latest.kind = n.kind AND latest.target_id = n.target_id ORDER BY latest.created_at DESC, latest.id DESC LIMIT 1)"

func (r *Repository) ApplyNarrationTaskState(v *model.NarrationEpisode, previous, taskID, planSnapshotID string, requireLatest bool, plannedCharacters []string) error {
	nextRevision := v.Revision
	if planSnapshotID != "" {
		nextRevision++
	}
	err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := syncNarrationAssets(tx, v.UserID, v.ProjectID, v.ID, &v.StateJSON, previous, "生成", taskID); err != nil {
			return err
		}
		res := tx.Model(&model.NarrationEpisode{}).Where("id = ? AND user_id = ? AND revision = ? AND state_json = ?", v.ID, v.UserID, v.Revision, previous).Updates(map[string]any{"state_json": v.StateJSON, "revision": nextRevision, "updated_at": time.Now()})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return ErrNarrationRevision
		}
		if requireLatest {
			var binding, latest model.NarrationTask
			if err := tx.Where("episode_id = ? AND task_id = ?", v.ID, taskID).First(&binding).Error; err != nil {
				return err
			}
			if err := tx.Where("episode_id = ? AND revision = ? AND kind = ? AND target_id = ?", v.ID, v.Revision, binding.Kind, binding.TargetID).Order("created_at desc, id desc").First(&latest).Error; err != nil {
				return err
			}
			if latest.ID != binding.ID {
				return ErrNarrationRevision
			}
		}
		if planSnapshotID != "" {
			// The new storyboard retains existing characters. Carry only their latest
			// outstanding image claim so polling and duplicate protection follow it.
			if len(plannedCharacters) > 0 {
				active := tx.Table("narration_tasks AS n").Select("n.id").Joins("LEFT JOIN tasks t ON t.id = n.task_id").
					Where("n.episode_id = ? AND n.revision = ? AND n.kind = 'image' AND n.target_id IN ? AND n.applied = ?", v.ID, v.Revision, plannedCharacters, false).
					Where("n.task_id = '' OR t.status IN ?", []string{"queued", "running", "succeeded"}).
					Where(latestNarrationBinding)
				if err := tx.Model(&model.NarrationTask{}).Where("id IN (?)", active).UpdateColumn("revision", nextRevision).Error; err != nil {
					return err
				}
			}
			if err := tx.Create(&model.NarrationRevision{ID: planSnapshotID, EpisodeID: v.ID, Revision: v.Revision, SRT: v.SRT, StateJSON: previous, CreatedAt: time.Now()}).Error; err != nil {
				return err
			}
		}
		applied := tx.Model(&model.NarrationTask{}).Where("episode_id = ? AND task_id = ? AND applied = ?", v.ID, taskID, false).Updates(map[string]any{"applied": true, "apply_error": ""})
		if applied.Error != nil {
			return applied.Error
		}
		if applied.RowsAffected != 1 {
			return ErrNarrationRevision
		}
		return nil
	})
	if err == nil {
		v.Revision = nextRevision
	}
	return err
}

// Historical selected media stay protected until the owning episode is removed.
func (r *Repository) NarrationResourceReferences(user string, ids []string) ([]ResourceDirectReference, error) {
	out := []ResourceDirectReference{}
	if len(ids) == 0 || !r.db.Migrator().HasTable(&model.NarrationEpisode{}) {
		return out, nil
	}
	var projects []model.NarrationProject
	projectQuery := r.db.Model(&model.NarrationProject{})
	if user != "" {
		projectQuery = projectQuery.Where("user_id = ?", user)
	}
	if err := projectQuery.Find(&projects).Error; err != nil {
		return nil, err
	}
	for _, p := range projects {
		for _, id := range ids {
			if strings.Contains(p.AssetsJSON, `"`+id+`"`) {
				out = append(out, ResourceDirectReference{Kind: "文案解说作品资产", ID: p.ID, Title: p.Name, ResourceID: id})
			}
		}
	}
	var episodes []model.NarrationEpisode
	q := r.db.Model(&model.NarrationEpisode{})
	if user != "" {
		q = q.Where("user_id = ?", user)
	}
	if err := q.Find(&episodes).Error; err != nil {
		return nil, err
	}
	for _, e := range episodes {
		var history []model.NarrationRevision
		if err := r.db.Where("episode_id = ?", e.ID).Find(&history).Error; err != nil {
			return nil, err
		}
		docs := []string{e.StateJSON}
		for _, h := range history {
			docs = append(docs, h.StateJSON)
		}
		for _, id := range ids {
			for _, doc := range docs {
				if strings.Contains(doc, `"`+id+`"`) {
					out = append(out, ResourceDirectReference{Kind: "文案解说", ID: e.ID, Title: e.Title, ResourceID: id})
					break
				}
			}
		}
	}
	return out, nil
}
