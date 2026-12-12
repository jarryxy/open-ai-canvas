package app

import (
	"fmt"
	"slices"

	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
	"yingce/backend/internal/production"
)

// groupId is a proposal in the planning response, never a saved shot ID.
// The service owns the actual boundaries and reference limits.
type narrationPlanResult struct {
	Assets []narration.Asset `json:"assets"`
	Shots  []struct {
		narration.Shot
		GroupID  string `json:"groupId"`
		Movement string `json:"movement"`
	} `json:"shots"`
}

type narrationGrouping struct {
	rules              model.NarrationStoryboard
	durations          production.DurationOptions
	maxFrames          int
	maxImages          int
	tailWithReferences bool
}

func narrationGroupingFor(rules model.NarrationStoryboard, profile dramaVideoProfile, referenceLimit int) narrationGrouping {
	g := narrationGrouping{rules: rules, durations: profile.Durations, maxFrames: 1}
	if rules.GenerationStrategy == "independent" || profile.video == nil || !profile.supports("reference_to_video") {
		return g
	}
	g.maxImages = profile.video.maxImagesFor("reference_to_video")
	if referenceLimit > 0 {
		g.maxImages = min(g.maxImages, referenceLimit)
	}
	// Reference capacity and usable time are hard constraints. Neither proves
	// that a model can execute a cut, so require an explicit director proposal.
	if g.maxImages < 2 || profile.maxSeconds() < 2 {
		return g
	}
	g.maxFrames = 2
	g.tailWithReferences = profile.supportsTailFrame() && profile.tailFrameOperation(true) == "reference_to_video"
	if rules.GenerationStrategy == "prefer" {
		g.maxFrames = 3
	}
	return g
}

func (g narrationGrouping) guide() string {
	if g.maxFrames < 2 {
		return "\n独立镜头。每个画面镜头单独生成，省略 groupId。不要输出嵌套 frames。"
	}
	strategy := "智能组合。优先选择有明确因果的短动作、问答或反应。"
	if g.rules.GenerationStrategy == "prefer" {
		strategy = "优先组合。在表演清晰的前提下尽量合并连续的简单镜头。"
	}
	return fmt.Sprintf("\n%s字幕条目决定时间，shots 逐个列出画面镜头，不嵌套 frames。仅将适合同一次视频生成的相邻镜头标上相同的非空 groupId，例如 g1。每组最多 %d 镜、%d 个出镜资产，每镜一个动作重点。保留每镜原时间、景别、资产、切镜和衔接标记。只组合同一场景、相同人物妆造、连续发生的简单表演。换场、跳时、回忆、换装、身份或关键道具揭露、高潮及复杂特效单独成段，省略 groupId。跨时空或换造型须重新起幅。", strategy, g.maxFrames, g.maxImages)
}

func (g narrationGrouping) seconds(ms int64) int {
	need := ms
	switch g.rules.SegmentMode {
	case "fixed":
		need = int64(g.rules.SegmentSeconds) * 1000
	case "range":
		need = max(need, int64(g.rules.SegmentMinSeconds)*1000)
	}
	n := production.SnapVideoSeconds(need, g.durations)
	if int64(n)*1000 < max(ms, need) || g.rules.SegmentMode == "fixed" && n != g.rules.SegmentSeconds ||
		g.rules.SegmentMode == "range" && n > g.rules.SegmentMaxSeconds {
		return 0
	}
	return n
}

func narrationUnion(first, second []string) []string {
	out := slices.Clone(first)
	for _, id := range second {
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

func (g narrationGrouping) canJoin(left, right narration.Shot, assets map[string]narration.Asset) bool {
	if left.EndMs != right.StartMs || len(left.Frames) >= g.maxFrames || len(right.Frames) > 1 ||
		left.ReferenceAssetIDs != nil || right.ReferenceAssetIDs != nil || right.Continuity == "scene_tail" {
		return false
	}
	ids := narrationUnion(narration.VideoReferenceIDs(left), narration.VideoReferenceIDs(right))
	if len(ids) > g.maxImages {
		return false
	}
	location := func(s narration.Shot) string {
		ids := s.SceneIDs
		if ids == nil {
			for _, id := range s.AssetIDs {
				if assets[id].Kind == "scene" {
					ids = append(ids, id)
				}
			}
		}
		if len(ids) == 1 && assets[ids[0]].Kind == "scene" {
			return ids[0]
		}
		return ""
	}
	place := location(left)
	if place == "" || place != location(right) {
		return false
	}
	actors := 0
	for _, id := range ids {
		switch assets[id].Kind {
		case "prop":
			// A newly introduced prop in the shared references could appear
			// before the cut that is meant to reveal it.
			if !slices.Contains(left.AssetIDs, id) {
				return false
			}
		case "character":
			if !slices.Contains(left.AssetIDs, id) || !slices.Contains(right.AssetIDs, id) {
				return false
			}
			actors++
		}
	}
	if actors == 0 || actors > 2 {
		return false
	}
	combined := g.seconds(right.EndMs - left.StartMs)
	return combined > 0 && combined <= g.seconds(left.EndMs-left.StartMs)+g.seconds(right.EndMs-right.StartMs)
}

func (g narrationGrouping) organize(shots []narration.Shot, assets []narration.Asset, groups map[string]string) []narration.Shot {
	if g.maxFrames < 2 || len(groups) == 0 {
		return shots
	}
	pool := map[string]narration.Asset{}
	for _, a := range assets {
		pool[a.ID] = a
	}
	out := make([]narration.Shot, 0, len(shots))
	for _, shot := range shots {
		key := groups[shot.ID]
		if key == "" || len(out) == 0 || groups[out[len(out)-1].ID] != key || !g.canJoin(out[len(out)-1], shot, pool) {
			out = append(out, shot)
			continue
		}
		left := &out[len(out)-1]
		if len(left.Frames) == 0 {
			left.Frames = []narration.Frame{narrationFrameFromShot(*left)}
		}
		left.Frames = append(left.Frames, narrationFrameFromShot(shot))
		left.CueIDs = narrationUnion(left.CueIDs, shot.CueIDs)
		left.AssetIDs = narrationUnion(left.AssetIDs, shot.AssetIDs)
		left.EndMs = shot.EndMs
		left.Action += "；" + shot.Action
		if !g.tailWithReferences || len(narration.VideoReferenceIDs(*left)) == g.maxImages {
			left.Continuity = "restart"
		}
	}
	return out
}

func narrationVisualFrames(shot narration.Shot) []narration.Frame {
	if len(shot.Frames) > 0 {
		return shot.Frames
	}
	return []narration.Frame{narrationFrameFromShot(shot)}
}

func narrationFrameFromShot(shot narration.Shot) narration.Frame {
	if len(shot.Frames) == 1 {
		return shot.Frames[0]
	}
	return narration.FrameFromShot(shot)
}
