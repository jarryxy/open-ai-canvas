package app

import (
	"context"
	"errors"
	"testing"

	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
	"yingce/backend/internal/repository"
)

func TestNarrationPausedSingleShotGeneration(t *testing.T) {
	for _, kind := range []string{"video", "prompts"} {
		t.Run(kind, func(t *testing.T) {
			s, db := narrationTestService(t)
			d := narrationTestEpisode(t, s)
			p := narrationTestModels(t, s, d.Episode.ProjectID, 1)
			p.Status = "paused"
			if err := s.repo.SaveNarrationProject(p); err != nil {
				t.Fatal(err)
			}
			state := NarrationState{AssetsPrepared: true, Shots: []narration.Shot{{ID: "s1", CueIDs: []string{"cue-1"}, StartMs: 0, EndMs: 2700, Action: "推门", VideoPrompt: "跟拍"}}}
			if err := db.Model(&model.NarrationEpisode{}).Where("id = ?", d.Episode.ID).Update("state_json", narrationJSON(state)).Error; err != nil {
				t.Fatal(err)
			}
			requests := []CreateTaskRequest{}
			narrationTestTaskAdmission(t, s, db, &requests, model.TaskStatusQueued)
			req := NarrationGenerationRequest{Revision: 1, Kind: kind, TargetID: "s1", IdempotencyKey: "manual"}
			if _, err := s.createNarrationTask("owner", d.Episode.ID, req, false); err == nil {
				t.Fatal("automatic admission bypassed pause")
			} else {
				var appErr *AppError
				if !errors.As(err, &appErr) || appErr.Reason != "narration_paused" {
					t.Fatal(err)
				}
			}
			claim := &model.NarrationTask{ID: "automatic", EpisodeID: d.Episode.ID, Revision: 1, Kind: kind, TargetID: "s1", RequestKey: "automatic"}
			if err := s.repo.ClaimNarrationTaskForProject(claim, "owner", p.ID, false); !errors.Is(err, repository.ErrNarrationPaused) {
				t.Fatalf("transaction did not enforce pause: %v", err)
			}
			for range 2 {
				if _, err := s.CreateNarrationTask("owner", d.Episode.ID, req); err != nil {
					t.Fatal(err)
				}
			}
			if err := s.advanceNarrationProjects(context.Background()); err != nil {
				t.Fatal(err)
			}
			current, err := s.narrationOwnedProject("owner", p.ID)
			if err != nil || current.Status != "paused" || len(requests) != 1 {
				t.Fatalf("manual request resumed production or duplicated admission: %+v %d %v", current, len(requests), err)
			}
			jobs, err := s.repo.NarrationJobs(p.ID)
			if err != nil || len(jobs) != 0 {
				t.Fatalf("manual request queued automatic jobs: %+v %v", jobs, err)
			}
		})
	}
}
