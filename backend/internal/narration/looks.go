package narration

import "fmt"

// ResolveShotLooks remaps temporary model IDs and sends the chosen look instead
// of its base image. Individual frames may choose different looks of one person.
func ResolveShotLooks(assets []Asset, shots []Shot, remap map[string]string) error {
	pool := map[string]Asset{}
	for _, a := range assets {
		pool[a.ID] = a
	}
	resolve := func(ids []string, allowChanges bool) ([]string, error) {
		mapped := make([]string, 0, len(ids))
		looks := map[string]string{}
		for _, id := range ids {
			if next, ok := remap[id]; ok {
				id = next
			}
			a, ok := pool[id]
			if !ok {
				return nil, fmt.Errorf("镜头引用了不存在的资产：%s", id)
			}
			if a.ParentID != "" {
				if prior := looks[a.ParentID]; prior != "" && prior != id && !allowChanges {
					return nil, fmt.Errorf("同一镜头不能为同一角色选择多套造型：%s", pool[a.ParentID].Name)
				}
				looks[a.ParentID] = id
			}
			mapped = append(mapped, id)
		}
		out, seen := []string{}, map[string]bool{}
		for _, id := range mapped {
			if seen[id] || (!allowChanges && looks[id] != "") {
				continue
			}
			seen[id] = true
			out = append(out, id)
		}
		return out, nil
	}
	for i := range shots {
		shot := &shots[i]
		var err error
		shot.AssetIDs, err = resolve(shot.AssetIDs, len(shot.Frames) > 0)
		if err != nil {
			return err
		}
		if shot.ReferenceAssetIDs != nil {
			refs, err := resolve(*shot.ReferenceAssetIDs, len(shot.Frames) > 0)
			if err != nil {
				return err
			}
			shot.ReferenceAssetIDs = &refs
		}
		for j := range shot.Frames {
			shot.Frames[j].AssetIDs, err = resolve(shot.Frames[j].AssetIDs, false)
			if err != nil {
				return err
			}
		}
		if len(shot.Frames) > 0 {
			// Frame-only choices must reach the segment's automatic image references.
			frameIDs, baseUsed, hasLook := []string{}, map[string]bool{}, map[string]bool{}
			for _, frame := range shot.Frames {
				for _, id := range frame.AssetIDs {
					frameIDs = append(frameIDs, id)
					if a := pool[id]; a.ParentID != "" {
						hasLook[a.ParentID] = true
					} else {
						baseUsed[id] = true
					}
				}
			}
			combined := []string{}
			for _, id := range append(shot.AssetIDs, frameIDs...) {
				if hasLook[id] && !baseUsed[id] {
					continue
				}
				combined = append(combined, id)
			}
			shot.AssetIDs, err = resolve(combined, true)
			if err != nil {
				return err
			}
		}
	}
	return nil
}
