package narration

import (
	"strings"
	"testing"
)

func TestAlignDropsUnreferencedEndingOutsideSRT(t *testing.T) {
	cues := []Cue{{ID: "last", StartMs: 0, EndMs: 2700}}
	shots := []Shot{{ID: "s133", CueIDs: []string{"last"}, StartMs: 0, EndMs: 4100, Action: "递文件"}, {ID: "s134", StartMs: 4100, EndMs: 4400, Action: "额外尾镜"}}
	got, err := AlignPlan(cues, nil, shots)
	if err != nil || len(got) != 1 || got[0].EndMs != 2700 {
		t.Fatalf("unexpected ending: %+v %v", got, err)
	}
	// A valid silent gap inside the SRT remains part of the plan.
	cues = []Cue{{ID: "last", StartMs: 1000, EndMs: 2700}}
	shots = []Shot{{ID: "gap", StartMs: 0, EndMs: 1000, Action: "空镜"}, {ID: "final", StartMs: 1000, EndMs: 2700, CueIDs: []string{"last"}, Action: "递文件"}}
	got, err = AlignPlan(cues, nil, shots)
	if err != nil || len(got) != 2 {
		t.Fatalf("valid gap removed: %+v %v", got, err)
	}
}

func TestAlignModelTimelineToSRT(t *testing.T) {
	cues := []Cue{{ID: "cue-1", StartMs: 500, EndMs: 1000}, {ID: "cue-2", StartMs: 1200, EndMs: 2000}, {ID: "cue-3", StartMs: 2000, EndMs: 3000}}
	shots := []Shot{{ID: "s1", StartMs: 0, EndMs: 5000, CueIDs: []string{"cue-1"}, Action: "开门"}, {ID: "s2", StartMs: 5000, EndMs: 9000, CueIDs: []string{"cue-2", "cue-3"}, Action: "走入"}}
	got, err := AlignPlan(cues, nil, shots)
	if err != nil {
		t.Fatal(err)
	}
	if got[0].StartMs != 0 || got[0].EndMs != 1200 || got[1].EndMs != 3000 || got[1].Action != shots[1].Action || shots[0].EndMs != 5000 {
		t.Fatalf("incorrect alignment: %+v", got)
	}
	shots[1].CueIDs = []string{"missing"}
	if _, err := AlignPlan(cues, nil, shots); err == nil || !strings.Contains(err.Error(), "s2") || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("missing diagnostic: %v", err)
	}
}

func TestAlignPreservesValidSplitAndRejectsReverseOrder(t *testing.T) {
	cues := []Cue{{ID: "a", StartMs: 0, EndMs: 2000}, {ID: "b", StartMs: 2000, EndMs: 3000}}
	shots := []Shot{{ID: "s1", StartMs: 0, EndMs: 700, CueIDs: []string{"a"}, Action: "起"}, {ID: "s2", StartMs: 700, EndMs: 2000, CueIDs: []string{"a"}, Action: "落"}, {ID: "s3", StartMs: 2000, EndMs: 3000, CueIDs: []string{"b"}, Action: "停"}}
	got, err := AlignPlan(cues, nil, shots)
	if err != nil || got[0].EndMs != 700 {
		t.Fatalf("valid timing changed: %+v %v", got, err)
	}
	shots[0].CueIDs = []string{"b"}
	if _, err = AlignPlan(cues, nil, shots); err == nil {
		t.Fatal("accepted reverse subtitle order")
	}
}
