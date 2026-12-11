package narration

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Historical frame.videoPrompt meant movement; the segment's equally named
// field has always meant the complete shooting directions. Only decode the
// former here. New frames serialize movement exclusively.
func (f *Frame) UnmarshalJSON(data []byte) error {
	type fields Frame
	var v struct {
		fields
		Current *string `json:"movement"`
		Old     string  `json:"videoPrompt"`
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	*f = Frame(v.fields)
	f.Movement = v.Old
	if v.Current != nil {
		f.Movement = *v.Current
	}
	return nil
}

func validScenes(ids []string, scenes map[string]bool) bool {
	seen := map[string]bool{}
	for _, id := range ids {
		if !scenes[id] || seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}

// A location can persist across a close-up in which the set is not visible.
func SceneIDs(sceneIDs, assetIDs []string, assets []Asset) []string {
	if sceneIDs != nil {
		return sceneIDs
	}
	scenes := map[string]bool{}
	for _, a := range assets {
		if a.Kind == "scene" {
			scenes[a.ID] = true
		}
	}
	var result []string
	for _, id := range assetIDs {
		if scenes[id] {
			result = append(result, id)
		}
	}
	return result
}

func FrameFromShot(s Shot) Frame {
	return Frame{ID: s.ID, StartMs: s.StartMs, EndMs: s.EndMs, Action: s.Action, ImagePrompt: s.ImagePrompt, ShotSize: s.ShotSize, Camera: s.Camera, Transition: s.Transition, AssetIDs: slices.Clone(s.AssetIDs), CueIDs: slices.Clone(s.CueIDs), SceneIDs: slices.Clone(s.SceneIDs)}
}

// NormalizeShot rebuilds only derived fields. It neither changes timings nor
// repairs invalid frame IDs, unknown assets, malformed timings or invalid cues.
func NormalizeShot(s Shot, assets []Asset, cues []Cue) Shot {
	if len(s.Frames) == 0 {
		s.Frames = []Frame{FrameFromShot(s)}
	} else {
		s.Frames = slices.Clone(s.Frames)
	}
	scenes := map[string]bool{}
	for _, asset := range assets {
		scenes[asset.ID] = asset.Kind == "scene"
	}
	fromVisible := func(ids []string) []string {
		out := []string{}
		for _, id := range ids {
			if scenes[id] {
				out = append(out, id)
			}
		}
		return out
	}
	location := s.SceneIDs
	if location == nil {
		location = fromVisible(s.AssetIDs)
	}
	// Some historical groups stored their visible subjects only on the
	// segment. Explicit empty frame lists in newer edits mean an empty shot.
	legacyVisible := s.SceneIDs == nil && len(s.AssetIDs) != 0
	for _, f := range s.Frames {
		if f.AssetIDs != nil {
			legacyVisible = false
			break
		}
	}
	actions := []string{}
	visible, visibleOrder := map[string]bool{}, []string{}
	selected, cueOrder := map[string]bool{}, []string{}
	s.SceneIDs = []string{}
	for i := range s.Frames {
		f := &s.Frames[i]
		if legacyVisible {
			f.AssetIDs = slices.Clone(s.AssetIDs)
		}
		if f.SceneIDs == nil {
			f.SceneIDs = fromVisible(f.AssetIDs)
			if len(f.SceneIDs) == 0 && len(location) == 1 {
				f.SceneIDs = slices.Clone(location)
			}
		}
		for _, id := range f.SceneIDs {
			if !slices.Contains(s.SceneIDs, id) {
				s.SceneIDs = append(s.SceneIDs, id)
			}
		}
		// Older grouped plans may only specify subtitle associations at the segment.
		if f.CueIDs == nil && len(cues) > 0 {
			f.CueIDs = []string{}
			for _, c := range cues {
				if slices.Contains(s.CueIDs, c.ID) && c.StartMs < f.EndMs && c.EndMs > f.StartMs {
					f.CueIDs = append(f.CueIDs, c.ID)
				}
			}
		}
		if f.CueIDs == nil {
			f.CueIDs = []string{}
		}
		if f.AssetIDs == nil {
			f.AssetIDs = []string{}
		}
		if f.Action != "" {
			actions = append(actions, f.Action)
		}
		for _, id := range f.AssetIDs {
			if !visible[id] {
				visible[id] = true
				visibleOrder = append(visibleOrder, id)
			}
		}
		for _, id := range f.CueIDs {
			if !selected[id] {
				selected[id] = true
				cueOrder = append(cueOrder, id)
			}
		}
	}
	first := s.Frames[0]
	s.Action = strings.Join(actions, "；")
	s.ImagePrompt, s.ShotSize, s.Camera, s.Transition = first.ImagePrompt, first.ShotSize, first.Camera, first.Transition
	// Preserve the order of surviving image references, then append new ones.
	prior := s.AssetIDs
	s.AssetIDs = []string{}
	for _, ids := range [][]string{prior, visibleOrder} {
		for _, id := range ids {
			if visible[id] {
				s.AssetIDs = append(s.AssetIDs, id)
				delete(visible, id)
			}
		}
	}
	s.CueIDs = cueOrder
	return s
}

// Review fields record decisions about a plan, not instructions to generators.
func WithoutReview(s Shot) Shot {
	s.PromptStatus, s.PromptSource, s.PromptSourceHash = "", "", ""
	s.PreviousPrompt, s.PreviousPromptSource, s.PreviousPromptHash = "", "", ""
	s.VideoStatus, s.VideoSourceHash, s.VideoReviewHash = "", "", ""
	s.PromptReferenceHash, s.PreviousReferenceHash = "", ""
	return s
}

// PromptBasis hashes the actual relative shot design, subtitle text/timing,
// selected looks/locations and reference ordering. Never include generated
// text, video resources, UI indices or random frame identifiers.
func PromptBasis(s Shot, assets []Asset, cues []Cue, context ...string) string {
	s = NormalizeShot(s, assets, cues)
	byID := map[string]Cue{}
	for _, c := range cues {
		byID[c.ID] = c
	}
	type entry struct {
		Frame Frame
		Cues  []Cue
	}
	out := make([]entry, 0, len(s.Frames))
	for _, f := range s.Frames {
		var relevant []Cue
		for _, id := range f.CueIDs {
			if c, ok := byID[id]; ok {
				c.ID = ""
				c.StartMs = max(c.StartMs, s.StartMs) - s.StartMs
				c.EndMs = min(c.EndMs, s.EndMs) - s.StartMs
				relevant = append(relevant, c)
			}
		}
		f.ID = ""
		f.StartMs -= s.StartMs
		f.EndMs -= s.StartMs
		f.CueIDs = nil
		out = append(out, entry{f, relevant})
	}
	type visual struct {
		ID, Name, Kind, Look, Parent, Description string
		Aliases                                   []string
	}
	byAsset := map[string]Asset{}
	for _, a := range assets {
		byAsset[a.ID] = a
	}
	visuals := []visual{}
	ids := ShotAssetIDs(s)
	for _, id := range ids {
		if parent := byAsset[id].ParentID; parent != "" && !slices.Contains(ids, parent) {
			ids = append(ids, parent)
		}
	}
	for _, id := range ids {
		a := byAsset[id]
		visuals = append(visuals, visual{id, a.Name, a.Kind, a.LookName, a.ParentID, a.Description, a.Aliases})
	}
	refs := s.AssetIDs
	if s.ReferenceAssetIDs != nil {
		refs = *s.ReferenceAssetIDs
	}
	b, _ := json.Marshal([]any{out, s.Continuity, visuals, refs, context})
	return fmt.Sprintf("%x", sha256.Sum256(b))
}
