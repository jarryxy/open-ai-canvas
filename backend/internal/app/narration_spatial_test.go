package app

import (
	"encoding/json"
	"strings"
	"testing"

	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
)

func TestNarrationSpatialDecision(t *testing.T) {
	p := &model.NarrationProject{Settings: model.NarrationSettings{VideoContinuity: "smart"}}
	end := &narration.SpatialState{CameraSide: "门侧"}
	state := NarrationState{Shots: []narration.Shot{
		{ID: "a", EndMs: 1100, SceneIDs: []string{"room"}, Frames: []narration.Frame{{ShotSize: "中景", Blocking: narration.Blocking{EndState: end}}}},
		{ID: "b", StartMs: 1100, SceneIDs: []string{"room"}, Frames: []narration.Frame{{ShotSize: "中景"}}},
	}}
	next := &state.Shots[1]
	for _, tc := range []struct {
		link, override, scale, mode string
		inherit                     bool
	}{
		{"", "", "中景", "scene_tail", true},
		{"", "", "近景", "reframe", true},
		{"reframe", "", "中景", "reframe", true},
		{"reset", "", "中景", "restart", false},
		{"match", "restart", "中景", "restart", true},
		{"reframe", "scene_tail", "近景", "scene_tail", true},
		{"match", "reframe", "中景", "reframe", true},
	} {
		next.Continuity = tc.override
		next.Frames[0].Link = tc.link
		next.Frames[0].ShotSize = tc.scale
		d := narrationContinuity(p, state, "b")
		if d.Mode != tc.mode || (d.previous != nil) != (tc.mode != "restart") || (d.inherited == end) != tc.inherit {
			t.Fatalf("%+v: %+v", tc, d)
		}
	}
	next.SceneIDs = []string{"hall"}
	if d := narrationContinuity(p, state, "b"); d.previous != nil || d.inherited != nil {
		t.Fatal("cross-scene carry")
	}
	next.SceneIDs = []string{"room"}
	next.StartMs++
	if d := narrationContinuity(p, state, "b"); d.previous != nil || d.inherited != nil {
		t.Fatal("gap carry")
	}
}

func TestNarrationSpatialReferenceStudioCanvasAndFallback(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	p := narrationTestModels(t, s, d.Episode.ProjectID, 1)
	p.Settings.VideoContinuity = "smart"
	if err := s.repo.SaveNarrationProject(p); err != nil {
		t.Fatal(err)
	}
	for id, kind := range map[string]string{"video": "video", "photo": "image"} {
		if err := db.Create(&model.Resource{ID: id, UserID: "owner", Kind: kind, Status: model.ResourceStatusReady, DurationMs: 4000}).Error; err != nil {
			t.Fatal(err)
		}
	}
	state := NarrationState{Assets: []narration.Asset{{ID: "room", Kind: "scene", Name: "办公室", ResourceID: "photo"}}}
	if err := json.Unmarshal([]byte(`[{"id":"a","startMs":0,"endMs":1200,"sourceInMs":200,"resourceId":"video","assetIds":["room"],"frames":[{"id":"a","endMs":1200,"assetIds":["room"],"shotSize":"中景","endState":{"characters":[{"name":"林晚","position":"靠窗","holding":"右手持文件"}]}}]},{"id":"b","startMs":1200,"endMs":2700,"assetIds":["room"],"shotSize":"近景","videoPrompt":"接过文件"}]`), &state.Shots); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(d.Episode).Update("state_json", narrationJSON(state)).Error; err != nil {
		t.Fatal(err)
	}
	d, err := s.NarrationEpisode("owner", d.Episode.ID)
	if err != nil {
		t.Fatal(err)
	}
	if d.VideoPredecessors["b"] != "a" || d.ContinuityPlan["b"].Mode != "reframe" {
		t.Fatalf("wrong detail %+v", d.ContinuityPlan)
	}
	calls := 0
	s.dramaTailFrameHook = func(user, resource string, end int64) (string, error) {
		if user != "owner" || resource != "video" || end != 1400 {
			t.Fatalf("wrong trim: %s %s %d", user, resource, end)
		}
		calls++
		return "tail", nil
	}
	req := NarrationGenerationRequest{Kind: "video", TargetID: "b", Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash}
	preview, err := s.PrepareNarrationStudio("owner", d.Episode.ID, req)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Config["narrationContinuity"] != "reframe" || preview.Config["narrationPredecessor"] == nil || strings.Join(narrationReferenceIDs(preview.References), ",") != "continuation,room" || preview.References[0].(map[string]any)["role"] != "reference_image" {
		t.Fatalf("wrong preparation: %+v", preview)
	}
	checkNarrationDirection(t, preview.Header, []string{"空间参考", "靠窗", "右手持文件"}, []string{"保持首帧构图"})
	canvas, err := s.PrepareNarrationCanvasGeneration("owner", d.Episode.ID, "video", "b", d.Episode.Revision)
	if err != nil || canvas.(*narrationPreparedGeneration).Prompt != preview.Prompt || calls != 2 {
		t.Fatalf("canvas mismatch %v", err)
	}
	req.Model = "video-test"
	cfg := func() map[string]any { return map[string]any{"channelId": "test"} }
	refs := []any{map[string]any{"id": "room"}}
	p.Settings.ReferenceLimit = 1
	state.Shots[1].ReferenceAssetIDs = &[]string{"room"}
	if _, _, err = s.narrationVideoSettings("owner", p, state, req, cfg(), refs); err == nil {
		t.Fatal("silently dropped manual reference")
	}
	state.Shots[1].ReferenceAssetIDs = nil
	state.Shots[0].ResourceID = ""
	req.Preview = true
	config := cfg()
	if _, _, err = s.narrationVideoSettings("owner", p, state, req, config, refs); err != nil || config["narrationFirstFramePending"] != true {
		t.Fatalf("missing wait: %v", err)
	}
	video := dramaVideoFixture()
	video.Operations = []string{"text_to_video", "image_to_video"}
	if err = db.Model(&model.ChannelModel{}).Where("id = ?", "narration-video").Update("capability_config_json", narrationJSON(ModelCapabilityConfig{Version: 1, Video: &video})).Error; err != nil {
		t.Fatal(err)
	}
	config = cfg()
	op, images, err := s.narrationVideoSettings("owner", p, state, req, config, refs)
	if err != nil || op != "text_to_video" || len(images) != 0 || config["narrationFirstFramePending"] != nil || config["narrationContinuity"] != "restart" {
		t.Fatalf("fallback: %s %+v %v", op, config, err)
	}
}
