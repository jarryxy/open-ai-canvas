package app

import (
	"encoding/json"
	"strings"
	"testing"

	agenttool "yingce/backend/internal/agent/tool"
	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
)

func TestCloudAgentNarrationToolsStayScopedAndRequireApproval(t *testing.T) {
	page := &CloudAgentPageContext{Kind: "narration", ProjectID: "project", EpisodeID: "episode", View: "copy"}
	if err := validateAgentPageBinding(*page); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"auto", "read_only"} {
		req := CloudAgentRequest{PermissionMode: mode, PageContext: page}
		if !cloudAgentToolAllowed(req, agenttool.NarrationStudioRead) || !cloudAgentToolAllowed(req, agenttool.NarrationOpenView) {
			t.Fatalf("missing narration read/nav: %s", mode)
		}
		if cloudAgentToolAllowed(req, agenttool.NarrationShotUpdate) != (mode != "read_only") {
			t.Fatalf("write scope leaked: %s", mode)
		}
		if cloudAgentToolAllowed(req, agenttool.DramaShotRead) {
			t.Fatal("narration obtained drama tools")
		}
	}
	if !agenttool.Of(agenttool.NarrationShotUpdate).ApprovalRequired("auto") || !agenttool.Of(agenttool.NarrationSettingsUpdate).ApprovalRequired("auto") {
		t.Fatal("business writes bypass approval")
	}
	if cloudAgentToolAllowed(CloudAgentRequest{PermissionMode: "auto", PageContext: &CloudAgentPageContext{Kind: "drama", ProjectID: "project"}}, agenttool.NarrationShotUpdate) {
		t.Fatal("drama obtained narration tools")
	}
	if err := validateAgentPageBinding(CloudAgentPageContext{Kind: "narration", ProjectID: "p", ShotID: "s"}); err == nil {
		t.Fatal("unbound shot accepted")
	}
	if !strings.Contains(agentPageBindingNotice(nil, page), "narration_studio_read") {
		t.Fatal("missing narrative tool guidance")
	}
}

func TestCloudAgentNarrationApprovedShotPreservesSRTAndRejectsStale(t *testing.T) {
	s, db := narrationTestService(t)
	if err := db.AutoMigrate(&model.User{}, &model.NarrationJob{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.User{ID: "owner", Username: "narration-owner", Status: model.UserStatusActive}).Error; err != nil {
		t.Fatal(err)
	}
	d := narrationTestEpisode(t, s)
	shots := []narration.Shot{{ID: "s1", StartMs: 0, EndMs: d.Episode.DurationMs, CueIDs: []string{"cue-1"}, AssetIDs: []string{}, Action: "推开门", ImagePrompt: "门前", VideoPrompt: "推门进入"}}
	d, err := s.PatchNarrationEpisode("owner", d.Episode.ID, NarrationPatch{Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, Shots: &shots})
	if err != nil {
		t.Fatal(err)
	}
	page := &CloudAgentPageContext{Kind: "narration", ProjectID: d.Episode.ProjectID, EpisodeID: d.Episode.ID, ShotID: "s1", View: "copy"}
	args := map[string]any{"episodeId": d.Episode.ID, "shotId": "s1", "expectedRevision": d.Episode.Revision, "expectedStateHash": d.StateHash, "fields": map[string]any{"action": "推开门后环顾房间"}}
	raw, _ := json.Marshal(args)
	call := cloudAgentCall{ID: "edit"}
	call.Function.Name = agenttool.NarrationShotUpdate
	call.Function.Arguments = string(raw)
	preview, err := previewNarrationAgentShot(s.repo, "owner", page, call, s)
	if err != nil || len(preview.Items) != 1 {
		t.Fatalf("preview: %+v %v", preview, err)
	}
	if _, err = applyNarrationAgentShot(s.repo, "other", page, call, s); err == nil {
		t.Fatal("foreign write accepted")
	}
	if _, err = applyNarrationAgentShot(s.repo, "owner", page, call, s); err != nil {
		t.Fatal(err)
	}
	current, err := s.NarrationEpisode("owner", d.Episode.ID)
	if err != nil {
		t.Fatal(err)
	}
	if current.Episode.SRT != d.Episode.SRT || current.Shots[0].StartMs != shots[0].StartMs || current.Shots[0].EndMs != shots[0].EndMs || current.Shots[0].Action != "推开门后环顾房间" {
		t.Fatal("shot patch changed SRT/time or lost action")
	}
	if _, err = applyNarrationAgentShot(s.repo, "owner", page, call, s); err == nil {
		t.Fatal("stale approval applied twice")
	}
	args["expectedRevision"] = current.Episode.Revision
	args["expectedStateHash"] = current.StateHash
	raw, _ = json.Marshal(args)
	call.Function.Arguments = string(raw)
	if err = db.Model(&model.NarrationEpisode{}).Where("id = ?", d.Episode.ID).Update("state_json", strings.Replace(current.Episode.StateJSON, "推开门后环顾房间", "抬头看向房间", 1)).Error; err != nil {
		t.Fatal(err)
	}
	if _, err = applyNarrationAgentShot(s.repo, "owner", page, call, s); err == nil {
		t.Fatal("same-revision state conflict accepted")
	}
}

func TestCloudAgentNarrationMultiFrameRequiresExactTarget(t *testing.T) {
	s, db := narrationTestService(t)
	if err := db.AutoMigrate(&model.User{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.User{ID: "owner", Username: "review-owner", Status: model.UserStatusActive}).Error; err != nil {
		t.Fatal(err)
	}
	d := narrationTestEpisode(t, s)
	frames := []narration.Frame{{ID: "open", StartMs: 0, EndMs: 1000, CueIDs: []string{"cue-1"}, Action: "推门", ImagePrompt: "门前"}, {ID: "close", StartMs: 1000, EndMs: d.Episode.DurationMs, CueIDs: []string{"cue-1"}, Action: "停住", ImagePrompt: "走廊"}}
	shots := []narration.Shot{{ID: "target", Frames: frames, EndMs: d.Episode.DurationMs, CueIDs: []string{"cue-1"}, VideoPrompt: "原有正文"}}
	d, err := s.PatchNarrationEpisode("owner", d.Episode.ID, NarrationPatch{Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, Shots: &shots})
	if err != nil {
		t.Fatal(err)
	}
	page := &CloudAgentPageContext{Kind: "narration", ProjectID: d.Episode.ProjectID, EpisodeID: d.Episode.ID, View: "copy"}
	args := map[string]any{"episodeId": d.Episode.ID, "shotId": "target", "expectedRevision": d.Episode.Revision, "expectedStateHash": d.StateHash, "fields": map[string]string{"action": "回头", "imagePrompt": "人物近景"}}
	call := cloudAgentCall{ID: "edit"}
	for _, id := range []string{"", "foreign"} {
		args["frameId"] = id
		call.Function.Arguments = narrationJSON(args)
		if _, err := applyNarrationAgentShot(s.repo, "owner", page, call, s); err == nil {
			t.Fatalf("accepted invalid frame %q", id)
		}
	}
	args["frameId"] = "close"
	call.Function.Arguments = narrationJSON(args)
	preview, err := previewNarrationAgentShot(s.repo, "owner", page, call, s)
	if err != nil || !strings.Contains(narrationJSON(preview), "停住") {
		t.Fatal(preview, err)
	}
	if _, err := applyNarrationAgentShot(s.repo, "owner", page, call, s); err != nil {
		t.Fatal(err)
	}
	d, err = s.NarrationEpisode("owner", d.Episode.ID)
	if err != nil {
		t.Fatal(err)
	}
	v := d.Shots[0]
	if v.Action != "推门；回头" || v.ImagePrompt != "门前" || v.Frames[1].ImagePrompt != "人物近景" || v.VideoPrompt != "原有正文" || v.PromptStatus != "review" {
		t.Fatalf("wrong approved edit: %+v", v)
	}
}

func TestNarrationCanvasOwnershipAdoptionAndDuration(t *testing.T) {
	s, db := narrationTestService(t)
	if err := db.AutoMigrate(&model.CanvasProject{}, &model.Asset{}, &model.NarrationJob{}); err != nil {
		t.Fatal(err)
	}
	d := narrationTestEpisode(t, s)
	shots := []narration.Shot{{ID: "s1", StartMs: 0, EndMs: d.Episode.DurationMs, CueIDs: []string{"cue-1"}, AssetIDs: []string{}, Action: "推开门", ImagePrompt: "门前", VideoPrompt: "推门进入"}}
	d, err := s.PatchNarrationEpisode("owner", d.Episode.ID, NarrationPatch{Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, Shots: &shots})
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []any{
		&model.CanvasProject{ID: "canvas", UserID: "owner", PayloadJSON: `{"nodes":[{"id":"v1","type":"video","metadata":{"storageKey":"resource:video"}},{"id":"v2","type":"video","metadata":{"storageKey":"resource:short"}}]}`},
		&model.CanvasProject{ID: "foreign-canvas", UserID: "other", PayloadJSON: `{"nodes":[]}`},
		&model.Resource{ID: "video", UserID: "owner", Kind: "video", Status: model.ResourceStatusReady, DurationMs: 5000},
		&model.Resource{ID: "short", UserID: "owner", Kind: "video", Status: model.ResourceStatusReady, DurationMs: 1000},
	} {
		if err = db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	if _, err = s.BindNarrationCanvas("owner", d.Episode.ProjectID, "foreign-canvas"); err == nil {
		t.Fatal("foreign canvas linked")
	}
	if _, err = s.BindNarrationCanvas("owner", d.Episode.ProjectID, "canvas"); err != nil {
		t.Fatal(err)
	}
	req := NarrationCanvasAdoptRequest{Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, CanvasID: "canvas", NodeID: "v2", ResourceID: "short", Kind: "shot", TargetID: "s1"}
	if _, err = s.AdoptNarrationCanvas("owner", d.Episode.ID, req); err == nil {
		t.Fatal("short video accepted")
	}
	req.NodeID = "v1"
	req.ResourceID = "short"
	if _, err = s.AdoptNarrationCanvas("owner", d.Episode.ID, req); err == nil {
		t.Fatal("resource not on saved node accepted")
	}
	req.ResourceID = "video"
	result, err := s.AdoptNarrationCanvas("owner", d.Episode.ID, req)
	if err != nil {
		t.Fatal(err)
	}
	if result.Shots[0].ResourceID != "video" || result.Episode.SRT != d.Episode.SRT {
		t.Fatal("adoption failed or rewrote SRT")
	}
	if _, err = s.AdoptNarrationCanvas("owner", d.Episode.ID, req); err == nil {
		t.Fatal("old adoption version accepted")
	}
}

func TestNarrationCanvasProjectionPreservesReplacedLibraryAsset(t *testing.T) {
	s, db := narrationTestService(t)
	if err := db.AutoMigrate(&model.Asset{}); err != nil {
		t.Fatal(err)
	}
	d := narrationTestEpisode(t, s)
	r := &model.Resource{ID: "image", UserID: "owner", Kind: "image", Status: model.ResourceStatusReady}
	if err := db.Create(r).Error; err != nil {
		t.Fatal(err)
	}
	old := &model.Asset{ID: "narration-image", UserID: "owner", Kind: "image", PayloadJSON: `{"data":{"storageKey":"resource:replacement"}}`}
	if err := db.Create(old).Error; err != nil {
		t.Fatal(err)
	}
	first, err := s.NarrationCanvasAssets("owner", d.Episode.ProjectID, []NarrationCanvasAssetInput{{ResourceID: "image"}})
	if err != nil {
		t.Fatal(err)
	}
	id := first["assets"].([]map[string]string)[0]["assetId"]
	if id == old.ID {
		t.Fatal("reused asset with replaced resource")
	}
	second, err := s.NarrationCanvasAssets("owner", d.Episode.ProjectID, []NarrationCanvasAssetInput{{ResourceID: "image"}})
	if err != nil || second["assets"].([]map[string]string)[0]["assetId"] != id {
		t.Fatalf("projection not idempotent: %v", err)
	}
	var retained model.Asset
	if err := db.First(&retained, "id = ?", old.ID).Error; err != nil {
		t.Fatal(err)
	}
	if retained.PayloadJSON != old.PayloadJSON {
		t.Fatal("projection overwrote library edit")
	}
}
