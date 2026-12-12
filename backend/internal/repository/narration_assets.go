package repository

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"gorm.io/gorm"
	"time"
	"yingce/backend/internal/kernel"
	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
)

func assetJSON(v any) string { b, _ := json.Marshal(v); return string(b) }

type NarrationImageStatus struct {
	Stage             string
	MediaStage        string
	ProviderRequestID string
	EpisodeID         string
	Revision          int64
	TargetID          string
	TaskID            string
	ApplyError        string
	Status            *string
	InputJSON         string
}

func (r *Repository) NarrationProjectImageStatuses(user, project string, targets ...string) ([]NarrationImageStatus, error) {
	var rows []NarrationImageStatus
	query := r.db.Table("narration_tasks AS n").
		Select("n.episode_id, n.revision, n.target_id, n.task_id, n.apply_error, t.status, t.input_json,t.stage,t.media_stage,t.provider_request_id").
		Joins("JOIN narration_episodes e ON e.id = n.episode_id AND e.revision = n.revision").
		Joins("LEFT JOIN tasks t ON t.id = n.task_id AND t.user_id = e.user_id").
		Where("e.project_id = ? AND e.user_id = ? AND n.kind = ? AND n.applied = ?", project, user, "image", false).
		Where(latestNarrationBinding)
	if len(targets) > 0 {
		query = query.Where("n.target_id IN ?", targets)
	}
	err := query.Scan(&rows).Error
	return rows, err
}

func (r *Repository) NarrationSelectedAssets(user, project string, ids []string, links bool) ([]narration.Asset, map[string]string, error) {
	key := "json_extract(a.value,'$.id')"
	members := "json_each(NULLIF(e.state_json,''),'$.assets')"
	if r.db.Dialector.Name() == "postgres" {
		key = "a.value ->> 'id'"
		members = "jsonb_array_elements(NULLIF(NULLIF(e.state_json,'')::jsonb -> 'assets','null'::jsonb))"
	}
	var raw []string
	err := r.db.Raw("SELECT CAST(a.value AS TEXT) FROM narration_projects p, "+narrationCatalogueRows(r.db)+" AS a WHERE p.user_id = ? AND p.id = ? AND "+key+" IN ?", user, project, ids).Scan(&raw).Error
	if err != nil {
		return nil, nil, err
	}
	assets := make([]narration.Asset, len(raw))
	for i, s := range raw {
		if err := json.Unmarshal([]byte(s), &assets[i]); err != nil {
			return nil, nil, err
		}
	}
	first := map[string]string{}
	if links {
		var rows []struct {
			AssetID   string
			EpisodeID string
		}
		err = r.db.Raw("SELECT "+key+" AS asset_id,e.id AS episode_id FROM narration_episodes e, "+members+" AS a WHERE e.user_id = ? AND e.project_id = ? AND "+key+" IN ? ORDER BY e.sort_order,e.created_at,e.id", user, project, ids).Scan(&rows).Error
		for _, row := range rows {
			if first[row.AssetID] == "" {
				first[row.AssetID] = row.EpisodeID
			}
		}
	}
	return assets, first, err
}

func narrationCatalogueRows(db *gorm.DB) string {
	if db.Dialector.Name() == "postgres" {
		return "jsonb_array_elements(NULLIF(NULLIF(p.assets_json,'')::jsonb, 'null'::jsonb))"
	}
	return "json_each(NULLIF(p.assets_json,''))"
}

// The catalogue and episode snapshots store assets in JSON arrays. Return only
// the matching object and episode keys, without loading other episodes' state.
func (r *Repository) NarrationGenerationAsset(user, project, id, episodeID string) (*narration.Asset, string, error) {
	catalogue := narrationCatalogueRows(r.db)
	episodeAssets := "json_each(NULLIF(state_json,''), '$.assets')"
	matches := "json_extract(a.value, '$.id') = ?"
	if r.db.Dialector.Name() == "postgres" {
		episodeAssets = "jsonb_array_elements(NULLIF(NULLIF(state_json,'')::jsonb -> 'assets', 'null'::jsonb))"
		matches = "a.value ->> 'id' = ?"
	}
	var raw, linkedID string
	// The hint usually comes from the catalogue. Check that single row first;
	// the ordered fallback also handles stale hints and unlinked catalogue items.
	member := "EXISTS (SELECT 1 FROM " + episodeAssets + " AS a WHERE " + matches + ")"
	scope := " FROM narration_episodes e WHERE e.project_id = p.id AND e.user_id = p.user_id AND "
	fallback := "(SELECT e.id" + scope + member + " ORDER BY e.sort_order,e.created_at,e.id LIMIT 1)"
	linked := "COALESCE(" + fallback + ", '')"
	args := []any{id}
	if episodeID != "" {
		linked = "COALESCE((SELECT e.id" + scope + "e.id = ? AND " + member + "), " + fallback + ", '')"
		args = []any{episodeID, id, id}
	}
	args = append(args, user, project, id)
	err := r.db.Raw("SELECT CAST(a.value AS TEXT), "+linked+" FROM narration_projects p, "+catalogue+" AS a WHERE p.user_id = ? AND p.id = ? AND "+matches+" LIMIT 1", args...).Row().Scan(&raw, &linkedID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	var asset narration.Asset
	if err := json.Unmarshal([]byte(raw), &asset); err != nil {
		return nil, "", err
	}
	return &asset, linkedID, nil
}

// Project the exact episode-local object used for prompt construction and admission.
func narrationEpisodeAssetSQL(db *gorm.DB) string {
	if db.Dialector.Name() == "postgres" {
		return "(SELECT CAST(a.value AS TEXT) FROM jsonb_array_elements(NULLIF(NULLIF(state_json,'')::jsonb -> 'assets','null'::jsonb)) a WHERE a.value ->> 'id' = ? LIMIT 1)"
	}
	return "(SELECT CAST(a.value AS TEXT) FROM json_each(NULLIF(state_json,''),'$.assets') a WHERE json_extract(a.value,'$.id') = ? LIMIT 1)"
}

type NarrationImageEpisode struct {
	model.NarrationEpisode
	AssetJSON string
}

func (r *Repository) NarrationImageEpisode(user, project, episode, asset string) (*NarrationImageEpisode, error) {
	var row NarrationImageEpisode
	err := r.db.Model(&model.NarrationEpisode{}).Select("id, project_id, user_id, revision, updated_at, "+narrationEpisodeAssetSQL(r.db)+" AS asset_json", asset).
		Where("user_id = ? AND project_id = ? AND id = ?", user, project, episode).Take(&row).Error
	if err == nil && row.AssetJSON == "" {
		return nil, ErrNarrationRevision
	}
	return &row, err
}

// Link an existing catalogue entry without reconciling or editing other assets.
// The same project lock protects catalogue writes and task admission.
func (r *Repository) LinkNarrationGenerationAsset(user, project string, asset narration.Asset, snapshotID string, apply func(*model.NarrationEpisode, []narration.Asset) error) (string, error) {
	var episodeID string
	err := r.db.Transaction(func(tx *gorm.DB) error {
		gate := tx.Model(&model.NarrationProject{}).Where("id = ? AND user_id = ?", project, user).UpdateColumn("updated_at", gorm.Expr("updated_at"))
		if gate.Error != nil {
			return gate.Error
		}
		if gate.RowsAffected != 1 {
			return gorm.ErrRecordNotFound
		}
		scoped := &Repository{db: tx}
		current, linked, err := scoped.NarrationGenerationAsset(user, project, asset.ID, "")
		if err != nil {
			return err
		}
		if current == nil || current.Version != asset.Version {
			return ErrNarrationRevision
		}
		if linked != "" {
			episodeID = linked
			return nil
		}
		var episode model.NarrationEpisode
		result := tx.Where("user_id = ? AND project_id = ?", user, project).Order("sort_order, created_at, id").Limit(1).Find(&episode)
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		family := []narration.Asset{*current}
		var related []string
		query := tx.Table("narration_projects p, "+narrationCatalogueRows(tx)+" AS a").Select("CAST(a.value AS TEXT)").Where("p.id = ? AND p.user_id = ?", project, user)
		if current.Kind == "character" {
			if current.ParentID != "" {
				query = query.Where("a.value ->> 'id' = ?", current.ParentID)
			} else {
				query = query.Where("a.value ->> 'parentId' = ?", current.ID)
			}
			if err := query.Scan(&related).Error; err != nil {
				return err
			}
		}
		for _, raw := range related {
			var member narration.Asset
			if err := json.Unmarshal([]byte(raw), &member); err != nil {
				return err
			}
			family = append(family, member)
		}
		previous := episode
		if err := apply(&episode, family); err != nil {
			return err
		}
		episodeID = episode.ID
		return saveNarrationEpisodeRevision(tx, &episode, &previous, snapshotID)
	})
	return episodeID, err
}

// Keep the project catalogue and episode snapshots in one transaction. Episode
// snapshots remain self-contained for task input, exports and revision recovery.
func syncNarrationAssets(tx *gorm.DB, user, project, episodeID string, stateJSON *string, previous, source string, taskIDs ...string) error {
	var p model.NarrationProject
	gate := tx.Model(&model.NarrationProject{}).Where("id = ? AND user_id = ?", project, user).UpdateColumn("updated_at", time.Now())
	if gate.Error != nil {
		return gate.Error
	}
	if gate.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	if err := tx.Where("id = ? AND user_id = ?", project, user).First(&p).Error; err != nil {
		return err
	}
	var catalogue []narration.Asset
	if p.AssetsJSON != "" {
		if err := json.Unmarshal([]byte(p.AssetsJSON), &catalogue); err != nil {
			return err
		}
	}
	var before, after struct {
		Assets []narration.Asset `json:"assets"`
	}
	if err := json.Unmarshal([]byte(previous), &before); err != nil {
		return err
	}
	if err := json.Unmarshal([]byte(*stateJSON), &after); err != nil {
		return err
	}
	taskID := ""
	if len(taskIDs) > 0 {
		taskID = taskIDs[0]
	}
	catalogue, nextAssets, changed, visual, err := narration.ReconcileAssets(catalogue, before.Assets, after.Assets, source, taskID)
	if errors.Is(err, narration.ErrAssetRevision) {
		return ErrNarrationRevision
	}
	if err != nil {
		return err
	}
	after.Assets = nextAssets
	var state map[string]json.RawMessage
	if err := json.Unmarshal([]byte(*stateJSON), &state); err != nil {
		return err
	}
	state["assets"] = json.RawMessage(assetJSON(after.Assets))
	markNarrationAssetShots(state, visual)
	*stateJSON = assetJSON(state)
	if len(changed) == 0 {
		return nil
	}
	var episodes []model.NarrationEpisode
	if err := tx.Where("project_id = ? AND user_id = ? AND id <> ?", project, user, episodeID).Find(&episodes).Error; err != nil {
		return err
	}
	for _, other := range episodes {
		var doc map[string]json.RawMessage
		if err := json.Unmarshal([]byte(other.StateJSON), &doc); err != nil {
			return err
		}
		var assets []narration.Asset
		if err := json.Unmarshal(doc["assets"], &assets); err != nil {
			return err
		}
		touched := false
		for i, a := range assets {
			if next, ok := changed[a.ID]; ok && a.Version > 0 {
				assets[i] = next
				touched = true
			}
		}
		if !touched {
			continue
		}
		doc["assets"] = json.RawMessage(assetJSON(assets))
		markNarrationAssetShots(doc, visual)
		// Preserve the revision for independent in-flight targets; image application
		// additionally checks the asset version captured in its task input.
		res := tx.Model(&model.NarrationEpisode{}).Where("id = ? AND state_json = ?", other.ID, other.StateJSON).Updates(map[string]any{"state_json": assetJSON(doc), "updated_at": time.Now()})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return ErrNarrationRevision
		}
	}
	return tx.Model(&model.NarrationProject{}).Where("id = ? AND user_id = ?", p.ID, user).UpdateColumn("assets_json", assetJSON(catalogue)).Error
}

// UpdateNarrationCatalogue updates the project library and episodes that already reference each asset.
func (r *Repository) UpdateNarrationCatalogue(user, project string, assets []narration.Asset, source string) error {
	state := assetJSON(map[string]any{"assets": assets})
	return r.db.Transaction(func(tx *gorm.DB) error {
		return syncNarrationAssets(tx, user, project, "", &state, "{}", source)
	})
}

func markNarrationAssetShots(doc map[string]json.RawMessage, visual map[string]bool) {
	var shots []narration.Shot
	if json.Unmarshal(doc["shots"], &shots) != nil {
		return
	}
	stale := false
	for i, shot := range shots {
		for _, id := range narration.ShotAssetIDs(shot) {
			if visual[id] {
				if markNarrationVisualChange(&shots[i]) {
					stale = true
				}
				break
			}
		}
	}
	if stale {
		doc["shots"] = json.RawMessage(assetJSON(shots))
		doc["sampleApproved"] = json.RawMessage("false")
	}
}

// A legacy episode has no saved review basis. Mark the affected body before
// its first read can initialize a baseline from the already changed catalogue.
func markNarrationVisualChange(s *narration.Shot) bool {
	if s.VideoPrompt != "" && s.PromptSourceHash == "" {
		s.PromptSourceHash = "changed-asset"
	}
	if s.ResourceID != "" {
		s.AssetsStale = true
		if s.VideoReviewHash == "" {
			s.VideoReviewHash = "changed-asset"
		}
	}
	return s.ResourceID != "" || s.VideoPrompt != ""
}

func (r *Repository) NarrationAssetCatalogue(user, project string) ([]narration.Asset, error) {
	p, err := r.NarrationProject(user, project)
	if err != nil {
		return nil, err
	}
	out := []narration.Asset{}
	if p.AssetsJSON != "" {
		err = json.Unmarshal([]byte(p.AssetsJSON), &out)
		return out, err
	}
	return out, nil
}

func (r *Repository) DeleteNarrationAsset(user, project, id string, version int64) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		var p model.NarrationProject
		if err := tx.Model(&model.NarrationProject{}).Where("id = ? AND user_id = ?", project, user).UpdateColumn("updated_at", time.Now()).Error; err != nil {
			return err
		}
		if err := tx.Where("id = ? AND user_id = ?", project, user).First(&p).Error; err != nil {
			return err
		}
		var assets []narration.Asset
		if err := json.Unmarshal([]byte(p.AssetsJSON), &assets); err != nil {
			return err
		}
		next := []narration.Asset{}
		found := false
		var removed, parent narration.Asset
		for _, a := range assets {
			if a.ParentID == id {
				return fmt.Errorf("请先删除所属造型")
			}
			if a.ID == id {
				if a.Version != version {
					return ErrNarrationRevision
				}
				found = true
				removed = a
			} else {
				next = append(next, a)
			}
		}
		if !found {
			return gorm.ErrRecordNotFound
		}
		if removed.ParentID != "" {
			for _, a := range assets {
				if a.ID == removed.ParentID && a.Kind == "character" && a.ParentID == "" {
					parent = a
				}
			}
			if parent.ID == "" {
				return fmt.Errorf("造型缺少所属角色，无法回到基础造型")
			}
		}
		var episodes []model.NarrationEpisode
		if err := tx.Where("project_id = ? AND user_id = ?", project, user).Find(&episodes).Error; err != nil {
			return err
		}
		for _, e := range episodes {
			var doc map[string]json.RawMessage
			if err := json.Unmarshal([]byte(e.StateJSON), &doc); err != nil {
				return err
			}
			var shots []narration.Shot
			_ = json.Unmarshal(doc["shots"], &shots)
			remapped := false
			for i, shot := range shots {
				for _, ref := range narration.ShotAssetIDs(shot) {
					if ref == id {
						if parent.ID == "" {
							return fmt.Errorf("资产仍被镜头引用，请先解除引用")
						}
						narration.RemapShotAsset(&shots[i], id, parent.ID)
						markNarrationVisualChange(&shots[i])
						remapped = true
						break
					}
				}
			}
			var local []narration.Asset
			_ = json.Unmarshal(doc["assets"], &local)
			keep := []narration.Asset{}
			hasParent := false
			removedLocal := false
			for _, a := range local {
				hasParent = hasParent || a.ID == parent.ID
				if a.ID != id {
					keep = append(keep, a)
				} else {
					removedLocal = true
				}
			}
			if !removedLocal && !remapped {
				continue
			}
			if remapped {
				if !hasParent {
					keep = append(keep, parent)
				}
				doc["shots"] = json.RawMessage(assetJSON(shots))
				doc["sampleApproved"] = json.RawMessage("false")
			}
			doc["assets"] = json.RawMessage(assetJSON(keep))
			res := tx.Model(&model.NarrationEpisode{}).Where("id = ? AND state_json = ?", e.ID, e.StateJSON).Updates(map[string]any{"state_json": assetJSON(doc), "revision": e.Revision + 1})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected != 1 {
				return ErrNarrationRevision
			}
		}
		return tx.Model(&model.NarrationProject{}).Where("id = ? AND user_id = ?", project, user).UpdateColumn("assets_json", assetJSON(next)).Error
	})
}

func (r *Repository) MergeNarrationAsset(user, project string, source, target narration.Asset) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		var p model.NarrationProject
		if err := tx.Model(&model.NarrationProject{}).Where("id = ? AND user_id = ?", project, user).UpdateColumn("updated_at", time.Now()).Error; err != nil {
			return err
		}
		if err := tx.Where("id = ? AND user_id = ?", project, user).First(&p).Error; err != nil {
			return err
		}
		var catalogue []narration.Asset
		if err := json.Unmarshal([]byte(p.AssetsJSON), &catalogue); err != nil {
			return err
		}
		matched := 0
		for _, a := range catalogue {
			if a.ID == source.ID {
				if a.Version != source.Version {
					return ErrNarrationRevision
				}
				matched++
			}
			if a.ID == target.ID {
				if a.Version != target.Version {
					return ErrNarrationRevision
				}
				matched++
			}
		}
		if matched != 2 {
			return gorm.ErrRecordNotFound
		}
		target.Version++
		target.Versions = append(target.Versions, source.Versions...)
		if source.ResourceID != "" && len(source.Versions) == 0 {
			target.Versions = append(target.Versions, narration.AssetVersion{ID: kernel.NewID(), ResourceID: source.ResourceID, Source: "合并资产", Prompt: source.ImagePrompt, CreatedAt: time.Now().UTC().Format(time.RFC3339Nano)})
		}
		names := map[string]bool{target.Name: true}
		for _, name := range target.Aliases {
			names[name] = true
		}
		for _, name := range append([]string{source.Name}, source.Aliases...) {
			if !names[name] && len(target.Aliases) < 30 {
				target.Aliases = append(target.Aliases, name)
				names[name] = true
			}
		}
		next := []narration.Asset{}
		for _, a := range catalogue {
			if a.ID == source.ID {
				continue
			}
			if a.ID == target.ID {
				a = target
			}
			if a.ParentID == source.ID {
				a.ParentID = target.ID
				a.Version++
			}
			next = append(next, a)
		}
		if err := narration.ValidateLookCounts(next); err != nil {
			return err
		}
		var episodes []model.NarrationEpisode
		if err := tx.Where("project_id = ? AND user_id = ?", project, user).Find(&episodes).Error; err != nil {
			return err
		}
		for _, e := range episodes {
			var doc map[string]json.RawMessage
			if err := json.Unmarshal([]byte(e.StateJSON), &doc); err != nil {
				return err
			}
			var assets []narration.Asset
			var shots []narration.Shot
			if err := json.Unmarshal(doc["assets"], &assets); err != nil {
				return err
			}
			if err := json.Unmarshal(doc["shots"], &shots); err != nil {
				return err
			}
			touched := false
			hasTarget := false
			keep := []narration.Asset{}
			for _, a := range assets {
				if a.ID == source.ID {
					touched = true
					continue
				}
				if a.ID == target.ID {
					a = target
					hasTarget = true
					touched = true
				}
				if a.ParentID == source.ID {
					for _, updated := range next {
						if updated.ID == a.ID {
							a = updated
							break
						}
					}
					touched = true
				}
				keep = append(keep, a)
			}
			if !touched {
				continue
			}
			if !hasTarget {
				keep = append(keep, target)
			}
			for i, shot := range shots {
				for _, id := range narration.ShotAssetIDs(shot) {
					if id == source.ID {
						markNarrationVisualChange(&shots[i])
					}
				}
				narration.RemapShotAsset(&shots[i], source.ID, target.ID)
			}
			doc["assets"] = json.RawMessage(assetJSON(keep))
			doc["shots"] = json.RawMessage(assetJSON(shots))
			doc["sampleApproved"] = json.RawMessage("false")
			if err := tx.Create(&model.NarrationRevision{ID: kernel.NewID(), EpisodeID: e.ID, Revision: e.Revision, SRT: e.SRT, StateJSON: e.StateJSON, CreatedAt: time.Now()}).Error; err != nil {
				return err
			}
			res := tx.Model(&model.NarrationEpisode{}).Where("id = ? AND revision = ? AND state_json = ?", e.ID, e.Revision, e.StateJSON).Updates(map[string]any{"state_json": assetJSON(doc), "revision": e.Revision + 1, "updated_at": time.Now()})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected != 1 {
				return ErrNarrationRevision
			}
		}
		return tx.Model(&model.NarrationProject{}).Where("id = ? AND user_id = ?", project, user).UpdateColumn("assets_json", assetJSON(next)).Error
	})
}
