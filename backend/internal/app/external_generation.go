package app

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
	"yingce/backend/internal/authoring"
	"yingce/backend/internal/canvas"
	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"
)

type ExternalQuote struct {
	ID                          string    `json:"id"`
	QuoteID                     string    `json:"quoteId"`
	CanvasID                    string    `json:"canvasId"`
	NodeID                      string    `json:"nodeId"`
	ExpiresAt                   time.Time `json:"expiresAt"`
	EstimatedChargeMicrocredits string    `json:"estimatedChargeMicrocredits"`
	MaxChargeMicrocredits       string    `json:"maxChargeMicrocredits"`
	ModelID                     string    `json:"modelId"`
	Mode                        string    `json:"mode"`
	SourceHash                  string    `json:"sourceHash"`
}

type ExternalSubmitRequest struct {
	OperationID           string `json:"operationId"`
	QuoteID               string `json:"quoteId"`
	MaxChargeMicrocredits string `json:"maxChargeMicrocredits"`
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
	if prep.Order != nil && prep.Order.BillingMode != "fixed_request" && prep.Order.BillingMode != "per_second" {
		return nil, nil, "", externalGenerationError(400, "unsupported_billing", "外部生成暂只支持可冻结费用的按次或按秒模型")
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

func (s *Service) ExternalGenerationQuote(ctx context.Context, p *ExternalPrincipal, req ExternalQuoteRequest) (*ExternalQuote, error) {
	if req.OperationID != "" {
		if err := authoring.ValidateOperationID(req.OperationID); err != nil {
			return nil, err
		}
		if err := s.ExternalAuthorize(ctx, p, "generation.submit", req.CanvasID); err != nil {
			return nil, err
		}
		if old, err := s.repo.AuthoringOperation(p.UserID, req.OperationID); err == nil {
			if old.Kind != "generation.quote" || old.RequestHash != authoring.Hash(req) {
				return nil, externalGenerationError(409, "operation_conflict", "同一操作 ID 请求不一致")
			}
			var out ExternalQuote
			if err = json.Unmarshal([]byte(old.ReceiptJSON), &out); err != nil {
				return nil, err
			}
			return &out, nil
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	}
	request, sourceHash, nodeID, err := s.externalGenerationRequest(ctx, p, req)
	if err != nil {
		return nil, err
	}
	task, order, priceHash, err := s.prepareExternalTask(p.UserID, request, math.MaxInt64)
	if err != nil {
		return nil, err
	}
	amount := int64(0)
	if order != nil {
		amount = order.AmountMicrocredits
	}
	encoded, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	row := model.AuthoringQuote{ID: newID(), UserID: p.UserID, GrantID: p.GrantID, CanvasID: req.CanvasID, NodeID: nodeID, RequestJSON: string(encoded), SourceHash: sourceHash, PriceHash: priceHash, AmountMicrocredits: amount, ExpiresAt: time.Now().UTC().Add(5 * time.Minute)}
	out := ExternalQuote{ID: row.ID, QuoteID: row.ID, CanvasID: row.CanvasID, NodeID: nodeID, ExpiresAt: row.ExpiresAt, EstimatedChargeMicrocredits: strconv.FormatInt(amount, 10), MaxChargeMicrocredits: strconv.FormatInt(amount, 10), ModelID: task.LogicalModelID, Mode: strings.TrimPrefix(task.Type, "canvas_"), SourceHash: sourceHash}
	err = s.repo.WithContext(ctx).Transaction(func(tx *repository.Repository) error {
		if e := s.ExternalAuthorizeRepository(ctx, tx, p, "generation.submit", req.CanvasID); e != nil {
			return e
		}
		if req.OperationID == "" {
			return tx.Create(&row)
		}
		op := &model.AuthoringOperation{UserID: p.UserID, ID: req.OperationID, GrantID: p.GrantID, ClientID: p.ClientID, CanvasID: req.CanvasID, Kind: "generation.quote", RequestHash: authoring.Hash(req), Status: "completed"}
		created, e := tx.TryCreateAuthoringOperation(op)
		if e != nil {
			return e
		}
		if !created {
			return replayExternalOperation(tx, p.UserID, req.OperationID, op.RequestHash, &out)
		}
		if e = tx.Create(&row); e != nil {
			return e
		}
		return finishExternalOperation(tx, op, out)
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *Service) ExternalGenerationSubmit(ctx context.Context, p *ExternalPrincipal, req ExternalSubmitRequest) (*ExternalGenerationReceipt, error) {
	if err := authoring.ValidateOperationID(req.OperationID); err != nil {
		return nil, err
	}
	maxCharge, err := strconv.ParseInt(req.MaxChargeMicrocredits, 10, 64)
	if err != nil || maxCharge < 0 || strconv.FormatInt(maxCharge, 10) != req.MaxChargeMicrocredits {
		return nil, externalGenerationError(400, "invalid_argument", "费用上限必须是非负微积分整数字符串")
	}
	quote, err := s.repo.AuthoringQuote(p.UserID, req.QuoteID)
	if err != nil {
		return nil, externalGenerationError(404, "not_found", "报价不存在")
	}
	if err = s.ExternalAuthorize(ctx, p, "generation.submit", quote.CanvasID); err != nil {
		return nil, err
	}
	if err = s.ExternalAuthorize(ctx, p, "canvas.write", quote.CanvasID); err != nil {
		return nil, err
	}
	hash := authoring.Hash(req)
	if old, e := s.repo.AuthoringOperation(p.UserID, req.OperationID); e == nil {
		if old.RequestHash != hash || old.Kind != "generation.submit" {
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
	if quote.AmountMicrocredits > maxCharge {
		return nil, externalGenerationError(409, "cost_limit_exceeded", "报价超过费用上限，未受理任务")
	}
	if quote.GrantID != p.GrantID {
		return nil, externalGenerationError(403, "client_scope_denied", "报价属于另一个客户端授权，请用当前授权重新报价")
	}
	if !quote.ExpiresAt.After(time.Now()) {
		return nil, externalGenerationError(409, "quote_expired", "报价已过期，请重新报价")
	}
	var request CreateTaskRequest
	if err = json.Unmarshal([]byte(quote.RequestJSON), &request); err != nil {
		return nil, err
	}
	if err = s.externalCheckRequestResources(ctx, p, quote.CanvasID, request); err != nil {
		return nil, err
	}
	task, order, priceHash, err := s.prepareExternalTask(p.UserID, request, maxCharge)
	if err != nil {
		return nil, err
	}
	if priceHash != quote.PriceHash {
		return nil, externalGenerationError(409, "quote_changed", "模型价格或配置已变化，请重新报价")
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
		if e := s.ExternalAuthorizeRepository(ctx, tx, p, "generation.submit", quote.CanvasID); e != nil {
			return e
		}
		if e := s.ExternalAuthorizeRepository(ctx, tx, p, "canvas.write", quote.CanvasID); e != nil {
			return e
		}
		if externalRequestHasResources(request) {
			if e := s.ExternalAuthorizeRepository(ctx, tx, p, "resource.read", quote.CanvasID); e != nil {
				return e
			}
		}
		fresh, e := tx.LockAuthoringQuote(p.UserID, quote.ID)
		if e != nil {
			return e
		}
		op := &model.AuthoringOperation{UserID: p.UserID, ID: req.OperationID, GrantID: p.GrantID, ClientID: p.ClientID, CanvasID: quote.CanvasID, Kind: "generation.submit", RequestHash: hash, Status: "completed"}
		created, e := tx.TryCreateAuthoringOperation(op)
		if e != nil {
			return e
		}
		if !created {
			old, e := tx.AuthoringOperation(p.UserID, req.OperationID)
			if e != nil {
				return e
			}
			if old.RequestHash != hash || old.Kind != op.Kind {
				return externalGenerationError(409, "operation_conflict", "同一操作 ID 请求不一致")
			}
			return json.Unmarshal([]byte(old.ReceiptJSON), &receipt)
		}
		if fresh.TaskID != "" {
			return externalGenerationError(409, "quote_consumed", "该报价已创建任务，请查看原操作")
		}
		if !fresh.ExpiresAt.After(time.Now()) {
			return externalGenerationError(409, "quote_expired", "报价已过期")
		}
		if e = tx.LockCanvasMutation(p.UserID, quote.CanvasID); e != nil {
			return e
		}
		project, e := tx.CanvasProjectForUser(p.UserID, quote.CanvasID)
		if e != nil {
			return e
		}
		spec, e := externalNodeSpec(project, quote.NodeID)
		if e != nil {
			return e
		}
		_, currentHash, _, e := s.externalRequestFromDocument(tx, p.UserID, project, quote.NodeID, spec)
		if e != nil {
			return e
		}
		if currentHash != quote.SourceHash {
			return externalGenerationError(409, "quote_changed", "草稿或参考素材已变化，请重新报价")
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
		if creationHash([]any{sig, amount, request.Input["config"]}) != quote.PriceHash {
			return externalGenerationError(409, "quote_changed", "价格配置已更新")
		}
		if e = createTaskWithStorageQuotaRepository(tx, task, order, policy); e != nil {
			return e
		}
		generation := &model.AuthoringGeneration{ID: newID(), UserID: p.UserID, GrantID: p.GrantID, QuoteID: quote.ID, OperationID: req.OperationID, CanvasID: quote.CanvasID, NodeID: quote.NodeID, TaskID: task.ID, WritebackState: "pending"}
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
		meta, _ := nodes[quote.NodeID]["metadata"].(map[string]any)
		patch := map[string]json.RawMessage{"metadata.taskId": authoring.Raw(task.ID), "metadata.status": authoring.Raw("loading"), "metadata.externalGenerationId": authoring.Raw(generation.ID)}
		before := map[string]json.RawMessage{"metadata.taskId": authoring.Raw(meta["taskId"]), "metadata.status": authoring.Raw(meta["status"]), "metadata.externalGenerationId": authoring.Raw(meta["externalGenerationId"])}
		_, e = canvas.New(tx, externalCanvasHost{canvasHost{svc: s}}).ApplyUserCanvasOperations(p.UserID, quote.CanvasID, canvas.CanvasOperationsRequest{MutationID: "external-generation:" + generation.ID, Operations: []canvas.CanvasOperation{{Type: "patch_node", ID: quote.NodeID, Patch: patch, Before: before}}})
		if e != nil {
			return e
		}
		fresh.TaskID = task.ID
		if e = tx.Save(fresh); e != nil {
			return e
		}
		receipt = ExternalGenerationReceipt{OperationID: req.OperationID, TaskID: task.ID, GenerationID: generation.ID, CanvasID: quote.CanvasID, NodeID: quote.NodeID, SubmissionState: "accepted", WritebackState: "pending"}
		body, e := json.Marshal(receipt)
		if e != nil {
			return e
		}
		op.ReceiptJSON = string(body)
		return tx.FinishAuthoringOperation(op)
	})
	s.storageMu.Unlock()
	if err != nil {
		return nil, err
	}
	s.wakeTaskDispatcher()
	return &receipt, nil
}
