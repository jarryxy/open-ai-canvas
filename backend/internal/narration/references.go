package narration

import (
	"fmt"
	"regexp"
	"strconv"
)

var imageReferenceNumber = regexp.MustCompile(`(?:参考图|图)\s*([0-9]+)`)

// An explicit selection, including an empty one, replaces automatic references.
func VideoReferenceIDs(shot Shot) []string {
	if shot.ReferenceAssetIDs != nil {
		return *shot.ReferenceAssetIDs
	}
	return ShotAssetIDs(shot)
}

// Includes script and explicit generation references for deletion and version checks.
func ShotAssetIDs(shot Shot) []string {
	ids := append([]string{}, shot.AssetIDs...)
	ids = append(ids, shot.SceneIDs...)
	if shot.ReferenceAssetIDs != nil {
		ids = append(ids, (*shot.ReferenceAssetIDs)...)
	}
	for _, frame := range shot.Frames {
		ids = append(ids, frame.AssetIDs...)
		ids = append(ids, frame.SceneIDs...)
	}
	seen := map[string]bool{}
	result := []string{}
	for _, id := range ids {
		if !seen[id] {
			result = append(result, id)
			seen[id] = true
		}
	}
	return result
}

func RemapShotAsset(shot *Shot, from, to string) {
	remap := func(ids []string) []string {
		result := []string{}
		seen := map[string]bool{}
		for _, id := range ids {
			if id == from {
				id = to
			}
			if !seen[id] {
				result = append(result, id)
				seen[id] = true
			}
		}
		return result
	}
	shot.AssetIDs = remap(shot.AssetIDs)
	for _, bindings := range []map[string]string{shot.PromptBindings, shot.PreviousBindings} {
		for name, id := range bindings {
			if id == from {
				bindings[name] = to
			}
		}
	}
	if shot.SceneIDs != nil {
		shot.SceneIDs = remap(shot.SceneIDs)
	}
	if shot.ReferenceAssetIDs != nil {
		ids := remap(*shot.ReferenceAssetIDs)
		shot.ReferenceAssetIDs = &ids
	}
	for i := range shot.Frames {
		shot.Frames[i].AssetIDs = remap(shot.Frames[i].AssetIDs)
		if shot.Frames[i].SceneIDs != nil {
			shot.Frames[i].SceneIDs = remap(shot.Frames[i].SceneIDs)
		}
	}
}

func ValidateReferenceNumbers(prompt string, sent int) error {
	for _, match := range imageReferenceNumber.FindAllStringSubmatch(prompt, -1) {
		number, err := strconv.Atoi(match[1])
		if err != nil || number < 1 || number > sent {
			return fmt.Errorf("提示词中的%s不是本段实际发送的参考图（实发 %d 张），请修改编号或调整资产", match[0], sent)
		}
	}
	return nil
}
