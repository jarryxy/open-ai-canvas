package app

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNarrationJianyingServerPreviewAndArchive(t *testing.T) {
	s, db, d, _ := narrationReadyFinal(t)
	s.dataDir = t.TempDir()
	if err := os.MkdirAll(filepath.Join(s.dataDir, "resources"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.dataDir, "resources", "video.mp4"), []byte("original-video"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := db.Table("resources").Where("id = ?", "shot-video").Updates(map[string]any{"provider": "local", "object_key": "video.mp4", "size": 14, "duration_ms": 5000}).Error; err != nil {
		t.Fatal(err)
	}
	state := narrationState(d.Episode)
	state.Shots[0].SourceInMs = 800
	state.VideoTakes = map[string][]NarrationVideoTake{"shot": {{ResourceID: "shot-video", ContentDurationMs: 2700}}}
	state.Shots[0].AssetsStale = true
	if err := db.Model(d.Episode).Update("state_json", narrationJSON(state)).Error; err != nil {
		t.Fatal(err)
	}
	req := NarrationJianyingDraftRequest{DraftRoot: "/Users/editor/Drafts", Captions: true}
	preview, err := s.PreviewNarrationJianyingDraft("owner", d.Episode.ID, req)
	if err != nil {
		t.Fatal(err)
	}
	if preview.AvailableSegments != 1 || preview.StaleSegments != 1 || preview.MediaBytes != 14 {
		t.Fatalf("preview: %+v", preview)
	}
	if _, err = s.PrepareNarrationJianyingDraft("owner", d.Episode.ID, req); err == nil {
		t.Fatal("unchecked export accepted")
	}
	req.Revision = preview.Revision
	if _, err = s.PrepareNarrationJianyingDraft("owner", d.Episode.ID, req); err == nil {
		t.Fatal("unconfirmed stale accepted")
	}
	req.AllowStale = true
	archive, err := s.PrepareNarrationJianyingDraft("owner", d.Episode.ID, req)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err = s.WriteNarrationArchive(context.Background(), "owner", archive, &out); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	for _, f := range zr.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		files[filepath.Base(f.Name)] = data
	}
	if string(files["001.mp4"]) != "original-video" {
		t.Fatal("source bytes changed")
	}
	if !bytes.Equal(files["draft_content.json"], files["draft_info.json"]) {
		t.Fatal("draft_info missing")
	}
	if !strings.Contains(string(files["文案字幕.srt"]), "00:00:02,700") {
		t.Fatal("SRT timing changed")
	}
	var doc map[string]any
	if err = json.Unmarshal(files["draft_content.json"], &doc); err != nil {
		t.Fatal(err)
	}
	clip := doc["tracks"].([]any)[0].(map[string]any)["segments"].([]any)[0].(map[string]any)
	if clip["volume"] != float64(1) || clip["source_timerange"].(map[string]any)["start"] != float64(800000) {
		t.Fatalf("clip: %+v", clip)
	}
	if _, err = s.PreviewNarrationJianyingDraft("other", d.Episode.ID, req); err == nil {
		t.Fatal("foreign export accepted")
	}
	changed := req
	changed.Captions = false
	if _, err = s.PrepareNarrationJianyingDraft("owner", d.Episode.ID, changed); err == nil {
		t.Fatal("changed options accepted")
	}
	if err = db.Table("resources").Where("id = ?", "shot-video").Update("e_tag", "changed").Error; err != nil {
		t.Fatal(err)
	}
	if _, err = s.PrepareNarrationJianyingDraft("owner", d.Episode.ID, req); err == nil {
		t.Fatal("changed resource accepted")
	}
	if err = os.Remove(filepath.Join(s.dataDir, "resources", "video.mp4")); err != nil {
		t.Fatal(err)
	}
	missing, err := s.PreviewNarrationJianyingDraft("owner", d.Episode.ID, req)
	if err != nil || missing.MissingSegments != 1 {
		t.Fatalf("missing: %+v %v", missing, err)
	}
	req.Revision = missing.Revision
	if _, err = s.PrepareNarrationJianyingDraft("owner", d.Episode.ID, req); err == nil {
		t.Fatal("missing export accepted")
	}
	if err = s.WriteNarrationArchive(context.Background(), "owner", archive, &bytes.Buffer{}); err == nil {
		t.Fatal("missing source during streaming accepted")
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if err = s.WriteNarrationArchive(canceled, "owner", archive, &bytes.Buffer{}); err == nil {
		t.Fatal("canceled archive accepted")
	}
}
