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
	state.Shots[0].SceneIDs = []string{"street", "scene"}
	state.Shots[0].Frames = []narration.Frame{{SceneIDs: []string{"street"}}, {SceneIDs: []string{"scene"}}}
	state.Shots[1].Frames = []narration.Frame{{SceneIDs: []string{"scene"}}, {SceneIDs: []string{"other"}}}
	if narrationPreviousShot(state, "b") == nil {
		t.Fatal("跨场段落应按实际前段结束镜与本段起幅场景判断")
	}
}

func TestNarrationWorkflowRejectsInvalidSettings(t *testing.T) {
	for _, settings := range []model.NarrationSettings{{ReviewMode: "invalid"}, {MediaMode: "invalid"}, {VideoContinuity: "tail_frame"}, {ReferenceLimit: 21}, {WorldNotes: strings.Repeat("世", 1501)}} {
		if validateNarrationWorkflow(&settings) == nil {
			t.Fatal("invalid workflow accepted")
		}
	}
}

func TestNarrationContinuationRetainsMediaAndReviewsOnlyChangedTail(t *testing.T) {
	before := NarrationState{Assets: []narration.Asset{{ID: "scene", Kind: "scene"}}, Shots: []narration.Shot{
		{ID: "a", AssetIDs: []string{"scene"}, StartMs: 0, EndMs: 2000, ResourceID: "va"},
		{ID: "b", AssetIDs: []string{"scene"}, StartMs: 2000, EndMs: 4000, ResourceID: "vb"},
		{ID: "c", AssetIDs: []string{"scene"}, StartMs: 4000, EndMs: 6000, ResourceID: "vc"},
	}}
	after := before
	after.Shots = append([]narration.Shot(nil), before.Shots...)
	usedTail := narrationTailDependency(&before.Shots[0])
	after.VideoTakes = map[string][]NarrationVideoTake{"b": {{ResourceID: "vb", Source: "generated", TailDependency: &usedTail}}}
	service := &Service{}
	after.Shots[0].Action = "修改动作"
	after.Shots[0].VideoPrompt = "新的导演描述"
	after.Shots[0].PromptStatus = "review"
	if err := service.invalidateNarrationContinuations("owner", before, &after); err != nil {
		t.Fatal(err)
	}
	if after.Shots[1].AssetsStale || after.Shots[2].AssetsStale || after.Shots[1].ResourceID != "vb" {
		t.Fatal("text edit changed actual tail")
	}
	after.Shots[1].SourceInMs = 321
	before.Shots[1].SourceInMs = 321
	after.Shots[0].SourceInMs = 200
	if err := service.invalidateNarrationContinuations("owner", before, &after); err != nil {
		t.Fatal(err)
	}
	if after.Shots[0].ResourceID != "va" || after.Shots[1].ResourceID != "vb" || after.Shots[1].SourceInMs != 321 || !after.Shots[1].AssetsStale || after.Shots[2].ResourceID != "vc" || after.Shots[2].AssetsStale {
		t.Fatal("trim did not preserve the direct dependent take and unaffected successor")
	}
	if narrationSameTailDependency(narrationJSON(&before.Shots[0]), &after.Shots[0]) || !narrationSameTailDependency(narrationJSON(&before.Shots[0]), &before.Shots[0]) {
		t.Fatal("legacy pending tail hash lost its extraction point")
	}
	neverUsed := ""
	for _, take := range []NarrationVideoTake{{Source: "uploaded"}, {Source: "canvas"}, {Source: "existing"}, {Source: "generated", TailDependency: &neverUsed}} {
		take.ResourceID = "vb"
		after.VideoTakes["b"] = []NarrationVideoTake{take}
		after.Shots[1].AssetsStale = false
		if err := service.invalidateNarrationContinuations("owner", before, &after); err != nil || after.Shots[1].AssetsStale {
			t.Fatalf("未用尾帧的视频被误标: %s, %v", take.Source, err)
		}
	}
	stored, db := narrationTestService(t)
	oldTask := model.Task{ID: "old-task", UserID: "owner", Type: "canvas_video", Status: model.TaskStatusSucceeded, InputJSON: narrationJSON(map[string]string{"narrationPredecessor": narrationJSON(before.Shots[0])})}
	if err := db.Create(&oldTask).Error; err != nil {
		t.Fatal(err)
	}
	after.VideoTakes["b"] = []NarrationVideoTake{{Source: "generated", ResourceID: "vb", TaskID: oldTask.ID}}
	if err := stored.invalidateNarrationContinuations("other", before, &after); err != nil || after.Shots[1].AssetsStale {
		t.Fatalf("不该猜测他人的任务输入: %v", err)
	}
	if err := stored.invalidateNarrationContinuations("owner", before, &after); err != nil || !after.Shots[1].AssetsStale || after.VideoTakes["b"][0].TailDependency == nil {
		t.Fatalf("已有任务记录未恢复实际尾帧依赖: %v", err)
	}
	if *after.VideoTakes["b"][0].TailDependency != usedTail {
		t.Fatal("恢复尾帧依赖不应复制整段历史正文")
	}
}
