package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"yingce/backend/internal/authoring"
	"yingce/backend/internal/kernel"
	"yingce/backend/internal/model"
)

func TestExternalCanvasReceiptRollbackKeysAndLeases(t *testing.T) {
	s, db, p, canvasID, _ := externalGenerationFixture(t)
	ctx := context.Background()
	req := authoring.CommandsRequest{OperationID: "write-text", Commands: []authoring.Command{{Kind: "node.create", Key: "notes/story", NodeType: "text", Title: "Story", Content: "First"}}}
	first, err := s.ExternalApplyCanvasCommands(ctx, p, canvasID, req)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.ExternalApplyCanvasCommands(ctx, p, canvasID, req)
	if err != nil || first.NodeIDs[0] != second.NodeIDs[0] || first.Revision != second.Revision {
		t.Fatalf("replay %+v %v", second, err)
	}
	req.Commands[0].Content = "Different"
	if _, err = s.ExternalApplyCanvasCommands(ctx, p, canvasID, req); err == nil {
		t.Fatal("operation reuse changed content")
	}
	bad := authoring.CommandsRequest{OperationID: "atomic-failure", Commands: []authoring.Command{{Kind: "node.create", Key: "notes/new", NodeType: "text", Title: "New"}, {Kind: "node.create", Key: "notes/story", NodeType: "text", Title: "Duplicate"}}}
	if _, err = s.ExternalApplyCanvasCommands(ctx, p, canvasID, bad); err == nil {
		t.Fatal("duplicate key accepted")
	}
	var count int64
	db.Model(&model.CanvasObjectKey{}).Where("key = ?", "notes/new").Count(&count)
	if count != 0 {
		t.Fatal("failed batch committed key")
	}
	db.Model(&model.AuthoringOperation{}).Where("id = ?", "atomic-failure").Count(&count)
	if count != 0 {
		t.Fatal("failed batch committed receipt")
	}
	id := first.NodeIDs[0]
	lease := model.CanvasEditLease{UserID: p.UserID, CanvasID: canvasID, NodeID: id, SessionID: "browser", Token: "browser-proof", ExpiresAt: time.Now().Add(time.Minute)}
	if err := db.Create(&lease).Error; err != nil {
		t.Fatal(err)
	}
	edit := authoring.CommandsRequest{OperationID: "edit-blocked", Commands: []authoring.Command{{Kind: "node.update", NodeID: id, Patch: map[string]json.RawMessage{"content": authoring.Raw("Second")}, ExpectedFields: map[string]json.RawMessage{"content": authoring.Raw("First")}}}}
	if _, err = s.ExternalApplyCanvasCommands(ctx, p, canvasID, edit); err == nil {
		t.Fatal("browser lease displaced")
	}
	db.Delete(&lease)
	if _, err = s.ExternalApplyCanvasCommands(ctx, p, canvasID, edit); err != nil {
		t.Fatal(err)
	}
	node, err := s.ExternalCanvasNode(ctx, p, canvasID, "", "notes/story")
	if err != nil || node.Content != "Second" {
		t.Fatalf("node=%+v error=%v", node, err)
	}
	if _, err = s.ExternalApplyCanvasCommands(ctx, p, canvasID, authoring.CommandsRequest{OperationID: "delete-text", Commands: []authoring.Command{{Kind: "node.delete", NodeID: id, ExpectedHash: node.Hash}}}); err != nil {
		t.Fatal(err)
	}
	req.OperationID = "recreate-deleted-key"
	if _, err = s.ExternalApplyCanvasCommands(ctx, p, canvasID, req); err == nil {
		t.Fatal("tombstone key reused")
	}
}

func TestExternalUploadResumeAndAtomicImport(t *testing.T) {
	s, db, p, canvasID, _ := externalGenerationFixture(t)
	ctx := context.Background()
	png := mediaTestPNG(t)
	sum := sha256.Sum256(png)
	hash := hex.EncodeToString(sum[:])
	start := ExternalUploadRequest{OperationID: "upload-fixture", CanvasID: canvasID, FileName: "reference.png", Kind: "image", Size: int64(len(png)), SHA256: hash}
	u, err := s.ExternalCreateUpload(ctx, p, start)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.ExternalUploadChunk(ctx, p, u.UploadID, 0, hash, bytes.NewReader([]byte("incorrect"))); err == nil {
		t.Fatal("bad content accepted")
	}
	if _, err = s.ExternalUploadChunk(ctx, p, u.UploadID, 0, hash, bytes.NewReader(png)); err != nil {
		t.Fatal(err)
	}
	// A fresh service instance reads the persisted manifest and immutable chunks.
	restarted := &Service{repo: s.repo, dataDir: s.dataDir}
	status, err := restarted.ExternalUploadStatus(ctx, p, u.UploadID)
	if err != nil || len(status.ConfirmedChunks) != 1 {
		t.Fatalf("resume %+v %v", status, err)
	}
	r, err := s.ExternalCompleteUpload(ctx, p, u.UploadID)
	if err != nil {
		t.Fatal(err)
	}
	if r.Width <= 0 || r.Height <= 0 {
		t.Fatalf("upload lost image dimensions: %+v", r)
	}
	again, err := s.ExternalCompleteUpload(ctx, p, u.UploadID)
	if err != nil || r.ID != again.ID {
		t.Fatalf("complete replay %+v %v", again, err)
	}
	imp := ExternalImportRequest{OperationID: "import-fixture", ResourceID: r.ID, Key: "cast/reference", Title: "Reference"}
	first, err := s.ExternalImportResource(ctx, p, canvasID, imp)
	if err != nil {
		t.Fatal(err)
	}
	againImport, err := s.ExternalImportResource(ctx, p, canvasID, imp)
	if err != nil || againImport.NodeIDs[0] != first.NodeIDs[0] {
		t.Fatalf("import replay %+v %v", againImport, err)
	}
	node, err := s.ExternalCanvasNode(ctx, p, canvasID, first.NodeIDs[0], "")
	if err != nil || node.ResourceID != r.ID {
		t.Fatalf("import projection %+v %v", node, err)
	}
	var assets int64
	db.Model(&model.Asset{}).Where("user_id = ?", p.UserID).Count(&assets)
	if assets != 1 {
		t.Fatalf("expected one asset, got %d", assets)
	}
	other, err := s.UploadResourceFile(p.UserID, "other.png", int64(len(png)), "image", 0, 0, 0, bytes.NewReader(png), "not-in-selected-canvas")
	if err != nil {
		t.Fatal(err)
	}
	p.ResourceSelector = ExternalResourceSelector{Mode: "selected", CanvasIDs: []string{canvasID}}
	selection, _ := json.Marshal(p.ResourceSelector)
	db.Model(&model.ExternalClientGrant{}).Where("id = ?", p.GrantID).Update("selector_json", string(selection))
	if _, err = s.ExternalGetResource(ctx, p, other.ID, canvasID); err == nil {
		t.Fatal("selected grant read resource outside selected canvas")
	}
	if _, err = s.ExternalApplyCanvasCommands(ctx, p, canvasID, authoring.CommandsRequest{OperationID: "forge-resource-text", Commands: []authoring.Command{{Kind: "node.create", Key: "notes/resource-link", NodeType: "text", Title: "Reference link", Content: "/api/resources/" + other.ID + "/file"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ExternalGetResource(ctx, p, other.ID, canvasID); err == nil {
		t.Fatal("text link granted access to resource outside selected canvas")
	} else {
		var appErr *kernel.AppError
		if !errors.As(err, &appErr) || appErr.Status != 404 {
			t.Fatalf("out-of-scope resource must remain hidden: %v", err)
		}
	}
	if _, err = s.ExternalResourceDelivery(ctx, p, other.ID, canvasID, ""); err == nil {
		t.Fatal("text link allowed downloading resource outside selected canvas")
	}
	if _, err = s.ExternalImportResource(ctx, p, canvasID, ExternalImportRequest{OperationID: "steal-resource", ResourceID: other.ID, Key: "other", Title: "Other"}); err == nil {
		t.Fatal("selected grant imported unrelated resource")
	}
	if _, err = s.ExternalGetResource(ctx, p, r.ID, canvasID); err != nil {
		t.Fatal(err)
	}
}
