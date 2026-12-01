package app

import (
	"context"
	"encoding/json"
	"testing"
	"yingce/backend/internal/authoring"
	"yingce/backend/internal/model"
)

func TestExternalDramaDraftCommandsReplayAndCAS(t *testing.T) {
	s, db, p, _, _ := externalGenerationFixture(t)
	ctx := context.Background()
	p.Scopes = append(p.Scopes, "drama.read", "drama.write")
	scopes, _ := json.Marshal(p.Scopes)
	db.Model(&model.ExternalClientGrant{}).Where("id = ?", p.GrantID).Update("scopes_json", string(scopes))
	// Seed a paused production to exercise the real leaf services and receipt
	// transaction without invoking any provider or relying on model fixtures.
	project := model.Project{ID: "drama-external", UserID: p.UserID, Name: "External draft", Type: "short-drama", Revision: 1}
	production := model.DramaProduction{ProjectID: project.ID, UserID: p.UserID, Status: model.DramaStatusPaused, Revision: 1}
	if err := s.repo.CreateDramaProject(&project, nil, &production); err != nil {
		t.Fatal(err)
	}
	req := ExternalDramaCommandRequest{OperationID: "cast-create-1", Kind: "cast.create", Input: authoring.Raw(CreateDramaCastRequest{Kind: "character", Name: "Hero", Appearance: "A blue coat"})}
	first, err := s.ExternalDramaCommand(ctx, p, project.ID, req)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.ExternalDramaCommand(ctx, p, project.ID, req)
	if err != nil || second.Object.ID != first.Object.ID {
		t.Fatalf("replay failed: %v", err)
	}
	req.OperationID = "cast-update-1"
	req.Kind = "cast.update"
	req.ID = first.Object.ID
	req.ExpectedHash = first.Object.Hash
	req.Input = authoring.Raw(map[string]string{"name": "Updated hero"})
	updated, err := s.ExternalDramaCommand(ctx, p, project.ID, req)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Object.Hash == first.Object.Hash {
		t.Fatal("changed content kept same hash")
	}
	req.OperationID = "cast-stale-update"
	if _, err = s.ExternalDramaCommand(ctx, p, project.ID, req); err == nil {
		t.Fatal("stale edit accepted")
	}
	var count int64
	db.Model(&model.AuthoringOperation{}).Where("id = ?", req.OperationID).Count(&count)
	if count != 0 {
		t.Fatal("failed CAS committed receipt")
	}
	db.Model(&model.DramaProduction{}).Where("project_id = ?", project.ID).Update("status", model.DramaStatusRunning)
	req.ExpectedHash = updated.Object.Hash
	req.OperationID = "running-edit"
	if _, err = s.ExternalDramaCommand(ctx, p, project.ID, req); err == nil {
		t.Fatal("running production edited")
	}
	db.Model(&model.Task{}).Count(&count)
	if count != 0 {
		t.Fatalf("draft actions created paid tasks: %d", count)
	}
	db.Model(&model.BillingOrder{}).Count(&count)
	if count != 0 {
		t.Fatalf("draft actions created bills: %d", count)
	}
}
func TestExternalDramaInitRejectsImplicitGeneration(t *testing.T) {
	s, _, p, _, _ := externalGenerationFixture(t)
	_, err := s.ExternalCreateDrama(context.Background(), p, ExternalDramaCreateRequest{OperationID: "init-paid", Input: CreateDramaRequest{Start: true}})
	if err == nil {
		t.Fatal("implicit generation accepted")
	}
}

func TestExternalDramaInitCreatesOneUnscheduledDraft(t *testing.T) {
	s, db, p, _, _ := externalGenerationFixture(t)
	p.Scopes = append(p.Scopes, "drama.write")
	scopes, _ := json.Marshal(p.Scopes)
	db.Model(&model.ExternalClientGrant{}).Where("id = ?", p.GrantID).Update("scopes_json", string(scopes))
	req := ExternalDramaCreateRequest{OperationID: "init-draft", Input: CreateDramaRequest{Name: "External draft creation", SourceFormat: "script", Chapters: []DramaChapterInput{{Title: "Episode one", Text: "The hero enters the room."}}}}
	first, err := s.ExternalCreateDrama(context.Background(), p, req)
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.ExternalCreateDrama(context.Background(), p, req)
	if err != nil || again.DramaID != first.DramaID {
		t.Fatalf("draft replay %v", err)
	}
	production, err := s.repo.DramaProduction(first.DramaID)
	if err != nil || production.Status != model.DramaStatusDraft {
		t.Fatalf("draft state %+v %v", production, err)
	}
	var count int64
	db.Model(&model.Task{}).Count(&count)
	if count != 0 {
		t.Fatalf("draft scheduled %d tasks", count)
	}
}
