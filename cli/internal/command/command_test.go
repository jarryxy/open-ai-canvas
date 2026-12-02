package command

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"yingce/cli/internal/auth"
	"yingce/cli/internal/client"
	"yingce/cli/internal/state"
)

func testApp(t *testing.T, handler http.HandlerFunc) *App {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	t.Setenv("YINGCE_STATE_DIR", t.TempDir())
	a, e := parse([]string{"canvas", "create", "--server", server.URL, "--allow-local-http", "--credential-store", "file", "--operation-id", "op_test"})
	if e != nil {
		t.Fatal(e)
	}
	app, e := newApp(context.Background(), a, &bytes.Buffer{}, &bytes.Buffer{}, "test")
	if e != nil {
		t.Fatal(e)
	}
	e = app.vault.Save(app.ctx, auth.Credentials{AccessToken: "secret", RefreshToken: "refresh", ExpiresAt: time.Now().Add(time.Hour), Subject: "user1"})
	if e != nil {
		t.Fatal(e)
	}
	return app
}
func okResponse(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"code": 0, "msg": "ok", "data": v})
}

func TestMoneyIsExact(t *testing.T) {
	cases := map[string]string{"0": "0", "12.50": "12500000", "0.000001": "1", "9007199254.740993": "9007199254740993"}
	for raw, want := range cases {
		got, e := microcredits(raw)
		if e != nil || got != want {
			t.Fatal(raw, got, e)
		}
	}
	for _, raw := range []string{"-1", "NaN", "1e3", "1.0000001", "", ".5", "9223372036854.775808"} {
		if _, e := microcredits(raw); e == nil {
			t.Fatal("accepted", raw)
		}
	}
}
func TestJournalUnknownResumeKeepsIdentity(t *testing.T) {
	calls := 0
	var ids []string
	app := testApp(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			w.WriteHeader(404)
			json.NewEncoder(w).Encode(map[string]any{"code": 404, "reason": "not_found", "msg": "not found", "data": nil})
			return
		}
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		ids = append(ids, body["operationId"].(string))
		calls++
		if calls == 1 {
			connection, _, _ := w.(http.Hijacker).Hijack()
			connection.Close()
			return
		}
		okResponse(w, map[string]any{"operationId": body["operationId"], "id": "canvas1"})
	})
	_, e := app.write("POST", "/api/external/canvases", map[string]any{"title": "draft"})
	if client.AsError(e).ExitCode() != 8 {
		t.Fatal(e)
	}
	j, e := app.store.Journal("op_test")
	if e != nil || j.Stage != "unknown" {
		t.Fatal(j, e)
	}
	app.args.Words = []string{"operation", "resume", "op_test"}
	if _, e = app.operationCommand(); e != nil {
		t.Fatal(e)
	}
	if calls != 2 || ids[0] != ids[1] {
		t.Fatal(ids)
	}
	if _, e = app.write("POST", "/api/external/canvases", map[string]any{"title": "changed"}); client.AsError(e).ExitCode() != 5 {
		t.Fatal(e)
	}
}
func TestRefreshSerializedAndSecretNotOutput(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	app := testApp(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls++
		mu.Unlock()
		okResponse(w, map[string]any{"accessToken": "next-secret", "refreshToken": "next-refresh", "expiresAt": time.Now().Add(time.Hour), "refreshExpiresAt": time.Now().Add(24 * time.Hour), "grantId": "grant"})
	})
	if e := app.vault.Save(app.ctx, auth.Credentials{AccessToken: "old", RefreshToken: "refresh", ExpiresAt: time.Now().Add(-time.Minute), Subject: "user1"}); e != nil {
		t.Fatal(e)
	}
	errors := make(chan error, 4)
	for i := 0; i < 4; i++ {
		go func() { _, e := app.token(context.Background()); errors <- e }()
	}
	for i := 0; i < 4; i++ {
		if e := <-errors; e != nil {
			t.Fatal(e)
		}
	}
	if calls != 1 {
		t.Fatal("multiple refreshes", calls)
	}
	entries, e := os.ReadDir(app.store.Root)
	if e != nil {
		t.Fatal(e)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			info, _ := entry.Info()
			if info.Mode().Perm() != 0600 {
				t.Fatal("unsafe credential mode", info.Mode())
			}
		}
	}
}
func TestTaskTimeoutDoesNotCancel(t *testing.T) {
	posts := 0
	app := testApp(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			posts++
		}
		okResponse(w, map[string]any{"id": "t", "status": "running"})
	})
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	app.ctx = ctx
	app.args.Words = []string{"task", "wait", "t"}
	if _, e := app.taskCommand(); e != context.DeadlineExceeded {
		t.Fatal(e)
	}
	if posts != 0 {
		t.Fatal("wait cancelled or re-created task")
	}
}
func TestOutputDoesNotEchoSecrets(t *testing.T) {
	var out, errout bytes.Buffer
	code := Run(context.Background(), []string{"generation", "submit", "--api-key", "secret"}, &out, &errout, "test")
	if code != 2 {
		t.Fatal(code)
	}
	if bytes.Contains(out.Bytes(), []byte("secret")) {
		t.Fatal("secret leaked")
	}
	var v map[string]any
	if json.Unmarshal(out.Bytes(), &v) != nil || v["ok"] != false {
		t.Fatal(out.String())
	}
}
func TestDownloadResumesAndRefusesOverwrite(t *testing.T) {
	content := []byte("abcdef")
	hash := state.Hash(content)
	ranges := 0
	app := testApp(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/external/resources/r1" {
			okResponse(w, map[string]any{"id": "r1", "size": 6, "sha256": hash})
			return
		}
		if r.Header.Get("Range") == "bytes=3-" {
			ranges++
			w.Header().Set("Content-Range", "bytes 3-5/6")
			w.WriteHeader(206)
			w.Write(content[3:])
			return
		}
		w.Write(content)
	})
	path := filepath.Join(t.TempDir(), "result.bin")
	if e := os.WriteFile(path+".part", content[:3], 0600); e != nil {
		t.Fatal(e)
	}
	if e := state.WriteJSON(path+".part.json", downloadMeta{Server: app.server, ResourceID: "r1", SHA256: hash, Size: 6}, 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := app.download("r1", path); e != nil {
		t.Fatal(e)
	}
	if ranges != 1 {
		t.Fatal("range not used")
	}
	got, _ := os.ReadFile(path)
	if !bytes.Equal(got, content) {
		t.Fatal(string(got))
	}
	if e := os.WriteFile(path, []byte("other"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := app.download("r1", path); e == nil {
		t.Fatal("overwrote existing content")
	}
}

func TestGenerationDirectSubmitWithoutQuoteOrBudget(t *testing.T) {
	calls := 0
	app := testApp(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/api/external/generations" {
			t.Errorf("unexpected endpoint %s", r.URL.Path)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["nodeId"] != "node1" || body["canvasId"] != "canvas1" || body["quoteId"] != nil || body["maxChargeMicrocredits"] != nil {
			t.Errorf("body: %+v", body)
		}
		okResponse(w, map[string]any{"taskId": "task1"})
	})
	app.args.Words = []string{"generation", "submit"}
	app.args.Flags["node"] = "node1"
	app.canvas = "canvas1"
	if _, err := app.generationCommand(); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("calls=%d", calls)
	}
	app.args.Words = []string{"generation", "quote"}
	if _, err := app.generationCommand(); err == nil {
		t.Fatal("retired quote command accepted")
	}
}
