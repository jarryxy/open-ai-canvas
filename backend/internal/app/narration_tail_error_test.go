package app

import (
	"errors"
	"strings"
	"testing"
	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
)

func TestNarrationTailFrameFailureIsActionable(t *testing.T) {
	s, _ := narrationTestService(t)
	p := &model.NarrationProject{AspectRatio: "16:9", Settings: model.NarrationSettings{VideoContinuity: "scene_tail"}}
	state := NarrationState{Assets: []narration.Asset{{ID: "scene", Kind: "scene"}}, Shots: []narration.Shot{
		{ID: "s1", AssetIDs: []string{"scene"}, ResourceID: "video", EndMs: 5407},
		{ID: "s2", AssetIDs: []string{"scene"}, StartMs: 5407, EndMs: 9536},
	}}
	cause := errors.New("抽取尾帧失败：dyld: Library not loaded: /private/server/lib/libjxl.0.11.dylib\nReferenced from: /private/server/ffmpeg")
	s.dramaTailFrameHook = func(user, resource string, end int64) (string, error) {
		if resource != "video" || end != 5407 {
			t.Fatalf("wrong predecessor: %s %d", resource, end)
		}
		return "", cause
	}
	_, _, err := s.narrationVideoSettings("owner", p, state, NarrationGenerationRequest{TargetID: "s2", Model: "video-test"}, map[string]any{"channelId": "test"}, nil)
	var appErr *AppError
	if !errors.As(err, &appErr) || appErr.Status != 500 || appErr.Reason != "narration_tail_frame_ffmpeg_unavailable" || !errors.Is(err, cause) {
		t.Fatalf("missing classified error: %#v", err)
	}
	if !strings.Contains(appErr.Message, "libjxl.0.11.dylib") || strings.Contains(appErr.Message, "/private") {
		t.Fatalf("unsafe or unhelpful message: %s", appErr.Message)
	}
	secret := errors.New("storage GET https://private.invalid/video?token=secret failed")
	if got := narrationTailFrameError(secret); strings.Contains(got.Error(), "secret") || !errors.Is(got, secret) {
		t.Fatal("raw storage error leaked or cause lost")
	}
}
