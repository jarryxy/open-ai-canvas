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
var ErrNarrationPromptBusy = errors.New("提示词与当前生成任务冲突")

func (r *Repository) SetNarrationApplyError(id, message string) error {
	return r.db.Model(&model.NarrationTask{}).Where("id = ? AND applied = ? AND COALESCE(apply_error, '') <> ?", id, false, message).UpdateColumn("apply_error", message).Error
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
func (r *Repository) NarrationGenerationProject(user, id string) (*model.NarrationProject, error) {
	var project model.NarrationProject
	err := r.db.Omit("AssetsJSON").Where("user_id = ? AND id = ?", user, id).First(&project).Error
	return &project, err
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
		return saveNarrationEpisodeRevision(tx, v, &old, snapshotID)
	})
}

// 与任务准入串行检查。其他段视频仍需按当前版本回写，正文的上一版由 PreviousPrompt 保留。
func narrationPromptGate(tx *gorm.DB, v *model.NarrationEpisode, previous string, targets map[string]bool, applyingTask bool, concurrentPortraits ...string) (bool, error) {
	gate := tx.Model(&model.NarrationEpisode{}).Where("id = ? AND user_id = ? AND revision = ? AND state_json = ?", v.ID, v.UserID, v.Revision, previous).
		UpdateColumn("updated_at", gorm.Expr("updated_at"))
	if gate.Error != nil {
		return false, gate.Error
	}
	if gate.RowsAffected != 1 {
		return false, ErrNarrationRevision
	}
	var pending []model.NarrationTask
	query := tx.Table("narration_tasks AS n").Select("n.kind, n.target_id").Joins("LEFT JOIN tasks t ON t.id = n.task_id").
		Where("n.episode_id = ? AND n.revision = ? AND n.applied = ?", v.ID, v.Revision, false).
		Where("n.task_id = '' OR t.status IN ? OR (t.status = 'succeeded' AND COALESCE(n.apply_error,'') = '' AND "+latestNarrationBinding+")", []string{"pending", "queued", "running"})
	if applyingTask {
		query = query.Where("n.kind = 'video'")
	}
	if len(concurrentPortraits) > 0 {
		query = query.Where("n.kind <> 'image' OR n.target_id NOT IN ?", concurrentPortraits)
	}
	if err := query.Scan(&pending).Error; err != nil {
		return false, err
	}
	for _, task := range pending {
		if task.Kind != "video" || task.TargetID == "" || targets[task.TargetID] {
			return false, ErrNarrationPromptBusy
		}
	}

	if len(pending) > 0 {
		return true, nil
	}
	var queued int64
	err := tx.Model(&model.NarrationJob{}).Where("episode_id=? AND revision=? AND kind='video' AND status IN ?", v.ID, v.Revision, []string{"queued", "dispatching"}).Count(&queued).Error
	return queued > 0, err
}

func (r *Repository) SaveNarrationPrompt(v *model.NarrationEpisode, previous, snapshotID, target string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		active, err := narrationPromptGate(tx, v, previous, map[string]bool{target: true}, false)
		if err != nil {
			return err
		}
		if !active {
			old := *v
			old.StateJSON = previous
			return saveNarrationEpisodeRevision(tx, v, &old, snapshotID)
		}
		return tx.Model(&model.NarrationEpisode{}).Where("id = ? AND user_id = ?", v.ID, v.UserID).
			Updates(map[string]any{"state_json": v.StateJSON, "released": v.Released, "updated_at": time.Now()}).Error
	})
}

func saveNarrationEpisodeRevision(tx *gorm.DB, v, old *model.NarrationEpisode, snapshotID string) error {
	v.Revision = old.Revision + 1
	v.UpdatedAt = time.Now()
	res := tx.Model(&model.NarrationEpisode{}).Where("id = ? AND user_id = ? AND revision = ? AND state_json = ?", v.ID, v.UserID, old.Revision, old.StateJSON).Updates(map[string]any{"title": v.Title, "file_name": v.FileName, "revision": v.Revision, "duration_ms": v.DurationMs, "srt": v.SRT, "state_json": v.StateJSON, "released": v.Released, "updated_at": v.UpdatedAt})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return ErrNarrationRevision
	}
	return tx.Create(&model.NarrationRevision{ID: snapshotID, EpisodeID: v.ID, Revision: old.Revision, SRT: old.SRT, StateJSON: old.StateJSON, CreatedAt: time.Now()}).Error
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
		if err := tx.Where("episode_id = ? AND user_id = ?", id, user).Delete(&model.NarrationPromptExport{}).Error; err != nil {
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
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := lockNarrationBatchProject(tx, user, id); err != nil {
			return err
		}
		if err := tx.Where("project_id=?", id).Delete(&model.NarrationJob{}).Error; err != nil {
			return err
		}
		if err := tx.Where("project_id=?", id).Delete(&model.NarrationAssetBatch{}).Error; err != nil {
			return err
		}
		if err := tx.Where("project_id=? AND user_id=?", id, user).Delete(&model.NarrationPromptExport{}).Error; err != nil {
			return err
		}
		return tx.Where("user_id = ? AND id = ?", user, id).Delete(&model.NarrationProject{}).Error
	})
}
func (r *Repository) NarrationTasks(episode string) ([]model.NarrationTask, error) {
	rows := []model.NarrationTask{}
	err := r.db.Where("episode_id = ?", episode).Order("created_at desc, id desc").Find(&rows).Error
	return rows, err
}

func (r *Repository) NarrationEpisodeTasks(user, episode string) ([]model.Task, error) {
	var tasks []model.Task
	err := r.db.Where("user_id = ? AND id IN (SELECT task_id FROM narration_tasks WHERE episode_id = ?)", user, episode).Find(&tasks).Error
	return tasks, err
}

type NarrationQueueBinding struct {
	model.NarrationTask
	TargetLabel string `json:"targetLabel,omitempty"`
}

// History has its own cursor so older attempts cannot displace current work.
func (r *Repository) NarrationQueueBindings(user, project string, history bool, before string) ([]NarrationQueueBinding, error) {
	var rows []NarrationQueueBinding
	current := "(n.revision = e.revision AND " + latestNarrationBinding + ")"
	query := r.db.Table("narration_tasks AS n").Joins("JOIN narration_episodes e ON e.id=n.episode_id").Where("e.project_id=? AND e.user_id=?", project, user)
	if history {
		query = query.Where("NOT " + current).Limit(121)
		if before != "" {
			query = query.Where("(n.created_at,n.id) < (SELECT b.created_at,b.id FROM narration_tasks b JOIN narration_episodes ep ON ep.id=b.episode_id WHERE b.id=? AND ep.project_id=? AND ep.user_id=?)", before, project, user)
		}
	} else {
		query = query.Where(current)
	}
	err := query.Select("n.id,n.episode_id,n.revision,n.kind,n.target_id,n.task_id,n.applied,n.apply_error,n.created_at").Order("n.created_at DESC,n.id DESC").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	episodeIDs := map[string]bool{}
	for _, row := range rows {
		if row.TargetID != "" {
			episodeIDs[row.EpisodeID] = true
		}
	}
	if len(episodeIDs) == 0 {
		return rows, nil
	}
	ids := make([]string, 0, len(episodeIDs))
	for id := range episodeIDs {
		ids = append(ids, id)
	}
	key := "json_extract(a.value,'$.id')"
	name := "json_extract(a.value,'$.name')"
	ordinal := "CAST(a.key + 1 AS TEXT)"
	assets := "json_each(NULLIF(e.state_json,''),'$.assets') a"
	shots := "json_each(NULLIF(e.state_json,''),'$.shots') a"
	if r.db.Dialector.Name() == "postgres" {
		key = "a.value->>'id'"
		name = "a.value->>'name'"
		ordinal = "CAST(a.ordinality AS TEXT)"
		assets = "jsonb_array_elements(NULLIF(NULLIF(e.state_json,'')::jsonb->'assets','null'::jsonb)) a"
		shots = "jsonb_array_elements(NULLIF(NULLIF(e.state_json,'')::jsonb->'shots','null'::jsonb)) WITH ORDINALITY a"
	}
	filter := " WHERE e.user_id=? AND e.project_id=? AND e.id IN ?"
	var targets []struct{ EpisodeID, TargetID, Label string }
	err = r.db.Raw("SELECT e.id AS episode_id,"+key+" AS target_id,'镜头 ' || "+ordinal+" AS label FROM narration_episodes e, "+shots+filter+" UNION ALL SELECT e.id,"+key+","+name+" FROM narration_episodes e, "+assets+filter, user, project, ids, user, project, ids).Scan(&targets).Error
	if err != nil {
		return nil, err
	}
	type labelKey struct{ episode, target string }
	labels := map[labelKey]string{}
	for _, t := range targets {
		labels[labelKey{t.EpisodeID, t.TargetID}] = t.Label
	}
	for i := range rows {
		rows[i].TargetLabel = labels[labelKey{rows[i].EpisodeID, rows[i].TargetID}]
	}
	return rows, nil
}

func (r *Repository) NarrationQueueTasks(user string, ids []string) ([]model.Task, error) {
	var tasks []model.Task
	if len(ids) == 0 {
		return tasks, nil
	}
	err := r.db.Select("id,status,stage,media_stage,provider_request_id,provider_cancel_status,error,billing_order_id,created_at,started_at,completed_at").Where("user_id=? AND id IN ?", user, ids).Find(&tasks).Error
	return tasks, err
}

type NarrationSummaryTask struct {
	model.NarrationTask
	Status         model.TaskStatus
	Error          string
	BillingOrderID string
}

func (r *Repository) NarrationSummaryTasks(user, project string, episodeIDs ...string) ([]NarrationSummaryTask, error) {
	var rows []NarrationSummaryTask
	query := r.db.Table("narration_tasks AS n").
		Select("n.id, n.episode_id, n.revision, n.kind, n.target_id, n.task_id, n.request_key, n.applied, n.apply_error, n.created_at, t.status, t.error, t.billing_order_id").
		Joins("JOIN narration_episodes e ON e.id = n.episode_id").
		Joins("LEFT JOIN tasks t ON t.id = n.task_id AND t.user_id = e.user_id").
		Where("e.user_id = ? AND e.project_id = ?", user, project).
		Order("n.created_at DESC, n.id DESC")
	if len(episodeIDs) > 0 {
		query = query.Where("e.id IN ? AND n.revision = e.revision", episodeIDs)
	}
	err := query.Scan(&rows).Error
	return rows, err
}
func (r *Repository) NarrationTaskBinding(episode, task string) (*model.NarrationTask, error) {
	var row model.NarrationTask
	result := r.db.Where("episode_id=? AND task_id=?", episode, task).Order("created_at DESC,id DESC").Limit(1).Find(&row)
	if result.Error != nil || result.RowsAffected == 0 {
		return nil, result.Error
	}
	return &row, nil
}

func (r *Repository) NarrationTaskForRequest(episode, key string) (*model.NarrationTask, error) {
	var row model.NarrationTask
	result := r.db.Where("episode_id = ? AND request_key = ?", episode, key).Limit(1).Find(&row)
	if result.RowsAffected == 0 || result.Error != nil {
		return nil, result.Error
	}
	return &row, nil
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

type NarrationResult struct {
	Previous, TaskID, SnapshotID string
	RequireLatest                bool
	PlannedCharacters            []string
	PromptTargets                map[string]bool
	Import                       *NarrationImport
}

func (r *Repository) ApplyNarrationResult(v *model.NarrationEpisode, change NarrationResult) error {
	previous, taskID, planSnapshotID := change.Previous, change.TaskID, change.SnapshotID
	plannedCharacters, promptTargets := change.PlannedCharacters, change.PromptTargets
	nextRevision := v.Revision
	err := r.db.Transaction(func(tx *gorm.DB) error {
		source := "生成"
		if change.Import != nil {
			source = "外部导入"
			active, err := change.Import.claim(tx, v, change)
			if err != nil {
				return err
			}
			if active {
				planSnapshotID = ""
			}
		} else if promptTargets != nil {
			active, err := narrationPromptGate(tx, v, previous, promptTargets, true)
			if err != nil {
				return err
			}
			if active {
				planSnapshotID = ""
			}
		}
		if planSnapshotID != "" {
			nextRevision++
		}
		if err := syncNarrationAssets(tx, v.UserID, v.ProjectID, v.ID, &v.StateJSON, previous, source, taskID); err != nil {
			return err
		}
		res := tx.Model(&model.NarrationEpisode{}).Where("id = ? AND user_id = ? AND revision = ? AND state_json = ?", v.ID, v.UserID, v.Revision, previous).Updates(map[string]any{"state_json": v.StateJSON, "revision": nextRevision, "updated_at": time.Now()})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return ErrNarrationRevision
		}
		if change.RequireLatest {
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
		if change.Import != nil {
			return nil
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
