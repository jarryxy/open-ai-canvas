package app

import (
	"sort"
	"strings"
	"unicode/utf8"
	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
)

func validateNarrationWorkflow(settings *model.NarrationSettings) error {
	for _, item := range []struct {
		value   string
		allowed []string
	}{
		{settings.ReviewMode, []string{"", "step", "every", "sample", "auto"}},
		{settings.MediaMode, []string{"", "manual", "auto"}},
		{settings.VideoContinuity, []string{"", "parallel", "scene_tail"}},
	} {
		found := false
		for _, v := range item.allowed {
			if v == item.value {
				found = true
			}
		}
		if !found {
			return BadAuthRequest("制作流程设置无效")
		}
	}
	if settings.ReferenceLimit < 0 || settings.ReferenceLimit > 20 {
		return BadAuthRequest("每镜头参考图上限必须为 0–20")
	}
	if utf8.RuneCountInString(settings.WorldNotes) > 1500 || utf8.RuneCountInString(settings.StoryboardRules) > 4000 || len(settings.VideoResolution) > 40 {
		return BadAuthRequest("制作设置内容过长")
	}
	return nil
}

func narrationNeedsApproval(p *model.NarrationProject, d *NarrationDetail) bool {
	return (p.Settings.ReviewMode == "every" || p.Settings.ReviewMode == "step" || p.Settings.ReviewMode == "") && !d.Approved
}

func narrationMediaAllowed(p *model.NarrationProject, d *NarrationDetail, kind string) bool {
	return !d.NeedsReview && (p.Settings.MediaMode != "manual" || d.MediaReleased) && (kind != "video" || !narrationNeedsApproval(p, d))
}

// Media uploads and trims must not revoke approval of unchanged text.
func narrationPlanChanged(before, after NarrationState) bool {
	text := func(state NarrationState) string {
		assets := append([]narration.Asset(nil), state.Assets...)
		shots := append([]narration.Shot(nil), state.Shots...)
		for i := range assets {
			assets[i].ResourceID = ""
			assets[i].Versions = nil
			assets[i].Version = 0
			assets[i].Locked = false
		}
		for i := range shots {
			shots[i].ResourceID = ""
			shots[i].SourceInMs = 0
			shots[i].AssetsStale = false
		}
		return narrationJSON(struct {
			Assets []narration.Asset
			Shots  []narration.Shot
		}{assets, shots})
	}
	return text(before) != text(after)
}

// Scene identity comes from the confirmed scene asset, not similarity of prose.
func narrationPreviousShot(state NarrationState, target string) *narration.Shot {
	scenes := map[string]bool{}
	for _, a := range state.Assets {
		if a.Kind == "scene" {
			scenes[a.ID] = true
		}
	}
	scene := func(s narration.Shot) string {
		id := ""
		for _, a := range s.AssetIDs {
			if scenes[a] {
				if id != "" {
					return ""
				}
				id = a
			}
		}
		return id
	}
	for i, shot := range state.Shots {
		if shot.ID == target && i > 0 {
			prev := state.Shots[i-1]
			if scene(shot) != "" && scene(shot) == scene(prev) && prev.EndMs == shot.StartMs {
				return &prev
			}
		}
	}
	return nil
}

func narrationPrioritizedAssets(state NarrationState) []narration.Asset {
	out := append([]narration.Asset(nil), state.Assets...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Kind == "character" && out[j].Kind != "character" })
	return out
}

func narrationWorkflowPrompt(settings model.NarrationSettings, kind, prompt string) string {
	if kind == "plan" || kind == "prompts" || kind == "video" {
		prompt += narrationStoryboardPrompt(settings.Storyboard)
	}
	if strings.TrimSpace(settings.WorldNotes) != "" {
		prompt += "\n作品世界锚卡（只约束画面，不得改写字幕和时间码）：\n" + settings.WorldNotes
	}
	if kind == "plan" || kind == "prompts" || kind == "video" {
		prompt += "\n分镜规则（不得改变字幕、时间码和总覆盖范围）：\n" + settings.StoryboardRules
		if settings.VideoContinuity == "scene_tail" {
			prompt += "\n相邻同场景镜头使用前镜实际采用片段的结束帧续接；换场重新起幅。每个镜头明确引用唯一场景资产 ID。"
		}
	}
	return prompt
}

func (s *Service) narrationVideoSettings(user string, p *model.NarrationProject, state NarrationState, req NarrationGenerationRequest, config map[string]any, refs []any) (string, []any, error) {
	profile, err := s.dramaVideoProfile(DramaModelChoice{LogicalModelID: req.LogicalModelID, ChannelID: stringValue(config["channelId"]), ModelKey: req.Model})
	if err != nil {
		// Without a declared profile, normal task admission remains authoritative.
		if p.Settings.VideoContinuity != "scene_tail" && p.Settings.VideoResolution == "" && p.Settings.ReferenceLimit == 0 {
			return "", refs, nil
		}
		return "", nil, err
	}
	screen := profile.screen(p.AspectRatio, p.Settings.VideoResolution)
	if screen.Issue != "" {
		return "", nil, BadAuthRequest(screen.Issue)
	}
	screen.apply(config)
	config["narrationMaxVideoSeconds"] = profile.maxSeconds()
	config["narrationPromptMaxChars"] = profile.PromptMaxChars
	operation := "text_to_video"
	if len(refs) > 0 {
		operation = "reference_to_video"
	}
	if p.Settings.VideoContinuity == "scene_tail" {
		if prev := narrationPreviousShot(state, req.TargetID); prev != nil {
			if prev.ResourceID == "" {
				if !req.Preview {
					return "", nil, BadAuthRequest("请先采用上一同场景镜头的视频")
				}
				config["narrationFirstFramePending"] = true
				return profile.tailFrameOperation(false), []any{}, nil
			}
			if !profile.supportsTailFrame() {
				return "", nil, BadAuthRequest("当前模型不支持同场景续接")
			}
			frame, err := s.extractDramaTailFrame(user, prev.ResourceID, prev.SourceInMs+prev.EndMs-prev.StartMs)
			if err != nil {
				return "", nil, narrationTailFrameError(err)
			}
			operation = profile.tailFrameOperation(false)
			role := "first_frame"
			if operation == "reference_to_video" {
				role = "reference_image"
			}
			refs = []any{map[string]any{"id": "continuation", "role": role, "storageKey": "resource:" + frame, "type": "image/png", "mimeType": "image/png"}}
			config["narrationPredecessor"] = narrationJSON(prev)
		}
	}
	if !profile.supports(operation) {
		return "", nil, BadAuthRequest("当前模型不支持所需视频生成方式")
	}
	max := profile.video.maxImagesFor(operation)
	config["narrationModelMaxImages"] = max
	capacity := max
	if p.Settings.ReferenceLimit > 0 && (capacity == 0 || p.Settings.ReferenceLimit < capacity) {
		capacity = p.Settings.ReferenceLimit
	}
	config["narrationReferenceCapacity"] = capacity
	if max > 0 && len(refs) > max {
		refs = refs[:max]
	}
	return operation, refs, nil
}

func invalidateNarrationContinuations(before NarrationState, after *NarrationState) {
	for i := range after.Shots {
		old := narrationPreviousShot(before, after.Shots[i].ID)
		next := narrationPreviousShot(*after, after.Shots[i].ID)
		if old != nil && narrationJSON(old) != narrationJSON(next) {
			after.Shots[i].ResourceID = ""
			after.Shots[i].SourceInMs = 0
			after.SampleApproved = false
		}
	}
}
