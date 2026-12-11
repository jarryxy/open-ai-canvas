package app

import (
	"context"
	"testing"
	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
)

func TestNarrationApprovalAndMediaModeMatrix(t *testing.T) {
	for _, review := range []string{"every", "sample", "auto"} {
		for _, media := range []string{"manual", "auto"} {
			for _, approved := range []bool{false, true} {
				for _, released := range []bool{false, true} {
					p := &model.NarrationProject{Settings: model.NarrationSettings{ReviewMode: review, MediaMode: media}}
					d := &NarrationDetail{NarrationState: NarrationState{Approved: approved, MediaReleased: released}}
					for _, kind := range []string{"image", "video"} {
						want := (media == "auto" || released) && (kind == "image" || review != "every" || approved)
						if got := narrationMediaAllowed(p, d, kind); got != want {
							t.Fatalf("%s/%s approved=%v released=%v %s: %v", review, media, approved, released, kind, got)
						}
						d.NeedsReview = true
						if narrationMediaAllowed(p, d, kind) {
							t.Fatal("stale SRT passed")
						}
						d.NeedsReview = false
					}
				}
			}
		}
	}
}

func TestNarrationWorkflowActionResumesOnlyTargetAndPreservesRevision(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	second, err := s.CreateNarrationEpisode("owner", d.Episode.ProjectID, NarrationSRTRequest{FileName: "second.srt", SRT: narrationTestSRT})
	if err != nil {
		t.Fatal(err)
	}
	p := narrationTestModels(t, s, d.Episode.ProjectID, 2)
	p.Settings.ReviewMode, p.Settings.MediaMode, p.Status = "every", "manual", "paused"
	if err = s.repo.SaveNarrationProject(p); err != nil {
		t.Fatal(err)
	}
	state := NarrationState{AssetsPrepared: true, Shots: []narration.Shot{{ID: "shot", StartMs: 0, EndMs: 2700, CueIDs: []string{d.Cues[0].ID}, Action: "推门", VideoPrompt: "推门"}}}
	if err = db.Model(&model.NarrationEpisode{}).Where("id = ?", d.Episode.ID).Update("state_json", narrationJSON(state)).Error; err != nil {
		t.Fatal(err)
	}
	d, _ = s.NarrationEpisode("owner", d.Episode.ID)
	req := NarrationWorkflowAction{Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, Action: "generate-media"}
	if _, err = s.ActNarrationEpisode("owner", d.Episode.ID, req); err == nil {
		t.Fatal("unapproved generation accepted")
	}
	req.Action = "approve"
	if _, err = s.ActNarrationEpisode("other", d.Episode.ID, req); err == nil {
		t.Fatal("foreign approval accepted")
	}
	got, err := s.ActNarrationEpisode("owner", d.Episode.ID, req)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Approved || got.MediaReleased || got.Episode.Revision != d.Episode.Revision {
		t.Fatal("approval conflated with release or content revision")
	}
	if _, err = s.ActNarrationEpisode("owner", d.Episode.ID, req); err == nil {
		t.Fatal("stale duplicate accepted")
	}
	requests := []CreateTaskRequest{}
	narrationTestTaskAdmission(t, s, db, &requests, model.TaskStatusRunning)
	if err = s.advanceNarrationProjects(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 0 {
		t.Fatal("approval started manual media")
	}
	req.Action, req.ExpectedStateHash = "generate-media", got.StateHash
	got, err = s.ActNarrationEpisode("owner", d.Episode.ID, req)
	if err != nil {
		t.Fatal(err)
	}
	if !got.MediaReleased || got.Episode.Revision != d.Episode.Revision {
		t.Fatal("release changed content revision")
	}
	if err = s.advanceNarrationProjects(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 1 || requests[0].Type != "canvas_video" {
		t.Fatalf("expected one video, got %#v", requests)
	}
	other, _ := s.NarrationEpisode("owner", second.Episode.ID)
	if other.Episode.Released {
		t.Fatal("unrequested episode released")
	}
	workbench, err := s.NarrationWorkbench("owner", p.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range workbench.Inbox {
		if item.ID == "media-review:"+d.Episode.ID || item.ID == "episode-review:"+d.Episode.ID {
			t.Fatal("stale workflow inbox")
		}
	}
}

func TestNarrationSampleRejectsOtherEpisodeAndMissingVideo(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	p, _ := s.narrationOwnedProject("owner", d.Episode.ProjectID)
	p.Settings.ReviewMode = "sample"
	if err := s.repo.SaveNarrationProject(p); err != nil {
		t.Fatal(err)
	}
	second, err := s.CreateNarrationEpisode("owner", p.ID, NarrationSRTRequest{FileName: "second.srt", SRT: narrationTestSRT})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{d.Episode.ID, second.Episode.ID} {
		state := NarrationState{Shots: []narration.Shot{{ID: "shot", VideoPrompt: "推门", EndMs: 2700}}}
		if err = db.Model(&model.NarrationEpisode{}).Where("id = ?", id).Update("state_json", narrationJSON(state)).Error; err != nil {
			t.Fatal(err)
		}
		got, _ := s.NarrationEpisode("owner", id)
		if _, err = s.ActNarrationEpisode("owner", id, NarrationWorkflowAction{Revision: got.Episode.Revision, ExpectedStateHash: got.StateHash, Action: "approve-sample"}); err == nil {
			t.Fatal("invalid sample accepted")
		}
	}
}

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

func TestNarrationAutoImagesDoNotWaitForEpisodeApproval(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	p := narrationTestModels(t, s, d.Episode.ProjectID, 2)
	p.Settings.ReviewMode, p.Settings.MediaMode, p.Status = "every", "auto", "running"
	if err := s.repo.SaveNarrationProject(p); err != nil {
		t.Fatal(err)
	}
	state := NarrationState{AssetsPrepared: true, Assets: []narration.Asset{{ID: "scene", Kind: "scene", Name: "门口", Description: "旧木门", ImagePrompt: "旧木门"}}, Shots: []narration.Shot{{ID: "shot", EndMs: 2700, VideoPrompt: "推门", AssetIDs: []string{"scene"}}}}
	if err := db.Model(&model.NarrationEpisode{}).Where("id = ?", d.Episode.ID).Updates(map[string]any{"released": true, "state_json": narrationJSON(state)}).Error; err != nil {
		t.Fatal(err)
	}
	requests := []CreateTaskRequest{}
	narrationTestTaskAdmission(t, s, db, &requests, model.TaskStatusRunning)
	if err := s.advanceNarrationProjects(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 1 || requests[0].Type != "canvas_image" {
		t.Fatalf("expected image while video waits for review: %d", len(requests))
	}
	workbench, err := s.NarrationWorkbench("owner", p.ID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range workbench.Inbox {
		if item.ID == "episode-review:"+d.Episode.ID && item.Title == "本集待审阅" {
			found = true
		}
	}
	if !found {
		t.Fatal("missing review inbox")
	}
}

func TestNarrationSampleApprovalContinuesQueuedEpisodes(t *testing.T) {
	s, db, d, final := narrationReadyFinal(t)
	second, err := s.CreateNarrationEpisode("owner", d.Episode.ProjectID, NarrationSRTRequest{FileName: "second.srt", SRT: narrationTestSRT})
	if err != nil {
		t.Fatal(err)
	}
	p := narrationTestModels(t, s, d.Episode.ProjectID, 2)
	p.Settings.ReviewMode, p.Status = "sample", "running"
	if err = s.repo.SaveNarrationProject(p); err != nil {
		t.Fatal(err)
	}
	if err = db.Model(&model.NarrationEpisode{}).Where("id = ?", d.Episode.ID).Update("released", true).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Model(&model.NarrationEpisode{}).Where("id = ?", second.Episode.ID).Update("released", true).Error; err != nil {
		t.Fatal(err)
	}
	requests := []CreateTaskRequest{}
	narrationTestTaskAdmission(t, s, db, &requests, model.TaskStatusRunning)
	if err = s.advanceNarrationProjects(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 0 {
		t.Fatal("second episode started before sample approval")
	}
	checkInbox := func(want bool) {
		t.Helper()
		bench, err := s.NarrationWorkbench("owner", p.ID)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, item := range bench.Inbox {
			if item.ID == "sample-review:"+d.Episode.ID {
				found = true
			}
		}
		if found != want {
			t.Fatalf("sample review in inbox: got %v, want %v", found, want)
		}
	}
	for _, stale := range []bool{false, true} {
		if stale {
			d.Final = &NarrationFinal{ResourceID: final.ResourceID, RenderHash: "outdated"}
			if err := db.Model(d.Episode).Update("state_json", narrationJSON(d.NarrationState)).Error; err != nil {
				t.Fatal(err)
			}
		}
		d, err = s.NarrationEpisode("owner", d.Episode.ID)
		if err != nil {
			t.Fatal(err)
		}
		checkInbox(false)
		if _, err = s.ActNarrationEpisode("owner", d.Episode.ID, NarrationWorkflowAction{Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, Action: "approve-sample"}); err == nil {
			t.Fatalf("sample approved without a current final (stale=%v)", stale)
		}
	}
	final.RenderHash, final.ExpectedStateHash = d.RenderHash, d.StateHash
	d, err = s.SaveNarrationFinal("owner", d.Episode.ID, final)
	if err != nil {
		t.Fatal(err)
	}
	checkInbox(true)
	got, err := s.ActNarrationEpisode("owner", d.Episode.ID, NarrationWorkflowAction{Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, Action: "approve-sample"})
	if err != nil || !got.SampleApproved {
		t.Fatalf("sample approval: %v", err)
	}
	checkInbox(false)
	if err = s.advanceNarrationProjects(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 1 {
		t.Fatalf("second episode did not continue: %d", len(requests))
	}
}
