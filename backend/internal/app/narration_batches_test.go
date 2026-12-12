package app

import (
	"context"
	"testing"
	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
)

func TestNarrationManualImageBatch(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	p := narrationTestModels(t, s, d.Episode.ProjectID, 2)
	assets := []narration.Asset{{ID: "a", Name: "角色", Kind: "character", Description: "长发", Version: 1}, {ID: "look", Name: "角色", LookName: "夏装", ParentID: "a", Kind: "character", Description: "夏装", Version: 1}, {ID: "b", Name: "车", Kind: "prop", Description: "蓝色", Version: 1}, {ID: "c", Name: "室内", Kind: "scene", Locked: true, Description: "室内", Version: 1}}
	if err := db.Model(p).Update("assets_json", narrationJSON(assets)).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(d.Episode).Updates(map[string]any{"state_json": narrationJSON(NarrationState{Assets: assets, AssetsPrepared: true}), "released": true}).Error; err != nil {
		t.Fatal(err)
	}
	var calls []CreateTaskRequest
	narrationTestTaskAdmission(t, s, db, &calls, model.TaskStatusQueued)
	ctx := context.Background()
	advance := func() {
		t.Helper()
		if err := s.advanceNarrationProjects(ctx); err != nil {
			t.Fatal(err)
		}
	}
	req := NarrationBatchRequest{IDs: []string{"look", "b", "c", "b"}, Mode: "missing", Concurrency: 1, RequestKey: newID()}
	if _, err := s.PlanNarrationBatch("other", p.ID, req, true); err == nil {
		t.Fatal("foreign preview")
	}
	plan, err := s.PlanNarrationBatch("owner", p.ID, req, true)
	if err != nil {
		t.Fatal(err)
	}
	v := plan.(narrationImagePlan)
	if v.Count != 3 || len(v.Added) != 1 || v.Skipped["已锁定"] != 1 {
		t.Fatalf("%+v", v)
	}
	if _, err = s.PlanNarrationBatch("owner", p.ID, req, false); err == nil {
		t.Fatal("missing preview hash")
	}
	req.PreviewHash = v.Hash
	result, err := s.PlanNarrationBatch("owner", p.ID, req, false)
	if err != nil {
		t.Fatal(err)
	}
	b := result.(*narrationBatchView)
	replay, err := s.PlanNarrationBatch("owner", p.ID, req, false)
	if err != nil || replay.(*narrationBatchView).ID != b.ID || len(calls) != 0 {
		t.Fatalf("submission: %v", err)
	}
	req.RequestKey = newID()
	if _, err = s.PlanNarrationBatch("owner", p.ID, req, false); err == nil {
		t.Fatal("duplicate batch")
	}
	control := func(action string, req NarrationBatchControl) *narrationBatchView {
		t.Helper()
		v, err := s.ControlNarrationImages(ctx, "owner", p.ID, b.ID, action, req)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	control("pause", NarrationBatchControl{})
	advance()
	if len(calls) != 0 {
		t.Fatal("paused batch dispatched")
	}
	var parent string
	for _, i := range b.Items {
		if i.TargetID == "a" {
			parent = i.ID
		}
	}
	b = control("cancel", NarrationBatchControl{IDs: []string{parent}})
	for _, i := range b.Items {
		if i.TargetID != "b" && i.Status != "cancelled" {
			t.Fatalf("dependency %+v", i)
		}
	}
	control("resume", NarrationBatchControl{})
	advance()
	advance()
	b, err = s.NarrationImageBatch("owner", p.ID, "")
	if err != nil || len(calls) != 1 {
		t.Fatalf("admission %v %+v", err, b.Items)
	}
	var task string
	for _, i := range b.Items {
		if i.TargetID == "b" {
			task = i.TaskID
			if !i.CanCancel {
				t.Fatal(i)
			}
		}
	}
	if err := db.Model(&model.Task{}).Where("id=?", task).Updates(map[string]any{"status": "running", "provider_request_id": "submitted"}).Error; err != nil {
		t.Fatal(err)
	}
	b = control("cancel", NarrationBatchControl{All: true})
	for _, i := range b.Items {
		if i.TargetID == "b" && (i.CanCancel || i.Status != "running") {
			t.Fatal(i)
		}
	}
	if err := db.Model(&model.Task{}).Where("id=?", task).Update("status", "failed").Error; err != nil {
		t.Fatal(err)
	}
	advance()
	b, err = s.NarrationImageBatch("owner", p.ID, "")
	if err != nil || b.FinishedAt == nil || b.Status != "failed" || len(calls) != 1 {
		t.Fatalf("finish %+v %v", b, err)
	}
}
func TestNarrationManualCancelPreservesExistingImage(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	p := narrationTestModels(t, s, d.Episode.ProjectID, 2)
	if err := db.Create(&model.Resource{ID: "keep", UserID: "owner", Kind: "image", Status: model.ResourceStatusReady}).Error; err != nil {
		t.Fatal(err)
	}
	assets := []narration.Asset{{ID: "portrait", Name: "角色", Kind: "character", Description: "长发", ResourceID: "keep", Version: 3}}
	if err := db.Model(p).Update("assets_json", narrationJSON(assets)).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(d.Episode).Update("state_json", narrationJSON(NarrationState{Assets: assets, AssetsPrepared: true})).Error; err != nil {
		t.Fatal(err)
	}
	var calls []CreateTaskRequest
	narrationTestTaskAdmission(t, s, db, &calls, model.TaskStatusQueued)
	r, err := s.GenerateNarrationAssets("owner", p.ID, NarrationAssetBatch{IDs: []string{"portrait"}, Mode: "regenerate"})
	if err != nil || !r.CanCancel || r.TaskID == "" {
		t.Fatalf("submit %+v %v", r, err)
	}
	ctx := context.Background()
	if _, err = s.CancelNarrationImage(ctx, "other", p.ID, "portrait", r.TaskID); err == nil {
		t.Fatal("foreign cancel")
	}
	if _, err = s.CancelNarrationImage(ctx, "owner", p.ID, "portrait", r.TaskID); err != nil {
		t.Fatal(err)
	}
	views, err := s.NarrationSelectedAssetStates("owner", p.ID, []string{"portrait"})
	if err != nil || len(views) != 1 || views[0].Status != "ready" || views[0].ResourceID != "keep" {
		t.Fatalf("cancel lost original %+v %v", views, err)
	}
	w, err := s.NarrationWorkbench("owner", p.ID)
	if err != nil || w.Counts.Failed != 0 || len(w.Progress[d.Episode.ID].Failed) > 0 {
		t.Fatalf("cancel reported failure: %+v %v", w, err)
	}
}
