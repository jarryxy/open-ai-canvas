package app

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strconv"

	"gorm.io/gorm"
	"yingce/backend/internal/authoring"
	"yingce/backend/internal/canvas"
	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"
)

type ExternalSubmitRequest struct {
	OperationID           string `json:"operationId"`
	CanvasID              string `json:"canvasId"`
	NodeID                string `json:"nodeId,omitempty"`
	Key                   string `json:"key,omitempty"`
	MaxChargeMicrocredits string `json:"maxChargeMicrocredits,omitempty"`
	ExpectedSpecHash      string `json:"-"`
}

type ExternalGenerationReceipt struct {
	OperationID     string `json:"operationId"`
	TaskID          string `json:"taskId"`
	GenerationID    string `json:"generationId"`
	CanvasID        string `json:"canvasId"`
	NodeID          string `json:"nodeId"`
	SubmissionState string `json:"submissionState"`
	WritebackState  string `json:"writebackState"`
}

func (s *Service) prepareExternalTask(userID string, req CreateTaskRequest, maxCharge int64) (*model.Task, *model.BillingOrder, string, error) {
	prep := &creationTaskPreparation{}
	req.creationPrepare = prep
	req.admission = &taskAdmission{ID: newID(), MaxCharge: maxCharge}
	task, err := s.CreateTask(userID, req)
	if err != nil {
		return nil, nil, "", err
	}
	if prep.Order != nil && prep.Order.BillingMode != "fixed_request" && prep.Order.BillingMode != "per_second" && prep.Order.BillingMode != "token" {
		return nil, nil, "", externalGenerationError(400, "unsupported_billing", "外部生成暂只支持按次、按秒或 Token 计费模型")
	}
	var input map[string]any
	if err = json.Unmarshal([]byte(task.InputJSON), &input); err != nil {
		return nil, nil, "", err
	}
	config, _ := input["config"].(map[string]any)
	signature, err := s.repo.CreationPriceSignature(task, stringValue(config["channelId"]), stringValue(config["model"]))
	if err != nil {
		return nil, nil, "", err
	}
	amount := int64(0)
	if prep.Order != nil {
		amount = prep.Order.AmountMicrocredits
	}
	return task, prep.Order, creationHash([]any{signature, amount, req.Input["config"]}), nil
}

func (s *Service) ExternalGenerationSubmit(ctx context.Context, p *ExternalPrincipal, req ExternalSubmitRequest) (*ExternalGenerationReceipt, error) {
	if err := authoring.ValidateOperationID(req.OperationID); err != nil {
		return nil, err
	}
	maxCharge := int64(math.MaxInt64)
	var err error
	if req.MaxChargeMicrocredits != "" {
		maxCharge, err = strconv.ParseInt(req.MaxChargeMicrocredits, 10, 64)
		if err != nil || maxCharge < 0 || strconv.FormatInt(maxCharge, 10) != req.MaxChargeMicrocredits {
			return nil, externalGenerationError(400, "invalid_argument", "费用上限必须是非负微积分整数字符串")
		}
	}
	if req.CanvasID == "" || (req.NodeID == "") == (req.Key == "") {
		return nil, externalGenerationError(400, "invalid_argument", "需要画布和唯一节点标识")
	}
	if err = s.ExternalAuthorize(ctx, p, "generation.submit", req.CanvasID); err != nil {
		return nil, err
	}
	if err = s.ExternalAuthorize(ctx, p, "canvas.write", req.CanvasID); err != nil {
		return nil, err
	}
	hash := authoring.Hash(req)
	if old, e := s.repo.AuthoringOperation(p.UserID, req.OperationID); e == nil {
		if old.GrantID != p.GrantID || old.RequestHash != hash || old.Kind != "generation.submit" {
			return nil, externalGenerationError(409, "operation_conflict", "同一操作 ID 不能使用不同请求")
		}
		var receipt ExternalGenerationReceipt
		if e = json.Unmarshal([]byte(old.ReceiptJSON), &receipt); e != nil {
			return nil, e
		}
		return &receipt, nil
	} else if !errors.Is(e, gorm.ErrRecordNotFound) {
		return nil, e
	}
	// Background workflow dispatch must enforce the same write gate as HTTP admission.
	if err = s.RequireStorageWritable(p.UserID); err != nil {
		return nil, err
	}
	request, sourceHash, nodeID, err := s.externalGenerationRequest(ctx, p, ExternalGenerationTarget{CanvasID: req.CanvasID, NodeID: req.NodeID, Key: req.Key})
	if err != nil {
		return nil, err
	}
	if req.ExpectedSpecHash != "" {
		node, e := s.ExternalCanvasNode(ctx, p, req.CanvasID, nodeID, "")
		if e != nil {
			return nil, e
		}
		if creationHash(node.GenerationSpec) != req.ExpectedSpecHash {
			return nil, externalGenerationError(409, "draft_changed", "工作流草稿已变化，请重新规划")
		}
	}
	task, order, priceHash, err := s.prepareExternalTask(p.UserID, request, maxCharge)
	if err != nil {
		return nil, err
	}
	var protected map[string]any
	if err = json.Unmarshal([]byte(task.InputJSON), &protected); err != nil {
		return nil, err
	}
	if err = s.protectTaskSecrets(protected); err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(protected)
	if err != nil {
		return nil, err
	}
	task.InputJSON = string(encoded)
	if order != nil {
		task.BillingOrderID = order.ID
	}
	policy, err := s.RuntimePolicy()
	if err != nil {
		return nil, err
	}
	var receipt ExternalGenerationReceipt
	s.storageMu.Lock()
	err = s.repo.WithContext(ctx).Transaction(func(tx *repository.Repository) error {
		if e := s.ExternalAuthorizeRepository(ctx, tx, p, "generation.submit", req.CanvasID); e != nil {
			return e
		}
		if e := s.ExternalAuthorizeRepository(ctx, tx, p, "canvas.write", req.CanvasID); e != nil {
			return e
		}
		if externalRequestHasResources(request) {
			if e := s.ExternalAuthorizeRepository(ctx, tx, p, "resource.read", req.CanvasID); e != nil {
				return e
			}
		}
		op := &model.AuthoringOperation{UserID: p.UserID, ID: req.OperationID, GrantID: p.GrantID, ClientID: p.ClientID, CanvasID: req.CanvasID, Kind: "generation.submit", RequestHash: hash, Status: "completed"}
		created, e := tx.TryCreateAuthoringOperation(op)
		if e != nil {
			return e
		}
		if !created {
			old, e := tx.AuthoringOperation(p.UserID, req.OperationID)
			if e != nil {
				return e
			}
			if old.GrantID != p.GrantID || old.RequestHash != hash || old.Kind != op.Kind {
				return externalGenerationError(409, "operation_conflict", "同一操作 ID 请求不一致")
			}
			return json.Unmarshal([]byte(old.ReceiptJSON), &receipt)
		}
		if e = tx.LockCanvasMutation(p.UserID, req.CanvasID); e != nil {
			return e
		}
		project, e := tx.CanvasProjectForUser(p.UserID, req.CanvasID)
		if e != nil {
			return e
		}
		spec, e := externalNodeSpec(project, nodeID)
		if e != nil {
			return e
		}
		_, currentHash, _, e := s.externalRequestFromDocument(tx, p.UserID, project, nodeID, spec)
		if e != nil {
			return e
		}
		if currentHash != sourceHash {
			return externalGenerationError(409, "submission_changed", "草稿或参考素材已变化，请重新提交")
		}
		// Re-read current pricing under the same transaction before reserving money.
		var preparedInput map[string]any
		if e = json.Unmarshal(encoded, &preparedInput); e != nil {
			return e
		}
		config, _ := preparedInput["config"].(map[string]any)
		sig, e := tx.CreationPriceSignature(task, stringValue(config["channelId"]), stringValue(config["model"]))
		if e != nil {
			return e
		}
		amount := int64(0)
		if order != nil {
			amount = order.AmountMicrocredits
		}
		if creationHash([]any{sig, amount, request.Input["config"]}) != priceHash {
			return externalGenerationError(409, "submission_changed", "价格配置已更新")
		}
		if e = createTaskWithStorageQuotaRepository(tx, task, order, policy); e != nil {
			return e
		}
		generation := &model.AuthoringGeneration{ID: newID(), UserID: p.UserID, GrantID: p.GrantID, OperationID: req.OperationID, CanvasID: req.CanvasID, NodeID: nodeID, TaskID: task.ID, WritebackState: "pending"}
		if e = tx.Create(generation); e != nil {
			return e
		}
		doc, e := creationDocument(project.PayloadJSON)
		if e != nil {
			return e
		}
		nodes, e := creationObjects(doc["nodes"])
		if e != nil {
			return e
		}
		meta, _ := nodes[nodeID]["metadata"].(map[string]any)
		patch := map[string]json.RawMessage{"metadata.taskId": authoring.Raw(task.ID), "metadata.status": authoring.Raw("loading"), "metadata.externalGenerationId": authoring.Raw(generation.ID)}
		before := map[string]json.RawMessage{"metadata.taskId": authoring.Raw(meta["taskId"]), "metadata.status": authoring.Raw(meta["status"]), "metadata.externalGenerationId": authoring.Raw(meta["externalGenerationId"])}
		_, e = canvas.New(tx, externalCanvasHost{canvasHost{svc: s}}).ApplyUserCanvasOperations(p.UserID, req.CanvasID, canvas.CanvasOperationsRequest{MutationID: "external-generation:" + generation.ID, Operations: []canvas.CanvasOperation{{Type: "patch_node", ID: nodeID, Patch: patch, Before: before}}})
		if e != nil {
			return e
		}
		receipt = ExternalGenerationReceipt{OperationID: req.OperationID, TaskID: task.ID, GenerationID: generation.ID, CanvasID: req.CanvasID, NodeID: nodeID, SubmissionState: "accepted", WritebackState: "pending"}
		body, e := json.Marshal(receipt)
		if e != nil {
			return e
		}
		op.ReceiptJSON = string(body)
		return tx.FinishAuthoringOperation(op)
	})
	s.storageMu.Unlock()
	if err = normalizeTaskAdmissionError(err, policy.Task.ActiveTaskLimit); err != nil {
		return nil, err
	}
	s.wakeTaskDispatcher()
	return &receipt, nil
}
