package app

import (
	"errors"
	"strings"
	"testing"
	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
	"yingce/backend/internal/repository"
)

func TestNarrationImageAdmissionChecksPreparedAsset(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	e := d.Episode
	state := NarrationState{Assets: []narration.Asset{{ID: "prop", Kind: "prop", Description: "旧设定"}, {ID: "other", Kind: "scene"}}}
	write := func() {
		t.Helper()
		if err := db.Model(e).Update("state_json", narrationJSON(state)).Error; err != nil {
			t.Fatal(err)
		}
	}
	write()
	snapshot, err := s.repo.NarrationImageEpisode("owner", e.ProjectID, e.ID, "prop")
	if err != nil {
		t.Fatal(err)
	}
	claim := model.NarrationTask{ID: "claim", RequestKey: "request", EpisodeID: e.ID, Revision: e.Revision, Kind: "image", TargetID: "prop"}
	expected := repository.NarrationAdmissionSnapshot{AssetJSON: snapshot.AssetJSON}
	state.Assets[0].Description = "新设定"
	write()
	if err := s.repo.ClaimNarrationTaskForProject(&claim, "owner", e.ProjectID, false, expected); !errors.Is(err, repository.ErrNarrationRevision) {
		t.Fatalf("changed target accepted: %v", err)
	}
	state.Assets[0].Description = "旧设定"
	state.Assets[1].Description = "其他资产已更新"
	write()
	if err := s.repo.ClaimNarrationTaskForProject(&claim, "owner", e.ProjectID, false, expected); err != nil {
		t.Fatalf("unrelated change blocked image: %v", err)
	}
}

func TestNarrationSingleImageAdmissionOnlyUsesTargetResources(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	project := d.Episode.ProjectID
	narrationTestModels(t, s, project, 2)
	created, err := s.MutateNarrationAsset("owner", project, NarrationAssetRequest{Action: "create", EpisodeID: d.Episode.ID, Asset: narration.Asset{Kind: "prop", Name: "信", Description: "泛黄的纸"}})
	if err != nil {
		t.Fatal(err)
	}
	target := created.Assets[0]
	state := created.NarrationState
	state.Assets = append(state.Assets, narration.Asset{ID: "unrelated", Kind: "prop", ResourceID: "unavailable"})
	if err := db.Model(&model.NarrationEpisode{}).Where("id = ?", d.Episode.ID).UpdateColumn("state_json", narrationJSON(state)).Error; err != nil {
		t.Fatal(err)
	}
	var requests []CreateTaskRequest
	narrationTestTaskAdmission(t, s, db, &requests, model.TaskStatusQueued)
	input := NarrationAssetBatch{IDs: []string{target.ID}, Mode: "regenerate", EpisodeID: d.Episode.ID}
	result, err := s.GenerateNarrationAssets("owner", project, input)
	if err != nil || result.Queued != 1 {
		t.Fatalf("first submit: %+v %v", result, err)
	}
	if len(result.QueuedIDs) != 1 || result.QueuedIDs[0] != target.ID {
		t.Fatalf("wrong queued asset ids: %v", result.QueuedIDs)
	}
	status, err := s.NarrationSelectedAssetStates("owner", project, []string{target.ID, "unknown"})
	if err != nil || len(status) != 1 || status[0].ID != target.ID || status[0].Status != "busy" {
		t.Fatalf("selected status: %v %v", status, err)
	}
	multi, err := s.GenerateNarrationAssets("owner", project, NarrationAssetBatch{IDs: []string{target.ID, "unknown"}, Mode: "regenerate"})
	if err != nil || multi.Queued != 0 || multi.Skipped != 1 || len(multi.Failed) != 1 {
		t.Fatalf("partial batch: %+v %v", multi, err)
	}
	if _, err := s.NarrationSelectedAssetStates("other", project, []string{target.ID}); err == nil {
		t.Fatal("foreign asset state visible")
	}
	input.EpisodeID = "stale-episode"
	result, err = s.GenerateNarrationAssets("owner", project, input)
	if err != nil || result.Skipped != 1 || len(requests) != 1 {
		t.Fatalf("duplicate submit: %+v %v (%d requests)", result, err, len(requests))
	}
}

func TestNarrationSingleImageLinksCatalogueLookWithItsParent(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	p := narrationTestModels(t, s, d.Episode.ProjectID, 2)
	base := narration.Asset{ID: "actor", Version: 1, Kind: "character", Name: "主角", ResourceID: "portrait"}
	look := narration.Asset{ID: "look", ParentID: base.ID, Version: 1, Kind: "character", Name: "冬装", Description: "棉衣"}
	p.AssetsJSON = narrationJSON([]narration.Asset{base, look, {ID: "prop", Kind: "prop", Name: "信封"}})
	if err := s.repo.SaveNarrationProject(p); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.Resource{ID: "portrait", UserID: "owner", Kind: "image", Status: model.ResourceStatusReady}).Error; err != nil {
		t.Fatal(err)
	}
	var requests []CreateTaskRequest
	narrationTestTaskAdmission(t, s, db, &requests, model.TaskStatusQueued)
	out, err := s.GenerateNarrationAssets("owner", p.ID, NarrationAssetBatch{IDs: []string{look.ID}, Mode: "regenerate"})
	if err != nil || out.Queued != 1 || !strings.Contains(narrationJSON(requests[0].Input["referenceImages"]), "resource:portrait") {
		t.Fatalf("catalogue look: %+v %v", out, err)
	}
	episode, err := s.repo.NarrationEpisode("owner", d.Episode.ID)
	if err != nil || len(narrationState(episode).Assets) != 2 || episode.Revision != d.Episode.Revision+1 {
		t.Fatalf("episode link: %+v %v", episode, err)
	}
}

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

func TestNarrationCatalogueVoiceKeepsSilentProduction(t *testing.T) {
	s, db := narrationTestService(t)
	if err := db.AutoMigrate(&model.VoiceProfile{}); err != nil {
		t.Fatal(err)
	}
	p, err := s.SaveNarrationProject("owner", "", NarrationProjectRequest{Name: "声音作品"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.MutateNarrationAsset("owner", p.ID, NarrationAssetRequest{Action: "create", Asset: narration.Asset{Kind: "character", Name: "主角", VoiceInstructions: "柔和"}}); err != nil {
		t.Fatal(err)
	}
	assets, err := s.NarrationAssets("owner", p.ID)
	if err != nil || len(assets) != 1 || assets[0].EpisodeID != "" {
		t.Fatalf("empty project catalogue: %v %v", assets, err)
	}
	a := assets[0].Asset
	d, err := s.CreateNarrationEpisode("owner", p.ID, NarrationSRTRequest{FileName: "字幕.srt", SRT: narrationTestSRT})
	if err != nil {
		t.Fatal(err)
	}
	before, err := s.MutateNarrationAsset("owner", p.ID, NarrationAssetRequest{Action: "link", EpisodeID: d.Episode.ID, SourceProjectID: p.ID, SourceAssetID: a.ID})
	if err != nil {
		t.Fatal(err)
	}
	emptyRefs := []string{}
	shots := []narration.Shot{{ID: "s", StartMs: 0, EndMs: before.Episode.DurationMs, CueIDs: []string{"cue-1"}, AssetIDs: []string{a.ID}, ReferenceAssetIDs: &emptyRefs, Action: "推门", VideoPrompt: "推门"}}
	before, err = s.PatchNarrationEpisode("owner", d.Episode.ID, NarrationPatch{Revision: before.Episode.Revision, Shots: &shots})
	if err != nil {
		t.Fatal(err)
	}
	state := before.NarrationState
	state.Approved, state.SampleApproved = true, true
	if err := db.Model(before.Episode).UpdateColumn("state_json", narrationJSON(state)).Error; err != nil {
		t.Fatal(err)
	}
	before, err = s.NarrationEpisode("owner", d.Episode.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []model.Resource{{ID: "audio", UserID: "owner", Kind: "audio", MimeType: "audio/wav"}, {ID: "foreign", UserID: "other", Kind: "audio", MimeType: "audio/wav"}, {ID: "picture", UserID: "owner", Kind: "image", MimeType: "image/png"}} {
		r.Status = model.ResourceStatusReady
		if err := db.Create(&r).Error; err != nil {
			t.Fatal(err)
		}
	}
	set := func(asset narration.Asset, selection NarrationVoiceSelection) error {
		_, err := s.MutateNarrationAsset("owner", p.ID, NarrationAssetRequest{Action: "voice", Asset: asset, Voice: &selection})
		return err
	}
	for _, id := range []string{"foreign", "picture"} {
		if set(a, NarrationVoiceSelection{SampleResourceID: id}) == nil {
			t.Fatalf("accepted %s", id)
		}
	}
	if err := set(a, NarrationVoiceSelection{SampleResourceID: "audio"}); err != nil {
		t.Fatal(err)
	}
	after, err := s.NarrationEpisode("owner", d.Episode.ID)
	if err != nil {
		t.Fatal(err)
	}
	bound := after.Assets[0]
	if bound.VoiceProfileID == "" || bound.VoiceSampleResourceID != "audio" || after.RenderHash != before.RenderHash || after.Episode.SRT != before.Episode.SRT || after.Episode.Revision != before.Episode.Revision || after.SampleApproved != before.SampleApproved || after.Approved != before.Approved || narrationPlanChanged(before.NarrationState, after.NarrationState) {
		t.Fatalf("voice changed production or failed to bind: %v", bound)
	}
	p.Settings.Models = map[string]model.NarrationModelChoice{"video": {Provider: "system", Model: "video-test", Config: map[string]any{"channelId": "test", "model": "video-test"}}}
	prepared, err := s.prepareNarrationGeneration("owner", p, after.Episode, after.NarrationState, NarrationGenerationRequest{Kind: "video", TargetID: "s", Provider: "system", Model: "video-test", Config: map[string]any{"channelId": "test", "model": "video-test", "videoSeconds": "4"}})
	if err != nil {
		t.Fatal(err)
	}
	if prepared.Config["videoGenerateAudio"] != "false" || len(prepared.References) != 0 || strings.Contains(prepared.Prompt, bound.VoiceInstructions) {
		t.Fatalf("audition sample affected silent video request: %v", prepared)
	}
	if set(a, NarrationVoiceSelection{Clear: true}) == nil {
		t.Fatal("accepted outdated asset revision")
	}
	if err := set(bound, NarrationVoiceSelection{Clear: true}); err != nil {
		t.Fatal(err)
	}
	assets, err = s.NarrationAssets("owner", p.ID)
	if err != nil || assets[0].VoiceSampleResourceID != "" {
		t.Fatalf("voice not cleared: %v", err)
	}
	if err := set(assets[0].Asset, NarrationVoiceSelection{VoiceProfileID: bound.VoiceProfileID}); err != nil {
		t.Fatal(err)
	}
}
