package app

import (
	"fmt"
	"strings"
	"testing"
	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
	"yingce/backend/internal/production"
)

func TestNarrationExtractedAssetPromptMatchesDrama(t *testing.T) {
	s, _ := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	p, err := s.narrationOwnedProject("owner", d.Episode.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	p.Style = "水彩"
	p.Settings.Assets = production.AssetSettings{Mode: "custom", CharacterRatio: "3:4", CharacterPrompt: "角色模板 {{角色名称}} {{角色设定}} {{项目画风}}", ScenePrompt: "场景模板 {{场景名称}} {{场景设定}}", PropPrompt: "道具模板 {{道具名称}} {{道具设定}}"}
	for _, kind := range []string{"character", "scene", "prop"} {
		t.Run(kind, func(t *testing.T) {
			assets, err := s.mergeNarrationExtractedAssets("owner", p.ID, nil, []narration.Asset{{ID: kind, Kind: kind, Name: "主体", Description: "外观细节", ImagePrompt: "模型额外返回的提示词"}})
			if err != nil || len(assets) != 1 {
				t.Fatalf("merge: %v, %+v", err, assets)
			}
			a := assets[0]
			if a.ImagePrompt != "" {
				t.Fatal("extraction persisted a complete prompt")
			}
			for _, custom := range []string{"", "用户完整提示词"} {
				a.ImagePrompt = custom
				settings := DramaSettings{}
				settings.Assets, settings.StylePrompt = p.Settings.Assets, p.Style
				want := buildDramaCastImagePrompt(settings, dramaBibleMeta{}, model.DramaCast{Kind: kind, Name: a.Name, Appearance: a.Description, ImagePrompt: custom})
				prepared, err := s.prepareNarrationGeneration("owner", p, d.Episode, NarrationState{Assets: []narration.Asset{a}}, NarrationGenerationRequest{Kind: "image", TargetID: a.ID})
				if err != nil {
					t.Fatal(err)
				}
				if prepared.Prompt != want {
					t.Fatalf("prompt differs from drama: got %q, want %q", prepared.Prompt, want)
				}
			}
			merged, err := s.mergeNarrationExtractedAssets("owner", p.ID, []narration.Asset{a}, []narration.Asset{{ID: "again", Kind: kind, Name: a.Name, Description: "新外观", ImagePrompt: "新提示词"}})
			if err != nil || len(merged) != 1 || merged[0].ImagePrompt != a.ImagePrompt || merged[0].Description != a.Description {
				t.Fatalf("re-extraction overwrote existing edits: %v, %+v", err, merged)
			}
		})
	}
}

func TestNarrationExplicitAdoptionReplacesLockedImageOnly(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	d, err := s.MutateNarrationAsset("owner", d.Episode.ProjectID, NarrationAssetRequest{Action: "create", EpisodeID: d.Episode.ID, Asset: narration.Asset{Kind: "character", Name: "主角", Description: "青年"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"first", "second"} {
		if err := db.Create(&model.Resource{ID: id, UserID: "owner", Kind: "image", Status: model.ResourceStatusReady}).Error; err != nil {
			t.Fatal(err)
		}
	}
	a := d.Assets[0]
	a.ResourceID = "first"
	d, err = s.MutateNarrationAsset("owner", d.Episode.ProjectID, NarrationAssetRequest{Action: "adopt", EpisodeID: d.Episode.ID, Asset: a})
	if err != nil {
		t.Fatal(err)
	}
	a = d.Assets[0]
	a.ResourceID, a.Name = "second", "must not replace identity"
	if _, err := s.MutateNarrationAsset("owner", d.Episode.ProjectID, NarrationAssetRequest{Action: "save", EpisodeID: d.Episode.ID, Asset: a}); err == nil {
		t.Fatal("normal save bypassed lock")
	}
	d, err = s.MutateNarrationAsset("owner", d.Episode.ProjectID, NarrationAssetRequest{Action: "adopt", EpisodeID: d.Episode.ID, Asset: a})
	if err != nil {
		t.Fatal(err)
	}
	if got := d.Assets[0]; got.ResourceID != "second" || !got.Locked || got.Name != "主角" || len(got.Versions) != 2 {
		t.Fatalf("invalid adoption: %+v", got)
	}
	if _, err := s.MutateNarrationAsset("owner", d.Episode.ProjectID, NarrationAssetRequest{Action: "adopt", EpisodeID: d.Episode.ID, Asset: a}); err == nil {
		t.Fatal("stale adoption accepted")
	}
	a = d.Assets[0]
	a.ResourceID = "foreign"
	if err := db.Create(&model.Resource{ID: "foreign", UserID: "other", Kind: "image", Status: model.ResourceStatusReady}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.MutateNarrationAsset("owner", d.Episode.ProjectID, NarrationAssetRequest{Action: "adopt", EpisodeID: d.Episode.ID, Asset: a}); err == nil {
		t.Fatal("foreign image accepted")
	}
}

func TestNarrationDeleteLookRestoresEveryReferenceAndKeepsTimeline(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	d, err := s.MutateNarrationAsset("owner", d.Episode.ProjectID, NarrationAssetRequest{Action: "create", EpisodeID: d.Episode.ID, Asset: narration.Asset{Kind: "character", Name: "主角"}})
	if err != nil {
		t.Fatal(err)
	}
	base := d.Assets[0]
	d, err = s.MutateNarrationAsset("owner", d.Episode.ProjectID, NarrationAssetRequest{Action: "create", EpisodeID: d.Episode.ID, Asset: narration.Asset{Kind: "character", ParentID: base.ID, Name: "礼服"}})
	if err != nil {
		t.Fatal(err)
	}
	look := d.Assets[1]
	other, err := s.CreateNarrationEpisode("owner", d.Episode.ProjectID, NarrationSRTRequest{FileName: "第二集.srt", SRT: narrationTestSRT})
	if err != nil {
		t.Fatal(err)
	}
	other, err = s.MutateNarrationAsset("owner", d.Episode.ProjectID, NarrationAssetRequest{Action: "link", EpisodeID: other.Episode.ID, SourceProjectID: d.Episode.ProjectID, SourceAssetID: look.ID})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.Resource{ID: "video", UserID: "owner", Kind: "video", Status: model.ResourceStatusReady}).Error; err != nil {
		t.Fatal(err)
	}
	refs := []string{look.ID, base.ID}
	shots := []narration.Shot{{ID: "s", StartMs: 0, EndMs: 2700, CueIDs: []string{"cue-1"}, AssetIDs: []string{look.ID}, ReferenceAssetIDs: &refs, ResourceID: "video", Action: "走入", Frames: []narration.Frame{{ID: "f", StartMs: 0, EndMs: 2700, CueIDs: []string{"cue-1"}, AssetIDs: []string{look.ID}, Action: "走入"}}}}
	other, err = s.PatchNarrationEpisode("owner", other.Episode.ID, NarrationPatch{Revision: other.Episode.Revision, Shots: &shots})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.MutateNarrationAsset("owner", d.Episode.ProjectID, NarrationAssetRequest{Action: "delete", EpisodeID: d.Episode.ID, Asset: look}); err != nil {
		t.Fatal(err)
	}
	got, err := s.NarrationEpisode("owner", other.Episode.ID)
	if err != nil {
		t.Fatal(err)
	}
	shot := got.Shots[0]
	if len(got.Assets) != 1 || got.Assets[0].ID != base.ID || shot.AssetIDs[0] != base.ID || len(*shot.ReferenceAssetIDs) != 1 || (*shot.ReferenceAssetIDs)[0] != base.ID || shot.Frames[0].AssetIDs[0] != base.ID || !shot.AssetsStale || shot.ResourceID != "video" {
		t.Fatalf("references not restored: %+v", got)
	}
	if got.Episode.SRT != other.Episode.SRT || shot.StartMs != 0 || shot.EndMs != 2700 {
		t.Fatal("deletion changed SRT timeline")
	}
}

func TestNarrationLookLimitAndParentDependency(t *testing.T) {
	s, _ := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	d, err := s.MutateNarrationAsset("owner", d.Episode.ProjectID, NarrationAssetRequest{Action: "create", EpisodeID: d.Episode.ID, Asset: narration.Asset{Kind: "character", Name: "主角"}})
	if err != nil {
		t.Fatal(err)
	}
	base := d.Assets[0]
	for i := 0; i < 6; i++ {
		d, err = s.MutateNarrationAsset("owner", d.Episode.ProjectID, NarrationAssetRequest{Action: "create", EpisodeID: d.Episode.ID, Asset: narration.Asset{Kind: "character", ParentID: base.ID, Name: fmt.Sprint("造型", i), Description: "礼服"}})
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.MutateNarrationAsset("owner", d.Episode.ProjectID, NarrationAssetRequest{Action: "create", EpisodeID: d.Episode.ID, Asset: narration.Asset{Kind: "character", ParentID: base.ID, Name: "第七套"}}); err == nil {
		t.Fatal("too many looks accepted")
	}
	if narrationImageParentReady(d, d.Assets[1].ID) {
		t.Fatal("look can run before base image")
	}
	p, _ := s.narrationOwnedProject("owner", d.Episode.ProjectID)
	if _, err := s.prepareNarrationGeneration("owner", p, d.Episode, d.NarrationState, NarrationGenerationRequest{Kind: "image", TargetID: d.Assets[1].ID}); err == nil || !strings.Contains(err.Error(), "角色本体") {
		t.Fatalf("missing base not rejected: %v", err)
	}
	d.Assets[0].ResourceID = "base-image"
	if !narrationImageParentReady(d, d.Assets[1].ID) {
		t.Fatal("ready base still blocks look")
	}
}

func TestNarrationLinkCharacterIncludesLooksAndIsIdempotent(t *testing.T) {
	s, _ := narrationTestService(t)
	source, target := narrationTestEpisode(t, s), narrationTestEpisode(t, s)
	source, err := s.MutateNarrationAsset("owner", source.Episode.ProjectID, NarrationAssetRequest{Action: "create", EpisodeID: source.Episode.ID, Asset: narration.Asset{Kind: "character", Name: "主角"}})
	if err != nil {
		t.Fatal(err)
	}
	base := source.Assets[0]
	if _, err := s.MutateNarrationAsset("owner", source.Episode.ProjectID, NarrationAssetRequest{Action: "create", EpisodeID: source.Episode.ID, Asset: narration.Asset{Kind: "character", Name: "礼服", ParentID: base.ID}}); err != nil {
		t.Fatal(err)
	}
	req := NarrationAssetRequest{Action: "link", EpisodeID: target.Episode.ID, SourceProjectID: source.Episode.ProjectID, SourceAssetID: base.ID}
	linked, err := s.MutateNarrationAsset("owner", target.Episode.ProjectID, req)
	if err != nil {
		t.Fatal(err)
	}
	if len(linked.Assets) != 2 || linked.Assets[1].ParentID != linked.Assets[0].ID || linked.Assets[0].ID == base.ID {
		t.Fatalf("character looks not copied independently: %+v", linked.Assets)
	}
	again, err := s.MutateNarrationAsset("owner", target.Episode.ProjectID, req)
	if err != nil || again.StateHash != linked.StateHash || again.Episode.Revision != linked.Episode.Revision {
		t.Fatalf("repeated association changed state: %v", err)
	}
}

func TestNarrationImagePromptPreviewMatchesSubmissionWithoutMutation(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	d, err := s.MutateNarrationAsset("owner", d.Episode.ProjectID, NarrationAssetRequest{Action: "create", EpisodeID: d.Episode.ID, Asset: narration.Asset{Kind: "scene", Name: "客厅", Description: "落地窗"}})
	if err != nil {
		t.Fatal(err)
	}
	a := d.Assets[0]
	a.ImageStyle = "二维水彩"
	if err := db.Model(&model.NarrationProject{}).Where("id = ?", d.Episode.ProjectID).Update("settings", narrationJSON(model.NarrationSettings{WorldNotes: "现代都市"})).Error; err != nil {
		t.Fatal(err)
	}
	preview, err := s.PreviewNarrationAssetImagePrompt("owner", d.Episode.ProjectID, NarrationAssetRequest{Asset: a})
	if err != nil {
		t.Fatal(err)
	}
	p, _ := s.narrationOwnedProject("owner", d.Episode.ProjectID)
	if preview["imagePrompt"] != buildNarrationAssetImagePrompt(p, a) || !strings.Contains(preview["imagePrompt"], "二维水彩") {
		t.Fatalf("preview mismatch: %s", preview["imagePrompt"])
	}
	a.ImagePrompt = preview["imagePrompt"]
	if got := buildNarrationAssetImagePrompt(p, a); got != a.ImagePrompt {
		t.Fatal("compiled custom prompt was wrapped again")
	}
	state := d.NarrationState
	state.Assets = []narration.Asset{a}
	prepared, err := s.prepareNarrationGeneration("owner", p, d.Episode, state, NarrationGenerationRequest{Kind: "image", TargetID: a.ID})
	if err != nil {
		t.Fatal(err)
	}
	if prepared.Prompt != preview["imagePrompt"] || strings.Count(prepared.Prompt, "现代都市") != 1 {
		t.Fatalf("actual request differs from preview: %s", prepared.Prompt)
	}
	p.Style = "旧作品风格"
	a.ImagePrompt, a.ImageStyle = "只画一把木椅", ""
	if got := buildNarrationAssetImagePrompt(p, a); strings.Contains(got, "旧作品风格") || strings.Contains(got, "场景概念设定图") || strings.Count(got, "只画一把木椅") != 1 {
		t.Fatal("custom prompt did not stay complete", got)
	}
	if _, err := s.PreviewNarrationAssetImagePrompt("other", d.Episode.ProjectID, NarrationAssetRequest{Asset: a}); err == nil {
		t.Fatal("foreign preview accepted")
	}
	current, _ := s.NarrationEpisode("owner", d.Episode.ID)
	var count int64
	db.Model(&model.Task{}).Count(&count)
	if current.StateHash != d.StateHash || count != 0 {
		t.Fatal("preview changed state or submitted task")
	}
}
