package app

import (
	"strings"
	"testing"
	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
)

func TestNarrationStudioRewriteTargetsOnlySelectedSegment(t *testing.T) {
	s, _ := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	p, err := s.narrationOwnedProject("owner", d.Episode.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	state := NarrationState{Shots: []narration.Shot{{ID: "first", Action: "打开门", VideoPrompt: "original-one"}, {ID: "second", Action: "坐下", VideoPrompt: "original-two"}}}
	prepared, err := s.prepareNarrationGeneration("owner", p, d.Episode, state, NarrationGenerationRequest{Kind: "prompts", TargetID: "second"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(prepared.Prompt, "original-one") || !strings.Contains(prepared.Prompt, "original-two") {
		t.Fatal("rewrite includes other segment")
	}
	if !strings.Contains(prepared.Prompt, "打开门") || strings.Contains(prepared.Prompt, `"id":"first"`) {
		t.Fatal("previous action must be read-only context, not another output target")
	}
	if _, err = s.prepareNarrationGeneration("owner", p, d.Episode, state, NarrationGenerationRequest{Kind: "prompts", TargetID: "missing"}); err == nil {
		t.Fatal("unknown target accepted")
	}
}

func TestNarrationStudioPreparationAndTakeRestore(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	settings := model.NarrationSettings{Models: map[string]model.NarrationModelChoice{"video": {Provider: "system", Model: "video-test", Config: map[string]any{"channelId": "test", "model": "video-test"}}}, Concurrency: 1}
	if err := db.Model(&model.NarrationProject{}).Where("id = ?", d.Episode.ProjectID).Update("settings", narrationJSON(settings)).Error; err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"studio-v1", "studio-v2"} {
		if err := db.Create(&model.Resource{ID: id, UserID: "owner", Kind: "video", Status: model.ResourceStatusReady, DurationMs: d.Episode.DurationMs + 1000}).Error; err != nil {
			t.Fatal(err)
		}
	}
	shots := []narration.Shot{{ID: "s", StartMs: 0, EndMs: d.Episode.DurationMs, CueIDs: []string{"cue-1"}, Action: "推门", ImagePrompt: "门前", VideoPrompt: "推进", ResourceID: "studio-v1"}}
	d, err := s.PatchNarrationEpisode("owner", d.Episode.ID, NarrationPatch{Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, Shots: &shots})
	if err != nil {
		t.Fatal(err)
	}
	req := NarrationGenerationRequest{Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, Kind: "video", TargetID: "s"}
	if _, err = s.PrepareNarrationStudio("other", d.Episode.ID, req); err == nil {
		t.Fatal("foreign preparation accepted")
	}
	prepared, err := s.PrepareNarrationStudio("owner", d.Episode.ID, req)
	if err != nil || prepared.Prompt == "" || prepared.Config["videoGenerateAudio"] != "false" {
		t.Fatalf("prepare: %+v %v", prepared, err)
	}
	if prepared.Header == "" || prepared.Prompt != prepared.Header+"\n\n"+shots[0].VideoPrompt {
		t.Fatal("preview header and editable body do not form submitted prompt")
	}
	p, _ := s.narrationOwnedProject("owner", d.Episode.ProjectID)
	state := narrationState(d.Episode)
	validationReq := NarrationGenerationRequest{Kind: "video", TargetID: "s", Provider: "system", Model: "video-test", Config: map[string]any{"channelId": "test", "model": "video-test"}, Preview: true}
	for _, body := range []string{"", "参考图99"} {
		state.Shots[0].VideoPrompt = body
		validationReq.Preview = true
		if _, err := s.prepareNarrationGeneration("owner", p, d.Episode, state, validationReq); err != nil {
			t.Fatalf("preview should allow correcting body: %v", err)
		}
		validationReq.Preview = false
		if _, err := s.prepareNarrationGeneration("owner", p, d.Episode, state, validationReq); err == nil {
			t.Fatal("submission accepted invalid prompt")
		}
	}
	req.ExpectedStateHash = "stale"
	if _, err = s.PrepareNarrationStudio("owner", d.Episode.ID, req); err == nil {
		t.Fatal("stale state accepted")
	}
	shots[0].ResourceID = "studio-v2"
	d, err = s.PatchNarrationEpisode("owner", d.Episode.ID, NarrationPatch{Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, Shots: &shots})
	if err != nil {
		t.Fatal(err)
	}
	if len(d.VideoTakes["s"]) != 2 {
		t.Fatalf("lost history: %+v", d.VideoTakes)
	}
	if d.VideoTakes["s"][1].Source != "uploaded" || d.VideoTakes["s"][1].ContentDurationMs != d.Episode.DurationMs {
		t.Fatal("take lost source or default cut duration")
	}
	restore := NarrationRestoreTakeRequest{Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, TargetID: "s", TakeID: d.VideoTakes["s"][0].ID}
	if _, err = s.RestoreNarrationVideoTake("other", d.Episode.ID, restore); err == nil {
		t.Fatal("foreign restore accepted")
	}
	d, err = s.RestoreNarrationVideoTake("owner", d.Episode.ID, restore)
	if err != nil || d.Shots[0].ResourceID != "studio-v1" || len(d.VideoTakes["s"]) != 2 {
		t.Fatalf("restore: %+v %v", d, err)
	}
	var count int64
	db.Model(&model.Task{}).Count(&count)
	if count != 0 {
		t.Fatal("prepare/restore created a task")
	}
	refs, err := s.repo.NarrationResourceReferences("owner", []string{"studio-v2"})
	if err != nil || len(refs) == 0 {
		t.Fatal("history resource is not protected")
	}
}
