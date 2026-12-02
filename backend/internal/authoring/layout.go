package authoring

import (
	"encoding/json"
	"math"
)

// PlaceAutomaticNodes runs after resource dimensions are known, under the canvas
// mutation lock. A request is one group; independent requests do not infer groups.
func PlaceAutomaticNodes(doc map[string]any, plan *Plan) error {
	automatic := map[string]bool{}
	for _, id := range plan.AutomaticNodeIDs {
		automatic[id] = true
	}
	if len(automatic) == 0 {
		return nil
	}
	type box struct {
		Position Position `json:"position"`
		Width    float64  `json:"width"`
		Height   float64  `json:"height"`
		ID       string   `json:"id"`
	}
	boxes := []box{}
	for _, node := range Nodes(doc) {
		var b box
		if err := json.Unmarshal(Raw(node), &b); err != nil {
			return err
		}
		boxes = append(boxes, b)
	}
	// Explicit moves within the same command batch take precedence over auto placement.
	for _, op := range plan.Operations {
		if op.Type != "create_node" && len(op.Patch) > 0 {
			if op.Patch["position"] != nil {
				delete(automatic, op.ID)
				for i := range boxes {
					if boxes[i].ID == op.ID {
						if err := json.Unmarshal(op.Patch["position"], &boxes[i].Position); err != nil {
							return err
						}
					}
				}
			}
		}
	}
	indices := []int{}
	nodes := []map[string]any{}
	sizes := []box{}
	for i, op := range plan.Operations {
		if op.Type != "create_node" {
			continue
		}
		var b box
		if err := json.Unmarshal(op.Node, &b); err != nil {
			return err
		}
		for _, later := range plan.Operations {
			if later.ID == b.ID && later.Patch["position"] != nil {
				if err := json.Unmarshal(later.Patch["position"], &b.Position); err != nil {
					return err
				}
			}
		}
		if !automatic[b.ID] {
			boxes = append(boxes, b)
			continue
		}
		var node map[string]any
		if err := json.Unmarshal(op.Node, &node); err != nil {
			return err
		}
		indices = append(indices, i)
		nodes = append(nodes, node)
		sizes = append(sizes, b)
	}
	if len(indices) == 0 {
		return nil
	}
	const gap = 64.0 // Includes the title above each node as well as content spacing.
	origin := Position{}
	if len(boxes) > 0 {
		right, top := math.Inf(-1), math.Inf(1)
		for _, b := range boxes {
			right = math.Max(right, b.Position.X+math.Max(b.Width, 1))
			top = math.Min(top, b.Position.Y)
		}
		origin = Position{X: right + gap, Y: top}
	}
	x, y, rowHeight := origin.X, origin.Y, 0.0
	for i, node := range nodes {
		if i > 0 && i%3 == 0 {
			x = origin.X
			y += rowHeight + gap
			rowHeight = 0
		}
		node["position"] = Position{X: x, Y: y}
		if err := validatePosition(Position{X: x, Y: y}); err != nil {
			return err
		}
		plan.Operations[indices[i]].Node = Raw(node)
		x += math.Max(sizes[i].Width, 1) + gap
		rowHeight = math.Max(rowHeight, sizes[i].Height)
	}
	return nil
}
