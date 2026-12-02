package app

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
	"yingce/backend/internal/authoring"
	"yingce/backend/internal/canvas"
	"yingce/backend/internal/kernel"
	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"
)

type ExternalCanvasCreate struct {
	OperationID string `json:"operationId"`
	Title       string `json:"title"`
	ProjectID   string `json:"projectId,omitempty"`
}
type ExternalCanvasCommands = authoring.CommandsRequest
type ExternalCanvasNode = authoring.Node
type ExternalCanvasReceipt = authoring.Receipt
type ExternalCanvasConnection struct {
	ID           string `json:"id"`
	SourceNodeID string `json:"sourceNodeId"`
	TargetNodeID string `json:"targetNodeId"`
	Hash         string `json:"hash"`
}
type ExternalPage[T any] struct {
	Items      []T    `json:"items"`
	NextCursor string `json:"nextCursor,omitempty"`
}
type externalCanvasHost struct{ canvasHost }

func (h externalCanvasHost) WithStorageLock(fn func() error) error { return fn() }

func externalLimit(limit int) int {
	if limit < 1 {
		return 50
	}
	if limit > 100 {
		return 100
	}
	return limit
}
func externalNotFound(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return kernel.NotFound("对象不存在或无权访问")
	}
	return err
}

func (s *Service) ExternalCanvasList(ctx context.Context, p *ExternalPrincipal, after string, limit int) (ExternalPage[UserDataSummary], error) {
	result := ExternalPage[UserDataSummary]{Items: []UserDataSummary{}}
	if err := s.ExternalAuthorizeScope(ctx, p, "canvas.read"); err != nil {
		return result, err
	}
	rows, err := s.UserCanvasProjectSummaries(p.UserID)
	if err != nil {
		return result, err
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	limit = externalLimit(limit)
	for _, row := range rows {
		if row.ID <= after {
			continue
		}
		if err := s.ExternalAuthorize(ctx, p, "canvas.read", row.ID); err != nil {
			continue
		}
		if len(result.Items) == limit {
			result.NextCursor = result.Items[len(result.Items)-1].ID
			break
		}
		result.Items = append(result.Items, row)
	}
	return result, nil
}
func (s *Service) ExternalCanvasShow(ctx context.Context, p *ExternalPrincipal, id string) (UserDataSummary, error) {
	if err := s.ExternalAuthorize(ctx, p, "canvas.read", id); err != nil {
		return UserDataSummary{}, err
	}
	r, err := s.UserCanvasProjectMetadata(p.UserID, id)
	if err != nil {
		return UserDataSummary{}, externalNotFound(err)
	}
	return UserDataSummary{ID: r.ID, Title: r.Title, Revision: r.Revision, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}, nil
}
func (s *Service) externalCanvasDocument(ctx context.Context, p *ExternalPrincipal, id, scope string) (map[string]any, error) {
	if err := s.ExternalAuthorize(ctx, p, scope, id); err != nil {
		return nil, err
	}
	raw, err := s.UserCanvasProject(p.UserID, id)
	if err != nil {
		return nil, externalNotFound(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	return doc, nil
}
func (s *Service) ExternalCanvasNodes(ctx context.Context, p *ExternalPrincipal, id, after string, limit int, types, filterKeys []string) (ExternalPage[authoring.Node], error) {
	out := ExternalPage[authoring.Node]{Items: []authoring.Node{}}
	doc, err := s.externalCanvasDocument(ctx, p, id, "canvas.read")
	if err != nil {
		return out, err
	}
	bindings, err := s.repo.WithContext(ctx).CanvasObjectKeys(p.UserID, id)
	if err != nil {
		return out, err
	}
	keys := map[string]string{}
	for _, b := range bindings {
		if b.DeletedAt == nil {
			keys[b.ObjectID] = b.Key
		}
	}
	nodes := authoring.Nodes(doc)
	sort.Slice(nodes, func(i, j int) bool { return authoring.String(nodes[i]["id"]) < authoring.String(nodes[j]["id"]) })
	limit = externalLimit(limit)
	contains := func(xs []string, x string) bool {
		if len(xs) == 0 {
			return true
		}
		for _, v := range xs {
			if v == x {
				return true
			}
		}
		return false
	}
	for _, raw := range nodes {
		n := authoring.ProjectNode(raw, keys[authoring.String(raw["id"])])
		if n.ID <= after || !contains(types, n.Type) || !contains(filterKeys, n.Key) {
			continue
		}
		if len(out.Items) == limit {
			out.NextCursor = out.Items[len(out.Items)-1].ID
			break
		}
		out.Items = append(out.Items, n)
	}
	return out, nil
}
func (s *Service) ExternalCanvasNode(ctx context.Context, p *ExternalPrincipal, canvasID, nodeID, key string) (*authoring.Node, error) {
	doc, err := s.externalCanvasDocument(ctx, p, canvasID, "canvas.read")
	if err != nil {
		return nil, err
	}
	bindings, err := s.repo.WithContext(ctx).CanvasObjectKeys(p.UserID, canvasID)
	if err != nil {
		return nil, err
	}
	keys := map[string]string{}
	if key != "" {
		key, err = authoring.NormalizeKey(key)
		if err != nil {
			return nil, err
		}
	}
	for _, b := range bindings {
		if b.DeletedAt == nil {
			keys[b.ObjectID] = b.Key
			if b.Key == key && key != "" {
				if nodeID != "" && nodeID != b.ObjectID {
					return nil, kernel.BadAuthRequest("nodeId 与 key 不一致")
				}
				nodeID = b.ObjectID
			}
		}
	}
	for _, raw := range authoring.Nodes(doc) {
		if authoring.String(raw["id"]) == nodeID {
			n := authoring.ProjectNode(raw, keys[nodeID])
			if key != "" && n.Key != key {
				break
			}
			return &n, nil
		}
	}
	return nil, kernel.NotFound("节点不存在或已删除")
}

func (s *Service) ExternalCanvasConnections(ctx context.Context, p *ExternalPrincipal, id, after string, limit int) (ExternalPage[ExternalCanvasConnection], error) {
	out := ExternalPage[ExternalCanvasConnection]{Items: []ExternalCanvasConnection{}}
	doc, err := s.externalCanvasDocument(ctx, p, id, "canvas.read")
	if err != nil {
		return out, err
	}
	var edges []map[string]any
	if err := json.Unmarshal(authoring.Raw(doc["connections"]), &edges); err != nil {
		return out, err
	}
	sort.Slice(edges, func(i, j int) bool { return authoring.String(edges[i]["id"]) < authoring.String(edges[j]["id"]) })
	limit = externalLimit(limit)
	for _, edge := range edges {
		edgeID := authoring.String(edge["id"])
		if edgeID <= after {
			continue
		}
		if len(out.Items) == limit {
			out.NextCursor = out.Items[len(out.Items)-1].ID
			break
		}
		out.Items = append(out.Items, ExternalCanvasConnection{ID: edgeID, SourceNodeID: authoring.String(edge["fromNodeId"]), TargetNodeID: authoring.String(edge["toNodeId"]), Hash: authoring.Hash(edge)})
	}
	return out, nil
}

func (s *Service) ExternalCreateCanvas(ctx context.Context, p *ExternalPrincipal, req ExternalCanvasCreate) (authoring.Receipt, error) {
	var result authoring.Receipt
	if err := s.ExternalAuthorize(ctx, p, "canvas.write", ""); err != nil {
		return result, err
	}
	if err := authoring.ValidateOperationID(req.OperationID); err != nil {
		return result, err
	}
	if strings.TrimSpace(req.Title) == "" || utf8.RuneCountInString(req.Title) > 240 {
		return result, kernel.BadAuthRequest("画布标题不能为空且不超过 240 字")
	}
	s.storageMu.Lock()
	defer s.storageMu.Unlock()
	err := s.repo.WithContext(ctx).Transaction(func(tx *repository.Repository) error {
		if err := s.ExternalAuthorizeRepository(ctx, tx, p, "canvas.write", ""); err != nil {
			return err
		}
		op := model.AuthoringOperation{UserID: p.UserID, ID: req.OperationID, GrantID: p.GrantID, ClientID: p.ClientID, Kind: "canvas.create", RequestHash: authoring.Hash(req), Status: "accepted"}
		created, err := tx.TryCreateAuthoringOperation(&op)
		if err != nil {
			return err
		}
		if !created {
			return replayExternalOperation(tx, p.UserID, req.OperationID, op.RequestHash, &result)
		}
		id := kernel.NewID()
		patch := map[string]json.RawMessage{"title": authoring.Raw(req.Title)}
		if req.ProjectID != "" {
			patch["projectId"] = authoring.Raw(req.ProjectID)
		}
		summary, err := canvas.New(tx, externalCanvasHost{canvasHost{svc: s}}).ApplyUserCanvasOperations(p.UserID, id, canvas.CanvasOperationsRequest{MutationID: req.OperationID, Operations: []canvas.CanvasOperation{{Type: "create_canvas", ID: id, Patch: patch}}})
		if err != nil {
			return err
		}
		result = authoring.Receipt{OperationID: req.OperationID, CanvasID: id, Revision: summary.Revision, NodeIDs: []string{}, Status: "completed"}
		op.CanvasID = id
		return finishExternalOperation(tx, &op, result)
	})
	return result, err
}
func replayExternalOperation(tx *repository.Repository, userID, id, hash string, result any) error {
	op, err := tx.AuthoringOperation(userID, id)
	if err != nil {
		return err
	}
	if op.RequestHash != hash {
		return authoring.Conflict("operation_conflict", "同一 operationId 的请求内容不一致")
	}
	if op.Status != "completed" {
		return authoring.Conflict("submission_unknown", "操作结果尚未确认，请查询原操作")
	}
	return json.Unmarshal([]byte(op.ReceiptJSON), result)
}
func finishExternalOperation(tx *repository.Repository, op *model.AuthoringOperation, result any) error {
	raw, err := json.Marshal(result)
	if err != nil {
		return err
	}
	op.Status = "completed"
	op.ReceiptJSON = string(raw)
	return tx.FinishAuthoringOperation(op)
}

func (s *Service) ExternalApplyCanvasCommands(ctx context.Context, p *ExternalPrincipal, id string, req authoring.CommandsRequest) (authoring.Receipt, error) {
	return s.externalApplyCanvasCommands(ctx, p, id, req, "", nil)
}
func (s *Service) externalApplyCanvasCommands(ctx context.Context, p *ExternalPrincipal, id string, req authoring.CommandsRequest, resourceID string, resource *model.Resource) (authoring.Receipt, error) {
	var result authoring.Receipt
	if err := s.ExternalAuthorize(ctx, p, "canvas.write", id); err != nil {
		return result, err
	}
	if err := authoring.ValidateOperationID(req.OperationID); err != nil {
		return result, err
	}
	s.storageMu.Lock()
	defer s.storageMu.Unlock()
	err := s.repo.WithContext(ctx).Transaction(func(tx *repository.Repository) error {
		if err := s.ExternalAuthorizeRepository(ctx, tx, p, "canvas.write", id); err != nil {
			return err
		}
		if err := tx.LockCanvasMutation(p.UserID, id); err != nil {
			return err
		}
		op := model.AuthoringOperation{UserID: p.UserID, ID: req.OperationID, GrantID: p.GrantID, ClientID: p.ClientID, CanvasID: id, Kind: "canvas.commands", RequestHash: authoring.Hash(map[string]any{"canvasId": id, "request": req, "resourceId": resourceID}), Status: "accepted"}
		created, err := tx.TryCreateAuthoringOperation(&op)
		if err != nil {
			return err
		}
		if !created {
			return replayExternalOperation(tx, p.UserID, req.OperationID, op.RequestHash, &result)
		}
		project, err := tx.CanvasProjectForUser(p.UserID, id)
		if err != nil {
			return externalNotFound(err)
		}
		var doc map[string]any
		if err := json.Unmarshal([]byte(project.PayloadJSON), &doc); err != nil {
			return err
		}
		bindings, err := tx.CanvasObjectKeys(p.UserID, id)
		if err != nil {
			return err
		}
		keys := map[string]string{}
		for _, b := range bindings {
			keys[b.Key] = ""
			if b.DeletedAt == nil {
				keys[b.Key] = b.ObjectID
			}
		}
		plan, err := authoring.Compile(doc, req, keys, kernel.NewID)
		if err != nil {
			return err
		}
		if resource != nil {
			assetID, err := s.externalImportAsset(tx, p.UserID, resource, req.Commands[0].Title, req.OperationID)
			if err != nil {
				return err
			}
			for i := range plan.Operations {
				if plan.Operations[i].Type != "create_node" {
					continue
				}
				var n map[string]any
				_ = json.Unmarshal(plan.Operations[i].Node, &n)
				m := authoring.Metadata(n)
				m["resourceId"] = resource.ID
				m["assetId"] = assetID
				m["storageKey"] = "resource:" + resource.ID
				m["content"] = resourceFileURL(resource.ID)
				m["status"] = "success"
				m["mimeType"] = resource.MimeType
				m["width"] = resource.Width
				m["height"] = resource.Height
				m["naturalWidth"] = resource.Width
				m["naturalHeight"] = resource.Height
				n["metadata"] = m
				if resource.Width > 0 && resource.Height > 0 {
					n["height"] = 720.0 * float64(resource.Height) / float64(resource.Width)
				}
				plan.Operations[i].Node = authoring.Raw(n)
			}
		}
		if err := authoring.PlaceAutomaticNodes(doc, &plan); err != nil {
			return err
		}
		// Leases and mutation share the canvas row transaction, so an active editor cannot be displaced.
		proofs := []model.CanvasEditProof{}
		seen := map[string]bool{}
		for _, nodeID := range plan.NodeIDs {
			if seen[nodeID] {
				continue
			}
			seen[nodeID] = true
			proof := model.CanvasEditProof{NodeID: nodeID, SessionID: "external:" + p.GrantID}
			lease, err := tx.ChangeCanvasEditLease(p.UserID, id, proof, "acquire", kernel.NewID(), time.Now().UTC())
			if err != nil {
				return authoring.Conflict("canvas_conflict", "节点正在被编辑，请稍后重试")
			}
			proof.Token = lease.Token
			proofs = append(proofs, proof)
		}
		summary, err := canvas.New(tx, externalCanvasHost{canvasHost{svc: s}}).ApplyUserCanvasOperations(p.UserID, id, canvas.CanvasOperationsRequest{MutationID: req.OperationID, BaseRevision: req.BaseRevision, Operations: plan.Operations, EditProofs: proofs})
		if err != nil {
			return err
		}
		for _, b := range plan.Bindings {
			if err := tx.CreateCanvasObjectKey(&model.CanvasObjectKey{UserID: p.UserID, CanvasID: id, Key: b.Key, ObjectID: b.NodeID, ObjectType: "node", BindingRevision: 1}); err != nil {
				return err
			}
		}
		for _, nodeID := range plan.DeletedIDs {
			if err := tx.TombstoneCanvasObjectKey(p.UserID, id, nodeID); err != nil {
				return err
			}
		}
		for _, proof := range proofs {
			if _, err := tx.ChangeCanvasEditLease(p.UserID, id, proof, "release", "", time.Now().UTC()); err != nil {
				return err
			}
		}
		result = authoring.Receipt{OperationID: req.OperationID, CanvasID: id, Revision: summary.Revision, NodeIDs: plan.NodeIDs, ConnectionIDs: plan.ConnectionIDs, ResourceID: resourceID, Status: "completed"}
		return finishExternalOperation(tx, &op, result)
	})
	return result, err
}

func (s *Service) externalImportAsset(tx *repository.Repository, userID string, resource *model.Resource, title, operationID string) (string, error) {
	id := "ext_" + authoring.Hash(map[string]string{"user": userID, "operation": operationID})[:40]
	data := map[string]any{"storageKey": "resource:" + resource.ID, "mimeType": resource.MimeType, "bytes": resource.Size, "width": resource.Width, "height": resource.Height, "durationMs": resource.DurationMs}
	locator := "url"
	if resource.Kind == "image" {
		locator = "dataUrl"
	}
	data[locator] = resourceFileURL(resource.ID)
	raw := authoring.Raw(map[string]any{"id": id, "kind": resource.Kind, "category": model.AssetCategoryMaterial, "title": title, "coverUrl": resourceFileURL(resource.ID), "tags": []string{}, "data": data})
	asset, err := canvas.AssetFromJSON(userID, raw)
	if err != nil {
		return "", err
	}
	policy, err := s.RuntimePolicy()
	if err != nil {
		return "", err
	}
	usage, err := tx.UserStructuredStorageUsage(userID)
	if err != nil {
		return "", err
	}
	if err := validateStructuredStorageQuotaWithPolicy(usage, "asset", true, int64(len(raw)), policy.Resource); err != nil {
		return "", err
	}
	asset.CreatedBy = userID
	if err := tx.UpsertAsset(&asset); err != nil {
		return "", err
	}
	return id, nil
}

func (s *Service) ExternalEditLease(ctx context.Context, p *ExternalPrincipal, id string, req CanvasEditLeaseRequest) (map[string]any, error) {
	if err := s.ExternalAuthorize(ctx, p, "canvas.write", id); err != nil {
		return nil, err
	}
	if _, err := s.ExternalCanvasNode(ctx, p, id, req.NodeID, ""); err != nil {
		return nil, err
	}
	req.SessionID = "external:" + p.GrantID
	return s.ChangeUserCanvasEditLease(p.UserID, id, req)
}
