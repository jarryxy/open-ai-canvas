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

	"yingce/backend/internal/narration"
)

func TestNarrationFormalDeliveryKeepsCrossCutCueAndRejectsPartial(t *testing.T) {
	s, db, d, _ := narrationReadyFinal(t)
	s.dataDir = t.TempDir()
	if err := os.MkdirAll(filepath.Join(s.dataDir, "resources"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.dataDir, "resources", "video.mp4"), []byte("source"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := db.Table("resources").Where("id = ?", "shot-video").Updates(map[string]any{"provider": "local", "object_key": "video.mp4", "size": 6, "duration_ms": 5000}).Error; err != nil {
		t.Fatal(err)
	}
	const original = "7\r\n00:00:00,300 --> 00:00:02,700\r\n跨镜字幕\r\n第二行\r\n"
	state := narrationState(d.Episode)
	state.Shots = []narration.Shot{{ID: "a", EndMs: 1200, ResourceID: "shot-video", SourceInMs: 500}, {ID: "b", StartMs: 1200, EndMs: 2700, ResourceID: "shot-video", SourceInMs: 2000}}
	save := func() {
		t.Helper()
		if err := db.Model(d.Episode).Updates(map[string]any{"srt": original, "state_json": narrationJSON(state)}).Error; err != nil {
			t.Fatal(err)
		}
	}
	save()
	req := NarrationJianyingDraftRequest{DraftRoot: "/Users/editor/Drafts", Captions: true}
	plan, err := s.planNarrationJianyingDraft("owner", d.Episode.ID, req)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Preview.Mode != "formal" || plan.Preview.DurationMs != 2700 || len(plan.Captions) != 1 || plan.Captions[0].StartUs != 300000 || plan.Captions[0].DurationUs != 2400000 || plan.Media[1].Clip.DurationUs != 1500000 {
		t.Fatalf("retimed draft: %+v", plan)
	}
	req.Revision = plan.Preview.Revision
	if plan.Preview.Segments[0].Volume != 0 {
		t.Fatal("silent storyboard should default to muted originals")
	}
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
	files := map[string]string{}
	for _, f := range zr.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		files[filepath.Base(f.Name)] = string(b)
	}
	if files["文案字幕.srt"] != original || !strings.Contains(files["逐镜剪辑清单.txt"], "草稿 1200–2700  素材取用 2000–3500") {
		t.Fatal("original subtitle or edit list changed")
	}
	req.Mode = "rough"
	if _, err = s.PrepareNarrationJianyingDraft("owner", d.Episode.ID, req); err == nil {
		t.Fatal("formal revision reused for rough draft")
	}
	req.Mode = "formal"
	req.Captions = false
	req.AllowIncomplete = true
	state.Shots[1].SourceInMs = 3501
	save()
	preview, err := s.PreviewNarrationJianyingDraft("owner", d.Episode.ID, req)
	if err != nil || preview.MissingSegments != 1 || preview.CaptionCount != 0 {
		t.Fatalf("missing short segment: %+v %v", preview, err)
	}
	req.Revision = preview.Revision
	if _, err = s.PrepareNarrationJianyingDraft("owner", d.Episode.ID, req); err == nil {
		t.Fatal("formal partial download accepted")
	}
	state.Shots[1].StartMs++
	save()
	if _, err = s.PreviewNarrationJianyingDraft("owner", d.Episode.ID, req); err == nil {
		t.Fatal("timeline gap accepted without captions")
	}
}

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
	state.Shots[0].VideoReviewHash = "unconfirmed"
	state.Shots[0].AssetsStale = true
	if err := db.Model(d.Episode).Update("state_json", narrationJSON(state)).Error; err != nil {
		t.Fatal(err)
	}
	p, err := s.narrationOwnedProject("owner", d.Episode.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	p.Settings.SoundMode = narrationAudible
	if err = s.repo.SaveNarrationProject(p); err != nil {
		t.Fatal(err)
	}
	req := NarrationJianyingDraftRequest{DraftRoot: "/Users/editor/Drafts", Captions: true}
	preview, err := s.PreviewNarrationJianyingDraft("owner", d.Episode.ID, req)
	if err != nil || preview.Segments[0].Volume != 1 {
		t.Fatal("audible storyboard should retain sound", err)
	}
	if err = json.Unmarshal([]byte(`{"sourceVolumes":{"shot":{"resourceId":"shot-video","volume":0.45}}}`), &req); err != nil {
		t.Fatal(err)
	}
	mixed, err := s.PreviewNarrationJianyingDraft("owner", d.Episode.ID, req)
	if err != nil || mixed.Revision == preview.Revision || mixed.Segments[0].Volume != 0.45 {
		t.Fatal("mix did not affect export or revision", err)
	}
	preview = mixed
	if preview.AvailableSegments != 1 || preview.StaleSegments != 1 || preview.MediaBytes != 14 {
		t.Fatalf("preview: %+v", preview)
	}
	state.Shots[0].PreviousPrompt = "保留的历史正文"
	if err := db.Model(d.Episode).Update("state_json", narrationJSON(state)).Error; err != nil {
		t.Fatal(err)
	}
	same, err := s.PreviewNarrationJianyingDraft("owner", d.Episode.ID, req)
	if err != nil || same.Revision != preview.Revision {
		t.Fatal("prompt history invalidated an unchanged export", err)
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
	if clip["volume"] != float64(0.45) || clip["source_timerange"].(map[string]any)["start"] != float64(800000) {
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
