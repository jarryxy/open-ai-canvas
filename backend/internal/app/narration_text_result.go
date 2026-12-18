package app

import (
	"encoding/json"
	"fmt"
	"strings"

	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
	"yingce/backend/internal/repository"
)

type narrationTextSnapshot struct {
	Targets        map[string]bool            `json:"narrationPromptTargets,omitempty"`
	Selected       bool                       `json:"narrationSelectedPrompts,omitempty"`
	Bases          map[string]string          `json:"narrationPromptBases,omitempty"`
	Rules          *model.NarrationStoryboard `json:"narrationStoryboard,omitempty"`
	Video          model.NarrationModelChoice `json:"narrationVideoChoice,omitempty"`
	ReferenceLimit int                        `json:"narrationReferenceLimit,omitempty"`
}

func buildNarrationTextSnapshot(p *model.NarrationProject, e *model.NarrationEpisode, state NarrationState, req NarrationGenerationRequest, targets map[string]bool) narrationTextSnapshot {
	var snapshot narrationTextSnapshot
	switch req.Kind {
	case "plan":
		rules := narrationStoryboard(p.Settings.Storyboard)
		snapshot.Rules = &rules
		snapshot.Video = p.Settings.Models["video"]
		snapshot.ReferenceLimit = p.Settings.ReferenceLimit
	case "prompts":
		snapshot.Targets = targets
		snapshot.Selected = targets != nil && !req.FillMissing
		snapshot.Bases = make(map[string]string)
		cues, _, _ := narration.ParseSRT(e.SRT)
		for i, shot := range state.Shots {
			if req.TargetID != "" && shot.ID != req.TargetID || targets != nil && !targets[shot.ID] {
				continue
			}
			snapshot.Bases[shot.ID] = narrationDigest(narrationPromptBasis(state, i, cues), shot.VideoPrompt, shot.PromptSource)
		}
	}
	return snapshot
}

func (snapshot narrationTextSnapshot) attach(input map[string]any, includeProtected bool) {
	if snapshot.Rules != nil {
		input["narrationStoryboard"] = *snapshot.Rules
		input["narrationVideoChoice"] = snapshot.Video
		input["narrationReferenceLimit"] = snapshot.ReferenceLimit
	}
	if snapshot.Bases != nil {
		input["narrationPromptBases"] = snapshot.Bases
		input["narrationIncludeProtected"] = includeProtected
	}
	if snapshot.Targets != nil {
		input["narrationPromptTargets"] = snapshot.Targets
	}
	if snapshot.Selected {
		input["narrationSelectedPrompts"] = true
	}
}

// Prepare the same candidate for task completion and external preview. Only the
// repository commit consumes an export or marks a provider task as applied.
func (s *Service) prepareNarrationTextResult(user string, project *model.NarrationProject, e *model.NarrationEpisode, state NarrationState, kind, targetID, text string, snapshot narrationTextSnapshot, change *repository.NarrationResult) error {
	cues, _, _ := narration.ParseSRT(e.SRT)
	fillingPrompts := false
	var writtenPrompts map[string]bool
	var err error
	if kind == "prompts" {
		writtenPrompts = map[string]bool{}
		state.Approved, state.MediaReleased, state.SampleApproved = false, false, false
		if state.NeedsReview {
			return BadAuthRequest("请先确认本集分镜")
		}

		var rewritten struct {
			Shots []struct {
				ID          string `json:"id"`
				VideoPrompt string `json:"videoPrompt"`
			} `json:"shots"`
		}
		expectedCount := len(state.Shots)
		if expectedCount == 0 {
			return BadAuthRequest("本集没有可回写的片场")
		}
		if targetID != "" {
			expectedCount = 1
		}
		if snapshot.Targets != nil {
			fillingPrompts = !snapshot.Selected
			expectedCount = len(snapshot.Targets)
		}
		if json.Unmarshal([]byte(text), &rewritten) != nil || rewritten.Shots == nil {
			return BadAuthRequest("视频提示词结果格式错误，请检查 JSON 中的 shots 数组")
		}
		if len(rewritten.Shots) != expectedCount {
			return BadAuthRequest(fmt.Sprintf("视频提示词数量不匹配，预期 %d 段，实际返回 %d 段", expectedCount, len(rewritten.Shots)))
		}
		prompts := map[string]string{}
		for i, shot := range rewritten.Shots {
			if targetID != "" && shot.ID != targetID {
				return BadAuthRequest("提示词结果不是当前目标段")
			}
			if snapshot.Targets != nil && !snapshot.Targets[shot.ID] {
				return BadAuthRequest(fmt.Sprintf("视频提示词镜头不匹配，请检查第 %d 条的 ID", i+1))
			}
			if _, exists := prompts[shot.ID]; exists || strings.TrimSpace(shot.VideoPrompt) == "" {
				return BadAuthRequest(fmt.Sprintf("视频提示词为空或镜头重复，请检查第 %d 条", i+1))
			}
			prompts[shot.ID] = strings.TrimSpace(shot.VideoPrompt)
		}
		for i := range state.Shots {
			if snapshot.Targets != nil && !snapshot.Targets[state.Shots[i].ID] {
				continue
			}
			if targetID != "" && state.Shots[i].ID != targetID {
				continue
			}
			prompt, exists := prompts[state.Shots[i].ID]
			if !exists {
				return BadAuthRequest("视频提示词镜头不匹配")
			}
			delete(prompts, state.Shots[i].ID)
			basis := narrationPromptBasis(state, i, cues)
			if snapshot.Bases != nil && snapshot.Bases[state.Shots[i].ID] != narrationDigest(basis, state.Shots[i].VideoPrompt, state.Shots[i].PromptSource) {
				return BadAuthRequest("分镜或正文已变化，旧任务结果未覆盖新稿")
			}
			if fillingPrompts && (state.Shots[i].ResourceID != "" || strings.TrimSpace(state.Shots[i].VideoPrompt) != "") {
				continue
			}
			if state.Shots[i].ResourceID != "" && state.Shots[i].VideoPrompt != prompt {
				state.Shots[i].AssetsStale = true
			}
			old := state.Shots[i]
			writtenPrompts[old.ID] = true
			state.Shots[i].VideoPrompt = prompt
			acceptNarrationBody(&state.Shots[i], old, "ai", basis)
			bindNarrationMentions(&state.Shots[i], state.Assets)
			state.Shots[i].PromptReferenceHash = narrationLogicalReferences(state.Shots[i], state.Assets)
		}
		if len(prompts) != 0 {
			return BadAuthRequest("视频提示词镜头不匹配")
		}
		state.SampleApproved = false
	} else if kind == "plan" || kind == "assets" {
		state.Approved, state.MediaReleased, state.SampleApproved = false, false, false

		var generated narrationPlanResult
		if json.Unmarshal([]byte(text), &generated) != nil {
			return BadAuthRequest("分镜结果不是有效 JSON，请重试")
		}
		if kind == "assets" && generated.Assets == nil {
			return BadAuthRequest("提取资产结果缺少 assets 数组")
		}
		if kind == "assets" {
			generated.Shots = nil
		}
		plan := NarrationState{Assets: generated.Assets}
		groups := map[string]string{}
		movements := map[string]string{}
		blocking := map[string]narration.Blocking{}
		for _, item := range generated.Shots {
			if kind == "plan" && len(item.Frames) > 1 {
				return BadAuthRequest("请逐镜列出分镜，用 groupId 标记组合，不要嵌套多个镜头")
			}
			movements[item.ID] = item.Movement
			blocking[item.ID] = item.Blocking
			// Only the editor owns segment overrides. The director describes the cut on the frame.
			item.Continuity, item.SourceInMs, item.AssetsStale, item.ReferenceAssetIDs = "", 0, false, nil
			plan.Shots = append(plan.Shots, item.Shot)
			if group := strings.TrimSpace(item.GroupID); group != "" {
				groups[item.ID] = group
			}
		}
		if kind == "plan" && len(plan.Shots) == 0 {
			return BadAuthRequest("分镜结果为空")
		}
		for i := range plan.Assets {
			plan.Assets[i].ResourceID = ""
		}
		for i := range plan.Shots {
			plan.Shots[i] = narration.WithoutReview(plan.Shots[i])
			plan.Shots[i].ResourceID = ""
			plan.Shots[i].VideoPrompt = ""
			for j := range plan.Shots[i].Frames {
				plan.Shots[i].Frames[j].Movement = ""
			}
		}
		if kind == "assets" {
			plan.Assets, err = s.mergeNarrationExtractedAssets(user, e.ProjectID, state.Assets, plan.Assets)
			if err != nil {
				return err
			}
			plan.Shots = state.Shots
		} else {
			known := map[string]narration.Asset{}
			for _, a := range state.Assets {
				known[a.ID] = a
			}
			extracted := []narration.Asset{}
			for _, a := range plan.Assets {
				if _, ok := known[a.ID]; ok {
					continue
				}
				if a.ParentID == "" && known[a.ID].ID == "" {
					return BadAuthRequest("分镜不能新增角色本体、场景或道具，请先提取资产")
				}
				if a.ParentID != "" && (known[a.ParentID].ID == "" || known[a.ParentID].ParentID != "") {
					return BadAuthRequest("分镜造型必须属于本集已有角色")
				}
				extracted = append(extracted, a)
			}
			var remap map[string]string
			plan.Assets, remap, err = s.resolveNarrationExtractedAssets(user, e.ProjectID, state.Assets, extracted)
			if err != nil {
				return err
			}
			if err := narration.ResolveShotLooks(plan.Assets, plan.Shots, remap); err != nil {
				return BadAuthRequest(err.Error())
			}
			cues, _, parseErr := narration.ParseSRT(e.SRT)
			if parseErr != nil {
				return BadAuthRequest(parseErr.Error())
			}
			plan.Shots, err = narration.AlignPlan(cues, plan.Assets, plan.Shots)
			if err != nil {
				return BadAuthRequest(err.Error())
			}
			for i, shot := range plan.Shots {
				if motion := movements[shot.ID]; motion != "" || blocking[shot.ID] != (narration.Blocking{}) {
					if len(shot.Frames) == 0 {
						plan.Shots[i].Frames = []narration.Frame{narration.FrameFromShot(shot)}
					}
					plan.Shots[i].Frames[0].Movement = motion
					plan.Shots[i].Frames[0].Blocking = blocking[shot.ID]
				}
			}
			if snapshot.Rules != nil {
				if err := validateNarrationStoryboard(snapshot.Rules); err != nil {
					return err
				}
				if len(groups) > 0 && narrationChoicePresent(snapshot.Video) {
					v := snapshot.Video
					profile, profileErr := s.dramaVideoProfile(DramaModelChoice{LogicalModelID: v.LogicalModelID, ChannelID: stringValue(v.Config["channelId"]), ModelKey: v.Model})
					if profileErr != nil {
						return profileErr
					}
					grouping := narrationGroupingFor(narrationStoryboard(snapshot.Rules), profile, snapshot.ReferenceLimit)
					plan.Shots = grouping.organize(plan.Shots, plan.Assets, groups)
				}
				var selectSeconds narrationDurationSelector
				if narrationChoicePresent(snapshot.Video) {
					selectSeconds, err = s.narrationDurationSelector(snapshot.Video)
					if err != nil {
						return err
					}
				}
				for _, shot := range plan.Shots {
					maxSeconds := 60
					if snapshot.Rules.SegmentMode == "fixed" {
						maxSeconds = snapshot.Rules.SegmentSeconds
					}
					if snapshot.Rules.SegmentMode == "range" {
						maxSeconds = snapshot.Rules.SegmentMaxSeconds
					}
					if shot.EndMs-shot.StartMs > int64(maxSeconds)*1000 {
						return BadAuthRequest(fmt.Sprintf("分镜超过生成时长规则，请重新拆分（%s，%.3f 秒，上限 %d 秒）", shot.ID, float64(shot.EndMs-shot.StartMs)/1000, maxSeconds))
					}
					if selectSeconds != nil {
						if _, err := selectSeconds.forShot(shot.EndMs-shot.StartMs, snapshot.Rules); err != nil {
							return err
						}
					}
				}
			}

		}
		cues, _, _ := narration.ParseSRT(e.SRT)
		if err = narration.ValidatePlan(cues, plan.Assets, plan.Shots); err != nil {
			return BadAuthRequest(err.Error())
		}
		state.Assets, state.Shots, state.NeedsReview = plan.Assets, plan.Shots, false
		state.AssetsPrepared = true
	} else {
		return BadAuthRequest("生成步骤无效")
	}
	change.PromptTargets = writtenPrompts
	return s.finishNarrationResult(user, project, e, state, kind, cues, fillingPrompts, change)
}

func (s *Service) finishNarrationResult(user string, project *model.NarrationProject, e *model.NarrationEpisode, state NarrationState, kind string, cues []narration.Cue, fillingPrompts bool, change *repository.NarrationResult) error {
	change.Previous = e.StateJSON
	if err := s.validateNarrationResources(user, state); err != nil {
		return err
	}
	normalizeNarrationShots(&state, cues)
	refreshNarrationReviews(&state, cues)
	if kind == "prompts" {
		s.bindNarrationEditedReferences(user, project, e, narrationState(e), &state)
	}

	if err := s.recordNarrationVideoTakes(user, narrationState(e), &state, "generated", change.TaskID); err != nil {
		return err
	}
	// Filling empty, unfilmed segments does not replace an adopted take.
	if !fillingPrompts {
		if err := s.invalidateNarrationContinuations(user, narrationState(e), &state); err != nil {
			return err
		}
		refreshNarrationReviews(&state, cues)
	}
	e.StateJSON = narrationJSON(state)
	planSnapshotID := ""
	if kind == "plan" || kind == "prompts" || kind == "assets" {
		planSnapshotID = newID()
	}
	var plannedCharacters []string
	// Automatic production may finish writing prompts before a concurrent
	// portrait returns. Both text steps preserve the character definition.
	if kind == "plan" || kind == "prompts" {
		for _, asset := range state.Assets {
			if asset.Kind == "character" {
				plannedCharacters = append(plannedCharacters, asset.ID)
			}
		}
	}
	change.SnapshotID = planSnapshotID
	change.PlannedCharacters = plannedCharacters
	return nil
}
