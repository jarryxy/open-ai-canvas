package app

import (
	"strings"
	"testing"
	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
	"yingce/backend/internal/protocol"
)

func TestNarrationShotContinuityReferences(t *testing.T) {
	s, db := narrationTestService(t)
	adapter, err := protocol.LoadManifest([]byte(`{
		"apiVersion":"yingce.plugin/v2","id":"narration-multi","name":"Narration Multi","version":"1.0.0",
		"contributes":{"providers":[{"id":"narration-multi","label":"Multi","capabilities":["video"],"scopes":["canvas"],
		"videoReferences":{"layout":"image-urls","token":"参考图{n}","dramaTailFrame":"reference-image"},
		"create":{"method":"POST","path":"/jobs","contentType":"application/json","body":{"prompt":{"$ref":"request.prompt"}}},
		"response":{"status":{"$ref":"response.status"},"videos":{"$ref":"response.url"}}}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	registry, err := protocol.NewRegistry(adapter)
	if err != nil {
		t.Fatal(err)
	}
	s.pluginRuntime = &pluginRuntime{registry: registry}
	if err := db.Model(&model.ChannelModel{}).Where("id = ?", "narration-video").Update("protocol", adapter.Metadata().ID).Error; err != nil {
		t.Fatal(err)
	}
	p := &model.NarrationProject{AspectRatio: "16:9", Settings: model.NarrationSettings{VideoContinuity: "scene_tail"}}
	state := NarrationState{Assets: []narration.Asset{{ID: "scene", Kind: "scene"}}, Shots: []narration.Shot{
		{ID: "a", AssetIDs: []string{"scene"}, EndMs: 2000, ResourceID: "video"},
		{ID: "b", AssetIDs: []string{"scene"}, StartMs: 2000, EndMs: 4000},
	}}
	calls := 0
	s.dramaTailFrameHook = func(user, resource string, end int64) (string, error) { calls++; return "tail", nil }
	refs := []any{map[string]any{"id": "actor", "storageKey": "resource:actor"}, map[string]any{"id": "scene", "storageKey": "resource:scene"}}
	for _, tc := range []struct {
		mode  string
		limit int
		count int
		tail  bool
	}{
		{"", 0, 3, true}, {"scene_tail", 2, 2, true}, {"restart", 0, 2, false}, {"reframe", 0, 3, true}, {"reframe", 1, 1, true},
	} {
		state.Shots[1].Continuity = tc.mode
		p.Settings.ReferenceLimit = tc.limit
		before := calls
		op, got, err := s.narrationVideoSettings("owner", p, state, NarrationGenerationRequest{TargetID: "b", Model: "video-test"}, map[string]any{"channelId": "test"}, refs)
		if err != nil || op != "reference_to_video" || len(got) != tc.count {
			t.Fatalf("%s: %s %+v %v", tc.mode, op, got, err)
		}
		if (calls > before) != tc.tail {
			t.Fatalf("%s: unexpected tail extraction", tc.mode)
		}
		if tc.mode == "reframe" && got[0].(map[string]any)["role"] != "reference_image" {
			t.Fatal("spatial reference pinned as first frame")
		}
		if tc.tail && got[0].(map[string]any)["id"] != "continuation" {
			t.Fatal("tail must precede assets")
		}
	}
	p.Settings.VideoContinuity = "parallel"
	state.Shots[1].Continuity = "scene_tail"
	if narrationContinuity(p, state, "b").Mode != "scene_tail" {
		t.Fatal("explicit continuation ignored")
	}
	video := dramaVideoFixture()
	video.Operations = []string{"text_to_video", "image_to_video"}
	if err := db.Model(&model.ChannelModel{}).Where("id = ?", "narration-video").Update("capability_config_json", narrationJSON(ModelCapabilityConfig{Version: 1, Video: &video})).Error; err != nil {
		t.Fatal(err)
	}
	op, got, err := s.narrationVideoSettings("owner", p, state, NarrationGenerationRequest{TargetID: "b", Model: "video-test"}, map[string]any{"channelId": "test"}, refs)
	if err != nil || op != "image_to_video" || len(got) != 1 || got[0].(map[string]any)["role"] != "first_frame" {
		t.Fatalf("single-frame contract: %s %+v %v", op, got, err)
	}
}

func TestNarrationSceneOnlyLocationReference(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	p := narrationTestModels(t, s, d.Episode.ProjectID, 1)
	state := NarrationState{Shots: []narration.Shot{{ID: "s", AssetIDs: []string{"cup", "actor"}, SceneIDs: []string{"room"}, EndMs: 2700, VideoPrompt: "手部特写", Continuity: "restart"}}}
	for id, kind := range map[string]string{"cup": "prop", "actor": "character", "room": "scene"} {
		if err := db.Create(&model.Resource{ID: id, UserID: "owner", Kind: "image", Status: model.ResourceStatusReady, MimeType: "image/png"}).Error; err != nil {
			t.Fatal(err)
		}
		state.Assets = append(state.Assets, narration.Asset{ID: id, Name: id, Kind: kind, ResourceID: id})
	}
	p.Settings.ReferenceLimit = 2
	state.Shots[0].VideoPrompt = "actor 的手部特写，背景为 @[room]。"
	for _, tc := range []struct {
		manual []string
		want   string
		body   string
	}{
		{nil, "actor,room", "actor（参考图1） 的手部特写，背景为 room（参考图2）。"},
		{[]string{"cup", "actor", "room"}, "cup,actor", "actor（参考图2） 的手部特写，背景为 room。"},
		{[]string{}, "", "actor 的手部特写，背景为 room。"},
	} {
		if tc.manual != nil {
			state.Shots[0].ReferenceAssetIDs = &tc.manual
		}
		got, err := s.prepareNarrationGeneration("owner", p, d.Episode, state, NarrationGenerationRequest{Kind: "video", TargetID: "s", Model: "video-test", Config: map[string]any{"channelId": "test", "model": "video-test"}})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Join(narrationReferenceIDs(got.References), ",") != tc.want || strings.Contains(got.Prompt, "参考图2：room（参考环境") != (tc.manual == nil) || !strings.HasSuffix(got.Prompt, "\n\n"+tc.body) {
			t.Fatalf("want %q, got %+v %s", tc.want, got.References, got.Prompt)
		}
	}
}

func TestNarrationVideoAssetPromptOmitsInternalFields(t *testing.T) {
	s, _ := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	p := narrationTestModels(t, s, d.Episode.ProjectID, 1)
	state := NarrationState{Assets: []narration.Asset{{ID: "actor", Kind: "character", Name: "陈浩", Description: "年代学生", Versions: []narration.AssetVersion{{TaskID: "private-task"}}}}, Shots: []narration.Shot{{ID: "s", AssetIDs: []string{"actor"}, StartMs: 0, EndMs: 2700, VideoPrompt: "锁门", Continuity: "restart"}}}
	got, err := s.prepareNarrationGeneration("owner", p, d.Episode, state, NarrationGenerationRequest{Kind: "video", TargetID: "s", Model: "video-test", Config: map[string]any{"channelId": "test", "model": "video-test"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.Prompt, "陈浩（actor）：年代学生") || strings.Contains(got.Prompt, "private-task") || strings.Contains(got.Prompt, `"versions"`) {
		t.Fatal(got.Prompt)
	}
}
