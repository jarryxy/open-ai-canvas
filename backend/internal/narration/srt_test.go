package narration

import "testing"

func TestSRTTimingAndValidation(t *testing.T) {
	cues, warnings, err := ParseSRT("\ufeff9\r\n00:00:02,400 --> 00:00:05,800\r\n第一行\r\n第二行\r\n\r\n42\r\n00:00:05,600 --> 00:00:08,000\r\n他抬头。")
	if err != nil || len(cues) != 2 || len(warnings) != 1 || cues[0].StartMs != 2400 || cues[0].Text != "第一行\n第二行" || Duration(cues) != 8000 {
		t.Fatalf("parse: %#v %v %v", cues, warnings, err)
	}
	for _, raw := range []string{"", "1\n00:00:02,000 --> 00:00:01,000\na", "1\n00:61:00,000 --> 00:62:00,000\na", "1\n00:00:00,000 --> 00:21:00,000\na", "1\n00:00:00,000 --> 00:00:01,000\n", "1\n00:00:02,000 --> 00:00:03,000\na\n\n2\n00:00:01,000 --> 00:00:02,000\nb"} {
		if _, _, err := ParseSRT(raw); err == nil {
			t.Errorf("accepted invalid SRT: %q", raw)
		}
	}
}
func TestPlanPreservesGapAndManyToManyCues(t *testing.T) {
	cues := []Cue{{ID: "c1", StartMs: 1000, EndMs: 3000}, {ID: "c2", StartMs: 4000, EndMs: 6000}}
	shots := []Shot{{ID: "s1", StartMs: 0, EndMs: 2000, Action: "推门", CueIDs: []string{"c1"}}, {ID: "s2", StartMs: 2000, EndMs: 5000, Action: "抬头", CueIDs: []string{"c1", "c2"}}, {ID: "s3", StartMs: 5000, EndMs: 6000, Action: "停住", CueIDs: []string{"c2"}}}
	if err := ValidatePlan(cues, nil, shots); err != nil {
		t.Fatal(err)
	}
	shots[1].StartMs = 3000
	if err := ValidatePlan(cues, nil, shots); err == nil {
		t.Fatal("accepted unintended hole")
	}
	shots[1].StartMs = 2000
	shots[2].EndMs = 7000
	if err := ValidatePlan(cues, nil, shots); err == nil {
		t.Fatal("accepted extra duration")
	}
}
