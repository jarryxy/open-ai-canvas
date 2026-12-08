package narration

import (
	"fmt"
	"strings"
	"yingce/backend/internal/kernel"
	"yingce/backend/internal/production"
)

// MergeExtractedAssets resolves model-local IDs before linking looks. Existing edits
// are authoritative; generated descriptions never become complete image prompts.
func MergeExtractedAssets(catalogue, existing, extracted []Asset) ([]Asset, map[string]string, error) {
	pool := map[string]Asset{}
	for _, a := range append(append([]Asset{}, catalogue...), existing...) {
		pool[a.ID] = a
	}
	out := append([]Asset{}, existing...)
	included := map[string]bool{}
	for _, a := range out {
		included[a.ID] = true
	}
	include := func(a Asset) {
		if !included[a.ID] {
			out = append(out, a)
			included[a.ID] = true
		}
		pool[a.ID] = a
	}
	ids := map[string]string{}
	input := map[string]Asset{}
	for _, a := range extracted {
		if a.ID == "" || input[a.ID].ID != "" || strings.TrimSpace(a.Name) == "" {
			return nil, nil, fmt.Errorf("提取资产 ID 和名称必填，ID 不可重复")
		}
		if a.Kind != "character" && a.Kind != "scene" && a.Kind != "prop" {
			return nil, nil, fmt.Errorf("提取资产类型无效")
		}
		input[a.ID] = a
	}
	// Two passes allow a look to precede its base in the model response.
	for _, looks := range []bool{false, true} {
		for _, a := range extracted {
			if (a.ParentID != "") != looks {
				continue
			}
			originalID := a.ID
			parentID := ""
			if looks {
				if declared, ok := input[a.ParentID]; ok && declared.ParentID != "" {
					return nil, nil, fmt.Errorf("造型不能属于另一套造型：%s", a.Name)
				}
				parentID = a.ParentID
				if mapped, ok := ids[parentID]; ok {
					parentID = mapped
				}
				parent, ok := pool[parentID]
				if !ok || parent.Kind != "character" || parent.ParentID != "" || a.Kind != "character" || originalID == a.ParentID {
					return nil, nil, fmt.Errorf("造型必须属于本作品的基础角色：%s", a.Name)
				}
				include(parent)
				if strings.TrimSpace(a.LookName) != "" {
					a.Name = a.LookName
				}
				a.Name = strings.TrimSpace(a.Name)
			}
			matches := map[string]Asset{}
			for _, v := range pool {
				if v.Kind != a.Kind || v.ParentID != parentID {
					continue
				}
				names := append([]string{v.Name, v.LookName}, v.Aliases...)
				for _, name := range names {
					if name != "" && production.NormalizeName(name) == production.NormalizeName(a.Name) {
						matches[v.ID] = v
					}
				}
			}
			if len(matches) > 1 {
				return nil, nil, fmt.Errorf("资产名称存在多个匹配，请先调整名称或别名：%s", a.Name)
			}
			if len(matches) == 0 && looks {
				// Like drama, base-look names and identical appearances reuse existing identity.
				parent := pool[parentID]
				if production.IsBaseLookName(a.Name) || (strings.TrimSpace(a.Description) != "" && production.NormalizeName(a.Description) == production.NormalizeName(parent.Description)) {
					matches[parent.ID] = parent
				} else if strings.TrimSpace(a.Description) != "" {
					for _, v := range pool {
						if v.ParentID == parentID && production.NormalizeName(v.Description) == production.NormalizeName(a.Description) {
							matches[v.ID] = v
						}
					}
				}
				if len(matches) > 1 {
					return nil, nil, fmt.Errorf("造型外观存在多个匹配：%s", a.Name)
				}
			}
			if len(matches) == 1 {
				for _, v := range matches {
					a = v
				}
			} else {
				if looks && strings.TrimSpace(a.Description) == "" {
					return nil, nil, fmt.Errorf("新造型缺少外观设定：%s", a.Name)
				}
				id := originalID
				if _, exists := pool[id]; exists {
					id = kernel.NewID()
				}
				a = Asset{ID: id, Kind: a.Kind, Name: strings.TrimSpace(a.Name), Description: strings.TrimSpace(a.Description), ParentID: parentID, Aliases: a.Aliases}
				if looks {
					a.LookName = a.Name
				}
			}
			ids[originalID] = a.ID
			include(a)
		}
	}
	all := make([]Asset, 0, len(pool))
	for _, a := range pool {
		all = append(all, a)
	}
	if err := ValidateLookCounts(all); err != nil {
		return nil, nil, err
	}
	return out, ids, nil
}
