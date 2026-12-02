package app

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	"gorm.io/gorm"
	"yingce/backend/internal/authoring"
	"yingce/backend/internal/canvas"
	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"
)

type ExternalTask struct {
	ID             string           `json:"id"`
	Status         model.TaskStatus `json:"status"`
	Progress       int              `json:"progress"`
	Error          string           `json:"error,omitempty"`
	GenerationID   string           `json:"generationId"`
	CanvasID       string           `json:"canvasId"`
	NodeID         string           `json:"nodeId"`
	WritebackState string           `json:"writebackState"`
	ResourceIDs    []string         `json:"resourceIds"`
}

func (s *Service) ExternalTask(ctx context.Context, p *ExternalPrincipal, id string) (*ExternalTask, error) {
	g, err := s.repo.AuthoringGenerationByTask(p.UserID, id)
	if err != nil {
		return nil, externalGenerationError(404, "not_found", "外部任务不存在或无权访问")
	}
	if err = s.ExternalAuthorize(ctx, p, "canvas.read", g.CanvasID); err != nil {
		return nil, err
	}
	task, err := s.repo.TaskForUser(p.UserID, id)
	if err != nil {
		return nil, err
	}
	if g.WritebackState == "pending" && externalTaskTerminal(task.Status) {
		if err = s.reconcileExternalGeneration(ctx, g, *task); err != nil {
			return nil, err
		}
		g, err = s.repo.AuthoringGenerationByTask(p.UserID, id)
		if err != nil {
			return nil, err
		}
	}
	summary := taskSummaryForOutput(*task)
	ids := externalTaskResourceIDs(task.ResultJSON)
	return &ExternalTask{ID: task.ID, Status: task.Status, Progress: task.Progress, Error: summary.Error, GenerationID: g.ID, CanvasID: g.CanvasID, NodeID: g.NodeID, WritebackState: g.WritebackState, ResourceIDs: ids}, nil
}

func externalTaskResourceIDs(raw string) []string {
	var value any
	_ = json.Unmarshal([]byte(raw), &value)
	ids := []string{}
	seen := map[string]bool{}
	var walk func(any)
	walk = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			for k, x := range v {
				if k == "resourceId" {
					if id, ok := x.(string); ok && id != "" && !seen[id] {
						seen[id] = true
						ids = append(ids, id)
					}
				}
				walk(x)
			}
		case []any:
			for _, x := range v {
				walk(x)
			}
		}
	}
	walk(value)
	return ids
}

func externalTaskTerminal(status model.TaskStatus) bool {
	return status == model.TaskStatusSucceeded || status == model.TaskStatusFailed || status == model.TaskStatusCancelled
}

func (s *Service) ExternalCancelTask(ctx context.Context, p *ExternalPrincipal, id, operationID string) (*ExternalTask, error) {
	if err := authoring.ValidateOperationID(operationID); err != nil {
		return nil, err
	}
	g, err := s.repo.AuthoringGenerationByTask(p.UserID, id)
	if err != nil {
		return nil, externalGenerationError(404, "not_found", "任务不存在")
	}
	if err = s.ExternalAuthorize(ctx, p, "generation.submit", g.CanvasID); err != nil {
		return nil, err
	}
	if err = s.ExternalAuthorize(ctx, p, "canvas.write", g.CanvasID); err != nil {
		return nil, err
	}
	op := &model.AuthoringOperation{UserID: p.UserID, ID: operationID, GrantID: p.GrantID, ClientID: p.ClientID, CanvasID: g.CanvasID, Kind: "task.cancel", RequestHash: authoring.Hash([]string{"task.cancel", id}), Status: "accepted"}
	var replay *ExternalTask
	err = s.repo.WithContext(ctx).Transaction(func(tx *repository.Repository) error {
		if e := s.ExternalAuthorizeRepository(ctx, tx, p, "generation.submit", g.CanvasID); e != nil {
			return e
		}
		if e := s.ExternalAuthorizeRepository(ctx, tx, p, "canvas.write", g.CanvasID); e != nil {
			return e
		}
		created, e := tx.TryCreateAuthoringOperation(op)
		if e != nil {
			return e
		}
		if created {
			return nil
		}
		old, e := tx.AuthoringOperation(p.UserID, operationID)
		if e != nil {
			return e
		}
		if old.Kind != op.Kind || old.RequestHash != op.RequestHash {
			return externalGenerationError(409, "operation_conflict", "同一操作 ID 请求不一致")
		}
		if old.Status == "completed" {
			return json.Unmarshal([]byte(old.ReceiptJSON), &replay)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if replay != nil {
		return replay, nil
	}
	// Cancellation is an idempotent state transition on the original task; it never creates an attempt.
	if _, err = s.taskLifecycle().cancelTask(ctx, p.UserID, id); err != nil {
		return nil, err
	}
	out, err := s.ExternalTask(ctx, p, id)
	if err != nil {
		return nil, err
	}
	if err = finishExternalOperation(s.repo, op, out); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) reconcileExternalGeneration(ctx context.Context, g *model.AuthoringGeneration, task model.Task) error {
	if !externalTaskTerminal(task.Status) {
		return nil
	}
	s.storageMu.Lock()
	defer s.storageMu.Unlock()
	return s.repo.WithContext(ctx).Transaction(func(tx *repository.Repository) error {
		if err := tx.LockCanvasMutation(g.UserID, g.CanvasID); err != nil {
			return err
		}
		project, err := tx.CanvasProjectForUser(g.UserID, g.CanvasID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return tx.SetAuthoringWriteback(g.ID, "detached")
		}
		if err != nil {
			return err
		}
		doc, err := creationDocument(project.PayloadJSON)
		if err != nil {
			return err
		}
		nodes, err := creationObjects(doc["nodes"])
		if err != nil {
			return err
		}
		node := nodes[g.NodeID]
		meta, _ := node["metadata"].(map[string]any)
		if node == nil || stringValue(meta["taskId"]) != task.ID || stringValue(meta["externalGenerationId"]) != g.ID {
			return tx.SetAuthoringWriteback(g.ID, "detached")
		}
		status := "error"
		if task.Status == model.TaskStatusSucceeded {
			status = "success"
		}
		patch := map[string]json.RawMessage{"metadata.status": authoring.Raw(status), "metadata.taskUpdatedAt": authoring.Raw(task.UpdatedAt.UTC().Format(time.RFC3339Nano))}
		before := map[string]json.RawMessage{"metadata.taskId": authoring.Raw(task.ID), "metadata.externalGenerationId": authoring.Raw(g.ID), "metadata.status": authoring.Raw(meta["status"]), "metadata.taskUpdatedAt": authoring.Raw(meta["taskUpdatedAt"])}
		patch["metadata.taskStatus"] = authoring.Raw(string(task.Status))
		before["metadata.taskStatus"] = authoring.Raw(meta["taskStatus"])
		if task.Status != model.TaskStatusSucceeded {
			patch["metadata.errorDetails"] = authoring.Raw(taskSummaryForOutput(task).Error)
			before["metadata.errorDetails"] = authoring.Raw(meta["errorDetails"])
		}
		if task.Status == model.TaskStatusSucceeded {
			resourceID, _ := taskOutputResource(task.ResultJSON, task.Type)
			if resourceID == "" {
				return tx.SetAuthoringWriteback(g.ID, "failed")
			}
			resource, err := tx.ResourceForUser(g.UserID, resourceID)
			if err != nil {
				return err
			}
			if resource.Status != model.ResourceStatusReady || !strings.HasPrefix(resource.MimeType, stringValue(node["type"])+"/") {
				return tx.SetAuthoringWriteback(g.ID, "failed")
			}
			assetID := generationMediaAssetID(task.ID, 0)
			if _, err := tx.AssetForUser(g.UserID, assetID); err != nil {
				return err
			}
			for key, value := range map[string]any{"assetId": assetID, "storageKey": "resource:" + resourceID, "resourceId": resourceID, "content": resourceFileURL(resourceID), "mimeType": resource.MimeType, "bytes": resource.Size, "naturalWidth": resource.Width, "naturalHeight": resource.Height, "durationMs": resource.DurationMs, "taskStatus": string(task.Status), "errorDetails": nil, "generationErrorCode": nil, "resourceReloadAvailable": nil, "failedPromptFingerprint": nil} {
				patch["metadata."+key] = authoring.Raw(value)
				before["metadata."+key] = authoring.Raw(meta[key])
			}
			if width, ok := node["width"].(float64); ok && width > 0 && resource.Width > 0 && resource.Height > 0 {
				patch["height"] = authoring.Raw(width * float64(resource.Height) / float64(resource.Width))
				before["height"] = authoring.Raw(node["height"])
			}
		}
		_, err = canvas.New(tx, externalCanvasHost{canvasHost{svc: s}}).ApplyUserCanvasOperations(g.UserID, g.CanvasID, canvas.CanvasOperationsRequest{MutationID: "external-result:" + g.ID, Operations: []canvas.CanvasOperation{{Type: "patch_node", ID: g.NodeID, Patch: patch, Before: before}}})
		if err != nil {
			return err
		}
		return tx.SetAuthoringWriteback(g.ID, "applied")
	})
}

// Durable generations remain pending across restarts; a missed completion callback is harmless.
func (s *Service) startExternalGenerationReconciler() {
	s.runWorkerLoop(func(ctx context.Context) {
		ticker := time.NewTicker(3 * time.Second)
		defer ticker.Stop()
		for {
			if err := s.ResumeExternalWorkflows(ctx, 100); err != nil {
				slog.Warn("external workflow reconciliation deferred", "error", err)
			}
			items, err := s.repo.PendingAuthoringGenerations(100)
			if err == nil {
				for i := range items {
					task, e := s.repo.TaskForUser(items[i].UserID, items[i].TaskID)
					if e == nil && externalTaskTerminal(task.Status) {
						if e = s.reconcileExternalGeneration(ctx, &items[i], *task); e != nil {
							slog.Warn("external generation writeback deferred", "generation", items[i].ID, "error", e)
						}
					}
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	})
}

func (s *Service) ExternalModels(ctx context.Context, p *ExternalPrincipal, mode string) ([]ExternalModel, error) {
	canvasID := ""
	if p.ResourceSelector.Mode == "selected" && len(p.ResourceSelector.CanvasIDs) > 0 {
		canvasID = p.ResourceSelector.CanvasIDs[0]
	}
	if err := s.ExternalAuthorize(ctx, p, "canvas.read", canvasID); err != nil {
		return nil, err
	}
	user, err := s.repo.User(p.UserID)
	if err != nil {
		return nil, err
	}
	if mode != "" && mode != "image" && mode != "video" && mode != "audio" {
		return nil, externalGenerationError(400, "invalid_argument", "未知生成模式")
	}
	catalog, err := s.ModelCatalogForUser(user, nil)
	if err != nil {
		return nil, err
	}
	items := []ExternalModel{}
	for _, channel := range catalog.Channels {
		for _, m := range channel.Models {
			if mode != "" && m.Capability != mode {
				continue
			}
			if m.Capability != "image" && m.Capability != "video" && m.Capability != "audio" {
				continue
			}
			items = append(items, ExternalModel{PublicChannelModel: m, ModelSelection: map[string]string{"kind": "channel", "channelId": channel.ID, "modelKey": m.ModelKey}})
		}
	}
	return items, nil
}

type ExternalModel struct {
	PublicChannelModel
	ModelSelection map[string]string `json:"modelSelection"`
}
