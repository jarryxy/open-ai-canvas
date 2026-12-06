package narration

import "testing"

func TestSegmentExplicitReferencesRemainIndependentAndProtected(t *testing.T) {
	refs := []string{"reference"}
	shot := Shot{AssetIDs: []string{"scene"}, ReferenceAssetIDs: &refs, Frames: []Frame{{AssetIDs: []string{"actor"}}}}
	if len(ShotAssetIDs(shot)) != 3 {
		t.Fatal("missing custom or frame references")
	}
	RemapShotAsset(&shot, "reference", "actor")
	if shot.AssetIDs[0] != "scene" || (*shot.ReferenceAssetIDs)[0] != "actor" {
		t.Fatal("reference selection changed script associations")
	}
	empty := []string{}
	shot.ReferenceAssetIDs = &empty
	if shot.ReferenceAssetIDs == nil || len(ShotAssetIDs(shot)) != 2 {
		t.Fatal("explicit empty selection lost")
	}
}

func TestSegmentReferenceNumbersUseSentCount(t *testing.T) {
	if err := ValidateReferenceNumbers("参考图1中的人物进入图 2 的房间", 2); err != nil {
		t.Fatal(err)
	}
	for _, prompt := range []string{"参考图0", "参考图3", "图 2"} {
		if err := ValidateReferenceNumbers(prompt, 1); err == nil {
			t.Fatalf("accepted %s with one sent image", prompt)
		}
	}
}

func TestSegmentFramesPreserveSRT(t *testing.T) {
	cues := []Cue{{ID: "c", StartMs: 0, EndMs: 3000}}
	frames := []Frame{{ID: "a", StartMs: 0, EndMs: 1200, CueIDs: []string{"c"}, Action: "推门"}, {ID: "b", StartMs: 1200, EndMs: 3000, CueIDs: []string{"c"}, Action: "坐下"}}
	shots := []Shot{{ID: "a", StartMs: 0, EndMs: 3000, CueIDs: []string{"c"}, Action: "推门坐下", Frames: frames}}
	if err := ValidatePlan(cues, nil, shots); err != nil {
		t.Fatal(err)
	}
	shots[0].Frames[1].StartMs = 1250
	if err := ValidatePlan(cues, nil, shots); err == nil {
		t.Fatal("accepted gap inside segment")
	}
	shots[0].Frames[1].StartMs = 1200
	shots[0].Frames[1].EndMs = 4000
	if err := ValidatePlan(cues, nil, shots); err == nil {
		t.Fatal("extended subtitle timeline")
	}
}
