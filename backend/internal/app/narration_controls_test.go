package app

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
)

func narrationTestModels(t *testing.T, s *Service, id string, concurrency int) *model.NarrationProject {
	t.Helper()
	p, err := s.narrationOwnedProject("owner", id)
	if err != nil {
		t.Fatal(err)
	}
	p.Settings = model.NarrationSettings{Concurrency: concurrency, Models: map[string]model.NarrationModelChoice{
		"text":  {Provider: "system", Model: "text-test", Config: map[string]any{"channelId": "test", "model": "text-test"}},
		"image": {Provider: "system", Model: "image-test", Config: map[string]any{"channelId": "test", "model": "image-test"}},
		"video": {Provider: "system", Model: "video-test", Config: map[string]any{"channelId": "test", "model": "video-test", "videoSeconds": "3"}},
	}}
	if err = s.repo.SaveNarrationProject(p); err != nil {
		t.Fatal(err)
	}
	return p
}

func narrationTestTaskAdmission(t *testing.T, s *Service, db *gorm.DB, requests *[]CreateTaskRequest, status model.TaskStatus) {
	t.Helper()
	s.narrationTaskHook = func(user string, req CreateTaskRequest) (*model.Task, error) {
		*requests = append(*requests, req)
		task := &model.Task{ID: newID(), UserID: user, Type: req.Type, Provider: req.Provider, Model: req.Model, LogicalModelID: req.LogicalModelID, Status: status, InputJSON: narrationJSON(req.Input), CreatedAt: time.Now(), UpdatedAt: time.Now()}
		if err := db.Create(task).Error; err != nil {
			return nil, err
		}
		return task, nil
	}
}

func TestNarrationSettingsCASAndIdentityPreservesControls(t *testing.T) {
	s, _ := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	id := d.Episode.ProjectID
	settings := model.NarrationSettings{Models: map[string]model.NarrationModelChoice{}, Concurrency: 3}
	name := "设置修改"
	result, err := s.SaveNarrationSettings("owner", id, NarrationSettingsRequest{ExpectedRevision: 1, Settings: settings, Name: &name})
	if err != nil || result.Project.Revision != 2 || result.Project.Settings.Concurrency != 3 {
		t.Fatalf("settings: %#v %v", result, err)
	}
	if _, err = s.SaveNarrationSettings("owner", id, NarrationSettingsRequest{ExpectedRevision: 1, Settings: settings}); err == nil {
		t.Fatal("stale settings accepted")
	} else {
		var e *AppError
		if !errors.As(err, &e) || e.Status != 409 || e.Reason != "narration_settings_revision_conflict" {
			t.Fatal(err)
		}
	}
	if _, err = s.SaveNarrationSettings("other", id, NarrationSettingsRequest{ExpectedRevision: 2, Settings: settings}); err == nil {
		t.Fatal("foreign settings accepted")
	}
	if _, err = s.SetNarrationRunning("owner", id, NarrationRunRequest{ExpectedRevision: 2}, false); err != nil {
		t.Fatal(err)
	}
	updated, err := s.SaveNarrationProject("owner", id, NarrationProjectRequest{Name: "改名", Style: "电影感", AspectRatio: "9:16"})
	if err != nil || updated.Status != "paused" || updated.Settings.Concurrency != 3 || updated.Revision != 4 {
		t.Fatalf("identity overwrote controls: %#v %v", updated, err)
	}
	settings.Models["text"] = model.NarrationModelChoice{Provider: "system", Model: "text", Config: map[string]any{"apiKey": "must-not-persist"}}
	if _, err = s.SaveNarrationSettings("owner", id, NarrationSettingsRequest{ExpectedRevision: 4, Settings: settings}); err == nil {
		t.Fatal("secret configuration persisted")
	}
}

func TestNarrationSchedulerPauseResumeConcurrencyAndNewEpisode(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	id := d.Episode.ProjectID
	if _, err := s.CreateNarrationEpisode("owner", id, NarrationSRTRequest{FileName: "second.srt", SRT: narrationTestSRT}); err != nil {
		t.Fatal(err)
	}
	narrationTestModels(t, s, id, 1)
	requests := []CreateTaskRequest{}
	narrationTestTaskAdmission(t, s, db, &requests, model.TaskStatusQueued)
	started, err := s.SetNarrationRunning("owner", id, NarrationRunRequest{ExpectedRevision: 1}, true)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.advanceNarrationProjects(context.Background()); err != nil {
		t.Fatal(err)
	}
	w, err := s.NarrationWorkbench("owner", id)
	if err != nil {
		t.Fatal(err)
	}
	if len(requests) != 1 || w.Counts.Running != 1 || w.Counts.Queued != 1 {
		t.Fatalf("concurrency: calls %d counts %#v", len(requests), w.Counts)
	}
	paused, err := s.SetNarrationRunning("owner", id, NarrationRunRequest{ExpectedRevision: started.Project.Revision}, false)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.advanceNarrationProjects(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 1 {
		t.Fatal("paused project dispatched queued job")
	}
	if _, err = s.CreateNarrationTask("owner", d.Episode.ID, NarrationGenerationRequest{Revision: 1, Kind: "plan", IdempotencyKey: "paused-direct"}); err == nil {
		t.Fatal("direct submission bypassed pause")
	} else {
		var e *AppError
		if !errors.As(err, &e) || e.Reason != "narration_paused" {
			t.Fatal(err)
		}
	}
	var task model.Task
	if err = db.First(&task).Error; err != nil {
		t.Fatal(err)
	}
	if task.Status != model.TaskStatusQueued {
		t.Fatal("pause cancelled in-flight task")
	}
	if err = db.Model(&task).Updates(map[string]any{"status": model.TaskStatusSucceeded, "result_json": "{}"}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err = s.SetNarrationRunning("owner", id, NarrationRunRequest{ExpectedRevision: paused.Project.Revision}, true); err != nil {
		t.Fatal(err)
	}
	newEpisode, err := s.CreateNarrationEpisode("owner", id, NarrationSRTRequest{FileName: "new.srt", SRT: narrationTestSRT})
	if err != nil {
		t.Fatal(err)
	}
	// A fresh service resumes the persisted queue; nothing is kept in process memory.
	restarted := &Service{repo: s.repo, narrationTaskHook: s.narrationTaskHook}
	if err = restarted.advanceNarrationProjects(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 2 {
		t.Fatalf("persisted queued job did not resume: %d", len(requests))
	}
	newDetail, _ := s.NarrationEpisode("owner", newEpisode.Episode.ID)
	if newDetail.Episode.Released || len(newDetail.Tasks) != 0 {
		t.Fatal("new episode was implicitly released")
	}
}

func TestNarrationSchedulerAutoAdoptsAndProtectsSRTChanges(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	id := d.Episode.ProjectID
	narrationTestModels(t, s, id, 2)
	requests := []CreateTaskRequest{}
	narrationTestTaskAdmission(t, s, db, &requests, model.TaskStatusSucceeded)
	if _, err := s.SetNarrationRunning("owner", id, NarrationRunRequest{ExpectedRevision: 1}, true); err != nil {
		t.Fatal(err)
	}
	if err := s.advanceNarrationProjects(context.Background()); err != nil {
		t.Fatal(err)
	}
	got, _ := s.NarrationEpisode("owner", d.Episode.ID)
	plan := NarrationState{Assets: []narration.Asset{{ID: "a1", Kind: "character", Name: "主角", ImagePrompt: "主角参考"}}, Shots: []narration.Shot{{ID: "s1", StartMs: 0, EndMs: 2700, CueIDs: []string{"cue-1"}, AssetIDs: []string{"a1"}, Action: "推门", ImagePrompt: "房门", VideoPrompt: "推进"}}}
	if err := db.Model(&model.Task{}).Where("id = ?", got.Tasks[0].TaskID).Update("result_json", narrationJSON(map[string]any{"text": narrationJSON(plan)})).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.advanceNarrationProjects(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 2 || requests[1].Type != "canvas_text" {
		t.Fatal("adopted assets did not advance to storyboard generation")
	}
	got, err := s.ApplyNarrationTask("owner", d.Episode.ID, got.Tasks[0].TaskID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Episode.Released {
		t.Fatal("plan adoption lost release")
	}
	if err = s.advanceNarrationProjects(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 2 || requests[1].Type != "canvas_text" {
		t.Fatalf("storyboard stage did not start: %#v", requests)
	}
	if _, err = s.ReplaceNarrationSRT("owner", d.Episode.ID, NarrationSRTRequest{Revision: got.Episode.Revision, FileName: "changed.srt", SRT: "1\n00:00:00,000 --> 00:00:03,000\n我走进房间。"}); err != nil {
		t.Fatal(err)
	}
	if err = s.advanceNarrationProjects(context.Background()); err != nil {
		t.Fatal(err)
	}
	changed, _ := s.NarrationEpisode("owner", d.Episode.ID)
	if changed.Episode.Released || len(requests) != 2 {
		t.Fatal("source replacement automatically regenerated paid content")
	}
}

func TestNarrationFailedDispatchRetryAndLatestInbox(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	id := d.Episode.ProjectID
	narrationTestModels(t, s, id, 1)
	calls := 0
	s.narrationTaskHook = func(string, CreateTaskRequest) (*model.Task, error) {
		calls++
		return nil, errors.New("测试渠道暂不可用")
	}
	if _, err := s.SetNarrationRunning("owner", id, NarrationRunRequest{ExpectedRevision: 1}, true); err != nil {
		t.Fatal(err)
	}
	if err := s.advanceNarrationProjects(context.Background()); err != nil {
		t.Fatal(err)
	}
	w, err := s.NarrationWorkbench("owner", id)
	if err != nil {
		t.Fatal(err)
	}
	if w.Counts.Failed != 1 || len(w.Inbox) != 1 || w.Inbox[0].JobID == "" {
		t.Fatalf("submission failure missing: %#v", w)
	}
	if err = s.advanceNarrationProjects(context.Background()); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatal("failed dispatch retried without user action")
	}
	requests := []CreateTaskRequest{}
	narrationTestTaskAdmission(t, s, db, &requests, model.TaskStatusSucceeded)
	if _, err = s.RetryFailedNarration("owner", id, NarrationRunRequest{ExpectedRevision: w.Project.Revision, Scope: "all"}); err != nil {
		t.Fatal(err)
	}
	if err = s.advanceNarrationProjects(context.Background()); err != nil {
		t.Fatal(err)
	}
	w, err = s.NarrationWorkbench("owner", id)
	if err != nil {
		t.Fatal(err)
	}
	if len(requests) != 1 || w.Counts.Failed != 0 || w.Counts.AwaitingReview != 1 || w.Jobs[0].Attempt != 2 {
		t.Fatalf("retry %#v requests %d", w, len(requests))
	}
	before := w.Project.Revision
	w, err = s.RetryFailedNarration("owner", id, NarrationRunRequest{ExpectedRevision: before, Scope: "all"})
	if err != nil {
		t.Fatal(err)
	}
	if w.Project.Revision != before {
		t.Fatal("empty retry changed project state")
	}
}

func TestNarrationPausedRetryWaitsForExplicitResume(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	id := d.Episode.ProjectID
	narrationTestModels(t, s, id, 1)
	s.narrationTaskHook = func(string, CreateTaskRequest) (*model.Task, error) {
		return nil, errors.New("测试渠道暂不可用")
	}
	started, err := s.SetNarrationRunning("owner", id, NarrationRunRequest{ExpectedRevision: 1}, true)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.advanceNarrationProjects(context.Background()); err != nil {
		t.Fatal(err)
	}
	paused, err := s.SetNarrationRunning("owner", id, NarrationRunRequest{ExpectedRevision: started.Project.Revision}, false)
	if err != nil {
		t.Fatal(err)
	}
	if paused.Counts.Failed != 1 {
		t.Fatalf("expected a failed job before retry: %#v", paused.Counts)
	}
	requests := []CreateTaskRequest{}
	narrationTestTaskAdmission(t, s, db, &requests, model.TaskStatusSucceeded)
	retried, err := s.RetryFailedNarration("owner", id, NarrationRunRequest{ExpectedRevision: paused.Project.Revision, Scope: "all"})
	if err != nil {
		t.Fatal(err)
	}
	if retried.Project.Status != "paused" || retried.Counts.Queued != 1 || retried.Counts.Failed != 0 || retried.Jobs[0].Attempt != 2 {
		t.Fatalf("retry should queue work without resuming the project: %#v", retried)
	}
	if err = s.advanceNarrationProjects(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 0 {
		t.Fatal("retry resumed paid generation without explicit project resume")
	}
	if _, err = s.SetNarrationRunning("owner", id, NarrationRunRequest{ExpectedRevision: retried.Project.Revision}, true); err != nil {
		t.Fatal(err)
	}
	if err = s.advanceNarrationProjects(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 1 {
		t.Fatalf("explicit resume did not dispatch the retried job: %d requests", len(requests))
	}
}

func TestNarrationSameRevisionMediaProtectsExpectedState(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	assets := []narration.Asset{{ID: "a1", Kind: "character", Name: "主角"}}
	d, err := s.PatchNarrationEpisode("owner", d.Episode.ID, NarrationPatch{Revision: 1, Assets: &assets})
	if err != nil {
		t.Fatal(err)
	}
	snapshot := d.StateHash
	if err = db.Create(&model.Resource{ID: "selected", UserID: "owner", Kind: "image", Status: model.ResourceStatusReady}).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Create(&model.Task{ID: "selected-task", UserID: "owner", Status: model.TaskStatusSucceeded, Type: "canvas_image", ResultJSON: `{"images":[{"storageKey":"resource:selected"}]}`}).Error; err != nil {
		t.Fatal(err)
	}
	if err = s.repo.SaveNarrationTask(&model.NarrationTask{ID: "link-selected", EpisodeID: d.Episode.ID, Revision: d.Episode.Revision, Kind: "image", TargetID: "a1", TaskID: "selected-task", RequestKey: "selected", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ApplyNarrationTask("owner", d.Episode.ID, "selected-task", d.Episode.Revision); err != nil {
		t.Fatal(err)
	}
	if _, err = s.PatchNarrationEpisode("owner", d.Episode.ID, NarrationPatch{Revision: d.Episode.Revision, ExpectedStateHash: snapshot, Assets: &assets}); err == nil {
		t.Fatal("stale import overwrote adopted media")
	}
	current, _ := s.NarrationEpisode("owner", d.Episode.ID)
	if current.Assets[0].ResourceID != "selected" || current.StateHash == snapshot {
		t.Fatal("selected media missing")
	}
}

func TestNarrationSchedulerUsesLatestQueuedModelAndManualEditStopsRelease(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	id := d.Episode.ProjectID
	p := narrationTestModels(t, s, id, 1)
	p.Status = "running"
	if err := s.repo.SaveNarrationProject(p); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(d.Episode).Update("released", true).Error; err != nil {
		t.Fatal(err)
	}
	job := newNarrationJob(p, d, "plan", "")
	if err := s.repo.EnqueueNarrationJob(&job); err != nil {
		t.Fatal(err)
	}
	p.Settings.Models["text"] = model.NarrationModelChoice{Provider: "system", Model: "new-text", Config: map[string]any{"channelId": "new", "model": "new-text"}}
	if err := s.repo.SaveNarrationProject(p); err != nil {
		t.Fatal(err)
	}
	requests := []CreateTaskRequest{}
	narrationTestTaskAdmission(t, s, db, &requests, model.TaskStatusSucceeded)
	if err := s.advanceNarrationProjects(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 1 || requests[0].Model != "new-text" {
		t.Fatal("queued job ignored new model")
	}
	assets := []narration.Asset{{ID: "a1", Kind: "character", Name: "主角"}}
	if _, err := s.PatchNarrationEpisode("owner", d.Episode.ID, NarrationPatch{Revision: 1, Assets: &assets}); err != nil {
		t.Fatal(err)
	}
	if err := s.advanceNarrationProjects(context.Background()); err != nil {
		t.Fatal(err)
	}
	current, _ := s.NarrationEpisode("owner", d.Episode.ID)
	if current.Episode.Released || len(requests) != 1 {
		t.Fatal("manual edit silently continued generation")
	}
}

func TestNarrationPublicTaskRetryDoesNotPersistSecrets(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	id := d.Episode.ProjectID
	task := model.Task{ID: "failed", UserID: "owner", Status: model.TaskStatusFailed, Type: "canvas_text", Provider: "system", Model: "m", InputJSON: `{"config":{"channelId":"c","model":"m","apiKey":"must-not-copy","secret":"must-not-copy"}}`, CreatedAt: time.Now()}
	if err := db.Create(&task).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.repo.SaveNarrationTask(&model.NarrationTask{ID: "failed-link", EpisodeID: d.Episode.ID, Revision: 1, Kind: "plan", TaskID: task.ID, RequestKey: "failed", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RetryFailedNarration("owner", id, NarrationRunRequest{ExpectedRevision: 1, Scope: "plan"}); err != nil {
		t.Fatal(err)
	}
	jobs, err := s.repo.NarrationJobs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 || strings.Contains(jobs[0].RequestJSON, "must-not-copy") {
		t.Fatalf("unsafe retry snapshot: %#v", jobs)
	}
}

func TestNarrationSettingsAspectCapability(t *testing.T) {
	spec := CapabilitySpec{Capability: "video", Options: map[string]OptionConstraint{"size": {Values: []any{"16:9", "1:1"}}}}
	if err := narrationAspectIssue(spec, "16:9"); err != nil {
		t.Fatal(err)
	}
	if err := narrationAspectIssue(spec, "9:16"); err == nil {
		t.Fatal("video accepted unsupported aspect")
	}
}

func TestNarrationImageAspectDefersToDramaSizeValidation(t *testing.T) {
	spec := pixelOnlyImageSpec()
	if err := narrationAspectIssue(spec, "16:9"); err != nil {
		t.Fatalf("pixel dimensions rejected before image size conversion: %v", err)
	}
	if request := dramaImageRequestForSpec(spec, nil, "16:9", "1k"); request.Issue != "" || request.Size != "1824x1024" {
		t.Fatalf("image ratio was not converted to the declared size: %+v", request)
	}
	if request := dramaImageRequestForSpec(spec, nil, "4:3", "1k"); request.Issue == "" {
		t.Fatal("unsupported image ratio must still be rejected by shared validation")
	}
}

func TestNarrationDispatchReceiptRecoveredBeforeConcurrencyGate(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	id := d.Episode.ProjectID
	narrationTestModels(t, s, id, 1)
	requests := []CreateTaskRequest{}
	narrationTestTaskAdmission(t, s, db, &requests, model.TaskStatusQueued)
	if _, err := s.SetNarrationRunning("owner", id, NarrationRunRequest{ExpectedRevision: 1}, true); err != nil {
		t.Fatal(err)
	}
	if err := s.advanceNarrationProjects(context.Background()); err != nil {
		t.Fatal(err)
	}
	jobs, err := s.repo.NarrationJobs(id)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Model(&model.NarrationJob{}).Where("id = ?", jobs[0].ID).Updates(map[string]any{"status": "dispatching", "task_id": ""}).Error; err != nil {
		t.Fatal(err)
	}
	restarted := &Service{repo: s.repo, narrationTaskHook: s.narrationTaskHook}
	if err = restarted.advanceNarrationProjects(context.Background()); err != nil {
		t.Fatal(err)
	}
	jobs, err = s.repo.NarrationJobs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(requests) != 1 || jobs[0].Status != "submitted" || jobs[0].TaskID == "" {
		t.Fatalf("receipt recovery duplicated or stalled: %#v calls %d", jobs, len(requests))
	}
}

func TestNarrationInboxSuppressesSupersededFailure(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	p, _ := s.narrationOwnedProject("owner", d.Episode.ProjectID)
	job := newNarrationJob(p, d, "plan", "")
	job.Status = "failed"
	job.Error = "old"
	job.CreatedAt = time.Now().Add(-time.Minute)
	job.UpdatedAt = job.CreatedAt
	if err := s.repo.EnqueueNarrationJob(&job); err != nil {
		t.Fatal(err)
	}
	for index, status := range []model.TaskStatus{model.TaskStatusFailed, model.TaskStatusSucceeded} {
		task := model.Task{ID: newID(), UserID: "owner", Status: status, Type: "canvas_text", CreatedAt: time.Now().Add(time.Duration(index) * time.Millisecond)}
		if err := db.Create(&task).Error; err != nil {
			t.Fatal(err)
		}
		if err := s.repo.SaveNarrationTask(&model.NarrationTask{ID: newID(), EpisodeID: d.Episode.ID, Kind: "plan", Revision: 1, TaskID: task.ID, RequestKey: task.ID, CreatedAt: task.CreatedAt}); err != nil {
			t.Fatal(err)
		}
	}
	w, err := s.NarrationWorkbench("owner", p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(w.Inbox) != 1 || w.Counts.Failed != 0 || w.Counts.AwaitingReview != 1 {
		t.Fatalf("obsolete failure remained: %#v", w)
	}
}

func TestNarrationIdleWhenReleasedWorkComplete(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	if err := db.Create(&model.Resource{ID: "finished-video", UserID: "owner", Kind: "video", Status: model.ResourceStatusReady, DurationMs: 3000}).Error; err != nil {
		t.Fatal(err)
	}
	shots := []narration.Shot{{ID: "s1", StartMs: 0, EndMs: 2700, CueIDs: []string{"cue-1"}, Action: "推门", ResourceID: "finished-video"}}
	if _, err := s.PatchNarrationEpisode("owner", d.Episode.ID, NarrationPatch{Revision: 1, Shots: &shots}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetNarrationRunning("owner", d.Episode.ProjectID, NarrationRunRequest{ExpectedRevision: 1}, true); err != nil {
		t.Fatal(err)
	}
	if err := s.advanceNarrationProjects(context.Background()); err != nil {
		t.Fatal(err)
	}
	w, err := s.NarrationWorkbench("owner", d.Episode.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	if w.Project.Status != "idle" {
		t.Fatalf("finished project remained %s", w.Project.Status)
	}
}
