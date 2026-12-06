package app

import (
	"testing"
	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
)

func TestNarrationProjectAssetLifecycle(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	project := d.Episode.ProjectID
	created, err := s.MutateNarrationAsset("owner", project, NarrationAssetRequest{Action: "create", EpisodeID: d.Episode.ID, Asset: narration.Asset{Kind: "character", Name: "林舟", Description: "青年", Aliases: []string{"小林"}}})
	if err != nil {
		t.Fatal(err)
	}
	a := created.Assets[0]
	for _, id := range []string{"portrait-one", "portrait-two", "shot-video"} {
		kind := "image"
		if id == "shot-video" {
			kind = "video"
		}
		if err := db.Create(&model.Resource{ID: id, UserID: "owner", Kind: kind, Status: model.ResourceStatusReady}).Error; err != nil {
			t.Fatal(err)
		}
	}
	second, err := s.CreateNarrationEpisode("owner", project, NarrationSRTRequest{FileName: "第二集.srt", SRT: narrationTestSRT})
	if err != nil {
		t.Fatal(err)
	}
	linked, err := s.MutateNarrationAsset("owner", project, NarrationAssetRequest{Action: "link", EpisodeID: second.Episode.ID, SourceProjectID: project, SourceAssetID: a.ID})
	if err != nil {
		t.Fatal(err)
	}
	selectedRefs := []string{a.ID}
	shots := []narration.Shot{{ID: "shot", StartMs: 0, EndMs: 2700, CueIDs: []string{"cue-1"}, ReferenceAssetIDs: &selectedRefs, Action: "推门", VideoPrompt: "推门", ResourceID: "shot-video"}}
	if _, err = s.PatchNarrationEpisode("owner", linked.Episode.ID, NarrationPatch{Revision: linked.Episode.Revision, Shots: &shots}); err != nil {
		t.Fatal(err)
	}
	a.ResourceID = "portrait-one"
	saved, err := s.MutateNarrationAsset("owner", project, NarrationAssetRequest{Action: "save", EpisodeID: d.Episode.ID, Asset: a})
	if err != nil {
		t.Fatal(err)
	}
	a = saved.Assets[0]
	if !a.Locked || len(a.Versions) != 1 {
		t.Fatalf("upload did not lock/version: %+v", a)
	}
	second, err = s.NarrationEpisode("owner", second.Episode.ID)
	if err != nil {
		t.Fatal(err)
	}
	if second.Assets[0].ResourceID != "portrait-one" || !second.Shots[0].AssetsStale || second.Shots[0].ResourceID != "shot-video" {
		t.Fatalf("shared reference not updated safely: %+v", second)
	}
	forged := a
	forged.Locked = false
	forged.ResourceID = "portrait-two"
	if _, err = s.MutateNarrationAsset("owner", project, NarrationAssetRequest{Action: "save", EpisodeID: d.Episode.ID, Asset: forged}); err == nil {
		t.Fatal("combined unlock/replace bypassed lock")
	}
	a.Locked = false
	saved, err = s.MutateNarrationAsset("owner", project, NarrationAssetRequest{Action: "save", EpisodeID: d.Episode.ID, Asset: a})
	if err != nil {
		t.Fatal(err)
	}
	a = saved.Assets[0]
	old := a
	a.ResourceID = "portrait-two"
	saved, err = s.MutateNarrationAsset("owner", project, NarrationAssetRequest{Action: "save", EpisodeID: d.Episode.ID, Asset: a})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.MutateNarrationAsset("owner", project, NarrationAssetRequest{Action: "save", EpisodeID: d.Episode.ID, Asset: old}); err == nil {
		t.Fatal("stale edit accepted")
	}
	a = saved.Assets[0]
	a.Locked = false
	saved, err = s.MutateNarrationAsset("owner", project, NarrationAssetRequest{Action: "save", EpisodeID: d.Episode.ID, Asset: a})
	if err != nil {
		t.Fatal(err)
	}
	a = saved.Assets[0]
	restored, err := s.MutateNarrationAsset("owner", project, NarrationAssetRequest{Action: "restore", EpisodeID: d.Episode.ID, Asset: a, VersionID: a.Versions[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	if restored.Assets[0].ResourceID != "portrait-one" || !restored.Assets[0].Locked {
		t.Fatal("restore failed")
	}
	if _, err = s.MutateNarrationAsset("owner", project, NarrationAssetRequest{Action: "delete", EpisodeID: d.Episode.ID, Asset: restored.Assets[0]}); err == nil {
		t.Fatal("referenced asset deleted")
	}
	if _, err = s.NarrationAssets("other", project); err == nil {
		t.Fatal("foreign catalogue read")
	}
	merged, err := s.mergeNarrationExtractedAssets("owner", project, restored.Assets, []narration.Asset{{ID: "new", Kind: "character", Name: "小林", Description: "should not replace"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(merged) != 1 || merged[0].Description != "青年" || merged[0].ResourceID != "portrait-one" {
		t.Fatal("re-extraction overwrote confirmed asset")
	}
	result, err := s.GenerateNarrationAssets("owner", project, NarrationAssetBatch{IDs: []string{a.ID}, Mode: "regenerate"})
	if err != nil || result.Skipped != 1 {
		t.Fatalf("locked batch: %+v %v", result, err)
	}
	refs, err := s.repo.NarrationResourceReferences("owner", []string{"portrait-two"})
	if err != nil || len(refs) == 0 {
		t.Fatal("historical image unprotected", err)
	}
}

func TestNarrationAssetCrossProjectLooks(t *testing.T) {
	s, _ := narrationTestService(t)
	source := narrationTestEpisode(t, s)
	target := narrationTestEpisode(t, s)
	base, err := s.MutateNarrationAsset("owner", source.Episode.ProjectID, NarrationAssetRequest{Action: "create", EpisodeID: source.Episode.ID, Asset: narration.Asset{Kind: "character", Name: "角色"}})
	if err != nil {
		t.Fatal(err)
	}
	look, err := s.MutateNarrationAsset("owner", source.Episode.ProjectID, NarrationAssetRequest{Action: "create", EpisodeID: source.Episode.ID, Asset: narration.Asset{Kind: "character", Name: "礼服", ParentID: base.Assets[0].ID}})
	if err != nil {
		t.Fatal(err)
	}
	imported, err := s.MutateNarrationAsset("owner", target.Episode.ProjectID, NarrationAssetRequest{Action: "link", EpisodeID: target.Episode.ID, SourceProjectID: source.Episode.ProjectID, SourceAssetID: look.Assets[1].ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(imported.Assets) != 2 || imported.Assets[1].ParentID != imported.Assets[0].ID || imported.Assets[0].ID == base.Assets[0].ID {
		t.Fatalf("invalid independent hierarchy: %+v", imported.Assets)
	}
	again, err := s.MutateNarrationAsset("owner", target.Episode.ProjectID, NarrationAssetRequest{Action: "link", EpisodeID: target.Episode.ID, SourceProjectID: source.Episode.ProjectID, SourceAssetID: look.Assets[1].ID})
	if err != nil || len(again.Assets) != 2 {
		t.Fatalf("duplicate import: %+v %v", again, err)
	}
}

func TestNarrationAssetMergeMovesReferencesAndKeepsHistory(t *testing.T) {
	s, _ := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	p := d.Episode.ProjectID
	first, err := s.MutateNarrationAsset("owner", p, NarrationAssetRequest{Action: "create", EpisodeID: d.Episode.ID, Asset: narration.Asset{Kind: "character", Name: "主角"}})
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.MutateNarrationAsset("owner", p, NarrationAssetRequest{Action: "create", EpisodeID: d.Episode.ID, Asset: narration.Asset{Kind: "character", Name: "小林"}})
	if err != nil {
		t.Fatal(err)
	}
	source, target := second.Assets[1], first.Assets[0]
	refs := []string{source.ID, target.ID}
	shots := []narration.Shot{{ID: "shot", StartMs: 0, EndMs: 2700, CueIDs: []string{"cue-1"}, AssetIDs: []string{source.ID, target.ID}, ReferenceAssetIDs: &refs, Action: "推门"}}
	if _, err = s.PatchNarrationEpisode("owner", d.Episode.ID, NarrationPatch{Revision: second.Episode.Revision, Shots: &shots}); err != nil {
		t.Fatal(err)
	}
	merged, err := s.MutateNarrationAsset("owner", p, NarrationAssetRequest{Action: "merge", EpisodeID: d.Episode.ID, Asset: source, TargetAssetID: target.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(merged.Assets) != 1 || len(merged.Shots[0].AssetIDs) != 1 || merged.Shots[0].AssetIDs[0] != target.ID || len(merged.Assets[0].Aliases) != 1 || merged.Assets[0].Aliases[0] != "小林" {
		t.Fatalf("merge failed: %+v", merged)
	}
	if merged.Shots[0].ReferenceAssetIDs == nil || len(*merged.Shots[0].ReferenceAssetIDs) != 1 || (*merged.Shots[0].ReferenceAssetIDs)[0] != target.ID {
		t.Fatal("merge lost explicit references")
	}
	catalogue, err := s.NarrationAssets("owner", p)
	if err != nil || len(catalogue) != 1 {
		t.Fatalf("catalogue not merged: %+v %v", catalogue, err)
	}
}

func TestNarrationLegacyAssetsWithSameIDsStayIndependent(t *testing.T) {
	s, db := narrationTestService(t)
	first := narrationTestEpisode(t, s)
	second, err := s.CreateNarrationEpisode("owner", first.Episode.ProjectID, NarrationSRTRequest{FileName: "second.srt", SRT: narrationTestSRT})
	if err != nil {
		t.Fatal(err)
	}
	for i, e := range []*model.NarrationEpisode{first.Episode, second.Episode} {
		state := NarrationState{NeedsReview: true, Assets: []narration.Asset{{ID: "a1", Kind: "character", Name: []string{"甲", "乙"}[i]}}, Shots: []narration.Shot{}}
		if err := db.Model(e).UpdateColumn("state_json", narrationJSON(state)).Error; err != nil {
			t.Fatal(err)
		}
	}
	assets, err := s.NarrationAssets("owner", first.Episode.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	if len(assets) != 2 || assets[0].ID == assets[1].ID || assets[0].Name == assets[1].Name {
		t.Fatalf("legacy identities lost: %+v", assets)
	}
	for _, id := range []string{first.Episode.ID, second.Episode.ID} {
		e, err := s.repo.NarrationEpisode("owner", id)
		if err != nil || !narrationState(e).NeedsReview {
			t.Fatal("migration cleared SRT review", err)
		}
	}
	again, err := s.NarrationAssets("owner", first.Episode.ProjectID)
	if err != nil || len(again) != 2 {
		t.Fatalf("migration not idempotent: %+v %v", again, err)
	}
}
