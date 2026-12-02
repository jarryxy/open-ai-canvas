package app

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"yingce/backend/internal/authoring"
	"yingce/backend/internal/model"
)

func TestExternalImportAutomaticPositionsAndReplay(t *testing.T) {
	s, db, p, canvasID, _ := externalGenerationFixture(t)
	ctx := context.Background()
	for i := 0; i < 9; i++ {
		id := fmt.Sprintf("layout-resource-%d", i)
		if err := db.Create(&model.Resource{ID: id, UserID: p.UserID, Kind: "image", Status: model.ResourceStatusReady, MimeType: "image/png", ObjectKey: id, Width: 720, Height: 1440, Size: 100}).Error; err != nil {
			t.Fatal(err)
		}
		req := ExternalImportRequest{OperationID: "import-" + id, ResourceID: id, Key: "images/" + id, Title: "Portrait"}
		first, err := s.ExternalImportResource(ctx, p, canvasID, req)
		if err != nil {
			t.Fatal(err)
		}
		second, err := s.ExternalImportResource(ctx, p, canvasID, req)
		if err != nil || first.Revision != second.Revision || first.NodeIDs[0] != second.NodeIDs[0] {
			t.Fatalf("replay: %v", err)
		}
	}
	project, err := s.repo.CanvasProjectForUser(p.UserID, canvasID)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err = json.Unmarshal([]byte(project.PayloadJSON), &doc); err != nil {
		t.Fatal(err)
	}
	nodes := authoring.Nodes(doc)
	if len(nodes) != 10 {
		t.Fatalf("nodes=%d", len(nodes))
	}
	type rect struct {
		Position      authoring.Position
		Width, Height float64
	}
	for i, n := range nodes {
		var a rect
		json.Unmarshal(authoring.Raw(n), &a)
		for _, m := range nodes[i+1:] {
			var b rect
			json.Unmarshal(authoring.Raw(m), &b)
			if a.Position.X < b.Position.X+b.Width && b.Position.X < a.Position.X+a.Width && a.Position.Y < b.Position.Y+b.Height && b.Position.Y < a.Position.Y+a.Height {
				t.Fatal("persisted imported nodes overlap")
			}
		}
	}
}
