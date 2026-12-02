package protocol

import (
	"context"
	"fmt"
	"testing"
)

func TestApiMartImageRequests(t *testing.T) {
	adapter := officialPackageAdapter(t, "apimart.yingce-plugin", "apimart-image")
	for _, name := range []string{"gpt-image-2", "seedream-5-5", "seedream-5-0-pro", "gemini-nano-banana-2.1", "gemini-nano-banana-2.1-ext"} {
		t.Run(name, func(t *testing.T) {
			spec, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
				Model: name, Prompt: "a poster", AspectRatio: "16:9", Resolution: "2K", ImageCount: 1,
				Images: []MediaReference{{URL: "https://example.com/b.png", Order: 2}, {DataURL: "data:image/png;base64,YQ==", Order: 1}},
			}})
			if err != nil {
				t.Fatal(err)
			}
			body := manifestTestBody(t, spec)
			wantResolution := "2K"
			if name == "gpt-image-2" {
				wantResolution = "2k"
			}
			if spec.Path != "/v1/images/generations" || spec.ContentType != "application/json" || body["model"] != name || body["size"] != "16:9" || body["resolution"] != wantResolution || body["n"] != float64(1) {
				t.Fatalf("request: %+v, body: %#v", spec, body)
			}
			if got := body["image_urls"].([]any); len(got) != 2 || got[0] != "data:image/png;base64,YQ==" {
				t.Fatalf("ordered image refs: %#v", got)
			}
		})
	}
	for _, request := range []GenerationRequest{
		{Model: "gpt-image-2", ImageCount: 2},
		{Model: "seedream-5-5", Resolution: "4K"},
		{Model: "gemini-nano-banana-2.1-ext", AspectRatio: "1:8", Resolution: "2K"},
		{Model: "gpt-image-2", Images: []MediaReference{{Role: "mask", URL: "https://example.com/mask.png"}}},
	} {
		if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: request}); err == nil {
			t.Fatalf("accepted invalid request: %+v", request)
		}
	}
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{Model: "gemini-nano-banana-2.1", ImageCount: 4}}); err != nil {
		t.Fatal(err)
	}
}

func TestApiMartTaskLifecycle(t *testing.T) {
	for _, kind := range []string{"image", "video"} {
		t.Run(kind, func(t *testing.T) {
			adapter := officialPackageAdapter(t, "apimart.yingce-plugin", "apimart-"+kind)
			created, err := adapter.ParseCreate(context.Background(), []byte(`{"code":200,"data":[{"status":"submitted","task_id":"task-a"}]}`))
			if err != nil || created.TaskID != "task-a" || created.Status != StatusPending || created.Result != nil {
				t.Fatalf("create: %+v, %v", created, err)
			}
			poll, err := adapter.BuildPoll(context.Background(), PollContext{TaskID: created.TaskID})
			if err != nil || poll.Path != "/v1/tasks/task-a" || poll.Method != "GET" || len(poll.Query["language"]) != 1 || poll.Query["language"][0] != "zh" {
				t.Fatalf("poll: %+v, %v", poll, err)
			}
			for _, state := range []struct {
				upstream string
				want     Status
			}{{"pending", StatusPending}, {"processing", StatusProcessing}, {"completed", StatusSucceeded}, {"failed", StatusFailed}, {"cancelled", StatusCancelled}} {
				body := fmt.Sprintf(`{"code":200,"data":{"id":"task-a","status":%q,"error":{"message":"upstream reason"},"usage":{"completion_tokens":120},"result":{%q:[{"url":["https://example.com/a","https://example.com/b"]}]}}}`, state.upstream, kind+"s")
				result, err := adapter.ParsePoll(context.Background(), PollContext{TaskID: "task-a"}, []byte(body))
				if err != nil || result.Status != state.want || result.Message != "upstream reason" {
					t.Fatalf("%s: %+v, %v", state.upstream, result, err)
				}
				if state.want == StatusSucceeded {
					if result.Result == nil {
						t.Fatal("missing result")
					}
					media := result.Result.Images
					if kind == "video" {
						media = result.Result.Videos
					}
					if len(media) != 2 || !media[0].Ephemeral || media[1].URL != "https://example.com/b" || result.Result.Usage["completion_tokens"] != float64(120) {
						t.Fatalf("result: %+v", result.Result)
					}
				} else if result.Result != nil {
					t.Fatal("non-success exposed media")
				}
			}
			for _, body := range []string{`{"code":400,"message":"invalid"}`, `{"error":{"code":"invalid_request_error","message":"invalid"}}`} {
				result, err := adapter.ParseCreate(context.Background(), []byte(body))
				if err != nil || result.Status != StatusFailed || result.Message != "invalid" {
					t.Fatalf("error: %+v, %v", result, err)
				}
			}
		})
	}
}

func TestApiMartVideoMappings(t *testing.T) {
	adapter := officialPackageAdapter(t, "apimart.yingce-plugin", "apimart-video")
	for _, test := range []struct{ model, resolution, ratioField, audioField string }{
		{"magi-2", "1080p", "aspect_ratio", "generate_audio"},
		{"seedance-2.5", "720p", "size", "generate_audio"},
		{"seedance-2-5-flash", "720p", "size", "generate_audio"},
		{"seedance-2.0", "720p", "size", "generate_audio"},
		{"MiniMax-H3", "2k", "aspect_ratio", ""},
		{"MiniMax-H3-Max", "1080p", "aspect_ratio", ""},
		{"MiniMax-H3-Lite", "768p", "aspect_ratio", ""},
		{"wan3.0-video", "720p", "size", "audio"},
		{"muse-video-ext", "720p", "aspect_ratio", ""},
		{"grok-imagine-1.5-video-ext", "720p", "size", ""},
	} {
		t.Run(test.model, func(t *testing.T) {
			request := GenerationRequest{Model: test.model, Prompt: "a clip", Duration: 5, AspectRatio: "16:9", Resolution: test.resolution,
				Images: []MediaReference{{ID: "ref", URL: "https://example.com/ref.png", Role: "reference_image"}}}
			spec, err := adapter.BuildCreate(context.Background(), RequestContext{Request: request})
			if err != nil {
				t.Fatal(err)
			}
			body := manifestTestBody(t, spec)
			if spec.Path != "/v1/videos/generations" || body[test.ratioField] != "16:9" || body["model"] != test.model || body["image_with_roles"] != nil {
				t.Fatalf("body: %#v", body)
			}
			if test.audioField != "" && body[test.audioField] != false {
				t.Fatalf("mute lost: %#v", body)
			}
			if test.model == "MiniMax-H3-Max" && body["watermark"] != nil {
				t.Fatalf("1080p watermark: %#v", body)
			}
			if test.model == "magi-2" && body["omni_reference_task_type"] != "reference" {
				t.Fatalf("wrong MAGI mode: %#v", body)
			}
			bound, err := adapter.Metadata().VideoReferences.Bind(request, &spec)
			if err != nil || bound.Tokens["ref"] == "" {
				t.Fatalf("reference binding: %+v %v", bound, err)
			}
		})
	}
	for _, name := range []string{"seedance-2.5", "seedance-2-5-flash"} {
		spec, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{Model: name, AspectRatio: "16:9", Images: []MediaReference{{URL: "https://example.com/first.png", Role: "first_frame"}, {URL: "https://example.com/last.png", Role: "last_frame"}}}})
		if err != nil {
			t.Fatal(err)
		}
		body := manifestTestBody(t, spec)
		if body["size"] != "adaptive" || body["image_urls"] != nil || len(body["image_with_roles"].([]any)) != 2 {
			t.Fatalf("frames: %#v", body)
		}
	}
	for _, request := range []GenerationRequest{
		{Model: "seedance-2.5-flash"},
		{Model: "seedance-2-5-flash", Resolution: "1080p"},
		{Model: "MiniMax-H3-Max", Duration: 4},
		{Model: "muse-video-ext", Videos: []MediaReference{{URL: "https://example.com/a.mp4"}}},
		{Model: "magi-2", Duration: 31},
		{Model: "grok-imagine-1.5-video-ext", Resolution: "1080p", Images: []MediaReference{{URL: "https://example.com/ref.png"}}},
		{Model: "MiniMax-H3-Lite", Audios: []MediaReference{{URL: "https://example.com/a.mp3"}}},
		{Model: "muse-video-ext", Images: []MediaReference{{URL: "https://example.com/a.png", Role: "first_frame"}}},
	} {
		if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: request}); err == nil {
			t.Fatalf("accepted invalid request: %+v", request)
		}
	}
}
