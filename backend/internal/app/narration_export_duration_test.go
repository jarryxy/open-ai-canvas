package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
)

func TestNarrationExportDurationProvenance(t *testing.T) {
	s, db := narrationTestService(t)
	if err := db.AutoMigrate(&model.ApiCallLog{}); err != nil {
		t.Fatal(err)
	}
	task := model.Task{ID: "task", UserID: "owner", Type: "canvas_video", Status: model.TaskStatusSucceeded, ProviderRequestID: "upstream", ResultJSON: `{"video":{"resourceId":"video"}}`}
	log := model.ApiCallLog{ID: "create", UserID: "owner", TaskID: "task", ProviderRequestID: "upstream", Capability: "video", RequestKind: "create", Status: model.ApiCallStatusSucceeded, StatusCode: 200, VideoSeconds: 6}
	if err := db.Create(&task).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&log).Error; err != nil {
		t.Fatal(err)
	}
	resource := &model.Resource{ID: "video", UserID: "owner"}
	take := NarrationVideoTake{ResourceID: "video", TaskID: "task", Source: "generated"}
	check := func(user string, r *model.Resource, take NarrationVideoTake, want int64, estimated bool) {
		t.Helper()
		ms, est, err := s.narrationExportDuration(user, r, []NarrationVideoTake{take})
		if err != nil || ms != want || est != estimated {
			t.Fatalf("duration=(%d,%v,%v), want=(%d,%v)", ms, est, err, want, estimated)
		}
	}
	check("owner", resource, take, 6000, true)
	measured := *resource
	measured.DurationMs = 5000
	check("owner", &measured, take, 5000, false)
	wrong := take
	wrong.ResourceID = "other-video"
	check("owner", resource, wrong, 0, false)
	wrong = take
	wrong.Source = "uploaded"
	check("owner", resource, wrong, 0, false)
	check("other", resource, take, 0, false)
	for _, patch := range []map[string]any{{"status": model.TaskStatusFailed}, {"result_json": `{"video":{"resourceId":"different"}}`}, {"provider_request_id": "different"}} {
		if err := db.Model(&model.Task{}).Where("id = ?", task.ID).Updates(patch).Error; err != nil {
			t.Fatal(err)
		}
		check("owner", resource, take, 0, false)
		if err := db.Model(&model.Task{}).Where("id = ?", task.ID).Updates(map[string]any{"status": model.TaskStatusSucceeded, "result_json": task.ResultJSON, "provider_request_id": "upstream"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	conflicting := log
	conflicting.ID = "conflict"
	conflicting.VideoSeconds = 8
	if err := db.Create(&conflicting).Error; err != nil {
		t.Fatal(err)
	}
	check("owner", resource, take, 0, false)
}

func TestNarrationJianyingMissingDurationUsesGenerationRecord(t *testing.T) {
	s, db, d, _ := narrationReadyFinal(t)
	s.dataDir = t.TempDir()
	if err := db.AutoMigrate(&model.ApiCallLog{}); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(s.dataDir, "resources"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.dataDir, "resources", "video.mp4"), []byte("video"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := db.Table("resources").Where("id = ?", "shot-video").Updates(map[string]any{"provider": "local", "object_key": "video.mp4", "size": 5, "duration_ms": 0}).Error; err != nil {
		t.Fatal(err)
	}
	state := narrationState(d.Episode)
	state.Shots[0] = narration.WithoutReview(state.Shots[0])
	state.Shots[0].EndMs = 5407
	state.Shots[0].Frames[0].EndMs = 5407
	state.VideoTakes = map[string][]NarrationVideoTake{"shot": {{ResourceID: "shot-video", TaskID: "task", Source: "generated", ContentDurationMs: 5407}}}
	if err := db.Model(d.Episode).Updates(map[string]any{"duration_ms": 5407, "srt": "1\n00:00:00,000 --> 00:00:05,407\n测试", "state_json": narrationJSON(state)}).Error; err != nil {
		t.Fatal(err)
	}
	for _, row := range []any{&model.Task{ID: "task", UserID: "owner", Type: "canvas_video", Status: model.TaskStatusSucceeded, ProviderRequestID: "upstream", ResultJSON: `{"video":{"resourceId":"shot-video"}}`}, &model.ApiCallLog{ID: "create", UserID: "owner", TaskID: "task", ProviderRequestID: "upstream", Capability: "video", RequestKind: "create", Status: model.ApiCallStatusSucceeded, StatusCode: 200, VideoSeconds: 6}} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	req := NarrationJianyingDraftRequest{DraftRoot: "/Users/editor/Drafts"}
	p, err := s.PreviewNarrationJianyingDraft("owner", d.Episode.ID, req)
	if err != nil {
		t.Fatal(err)
	}
	if p.AvailableSegments != 1 || !p.Segments[0].DurationEstimated || p.Segments[0].SourceDurationMs != 6000 || len(p.Warnings) == 0 {
		t.Fatalf("preview: %+v", p)
	}
	req.Revision = p.Revision
	plan, err := s.planNarrationJianyingDraft("owner", d.Episode.ID, req)
	if err != nil || plan.Media[0].Clip.SourceDurationUs != 6000000 || plan.Media[0].Clip.DurationUs != 5407000 {
		t.Fatalf("draft duration: %+v %v", plan, err)
	}
	archive, err := s.PrepareNarrationJianyingDraft("owner", d.Episode.ID, req)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, entry := range archive.entries {
		if strings.HasSuffix(entry.path, "导入说明.txt") && strings.Contains(string(entry.data), "估算") {
			found = true
		}
	}
	if !found {
		t.Fatal("estimate warning absent from archive")
	}
	r, err := s.repo.ResourceForUser("owner", "shot-video")
	if err != nil || r.DurationMs != 0 {
		t.Fatal("estimate was persisted as measured duration")
	}
	if err := db.Model(&model.ApiCallLog{}).Where("id = ?", "create").Update("video_seconds", 7).Error; err != nil {
		t.Fatal(err)
	}
	if _, err = s.PrepareNarrationJianyingDraft("owner", d.Episode.ID, req); err == nil {
		t.Fatal("changed estimate accepted with old revision")
	}
	if err := db.Table("resources").Where("id = ?", "shot-video").Update("duration_ms", 5000).Error; err != nil {
		t.Fatal(err)
	}
	p, err = s.PreviewNarrationJianyingDraft("owner", d.Episode.ID, req)
	if err != nil || p.MissingSegments != 1 || !strings.Contains(p.Segments[0].Reason, "时长不足") {
		t.Fatalf("formal draft must flag a short clip: %+v %v", p, err)
	}
	req.Mode = "rough"
	p, err = s.PreviewNarrationJianyingDraft("owner", d.Episode.ID, req)
	if err != nil || p.AvailableSegments != 1 || p.DurationMs != 5000 || p.Segments[0].DurationMs != 5000 || p.Segments[0].DurationEstimated {
		t.Fatalf("actual short: %+v %v", p, err)
	}
	if err := db.Table("resources").Where("id = ?", "shot-video").Update("duration_ms", 0).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Where("id = ?", "create").Delete(&model.ApiCallLog{}).Error; err != nil {
		t.Fatal(err)
	}
	p, err = s.PreviewNarrationJianyingDraft("owner", d.Episode.ID, req)
	if err != nil || !strings.Contains(p.Segments[0].Reason, "没有可核对") {
		t.Fatalf("unknown: %+v %v", p, err)
	}
}
