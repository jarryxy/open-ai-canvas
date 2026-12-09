package app

import (
	"testing"

	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
)

func TestNarrationCueEditingPreservesSRTAndInvalidatesVideo(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	srt := "1\n00:00:00,000 --> 00:00:01,000\n开门\n\n2\n00:00:01,000 --> 00:00:02,000\n坐下\n\n3\n00:00:02,000 --> 00:00:03,000\n回头"
	d, err := s.ReplaceNarrationSRT("owner", d.Episode.ID, NarrationSRTRequest{Revision: d.Episode.Revision, FileName: "test.srt", SRT: srt})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"video-a", "video-b"} {
		if err := db.Create(&model.Resource{ID: id, UserID: "owner", Kind: "video", Status: model.ResourceStatusReady, DurationMs: 3000}).Error; err != nil {
			t.Fatal(err)
		}
	}
	shots := []narration.Shot{
		{ID: "a", StartMs: 0, EndMs: 1000, CueIDs: []string{"cue-1"}, Action: "开门", ResourceID: "video-a"},
		{ID: "b", StartMs: 1000, EndMs: 3000, CueIDs: []string{"cue-2", "cue-3"}, Action: "坐下回头", ResourceID: "video-b"},
	}
	d, err = s.PatchNarrationEpisode("owner", d.Episode.ID, NarrationPatch{Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, Shots: &shots})
	if err != nil {
		t.Fatal(err)
	}
	shots[0].EndMs, shots[0].CueIDs = 2000, []string{"cue-1", "cue-2"}
	shots[1].StartMs, shots[1].CueIDs = 2000, []string{"cue-3"}
	request := NarrationPatch{Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, Shots: &shots}
	if _, err = s.PatchNarrationEpisode("other", d.Episode.ID, request); err == nil {
		t.Fatal("foreign edit accepted")
	}
	d, err = s.PatchNarrationEpisode("owner", d.Episode.ID, request)
	if err != nil {
		t.Fatal(err)
	}
	if d.Episode.SRT != srt || d.Episode.DurationMs != 3000 {
		t.Fatal("source SRT changed")
	}
	if !d.Shots[0].AssetsStale || !d.Shots[1].AssetsStale {
		t.Fatal("changed videos not marked stale")
	}
	if _, err = s.PatchNarrationEpisode("owner", d.Episode.ID, request); err == nil {
		t.Fatal("stale edit accepted")
	}
	shots[1].StartMs = 2500
	if _, err = s.PatchNarrationEpisode("owner", d.Episode.ID, NarrationPatch{Revision: d.Episode.Revision, Shots: &shots}); err == nil {
		t.Fatal("timeline gap accepted")
	}
	reloaded, err := s.NarrationEpisode("owner", d.Episode.ID)
	if err != nil || reloaded.Episode.SRT != srt || reloaded.Shots[1].StartMs != 2000 {
		t.Fatalf("failed write changed saved plan: %v", err)
	}
}

func TestNarrationCueOnlyEditInvalidatesVideo(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	if err := db.Create(&model.Resource{ID: "video", UserID: "owner", Kind: "video", Status: model.ResourceStatusReady, DurationMs: 3000}).Error; err != nil {
		t.Fatal(err)
	}
	shots := []narration.Shot{
		{ID: "a", StartMs: 0, EndMs: 1000, CueIDs: []string{"cue-1"}, Action: "开门", ResourceID: "video"},
		{ID: "b", StartMs: 1000, EndMs: 2700, CueIDs: []string{"cue-1"}, Action: "回头"},
	}
	d, err := s.PatchNarrationEpisode("owner", d.Episode.ID, NarrationPatch{Revision: d.Episode.Revision, Shots: &shots})
	if err != nil {
		t.Fatal(err)
	}
	shots[0].CueIDs = nil
	d, err = s.PatchNarrationEpisode("owner", d.Episode.ID, NarrationPatch{Revision: d.Episode.Revision, Shots: &shots})
	if err != nil {
		t.Fatal(err)
	}
	if !d.Shots[0].AssetsStale {
		t.Fatal("cue-only change reused current video")
	}
}
