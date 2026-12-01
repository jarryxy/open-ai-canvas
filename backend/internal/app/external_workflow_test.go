package app

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"yingce/backend/internal/authoring"
	"yingce/backend/internal/model"
)

func TestExternalWorkflowDAGValidation(t *testing.T) {
	for _, items := range [][]ExternalWorkflowPlanItem{
		{{Key: "a", QuoteID: "q", DependsOn: []string{"a"}}},
		{{Key: "a", QuoteID: "q1", DependsOn: []string{"b"}}, {Key: "b", QuoteID: "q2", DependsOn: []string{"a"}}},
		{{Key: "a", QuoteID: "q1", DependsOn: []string{"missing"}}},
		{{Key: "a", QuoteID: "q"}, {Key: "b", QuoteID: "q"}},
	} {
		if validateExternalWorkflow(ExternalWorkflowPlanRequest{OperationID: "plan", Items: items}) == nil {
			t.Fatalf("invalid graph accepted: %+v", items)
		}
	}
}

func TestExternalWorkflowReplayRechecksGrantAndCanvasScope(t *testing.T) {
	s, db, p, c, n := externalGenerationFixture(t)
	ctx := context.Background()
	q, err := s.ExternalGenerationQuote(ctx, p, ExternalQuoteRequest{CanvasID: c, NodeID: n})
	if err != nil {
		t.Fatal(err)
	}
	req := ExternalWorkflowPlanRequest{OperationID: "private-workflow-plan", Items: []ExternalWorkflowPlanItem{{Key: "one", QuoteID: q.ID}}}
	if _, err = s.ExternalPlanWorkflow(ctx, p, req); err != nil {
		t.Fatal(err)
	}
	other := *p
	other.GrantID = "another-client-grant"
	other.ResourceSelector = ExternalResourceSelector{Mode: "selected", CanvasIDs: []string{"different-canvas"}}
	scopes, _ := json.Marshal(other.Scopes)
	selector, _ := json.Marshal(other.ResourceSelector)
	if err := db.Create(&model.ExternalClientGrant{ID: other.GrantID, UserID: other.UserID, ClientID: "other", ScopesJSON: string(scopes), SelectorJSON: string(selector), ExpiresAt: time.Now().Add(time.Hour)}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err = s.ExternalPlanWorkflow(ctx, &other, req); err == nil {
		t.Fatal("other selected grant read the original workflow receipt")
	}
	req.OperationID = "different-plan-same-quote"
	if _, err = s.ExternalPlanWorkflow(ctx, &other, req); err == nil {
		t.Fatal("other grant planned an unsubmitable foreign quote")
	}
	// Reusing the original grant identity is also insufficient after its scope changes.
	if err := db.Model(&model.ExternalClientGrant{}).Where("id = ?", p.GrantID).Update("selector_json", string(selector)).Error; err != nil {
		t.Fatal(err)
	}
	req.OperationID = "private-workflow-plan"
	if _, err = s.ExternalPlanWorkflow(ctx, p, req); err == nil {
		t.Fatal("replay bypassed the current selected-canvas restriction")
	}
}

func TestExternalDramaReceiptRequiresDramaReadScope(t *testing.T) {
	s, _, p, c, _ := externalGenerationFixture(t)
	ctx := context.Background()
	row := model.AuthoringOperation{UserID: p.UserID, ID: "drama-receipt", GrantID: p.GrantID, ClientID: p.ClientID, CanvasID: c, Kind: "drama.episode.update", RequestHash: "hash", Status: "completed", ReceiptJSON: `{"content":"private drama text"}`}
	if err := s.repo.Create(&row); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ExternalOperation(ctx, p, row.ID); err == nil {
		t.Fatal("canvas.read exposed a drama receipt")
	}
	items, err := s.ExternalOperations(ctx, p, "", 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items.Items {
		if item.ID == row.ID {
			t.Fatal("operation list exposed a drama receipt")
		}
	}
}
func TestExternalWorkflowBudgetRecoveryAndDependencyFailure(t *testing.T) {
	s, db, p, c, n := externalGenerationFixture(t)
	ctx := context.Background()
	first, err := s.ExternalGenerationQuote(ctx, p, ExternalQuoteRequest{CanvasID: c, NodeID: n})
	if err != nil {
		t.Fatal(err)
	}
	node, err := s.ExternalCanvasNode(ctx, p, c, n, "")
	if err != nil {
		t.Fatal(err)
	}
	next, err := s.ExternalApplyCanvasCommands(ctx, p, c, authoring.CommandsRequest{OperationID: "second-node", Commands: []authoring.Command{{Kind: "node.create", Key: "shot/two", NodeType: "image", Title: "Two", GenerationSpec: node.GenerationSpec}}})
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.ExternalGenerationQuote(ctx, p, ExternalQuoteRequest{CanvasID: c, NodeID: next.NodeIDs[0]})
	if err != nil {
		t.Fatal(err)
	}
	planReq := ExternalWorkflowPlanRequest{OperationID: "plan", Items: []ExternalWorkflowPlanItem{{Key: "a", QuoteID: first.ID}, {Key: "b", QuoteID: second.ID, DependsOn: []string{"a"}}}}
	plan, err := s.ExternalPlanWorkflow(ctx, p, planReq)
	if err != nil {
		t.Fatal(err)
	}
	replay, err := s.ExternalPlanWorkflow(ctx, p, planReq)
	if err != nil || replay.ID != plan.ID {
		t.Fatalf("plan replay %+v %v", replay, err)
	}
	if _, err = s.ExternalWorkflowAction(ctx, p, plan.ID, "run", ExternalWorkflowActionRequest{OperationID: "no-budget", MaxChargeMicrocredits: "0"}); err == nil {
		t.Fatal("budget bypass")
	}
	var count int64
	db.Model(&model.AuthoringGeneration{}).Count(&count)
	if count != 0 {
		t.Fatal("plan charged tasks")
	}
	if _, err = s.ExternalWorkflowAction(ctx, p, plan.ID, "run", ExternalWorkflowActionRequest{OperationID: "run", MaxChargeMicrocredits: plan.EstimatedMicrocredits}); err != nil {
		t.Fatal(err)
	}
	if err = s.ResumeExternalWorkflows(ctx, 10); err != nil {
		t.Fatal(err)
	}
	view, err := s.ExternalWorkflow(ctx, p, plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	taskID := view.Items[0].TaskID
	if taskID == "" || view.Items[1].TaskID != "" {
		t.Fatalf("dependency bypass %+v", view)
	}
	// Simulate loss of the scheduler's post-admission write; the command receipt is authoritative.
	db.Model(&model.AuthoringWorkflowItem{}).Where("workflow_id = ? AND key = ?", plan.ID, "a").Updates(map[string]any{"task_id": "", "status": "submitting"})
	if err = s.ResumeExternalWorkflows(ctx, 10); err != nil {
		t.Fatal(err)
	}
	view, err = s.ExternalWorkflow(ctx, p, plan.ID)
	if err != nil || view.Items[0].TaskID != taskID {
		t.Fatalf("original task was not recovered: %+v %v", view, err)
	}
	db.Model(&model.Task{}).Where("id = ?", taskID).Update("status", model.TaskStatusFailed)
	if err = s.ResumeExternalWorkflows(ctx, 10); err != nil {
		t.Fatal(err)
	}
	view, err = s.ExternalWorkflow(ctx, p, plan.ID)
	if err != nil || view.Status != "failed" || view.Items[1].Status != "blocked" {
		t.Fatalf("failed dependency did not block %+v %v", view, err)
	}
	db.Model(&model.AuthoringGeneration{}).Count(&count)
	if count != 1 {
		t.Fatalf("created duplicate/dependent tasks: %d", count)
	}
}
func TestExternalWorkflowCancelBeforeDispatch(t *testing.T) {
	s, db, p, c, n := externalGenerationFixture(t)
	ctx := context.Background()
	q, err := s.ExternalGenerationQuote(ctx, p, ExternalQuoteRequest{CanvasID: c, NodeID: n})
	if err != nil {
		t.Fatal(err)
	}
	plan, err := s.ExternalPlanWorkflow(ctx, p, ExternalWorkflowPlanRequest{OperationID: "cancel-plan", Items: []ExternalWorkflowPlanItem{{Key: "one", QuoteID: q.ID}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.ExternalWorkflowAction(ctx, p, plan.ID, "run", ExternalWorkflowActionRequest{OperationID: "start", MaxChargeMicrocredits: plan.EstimatedMicrocredits}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ExternalWorkflowAction(ctx, p, plan.ID, "cancel", ExternalWorkflowActionRequest{OperationID: "cancel"}); err != nil {
		t.Fatal(err)
	}
	if err = s.ResumeExternalWorkflows(ctx, 10); err != nil {
		t.Fatal(err)
	}
	view, err := s.ExternalWorkflow(ctx, p, plan.ID)
	if err != nil || view.Status != "cancelled" {
		t.Fatalf("cancel %+v %v", view, err)
	}
	var count int64
	db.Model(&model.AuthoringGeneration{}).Count(&count)
	if count != 0 {
		t.Fatal("cancel started generation")
	}
}
