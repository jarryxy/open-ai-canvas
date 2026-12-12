package app

import (
	"context"
	"fmt"
	"testing"
	"time"

	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
)

func TestNarrationAutoApplyManualResultsWhileIdleOrPaused(t *testing.T) {
	for _, status := range []string{"idle", "paused"} {
		t.Run(status, func(t *testing.T) {
			s, db := narrationTestService(t)
			d := narrationTestEpisode(t, s)
			if err := db.Model(&model.NarrationProject{}).Where("id = ?", d.Episode.ProjectID).Update("status", status).Error; err != nil {
				t.Fatal(err)
			}
			state := NarrationState{AssetsPrepared: true, Assets: []narration.Asset{{ID: "asset", Kind: "scene", Name: "场景"}}}
			if err := db.Model(&model.NarrationEpisode{}).Where("id = ?", d.Episode.ID).Update("state_json", narrationJSON(state)).Error; err != nil {
				t.Fatal(err)
			}
			for index, taskID := range []string{"old", "new"} {
				resource := model.Resource{ID: taskID, UserID: "owner", Kind: "image", Status: model.ResourceStatusReady, Width: 2048, Height: 1152}
				if err := db.Create(&resource).Error; err != nil {
					t.Fatal(err)
				}
				task := model.Task{ID: taskID, UserID: "owner", Type: "canvas_image", Status: model.TaskStatusSucceeded, ResultJSON: `{"images":[{"storageKey":"resource:` + taskID + `"}]}`}
				if taskID == "new" {
					task.Status = model.TaskStatusRunning
				}
				if err := db.Create(&task).Error; err != nil {
					t.Fatal(err)
				}
				if err := s.repo.SaveNarrationTask(&model.NarrationTask{ID: taskID, EpisodeID: d.Episode.ID, Revision: d.Episode.Revision, Kind: "image", TargetID: "asset", TaskID: taskID, RequestKey: taskID, CreatedAt: time.Now().Add(time.Duration(index) * time.Second)}); err != nil {
					t.Fatal(err)
				}
			}
			if err := s.advanceNarrationProjects(context.Background()); err != nil {
				t.Fatal(err)
			}
			waiting, _ := s.NarrationEpisode("owner", d.Episode.ID)
			if waiting.Assets[0].ResourceID != "" {
				t.Fatal("old success adopted while newer generation was running")
			}
			if err := db.Model(&model.Task{}).Where("id = ?", "new").Update("status", model.TaskStatusSucceeded).Error; err != nil {
				t.Fatal(err)
			}
			for range 2 {
				if err := s.advanceNarrationProjects(context.Background()); err != nil {
					t.Fatal(err)
				}
			}
			got, err := s.NarrationEpisode("owner", d.Episode.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got.Assets[0].ResourceID != "new" || !got.Tasks[0].Applied || got.Tasks[1].Applied {
				t.Fatalf("latest result was not adopted exclusively: %+v", got)
			}
			if got.Episode.Revision != d.Episode.Revision {
				t.Fatal("image adoption changed input revision")
			}
			projects, err := s.repo.NarrationProjectsToSync()
			if err != nil || len(projects) != 0 {
				t.Fatalf("historical result kept project polling: %v %v", projects, err)
			}
			if _, err := s.applyNarrationTask("owner", d.Episode.ID, "old", d.Episode.Revision, true); err == nil {
				t.Fatal("stale task overwrote new result")
			}
			got, _ = s.NarrationEpisode("owner", d.Episode.ID)
			if got.Assets[0].ResourceID != "new" {
				t.Fatal("stale write was not rolled back")
			}
		})
	}
}

func TestNarrationQueueHistoryCursorAndScope(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	created := time.Now()
	var bindings []model.NarrationTask
	for i := 0; i < 123; i++ {
		id := fmt.Sprintf("row-%03d", i)
		bindings = append(bindings, model.NarrationTask{ID: id, RequestKey: id, EpisodeID: d.Episode.ID, Revision: d.Episode.Revision, Kind: "image", TargetID: "asset", CreatedAt: created})
	}
	if err := db.Create(&bindings).Error; err != nil {
		t.Fatal(err)
	}
	current, err := s.repo.NarrationQueueBindings("owner", d.Episode.ProjectID, false, "")
	if err != nil || len(current) != 1 || current[0].ID != "row-122" {
		t.Fatalf("current rows: %v %v", len(current), err)
	}
	first, err := s.repo.NarrationQueueBindings("owner", d.Episode.ProjectID, true, "")
	if err != nil || len(first) != 121 || first[0].ID != "row-121" {
		t.Fatalf("history rows: %v %v", len(first), err)
	}
	second, err := s.repo.NarrationQueueBindings("owner", d.Episode.ProjectID, true, first[119].ID)
	if err != nil || len(second) != 2 || second[0].ID != "row-001" {
		t.Fatalf("history cursor: %v %v", len(second), err)
	}
	if _, err := s.NarrationQueuePage("other", d.Episode.ProjectID, false, ""); err == nil {
		t.Fatal("foreign queue visible")
	}
}

func TestNarrationAutoApplyTextWithoutStartingProduction(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	task := model.Task{ID: "assets", UserID: "owner", Type: "canvas_text", Status: model.TaskStatusSucceeded, ResultJSON: `{"text":"{\"assets\":[]}"}`}
	if err := db.Create(&task).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.repo.SaveNarrationTask(&model.NarrationTask{ID: "assets", EpisodeID: d.Episode.ID, Revision: d.Episode.Revision, Kind: "assets", TaskID: task.ID, RequestKey: "assets", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if err := s.advanceNarrationProjects(context.Background()); err != nil {
		t.Fatal(err)
	}
	got, err := s.NarrationEpisode("owner", d.Episode.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !got.AssetsPrepared || !got.Tasks[0].Applied || got.Episode.Revision != d.Episode.Revision+1 {
		t.Fatalf("text not adopted: %+v", got)
	}
	jobs, err := s.repo.NarrationJobs(d.Episode.ProjectID)
	if err != nil || len(jobs) != 0 {
		t.Fatal("adoption dispatched unauthorized work")
	}
}

func TestNarrationAutoApplyRejectsWrongImageRatio(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	state := NarrationState{AssetsPrepared: true, Assets: []narration.Asset{{ID: "asset", Kind: "scene", Name: "场景"}}}
	if err := db.Model(&model.NarrationEpisode{}).Where("id = ?", d.Episode.ID).Update("state_json", narrationJSON(state)).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.Resource{ID: "square", UserID: "owner", Kind: "image", Status: model.ResourceStatusReady, Width: 1024, Height: 1024}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.Task{ID: "image", UserID: "owner", Type: "canvas_image", Status: model.TaskStatusSucceeded, ResultJSON: `{"images":[{"resourceId":"square"}]}`}).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.repo.SaveNarrationTask(&model.NarrationTask{ID: "image", EpisodeID: d.Episode.ID, Revision: d.Episode.Revision, Kind: "image", TargetID: "asset", TaskID: "image", RequestKey: "image", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if err := s.syncNarrationResults("owner", d.Episode.ProjectID); err == nil {
		t.Fatal("wrong image ratio accepted")
	}
	got, _ := s.NarrationEpisode("owner", d.Episode.ID)
	if got.Tasks[0].Applied || got.Assets[0].ResourceID != "" {
		t.Fatal("invalid result changed selected image")
	}
}
