package app

import (
	"strings"
	"testing"
	"yingce/backend/internal/model"
)

func TestNarrationApplyErrorPersistedAndCleared(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	task := model.Task{ID: "bad-plan", UserID: "owner", Status: model.TaskStatusSucceeded, ResultJSON: `{"text":"{\"shots\":[{\"id\":\"s1\",\"cueIds\":[\"missing\"],\"startMs\":0,\"endMs\":9000,\"action\":\"开门\"}]}"}`}
	if err := db.Create(&task).Error; err != nil {
		t.Fatal(err)
	}
	binding := model.NarrationTask{ID: "binding", EpisodeID: d.Episode.ID, Revision: d.Episode.Revision, TaskID: task.ID, Kind: "plan", RequestKey: "plan"}
	if err := db.Create(&binding).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.syncNarrationResults("owner", d.Episode.ProjectID); err == nil {
		t.Fatal("accepted bad reference")
	}
	got, err := s.NarrationEpisode("owner", d.Episode.ID)
	if err != nil || !strings.Contains(got.Tasks[0].ApplyError, "missing") || got.Tasks[0].Applied {
		t.Fatalf("error not persisted: %+v %v", got, err)
	}
	candidates, err := s.repo.NarrationProjectsToSync()
	if err != nil || len(candidates) != 0 {
		t.Fatalf("recorded failure still scheduled: %v %v", candidates, err)
	}
	if err := s.syncNarrationResults("owner", d.Episode.ProjectID); err != nil {
		t.Fatalf("repeated failed writeback: %v", err)
	}
	if err := db.Model(&task).Update("result_json", strings.ReplaceAll(task.ResultJSON, "missing", "cue-1")).Error; err != nil {
		t.Fatal(err)
	}
	got, err = s.ApplyNarrationTask("owner", d.Episode.ID, task.ID, d.Episode.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Tasks[0].Applied || got.Tasks[0].ApplyError != "" || got.Shots[0].EndMs != 2700 {
		t.Fatalf("not repaired: %+v", got)
	}
}
