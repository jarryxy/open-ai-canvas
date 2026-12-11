package repository

import (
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
