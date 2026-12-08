package handler

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"github.com/gin-gonic/gin"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"yingce/backend/internal/auth"
	"yingce/backend/internal/database"
	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"
	"yingce/backend/internal/service"
)

func TestNarrationJianyingPreviewAndDownloadHTTP(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := database.Open(database.Config{Driver: "sqlite", DSN: ":memory:"})
	if err != nil {
		t.Fatal(err)
	}
	conn, _ := db.DB()
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { conn.Close() })
	if err = database.MigrateSchema(db); err != nil {
		t.Fatal(err)
	}
	for _, record := range []any{
		&model.User{ID: "owner", Username: "owner", Role: model.UserRoleUser, Status: model.UserStatusActive},
		&model.AuthSession{ID: "session", UserID: "owner", TokenHash: auth.HashToken("token"), ExpiresAt: time.Now().Add(time.Hour)},
		&model.NarrationProject{ID: "project", UserID: "owner", Name: "作品", AspectRatio: "9:16"},
		&model.NarrationEpisode{ID: "episode", ProjectID: "project", UserID: "owner", Title: "第一集", DurationMs: 1000, SRT: "1\n00:00:00,000 --> 00:00:01,000\n测试", StateJSON: `{"shots":[{"id":"shot","startMs":0,"endMs":1000,"resourceId":"video"}]}`},
		&model.Resource{ID: "video", UserID: "owner", Kind: "video", Status: model.ResourceStatusReady, Provider: "local", ObjectKey: "video.mp4", MimeType: "video/mp4", Size: 5, DurationMs: 1000},
	} {
		if err = db.Create(record).Error; err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	if err = os.MkdirAll(filepath.Join(dir, "resources"), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "resources", "video.mp4"), []byte("video"), 0600); err != nil {
		t.Fatal(err)
	}
	svc := service.New(repository.New(db), dir)
	router := gin.New()
	RegisterNarrationRoutes(router.Group("/api"), svc)
	request := func(path, kind, body string, signed bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/api/narration/episodes/episode/"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", kind)
		if signed {
			req.AddCookie(&http.Cookie{Name: service.SessionCookieName, Value: "session.token"})
		}
		out := httptest.NewRecorder()
		router.ServeHTTP(out, req)
		return out
	}
	if out := request("jianying-draft/preview", "application/json", `{"draftRoot":"/Users/editor/Drafts","captions":true}`, false); out.Code != 401 {
		t.Fatalf("auth: %d", out.Code)
	}
	out := request("jianying-draft/preview", "application/json", `{"draftRoot":"/Users/editor/Drafts","captions":true}`, true)
	if out.Code != 200 {
		t.Fatalf("preview: %d %s", out.Code, out.Body.String())
	}
	var preview struct {
		Code int `json:"code"`
		Data struct {
			Revision string `json:"revision"`
		} `json:"data"`
	}
	if err = json.Unmarshal(out.Body.Bytes(), &preview); err != nil {
		t.Fatal(err)
	}
	if preview.Code != 0 || preview.Data.Revision == "" {
		t.Fatalf("preview: %+v", preview)
	}
	fields := url.Values{"draftRoot": {"/Users/editor/Drafts"}, "captions": {"1"}, "revision": {"invalid"}}
	out = request("jianying-draft", "application/x-www-form-urlencoded", fields.Encode(), true)
	if out.Code != 409 || !strings.Contains(out.Body.String(), `"code":409`) {
		t.Fatalf("conflict: %d %s", out.Code, out.Body.String())
	}
	fields.Set("revision", preview.Data.Revision)
	out = request("jianying-draft", "application/x-www-form-urlencoded", fields.Encode(), true)
	if out.Code != 200 || out.Header().Get("Content-Type") != "application/zip" || !strings.Contains(out.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("zip: %d %s", out.Code, out.Body.String())
	}
	zr, err := zip.NewReader(bytes.NewReader(out.Body.Bytes()), int64(out.Body.Len()))
	if err != nil || len(zr.File) != 6 {
		t.Fatalf("archive: %v", err)
	}
}
