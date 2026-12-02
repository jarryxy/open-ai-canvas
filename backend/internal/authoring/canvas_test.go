package authoring

import (
	"encoding/json"
	"testing"
	"yingce/backend/internal/canvas/contract"
)

func TestAuthoringKeysAndGuardedFields(t *testing.T) {
	for _, key := range []string{"", "a//b", "../a", "a/.", "a\x00b"} {
		if _, err := NormalizeKey(key); err == nil {
			t.Errorf("accepted key %q", key)
		}
	}
	a, _ := NormalizeKey("e\u0301/name")
	b, _ := NormalizeKey("é/name")
	if a != b {
		t.Fatal("key NFC differs")
	}
	doc := map[string]any{"nodes": []any{map[string]any{"id": "node", "type": "text", "title": "Text", "metadata": map[string]any{"content": "draft"}}}}
	_, err := Compile(doc, CommandsRequest{OperationID: "edit", Commands: []Command{{Kind: "node.update", NodeID: "node", Patch: map[string]json.RawMessage{"metadata.taskId": Raw("forged")}, ExpectedFields: map[string]json.RawMessage{"metadata.taskId": Raw(nil)}}}}, nil, func() string { return "new" })
	if err == nil {
		t.Fatal("accepted internal task field")
	}
	_, err = Compile(doc, CommandsRequest{OperationID: "edit", Commands: []Command{{Kind: "node.update", NodeID: "node", Patch: map[string]json.RawMessage{"content": Raw("rewrite")}}}}, nil, func() string { return "new" })
	if err == nil {
		t.Fatal("accepted update without baseline")
	}
	if ValidateSpec(&contract.GenerationSpec{Version: 1, Mode: "image", TextInputMode: "prompt-only", ModelSelection: &contract.ModelSelection{Kind: "logical", LogicalModelID: "retired"}}) == nil {
		t.Fatal("accepted retired logical selection")
	}
}
func TestAuthoringConnectionUsesCanvasWireContract(t *testing.T) {
	doc := map[string]any{"nodes": []any{map[string]any{"id": "a", "type": "text"}, map[string]any{"id": "b", "type": "image"}}, "connections": []any{}}
	plan, err := Compile(doc, CommandsRequest{OperationID: "connect", Commands: []Command{{Kind: "node.connect", SourceNodeID: "a", TargetNodeID: "b"}}}, nil, func() string { return "edge" })
	if err != nil {
		t.Fatal(err)
	}
	var edge map[string]any
	if err := json.Unmarshal(plan.Operations[0].Connection, &edge); err != nil {
		t.Fatal(err)
	}
	if edge["fromNodeId"] != "a" || edge["toNodeId"] != "b" {
		t.Fatalf("invalid canvas connection: %v", edge)
	}
}
