package protocol

import (
	"context"
	"fmt"
	"testing"
)

func TestCompShareMiniMaxRequest(t *testing.T) {
	a := officialPackageAdapter(t, "compshare-minimax-video.yingce-plugin", "compshare-minimax-video")
	r := GenerationRequest{Model: "MiniMax-H3", Prompt: "海边", Duration: 5, Resolution: "1080p", AspectRatio: "9:16", GenerateAudio: true, Watermark: true}
	for _, audio := range []bool{true, false} {
		r.GenerateAudio = audio
		spec, err := a.BuildCreate(context.Background(), RequestContext{Request: r})
		if err != nil {
			t.Fatal(err)
		}
		body := manifestTestBody(t, spec)
		if spec.Path != "/minimax/v2/video_generation" || spec.Auth.Type != "bearer" || body["resolution"] != "1080P" || body["ratio"] != "9:16" || body["mute_audio"] != !audio || body["aigc_watermark"] != true || body["use_context_ir"] != false {
			t.Fatalf("unexpected request: %#v, %#v", spec, body)
		}
		for _, key := range []string{"generate_audio", "prompt_optimizer", "seed", "skill_id"} {
			if _, ok := body[key]; ok {
				t.Fatalf("unexpected field %s", key)
			}
		}
	}
	for _, tc := range []struct {
		name   string
		inputs []MediaReference
		valid  bool
	}{
		{"last only", []MediaReference{{Kind: "image", Role: "last_frame", URL: "https://example.com/last.png"}}, true},
		{"frames", []MediaReference{{Kind: "image", Role: "first_frame", URL: "https://example.com/first.png"}, {Kind: "image", Role: "last_frame", URL: "https://example.com/last.png"}}, true},
		{"audio only", []MediaReference{{Kind: "audio", Role: "reference_voice", URL: "https://example.com/a.mp3"}}, true},
		{"mixed frames", []MediaReference{{Kind: "image", Role: "first_frame", URL: "https://example.com/first.png"}, {Kind: "image", Role: "reference_image", URL: "https://example.com/ref.png"}}, false},
		{"frame and audio", []MediaReference{{Kind: "image", Role: "last_frame", URL: "https://example.com/last.png"}, {Kind: "audio", URL: "https://example.com/a.mp3"}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r.Inputs = tc.inputs
			r.Prompt = ""
			spec, err := a.BuildCreate(context.Background(), RequestContext{Request: r})
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v, err=%v", tc.valid, err)
			}
			if tc.name == "audio only" && err == nil {
				content := manifestTestBody(t, spec)["content"].([]any)
				if len(content) != 1 || content[0].(map[string]any)["role"] != "reference_audio" {
					t.Fatalf("content=%#v", content)
				}
			}
		})
	}
	r.Inputs = nil
	r.Prompt = "  "
	if _, err := a.BuildCreate(context.Background(), RequestContext{Request: r}); err == nil {
		t.Fatal("empty text-only request accepted")
	}
	r.Prompt = "海边"
	for _, seconds := range []int{3, 4, 30, 31} {
		r.Duration = seconds
		_, err := a.BuildCreate(context.Background(), RequestContext{Request: r})
		if (err == nil) != (seconds >= 4 && seconds <= 30) {
			t.Fatalf("duration=%d err=%v", seconds, err)
		}
	}
	r.Duration = 5
	r.ProviderOptions = map[string]map[string]any{"compshare-minimax-video": {"skill_id": "skill-1"}}
	if _, err := a.BuildCreate(context.Background(), RequestContext{Request: r}); err == nil {
		t.Fatal("skill without optimization accepted")
	}
	r.ProviderOptions["compshare-minimax-video"]["use_context_ir"] = true
	if _, err := a.BuildCreate(context.Background(), RequestContext{Request: r}); err != nil {
		t.Fatal(err)
	}
	r.ProviderOptions = nil
	for i := 0; i < 9; i++ {
		r.Inputs = append(r.Inputs, MediaReference{Kind: "image", Role: "reference_image", URL: fmt.Sprintf("https://example.com/%d.png", i)})
	}
	for i := 0; i < 3; i++ {
		r.Inputs = append(r.Inputs, MediaReference{Kind: "video", Role: "reference_video", URL: fmt.Sprintf("https://example.com/%d.mp4", i)})
	}
	if _, err := a.BuildCreate(context.Background(), RequestContext{Request: r}); err != nil {
		t.Fatal(err)
	}
	r.Inputs = append(r.Inputs, MediaReference{Kind: "audio", URL: "https://example.com/a.mp3"})
	if _, err := a.BuildCreate(context.Background(), RequestContext{Request: r}); err == nil {
		t.Fatal("13 references accepted")
	}
}

func TestCompShareMiniMaxLifecycle(t *testing.T) {
	a := officialPackageAdapter(t, "compshare-minimax-video.yingce-plugin", "compshare-minimax-video")
	poll, err := a.BuildPoll(context.Background(), PollContext{TaskID: "task-1"})
	if err != nil || poll.Method != "GET" || poll.Path != "/minimax/v2/query/video_generation/task-1" {
		t.Fatalf("poll=%#v err=%v", poll, err)
	}
	created, err := a.ParseCreate(context.Background(), []byte(`{"task_id":"task-1"}`))
	if err != nil || created.TaskID != "task-1" || created.Status != StatusPending {
		t.Fatalf("created=%#v err=%v", created, err)
	}
	for _, tc := range []struct {
		status string
		want   Status
	}{{"scheduled", StatusPending}, {"moderating", StatusPending}, {"queued", StatusPending}, {"running", StatusProcessing}, {"succeeded", StatusSucceeded}, {"failed", StatusFailed}, {"blocked", StatusFailed}, {"cancelled", StatusCancelled}} {
		payload := fmt.Sprintf(`{"task":{"id":"task-1","status":%q,"content":{"url":"https://example.com/video.mp4"}}}`, tc.status)
		got, err := a.ParsePoll(context.Background(), PollContext{TaskID: "task-1"}, []byte(payload))
		if err != nil || got.Status != tc.want {
			t.Fatalf("%s: got=%#v err=%v", tc.status, got, err)
		}
	}
	for _, payload := range []string{`{"RetCode":8039,"Message":"job not found"}`, `{"task":{"status":"blocked","error":{"code":"generation_failed","message":"job not found"}}}`} {
		got, err := a.ParsePoll(context.Background(), PollContext{TaskID: "task-1"}, []byte(payload))
		if err != nil || got.Status != StatusFailed || got.Message != "job not found" {
			t.Fatalf("got=%#v err=%v", got, err)
		}
	}
}
