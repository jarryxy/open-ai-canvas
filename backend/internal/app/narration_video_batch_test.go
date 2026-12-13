package app

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
	"yingce/backend/internal/repository"
)

func TestNarrationVideoBatchQueue(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	p := narrationTestModels(t, s, d.Episode.ProjectID, 2)
	id := d.Episode.ID
	var ids []string
	var shots []narration.Shot
	for i := 0; i < 10; i++ {
		key := fmt.Sprintf("s%d", i+1)
		ids = append(ids, key)
		shots = append(shots, narration.Shot{ID: key, StartMs: int64(i * 270), EndMs: int64((i + 1) * 270), CueIDs: []string{"cue-1"}, Action: key, VideoPrompt: "推门" + key, Continuity: "restart"})
	}
	d, err := s.PatchNarrationEpisode("owner", id, NarrationPatch{Revision: 1, Shots: &shots})
	if err != nil {
		t.Fatal(err)
	}
	req := NarrationVideoBatchRequest{Revision: d.Episode.Revision, ExpectedRevision: p.Revision, ExpectedStateHash: d.StateHash, TargetIDs: ids}
	if _, err = s.QueueNarrationVideos("other", id, req); err == nil {
		t.Fatal("foreign queue")
	}
	jobs, err := s.QueueNarrationVideos("owner", id, req)
	if err != nil || len(jobs) != 10 {
		t.Fatalf("enqueue: %v %d", err, len(jobs))
	}
	if _, err = s.QueueNarrationVideos("owner", id, req); err == nil {
		t.Fatal("stale batch accepted")
	}
	batch := jobs[0].BatchID
	var calls []CreateTaskRequest
	narrationTestTaskAdmission(t, s, db, &calls, model.TaskStatusRunning)
	dispatch := func() {
		t.Helper()
		restarted := &Service{repo: s.repo, narrationTaskHook: s.narrationTaskHook}
		if err := restarted.advanceNarrationProject(context.Background(), "owner", p.ID); err != nil {
			t.Fatal(err)
		}
	}
	dispatch()
	dispatch()
	wb, err := s.NarrationWorkbench("owner", p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 2 || wb.Queue.Queued != 8 || wb.Queue.Running != 2 || !strings.Contains(wb.Jobs[2].Wait, "2/2") {
		t.Fatalf("calls %d queue %+v next %+v", len(calls), wb.Queue, wb.Jobs[2])
	}
	body := "停步看向窗外"
	updated, err := s.PatchNarrationEpisode("owner", id, NarrationPatch{Revision: req.Revision, ExpectedStateHash: req.ExpectedStateHash, PromptEdit: &NarrationPromptEdit{TargetID: "s3", VideoPrompt: &body}})
	if err != nil || updated.Episode.Revision != req.Revision {
		t.Fatalf("edit: %v", err)
	}
	if err = db.Model(&model.Task{}).Where("id=?", wb.Jobs[0].TaskID).Update("status", "failed").Error; err != nil {
		t.Fatal(err)
	}
	dispatch()
	if len(calls) != 3 || !strings.Contains(calls[2].Prompt, body) {
		t.Fatal("queued video did not use latest body", len(calls))
	}
	if _, err = s.CancelNarrationVideos("other", id, batch, "", true); err == nil {
		t.Fatal("foreign cancellation")
	}
	if n, err := s.CancelNarrationVideos("owner", id, batch, jobs[1].ID, false); err != nil || n != 0 {
		t.Fatal("cancelled submitted task", n, err)
	}
	if n, err := s.CancelNarrationVideos("owner", id, batch, jobs[3].ID, false); err != nil || n != 1 {
		t.Fatal("cancel", n, err)
	}
	if n, err := s.CancelNarrationVideos("owner", id, batch, "", true); err != nil || n != 6 {
		t.Fatal("stop batch", n, err)
	}
	dispatch()
	wb, err = s.NarrationWorkbench("owner", p.ID)
	if err != nil || wb.Queue.Queued != 0 || wb.Queue.Running != 2 || len(calls) != 3 {
		t.Fatal("cancelled job submitted", err)
	}
	latest, err := s.NarrationEpisode("owner", id)
	if err != nil {
		t.Fatal(err)
	}
	row := narrationLatestTasks(latest)[narrationTaskSlot("video", "s1")]
	wb, err = s.RetryFailedNarration("owner", p.ID, NarrationRunRequest{ExpectedRevision: wb.Project.Revision, Scope: "videos", RetryID: row.ID})
	if err != nil || wb.Queue.Queued != 1 || wb.Counts.Failed != 0 {
		t.Fatal("single retry not queued", err)
	}
	dispatch()
	if len(calls) != 3 {
		t.Fatal("retry exceeded concurrency")
	}
	if err = db.Model(&model.Task{}).Where("status=?", "running").Update("status", "failed").Error; err != nil {
		t.Fatal(err)
	}
	dispatch()
	if len(calls) != 4 || !strings.Contains(calls[3].Prompt, "推门s1") {
		t.Fatal("wrong retry", len(calls))
	}
}

func TestNarrationVideoBatchSharesProjectCapacity(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	p := narrationTestModels(t, s, d.Episode.ProjectID, 2)
	other, err := s.CreateNarrationEpisode("owner", p.ID, NarrationSRTRequest{FileName: "其他集.srt", SRT: narrationTestSRT})
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"image", "prompts"} {
		if err = db.Create(&model.Task{ID: kind, UserID: "owner", Status: model.TaskStatusRunning}).Error; err != nil {
			t.Fatal(err)
		}
		if err = s.repo.SaveNarrationTask(&model.NarrationTask{ID: kind, EpisodeID: other.Episode.ID, Revision: other.Episode.Revision, Kind: kind, TaskID: kind, RequestKey: kind}); err != nil {
			t.Fatal(err)
		}
	}
	shots := []narration.Shot{{ID: "a", EndMs: 2700, CueIDs: []string{"cue-1"}, Action: "推门", VideoPrompt: "推门"}}
	d, err = s.PatchNarrationEpisode("owner", d.Episode.ID, NarrationPatch{Revision: 1, Shots: &shots})
	if err != nil {
		t.Fatal(err)
	}
	var calls []CreateTaskRequest
	narrationTestTaskAdmission(t, s, db, &calls, model.TaskStatusRunning)
	_, err = s.QueueNarrationVideos("owner", d.Episode.ID, NarrationVideoBatchRequest{Revision: d.Episode.Revision, ExpectedRevision: p.Revision, ExpectedStateHash: d.StateHash, TargetIDs: []string{"a"}})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.advanceNarrationProjects(context.Background()); err != nil || len(calls) != 0 {
		t.Fatal("ignored jobs in another episode", err)
	}
	wb, err := s.NarrationWorkbench("owner", p.ID)
	if err != nil || wb.Queue.Queued != 1 || wb.Queue.Running != 2 || !strings.Contains(wb.Jobs[0].Wait, "2/2") {
		t.Fatal("shared capacity missing", err)
	}
	if err = db.Model(&model.Task{}).Where("id=?", "image").Update("status", "failed").Error; err != nil {
		t.Fatal(err)
	}
	if err = s.advanceNarrationProjects(context.Background()); err != nil || len(calls) != 1 {
		t.Fatal("did not reuse free slot", err)
	}
}

func TestNarrationVideoBatchAccountLimit(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	p := narrationTestModels(t, s, d.Episode.ProjectID, 1)
	shots := []narration.Shot{{ID: "a", EndMs: 2700, CueIDs: []string{"cue-1"}, Action: "推门", VideoPrompt: "推门"}}
	d, err := s.PatchNarrationEpisode("owner", d.Episode.ID, NarrationPatch{Revision: 1, Shots: &shots})
	if err != nil {
		t.Fatal(err)
	}
	req := NarrationVideoBatchRequest{Revision: d.Episode.Revision, ExpectedRevision: p.Revision, ExpectedStateHash: d.StateHash, TargetIDs: []string{"a"}}
	if _, err = s.QueueNarrationVideos("owner", d.Episode.ID, req); err != nil {
		t.Fatal(err)
	}
	body := "关门"
	d, err = s.PatchNarrationEpisode("owner", d.Episode.ID, NarrationPatch{Revision: req.Revision, ExpectedStateHash: req.ExpectedStateHash, PromptEdit: &NarrationPromptEdit{TargetID: "a", VideoPrompt: &body}})
	if err != nil || d.Episode.Revision != req.Revision {
		t.Fatal("queued-only edit", err)
	}
	s.narrationTaskHook = func(string, CreateTaskRequest) (*model.Task, error) {
		return nil, normalizeTaskAdmissionError(repository.ErrActiveTaskLimit, 1)
	}
	if err = s.advanceNarrationProject(context.Background(), "owner", p.ID); err != nil {
		t.Fatal(err)
	}
	wb, err := s.NarrationWorkbench("owner", p.ID)
	if err != nil || wb.Queue.Queued != 1 || wb.Jobs[0].Wait != "等待账号任务空位" || wb.Counts.Failed != 0 {
		t.Fatalf("backpressure %+v %v", wb, err)
	}
	var calls []CreateTaskRequest
	narrationTestTaskAdmission(t, s, db, &calls, model.TaskStatusRunning)
	if err = s.advanceNarrationProject(context.Background(), "owner", p.ID); err != nil || len(calls) != 1 {
		t.Fatal("resume", err, len(calls))
	}
	if err = db.Create(&model.Resource{ID: "movie", UserID: "owner", Kind: "video", Status: model.ResourceStatusReady, DurationMs: 3000}).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Model(&model.Task{}).Where("status=?", "running").Updates(map[string]any{"status": "succeeded", "result_json": `{"videos":[{"storageKey":"resource:movie"}]}`}).Error; err != nil {
		t.Fatal(err)
	}
	if err = s.advanceNarrationProjects(context.Background()); err != nil {
		t.Fatal(err)
	}
	result, err := s.NarrationEpisode("owner", d.Episode.ID)
	if err != nil || result.Shots[0].ResourceID != "movie" || len(calls) != 1 {
		t.Fatal("failed to apply video exactly once", err)
	}
	wb, err = s.NarrationWorkbench("owner", p.ID)
	if err != nil || wb.Queue.Succeeded != 1 || wb.Queue.Queued != 0 || wb.Project.Status != "idle" {
		t.Fatal("queue did not complete", err)
	}
	repeat, err := s.QueueNarrationVideos("owner", d.Episode.ID, NarrationVideoBatchRequest{Revision: result.Episode.Revision, ExpectedRevision: wb.Project.Revision, ExpectedStateHash: result.StateHash, TargetIDs: req.TargetIDs})
	if err != nil || len(repeat) != 1 || repeat[0].Attempt != 2 || repeat[0].BatchID == wb.Jobs[0].BatchID {
		t.Fatal("invalid re-shoot", err)
	}
	if n, err := s.CancelNarrationVideos("owner", d.Episode.ID, wb.Jobs[0].BatchID, "", true); err != nil || n != 0 {
		t.Fatal("old cancellation reached new batch", err)
	}
	if err = s.advanceNarrationProjects(context.Background()); err != nil || len(calls) != 2 {
		t.Fatal("old success blocked re-shoot", err)
	}
}

func TestNarrationVideoBatchSkipsDependentShot(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	p := narrationTestModels(t, s, d.Episode.ProjectID, 2)
	p.Settings.VideoContinuity = "smart"
	if err := s.repo.SaveNarrationProject(p); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.Resource{ID: "old", UserID: "owner", Kind: "video", Status: model.ResourceStatusReady, DurationMs: 3000}).Error; err != nil {
		t.Fatal(err)
	}
	state := NarrationState{Assets: []narration.Asset{{ID: "room", Name: "办公室", Kind: "scene"}}, Shots: []narration.Shot{
		{ID: "a", EndMs: 900, SceneIDs: []string{"room"}, VideoPrompt: "推门", ResourceID: "old"},
		{ID: "b", StartMs: 900, EndMs: 1800, SceneIDs: []string{"room"}, VideoPrompt: "进门", Continuity: "scene_tail"},
		{ID: "c", StartMs: 1800, EndMs: 2700, VideoPrompt: "街道", Continuity: "restart"},
	}}
	if err := db.Model(d.Episode).Update("state_json", narrationJSON(state)).Error; err != nil {
		t.Fatal(err)
	}
	d, err := s.NarrationEpisode("owner", d.Episode.ID)
	if err != nil {
		t.Fatal(err)
	}
	jobs, err := s.QueueNarrationVideos("owner", d.Episode.ID, NarrationVideoBatchRequest{
		Revision: d.Episode.Revision, ExpectedRevision: p.Revision, ExpectedStateHash: d.StateHash, TargetIDs: []string{"c", "b", "a"},
	})
	if err != nil || len(jobs) != 3 || jobs[1].ParentID != "a" {
		t.Fatalf("dependency: %v, plan %+v", err, d.VideoPredecessors)
	}
	var calls []CreateTaskRequest
	narrationTestTaskAdmission(t, s, db, &calls, model.TaskStatusRunning)
	if err = s.advanceNarrationProjects(context.Background()); err != nil {
		t.Fatal(err)
	}
	wb, err := s.NarrationWorkbench("owner", p.ID)
	if err != nil || len(calls) != 2 || wb.Jobs[0].TaskID == "" || wb.Jobs[2].TaskID == "" || wb.Jobs[1].Wait != "等待第 1 段视频生成" {
		t.Fatalf("independent shot blocked: %v, calls %d, jobs %+v", err, len(calls), wb.Jobs)
	}
	if err = db.Model(&model.Task{}).Where("id=?", wb.Jobs[0].TaskID).Update("status", "failed").Error; err != nil {
		t.Fatal(err)
	}
	if err = s.advanceNarrationProjects(context.Background()); err != nil {
		t.Fatal(err)
	}
	wb, err = s.NarrationWorkbench("owner", p.ID)
	if err != nil || len(calls) != 2 || wb.Jobs[1].Status != "failed" || !strings.Contains(wb.Jobs[1].Error, "第 1 段") {
		t.Fatal("failed parent did not block child", err)
	}
}

func TestNarrationVideoDependencyRequiresNewTake(t *testing.T) {
	d := &NarrationDetail{Episode: &model.NarrationEpisode{}, NarrationState: NarrationState{Shots: []narration.Shot{{ID: "a", ResourceID: "old"}, {ID: "b"}, {ID: "c"}}}}
	parent := model.NarrationJob{Kind: "video", BatchID: "batch", TargetID: "a", Status: "queued"}
	child := model.NarrationJob{Kind: "video", BatchID: "batch", TargetID: "b", ParentID: "a"}
	queue := narrationVideoQueueFor(d, []*model.NarrationJob{&parent})
	latest := queue.latest
	check := func(wantWait, wantFailure bool) {
		t.Helper()
		wait, failed := queue.dependency(child)
		if (wait != "") != wantWait || failed != wantFailure {
			t.Fatal(wait, failed)
		}
	}
	check(true, false)
	parent.Status = "cancelled"
	check(true, true)
	parent.Status = "submitted"
	parent.TaskID = "new"
	row := NarrationTaskView{NarrationTask: model.NarrationTask{TaskID: "new"}, Task: &model.Task{Status: model.TaskStatusSucceeded}}
	key := narrationTaskSlot("video", "a")
	latest[key] = row
	check(true, false)
	row.ApplyError = "回写失败"
	latest[key] = row
	check(true, true)
	row.ApplyError = ""
	row.Applied = true
	latest[key] = row
	check(false, false)
	child.ParentID = ""
	check(false, false)
}
