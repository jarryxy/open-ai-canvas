package narration

import (
	"errors"
	"fmt"
	"reflect"
	"time"
	"yingce/backend/internal/production"
)

var ErrAssetRevision = errors.New("资产已修改，请刷新后重试")
var ErrAssetLocked = errors.New("资产已锁定，请先解除锁定")
var ErrAssetLookLimit = errors.New("每个角色最多 6 套造型")

func ValidateLookCounts(assets []Asset) error {
	counts := map[string]int{}
	for _, asset := range assets {
		if asset.ParentID != "" {
			counts[asset.ParentID]++
			if counts[asset.ParentID] > production.MaxCharacterLooks {
				return ErrAssetLookLimit
			}
		}
	}
	return nil
}

// VisualAssets excludes audition-only character voices from silent production inputs.
func VisualAssets(assets []Asset) []Asset {
	result := append([]Asset(nil), assets...)
	for i := range result {
		result[i].VoiceInstructions = ""
		result[i].VoiceProfileID = ""
		result[i].VoiceSampleResourceID = ""
	}
	return result
}

// ReconcileAssets applies shared identity, image history and lock rules without storage side effects.
func ReconcileAssets(catalogue, before, after []Asset, source, taskID string) ([]Asset, []Asset, map[string]Asset, map[string]bool, error) {
	old := map[string]Asset{}
	for _, a := range before {
		old[a.ID] = a
	}
	changed := map[string]Asset{}
	visual := map[string]bool{}
	for i, a := range after {
		index := -1
		for j, c := range catalogue {
			if c.ID == a.ID {
				index = j
				break
			}
		}
		var current Asset
		if index >= 0 {
			current = catalogue[index]
		} else if v, ok := old[a.ID]; ok {
			current = v
		}
		if index >= 0 && reflect.DeepEqual(current, a) {
			after[i] = current
			continue
		}
		if prior, ok := old[a.ID]; ok && reflect.DeepEqual(prior, a) && index >= 0 {
			after[i] = current
			continue
		}
		if index >= 0 && a.Version != current.Version {
			return nil, nil, nil, nil, ErrAssetRevision
		}
		if current.Locked && current.ResourceID != a.ResourceID && source != "手动采用" && source != "画布采用" {
			return nil, nil, nil, nil, ErrAssetLocked
		}
		if a.ID == "" {
			return nil, nil, nil, nil, fmt.Errorf("资产 ID 不能为空")
		}
		a.Versions = current.Versions
		if current.ResourceID != "" && len(a.Versions) == 0 {
			a.Versions = append(a.Versions, AssetVersion{ID: fmt.Sprintf("%s-%d", a.ID, time.Now().UnixNano()), ResourceID: current.ResourceID, Source: "原参考图", Prompt: current.ImagePrompt, CreatedAt: time.Now().UTC().Format(time.RFC3339Nano)})
		}
		if a.ResourceID != "" && a.ResourceID != current.ResourceID {
			a.Versions = append(a.Versions, AssetVersion{ID: fmt.Sprintf("%s-%d", a.ID, time.Now().UnixNano()), ResourceID: a.ResourceID, Source: source, TaskID: taskID, Prompt: a.ImagePrompt, CreatedAt: time.Now().UTC().Format(time.RFC3339Nano)})
			if source != "生成" && source != "迁移" {
				a.Locked = true
			}
		}
		a.Version = current.Version + 1
		visual[a.ID] = current.ID != "" && (a.ResourceID != current.ResourceID || a.Description != current.Description || a.ImagePrompt != current.ImagePrompt || a.ImageStyle != current.ImageStyle || a.ParentID != current.ParentID)
		if index >= 0 {
			catalogue[index] = a
		} else {
			catalogue = append(catalogue, a)
		}
		after[i] = a
		changed[a.ID] = a
	}
	if err := ValidateLookCounts(catalogue); err != nil {
		return nil, nil, nil, nil, err
	}
	return catalogue, after, changed, visual, nil
}
