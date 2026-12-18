package app

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
	"yingce/backend/internal/repository"
)

const narrationTestSRT = "1\n00:00:00,000 --> 00:00:02,700\n我推开门。"

func narrationTestService(t *testing.T) (*Service, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "narration.db")), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&model.NarrationProject{}, &model.NarrationEpisode{}, &model.NarrationRevision{}, &model.NarrationTask{}, &model.NarrationPromptExport{}, &model.NarrationJob{}, &model.NarrationAssetBatch{}, &model.Task{}, &model.Resource{}, &model.ChannelModel{}); err != nil {
		t.Fatal(err)
	}
	video := dramaVideoFixture()
	if err = db.Create(&model.ChannelModel{ID: "narration-video", ChannelID: "test", ModelKey: "video-test", Capability: "video", Protocol: model.ChannelInterfaceVolcengineArkVideo, Enabled: true, CapabilityConfigJSON: narrationJSON(ModelCapabilityConfig{Version: 1, Video: &video})}).Error; err != nil {
		t.Fatal(err)
	}
	sql, _ := db.DB()
	t.Cleanup(func() { _ = sql.Close() })
	return &Service{repo: repository.New(db)}, db
}
func narrationTestEpisode(t *testing.T, s *Service) *NarrationDetail {
	t.Helper()
	p, err := s.SaveNarrationProject("owner", "", NarrationProjectRequest{Name: "解说测试"})
	if err != nil {
		t.Fatal(err)
	}
	// Workflow fixtures isolate narration from the separately tested skill catalog.
	p.Settings.Skills = nil
	if err := s.repo.SaveNarrationProject(p); err != nil {
		t.Fatal(err)
	}
	d, err := s.CreateNarrationEpisode("owner", p.ID, NarrationSRTRequest{FileName: "第一集.srt", SRT: narrationTestSRT})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestNarrationNewProjectDefaultSkillsPreserveExistingSettings(t *testing.T) {
	s, _ := narrationTestService(t)
	p, err := s.SaveNarrationProject("owner", "", NarrationProjectRequest{Name: "默认技能"})
	if err != nil {
		t.Fatal(err)
	}
	saved, err := s.narrationOwnedProject("owner", p.ID)
	if err != nil {
		t.Fatal(err)
	}
	for step, path := range map[string]string{
		"bible": "references/studio-assets.md", "script": "references/studio-storyboard.md", "prompt": "references/studio-video-prompt.md",
	} {
		ref := saved.Settings.Skills[step]
		if ref == nil || ref.SkillID != "yingce-narration-workflow" || ref.SkillName != "影策文案解说制作工作流" || ref.Path != path {
			t.Fatalf("default %s skill not persisted: %#v", step, ref)
		}
	}
	saved.Settings.Skills = map[string]*model.NarrationSkillRef{"prompt": {SkillID: "custom", Path: "SKILL.md"}}
	if err := s.repo.SaveNarrationProject(saved); err != nil {
		t.Fatal(err)
	}
	updated, err := s.SaveNarrationProject("owner", p.ID, NarrationProjectRequest{Name: "重命名"})
	if err != nil {
		t.Fatal(err)
	}
	if len(updated.Settings.Skills) != 1 || updated.Settings.Skills["prompt"].SkillID != "custom" {
		t.Fatalf("editing existing project restored default skills: %#v", updated.Settings.Skills)
	}
}
func TestNarrationOwnershipInvalidReplacementAndRevision(t *testing.T) {
	s, _ := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	id := d.Episode.ID
	if _, err := s.NarrationEpisode("other", id); err == nil {
		t.Fatal("foreign read accepted")
	} else {
		var apiErr *AppError
		if !errors.As(err, &apiErr) || apiErr.Status != 404 || apiErr.Code != 404 || apiErr.Reason != "not_found" {
			t.Fatalf("foreign read not a structured 404: %v", err)
		}
	}
	if _, err := s.ReplaceNarrationSRT("owner", id, NarrationSRTRequest{Revision: 1, FileName: "bad.srt", SRT: "broken"}); err == nil {
		t.Fatal("invalid replacement accepted")
	}
	got, _ := s.NarrationEpisode("owner", id)
	if got.Episode.Revision != 1 || got.Cues[0].Text != "我推开门。" {
		t.Fatal("invalid replacement changed current source")
	}
	title := "改名"
	if _, err := s.PatchNarrationEpisode("owner", id, NarrationPatch{Revision: 1, Title: &title}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PatchNarrationEpisode("owner", id, NarrationPatch{Revision: 1, Title: &title}); err == nil {
		t.Fatal("stale write accepted")
	}
}

func TestNarrationTaskReceiptAndClaim(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	id := d.Episode.ID
	task := model.Task{ID: "receipt-task", UserID: "owner", Status: model.TaskStatusSucceeded, Type: "canvas_text", ResultJSON: `{"text":"{}"}`, InputJSON: `{"metadata":{"narrationEpisodeId":"` + id + `","narrationRequestKey":"request-1"}}`}
	if err := db.Create(&task).Error; err != nil {
		t.Fatal(err)
	}
	req := NarrationGenerationRequest{Revision: 1, Kind: "plan", IdempotencyKey: "request-1"}
	claim := model.NarrationTask{ID: "claim", EpisodeID: id, Revision: 1, Kind: "plan", RequestKey: "request-1", RequestHash: fmt.Sprintf("%x", sha256.Sum256([]byte(narrationJSON(req))))}
	if err := s.repo.ClaimNarrationTask(&claim); err != nil {
		t.Fatal(err)
	}
	duplicate := claim
	duplicate.ID = "duplicate"
	if err := s.repo.ClaimNarrationTask(&duplicate); err == nil {
		t.Fatal("duplicate request claimed")
	}
	got, err := s.CreateNarrationTask("owner", id, NarrationGenerationRequest{Revision: 1, Kind: "plan", IdempotencyKey: "request-1"})
	if err != nil || got.ID != task.ID {
		t.Fatalf("recover receipt: %v %v", got, err)
	}
	got, err = s.CreateNarrationTask("owner", id, NarrationGenerationRequest{Revision: 1, Kind: "plan", IdempotencyKey: "request-1"})
	if err != nil || got.ID != task.ID {
		t.Fatalf("duplicate created a new task: %v %v", got, err)
	}
	var count int64
	db.Model(&model.Task{}).Count(&count)
	if count != 1 {
		t.Fatal("duplicate submission")
	}
	if _, err = s.CreateNarrationTask("owner", id, NarrationGenerationRequest{Revision: 1, Kind: "plan", TargetID: "different", IdempotencyKey: "request-1"}); err == nil {
		t.Fatal("different request reused key")
	}
}
func TestNarrationBatchRewriteDuringVideo(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	id := d.Episode.ID
	narrationTestModels(t, s, d.Episode.ProjectID, 2)
	shots := []narration.Shot{{ID: "one", EndMs: 1300, CueIDs: []string{"cue-1"}, Action: "开门", VideoPrompt: "开门"}, {ID: "two", StartMs: 1300, EndMs: 2700, CueIDs: []string{"cue-1"}, Action: "停步", VideoPrompt: "停步"}}
	d, err := s.PatchNarrationEpisode("owner", id, NarrationPatch{Revision: 1, Shots: &shots})
	if err != nil {
		t.Fatal(err)
	}
	rev := d.Episode.Revision
	var requests []CreateTaskRequest
	narrationTestTaskAdmission(t, s, db, &requests, model.TaskStatusRunning)
	if _, err = s.CreateNarrationTask("owner", id, NarrationGenerationRequest{Kind: "video", TargetID: "one", Revision: rev, IdempotencyKey: "video"}); err != nil {
		t.Fatal(err)
	}
	req := NarrationGenerationRequest{Kind: "prompts", Revision: rev, ExpectedStateHash: d.StateHash, TargetIDs: []string{"one", "two"}, IncludeProtected: true, Instruction: "减少运镜", IdempotencyKey: "conflict"}
	if _, err = s.CreateNarrationTask("owner", id, req); err == nil {
		t.Fatal("admitted conflicting rewrite")
	}
	req.TargetIDs = []string{"two"}
	req.IdempotencyKey = "rewrite"
	task, err := s.CreateNarrationTask("owner", id, req)
	if err != nil {
		t.Fatal(err)
	}
	if len(requests) != 2 || !strings.Contains(requests[1].Prompt, "减少运镜") {
		t.Fatal("incorrect billing or instruction")
	}
	if err = db.Model(task).Updates(map[string]any{"status": "succeeded", "result_json": narrationJSON(map[string]string{"text": `{"shots":[{"id":"two","videoPrompt":"站定"}]}`})}).Error; err != nil {
		t.Fatal(err)
	}
	d, err = s.ApplyNarrationTask("owner", id, task.ID, rev)
	if err != nil {
		t.Fatal(err)
	}
	if d.Episode.Revision != rev || d.Shots[0].VideoPrompt != "开门" || d.Shots[1].VideoPrompt != "站定" {
		t.Fatalf("unexpected result: %+v", d.Shots)
	}
}

func TestNarrationPromptEditDuringVideo(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	id := d.Episode.ID
	shots := []narration.Shot{
		{ID: "one", EndMs: 1300, CueIDs: []string{"cue-1"}, Action: "开门", VideoPrompt: "开门"},
		{ID: "two", StartMs: 1300, EndMs: 2700, CueIDs: []string{"cue-1"}, Action: "停步", VideoPrompt: "停步"},
	}
	d, err := s.PatchNarrationEpisode("owner", id, NarrationPatch{Revision: 1, Shots: &shots})
	if err != nil {
		t.Fatal(err)
	}
	rev := d.Episode.Revision
	task := model.Task{ID: "run", UserID: "owner", Type: "canvas_video", Status: model.TaskStatusRunning, ResultJSON: `{"videos":[{"storageKey":"resource:movie"}]}`}
	if err = db.Create(&task).Error; err != nil {
		t.Fatal(err)
	}
	if err = s.repo.SaveNarrationTask(&model.NarrationTask{ID: "link", EpisodeID: id, Revision: rev, TargetID: "one", Kind: "video", TaskID: task.ID, RequestKey: "task"}); err != nil {
		t.Fatal(err)
	}
	body := "停步回头"
	req := NarrationPatch{Revision: rev, ExpectedStateHash: d.StateHash, PromptEdit: &NarrationPromptEdit{TargetID: "one", VideoPrompt: &body}}
	if _, err = s.PatchNarrationEpisode("owner", id, req); err == nil {
		t.Fatal("edited running target")
	}
	req.PromptEdit.TargetID = "two"
	d, err = s.PatchNarrationEpisode("owner", id, req)
	if err != nil {
		t.Fatal(err)
	}
	if d.Episode.Revision != rev || d.Shots[1].PreviousPrompt != "停步" || d.Shots[1].PromptSource != "manual" {
		t.Fatalf("edit lost prior prompt or invalidated video: %+v", d.Shots)
	}
	if _, err = s.PatchNarrationEpisode("owner", id, req); err == nil {
		t.Fatal("accepted stale state")
	}
	if err = db.Create(&model.Resource{ID: "movie", UserID: "owner", Kind: "video", Status: model.ResourceStatusReady, DurationMs: 5000}).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Model(&task).Update("status", model.TaskStatusSucceeded).Error; err != nil {
		t.Fatal(err)
	}
	d, err = s.ApplyNarrationTask("owner", id, task.ID, rev)
	if err != nil {
		t.Fatal(err)
	}
	if d.Shots[0].ResourceID != "movie" || d.Shots[1].VideoPrompt != body {
		t.Fatalf("lost video or edit: %+v", d.Shots)
	}
}

func TestNarrationParallelResultAndStaleSource(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	id := d.Episode.ID
	assets := []narration.Asset{{ID: "a1", Name: "主角", Kind: "character"}, {ID: "a2", Name: "客厅", Kind: "scene"}}
	d, err := s.PatchNarrationEpisode("owner", id, NarrationPatch{Revision: 1, Assets: &assets})
	if err != nil {
		t.Fatal(err)
	}
	revision := d.Episode.Revision
	for _, key := range []string{"a1", "a2", "old"} {
		resource := model.Resource{ID: "r-" + key, UserID: "owner", Kind: "image", Status: model.ResourceStatusReady}
		if err = db.Create(&resource).Error; err != nil {
			t.Fatal(err)
		}
		task := model.Task{ID: "t-" + key, UserID: "owner", Status: model.TaskStatusSucceeded, Type: "canvas_image", ResultJSON: `{"images":[{"storageKey":"resource:r-` + key + `"}]}`}
		if err = db.Create(&task).Error; err != nil {
			t.Fatal(err)
		}
		target := key
		if key == "old" {
			target = "a1"
		}
		if err = s.repo.SaveNarrationTask(&model.NarrationTask{ID: key, EpisodeID: id, Revision: revision, TargetID: target, Kind: "image", TaskID: task.ID, RequestKey: key, CreatedAt: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	for _, key := range []string{"a1", "a2"} {
		d, err = s.ApplyNarrationTask("owner", id, "t-"+key, revision)
		if err != nil {
			t.Fatal(err)
		}
		if d.Episode.Revision != revision {
			t.Fatal("task apply obsoleted sibling")
		}
	}
	if d.Assets[0].ResourceID != "r-a1" || d.Assets[1].ResourceID != "r-a2" {
		t.Fatal("parallel selected media lost")
	}
	d, err = s.ReplaceNarrationSRT("owner", id, NarrationSRTRequest{Revision: revision, FileName: "new.srt", SRT: "1\n00:00:00,000 --> 00:00:03,000\n我推开另一扇门。"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.ApplyNarrationTask("owner", id, "t-old", d.Episode.Revision); err == nil {
		t.Fatal("old source result applied")
	}
	refs, err := s.repo.NarrationResourceReferences("owner", []string{"r-a1"})
	if err != nil || len(refs) != 2 {
		t.Fatalf("media not protected: %v %v", refs, err)
	}
}
func TestNarrationRejectsForeignAndWrongKindResources(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	for _, r := range []model.Resource{{ID: "foreign", UserID: "other", Kind: "audio", Status: model.ResourceStatusReady}, {ID: "image", UserID: "owner", Kind: "image", Status: model.ResourceStatusReady}} {
		if err := db.Create(&r).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"foreign", "image"} {
		cut := map[string]any{"audioResourceId": id}
		if _, err := s.PatchNarrationEpisode("owner", d.Episode.ID, NarrationPatch{Revision: 1, Cut: &cut}); err == nil {
			t.Fatal("invalid audio accepted")
		}
	}
}

func TestNarrationPlanAndCharacterImageCompleteInEitherOrder(t *testing.T) {
	for _, first := range []string{"plan", "image"} {
		t.Run(first, func(t *testing.T) {
			s, db := narrationTestService(t)
			d := narrationTestEpisode(t, s)
			assets := []narration.Asset{{ID: "actor", Name: "主角", Kind: "character", Description: "青年"}}
			d, err := s.PatchNarrationEpisode("owner", d.Episode.ID, NarrationPatch{Revision: d.Episode.Revision, Assets: &assets})
			if err != nil {
				t.Fatal(err)
			}
			plan := NarrationState{Shots: []narration.Shot{{ID: "shot", CueIDs: []string{"cue-1"}, AssetIDs: []string{"actor"}, StartMs: 0, EndMs: 2700, Action: "开门"}}}
			resource := model.Resource{ID: "portrait", UserID: "owner", Kind: "image", Status: model.ResourceStatusReady}
			if err := db.Create(&resource).Error; err != nil {
				t.Fatal(err)
			}
			for _, task := range []model.Task{
				{ID: "plan", UserID: "owner", Type: "canvas_text", Status: model.TaskStatusSucceeded, ResultJSON: narrationJSON(map[string]any{"text": narrationJSON(plan)})},
				{ID: "image", UserID: "owner", Type: "canvas_image", Status: model.TaskStatusRunning, InputJSON: narrationJSON(map[string]any{"narrationAssetVersion": d.Assets[0].Version}), ResultJSON: `{"images":[{"storageKey":"resource:portrait"}]}`},
			} {
				if err := db.Create(&task).Error; err != nil {
					t.Fatal(err)
				}
				target := ""
				if task.ID == "image" {
					target = "actor"
				}
				claim := model.NarrationTask{ID: task.ID, RequestKey: task.ID, TaskID: task.ID, Kind: task.ID, TargetID: target, EpisodeID: d.Episode.ID, Revision: d.Episode.Revision}
				if err := s.repo.ClaimNarrationTaskForProject(&claim, "owner", d.Episode.ProjectID, false); err != nil {
					t.Fatal(err)
				}
			}
			if first == "plan" {
				d, err = s.ApplyNarrationTask("owner", d.Episode.ID, "plan", d.Episode.Revision)
				if err != nil {
					t.Fatal(err)
				}
			}
			for _, status := range []model.TaskStatus{model.TaskStatusRunning, model.TaskStatusSucceeded} {
				if err := db.Model(&model.Task{}).Where("id = ?", "image").Update("status", status).Error; err != nil {
					t.Fatal(err)
				}
				duplicate := model.NarrationTask{ID: "duplicate", RequestKey: "duplicate", Kind: "image", TargetID: "actor", EpisodeID: d.Episode.ID, Revision: d.Episode.Revision}
				if err := s.repo.ClaimNarrationTaskForProject(&duplicate, "owner", d.Episode.ProjectID, false); !errors.Is(err, repository.ErrNarrationRevision) {
					t.Fatalf("duplicate claim during %s: %v", status, err)
				}
			}
			d, err = s.ApplyNarrationTask("owner", d.Episode.ID, "image", d.Episode.Revision)
			if err != nil {
				t.Fatal(err)
			}
			if first == "image" {
				d, err = s.ApplyNarrationTask("owner", d.Episode.ID, "plan", d.Episode.Revision)
				if err != nil {
					t.Fatal(err)
				}
			}
			if d.Assets[0].ResourceID != resource.ID || len(d.Shots) != 1 || d.Shots[0].Action != "开门" {
				t.Fatalf("lost concurrent result: %+v", d.NarrationState)
			}
		})
	}
}

func TestNarrationNewPlanRejectsOldMediaWithReusedTargetID(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	assets := []narration.Asset{{ID: "a1", Name: "旧角色", Kind: "character"}}
	shots := []narration.Shot{{ID: "s1", CueIDs: []string{"cue-1"}, AssetIDs: []string{"a1"}, StartMs: 0, EndMs: 2700, Action: "旧动作"}}
	d, err := s.PatchNarrationEpisode("owner", d.Episode.ID, NarrationPatch{Revision: d.Episode.Revision, Assets: &assets, Shots: &shots})
	if err != nil {
		t.Fatal(err)
	}
	id, revision := d.Episode.ID, d.Episode.Revision
	newPlan := NarrationState{Assets: []narration.Asset{{ID: "a1", Name: "新角色", Kind: "character"}}, Shots: []narration.Shot{{ID: "s1", CueIDs: []string{"cue-1"}, AssetIDs: []string{"a1"}, StartMs: 0, EndMs: 2700, Action: "新动作"}}}
	for _, task := range []model.Task{{ID: "new-plan", UserID: "owner", Type: "canvas_text", Status: model.TaskStatusSucceeded, ResultJSON: narrationJSON(map[string]any{"text": narrationJSON(newPlan)})}, {ID: "old-image", UserID: "owner", Type: "canvas_image", Status: model.TaskStatusSucceeded, ResultJSON: `{"images":[{"storageKey":"resource:old-image-resource"}]}`}, {ID: "old-video", UserID: "owner", Type: "canvas_video", Status: model.TaskStatusSucceeded, ResultJSON: `{"videos":[{"storageKey":"resource:old-video-resource"}]}`}} {
		if err = db.Create(&task).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, binding := range []model.NarrationTask{{ID: "plan-binding", EpisodeID: id, Revision: revision, Kind: "plan", TaskID: "new-plan", RequestKey: "new-plan"}, {ID: "image-binding", EpisodeID: id, Revision: revision, Kind: "image", TargetID: "a1", TaskID: "old-image", RequestKey: "old-image"}, {ID: "video-binding", EpisodeID: id, Revision: revision, Kind: "video", TargetID: "s1", TaskID: "old-video", RequestKey: "old-video"}} {
		if err = s.repo.SaveNarrationTask(&binding); err != nil {
			t.Fatal(err)
		}
	}
	d, err = s.ApplyNarrationTask("owner", id, "new-plan", revision)
	if err != nil {
		t.Fatal(err)
	}
	if d.Episode.Revision != revision+1 || d.Assets[0].Name != "旧角色" || d.Shots[0].Action != "新动作" {
		t.Fatalf("new plan did not create revision boundary: %+v", d)
	}
	for _, taskID := range []string{"old-image", "old-video"} {
		if _, err = s.ApplyNarrationTask("owner", id, taskID, d.Episode.Revision); err == nil {
			t.Fatalf("old target task %s attached to replacement plan", taskID)
		}
	}
	var history model.NarrationRevision
	if err = db.Where("episode_id = ? AND revision = ?", id, revision).First(&history).Error; err != nil {
		t.Fatal(err)
	}
	var old NarrationState
	if err = json.Unmarshal([]byte(history.StateJSON), &old); err != nil || old.Assets[0].Name != "旧角色" {
		t.Fatalf("previous plan not snapshotted: %s %v", history.StateJSON, err)
	}
	var binding model.NarrationTask
	if err = db.First(&binding, "id = ?", "plan-binding").Error; err != nil || !binding.Applied {
		t.Fatalf("plan receipt not committed: %v %v", binding, err)
	}
	again, err := s.ApplyNarrationTask("owner", id, "new-plan", revision)
	if err != nil || again.Episode.Revision != revision+1 {
		t.Fatalf("idempotent apply changed revision: %v %v", again, err)
	}
}
