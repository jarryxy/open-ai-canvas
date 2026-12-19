package handler

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"github.com/gin-gonic/gin"
	"io"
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
	if err != nil || len(zr.File) != 7 {
		t.Fatalf("archive: %v", err)
	}
	// 预览后的表单下载必须携带同一组镜头音量，且不能借用旧指纹。
	const sourceVolumes = `{"shot":{"resourceId":"video","volume":0.45}}`
	fields.Set("sourceVolumes", sourceVolumes)
	if changed := request("jianying-draft", "application/x-www-form-urlencoded", fields.Encode(), true); changed.Code != 409 {
		t.Fatalf("changed source volume accepted: %d", changed.Code)
	}
	out = request("jianying-draft/preview", "application/json", `{"draftRoot":"/Users/editor/Drafts","captions":true,"sourceVolumes":`+sourceVolumes+`}`, true)
	if err = json.Unmarshal(out.Body.Bytes(), &preview); err != nil || out.Code != 200 || !strings.Contains(out.Body.String(), `"volume":0.45`) {
		t.Fatalf("volume preview: %d %s", out.Code, out.Body.String())
	}
	fields.Set("revision", preview.Data.Revision)
	if mixed := request("jianying-draft", "application/x-www-form-urlencoded", fields.Encode(), true); mixed.Code != 200 || mixed.Header().Get("Content-Type") != "application/zip" {
		t.Fatalf("volume form: %d %s", mixed.Code, mixed.Body.String())
	}
	for _, invalid := range []string{"{", `{"shot":{"resourceId":"video","volume":1.1}}`} {
		fields.Set("sourceVolumes", invalid)
		if rejected := request("jianying-draft", "application/x-www-form-urlencoded", fields.Encode(), true); rejected.Code != 400 {
			t.Fatalf("invalid source volume accepted: %d", rejected.Code)
		}
	}
	fields.Del("sourceVolumes")
	// 缺段单独确认，保留的字幕按实际片段长度重新定位，不沿用前一个空槽。
	if err = db.Model(&model.NarrationEpisode{}).Where("id = ?", "episode").Updates(map[string]any{
		"duration_ms": 3000,
		"srt":         "1\n00:00:00,000 --> 00:00:01,000\n跳过\n\n2\n00:00:01,500 --> 00:00:02,500\n保留",
		"state_json":  `{"shots":[{"id":"missing","startMs":0,"endMs":1000},{"id":"shot","startMs":1000,"endMs":3000,"resourceId":"video"}]}`,
	}).Error; err != nil {
		t.Fatal(err)
	}
	fields.Set("mode", "rough")
	out = request("jianying-draft/preview", "application/json", `{"draftRoot":"/Users/editor/Drafts","mode":"rough","captions":true}`, true)
	if err = json.Unmarshal(out.Body.Bytes(), &preview); err != nil || out.Code != 200 || !strings.Contains(out.Body.String(), `"missingSegments":1`) {
		t.Fatalf("partial preview: %d %s", out.Code, out.Body.String())
	}
	fields.Set("revision", preview.Data.Revision)
	out = request("jianying-draft", "application/x-www-form-urlencoded", fields.Encode(), true)
	if out.Code != 400 || !strings.Contains(out.Body.String(), `"code":400`) {
		t.Fatalf("unconfirmed skip: %d %s", out.Code, out.Body.String())
	}
	fields.Set("allowIncomplete", "1")
	out = request("jianying-draft", "application/x-www-form-urlencoded", fields.Encode(), true)
	zr, err = zip.NewReader(bytes.NewReader(out.Body.Bytes()), int64(out.Body.Len()))
	if err != nil || out.Code != 200 {
		t.Fatalf("confirmed skip: %d %v", out.Code, err)
	}
	var subtitles string
	for _, file := range zr.File {
		if filepath.Base(file.Name) != "文案字幕.srt" {
			continue
		}
		r, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		subtitles = string(data)
	}
	if !strings.Contains(subtitles, "00:00:00,250 --> 00:00:00,750") || !strings.Contains(subtitles, "保留") || strings.Contains(subtitles, "跳过") {
		t.Fatalf("unexpected draft captions: %s", subtitles)
	}
}
