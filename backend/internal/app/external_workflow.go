package app

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"time"

	"gorm.io/gorm"
	"yingce/backend/internal/authoring"
	"yingce/backend/internal/kernel"
	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"
)

type ExternalWorkflowPlanItem struct {
	Key       string   `json:"key"`
	QuoteID   string   `json:"quoteId"`
	DependsOn []string `json:"dependsOn"`
}
type ExternalWorkflowPlanRequest struct {
	OperationID string                     `json:"operationId"`
	Items       []ExternalWorkflowPlanItem `json:"items"`
}
type ExternalWorkflowActionRequest struct {
	OperationID           string `json:"operationId"`
	MaxChargeMicrocredits string `json:"maxChargeMicrocredits,omitempty"`
}
type ExternalWorkflowItemView struct {
	Key                   string   `json:"key"`
	QuoteID               string   `json:"quoteId"`
	DependsOn             []string `json:"dependsOn"`
	Status                string   `json:"status"`
	OperationID           string   `json:"operationId"`
	TaskID                string   `json:"taskId,omitempty"`
	Reason                string   `json:"reason,omitempty"`
	MaxChargeMicrocredits string   `json:"maxChargeMicrocredits"`
}
type ExternalWorkflowView struct {
	ID                    string                     `json:"id"`
	Status                string                     `json:"status"`
	EstimatedMicrocredits string                     `json:"estimatedMicrocredits"`
	MaxChargeMicrocredits string                     `json:"maxChargeMicrocredits"`
	Items                 []ExternalWorkflowItemView `json:"items"`
}

func externalWorkflowView(row *model.AuthoringWorkflow, items []model.AuthoringWorkflowItem) ExternalWorkflowView {
	v := ExternalWorkflowView{ID: row.ID, Status: row.Status, EstimatedMicrocredits: strconv.FormatInt(row.EstimatedMicrocredits, 10), MaxChargeMicrocredits: strconv.FormatInt(row.MaxChargeMicrocredits, 10), Items: []ExternalWorkflowItemView{}}
	for _, i := range items {
		deps := []string{}
		_ = json.Unmarshal([]byte(i.DependsJSON), &deps)
		v.Items = append(v.Items, ExternalWorkflowItemView{Key: i.Key, QuoteID: i.QuoteID, DependsOn: deps, Status: i.Status, OperationID: i.OperationID, TaskID: i.TaskID, Reason: i.Reason, MaxChargeMicrocredits: strconv.FormatInt(i.MaxChargeMicrocredits, 10)})
	}
	return v
}
func validateExternalWorkflow(req ExternalWorkflowPlanRequest) error {
	if err := authoring.ValidateOperationID(req.OperationID); err != nil {
		return err
	}
	if len(req.Items) == 0 || len(req.Items) > 100 {
		return kernel.BadAuthRequest("工作流必须包含 1–100 项")
	}
	byKey := map[string]ExternalWorkflowPlanItem{}
	quotes := map[string]bool{}
	for _, item := range req.Items {
		key, err := authoring.NormalizeKey(item.Key)
		if err != nil || key != item.Key {
			return kernel.BadAuthRequest("工作流 key 必须是规范化稳定 key")
		}
		if _, exists := byKey[item.Key]; exists || quotes[item.QuoteID] || item.QuoteID == "" {
			return kernel.BadAuthRequest("工作流 key 和 quoteId 必须有效且唯一")
		}
		byKey[item.Key] = item
		quotes[item.QuoteID] = true
	}
	states := map[string]int{}
	var visit func(string) error
	visit = func(key string) error {
		if states[key] == 1 {
			return kernel.BadAuthRequest("工作流依赖存在环")
		}
		if states[key] == 2 {
			return nil
		}
		item, exists := byKey[key]
		if !exists {
			return kernel.BadAuthRequest("工作流引用不存在的依赖")
		}
		states[key] = 1
		seen := map[string]bool{}
		for _, dep := range item.DependsOn {
			if seen[dep] {
				return kernel.BadAuthRequest("工作流依赖重复")
			}
			seen[dep] = true
			if err := visit(dep); err != nil {
				return err
			}
		}
		states[key] = 2
		return nil
	}
	for _, item := range req.Items {
		if err := visit(item.Key); err != nil {
			return err
		}
	}
	return nil
}
func (s *Service) ExternalPlanWorkflow(ctx context.Context, p *ExternalPrincipal, req ExternalWorkflowPlanRequest) (ExternalWorkflowView, error) {
	var out ExternalWorkflowView
	if err := s.ExternalAuthorizeScope(ctx, p, "generation.submit"); err != nil {
		return out, err
	}
	if err := validateExternalWorkflow(req); err != nil {
		return out, err
	}
	err := s.repo.WithContext(ctx).Transaction(func(tx *repository.Repository) error {
		if _, err := tx.ExternalGrant(p.GrantID, true); err != nil {
			return err
		}
		op := model.AuthoringOperation{UserID: p.UserID, ID: req.OperationID, GrantID: p.GrantID, ClientID: p.ClientID, Kind: "workflow.plan", RequestHash: authoring.Hash(req), Status: "accepted"}
		created, err := tx.TryCreateAuthoringOperation(&op)
		if err != nil {
			return err
		}
		if !created {
			previous, err := tx.AuthoringOperation(p.UserID, req.OperationID)
			if err != nil {
				return err
			}
			if previous.GrantID != p.GrantID || previous.Kind != "workflow.plan" {
				return kernel.Forbidden("请使用创建工作流时的客户端授权")
			}
			if err := replayExternalOperation(tx, p.UserID, req.OperationID, op.RequestHash, &out); err != nil {
				return err
			}
			items, err := tx.AuthoringWorkflowItems(out.ID)
			if err != nil {
				return err
			}
			for _, item := range items {
				if err := s.ExternalAuthorizeRepository(ctx, tx, p, "generation.submit", item.CanvasID); err != nil {
					return err
				}
				if err := s.ExternalAuthorizeRepository(ctx, tx, p, "canvas.write", item.CanvasID); err != nil {
					return err
				}
			}
			return nil
		}
		row := model.AuthoringWorkflow{ID: kernel.NewID(), UserID: p.UserID, GrantID: p.GrantID, ClientID: p.ClientID, Status: "planned"}
		items := make([]model.AuthoringWorkflowItem, 0, len(req.Items))
		for _, item := range req.Items {
			q, err := tx.AuthoringQuote(p.UserID, item.QuoteID)
			if err != nil {
				return externalNotFound(err)
			}
			if q.GrantID != p.GrantID {
				return kernel.Forbidden("工作流必须使用当前客户端授权创建的报价")
			}
			if err := s.ExternalAuthorizeRepository(ctx, tx, p, "generation.submit", q.CanvasID); err != nil {
				return err
			}
			if err := s.ExternalAuthorizeRepository(ctx, tx, p, "canvas.write", q.CanvasID); err != nil {
				return err
			}
			if !q.ExpiresAt.After(time.Now()) || q.TaskID != "" {
				return authoring.Conflict("quote_expired", "工作流报价已过期或已使用，请重新规划")
			}
			if q.AmountMicrocredits < 0 || row.EstimatedMicrocredits > math.MaxInt64-q.AmountMicrocredits {
				return kernel.BadAuthRequest("工作流费用超出范围")
			}
			row.EstimatedMicrocredits += q.AmountMicrocredits
			items = append(items, model.AuthoringWorkflowItem{WorkflowID: row.ID, Key: item.Key, QuoteID: q.ID, CanvasID: q.CanvasID, DependsJSON: string(authoring.Raw(item.DependsOn)), MaxChargeMicrocredits: q.AmountMicrocredits, OperationID: "wf_" + authoring.Hash([]string{row.ID, item.Key}), Status: "pending"})
		}
		if err := tx.Create(&row); err != nil {
			return err
		}
		for i := range items {
			if err := tx.Create(&items[i]); err != nil {
				return err
			}
		}
		out = externalWorkflowView(&row, items)
		return finishExternalOperation(tx, &op, out)
	})
	return out, err
}
func (s *Service) ExternalWorkflow(ctx context.Context, p *ExternalPrincipal, id string) (ExternalWorkflowView, error) {
	if err := s.ExternalAuthorizeScope(ctx, p, "canvas.read"); err != nil {
		return ExternalWorkflowView{}, err
	}
	row, err := s.repo.WithContext(ctx).AuthoringWorkflow(p.UserID, id)
	if err != nil {
		return ExternalWorkflowView{}, externalNotFound(err)
	}
	items, err := s.repo.WithContext(ctx).AuthoringWorkflowItems(id)
	if err != nil {
		return ExternalWorkflowView{}, err
	}
	for _, item := range items {
		if err := s.ExternalAuthorize(ctx, p, "canvas.read", item.CanvasID); err != nil {
			return ExternalWorkflowView{}, err
		}
	}
	return externalWorkflowView(row, items), nil
}
func (s *Service) ExternalWorkflowAction(ctx context.Context, p *ExternalPrincipal, id, action string, req ExternalWorkflowActionRequest) (ExternalWorkflowView, error) {
	var out ExternalWorkflowView
	if err := authoring.ValidateOperationID(req.OperationID); err != nil {
		return out, err
	}
	if err := s.ExternalAuthorizeScope(ctx, p, "generation.submit"); err != nil {
		return out, err
	}
	if action != "run" && action != "resume" && action != "cancel" {
		return out, kernel.BadAuthRequest("工作流操作无效")
	}
	err := s.repo.WithContext(ctx).Transaction(func(tx *repository.Repository) error {
		if _, err := tx.ExternalGrant(p.GrantID, true); err != nil {
			return err
		}
		row, err := tx.LockAuthoringWorkflow(p.UserID, id)
		if err != nil {
			return externalNotFound(err)
		}
		if row.GrantID != p.GrantID {
			return kernel.Forbidden("请使用创建工作流时的客户端授权")
		}
		items, err := tx.AuthoringWorkflowItems(id)
		if err != nil {
			return err
		}
		for _, item := range items {
			if err := s.ExternalAuthorizeRepository(ctx, tx, p, "generation.submit", item.CanvasID); err != nil {
				return err
			}
			if err := s.ExternalAuthorizeRepository(ctx, tx, p, "canvas.write", item.CanvasID); err != nil {
				return err
			}
		}
		op := model.AuthoringOperation{UserID: p.UserID, ID: req.OperationID, GrantID: p.GrantID, ClientID: p.ClientID, Kind: "workflow." + action, RequestHash: authoring.Hash([]any{id, action, req}), Status: "accepted"}
		created, err := tx.TryCreateAuthoringOperation(&op)
		if err != nil {
			return err
		}
		if !created {
			return replayExternalOperation(tx, p.UserID, req.OperationID, op.RequestHash, &out)
		}
		switch action {
		case "run":
			limit, err := strconv.ParseInt(req.MaxChargeMicrocredits, 10, 64)
			if err != nil || limit < 0 || strconv.FormatInt(limit, 10) != req.MaxChargeMicrocredits {
				return kernel.BadAuthRequest("费用上限必须是非负微积分整数字符串")
			}
			if row.Status != "planned" {
				return authoring.Conflict("workflow_conflict", "工作流已启动，请恢复原任务")
			}
			if row.EstimatedMicrocredits > limit {
				return authoring.Conflict("cost_limit_exceeded", "工作流报价总额超过预算")
			}
			row.MaxChargeMicrocredits = limit
			row.Status = "running"
		case "resume":
			if row.Status == "planned" {
				return authoring.Conflict("cost_approval_required", "工作流尚未批准预算，请先 run")
			}
			if row.Status == "waiting_approval" {
				return authoring.Conflict("quote_expired", "报价或输入已变化，请检查原任务后显式重新规划未开始项")
			}
		case "cancel":
			if row.Status != "succeeded" && row.Status != "failed" && row.Status != "cancelled" {
				row.Status = "cancelling"
			}
		}
		if err := tx.SaveAuthoringWorkflow(row); err != nil {
			return err
		}
		out = externalWorkflowView(row, items)
		return finishExternalOperation(tx, &op, out)
	})
	return out, err
}

// ResumeExternalWorkflows resumes the same item operation identities. Unknown admission
// replays only its original quote and operation; it never invents a new paid attempt.
func (s *Service) ResumeExternalWorkflows(ctx context.Context, limit int) error {
	if limit < 1 || limit > 100 {
		limit = 20
	}
	rows, err := s.repo.WithContext(ctx).PendingAuthoringWorkflows(limit)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := s.resumeExternalWorkflow(ctx, row); err != nil && !errors.Is(err, repository.ErrExternalWorkflowLease) {
			return err
		}
	}
	return nil
}
func (s *Service) resumeExternalWorkflow(ctx context.Context, row model.AuthoringWorkflow) error {
	owner := kernel.NewID()
	claimed, err := s.repo.WithContext(ctx).ClaimAuthoringWorkflow(row.UserID, row.ID, owner, time.Now().UTC())
	if err != nil || !claimed {
		return err
	}
	defer s.repo.ReleaseAuthoringWorkflow(row.UserID, row.ID, owner)
	g, err := s.repo.ExternalGrant(row.GrantID, false)
	if err != nil {
		return err
	}
	p := &ExternalPrincipal{UserID: row.UserID, GrantID: row.GrantID, ClientID: row.ClientID, Space: "personal"}
	_ = json.Unmarshal([]byte(g.ScopesJSON), &p.Scopes)
	_ = json.Unmarshal([]byte(g.SelectorJSON), &p.ResourceSelector)
	items, err := s.repo.AuthoringWorkflowItems(row.ID)
	if err != nil {
		return err
	}
	states := map[string]string{}
	for _, item := range items {
		states[item.Key] = item.Status
	}
	for index := range items {
		item := &items[index]
		fresh, err := s.repo.AuthoringWorkflow(row.UserID, row.ID)
		if err != nil {
			return err
		}
		if fresh.LeaseOwner != owner {
			return repository.ErrExternalWorkflowLease
		}
		cancel := fresh.Status == "cancelling"
		if item.TaskID != "" {
			task, err := s.repo.TaskForUser(row.UserID, item.TaskID)
			if err != nil {
				return err
			}
			if cancel && !externalTaskTerminal(task.Status) {
				if _, err := s.taskLifecycle().cancelTask(ctx, row.UserID, item.TaskID); err != nil {
					return err
				}
			}
			switch task.Status {
			case model.TaskStatusSucceeded:
				item.Status = "succeeded"
			case model.TaskStatusFailed:
				item.Status = "failed"
			case model.TaskStatusCancelled:
				item.Status = "cancelled"
			default:
				item.Status = "running"
			}
		} else if cancel && (item.Status == "waiting_approval" || item.Status == "blocked") {
			item.Status = "cancelled"
		} else if item.Status == "pending" || item.Status == "submitting" || item.Status == "uncertain" {
			if cancel && item.Status == "pending" {
				item.Status = "cancelled"
			} else if cancel {
				// Cancellation never replays an admission whose result is unknown.
				// Reconcile its durable receipt first; the original server call may still finish.
				op, readErr := s.repo.AuthoringOperation(row.UserID, item.OperationID)
				if readErr == nil {
					var receipt ExternalGenerationReceipt
					if err := json.Unmarshal([]byte(op.ReceiptJSON), &receipt); err != nil {
						return err
					}
					if receipt.TaskID == "" {
						return authoring.Conflict("workflow_conflict", "生成回执缺少任务身份")
					}
					item.TaskID = receipt.TaskID
					item.Status = "running"
				} else if errors.Is(readErr, gorm.ErrRecordNotFound) {
					item.Status = "uncertain"
					item.Reason = "cancellation_pending_submission"
				} else {
					return readErr
				}
			} else {
				dependencies := []string{}
				_ = json.Unmarshal([]byte(item.DependsJSON), &dependencies)
				ready := true
				for _, dep := range dependencies {
					if states[dep] == "waiting_approval" {
						item.Status = "waiting_approval"
						item.Reason = "dependency_waiting_approval"
						ready = false
						break
					}
					if states[dep] == "failed" || states[dep] == "blocked" || states[dep] == "cancelled" {
						item.Status = "blocked"
						item.Reason = "dependency_failed"
						ready = false
						break
					}
					if states[dep] != "succeeded" {
						ready = false
					}
				}
				if ready {
					item.Status = "submitting"
					if err := s.repo.UpdateAuthoringWorkflowItem(row.UserID, owner, item); err != nil {
						return err
					}
					receipt, submitErr := s.ExternalGenerationSubmit(ctx, p, ExternalSubmitRequest{OperationID: item.OperationID, QuoteID: item.QuoteID, MaxChargeMicrocredits: strconv.FormatInt(item.MaxChargeMicrocredits, 10)})
					if submitErr == nil {
						item.TaskID = receipt.TaskID
						item.Status = "running"
						item.Reason = ""
					} else {
						var appErr *kernel.AppError
						if errors.As(submitErr, &appErr) && appErr.Status >= 400 && appErr.Status < 500 {
							item.Status = "waiting_approval"
							item.Reason = string(appErr.Reason)
						} else {
							item.Status = "uncertain"
							item.Reason = "submission_unknown"
						}
					}
				}
			}
		}
		states[item.Key] = item.Status
		if err := s.repo.UpdateAuthoringWorkflowItem(row.UserID, owner, item); err != nil {
			return err
		}
	}
	return s.repo.WithContext(ctx).Transaction(func(tx *repository.Repository) error {
		fresh, err := tx.LockAuthoringWorkflow(row.UserID, row.ID)
		if err != nil {
			return err
		}
		if fresh.LeaseOwner != owner {
			return repository.ErrExternalWorkflowLease
		}
		live, err := tx.AuthoringWorkflowItems(row.ID)
		if err != nil {
			return err
		}
		active, waiting, failed := false, false, false
		for _, item := range live {
			switch item.Status {
			case "pending", "running", "submitting", "uncertain":
				active = true
			case "waiting_approval":
				waiting = true
			case "failed", "blocked", "cancelled":
				failed = true
			}
		}
		if !active {
			if fresh.Status == "cancelling" {
				fresh.Status = "cancelled"
			} else if waiting {
				fresh.Status = "waiting_approval"
			} else if failed {
				fresh.Status = "failed"
			} else {
				fresh.Status = "succeeded"
			}
		}
		return tx.SaveAuthoringWorkflow(fresh)
	})
}
