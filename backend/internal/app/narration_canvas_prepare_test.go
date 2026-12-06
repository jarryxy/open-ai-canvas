package app

import (
	"testing"
	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
)

func TestNarrationCanvasPreparationDoesNotSubmitAndChecksScope(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	settings := model.NarrationSettings{Models: map[string]model.NarrationModelChoice{"video": {Provider: "system", Model: "video-test", Config: map[string]any{"channelId": "test", "model": "video-test"}}}, Concurrency: 1}
	if err := db.Model(&model.NarrationProject{}).Where("id = ?", d.Episode.ProjectID).Update("settings", narrationJSON(settings)).Error; err != nil {
		t.Fatal(err)
	}
	shots := []narration.Shot{{ID: "s", StartMs: 0, EndMs: d.Episode.DurationMs, CueIDs: []string{"cue-1"}, Action: "推门", ImagePrompt: "门前", VideoPrompt: "推进"}}
	d, err := s.PatchNarrationEpisode("owner", d.Episode.ID, NarrationPatch{Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, Shots: &shots})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.PrepareNarrationCanvasGeneration("other", d.Episode.ID, "video", "s", d.Episode.Revision); err == nil {
		t.Fatal("foreign prepare accepted")
	}
	if _, err = s.PrepareNarrationCanvasGeneration("owner", d.Episode.ID, "video", "s", d.Episode.Revision-1); err == nil {
		t.Fatal("stale prepare accepted")
	}
	if _, err = s.PrepareNarrationCanvasGeneration("owner", d.Episode.ID, "video", "missing", d.Episode.Revision); err == nil {
		t.Fatal("missing target accepted")
	}
	prepared, err := s.PrepareNarrationCanvasGeneration("owner", d.Episode.ID, "video", "s", d.Episode.Revision)
	if err != nil {
		t.Fatal(err)
	}
	result := prepared.(*narrationPreparedGeneration)
	if result.Config["videoGenerateAudio"] != "false" || result.Prompt == "" {
		t.Fatalf("incomplete preparation: %+v", result)
	}
	var count int64
	db.Model(&model.Task{}).Count(&count)
	if count != 0 {
		t.Fatal("prepare submitted a task")
	}
	current, err := s.NarrationEpisode("owner", d.Episode.ID)
	if err != nil || current.Episode.SRT != d.Episode.SRT || current.Shots[0].EndMs != d.Shots[0].EndMs {
		t.Fatal("prepare modified timeline")
	}
}
