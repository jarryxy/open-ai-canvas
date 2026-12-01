package app

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/jpeg"
	"image/png"
	"testing"
	"time"

	"yingce/backend/internal/authoring"
	"yingce/backend/internal/canvas"
	"yingce/backend/internal/model"
)

func externalWritebackPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

// The only simulated boundary is the provider's finished image. Storage, encrypted
// recovery checkpoint, worker completion, Asset registration and ordinary canvas saves
// use the production implementations, including the Resource/Asset invariant.
func TestExternalWritebackBindsGeneratedAssetAndAllowsOrdinarySave(t *testing.T) {
	s, _, p, canvasID, draftNodeID := externalGenerationFixture(t)
	s.activeCancels = make(map[string]context.CancelFunc)
	ctx := context.Background()
	oldBytes := externalWritebackPNG(t, 8, 3)
	oldResource, err := s.UploadResourceFile(p.UserID, "old-reference.png", int64(len(oldBytes)), "image", 8, 3, 0, bytes.NewReader(oldBytes), "old-reference")
	if err != nil {
		t.Fatal(err)
	}
	imported, err := s.ExternalImportResource(ctx, p, canvasID, ExternalImportRequest{OperationID: "import-before-generation", ResourceID: oldResource.ID, Key: "shot/replacement", Title: "Existing image"})
	if err != nil {
		t.Fatal(err)
	}
	nodeID := imported.NodeIDs[0]
	oldDocument, err := s.UserCanvasProject(p.UserID, canvasID)
	if err != nil {
		t.Fatal(err)
	}
	var oldDoc map[string]any
	if err := json.Unmarshal(oldDocument, &oldDoc); err != nil {
		t.Fatal(err)
	}
	oldAssetID := ""
	for _, node := range authoring.Nodes(oldDoc) {
		if authoring.String(node["id"]) == nodeID {
			oldAssetID = authoring.String(authoring.Metadata(node)["assetId"])
		}
	}
	if oldAssetID == "" {
		t.Fatal("test must begin with a real imported asset binding")
	}
	draft, err := s.ExternalCanvasNode(ctx, p, canvasID, draftNodeID, "")
	if err != nil {
		t.Fatal(err)
	}
	importNode, err := s.ExternalCanvasNode(ctx, p, canvasID, nodeID, "")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.ExternalApplyCanvasCommands(ctx, p, canvasID, authoring.CommandsRequest{OperationID: "replacement-draft", Commands: []authoring.Command{{Kind: "node.update", NodeID: nodeID, Patch: map[string]json.RawMessage{"generationSpec": authoring.Raw(draft.GenerationSpec)}, ExpectedFields: map[string]json.RawMessage{"generationSpec": authoring.Raw(importNode.GenerationSpec)}}}})
	if err != nil {
		t.Fatal(err)
	}
	quote, err := s.ExternalGenerationQuote(ctx, p, ExternalQuoteRequest{CanvasID: canvasID, NodeID: nodeID})
	if err != nil {
		t.Fatal(err)
	}
	submission, err := s.ExternalGenerationSubmit(ctx, p, ExternalSubmitRequest{OperationID: "generate-replacement", QuoteID: quote.ID, MaxChargeMicrocredits: quote.MaxChargeMicrocredits})
	if err != nil {
		t.Fatal(err)
	}
	task, err := s.repo.ClaimNextTask("external-writeback-test", time.Minute)
	if err != nil || task == nil || task.ID != submission.TaskID {
		t.Fatalf("claim expected task %s: %+v %v", submission.TaskID, task, err)
	}
	var newImage bytes.Buffer
	if err := jpeg.Encode(&newImage, image.NewRGBA(image.Rect(0, 0, 7, 5)), nil); err != nil {
		t.Fatal(err)
	}
	newBytes := newImage.Bytes()
	newResource, _, err := s.storeResource(p.UserID, "image", "generated.jpg", "image/jpeg", int64(len(newBytes)), 7, 5, 0, bytes.NewReader(newBytes), mediaUploadKey(task.ID, 0), true)
	if err != nil {
		t.Fatal(err)
	}
	checkpoint := &mediaCheckpoint{Mode: "image", StartedAt: time.Now(), Items: []mediaCheckpointItem{{ResourceID: newResource.ID, MIMEType: "image/jpeg"}}}
	if err := s.saveMediaCheckpoint(task, checkpoint, "register"); err != nil {
		t.Fatal(err)
	}
	if err := s.taskWorker().processClaimedTask(task, nil); err != nil {
		t.Fatal(err)
	}
	completed, err := s.repo.TaskForUser(p.UserID, task.ID)
	if err != nil || completed.Status != model.TaskStatusSucceeded {
		t.Fatalf("real recovery completion failed: %+v %v", completed, err)
	}
	generatedAssetID := generationMediaAssetID(task.ID, 0)
	asset, err := s.repo.AssetForUser(p.UserID, generatedAssetID)
	if err != nil {
		t.Fatalf("completion did not register generated Asset: %v", err)
	}
	if !bytes.Contains([]byte(asset.PayloadJSON), []byte(newResource.ID)) {
		t.Fatal("generated Asset does not reference the completed resource")
	}
	view, err := s.ExternalTask(ctx, p, task.ID)
	if err != nil || view.WritebackState != "applied" {
		t.Fatalf("writeback: %+v %v", view, err)
	}
	written, err := s.UserCanvasProject(p.UserID, canvasID)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.validateCanvasMediaAssets(p.UserID, written); err != nil {
		t.Fatalf("writeback broke the ordinary Resource/Asset contract: %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(written, &doc); err != nil {
		t.Fatal(err)
	}
	for _, node := range authoring.Nodes(doc) {
		if authoring.String(node["id"]) != nodeID {
			continue
		}
		meta := authoring.Metadata(node)
		if meta["assetId"] != generatedAssetID || meta["assetId"] == oldAssetID || meta["storageKey"] != "resource:"+newResource.ID || meta["status"] != "success" {
			t.Fatalf("writeback kept stale binding: %+v", meta)
		}
		width, _ := node["width"].(float64)
		height, _ := node["height"].(float64)
		if meta["naturalWidth"] != float64(7) || meta["naturalHeight"] != float64(5) || height != width*5/7 {
			t.Fatalf("generated image lost native ratio: width=%v height=%v meta=%v", width, height, meta)
		}
		if meta["mimeType"] != "image/jpeg" || meta["bytes"] != float64(len(newBytes)) {
			t.Fatalf("replacement retained old media metadata: %+v", meta)
		}
	}
	// This is the same untrusted service mutation path used by the normal web editor.
	_, err = s.ApplyUserCanvasOperations(p.UserID, canvasID, CanvasOperationsRequest{MutationID: "ordinary-web-save-after-generation", Operations: []CanvasOperation{{Type: "patch_node", ID: nodeID, Patch: map[string]json.RawMessage{"title": authoring.Raw("Reviewed image")}, Before: map[string]json.RawMessage{"title": authoring.Raw("Existing image")}}}})
	if err != nil {
		t.Fatalf("ordinary canvas save rejected after CLI generation: %v", err)
	}
	// Reopening the result does not repeat registration or overwrite the user's title.
	if _, err := s.ExternalTask(ctx, p, task.ID); err != nil {
		t.Fatal(err)
	}
	node, err := s.ExternalCanvasNode(ctx, p, canvasID, nodeID, "")
	if err != nil || node.Title != "Reviewed image" || node.ResourceID != newResource.ID {
		t.Fatalf("reopen overwrote the user edit: %+v %v", node, err)
	}
	if _, err := s.repo.AssetForUser(p.UserID, oldAssetID); err != nil {
		t.Fatal("replacement deleted the original source Asset")
	}
	assets, err := s.repo.Assets(p.UserID)
	if err != nil || len(assets) != 2 {
		t.Fatalf("expected old and generated assets exactly once, got %d: %v", len(assets), err)
	}
}

// A corrupt result must not be patched into a valid imported media node.
func TestExternalWritebackRejectsUnreadyOrMismatchedMedia(t *testing.T) {
	for _, test := range []struct {
		name   string
		status model.ResourceStatus
		mime   string
	}{
		{"unready", model.ResourceStatusPending, "image/png"},
		{"wrong-kind", model.ResourceStatusReady, "video/mp4"},
	} {
		t.Run(test.name, func(t *testing.T) {
			s, db, p, c, n := externalGenerationFixture(t)
			ctx := context.Background()
			q, err := s.ExternalGenerationQuote(ctx, p, ExternalQuoteRequest{CanvasID: c, NodeID: n})
			if err != nil {
				t.Fatal(err)
			}
			r, err := s.ExternalGenerationSubmit(ctx, p, ExternalSubmitRequest{OperationID: "bad-output", QuoteID: q.ID, MaxChargeMicrocredits: q.MaxChargeMicrocredits})
			if err != nil {
				t.Fatal(err)
			}
			before, err := s.UserCanvasProject(p.UserID, c)
			if err != nil {
				t.Fatal(err)
			}
			resource := model.Resource{ID: "bad-output-resource", UserID: p.UserID, Kind: "image", Status: test.status, MimeType: test.mime, Provider: "local", ObjectKey: "not-published", Size: 1}
			if err := db.Create(&resource).Error; err != nil {
				t.Fatal(err)
			}
			if err := db.Model(&model.Task{}).Where("id = ?", r.TaskID).Updates(map[string]any{"status": model.TaskStatusSucceeded, "result_json": string(authoring.Raw(map[string]any{"image": map[string]string{"storageKey": "resource:" + resource.ID}}))}).Error; err != nil {
				t.Fatal(err)
			}
			view, err := s.ExternalTask(ctx, p, r.TaskID)
			if err != nil || view.WritebackState != "failed" {
				t.Fatalf("bad output accepted: %+v %v", view, err)
			}
			after, err := s.UserCanvasProject(p.UserID, c)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(before, after) {
				t.Fatal("invalid result changed the canvas")
			}
			if err := canvas.New(s.repo, nil).ValidateCanvasMediaAssets(p.UserID, after); err != nil {
				t.Fatal(err)
			}
		})
	}
}
