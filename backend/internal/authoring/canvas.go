// Package authoring translates the public authoring contract into existing canvas mutations.
package authoring

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
	"yingce/backend/internal/assets"
	"yingce/backend/internal/canvas"
	"yingce/backend/internal/canvas/capability"
	"yingce/backend/internal/canvas/contract"
	"yingce/backend/internal/kernel"
)

const ContractVersion = "external-authoring/2"

type Position struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}
type Node struct {
	ID             string                   `json:"id"`
	Key            string                   `json:"key,omitempty"`
	Type           string                   `json:"type"`
	Title          string                   `json:"title"`
	Position       Position                 `json:"position"`
	Content        string                   `json:"content,omitempty"`
	GenerationSpec *contract.GenerationSpec `json:"generationSpec,omitempty"`
	ResourceID     string                   `json:"resourceId,omitempty"`
	Hash           string                   `json:"hash"`
}
type Command struct {
	Kind           string                     `json:"kind"`
	Key            string                     `json:"key,omitempty"`
	NodeID         string                     `json:"nodeId,omitempty"`
	NodeType       string                     `json:"nodeType,omitempty"`
	Title          string                     `json:"title,omitempty"`
	Content        string                     `json:"content,omitempty"`
	Position       *Position                  `json:"position,omitempty"`
	GenerationSpec *contract.GenerationSpec   `json:"generationSpec,omitempty"`
	Patch          map[string]json.RawMessage `json:"patch,omitempty"`
	ExpectedFields map[string]json.RawMessage `json:"expectedFields,omitempty"`
	ExpectedHash   string                     `json:"expectedHash,omitempty"`
	SourceNodeID   string                     `json:"sourceNodeId,omitempty"`
	TargetNodeID   string                     `json:"targetNodeId,omitempty"`
	ConnectionID   string                     `json:"connectionId,omitempty"`
}
type CommandsRequest struct {
	OperationID  string    `json:"operationId"`
	BaseRevision *int64    `json:"baseRevision,omitempty"`
	Commands     []Command `json:"commands"`
}
type Receipt struct {
	OperationID   string   `json:"operationId"`
	CanvasID      string   `json:"canvasId"`
	Revision      int64    `json:"revision"`
	NodeIDs       []string `json:"nodeIds"`
	ConnectionIDs []string `json:"connectionIds,omitempty"`
	ResourceID    string   `json:"resourceId,omitempty"`
	Status        string   `json:"status"`
}
type Binding struct{ Key, NodeID string }
type Plan struct {
	AutomaticNodeIDs []string
	Operations       []canvas.CanvasOperation
	Bindings         []Binding
	DeletedIDs       []string
	NodeIDs          []string
	ConnectionIDs    []string
}

func Hash(v any) string {
	raw, _ := json.Marshal(v)
	h := sha256.Sum256(raw)
	return hex.EncodeToString(h[:])
}
func Raw(v any) json.RawMessage { raw, _ := json.Marshal(v); return raw }
func Conflict(reason, message string) error {
	e := kernel.NewAppError(409, message)
	e.Reason = kernel.ErrorReason(reason)
	return e
}
func ValidateOperationID(id string) error {
	if strings.TrimSpace(id) == "" || len(id) > 160 {
		return kernel.BadAuthRequest("operationId 不能为空且不超过 160 字节")
	}
	for _, r := range id {
		if unicode.IsControl(r) {
			return kernel.BadAuthRequest("operationId 含非法字符")
		}
	}
	return nil
}
func NormalizeKey(key string) (string, error) {
	key = norm.NFC.String(key)
	if key == "" || len(key) > 240 || !utf8.ValidString(key) {
		return "", kernel.BadAuthRequest("key 不能为空且不超过 240 字节")
	}
	for _, r := range key {
		if unicode.IsControl(r) {
			return "", kernel.BadAuthRequest("key 不能包含控制字符")
		}
	}
	for _, part := range strings.Split(key, "/") {
		if part == "" || part == "." || part == ".." {
			return "", kernel.BadAuthRequest("key 含空段或相对路径段")
		}
	}
	return key, nil
}
func ValidateSpec(spec *contract.GenerationSpec) error {
	if spec == nil {
		return nil
	}
	if err := spec.Validate(); err != nil {
		return kernel.BadAuthRequest(err.Error())
	}
	if spec.ModelSelection != nil && spec.ModelSelection.Kind != "channel" {
		return kernel.BadAuthRequest("外部创作仅支持系统渠道模型")
	}
	for _, ref := range spec.ReferenceBindings {
		if ref.TransientID != "" {
			return kernel.BadAuthRequest("请先上传资源，不能使用 transientId")
		}
	}
	return nil
}
func String(v any) string { s, _ := v.(string); return s }
func Nodes(doc map[string]any) []map[string]any {
	var out []map[string]any
	for _, v := range array(doc["nodes"]) {
		if n, ok := v.(map[string]any); ok {
			out = append(out, n)
		}
	}
	return out
}
func array(v any) []any { a, _ := v.([]any); return a }
func Metadata(node map[string]any) map[string]any {
	m, _ := node["metadata"].(map[string]any)
	if m == nil {
		m = map[string]any{}
	}
	return m
}
func ProjectNode(raw map[string]any, key string) Node {
	m := Metadata(raw)
	n := Node{ID: String(raw["id"]), Key: key, Type: String(raw["type"]), Title: String(raw["title"]), Content: String(m["content"]), ResourceID: String(m["resourceId"])}
	if n.Type != "text" {
		n.Content = ""
	}
	if n.ResourceID == "" {
		n.ResourceID = assets.ResourceID(String(m["storageKey"]))
	}
	if n.ResourceID == "" && n.Type != "text" {
		n.ResourceID = assets.ResourceID(String(m["content"]))
	}
	_ = json.Unmarshal(Raw(raw["position"]), &n.Position)
	if m["generationSpec"] != nil {
		_ = json.Unmarshal(Raw(m["generationSpec"]), &n.GenerationSpec)
	}
	n.Hash = Hash(raw)
	return n
}
func validatePosition(p Position) error {
	if math.IsNaN(p.X) || math.IsNaN(p.Y) || math.IsInf(p.X, 0) || math.IsInf(p.Y, 0) || math.Abs(p.X) > 1e6 || math.Abs(p.Y) > 1e6 {
		return kernel.BadAuthRequest("坐标超出画布范围")
	}
	return nil
}

// Compile only accepts semantic fields; task/provider/result metadata is never accepted.
func Compile(doc map[string]any, req CommandsRequest, keys map[string]string, newID func() string) (Plan, error) {
	var plan Plan
	if err := ValidateOperationID(req.OperationID); err != nil {
		return plan, err
	}
	if len(req.Commands) == 0 || len(req.Commands) > contract.MaxCanvasOperations {
		return plan, kernel.BadAuthRequest("每次提交必须包含 1–20 个命令")
	}
	nodes := map[string]map[string]any{}
	for _, n := range Nodes(doc) {
		nodes[String(n["id"])] = n
	}
	edges := map[string]map[string]any{}
	for _, v := range array(doc["connections"]) {
		if e, ok := v.(map[string]any); ok {
			edges[String(e["id"])] = e
		}
	}
	resolve := func(c Command) (map[string]any, error) {
		id := c.NodeID
		if c.Key != "" {
			key, err := NormalizeKey(c.Key)
			if err != nil {
				return nil, err
			}
			keyID, ok := keys[key]
			if !ok || keyID == "" {
				return nil, kernel.NotFound("节点 key 不存在或已删除")
			}
			if id != "" && id != keyID {
				return nil, kernel.BadAuthRequest("nodeId 与 key 不一致")
			}
			id = keyID
		}
		n := nodes[id]
		if n == nil {
			return nil, kernel.NotFound("节点不存在")
		}
		return n, nil
	}
	for _, c := range req.Commands {
		switch c.Kind {
		case "node.create":
			key, err := NormalizeKey(c.Key)
			if err != nil {
				return plan, err
			}
			if _, ok := keys[key]; ok {
				return plan, Conflict("key_conflict", "key 已存在或已删除，不能重复使用")
			}
			d, ok := capability.BuiltinRegistry().Resolve(c.NodeType)
			if !ok || d.CreateMetadata == nil || c.NodeType == "batch-table" || c.NodeType == "script" {
				return plan, kernel.BadAuthRequest("该类型尚未开放外部节点创建")
			}
			if c.Title == "" || utf8.RuneCountInString(c.Title) > 240 || utf8.RuneCountInString(c.Content) > 16000 {
				return plan, kernel.BadAuthRequest("节点标题或正文长度无效")
			}
			if c.Content != "" && c.NodeType != "text" {
				return plan, kernel.BadAuthRequest("content 只适用于文本节点")
			}
			if err := ValidateSpec(c.GenerationSpec); err != nil {
				return plan, err
			}
			if c.GenerationSpec != nil && c.GenerationSpec.Mode != d.GenerationMode {
				return plan, kernel.BadAuthRequest("生成模式与节点类型不一致")
			}
			pos := Position{}
			if c.Position != nil {
				pos = *c.Position
			}
			if err := validatePosition(pos); err != nil {
				return plan, err
			}
			id := newID()
			if c.Position == nil {
				plan.AutomaticNodeIDs = append(plan.AutomaticNodeIDs, id)
			}
			m := d.CreateMetadata(c.Content)
			if c.GenerationSpec != nil {
				m["generationSpec"] = c.GenerationSpec
			}
			n := map[string]any{"id": id, "type": c.NodeType, "title": c.Title, "position": pos, "width": d.DefaultWidth, "height": d.DefaultHeight, "metadata": m}
			plan.Operations = append(plan.Operations, canvas.CanvasOperation{Type: "create_node", Node: Raw(n)})
			plan.Bindings = append(plan.Bindings, Binding{key, id})
			plan.NodeIDs = append(plan.NodeIDs, id)
			keys[key] = id
			nodes[id] = n
		case "node.update", "node.arrange":
			n, err := resolve(c)
			if err != nil {
				return plan, err
			}
			id := String(n["id"])
			patch := c.Patch
			if c.Kind == "node.arrange" {
				if c.Position == nil {
					return plan, kernel.BadAuthRequest("arrange 缺少 position")
				}
				patch = map[string]json.RawMessage{"position": Raw(c.Position)}
			}
			if len(patch) == 0 {
				return plan, kernel.BadAuthRequest("patch 不能为空")
			}
			p, b := map[string]json.RawMessage{}, map[string]json.RawMessage{}
			for field, value := range patch {
				before, exists := c.ExpectedFields[field]
				if !exists {
					return plan, kernel.BadAuthRequest("修改字段必须提供 expectedFields: " + field)
				}
				path := field
				switch field {
				case "title":
					var title string
					if json.Unmarshal(value, &title) != nil || title == "" || utf8.RuneCountInString(title) > 240 {
						return plan, kernel.BadAuthRequest("标题无效")
					}
				case "content":
					var content string
					if String(n["type"]) != "text" || json.Unmarshal(value, &content) != nil || utf8.RuneCountInString(content) > 16000 {
						return plan, kernel.BadAuthRequest("文本正文无效")
					}
					path = "metadata.content"
				case "position":
					var pos Position
					if json.Unmarshal(value, &pos) != nil {
						return plan, kernel.BadAuthRequest("坐标无效")
					}
					if err := validatePosition(pos); err != nil {
						return plan, err
					}
				case "generationSpec":
					var spec contract.GenerationSpec
					if json.Unmarshal(value, &spec) != nil {
						return plan, kernel.BadAuthRequest("生成草稿无效")
					}
					if err := ValidateSpec(&spec); err != nil {
						return plan, err
					}
					if spec.Mode != String(n["type"]) {
						return plan, kernel.BadAuthRequest("生成模式与节点不一致")
					}
					path = "metadata.generationSpec"
				default:
					return plan, kernel.BadAuthRequest("不可修改的节点字段: " + field)
				}
				p[path], b[path] = value, before
			}
			plan.Operations = append(plan.Operations, canvas.CanvasOperation{Type: "patch_node", ID: id, Patch: p, Before: b})
			plan.NodeIDs = append(plan.NodeIDs, id)
		case "node.delete":
			n, err := resolve(c)
			if err != nil {
				return plan, err
			}
			if c.ExpectedHash == "" || Hash(n) != c.ExpectedHash {
				return plan, Conflict("canvas_conflict", "节点已变化，请读取后重新确认删除")
			}
			id := String(n["id"])
			plan.Operations = append(plan.Operations, canvas.CanvasOperation{Type: "remove_node", ID: id, Expected: Raw(n)})
			plan.DeletedIDs = append(plan.DeletedIDs, id)
			plan.NodeIDs = append(plan.NodeIDs, id)
			delete(nodes, id)
		case "node.connect":
			src, dst := nodes[c.SourceNodeID], nodes[c.TargetNodeID]
			if src == nil || dst == nil {
				return plan, kernel.NotFound("连线节点不存在")
			}
			if c.SourceNodeID == c.TargetNodeID {
				return plan, kernel.BadAuthRequest("不允许自连线")
			}
			r := capability.BuiltinRegistry()
			sd, sok := r.ResolveNode(String(src["type"]), String(Metadata(src)["workflowKind"]))
			dd, dok := r.ResolveNode(String(dst["type"]), String(Metadata(dst)["workflowKind"]))
			if !sok || !dok || !sd.Connection.CanSource {
				return plan, kernel.BadAuthRequest("节点不支持连线")
			}
			if err := dd.ValidateConnection(sd.InputKind); err != nil {
				return plan, kernel.BadAuthRequest(err.Error())
			}
			for _, e := range edges {
				if String(e["fromNodeId"]) == c.SourceNodeID && String(e["toNodeId"]) == c.TargetNodeID {
					return plan, Conflict("connection_conflict", "连线已存在")
				}
			}
			id := newID()
			e := map[string]any{"id": id, "fromNodeId": c.SourceNodeID, "toNodeId": c.TargetNodeID}
			plan.Operations = append(plan.Operations, canvas.CanvasOperation{Type: "create_connection", Connection: Raw(e)})
			plan.ConnectionIDs = append(plan.ConnectionIDs, id)
			plan.NodeIDs = append(plan.NodeIDs, c.SourceNodeID, c.TargetNodeID)
			edges[id] = e
		case "node.disconnect":
			e := edges[c.ConnectionID]
			if e == nil {
				return plan, kernel.NotFound("连线不存在")
			}
			if c.ExpectedHash == "" || Hash(e) != c.ExpectedHash {
				return plan, Conflict("canvas_conflict", "连线已变化")
			}
			plan.Operations = append(plan.Operations, canvas.CanvasOperation{Type: "remove_connection", ID: c.ConnectionID, Expected: Raw(e)})
			delete(edges, c.ConnectionID)
		default:
			return plan, kernel.BadAuthRequest(fmt.Sprintf("不支持命令 %q", c.Kind))
		}
	}
	return plan, nil
}
