package app

import (
	"sort"
	"strings"
	"unicode/utf8"
	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
	"yingce/backend/internal/protocol"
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
		assets := narration.VisualAssets(state.Assets)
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

func narrationUsesContinuation(p *model.NarrationProject, state NarrationState, target string) bool {
	for _, shot := range state.Shots {
		if shot.ID == target {
			return shot.Continuity == "scene_tail" || (shot.Continuity == "" && p.Settings.VideoContinuity == "scene_tail")
		}
	}
	return false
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
			if shot.Continuity == "restart" {
				return nil
			}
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
	if kind == "plan" || kind == "prompts" || kind == "video" || kind == "rewrite" {
		prompt += narrationStoryboardPrompt(settings.Storyboard, kind)
	}
	if strings.TrimSpace(settings.WorldNotes) != "" {
		prompt += "\n世界设定（仅体现当前已揭示的可见细节）：" + strings.TrimSpace(settings.WorldNotes)
	}
	if rules := strings.TrimSpace(settings.StoryboardRules); rules != "" {
		switch kind {
		case "plan", "prompts", "rewrite":
			prompt += "\n分镜补充要求（不得改变字幕、时间、静音策略及输出格式）：" + rules
		case "video":
			prompt += "\n仅采用与拍摄正文和静音要求一致的视觉偏好：" + rules
		}
	}
	if kind == "plan" && settings.VideoContinuity == "scene_tail" {
		prompt += "\n同场景仅在前镜结束构图可直接作为本镜起幅时续接尾帧。换观察对象需要新构图时也用 \"continuity\":\"restart\" 重新起幅，保持人物和道具状态，不从上一构图移动过来。每个镜头明确引用唯一场景资产 ID。"
	}
	return prompt
}

func (s *Service) narrationVideoSettings(user string, p *model.NarrationProject, state NarrationState, req NarrationGenerationRequest, config map[string]any, refs []any) (string, []any, error) {
	profile, err := s.dramaVideoProfile(DramaModelChoice{LogicalModelID: req.LogicalModelID, ChannelID: stringValue(config["channelId"]), ModelKey: req.Model})
	if err != nil {
		// Without a declared profile, normal task admission remains authoritative.
		if !narrationUsesContinuation(p, state, req.TargetID) && p.Settings.VideoResolution == "" && p.Settings.ReferenceLimit == 0 {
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
	if narrationUsesContinuation(p, state, req.TargetID) {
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
			var frame string
			// Checking a text candidate only needs the reference slot and role.
			if !req.checkReferencesOnly {
				frame, err = s.extractDramaTailFrame(user, prev.ResourceID, prev.SourceInMs+prev.EndMs-prev.StartMs)
				if err != nil {
					return "", nil, narrationTailFrameError(err)
				}
			}
			operation = profile.tailFrameOperation(len(refs) > 0 && profile.video.maxImagesFor("reference_to_video") > 1)
			role := "first_frame"
			if operation == "reference_to_video" && profile.tailFrameMode() == protocol.DramaTailFrameReference {
				role = "reference_image"
			}
			tail := map[string]any{"id": "continuation", "role": role, "storageKey": "resource:" + frame, "type": "image/png", "mimeType": "image/png"}
			if operation == "reference_to_video" {
				refs = append([]any{tail}, refs...)
			} else {
				refs = []any{tail}
			}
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
	if capacity > 0 && len(refs) > capacity {
		refs = refs[:capacity]
	}
	return operation, refs, nil
}

func invalidateNarrationContinuations(before NarrationState, after *NarrationState, projects ...*model.NarrationProject) {
	for i := range after.Shots {
		if len(projects) > 0 && !narrationUsesContinuation(projects[0], before, after.Shots[i].ID) && !narrationUsesContinuation(projects[0], *after, after.Shots[i].ID) {
			continue
		}
		old := narrationPreviousShot(before, after.Shots[i].ID)
		next := narrationPreviousShot(*after, after.Shots[i].ID)
		if (old != nil || next != nil) && narrationJSON(old) != narrationJSON(next) {
			after.Shots[i].ResourceID = ""
			after.Shots[i].SourceInMs = 0
			after.SampleApproved = false
		}
	}
}
