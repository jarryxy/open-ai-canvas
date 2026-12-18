package handler

import (
	"encoding/json"
	"github.com/gin-gonic/gin"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"yingce/backend/internal/auth"
	"yingce/backend/internal/database"
	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"
	"yingce/backend/internal/service"
)

func TestNarrationHTTPAuthenticationOwnershipAndConflict(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := database.Open(database.Config{Driver: "sqlite", DSN: ":memory:"})
	if err != nil {
		t.Fatal(err)
	}
	sql, _ := db.DB()
	sql.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sql.Close() })
	if err = database.MigrateSchema(db); err != nil {
		t.Fatal(err)
	}
	for _, v := range []any{&model.User{ID: "narration-user", Username: "narration-user", Role: model.UserRoleUser, Status: model.UserStatusActive}, &model.AuthSession{ID: "narration-session", UserID: "narration-user", TokenHash: auth.HashToken("test-token"), ExpiresAt: time.Now().Add(time.Hour)}, &model.NarrationProject{ID: "owned-project", UserID: "narration-user", Name: "作品"}, &model.NarrationEpisode{ID: "owned", ProjectID: "owned-project", UserID: "narration-user", Revision: 2, SRT: "1\n00:00:00,000 --> 00:00:01,000\n测试"}, &model.NarrationEpisode{ID: "foreign", UserID: "someone", Revision: 1}} {
		if err = db.Create(v).Error; err != nil {
			t.Fatal(err)
		}
	}
	svc := service.New(repository.New(db), t.TempDir())
	previous := runtimeService
	ConfigureRuntime(svc)
	t.Cleanup(func() { ConfigureRuntime(previous) })
	router := gin.New()
	RegisterNarrationRoutes(router.Group("/api"), svc)
	for _, path := range []string{"/episodes/owned/workflow", "/projects/owned-project/start", "/projects/owned-project/pause"} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("POST", "/api/narration"+path, nil))
		if w.Code != 404 {
			t.Fatalf("automatic route still registered: %s", path)
		}
	}
	for _, tc := range []struct {
		method, path, body string
		authenticated      bool
		status             int
		reason             string
	}{{"GET", "/episodes/owned", "", false, 401, ""}, {"GET", "/episodes/foreign", "", true, 404, "not_found"}, {"GET", "/episodes/missing", "", true, 404, "not_found"}, {"PATCH", "/episodes/owned", `{"revision":1,"title":"changed"}`, true, 409, ""}, {"POST", "/episodes/owned/srt", `{"revision":2,"fileName":"broken.srt","srt":"bad"}`, true, 400, ""},
		{"GET", "/projects/owned-project/workbench", "", false, 401, ""},
		{"GET", "/projects/owned-project/assets", "", false, 401, ""},
		{"GET", "/projects/owned-project/queue", "", false, 401, ""},
		{"GET", "/projects/foreign-project/queue?scope=history", "", true, 404, "not_found"},
		{"GET", "/projects/owned-project/queue", "", true, 200, ""},
		{"POST", "/projects/owned-project/assets/status", `{"ids":["a"]}`, false, 401, ""},
		{"POST", "/projects/foreign-project/assets/status", `{"ids":["a"]}`, true, 404, "not_found"},
		{"POST", "/projects/owned-project/assets/status", `{"ids":[]}`, true, 400, ""},
		{"POST", "/projects/owned-project/assets/status", `{"ids":["missing"]}`, true, 200, ""},
		{"GET", "/projects/foreign-project/assets", "", true, 404, "not_found"},
		{"POST", "/projects/foreign-project/assets", `{"action":"create","episodeId":"owned","asset":{"kind":"character","name":"test"}}`, true, 404, "not_found"},
		{"POST", "/projects/owned-project/assets/generate", `{"ids":[],"mode":"regenerate"}`, true, 400, ""},
		{"POST", "/projects/owned-project/assets/image-prompt", `{"asset":{"id":"missing"}}`, false, 401, ""},
		{"POST", "/projects/foreign-project/assets/image-prompt", `{"asset":{"id":"missing"}}`, true, 404, "not_found"},
		{"POST", "/projects/owned-project/assets/image-prompt", `{"asset":{"id":"missing"}}`, true, 400, ""},
		{"POST", "/episodes/owned/final", `{}`, false, 401, ""},
		{"POST", "/episodes/owned/review", `{}`, false, 401, ""},
		{"POST", "/episodes/foreign/review", `{"revision":1,"expectedStateHash":"hash","targetId":"shot","action":"confirm-prompt"}`, true, 404, "not_found"},
		{"POST", "/episodes/owned/review", `{"revision":2,"expectedStateHash":"stale","targetId":"shot","action":"confirm-prompt"}`, true, 409, ""},
		{"POST", "/episodes/owned/prompt-exports", "{}", false, 401, ""},
		{"GET", "/episodes/foreign/prompt-exports?kind=assets", "", true, 404, "not_found"},
		{"POST", "/episodes/owned/prompt-exports", `{"kind":"assets","revision":2}`, true, 200, ""},
		{"GET", "/episodes/owned/prompt-exports?kind=assets", "", true, 200, ""},
		{"GET", "/episodes/owned/prompt-exports/missing", "", true, 404, "not_found"},
		{"POST", "/episodes/owned/prompt-exports/missing/preview", "{}", true, 404, "not_found"},
		{"POST", "/episodes/owned/prompt-exports/missing/apply", "{}", true, 404, "not_found"},
		{"POST", "/episodes/owned/video-batches", `{}`, false, 401, ""},
		{"POST", "/episodes/foreign/video-batches", `{}`, true, 404, "not_found"},
		{"POST", "/episodes/owned/video-batches/batch/cancel", `{}`, true, 400, ""},
		{"POST", "/episodes/foreign/video-batches/batch/cancel", `{"all":true}`, true, 404, "not_found"},
		{"POST", "/episodes/owned/video-prepare", `{}`, false, 401, ""},
		{"POST", "/episodes/owned/prompt-rewrite-prepare", `{}`, false, 401, ""},
		{"POST", "/episodes/owned/prompt-rewrite-preview", `{}`, false, 401, ""},
		{"POST", "/episodes/foreign/prompt-rewrite-preview", `{"rewrite":{"targetId":"a","mode":"smart"}}`, true, 404, "not_found"},
		{"POST", "/episodes/foreign/prompt-rewrite-prepare", `{}`, true, 404, "not_found"},
		{"POST", "/episodes/owned/prompt-rewrite-prepare", `{"revision":2,"expectedStateHash":"stale","targetId":"shot"}`, true, 400, ""},
		{"POST", "/episodes/foreign/video-prepare", `{}`, true, 404, "not_found"},
		{"POST", "/episodes/owned/video-prepare", `{"revision":2,"kind":"video","targetId":"missing","expectedStateHash":"stale"}`, true, 400, ""},
		{"POST", "/episodes/owned/video-restore", `{}`, false, 401, ""},
		{"POST", "/episodes/foreign/video-restore", `{}`, true, 404, "not_found"},
		{"POST", "/episodes/foreign/final", `{}`, true, 404, "not_found"},
		{"POST", "/episodes/owned/final", `{}`, true, 400, ""},
		{"GET", "/projects/foreign-project/workbench", "", true, 404, "not_found"},
		{"GET", "/projects/owned-project/asset-batches", "", false, 401, ""},
		{"GET", "/projects/owned-project/asset-batches", "", true, 200, ""},
		{"GET", "/projects/foreign/asset-batches", "", true, 404, "not_found"},
		{"POST", "/projects/owned-project/asset-batches/preview", `{"ids":["missing"],"concurrency":2,"mode":"missing"}`, true, 200, ""},
		{"POST", "/projects/owned-project/asset-batches", `{"ids":["missing"],"concurrency":2,"mode":"missing"}`, true, 400, ""},
		{"POST", "/projects/owned-project/asset-batches/unknown/cancel", `{}`, true, 400, ""},
		{"POST", "/projects/owned-project/assets/a/cancel-generation", `{"taskId":"unknown"}`, true, 404, "not_found"},
		{"PATCH", "/projects/owned-project/settings", `{"expectedRevision":0,"settings":{"models":{},"concurrency":2}}`, true, 409, "narration_settings_revision_conflict"},
		{"POST", "/projects/owned-project/retry-failed", `{"expectedRevision":1,"scope":"unknown"}`, true, 400, ""},
	} {
		r := httptest.NewRequest(tc.method, "/api/narration"+tc.path, strings.NewReader(tc.body))
		r.Header.Set("Content-Type", "application/json")
		if tc.authenticated {
			r.AddCookie(&http.Cookie{Name: service.SessionCookieName, Value: "narration-session.test-token"})
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		var envelope struct {
			Code   int    `json:"code"`
			Reason string `json:"reason"`
			Msg    string `json:"msg"`
		}
		if err = json.Unmarshal(w.Body.Bytes(), &envelope); err != nil {
			t.Fatal(err)
		}
		if w.Code != tc.status || (tc.status == http.StatusOK) != (envelope.Code == 0) || (tc.status != http.StatusOK && envelope.Msg == "") || (tc.reason != "" && envelope.Reason != tc.reason) {
			t.Fatalf("%s %s: %d %s", tc.method, tc.path, w.Code, w.Body.String())
		}
	}
	t.Run("prepare a candidate without creating or saving a task", func(t *testing.T) {
		if err := db.Model(&model.NarrationEpisode{}).Where("id = ?", "owned").Update("state_json", `{"shots":[{"id":"shot","startMs":0,"endMs":1000,"cueIds":["cue-1"],"action":"抬眼","videoPrompt":"原稿"}]}`).Error; err != nil {
			t.Fatal(err)
		}
		d, err := svc.NarrationEpisode("narration-user", "owned")
		if err != nil {
			t.Fatal(err)
		}
		body, _ := json.Marshal(map[string]any{"revision": d.Episode.Revision, "expectedStateHash": d.StateHash, "targetId": "shot"})
		r := httptest.NewRequest(http.MethodPost, "/api/narration/episodes/owned/prompt-rewrite-prepare", strings.NewReader(string(body)))
		r.Header.Set("Content-Type", "application/json")
		r.AddCookie(&http.Cookie{Name: service.SessionCookieName, Value: "narration-session.test-token"})
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		var envelope struct {
			Code int               `json:"code"`
			Data map[string]string `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil || w.Code != 200 || envelope.Code != 0 || !strings.Contains(envelope.Data["prompt"], "抬眼") || envelope.Data["thinkingLevel"] != "auto" {
			t.Fatalf("prepare: %v %d %s", err, w.Code, w.Body.String())
		}
		current, err := svc.NarrationEpisode("narration-user", "owned")
		if err != nil || current.StateHash != d.StateHash || len(current.Tasks) != 0 {
			t.Fatalf("unexpected write on preview: %+v %v", current, err)
		}
	})
	t.Run("preview a redesign and adopt exactly once", func(t *testing.T) {
		e := &model.NarrationEpisode{ID: "linked", ProjectID: "owned-project", UserID: "narration-user", Revision: 1, SRT: "1\n00:00:00,000 --> 00:00:01,000\n抬眼", DurationMs: 1000,
			StateJSON: `{"shots":[{"id":"shot","startMs":0,"endMs":1000,"cueIds":["cue-1"],"action":"抬眼","videoPrompt":"原稿"}]}`}
		if err := db.Create(e).Error; err != nil {
			t.Fatal(err)
		}
		d, err := svc.NarrationEpisode("narration-user", e.ID)
		if err != nil {
			t.Fatal(err)
		}
		candidate := `{"frames":[{"startMs":0,"endMs":1000,"assetIds":[],"shotSize":"特写","action":"抬眼","imagePrompt":"眼神特写","camera":"固定","movement":"缓慢抬眼"}],"videoPrompt":"固定特写，缓慢抬眼。"}`
		send := func(method, suffix, result string, status int) {
			t.Helper()
			body, _ := json.Marshal(map[string]any{"revision": 1, "expectedStateHash": d.StateHash, "rewrite": map[string]string{"mode": "redesign", "targetId": "shot", "candidate": result}})
			r := httptest.NewRequest(method, "/api/narration/episodes/linked"+suffix, strings.NewReader(string(body)))
			r.Header.Set("Content-Type", "application/json")
			r.AddCookie(&http.Cookie{Name: service.SessionCookieName, Value: "narration-session.test-token"})
			w := httptest.NewRecorder()
			router.ServeHTTP(w, r)
			var envelope struct {
				Code int
				Msg  string
			}
			if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil || w.Code != status || (envelope.Code == 0) != (status == 200) || status != 200 && envelope.Msg == "" || status == 200 && !strings.Contains(w.Body.String(), "固定特写，缓慢抬眼。") {
				t.Fatalf("%s%s: %d %s", method, suffix, w.Code, w.Body.String())
			}
		}
		send("POST", "/prompt-rewrite-preview", candidate, 200)
		current, err := svc.NarrationEpisode("narration-user", e.ID)
		if err != nil || current.StateHash != d.StateHash || len(current.Tasks) != 0 {
			t.Fatal("preview changed episode or tasks")
		}
		send("PATCH", "", strings.Replace(candidate, `"frames"`, `"resourceId":"other","frames"`, 1), 400)
		send("PATCH", "", candidate, 200)
		send("PATCH", "", candidate, 409)
		current, err = svc.NarrationEpisode("narration-user", e.ID)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := json.Marshal(map[string]any{"revision": current.Episode.Revision, "expectedStateHash": current.StateHash, "targetId": "shot", "action": "restore-prompt"})
		r := httptest.NewRequest("POST", "/api/narration/episodes/linked/review", strings.NewReader(string(body)))
		r.Header.Set("Content-Type", "application/json")
		r.AddCookie(&http.Cookie{Name: service.SessionCookieName, Value: "narration-session.test-token"})
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		var restored struct {
			Code int
			Data struct {
				Shots []struct{ VideoPrompt string }
				Tasks []json.RawMessage
			}
		}
		if err := json.Unmarshal(w.Body.Bytes(), &restored); err != nil || w.Code != 200 || restored.Code != 0 || len(restored.Data.Shots) != 1 || restored.Data.Shots[0].VideoPrompt != "原稿" || len(restored.Data.Tasks) != 0 {
			t.Fatalf("restore: %d %s", w.Code, w.Body.String())
		}
	})
	t.Run("final persistence round trip", func(t *testing.T) {
		for _, id := range []string{"shot-video", "saved-final"} {
			if err := db.Create(&model.Resource{ID: id, UserID: "narration-user", Kind: "video", Status: model.ResourceStatusReady, MimeType: "video/mp4", DurationMs: 1000}).Error; err != nil {
				t.Fatal(err)
			}
		}
		if err := db.Model(&model.NarrationEpisode{}).Where("id = ?", "owned").Updates(map[string]any{"duration_ms": 1000, "state_json": `{"cut":{"captions":true},"shots":[{"id":"shot","startMs":0,"endMs":1000,"resourceId":"shot-video"}]}`}).Error; err != nil {
			t.Fatal(err)
		}
		detail, err := svc.NarrationEpisode("narration-user", "owned")
		if err != nil {
			t.Fatal(err)
		}
		body, err := json.Marshal(map[string]any{"resourceId": "saved-final", "renderHash": detail.RenderHash, "expectedStateHash": detail.StateHash, "source": "storyboard", "durationMs": 1000})
		if err != nil {
			t.Fatal(err)
		}
		for _, method := range []string{http.MethodPost, http.MethodPost, http.MethodGet} {
			path := "/api/narration/episodes/owned"
			if method == http.MethodPost {
				path += "/final"
			}
			r := httptest.NewRequest(method, path, strings.NewReader(string(body)))
			r.Header.Set("Content-Type", "application/json")
			r.AddCookie(&http.Cookie{Name: service.SessionCookieName, Value: "narration-session.test-token"})
			w := httptest.NewRecorder()
			router.ServeHTTP(w, r)
			var response struct {
				Code int `json:"code"`
				Data struct {
					Final *struct {
						ResourceID string `json:"resourceId"`
						RenderHash string `json:"renderHash"`
					} `json:"final"`
					RenderHash string `json:"renderHash"`
					FinalStale bool   `json:"finalStale"`
				} `json:"data"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			if w.Code != 200 || response.Code != 0 || response.Data.Final == nil || response.Data.Final.ResourceID != "saved-final" || response.Data.FinalStale || response.Data.Final.RenderHash != response.Data.RenderHash {
				t.Fatalf("%s final round trip: %d %s", method, w.Code, w.Body.String())
			}
		}
		detail, err = svc.NarrationEpisode("narration-user", "owned")
		if err != nil {
			t.Fatal(err)
		}
		if err = db.Create(&model.Resource{ID: "timeline", UserID: "narration-user", Kind: "video", Status: model.ResourceStatusReady, MimeType: "video/mp4", DurationMs: 2500}).Error; err != nil {
			t.Fatal(err)
		}
		for _, test := range []struct {
			state  string
			status int
		}{{strings.Repeat("0", 64), 409}, {detail.StateHash, 200}, {detail.StateHash, 200}} {
			body, err := json.Marshal(map[string]any{"resourceId": "timeline", "source": "timeline", "durationMs": 2500, "renderHash": detail.RenderHash, "expectedStateHash": test.state})
			if err != nil {
				t.Fatal(err)
			}
			r := httptest.NewRequest(http.MethodPost, "/api/narration/episodes/owned/final", strings.NewReader(string(body)))
			r.Header.Set("Content-Type", "application/json")
			r.AddCookie(&http.Cookie{Name: service.SessionCookieName, Value: "narration-session.test-token"})
			w := httptest.NewRecorder()
			router.ServeHTTP(w, r)
			var response struct {
				Code   int    `json:"code"`
				Reason string `json:"reason"`
				Data   struct {
					Final *struct {
						ResourceID string `json:"resourceId"`
						Source     string `json:"source"`
						DurationMs int64  `json:"durationMs"`
					} `json:"final"`
					Cut map[string]any `json:"cut"`
				} `json:"data"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil || w.Code != test.status {
				t.Fatalf("timeline response: %d %s", w.Code, w.Body.String())
			}
			if test.status == 409 {
				if response.Code != 409 || response.Reason != "narration_render_conflict" {
					t.Fatalf("conflict: %s", w.Body.String())
				}
			} else if f := response.Data.Final; response.Code != 0 || f == nil || f.ResourceID != "timeline" || f.Source != "timeline" || f.DurationMs != 2500 || response.Data.Cut["captions"] != true {
				t.Fatalf("timeline binding: %s", w.Body.String())
			}
		}
	})
}
