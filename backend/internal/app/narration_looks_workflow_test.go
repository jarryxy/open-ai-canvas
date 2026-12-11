package app

import (
	"strings"
	"testing"
	"time"
	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
)

func TestNarrationAutomaticLooksExtractionPlanAndImage(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	apply := func(id, kind string, result NarrationState) {
		t.Helper()
		task := model.Task{ID: id, UserID: "owner", Type: "canvas_text", Status: model.TaskStatusSucceeded, ResultJSON: narrationJSON(map[string]any{"text": narrationJSON(result)})}
		if err := db.Create(&task).Error; err != nil {
			t.Fatal(err)
		}
		if err := s.repo.SaveNarrationTask(&model.NarrationTask{ID: id, EpisodeID: d.Episode.ID, Revision: d.Episode.Revision, Kind: kind, TaskID: id, RequestKey: id, CreatedAt: time.Now()}); err != nil {
			t.Fatal(err)
		}
		var err error
		d, err = s.ApplyNarrationTask("owner", d.Episode.ID, id, d.Episode.Revision)
		if err != nil {
			t.Fatal(err)
		}
	}
	apply("extract", "assets", NarrationState{Assets: []narration.Asset{
		{ID: "wedding", Kind: "character", ParentID: "base", Name: "婚服", Description: "红色婚服"},
		{ID: "base", Kind: "character", Name: "林舟", Aliases: []string{"小林"}, Description: "青衣青年"},
	}})
	if len(d.Assets) != 2 || d.Assets[1].ParentID != "base" || d.Assets[1].LookName != "婚服" {
		t.Fatalf("looks not persisted: %+v", d.Assets)
	}
	p, err := s.narrationOwnedProject("owner", d.Episode.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := s.prepareNarrationGeneration("owner", p, d.Episode, d.NarrationState, NarrationGenerationRequest{Kind: "plan"})
	if err != nil || !strings.Contains(prepared.Prompt, "parentId") || !strings.Contains(prepared.Prompt, "wedding") {
		t.Fatalf("plan missing look contract: %v", err)
	}
	apply("plan", "plan", NarrationState{Assets: []narration.Asset{
		{ID: "base", Kind: "character", Name: "模型不应改名", Description: "不应覆盖"},
		{ID: "model-wedding", Kind: "character", ParentID: "base", Name: "婚服", Description: "不应覆盖已确认造型"},
		{ID: "battle", Kind: "character", ParentID: "base", Name: "战损", Description: "破损盔甲"},
	}, Shots: []narration.Shot{
		{ID: "s1", StartMs: 0, EndMs: 1200, CueIDs: []string{"cue-1"}, AssetIDs: []string{"base", "model-wedding"}, Action: "进门", VideoPrompt: "误写的正文",
			Frames: []narration.Frame{{ID: "f1", StartMs: 0, EndMs: 1200, CueIDs: []string{"cue-1"}, AssetIDs: []string{"model-wedding"}, Action: "进门", VideoPrompt: "误写的镜头正文"}}},
		{ID: "s2", StartMs: 1200, EndMs: 2700, CueIDs: []string{"cue-1"}, AssetIDs: []string{"base", "battle"}, Action: "回忆战场"},
	}})
	if len(d.Assets) != 3 || d.Assets[0].Name != "林舟" || len(d.Shots[0].AssetIDs) != 1 || d.Shots[0].AssetIDs[0] != "wedding" || d.Shots[1].AssetIDs[0] != "battle" {
		t.Fatalf("wrong look adoption: %+v", d.NarrationState)
	}
	if d.Shots[0].VideoPrompt != "" || len(d.Shots[0].Frames) != 1 || d.Shots[0].Frames[0].VideoPrompt != "" {
		t.Fatal("planning filled the segment or frame body before the writing step")
	}
	if d.Episode.SRT != narrationTestSRT || d.Shots[1].EndMs != 2700 {
		t.Fatal("changed SRT timing")
	}
	if _, err := s.prepareNarrationGeneration("owner", p, d.Episode, d.NarrationState, NarrationGenerationRequest{Kind: "image", TargetID: "battle"}); err == nil {
		t.Fatal("look generated without base")
	}
	resource := model.Resource{ID: "base-image", UserID: "owner", Kind: "image", Status: model.ResourceStatusReady, Width: 2048, Height: 1152}
	if err := db.Create(&resource).Error; err != nil {
		t.Fatal(err)
	}
	base := d.Assets[0]
	base.ResourceID = resource.ID
	d, err = s.MutateNarrationAsset("owner", p.ID, NarrationAssetRequest{Action: "adopt", EpisodeID: d.Episode.ID, Asset: base})
	if err != nil {
		t.Fatal(err)
	}
	prepared, err = s.prepareNarrationGeneration("owner", p, d.Episode, d.NarrationState, NarrationGenerationRequest{Kind: "image", TargetID: "battle"})
	if err != nil {
		t.Fatal(err)
	}
	if len(prepared.References) != 1 || !strings.Contains(narrationJSON(prepared.References), "base-image") || !strings.Contains(prepared.Prompt, "林舟") || !strings.Contains(prepared.Prompt, "破损盔甲") {
		t.Fatalf("identity reference missing: %+v", prepared)
	}
	preview, err := s.PreviewNarrationAssetImagePrompt("owner", p.ID, NarrationAssetRequest{Asset: d.Assets[2]})
	if err != nil || preview["imagePrompt"] != prepared.Prompt {
		t.Fatalf("preview/submission mismatch: %v", err)
	}
	lookImage := model.Resource{ID: "battle-image", UserID: "owner", Kind: "image", MimeType: "image/png", Status: model.ResourceStatusReady, Width: 2048, Height: 1152}
	if err := db.Create(&lookImage).Error; err != nil {
		t.Fatal(err)
	}
	look := d.Assets[2]
	look.ResourceID = lookImage.ID
	d, err = s.MutateNarrationAsset("owner", p.ID, NarrationAssetRequest{Action: "adopt", EpisodeID: d.Episode.ID, Asset: look})
	if err != nil {
		t.Fatal(err)
	}
	d.Shots[1].VideoPrompt = "人物抬头"
	prepared, err = s.prepareNarrationGeneration("owner", p, d.Episode, d.NarrationState, NarrationGenerationRequest{Kind: "video", TargetID: "s2", Provider: "system", Model: "video-test", Config: map[string]any{"channelId": "test", "model": "video-test"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(prepared.References) != 1 || !strings.Contains(narrationJSON(prepared.References), "battle-image") || strings.Contains(narrationJSON(prepared.References), "base-image") {
		t.Fatalf("video did not select the look: %+v", prepared.References)
	}
}

func TestNarrationInvalidPlanLookDoesNotPersist(t *testing.T) {
	for _, parent := range []string{"missing", "scene"} {
		t.Run(parent, func(t *testing.T) {
			s, db := narrationTestService(t)
			d := narrationTestEpisode(t, s)
			assets := []narration.Asset{{ID: "scene", Kind: "scene", Name: "房间"}}
			var err error
			d, err = s.PatchNarrationEpisode("owner", d.Episode.ID, NarrationPatch{Revision: d.Episode.Revision, Assets: &assets})
			if err != nil {
				t.Fatal(err)
			}
			result := NarrationState{Assets: []narration.Asset{{ID: "bad-look", Kind: "character", ParentID: parent, Name: "礼服", Description: "红衣"}}, Shots: []narration.Shot{{ID: "s", StartMs: 0, EndMs: 2700, CueIDs: []string{"cue-1"}, AssetIDs: []string{"bad-look"}, Action: "走进房间"}}}
			task := model.Task{ID: "bad-plan", UserID: "owner", Type: "canvas_text", Status: model.TaskStatusSucceeded, ResultJSON: narrationJSON(map[string]any{"text": narrationJSON(result)})}
			if err := db.Create(&task).Error; err != nil {
				t.Fatal(err)
			}
			if err := s.repo.SaveNarrationTask(&model.NarrationTask{ID: task.ID, EpisodeID: d.Episode.ID, Revision: d.Episode.Revision, Kind: "plan", TaskID: task.ID, RequestKey: task.ID}); err != nil {
				t.Fatal(err)
			}
			if _, err := s.ApplyNarrationTask("owner", d.Episode.ID, task.ID, d.Episode.Revision); err == nil {
				t.Fatal("invalid look accepted")
			}
			current, err := s.NarrationEpisode("owner", d.Episode.ID)
			if err != nil || current.StateHash != d.StateHash || current.Episode.Revision != d.Episode.Revision {
				t.Fatalf("invalid result partially persisted: %v", err)
			}
		})
	}
}
