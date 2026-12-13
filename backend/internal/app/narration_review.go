package app

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"unicode/utf8"

	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
)

// Both fingerprints intentionally exclude revision numbers, server task IDs,
// editor state and other administrative metadata.
func narrationDigest(values ...any) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(narrationJSON(values))))
}

func narrationPromptBasis(state NarrationState, index int, cues []narration.Cue) string {
	type edge struct {
		Action, Image, Size, Camera, Movement string
		Assets                                []string
		State                                 *narration.SpatialState `json:",omitempty"`
	}
	boundary := func(i int, last bool) edge {
		if i < 0 || i >= len(state.Shots) {
			return edge{}
		}
		f := narrationBoundaryFrame(state.Shots[i], last)
		spatial := f.StartState
		if last {
			spatial = f.EndState
		}
		return edge{f.Action, f.ImagePrompt, f.ShotSize, f.Camera, f.Movement, f.AssetIDs, spatial}
	}
	return narrationDigest(narration.PromptBasis(state.Shots[index], state.Assets, cues), boundary(index-1, true), boundary(index+1, false))
}

// Compare production inputs that belong to the episode; changing the model
// selector for a future take does not invalidate existing footage. The exact
// submitted payload is fingerprinted separately on each generated take.
func narrationVideoIntent(s narration.Shot, assets []narration.Asset) string {
	type ref struct{ ID, Resource, Name, Look, Description string }
	pool := make(map[string]narration.Asset, len(assets))
	for _, a := range assets {
		pool[a.ID] = a
	}
	selected := narration.VideoReferenceIDs(s)
	refs := []ref{}
	for _, id := range selected {
		a := pool[id]
		refs = append(refs, ref{id, a.ResourceID, a.Name, a.LookName, a.Description})
	}
	if len(s.PromptBindings) > 0 {
		return narrationDigest(s.VideoPrompt, s.EndMs-s.StartMs, narrationCutSeconds(s), s.Continuity, refs, s.PromptBindings)
	}
	return narrationDigest(s.VideoPrompt, s.EndMs-s.StartMs, narrationCutSeconds(s), s.Continuity, refs)
}

func narrationLogicalReferences(s narration.Shot, assets []narration.Asset) string {
	ids := narration.VideoReferenceIDs(s)
	pool := map[string]string{}
	for _, a := range assets {
		pool[a.ID] = a.ResourceID
	}
	out := []string{}
	for _, id := range ids {
		if pool[id] != "" {
			out = append(out, id)
		}
	}
	return narrationDigest(s.Continuity, out)
}

// Keep logical reference selection and the ordered, capacity-limited model
// slots separate. The latter can include a continuation frame in slot one.
func narrationReferencePlan(stored string) string {
	plan, _, _ := strings.Cut(stored, "|")
	return plan
}
func narrationReferenceIDs(refs []any) []string {
	ids := []string{}
	for _, v := range refs {
		if ref, ok := v.(map[string]any); ok {
			ids = append(ids, stringValue(ref["id"]))
		}
	}
	return ids
}
func narrationActualReferencesMatch(shot narration.Shot, refs []any) bool {
	_, actual, ok := strings.Cut(shot.PromptReferenceHash, "|")
	return !ok || narration.ValidateReferenceNumbers(shot.VideoPrompt, 0) == nil || actual == narrationDigest(narrationReferenceIDs(refs))
}
func (s *Service) bindNarrationEditedReferences(user string, p *model.NarrationProject, e *model.NarrationEpisode, before NarrationState, after *NarrationState) {
	choice := p.Settings.Models["video"]
	if !narrationChoicePresent(choice) {
		return
	}
	old := map[string]string{}
	for _, sh := range before.Shots {
		old[sh.ID] = sh.VideoPrompt
	}
	for i, sh := range after.Shots {
		if old[sh.ID] == sh.VideoPrompt || strings.Contains(sh.PromptReferenceHash, "|") || narration.ValidateReferenceNumbers(sh.VideoPrompt, 0) == nil {
			continue
		}
		prepared, err := s.prepareNarrationGeneration(user, p, e, *after, NarrationGenerationRequest{Kind: "video", TargetID: sh.ID, LogicalModelID: choice.LogicalModelID, Provider: choice.Provider, Model: choice.Model, Config: choice.Config, Preview: true, checkReferencesOnly: true})
		if err != nil || narration.ValidateReferenceNumbers(sh.VideoPrompt, len(prepared.References)) != nil {
			after.Shots[i].PromptSourceHash = "unconfirmed"
			after.Shots[i].PromptStatus = "review"
			continue
		}
		{
			after.Shots[i].PromptReferenceHash = narrationLogicalReferences(sh, after.Assets) + "|" + narrationDigest(narrationReferenceIDs(prepared.References))
		}
	}
}

func narrationAcceptedVideoHash(shot narration.Shot, basis, intent string) string {
	return narrationDigest(shot.ResourceID, basis, intent)
}

func normalizeNarrationShots(state *NarrationState, cues []narration.Cue) {
	for i, s := range state.Shots {
		state.Shots[i] = narration.NormalizeShot(s, state.Assets, cues)
	}
}
func refreshNarrationReviews(state *NarrationState, cues []narration.Cue) {
	for i := range state.Shots {
		s := &state.Shots[i]
		basis := narrationPromptBasis(*state, i, cues)
		if strings.TrimSpace(s.VideoPrompt) == "" {
			s.PromptStatus = "missing"
			s.PromptSource = ""
			s.PromptSourceHash = ""
		} else {
			if s.PromptSource == "" {
				s.PromptSource = "imported"
			}
			if s.PromptReferenceHash == "" {
				s.PromptReferenceHash = narrationLogicalReferences(*s, state.Assets)
			}
			// On first read, retain existing approved work without writing or enqueueing.
			if s.PromptSourceHash == "" {
				s.PromptSourceHash = basis
			}
			s.PromptStatus = "ready"
			if s.PromptSourceHash != basis || (narrationReferencePlan(s.PromptReferenceHash) != narrationLogicalReferences(*s, state.Assets) && narration.ValidateReferenceNumbers(s.VideoPrompt, 0) != nil) {
				s.PromptStatus = "review"
			}
		}
		refreshNarrationVideoReview(s, state.Assets, cues)
	}
}

func refreshNarrationVideoReview(s *narration.Shot, assets []narration.Asset, cues []narration.Cue) {
	if s.ResourceID == "" {
		s.VideoStatus = "missing"
		s.VideoSourceHash = ""
		s.VideoReviewHash = ""
		s.AssetsStale = false
		return
	}
	intent := narrationVideoIntent(*s, assets)
	accepted := narrationAcceptedVideoHash(*s, narration.PromptBasis(*s, assets, cues), intent)
	if s.VideoSourceHash == "" {
		s.VideoSourceHash = intent
	}
	if s.VideoReviewHash == "" {
		if s.AssetsStale {
			s.VideoReviewHash = "unconfirmed"
		} else {
			s.VideoReviewHash = accepted
		}
	}
	switch {
	case s.VideoReviewHash == accepted:
		s.VideoStatus = "ready"
	case s.VideoSourceHash != intent:
		s.VideoStatus = "stale"
	default:
		s.VideoStatus = "review"
	}
	s.AssetsStale = s.VideoStatus != "ready"
}

func copyNarrationReview(dst *narration.Shot, src narration.Shot) {
	dst.PromptBindings, dst.PreviousBindings = src.PromptBindings, src.PreviousBindings
	dst.PromptStatus, dst.PromptSource, dst.PromptSourceHash = src.PromptStatus, src.PromptSource, src.PromptSourceHash
	dst.PreviousPrompt, dst.PreviousPromptSource, dst.PreviousPromptHash = src.PreviousPrompt, src.PreviousPromptSource, src.PreviousPromptHash
	dst.PromptReferenceHash, dst.PreviousReferenceHash = src.PromptReferenceHash, src.PreviousReferenceHash
	dst.VideoStatus, dst.VideoSourceHash, dst.VideoReviewHash = src.VideoStatus, src.VideoSourceHash, src.VideoReviewHash
	dst.AssetsStale = src.AssetsStale
}
func acceptNarrationBody(next *narration.Shot, old narration.Shot, source, basis string) {
	if next.VideoPrompt != old.VideoPrompt && old.VideoPrompt != "" {
		next.PreviousBindings = old.PromptBindings
		next.PreviousReferenceHash = old.PromptReferenceHash
		next.PreviousPrompt, next.PreviousPromptSource, next.PreviousPromptHash = old.VideoPrompt, old.PromptSource, old.PromptSourceHash
	}
	next.PromptSource, next.PromptSourceHash = source, basis
}
func normalizeNarrationEdit(before NarrationState, state *NarrationState, cues []narration.Cue, req NarrationPatch) {
	normalizeNarrationShots(state, cues)
	oldByID := make(map[string]narration.Shot, len(before.Shots))
	for _, s := range before.Shots {
		oldByID[s.ID] = s
	}
	for i := range state.Shots {
		next := &state.Shots[i]
		old, existed := oldByID[next.ID]
		savedRewriteReferences := next.PromptReferenceHash
		copyNarrationReview(next, old)
		basis := narrationPromptBasis(*state, i, cues)
		if req.Rewrite != nil && req.Rewrite.TargetID == next.ID {
			acceptNarrationBody(next, old, "rewrite", basis)
		} else if next.VideoPrompt != old.VideoPrompt {
			acceptNarrationBody(next, old, "manual", basis)
			// Text synthesized by split/merge has not yet been reviewed.
			if len(before.Shots) > 0 && (!existed || len(next.Frames) != len(old.Frames)) && next.VideoPrompt != "" {
				next.PromptSourceHash = "unconfirmed"
			}
		}
		if next.VideoPrompt != old.VideoPrompt || req.Rewrite != nil && req.Rewrite.TargetID == next.ID {
			bindNarrationMentions(next, state.Assets)
			if req.Rewrite != nil && req.Rewrite.TargetID == next.ID && savedRewriteReferences != "" {
				next.PromptReferenceHash = savedRewriteReferences
			} else {
				next.PromptReferenceHash = narrationLogicalReferences(*next, state.Assets)
			}
		}
		// A structural split/merge changes generation units. Keep the exact old
		// bodies explicitly recoverable, without certifying them against new cuts.
		if req.Shots != nil && next.VideoPrompt == "" && (!existed || old.StartMs != next.StartMs || old.EndMs != next.EndMs) {
			var bodies []string
			for _, prior := range before.Shots {
				if prior.EndMs <= next.StartMs || prior.StartMs >= next.EndMs {
					continue
				}
				text := prior.VideoPrompt
				if text == "" {
					text = prior.PreviousPrompt
				}
				if text != "" && (len(bodies) == 0 || bodies[len(bodies)-1] != text) {
					bodies = append(bodies, text)
				}
			}
			if len(bodies) > 0 {
				next.PreviousPrompt = strings.Join(bodies, "\n\n")
				next.PreviousPromptSource = "imported"
				next.PreviousPromptHash = "structural-edit"
				next.PreviousReferenceHash = ""
			}
		}
		if next.ResourceID != old.ResourceID {
			next.VideoSourceHash, next.VideoReviewHash, next.AssetsStale = "", "", false
			for _, t := range state.VideoTakes[next.ID] {
				if t.ResourceID == next.ResourceID {
					next.VideoSourceHash, next.VideoReviewHash = t.IntentHash, t.ReviewHash
					break
				}
			}
		}
	}
	refreshNarrationReviews(state, cues)
}

type NarrationReviewRequest struct {
	Revision          int64  `json:"revision"`
	ExpectedStateHash string `json:"expectedStateHash"`
	TargetID          string `json:"targetId"`
	Action            string `json:"action"`
}

func (s *Service) ReviewNarrationShot(user, id string, req NarrationReviewRequest) (*NarrationDetail, error) {
	e, err := s.narrationOwnedEpisode(user, id)
	if err != nil {
		return nil, err
	}
	batch := req.Action == "confirm-prompts"
	if req.ExpectedStateHash == "" || req.Revision <= 0 || (req.TargetID == "") != batch {
		return nil, BadAuthRequest("请检查核对范围、分集修订与内容摘要")
	}
	if req.Revision != e.Revision || req.ExpectedStateHash != fmt.Sprintf("%x", sha256.Sum256([]byte(e.StateJSON))) {
		return nil, &AppError{Status: 409, Code: 409, Reason: "narration_state_conflict", Message: "本集内容已变化，请重新读取后核对"}
	}
	p, err := s.narrationOwnedProject(user, e.ProjectID)
	if err != nil {
		return nil, err
	}
	previous := e.StateJSON
	state := narrationState(e)
	narrationUpgradeFinal(p, e, &state)
	if state.NeedsReview {
		return nil, BadAuthRequest("请先核对本集分镜和字幕")
	}
	cues, _, err := narration.ParseSRT(e.SRT)
	if err != nil {
		return nil, BadAuthRequest(err.Error())
	}
	matched := false
	for i := range state.Shots {
		shot := &state.Shots[i]
		if batch && shot.PromptStatus != "review" || !batch && shot.ID != req.TargetID {
			continue
		}
		matched = true
		switch req.Action {
		case "confirm-prompt", "confirm-prompts":
			if err := s.confirmNarrationPrompt(user, p, e, state, i, cues); err != nil {
				if appErr, ok := err.(*AppError); batch && ok {
					failure := *appErr
					failure.Message = fmt.Sprintf("第 %d 段：%s", i+1, appErr.Message)
					return nil, &failure
				}
				return nil, err
			}
		case "confirm-video":
			if shot.ResourceID == "" {
				return nil, BadAuthRequest("没有可确认的视频")
			}
			shot.VideoReviewHash = narrationAcceptedVideoHash(*shot, narration.PromptBasis(*shot, state.Assets, cues), narrationVideoIntent(*shot, state.Assets))
			for j, t := range state.VideoTakes[shot.ID] {
				if t.ResourceID == shot.ResourceID {
					state.VideoTakes[shot.ID][j].ReviewHash = shot.VideoReviewHash
				}
			}
		case "restore-prompt":
			if shot.PreviousPrompt == "" {
				return nil, BadAuthRequest("没有可恢复的正文")
			}
			shot.PromptReferenceHash, shot.PreviousReferenceHash = shot.PreviousReferenceHash, shot.PromptReferenceHash
			shot.VideoPrompt, shot.PreviousPrompt = shot.PreviousPrompt, shot.VideoPrompt
			shot.PromptBindings, shot.PreviousBindings = shot.PreviousBindings, shot.PromptBindings
			shot.PromptSource, shot.PreviousPromptSource = shot.PreviousPromptSource, shot.PromptSource
			shot.PromptSourceHash, shot.PreviousPromptHash = shot.PreviousPromptHash, shot.PromptSourceHash
			state.Approved, state.MediaReleased, state.SampleApproved = false, false, false
			e.Released = false
		default:
			return nil, BadAuthRequest("不支持的核对操作")
		}
		if !batch {
			break
		}
	}
	if !matched {
		if batch {
			return nil, BadAuthRequest("本集没有待核对的提示词")
		}
		return nil, BadAuthRequest("目标段不存在")
	}
	refreshNarrationReviews(&state, cues)
	e.StateJSON = narrationJSON(state)
	if len(e.StateJSON) > 2<<20 {
		return nil, BadAuthRequest("本集编辑数据过大")
	}
	if req.Action == "restore-prompt" {
		err = s.repo.UpdateNarrationEpisode(e, req.Revision, newID(), previous)
	} else {
		err = s.repo.UpdateNarrationReview(e, previous)
	}
	if err != nil {
		return nil, narrationError(err)
	}
	return s.NarrationEpisode(user, id)
}

func (s *Service) confirmNarrationPrompt(user string, p *model.NarrationProject, e *model.NarrationEpisode, state NarrationState, i int, cues []narration.Cue) error {
	shot := &state.Shots[i]
	if strings.TrimSpace(shot.VideoPrompt) == "" {
		return BadAuthRequest("没有可确认的正文")
	}
	// Also validate model limits and actual reference numbers before approval.
	choice := p.Settings.Models["video"]
	var bound string
	if narrationChoicePresent(choice) {
		preview, err := s.prepareNarrationGeneration(user, p, e, state, NarrationGenerationRequest{Kind: "video", TargetID: shot.ID, LogicalModelID: choice.LogicalModelID, Provider: choice.Provider, Model: choice.Model, Config: choice.Config, Preview: true, checkReferencesOnly: true})
		if err != nil {
			return err
		}
		if !narrationActualReferencesMatch(*shot, preview.References) {
			return BadAuthRequest("实发参考图顺序已变化，请先修改正文中的图号")
		}
		if err = narration.ValidateReferenceNumbers(shot.VideoPrompt, len(preview.References)); err != nil {
			return BadAuthRequest(err.Error())
		}
		if narration.ValidateReferenceNumbers(shot.VideoPrompt, 0) != nil {
			bound = narrationLogicalReferences(*shot, state.Assets) + "|" + narrationDigest(narrationReferenceIDs(preview.References))
		}
		if limit, _ := preview.Config["narrationPromptMaxChars"].(int); limit > 0 && utf8.RuneCountInString(preview.Prompt) > limit {
			return BadAuthRequest("当前提示词超过模型上限")
		}
	}
	if !narrationChoicePresent(choice) && narration.ValidateReferenceNumbers(shot.VideoPrompt, 0) != nil {
		return BadAuthRequest("请选择视频模型后核对参考图编号")
	}
	if narrationReferencePlan(shot.PromptReferenceHash) != narrationLogicalReferences(*shot, state.Assets) && narration.ValidateReferenceNumbers(shot.VideoPrompt, 0) != nil {
		return BadAuthRequest("参考图顺序已变化，请修改正文中的图号后再确认")
	}
	if bound != "" {
		shot.PromptReferenceHash = bound
	}
	shot.PromptSourceHash = narrationPromptBasis(state, i, cues)
	shot.PromptSource = "manual"
	return nil
}
