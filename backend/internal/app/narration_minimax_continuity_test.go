package app

import (
	"testing"

	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
)

func TestNarrationMiniMaxContinuationKeepsAssetImages(t *testing.T) {
	s, db := narrationTestService(t)
	runtime, err := newPluginRuntime(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s.pluginRuntime = runtime
	if err := db.Model(&model.ChannelModel{}).Where("id = ?", "narration-video").Updates(map[string]any{
		"protocol": "minimax-h3-continuity", "model_key": "MiniMax-H3",
	}).Error; err != nil {
		t.Fatal(err)
	}
	p := &model.NarrationProject{AspectRatio: "16:9", Settings: model.NarrationSettings{VideoContinuity: "scene_tail"}}
	state := NarrationState{Assets: []narration.Asset{{ID: "scene", Kind: "scene"}}, Shots: []narration.Shot{
		{ID: "a", AssetIDs: []string{"scene"}, EndMs: 4000, ResourceID: "video"},
		{ID: "b", AssetIDs: []string{"scene"}, StartMs: 4000, EndMs: 8000},
	}}
	s.dramaTailFrameHook = func(user, resource string, end int64) (string, error) { return "tail", nil }
	refs := []any{}
	for _, id := range []string{"actor", "scene", "phone", "report"} {
		refs = append(refs, map[string]any{"id": id, "role": "reference_image", "storageKey": "resource:" + id})
	}
	for _, tc := range []struct{ limit, count int }{{0, 5}, {3, 3}, {1, 1}} {
		p.Settings.ReferenceLimit = tc.limit
		op, got, err := s.narrationVideoSettings("owner", p, state, NarrationGenerationRequest{TargetID: "b", Model: "MiniMax-H3"}, map[string]any{"channelId": "test"}, refs)
		if err != nil || op != "reference_to_video" || len(got) != tc.count {
			t.Fatalf("limit %d: operation=%s refs=%+v err=%v", tc.limit, op, got, err)
		}
		first := got[0].(map[string]any)
		if first["id"] != "continuation" || first["role"] != "first_frame" {
			t.Fatalf("continuation lost first-frame semantics: %+v", first)
		}
		for i := 1; i < len(got); i++ {
			ref := got[i].(map[string]any)
			if ref["id"] != refs[i-1].(map[string]any)["id"] || ref["role"] != "reference_image" {
				t.Fatalf("asset %d changed: %+v", i, ref)
			}
		}
	}
	if err := db.Model(&model.ChannelModel{}).Where("id = ?", "narration-video").Update("protocol", "minimax-video").Error; err != nil {
		t.Fatal(err)
	}
	p.Settings.ReferenceLimit = 0
	op, got, err := s.narrationVideoSettings("owner", p, state, NarrationGenerationRequest{TargetID: "b", Model: "MiniMax-H3"}, map[string]any{"channelId": "test"}, refs)
	if err != nil || op != "image_to_video" || len(got) != 1 {
		t.Fatalf("original plugin behavior changed: operation=%s refs=%+v err=%v", op, got, err)
	}
}
