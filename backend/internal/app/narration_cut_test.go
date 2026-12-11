package app

import (
	"encoding/json"
	"testing"
	"yingce/backend/internal/model"
)

func TestNarrationCutValidationAndResourceReferences(t *testing.T) {
	s, db, d, _ := narrationReadyFinal(t)
	for _, r := range []model.Resource{{ID: "long", UserID: "owner", Kind: "video", DurationMs: 10000, Status: model.ResourceStatusReady}, {ID: "foreign", UserID: "other", Kind: "video", DurationMs: 10000, Status: model.ResourceStatusReady}, {ID: "voice", UserID: "owner", Kind: "audio", DurationMs: 3200, Status: model.ResourceStatusReady}} {
		if err := db.Create(&r).Error; err != nil {
			t.Fatal(err)
		}
	}
	clip := func(id string, start, end float64) map[string]any {
		return map[string]any{"id": id, "resourceId": "long", "startMs": start, "endMs": end, "sourceInMs": 1000, "speed": 2}
	}
	cut := map[string]any{"editClips": []any{clip("a", 0, 1234), clip("b", 1234, 2700)}, "audioResourceId": "voice", "audioOffsetMs": -500, "volume": 1, "captions": true}
	if err := s.validateNarrationCut("owner", cut, 2700, true); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(map[string]any){
		"gap": func(c map[string]any) { c["editClips"] = []any{clip("a", 0, 1000), clip("b", 1234, 2700)} },
		"foreign": func(c map[string]any) {
			v := clip("a", 0, 2700)
			v["resourceId"] = "foreign"
			c["editClips"] = []any{v}
		},
		"wrong kind":       func(c map[string]any) { v := clip("a", 0, 2700); v["resourceId"] = "voice"; c["editClips"] = []any{v} },
		"too short":        func(c map[string]any) { v := clip("a", 0, 2700); v["sourceInMs"] = 9000; c["editClips"] = []any{v} },
		"audio truncation": func(c map[string]any) { c["audioOffsetMs"] = 0 },
		"missing":          func(c map[string]any) { v := clip("a", 0, 2700); v["resourceId"] = ""; c["editClips"] = []any{v} },
		"null":             func(c map[string]any) { c["editClips"] = nil },
	} {
		t.Run(name, func(t *testing.T) {
			var bad map[string]any
			raw, _ := json.Marshal(cut)
			_ = json.Unmarshal(raw, &bad)
			change(bad)
			if err := s.validateNarrationCut("owner", bad, 2700, true); err == nil {
				t.Fatal("invalid cut accepted")
			}
		})
	}
	_, err := s.PatchNarrationEpisode("owner", d.Episode.ID, NarrationPatch{Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, Cut: &cut})
	if err != nil {
		t.Fatal(err)
	}
	refs, err := s.repo.NarrationResourceReferences("owner", []string{"long", "voice"})
	if err != nil || len(refs) != 2 {
		t.Fatalf("missing references: %v %v", refs, err)
	}
	if _, err := s.PreviewNarrationJianyingDraft("other", d.Episode.ID, NarrationJianyingDraftRequest{DraftRoot: "/tmp/drafts"}); err == nil {
		t.Fatal("foreign export accepted")
	}
}
