package app

import (
	"reflect"
	"testing"
	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
)

func TestNarrationEpisodeInsertionOrderAndOwnership(t *testing.T) {
	s, _ := narrationTestService(t)
	first := narrationTestEpisode(t, s)
	project := first.Episode.ProjectID
	create := func(title, anchor, position string) *NarrationDetail {
		t.Helper()
		d, err := s.CreateNarrationEpisode("owner", project, NarrationSRTRequest{Title: title, FileName: "test.srt", SRT: narrationTestSRT, AnchorEpisodeID: anchor, Position: position})
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	last := create("last", "", "")
	before := create("before", first.Episode.ID, "before")
	after := create("after", first.Episode.ID, "after")
	rows, err := s.repo.NarrationEpisodes("owner", project)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{before.Episode.ID, first.Episode.ID, after.Episode.ID, last.Episode.ID}
	if len(rows) != len(want) {
		t.Fatalf("wrong count: %d", len(rows))
	}
	for i, row := range rows {
		if row.ID != want[i] || row.SortOrder != i+1 {
			t.Fatalf("wrong order: %+v", rows)
		}
	}
	foreign := narrationTestEpisode(t, s)
	for _, req := range []NarrationSRTRequest{
		{AnchorEpisodeID: foreign.Episode.ID, Position: "before"},
		{AnchorEpisodeID: first.Episode.ID, Position: "invalid"},
		{Position: "after"},
	} {
		req.FileName, req.SRT = "test.srt", narrationTestSRT
		if _, err := s.CreateNarrationEpisode("owner", project, req); err == nil {
			t.Fatal("invalid insertion accepted")
		}
	}
	if _, err := s.CreateNarrationEpisode("other", project, NarrationSRTRequest{FileName: "test.srt", SRT: narrationTestSRT}); err == nil {
		t.Fatal("foreign write accepted")
	}
}

func TestNarrationPromptRewritePreservesShotAndRejectsInvalidResult(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	assets := []narration.Asset{{ID: "a1", Name: "角色", Kind: "character"}}
	shots := []narration.Shot{{ID: "s1", CueIDs: []string{"cue-1"}, AssetIDs: []string{"a1"}, StartMs: 0, EndMs: 2700, Action: "开门", ImagePrompt: "门前", VideoPrompt: "原提示词"}}
	d, err := s.PatchNarrationEpisode("owner", d.Episode.ID, NarrationPatch{Revision: d.Episode.Revision, Assets: &assets, Shots: &shots})
	if err != nil {
		t.Fatal(err)
	}
	for i, output := range []string{`{"shots":[{"id":"other","videoPrompt":"新提示词"}]}`, `{"shots":[{"id":"s1","videoPrompt":"新提示词","action":"不应写入","startMs":999}]}`} {
		id := []string{"bad-prompts", "good-prompts"}[i]
		task := model.Task{ID: id, UserID: "owner", Type: "canvas_text", Status: model.TaskStatusSucceeded, ResultJSON: narrationJSON(map[string]any{"text": output})}
		if err := db.Create(&task).Error; err != nil {
			t.Fatal(err)
		}
		if err := s.repo.SaveNarrationTask(&model.NarrationTask{ID: id, EpisodeID: d.Episode.ID, Revision: d.Episode.Revision, Kind: "prompts", TaskID: id, RequestKey: id}); err != nil {
			t.Fatal(err)
		}
		got, err := s.ApplyNarrationTask("owner", d.Episode.ID, id, d.Episode.Revision)
		if i == 0 {
			if err == nil {
				t.Fatal("unknown shot accepted")
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		expected := d.Shots[0]
		expected.VideoPrompt = "新提示词"
		if !reflect.DeepEqual(narration.WithoutReview(got.Shots[0]), narration.WithoutReview(expected)) || got.Shots[0].PromptSource != "ai" || !reflect.DeepEqual(got.Assets, d.Assets) || got.Episode.Revision != d.Episode.Revision+1 {
			t.Fatalf("unexpected rewrite: %+v", got)
		}
	}
}
