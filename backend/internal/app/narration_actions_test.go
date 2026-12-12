package app

import (
	"testing"
	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
)

func TestNarrationMediaChangesPreserveTextApproval(t *testing.T) {
	before := NarrationState{Assets: []narration.Asset{{ID: "a", Description: "人物"}}, Shots: []narration.Shot{{ID: "s", VideoPrompt: "推门"}}}
	after := NarrationState{Assets: []narration.Asset{{ID: "a", Description: "人物", ResourceID: "image"}}, Shots: []narration.Shot{{ID: "s", VideoPrompt: "推门", ResourceID: "video", SourceInMs: 100}}}
	if narrationPlanChanged(before, after) {
		t.Fatal("media upload revoked text approval")
	}
	after.Shots[0].VideoPrompt = "关门"
	if !narrationPlanChanged(before, after) {
		t.Fatal("prompt change retained approval")
	}
}

func TestNarrationEditingInvalidatesWorkflowDecisions(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	state := NarrationState{Approved: true, MediaReleased: true, SampleApproved: true, AssetsPrepared: true, Shots: []narration.Shot{{ID: "shot", StartMs: 0, EndMs: 2700, CueIDs: []string{d.Cues[0].ID}, Action: "推门", VideoPrompt: "推门"}}}
	if err := db.Model(&model.NarrationEpisode{}).Where("id = ?", d.Episode.ID).Updates(map[string]any{"released": true, "state_json": narrationJSON(state)}).Error; err != nil {
		t.Fatal(err)
	}
	d, _ = s.NarrationEpisode("owner", d.Episode.ID)
	cut := map[string]any{"captions": true}
	d, err := s.PatchNarrationEpisode("owner", d.Episode.ID, NarrationPatch{Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, Cut: &cut})
	if err != nil {
		t.Fatal(err)
	}
	if !d.Approved || !d.MediaReleased || d.SampleApproved {
		t.Fatal("cut change invalidated wrong decisions")
	}
	d.Shots[0].VideoPrompt = "关门"
	d, err = s.PatchNarrationEpisode("owner", d.Episode.ID, NarrationPatch{Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, Shots: &d.Shots})
	if err != nil {
		t.Fatal(err)
	}
	if d.Approved || d.MediaReleased || d.Episode.Released {
		t.Fatal("changed prompts kept stale approval")
	}
}
