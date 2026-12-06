package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"yingce/backend/internal/model"
	"yingce/backend/internal/platform"
	"yingce/backend/internal/protocol"
	"yingce/backend/internal/providercatalog"
)

func TestCompShareVideoRequestURLs(t *testing.T) {
	svc, _ := newChannelModelTestService(t)
	adapter, ok := svc.protocolRegistry().Resolve("compshare-minimax-video")
	if !ok {
		t.Fatal("missing CompShare protocol")
	}
	create, err := adapter.BuildCreate(t.Context(), protocol.RequestContext{Request: protocol.GenerationRequest{Model: "MiniMax-H3", Prompt: "test", Duration: 5}})
	if err != nil {
		t.Fatal(err)
	}
	poll, err := adapter.BuildPoll(t.Context(), protocol.PollContext{TaskID: "task-1"})
	if err != nil {
		t.Fatal(err)
	}
	for _, base := range []string{"https://cp.compshare.cn", "https://cp.compshare.cn/", "https://cp.compshare.cn/v1"} {
		for _, tc := range []struct {
			spec protocol.RequestSpec
			path string
		}{
			{create, "/minimax/v2/video_generation"},
			{poll, "/minimax/v2/query/video_generation/task-1"},
		} {
			got, err := protocolRequestURL(base, tc.spec)
			if err != nil || got != "https://cp.compshare.cn"+tc.path {
				t.Errorf("base=%s URL=%s err=%v", base, got, err)
			}
		}
	}
}

func TestAdminCompShareModelUsesRootPath(t *testing.T) {
	allowLoopbackProviderTest(t)
	t.Setenv("REDIS_URL", "")
	svc, db := newMediaRecoveryTestService(t)
	var err error
	svc.coordinator, err = platform.NewCoordinator("sqlite")
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != "POST" || r.URL.Path != "/minimax/v2/video_generation" || r.Header.Get("Authorization") != "Bearer sk-ml-fixture" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if body["model"] != "MiniMax-H3" {
			t.Errorf("model=%v", body["model"])
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"task":{"id":"test-1","status":"succeeded","content":{"url":"data:video/mp4;base64,dmlkZW8="}}}`))
	}))
	defer upstream.Close()
	channel := model.ModelChannel{ID: "compshare-test", Scope: model.ChannelScopeSystem, Enabled: true, BaseURL: upstream.URL, APIKey: "sk-ml-fixture"}
	if err := db.Create(&channel).Error; err != nil {
		t.Fatal(err)
	}
	admin := &model.User{ID: "admin", Role: model.UserRoleAdmin}
	req := ChannelModelRequest{ModelKey: "MiniMax-H3", Capability: "video", Protocol: "compshare-minimax-video"}
	data, err := os.ReadFile("../../../scripts/provider-catalog/catalog.json")
	if err != nil {
		t.Fatal(err)
	}
	catalog, _, err := providercatalog.Parse(data, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, provider := range catalog.Providers {
		if provider.ID == "compshare" {
			req.CapabilityConfig, err = catalogCapabilityConfig(provider.Models[0], req.Protocol)
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	if req.CapabilityConfig == nil {
		t.Fatal("missing catalog profile")
	}
	if _, err := svc.TestAdminChannelModel(t.Context(), admin, channel.ID, req); err != nil {
		for cause := errors.Unwrap(err); cause != nil; cause = errors.Unwrap(cause) {
			t.Logf("cause: %v", cause)
		}
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("calls=%d", calls)
	}
}
