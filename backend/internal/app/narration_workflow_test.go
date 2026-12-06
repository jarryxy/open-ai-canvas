package app

import (
	"context"
	"strings"
	"testing"
	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
)

func TestNarrationWorkflowAutoAdoptsAndSampleBlocksOtherEpisodes(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	if _, err := s.CreateNarrationEpisode("owner", d.Episode.ProjectID, NarrationSRTRequest{FileName: "second.srt", SRT: narrationTestSRT}); err != nil {
		t.Fatal(err)
	}
	p := narrationTestModels(t, s, d.Episode.ProjectID, 2)
	p.Settings.ReviewMode = "sample"
	p.Settings.WorldNotes = "民国上海"
	p.Settings.StoryboardRules = "动作连续"
	if err := s.repo.SaveNarrationProject(p); err != nil {
		t.Fatal(err)
	}
	requests := []CreateTaskRequest{}
	narrationTestTaskAdmission(t, s, db, &requests, model.TaskStatusSucceeded)
	if _, err := s.SetNarrationRunning("owner", p.ID, NarrationRunRequest{ExpectedRevision: 1}, true); err != nil {
		t.Fatal(err)
	}
	if err := s.advanceNarrationProjects(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 1 || !strings.Contains(requests[0].Prompt, "民国上海") {
		t.Fatal("sample gate or world notes missing")
	}
	got, _ := s.NarrationEpisode("owner", d.Episode.ID)
	if err := db.Model(&model.Task{}).Where("id = ?", got.Tasks[0].TaskID).Update("result_json", `{"text":"{\"assets\":[]}"}`).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.advanceNarrationProjects(context.Background()); err != nil {
		t.Fatal(err)
	}
	got, _ = s.NarrationEpisode("owner", d.Episode.ID)
	if !got.AssetsPrepared {
		t.Fatal("auto adoption missing")
	}
	if err := s.advanceNarrationProjects(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 2 || !strings.Contains(requests[1].Prompt, "动作连续") {
		t.Fatal("next stage or storyboard rules missing")
	}
}

func TestNarrationWorkflowMediaGateAndContinuationBoundary(t *testing.T) {
	d := &NarrationDetail{NarrationState: NarrationState{}}
	for _, settings := range []model.NarrationSettings{{MediaMode: "manual", ReviewMode: "auto"}, {ReviewMode: "every"}} {
		p := &model.NarrationProject{Settings: settings}
		d.MediaReleased = false
		d.Approved = false
		if narrationMediaAllowed(p, d, "video") {
			t.Fatal("unreleased media allowed")
		}
		d.MediaReleased = true
		d.Approved = true
		if !narrationMediaAllowed(p, d, "video") {
			t.Fatal("explicit release ignored")
		}
		d.NeedsReview = true
		if narrationMediaAllowed(p, d, "video") {
			t.Fatal("stale SRT allowed")
		}
		d.NeedsReview = false
	}
	state := NarrationState{Assets: []narration.Asset{{ID: "scene", Kind: "scene"}}, Shots: []narration.Shot{{ID: "a", AssetIDs: []string{"scene"}, StartMs: 0, EndMs: 2700, SourceInMs: 500}, {ID: "b", AssetIDs: []string{"scene"}, StartMs: 2700, EndMs: 5000}}}
	prev := narrationPreviousShot(state, "b")
	if prev == nil || prev.SourceInMs+prev.EndMs-prev.StartMs != 3200 {
		t.Fatal("adopted end boundary lost")
	}
	state.Shots[1].AssetIDs = nil
	if narrationPreviousShot(state, "b") != nil {
		t.Fatal("scene cut chained")
	}
}

func TestNarrationWorkflowRejectsInvalidSettings(t *testing.T) {
	for _, settings := range []model.NarrationSettings{{ReviewMode: "invalid"}, {MediaMode: "invalid"}, {VideoContinuity: "tail_frame"}, {ReferenceLimit: 21}, {WorldNotes: strings.Repeat("世", 1501)}} {
		if validateNarrationWorkflow(&settings) == nil {
			t.Fatal("invalid workflow accepted")
		}
	}
}

func TestNarrationContinuationInvalidatesDownstreamAfterTrim(t *testing.T) {
	before := NarrationState{Assets: []narration.Asset{{ID: "scene", Kind: "scene"}}, Shots: []narration.Shot{
		{ID: "a", AssetIDs: []string{"scene"}, StartMs: 0, EndMs: 2000, ResourceID: "va"},
		{ID: "b", AssetIDs: []string{"scene"}, StartMs: 2000, EndMs: 4000, ResourceID: "vb"},
		{ID: "c", AssetIDs: []string{"scene"}, StartMs: 4000, EndMs: 6000, ResourceID: "vc"},
	}}
	after := before
	after.Shots = append([]narration.Shot(nil), before.Shots...)
	after.Shots[0].SourceInMs = 200
	invalidateNarrationContinuations(before, &after)
	if after.Shots[0].ResourceID != "va" || after.Shots[1].ResourceID != "" || after.Shots[2].ResourceID != "" {
		t.Fatal("stale continuation retained")
	}
}
