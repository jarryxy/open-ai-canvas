package app

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
)

func TestNarrationConfirmPromptsAtomic(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	state := d.NarrationState
	state.Shots = []narration.Shot{
		{ID: "one", VideoPrompt: "开门", PromptSourceHash: "old", ResourceID: "video", VideoReviewHash: "unconfirmed"},
		{ID: "two", VideoPrompt: "参考图1中的人物", PromptSourceHash: "old"},
		{ID: "three", VideoPrompt: "停步", PromptSource: "ai"},
		{ID: "four"},
	}
	save := func() NarrationReviewRequest {
		t.Helper()
		if err := db.Model(d.Episode).Update("state_json", narrationJSON(state)).Error; err != nil {
			t.Fatal(err)
		}
		current, err := s.NarrationEpisode("owner", d.Episode.ID)
		if err != nil {
			t.Fatal(err)
		}
		return NarrationReviewRequest{Revision: current.Episode.Revision, ExpectedStateHash: current.StateHash, Action: "confirm-prompts"}
	}
	req := save()
	if _, err := s.ReviewNarrationShot("owner", d.Episode.ID, req); err == nil || !strings.Contains(err.Error(), "第 2 段") {
		t.Fatalf("expected reference failure on segment 2: %v", err)
	}
	current, err := s.NarrationEpisode("owner", d.Episode.ID)
	if err != nil || current.StateHash != req.ExpectedStateHash {
		t.Fatalf("partial write: %v", err)
	}
	state.Shots[1].VideoPrompt = "进门"
	req = save()
	updated, err := s.ReviewNarrationShot("owner", d.Episode.ID, req)
	if err != nil {
		t.Fatal(err)
	}
	shots := updated.Shots
	if shots[0].VideoPrompt != "开门" || shots[0].PromptStatus != "ready" || shots[0].VideoStatus != "review" || shots[0].ResourceID != "video" ||
		shots[1].PromptStatus != "ready" || shots[1].VideoPrompt != "进门" || shots[2].PromptSource != "ai" || shots[3].PromptStatus != "missing" {
		t.Fatalf("unexpected review result: %+v", shots)
	}
	if _, err = s.ReviewNarrationShot("owner", d.Episode.ID, req); err == nil {
		t.Fatal("accepted stale request")
	}
}

func TestNarrationRetryRetainsProtectedPromptSelection(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	p := narrationTestModels(t, s, d.Episode.ProjectID, 1)
	shots := []narration.Shot{{ID: "one", EndMs: 1300, CueIDs: []string{"cue-1"}, Action: "开门", VideoPrompt: "精修稿"}, {ID: "two", StartMs: 1300, EndMs: 2700, CueIDs: []string{"cue-1"}, Action: "停步"}}
	d, err := s.PatchNarrationEpisode("owner", d.Episode.ID, NarrationPatch{Revision: d.Episode.Revision, Shots: &shots})
	if err != nil {
		t.Fatal(err)
	}
	requests := []CreateTaskRequest{}
	narrationTestTaskAdmission(t, s, db, &requests, model.TaskStatusFailed)
	task, err := s.CreateNarrationTask("owner", d.Episode.ID, NarrationGenerationRequest{Kind: "prompts", Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, IdempotencyKey: "original", TargetIDs: []string{"one"}, IncludeProtected: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.RetryFailedNarration("owner", p.ID, NarrationRunRequest{ExpectedRevision: p.Revision}); err != nil {
		t.Fatal(err)
	}
	jobs, err := s.repo.NarrationJobs(p.ID)
	if err != nil || len(jobs) != 1 {
		t.Fatalf("retry: %v %+v", err, jobs)
	}
	var req NarrationGenerationRequest
	if err = json.Unmarshal([]byte(jobs[0].RequestJSON), &req); err != nil {
		t.Fatal(err)
	}
	if strings.Join(req.TargetIDs, ",") != "one" || !req.IncludeProtected || req.ExpectedStateHash != d.StateHash || req.FillMissing || len(requests) != 1 {
		t.Fatalf("retry expanded or charged early: %+v", req)
	}
	// A later manual decision to protect this draft must also defeat delayed results.
	d, err = s.ReviewNarrationShot("owner", d.Episode.ID, NarrationReviewRequest{Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, TargetID: "one", Action: "confirm-prompt"})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Model(task).Updates(map[string]any{"status": model.TaskStatusSucceeded, "result_json": narrationJSON(map[string]string{"text": `{"shots":[{"id":"one","videoPrompt":"迟到的正文"}]}`})}).Error; err != nil {
		t.Fatal(err)
	}
	// Simulate an independent change of the exact input, with unchanged revision.
	state := d.NarrationState
	state.Shots[0].Frames[0].Action = "关门"
	if err = db.Model(d.Episode).Update("state_json", narrationJSON(state)).Error; err != nil {
		t.Fatal(err)
	}
	if _, err = s.ApplyNarrationTask("owner", d.Episode.ID, task.ID, d.Episode.Revision); err == nil {
		t.Fatal("old snapshot overwrote newer work")
	}
	current, err := s.NarrationEpisode("owner", d.Episode.ID)
	if err != nil || current.Shots[0].VideoPrompt != "精修稿" || len(requests) != 1 {
		t.Fatalf("stale result persisted or rebilled: %v", err)
	}
}

func TestNarrationSeparatePromptAndTakeReview(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	narrationTestModels(t, s, d.Episode.ProjectID, 1)
	id := d.Episode.ID
	shots := []narration.Shot{}
	for i, key := range []string{"left", "center", "right"} {
		resource := "media-" + key
		if err := db.Create(&model.Resource{ID: resource, UserID: "owner", Kind: "video", Status: model.ResourceStatusReady, DurationMs: 3000}).Error; err != nil {
			t.Fatal(err)
		}
		shots = append(shots, narration.Shot{ID: key, ResourceID: resource, SourceInMs: 155, StartMs: int64(i * 900), EndMs: int64((i + 1) * 900), CueIDs: []string{"cue-1"}, Action: "看门", VideoPrompt: "  第一稿\n" + key + "。"})
	}
	seed := NarrationState{AssetsPrepared: true, Approved: true, MediaReleased: true, Shots: shots}
	if err := db.Model(d.Episode).Updates(map[string]any{"state_json": narrationJSON(seed), "released": true}).Error; err != nil {
		t.Fatal(err)
	}
	d, err := s.NarrationEpisode("owner", id)
	if err != nil {
		t.Fatal(err)
	}
	if d.Shots[1].PromptSource != "imported" || d.Shots[1].PromptStatus != "ready" || d.Shots[1].VideoStatus != "ready" {
		t.Fatal("legacy content not preserved")
	}
	oldText := d.Shots[1].VideoPrompt
	callbacks := []CreateTaskRequest{}
	narrationTestTaskAdmission(t, s, db, &callbacks, model.TaskStatusQueued)
	d.Shots[1].Frames[0].Action = "抬头回望"
	d.Shots[1].VideoReviewHash = "forged"
	d.Shots[1].PreviousPrompt = "forged"
	d.Shots[1].PromptStatus = "ready"
	d, err = s.PatchNarrationEpisode("owner", id, NarrationPatch{Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, Shots: &d.Shots})
	if err != nil {
		t.Fatal(err)
	}
	if d.Shots[1].PromptStatus != "review" || d.Shots[1].VideoStatus != "review" || d.Shots[0].VideoStatus != "ready" || d.Shots[2].VideoStatus != "ready" || d.Shots[1].SourceInMs != 155 || d.Shots[1].PreviousPrompt != "" || d.Shots[1].VideoPrompt != oldText {
		t.Fatalf("independent review failed: %+v", d.Shots)
	}
	if len(callbacks) != 0 {
		t.Fatal("review triggered paid work")
	}
	req := NarrationGenerationRequest{Kind: "video", Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, TargetID: "center", IdempotencyKey: "new-video"}
	if _, err = s.CreateNarrationTask("owner", id, req); err == nil {
		t.Fatal("unconfirmed prompt submitted")
	}
	req.UseCurrentPrompt = true
	if _, err = s.createNarrationTask("owner", id, req, false); err == nil {
		t.Fatal("automatic video dispatch overrode review")
	}
	task, err := s.CreateNarrationTask("owner", id, req)
	if err != nil {
		t.Fatal(err)
	}
	req.IdempotencyKey = "double"
	if _, err = s.CreateNarrationTask("owner", id, req); err == nil || len(callbacks) != 1 {
		t.Fatal("second paid request admitted")
	}
	decision := NarrationReviewRequest{Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, TargetID: "center", Action: "confirm-video"}
	hash := d.RenderHash
	priorRevision := d.Episode.Revision
	d, err = s.ReviewNarrationShot("owner", id, decision)
	if err != nil {
		t.Fatal(err)
	}
	if d.Shots[1].VideoStatus != "ready" || d.Shots[1].PromptStatus != "review" || d.RenderHash != hash || d.Episode.Revision != priorRevision || d.Episode.Released || d.Approved || d.MediaReleased || d.Tasks[0].TaskID != task.ID || len(callbacks) != 1 {
		t.Fatal("confirmation altered production/review state")
	}
	if _, err = s.ReviewNarrationShot("owner", id, decision); err == nil {
		t.Fatal("replayed stale review")
	} else {
		var e *AppError
		if !errors.As(err, &e) || e.Status != 409 {
			t.Fatal(err)
		}
	}
	decision.ExpectedStateHash = d.StateHash
	decision.Action = "confirm-prompt"
	d, err = s.ReviewNarrationShot("owner", id, decision)
	if err != nil {
		t.Fatal(err)
	}
	if d.Shots[1].PromptSource != "manual" || d.Shots[1].PromptStatus != "ready" || d.Episode.Revision != priorRevision || d.RenderHash != hash {
		t.Fatal("prompt confirmation changed rendering")
	}
	if err = db.Model(task).Updates(map[string]any{"status": model.TaskStatusSucceeded, "result_json": narrationJSON(map[string]any{"video": map[string]any{"resourceId": "media-left"}})}).Error; err != nil {
		t.Fatal(err)
	}
	d, err = s.ApplyNarrationTask("owner", id, task.ID, priorRevision)
	if err != nil {
		t.Fatal("confirmation orphaned in-flight generation", err)
	}
	var generated NarrationVideoTake
	for _, take := range d.VideoTakes["center"] {
		if take.TaskID == task.ID {
			generated = take
		}
	}
	if len(generated.SourceHash) != 64 || generated.IntentHash == "" || generated.ReviewHash == "" || generated.TailDependency == nil || *generated.TailDependency != "" {
		t.Fatalf("missing exact take provenance: %+v", generated)
	}
	d.Shots[1].VideoPrompt = "手写修订"
	d, err = s.PatchNarrationEpisode("owner", id, NarrationPatch{Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, Shots: &d.Shots})
	if err != nil {
		t.Fatal(err)
	}
	if d.Shots[1].PreviousPrompt != oldText || d.Shots[1].VideoStatus != "stale" || d.Shots[1].ResourceID != "media-left" {
		t.Fatal("manual edit lost the prior draft or take")
	}
	d, err = s.ReviewNarrationShot("owner", id, NarrationReviewRequest{TargetID: "center", ExpectedStateHash: d.StateHash, Revision: d.Episode.Revision, Action: "restore-prompt"})
	if err != nil {
		t.Fatal(err)
	}
	if d.Shots[1].VideoPrompt != oldText || d.Shots[1].PromptSource != "manual" || d.Shots[1].PromptStatus != "ready" || d.Shots[1].VideoStatus != "ready" || d.Shots[1].PreviousPrompt != "手写修订" {
		t.Fatalf("exact restore failed: %+v", d.Shots[1])
	}
}

func TestNarrationBatchSnapshotProtectsAuthoredPromptsAndIgnoresExtraResults(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	narrationTestModels(t, s, d.Episode.ProjectID, 1)
	if err := db.Create(&model.Resource{ID: "upload", UserID: "owner", Kind: "video", Status: model.ResourceStatusReady, DurationMs: 3000}).Error; err != nil {
		t.Fatal(err)
	}
	var shots []narration.Shot
	for i, k := range []string{"protected", "missing", "footage"} {
		shots = append(shots, narration.Shot{ID: k, StartMs: int64(900 * i), EndMs: int64(900 * (i + 1)), CueIDs: []string{"cue-1"}, Action: "开门"})
	}
	shots[0].VideoPrompt = "旧精修正文"
	shots[2].ResourceID = "upload"
	seed := NarrationState{AssetsPrepared: true, Shots: shots}
	if err := db.Model(d.Episode).Update("state_json", narrationJSON(seed)).Error; err != nil {
		t.Fatal(err)
	}
	id := d.Episode.ID
	d, err := s.NarrationEpisode("owner", id)
	if err != nil {
		t.Fatal(err)
	}
	requests := []CreateTaskRequest{}
	narrationTestTaskAdmission(t, s, db, &requests, model.TaskStatusQueued)
	req := NarrationGenerationRequest{Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, Kind: "prompts", TargetIDs: []string{"protected", "missing"}, IdempotencyKey: "write"}
	if _, err = s.CreateNarrationTask("owner", id, req); err == nil || len(requests) != 0 {
		t.Fatal("unapproved protected overwrite admitted")
	}
	req.TargetIDs = nil
	task, err := s.CreateNarrationTask("owner", id, req)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := s.NarrationEpisode("owner", id)
	if err != nil || len(loaded.Tasks) != 1 || strings.Join(loaded.Tasks[0].TargetIDs, ",") != "missing" {
		t.Fatalf("implicit scope: %v %+v", err, loaded.Tasks)
	}
	if _, err = s.CreateNarrationTask("owner", id, req); err != nil || len(requests) != 1 {
		t.Fatal("idempotency lost")
	}
	req.TargetIDs = []string{"footage"}
	req.IdempotencyKey = "parallel"
	if _, err = s.CreateNarrationTask("owner", id, req); err == nil || len(requests) != 1 {
		t.Fatal("overlapping writing revision billed twice")
	}
	succeed := func(output string) {
		if err := db.Model(task).Updates(map[string]any{"status": model.TaskStatusSucceeded, "result_json": narrationJSON(map[string]string{"text": output})}).Error; err != nil {
			t.Fatal(err)
		}
	}
	succeed(`{"shots":[{"id":"protected","videoPrompt":"越界"}]}`)
	if _, err = s.ApplyNarrationTask("owner", id, task.ID, d.Episode.Revision); err == nil {
		t.Fatal("scope escape")
	}
	succeed(`{"shots":[{"id":"missing","videoPrompt":"新稿"}]}`)
	d, err = s.ApplyNarrationTask("owner", id, task.ID, d.Episode.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if d.Shots[1].PromptSource != "ai" || d.Shots[0].VideoPrompt != "旧精修正文" || d.Shots[2].VideoPrompt != "" || d.Shots[2].VideoStatus != "ready" {
		t.Fatal("unselected targets changed")
	}
	req.Revision = d.Episode.Revision
	req.ExpectedStateHash = d.StateHash
	req.IdempotencyKey = "selected"
	req.TargetIDs = []string{"protected", "footage"}
	req.IncludeProtected = true
	task, err = s.CreateNarrationTask("owner", id, req)
	if err != nil {
		t.Fatal(err)
	}
	succeed(`{"shots":[{"id":"footage","videoPrompt":"仅补正文"},{"id":"protected","videoPrompt":"人工选择的新稿"}]}`)
	d, err = s.ApplyNarrationTask("owner", id, task.ID, d.Episode.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if d.Shots[0].PreviousPrompt != "旧精修正文" || d.Shots[2].ResourceID != "upload" || d.Shots[2].VideoPrompt != "仅补正文" || len(requests) != 2 {
		t.Fatal("explicit selection failed")
	}
}
