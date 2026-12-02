package authoring

import (
	"encoding/json"
	"fmt"
	"testing"
)

func TestAutomaticLayoutFinalDimensionsAndExplicitOrigin(t *testing.T) {
	doc := map[string]any{"nodes": []any{map[string]any{"id": "existing", "position": Position{X: -100, Y: 50}, "width": 720, "height": 1000}}}
	req := CommandsRequest{OperationID: "layout"}
	for i := 0; i < 9; i++ {
		req.Commands = append(req.Commands, Command{Kind: "node.create", Key: fmt.Sprintf("image/%d", i), NodeType: "image", Title: "Image"})
	}
	req.Commands = append(req.Commands, Command{Kind: "node.create", Key: "explicit", NodeType: "image", Title: "Explicit", Position: &Position{}})
	counter := 0
	plan, err := Compile(doc, req, map[string]string{}, func() string { counter++; return fmt.Sprint(counter) })
	if err != nil {
		t.Fatal(err)
	}
	// Simulate resource hydration after compilation; the first image is very tall.
	var first map[string]any
	json.Unmarshal(plan.Operations[0].Node, &first)
	first["height"] = 2000
	plan.Operations[0].Node = Raw(first)
	if err = PlaceAutomaticNodes(doc, &plan); err != nil {
		t.Fatal(err)
	}
	type rect struct {
		Position      Position
		Width, Height float64
	}
	rects := []rect{}
	for _, op := range plan.Operations {
		var r rect
		if err = json.Unmarshal(op.Node, &r); err != nil {
			t.Fatal(err)
		}
		rects = append(rects, r)
	}
	if rects[9].Position != (Position{}) {
		t.Fatal("explicit origin changed")
	}
	if rects[3].Position.Y < rects[0].Position.Y+2000+64 {
		t.Fatal("final height ignored")
	}
	if rects[0].Position.X <= 720 {
		t.Fatal("existing or explicit node not avoided")
	}
	for i := 0; i < 9; i++ {
		for j := i + 1; j < len(rects); j++ {
			a, b := rects[i], rects[j]
			if a.Position.X < b.Position.X+b.Width && b.Position.X < a.Position.X+a.Width && a.Position.Y < b.Position.Y+b.Height && b.Position.Y < a.Position.Y+a.Height {
				t.Fatalf("overlap %d %d", i, j)
			}
		}
	}
	before := string(Raw(plan.Operations))
	if err = PlaceAutomaticNodes(doc, &plan); err != nil {
		t.Fatal(err)
	}
	if string(Raw(plan.Operations)) != before {
		t.Fatal("placement is not deterministic")
	}
}

func TestAutomaticLayoutEmptyAndSequential(t *testing.T) {
	doc := map[string]any{"nodes": []any{}}
	for i := 0; i < 9; i++ {
		id := fmt.Sprint(i)
		plan, err := Compile(doc, CommandsRequest{OperationID: "add-" + id, Commands: []Command{{Kind: "node.create", Key: "image/" + id, NodeType: "image", Title: "Image"}}}, map[string]string{}, func() string { return id })
		if err != nil {
			t.Fatal(err)
		}
		if err = PlaceAutomaticNodes(doc, &plan); err != nil {
			t.Fatal(err)
		}
		var n map[string]any
		json.Unmarshal(plan.Operations[0].Node, &n)
		var pos Position
		json.Unmarshal(Raw(n["position"]), &pos)
		if i == 0 && pos != (Position{}) {
			t.Fatal("empty canvas origin")
		}
		if i > 0 && pos.X <= float64(i)*64 {
			t.Fatal("sequential upload did not advance")
		}
		doc["nodes"] = append(doc["nodes"].([]any), n)
	}
}
