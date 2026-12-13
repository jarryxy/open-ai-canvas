package narration

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"strings"
	"unicode/utf8"
)

// The model supplies only visual decisions and relative times. Identity,
// media, cue assignments and absolute time belong to the saved episode.
type rewriteFrame struct {
	Blocking
	StartMs     *int64   `json:"startMs"`
	EndMs       *int64   `json:"endMs"`
	AssetIDs    []string `json:"assetIds"`
	SceneIDs    []string `json:"sceneIds"`
	ShotSize    string   `json:"shotSize"`
	Camera      string   `json:"camera"`
	Transition  string   `json:"transition"`
	ImagePrompt string   `json:"imagePrompt"`
	Action      string   `json:"action"`
	Movement    string   `json:"movement"`
}

func validateRewriteBody(body string) error {
	if body == "" || utf8.RuneCountInString(body) > 12000 {
		return errors.New("请提供 1 至 12000 字的完整视频提示词")
	}
	if strings.HasPrefix(body, "```") || (strings.HasPrefix(body, "{") || strings.HasPrefix(body, "[")) && json.Valid([]byte(body)) {
		return errors.New("视频提示词须为拍摄正文，不能包含分镜数据或代码围栏")
	}
	return nil
}

func rewriteCast(ids []string, pool map[string]Asset) map[string]bool {
	cast := map[string]bool{}
	for _, id := range ids {
		if a := pool[id]; a.Kind == "character" {
			if a.ParentID != "" {
				id = a.ParentID
			}
			cast[id] = true
		}
	}
	return cast
}

func rewriteAssetPool(shot Shot, assets []Asset) (map[string]Asset, map[string]bool) {
	pool := make(map[string]Asset, len(assets))
	for _, a := range assets {
		pool[a.ID] = a
	}
	shot.ReferenceAssetIDs = nil // Off-screen references are not part of the cast.
	return pool, rewriteCast(ShotAssetIDs(shot), pool)
}

// Offer the same character identities that adoption will accept, including
// their existing looks. Scenes and props can be selected across the episode.
func RewriteAssetSelection(shot Shot, assets []Asset) map[string]bool {
	_, cast := rewriteAssetPool(shot, assets)
	allowed := make(map[string]bool, len(assets))
	for _, a := range assets {
		root := a.ID
		if a.ParentID != "" {
			root = a.ParentID
		}
		allowed[a.ID] = a.Kind != "character" || cast[root]
	}
	return allowed
}

func RewriteShot(original Shot, assets []Asset, cues []Cue, mode, candidate string) (Shot, error) {
	next := original
	if mode == "prompt" {
		next.VideoPrompt = strings.TrimSpace(candidate)
		return next, validateRewriteBody(next.VideoPrompt)
	}
	if mode != "smart" && mode != "redesign" {
		return Shot{}, errors.New("请选择有效的本段修改范围")
	}
	var result struct {
		Frames      []rewriteFrame `json:"frames"`
		VideoPrompt string         `json:"videoPrompt"`
	}
	decoder := json.NewDecoder(strings.NewReader(candidate))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&result) != nil || decoder.Decode(new(any)) != io.EOF {
		return Shot{}, errors.New("AI 返回的本段分镜格式有误或包含不可修改的字段，请重新生成候选")
	}
	next.VideoPrompt = strings.TrimSpace(result.VideoPrompt)
	if err := validateRewriteBody(next.VideoPrompt); err != nil {
		return Shot{}, err
	}
	if len(result.Frames) == 0 {
		return Shot{}, errors.New("候选至少需要一个画面镜头")
	}
	pool, cast := rewriteAssetPool(original, assets)
	scenes := map[string]bool{}
	for _, a := range assets {
		scenes[a.ID] = a.Kind == "scene"
	}
	selectedCues := map[string]bool{}
	for _, id := range original.CueIDs {
		selectedCues[id] = true
	}
	for _, frame := range original.Frames {
		for _, id := range frame.CueIDs {
			selectedCues[id] = true
		}
	}
	next.Frames = make([]Frame, 0, len(result.Frames))
	var cursor int64
	visible := map[string]bool{}
	var ordered []string
	for i, f := range result.Frames {
		if f.StartMs == nil || f.EndMs == nil || *f.StartMs != cursor || *f.EndMs <= cursor || *f.EndMs > original.EndMs-original.StartMs {
			return Shot{}, fmt.Errorf("第 %d 镜时间不连续或超出本段，须从 0 毫秒起连续覆盖本段", i+1)
		}
		cursor = *f.EndMs
		if !validScenes(f.SceneIDs, scenes) {
			return Shot{}, fmt.Errorf("第 %d 镜场景归属不存在、重复或类型无效", i+1)
		}
		frame := Frame{Blocking: f.Blocking, StartMs: original.StartMs + *f.StartMs, EndMs: original.StartMs + cursor,
			ShotSize: strings.TrimSpace(f.ShotSize), Camera: strings.TrimSpace(f.Camera), Transition: strings.TrimSpace(f.Transition),
			ImagePrompt: strings.TrimSpace(f.ImagePrompt), Action: strings.TrimSpace(f.Action), Movement: strings.TrimSpace(f.Movement),
			AssetIDs: f.AssetIDs, SceneIDs: f.SceneIDs, CueIDs: []string{}}
		if frame.ShotSize == "" || frame.Camera == "" || frame.Action == "" || frame.ImagePrompt == "" || frame.Movement == "" || f.AssetIDs == nil {
			return Shot{}, fmt.Errorf("第 %d 镜需要完整的景别、运镜、画面、动作、运动和出镜资产列表", i+1)
		}
		if frame.Transition == "" {
			frame.Transition = "cut"
		}
		if i < len(original.Frames) {
			frame.ID = original.Frames[i].ID
		} else if i == 0 {
			frame.ID = original.ID
		} else {
			// Stable across the preview and the second validation at adoption.
			frame.ID = fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%s/%d/%d", original.ID, i, frame.StartMs))))[:32]
		}
		for _, cue := range cues {
			if selectedCues[cue.ID] && cue.StartMs < frame.EndMs && cue.EndMs > frame.StartMs {
				frame.CueIDs = append(frame.CueIDs, cue.ID)
			}
		}
		seen := map[string]bool{}
		for _, id := range f.AssetIDs {
			a, ok := pool[id]
			if !ok || seen[id] {
				return Shot{}, fmt.Errorf("第 %d 镜引用的资产不存在或重复", i+1)
			}
			actor := id
			if a.ParentID != "" {
				actor = a.ParentID
			}
			if a.Kind == "character" && seen[actor] {
				return Shot{}, fmt.Errorf("第 %d 镜同一人物只能选择一种造型", i+1)
			}
			seen[actor], seen[id] = true, true
			if !visible[id] {
				ordered = append(ordered, id)
				visible[id] = true
			}
		}
		next.Frames = append(next.Frames, frame)
	}
	if cursor != original.EndMs-original.StartMs {
		return Shot{}, errors.New("候选镜头没有覆盖本段完整时长")
	}
	if !maps.Equal(cast, rewriteCast(ordered, pool)) {
		return Shot{}, errors.New("本段人物身份发生变化，请保留原出镜人物，只选用其已有造型")
	}
	return NormalizeShot(next, assets, cues), nil
}
