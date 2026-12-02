package app

import (
	"context"
	"fmt"
	"testing"
	"yingce/backend/internal/authoring"
	"yingce/backend/internal/canvas/contract"
	"yingce/backend/internal/model"
)

func TestExternalVideoResourceOnlyBindings(t *testing.T) {
	s, db, p, c, _ := externalGenerationFixture(t)
	config := DefaultModelCapabilityConfigForModel(string(model.ChannelInterfaceVolcengineArkVideo), "seedance-2.0")
	config.Video.Operations = []string{"reference_to_video", "text_to_video", "image_to_video"}
	config.Video.DefaultOperation = "reference_to_video"
	if err := db.Create(&model.ChannelModel{ID: "binding-video", ChannelID: "agent-image-channel", ModelKey: "seedance-2.0", Capability: "video", Protocol: model.ChannelInterfaceVolcengineArkVideo, CapabilityConfigJSON: mustEncodeModelCapabilityConfig(t, config), Enabled: true}).Error; err != nil {
		t.Fatal(err)
	}
	spec := contract.GenerationSpec{Version: 1, Mode: "video", Prompt: "参考 @[binding:ref-8]", TextInputMode: "prompt-only", ModelSelection: &contract.ModelSelection{Kind: "channel", ChannelID: "agent-image-channel", ModelKey: "seedance-2.0"}}
	for i := 8; i >= 0; i-- {
		id := fmt.Sprintf("resource-%d", i)
		if err := db.Create(&model.Resource{ID: id, UserID: p.UserID, Status: model.ResourceStatusReady, MimeType: "image/png", ObjectKey: id, Size: 100}).Error; err != nil {
			t.Fatal(err)
		}
		spec.ReferenceBindings = append(spec.ReferenceBindings, contract.ReferenceBinding{ID: fmt.Sprintf("ref-%d", i), ResourceID: id, MediaType: "image", Role: "reference", Order: i, Resolution: "snapshot"})
	}
	receipt, err := s.ExternalApplyCanvasCommands(context.Background(), p, c, authoring.CommandsRequest{OperationID: "nine-bindings", Commands: []authoring.Command{{Kind: "node.create", Key: "nine", NodeType: "video", Title: "Nine", GenerationSpec: &spec}}})
	if err != nil {
		t.Fatal(err)
	}
	project, err := s.repo.CanvasProjectForUser(p.UserID, c)
	if err != nil {
		t.Fatal(err)
	}
	for _, count := range []int{9, 8} {
		if count == 8 {
			filtered := []contract.ReferenceBinding{}
			for _, binding := range spec.ReferenceBindings {
				if binding.ID != "ref-4" {
					filtered = append(filtered, binding)
				}
			}
			spec.ReferenceBindings = filtered
		}
		request, _, _, err := s.externalRequestFromDocument(s.repo, p.UserID, project, receipt.NodeIDs[0], spec)
		if err != nil {
			t.Fatal(err)
		}
		if request.Operation != "reference_to_video" {
			t.Fatalf("operation=%s", request.Operation)
		}
		images := request.Input["referenceImages"].([]any)
		if len(images) != count {
			t.Fatalf("images=%d", len(images))
		}
		position := 0
		for i := 0; i < 9; i++ {
			if count == 8 && i == 4 {
				continue
			}
			if got := images[position].(map[string]any)["storageKey"]; got != fmt.Sprintf("resource:resource-%d", i) {
				t.Fatalf("slot %d=%v", position, got)
			}
			position++
		}
		if request.Prompt != fmt.Sprintf("参考 @图片%d", count) {
			t.Fatalf("prompt=%s", request.Prompt)
		}
	}
}
