package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"yingce/backend/internal/kernel"
	"yingce/backend/internal/model"
)

func TestExternalGenerationStorageReadOnlyBlocksAdmissionPreservesReplay(t *testing.T) {
	s, db, p, canvasID, nodeID := externalGenerationFixture(t)
	ctx := context.Background()
	acceptedQuote, err := s.ExternalGenerationQuote(ctx, p, ExternalQuoteRequest{CanvasID: canvasID, NodeID: nodeID})
	if err != nil {
		t.Fatal(err)
	}
	pendingQuote, err := s.ExternalGenerationQuote(ctx, p, ExternalQuoteRequest{CanvasID: canvasID, NodeID: nodeID})
	if err != nil {
		t.Fatal(err)
	}
	acceptedRequest := ExternalSubmitRequest{OperationID: "before-storage-read-only", QuoteID: acceptedQuote.ID, MaxChargeMicrocredits: acceptedQuote.MaxChargeMicrocredits}
	accepted, err := s.ExternalGenerationSubmit(ctx, p, acceptedRequest)
	if err != nil {
		t.Fatal(err)
	}
	// The database fixture exceeds file capacity without allocating a large file.
	if err = db.Create(&model.Resource{ID: "read-only-capacity-fixture", UserID: p.UserID, Size: 1 << 40, Status: model.ResourceStatusReady, ObjectKey: "read-only-capacity-fixture"}).Error; err != nil {
		t.Fatal(err)
	}
	since := time.Now().Add(-8 * 24 * time.Hour)
	if err = db.Save(&model.UserStorageState{UserID: p.UserID, OverLimitSince: &since}).Error; err != nil {
		t.Fatal(err)
	}
	s.invalidateStorageStatus(p.UserID)
	newRequest := ExternalSubmitRequest{OperationID: "after-storage-read-only", QuoteID: pendingQuote.ID, MaxChargeMicrocredits: pendingQuote.MaxChargeMicrocredits}
	_, err = s.ExternalGenerationSubmit(ctx, p, newRequest)
	var appErr *kernel.AppError
	if !errors.As(err, &appErr) || appErr.Reason != "storage_read_only" {
		t.Fatalf("service admission must enforce read-only without an HTTP handler, got %v", err)
	}
	replayed, err := s.ExternalGenerationSubmit(ctx, p, acceptedRequest)
	if err != nil || replayed == nil || *replayed != *accepted {
		t.Fatalf("read-only must preserve the original accepted receipt: got=%+v err=%v", replayed, err)
	}
	for _, entity := range []any{&model.Task{}, &model.BillingOrder{}, &model.AuthoringGeneration{}} {
		var count int64
		if err = db.Model(entity).Where("user_id = ?", p.UserID).Count(&count).Error; err != nil {
			t.Fatal(err)
		}
		if count != 1 {
			t.Fatalf("read-only admission or receipt replay created another %T: count=%d", entity, count)
		}
	}
	var count int64
	if err = db.Model(&model.AuthoringOperation{}).Where("user_id = ? AND id = ?", p.UserID, newRequest.OperationID).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatal("read-only admission left an operation receipt")
	}
}
