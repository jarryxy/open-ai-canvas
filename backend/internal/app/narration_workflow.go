package app

import (
	"encoding/json"
	"errors"
	"gorm.io/gorm"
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
		{settings.VideoContinuity, []string{"", "parallel", "scene_tail", "smart"}},
		{settings.SoundMode, []string{"", narrationSilent, narrationAudible}},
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
			shots[i] = narration.WithoutReview(narration.NormalizeShot(shots[i], state.Assets, nil))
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
	for i := range state.Shots {
		if state.Shots[i].ID == target {
			return narrationPredecessorAt(state, i)
		}
	}
	return nil
}

func narrationPredecessorAt(state NarrationState, i int) *narration.Shot {
	if state.Shots[i].Continuity == "restart" {
		return nil
	}
	return narrationAdjacentScene(state, i)
}

func narrationAdjacentScene(state NarrationState, i int) *narration.Shot {
	if i <= 0 || state.Shots[i-1].EndMs != state.Shots[i].StartMs {
		return nil
	}
	scene := func(s narration.Shot, last bool) string {
		frame := narrationBoundaryFrame(s, last)
		ids := narration.SceneIDs(frame.SceneIDs, frame.AssetIDs, state.Assets)
		if ids == nil {
			ids = narration.SceneIDs(s.SceneIDs, s.AssetIDs, state.Assets)
		}
		if len(ids) == 1 {
			return ids[0]
		}
		return ""
	}
	if place := scene(state.Shots[i], false); place != "" && place == scene(state.Shots[i-1], true) {
		return &state.Shots[i-1]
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
		policy, direction := "静音策略", "静音要求"
		if settings.SoundMode == narrationAudible {
			policy, direction = "有声策略", "有声要求"
		}
		switch kind {
		case "plan", "prompts", "rewrite":
			prompt += "\n分镜补充要求（不得改变字幕、时间、" + policy + "及输出格式）：" + rules
		case "video":
			prompt += "\n仅采用与拍摄正文和" + direction + "一致的视觉偏好：" + rules
		}
	}

	return prompt
}

func (s *Service) narrationVideoSettings(user string, p *model.NarrationProject, state NarrationState, req NarrationGenerationRequest, config map[string]any, refs []any) (string, []any, error) {
	profile, err := s.dramaVideoProfile(DramaModelChoice{LogicalModelID: req.LogicalModelID, ChannelID: stringValue(config["channelId"]), ModelKey: req.Model})
	if err != nil {
		// Without a declared profile, normal task admission remains authoritative.
		if p.Settings.SoundMode != narrationAudible && narrationContinuity(p, state, req.TargetID).previous == nil && p.Settings.VideoResolution == "" && p.Settings.ReferenceLimit == 0 {
			return "", refs, nil
		}
		return "", nil, err
	}
	if p.Settings.SoundMode == narrationAudible && !profile.GenerateAudio {
		return "", nil, BadAuthRequest(narrationUnsupportedSound)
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
	decision := narrationContinuity(p, state, req.TargetID).forModel(profile)
	if req.videoParentID != nil {
		parent := ""
		if decision.previous != nil {
			parent = decision.previous.ID
		}
		if parent != *req.videoParentID {
			return "", nil, BadAuthRequest("视频衔接方式已变更，请核对后重试")
		}
	}
	config["narrationContinuity"] = decision.Mode
	config["narrationContinuityReason"] = decision.Reason
	if prev := decision.previous; prev != nil {
		role := "reference_image"
		if decision.Mode == "reframe" {
			operation = "reference_to_video"
		} else {
			if !profile.supportsTailFrame() {
				return "", nil, BadAuthRequest("当前模型不支持同场景续接")
			}
			operation = profile.tailFrameOperation(len(refs) > 0 && profile.video.maxImagesFor("reference_to_video") > 1)
			if operation != "reference_to_video" || profile.tailFrameMode() != protocol.DramaTailFrameReference {
				role = "first_frame"
			}
		}
		if prev.ResourceID == "" {
			if !req.Preview {
				return "", nil, BadAuthRequest("请先采用上一同场景镜头的视频，或选择重新起幅仅用文字衔接")
			}
			config["narrationFirstFramePending"] = true
			return operation, []any{}, nil
		}
		if operation != "reference_to_video" && len(refs) > 0 && decision.shot.ReferenceAssetIDs != nil {
			return "", nil, BadAuthRequest("续接首帧无法同时使用手选参考图，请调整衔接或参考图")
		}
		var frame string
		if !req.checkReferencesOnly {
			frame, err = s.extractDramaTailFrame(user, prev.ResourceID, prev.SourceInMs+prev.EndMs-prev.StartMs)
			if err != nil {
				return "", nil, narrationTailFrameError(err)
			}
		}
		tail := map[string]any{"id": "continuation", "role": role, "storageKey": "resource:" + frame, "type": "image/png", "mimeType": "image/png"}
		if decision.Mode == "reframe" {
			tail["name"] = "上一段尾帧（空间参考）"
		}
		if operation == "reference_to_video" {
			refs = append([]any{tail}, refs...)
		} else {
			refs = []any{tail}
		}
		config["narrationPredecessor"] = narrationTailDependency(prev)
	} else if operation == "reference_to_video" && !profile.supports(operation) && profile.supports("text_to_video") && decision.shot != nil && decision.shot.ReferenceAssetIDs == nil {
		operation, refs = "text_to_video", nil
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
		if decision.previous != nil && decision.shot.ReferenceAssetIDs != nil {
			return "", nil, BadAuthRequest("手选参考图与前镜图合计超过容量，请减少参考图或调整衔接")
		}
		// Select by priority, then restore the original order of the retained images.
		for _, shot := range state.Shots {
			if shot.ID != req.TargetID || shot.ReferenceAssetIDs != nil {
				continue
			}
			rank := map[string]int{}
			for _, a := range state.Assets {
				switch a.Kind {
				case "character":
					rank[a.ID] = 2
				case "scene":
					rank[a.ID] = 1
				}
			}
			rank["continuation"] = 3
			indices := make([]int, len(refs))
			priorities := make([]int, len(refs))
			for i, raw := range refs {
				ref, _ := raw.(map[string]any)
				priorities[i] = rank[stringValue(ref["id"])]
				indices[i] = i
			}
			sort.SliceStable(indices, func(i, j int) bool { return priorities[indices[i]] > priorities[indices[j]] })
			sort.Ints(indices[:capacity])
			selected := make([]any, capacity)
			for i, index := range indices[:capacity] {
				selected[i] = refs[index]
			}
			refs = selected
			break
		}
		refs = refs[:capacity]
	}
	return operation, refs, nil
}

func narrationTailDependency(shot *narration.Shot) string {
	if shot == nil || shot.ResourceID == "" {
		return ""
	}
	return narrationJSON(struct {
		ResourceID string `json:"resourceId"`
		AtMs       int64  `json:"atMs"`
	}{shot.ResourceID, shot.SourceInMs + shot.EndMs - shot.StartMs})
}

// In-flight requests from the preceding implementation contain the entire
// predecessor; compare only the resource and the actual extraction position.
func narrationCompactTailDependency(saved string) string {
	var old narration.Shot
	if json.Unmarshal([]byte(saved), &old) == nil && old.ID != "" {
		return narrationTailDependency(&old)
	}
	return saved
}

func narrationSameTailDependency(saved string, current *narration.Shot) bool {
	want := narrationTailDependency(current)
	return saved == want || (want != "" && narrationCompactTailDependency(saved) == want)
}

// Only a generated take may have received a predecessor frame. Historical
// generated takes keep the task ID, so consult the submitted request when
// evidence is needed; uploads, canvas adoptions and unknown sources stay put.
func (s *Service) invalidateNarrationContinuations(user string, before NarrationState, after *NarrationState) error {
	oldIndex := make(map[string]int, len(before.Shots))
	for i, shot := range before.Shots {
		oldIndex[shot.ID] = i
	}
	for i := range after.Shots {
		target := &after.Shots[i]
		if target.ResourceID == "" || len(after.VideoTakes[target.ID]) == 0 {
			continue
		}
		previous := narrationPredecessorAt(*after, i)
		if j, ok := oldIndex[target.ID]; ok && before.Shots[j].ResourceID == target.ResourceID {
			if narrationTailDependency(narrationPredecessorAt(before, j)) == narrationTailDependency(previous) {
				continue
			}
		}
		takes := after.VideoTakes[target.ID]
		for j := range takes {
			take := &takes[j]
			if take.ResourceID != target.ResourceID || take.Source != "generated" {
				continue
			}
			if take.TailDependency == nil && take.TaskID != "" {
				task, err := s.repo.TaskForUser(user, take.TaskID)
				if errors.Is(err, gorm.ErrRecordNotFound) {
					break
				}
				if err != nil {
					return err
				}
				var input struct {
					Tail string `json:"narrationPredecessor"`
				}
				if json.Unmarshal([]byte(task.InputJSON), &input) == nil {
					compacted := narrationCompactTailDependency(input.Tail)
					take.TailDependency = &compacted
				}
			}
			if take.TailDependency != nil && *take.TailDependency != "" && !narrationSameTailDependency(*take.TailDependency, previous) {
				target.VideoReviewHash = "tail-changed"
				target.VideoStatus = "review"
				target.AssetsStale = true
				after.SampleApproved = false
			}
			break
		}
	}
	return nil
}
