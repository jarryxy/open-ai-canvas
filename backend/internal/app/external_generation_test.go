package app

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"
	"yingce/backend/internal/authoring"
	"yingce/backend/internal/canvas/contract"
	"yingce/backend/internal/model"
)

func externalGenerationFixture(t *testing.T) (*Service, *gorm.DB, *ExternalPrincipal, string, string) {
	t.Helper()
	s, db, _, _ := creationTestService(t)
	lm := seedAgentLogicalImageModel(t, s, db)
	p := &ExternalPrincipal{UserID: "user", GrantID: "external-test-grant", ClientID: "test", Space: "personal", Scopes: []string{"canvas.read", "canvas.write", "resource.read", "resource.write", "generation.submit"}, ResourceSelector: ExternalResourceSelector{Mode: "all_in_space"}}
	scopes, _ := json.Marshal(p.Scopes)
	selector, _ := json.Marshal(p.ResourceSelector)
	if err := db.Create(&model.ExternalClientGrant{ID: p.GrantID, UserID: p.UserID, ClientID: p.ClientID, ScopesJSON: string(scopes), SelectorJSON: string(selector), ExpiresAt: time.Now().Add(time.Hour)}).Error; err != nil {
		t.Fatal(err)
	}
	c, err := s.ExternalCreateCanvas(context.Background(), p, ExternalCanvasCreate{OperationID: "fixture-canvas", Title: "CLI test"})
	if err != nil {
		t.Fatal(err)
	}
	spec := &contract.GenerationSpec{Version: 1, Mode: "image", Prompt: "A small blue square", ModelSelection: &contract.ModelSelection{Kind: "logical", LogicalModelID: lm.ID}, TextInputMode: "prompt-only", ReferenceBindings: []contract.ReferenceBinding{}}
	n, err := s.ExternalApplyCanvasCommands(context.Background(), p, c.CanvasID, authoring.CommandsRequest{OperationID: "fixture-node", Commands: []authoring.Command{{Kind: "node.create", Key: "shot/one", NodeType: "image", Title: "One", GenerationSpec: spec}}})
	if err != nil {
		t.Fatal(err)
	}
	return s, db, p, c.CanvasID, n.NodeIDs[0]
}

func TestExternalGenerationAtomicReplayAndBudget(t *testing.T) {
	s, db, p, c, n := externalGenerationFixture(t)
	ctx := context.Background()
	quote, err := s.ExternalGenerationQuote(ctx, p, ExternalQuoteRequest{CanvasID: c, NodeID: n})
	if err != nil {
		t.Fatal(err)
	}
	bad := ExternalSubmitRequest{OperationID: "budget-rejected", QuoteID: quote.ID, MaxChargeMicrocredits: "0"}
	if _, err = s.ExternalGenerationSubmit(ctx, p, bad); err == nil {
		t.Fatal("budget bypass")
	}
	var count int64
	db.Model(&model.AuthoringGeneration{}).Count(&count)
	if count != 0 {
		t.Fatal("rejected budget created generation")
	}
	req := ExternalSubmitRequest{OperationID: "submission-one", QuoteID: quote.ID, MaxChargeMicrocredits: quote.MaxChargeMicrocredits}
	first, err := s.ExternalGenerationSubmit(ctx, p, req)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.ExternalGenerationSubmit(ctx, p, req)
	if err != nil || first.TaskID != second.TaskID {
		t.Fatalf("replay: %v %v", second, err)
	}
	req.OperationID = "other-operation"
	if _, err = s.ExternalGenerationSubmit(ctx, p, req); err == nil {
		t.Fatal("consumed quote reused")
	}
	db.Model(&model.AuthoringGeneration{}).Count(&count)
	if count != 1 {
		t.Fatalf("generations %d", count)
	}
	db.Model(&model.BillingOrder{}).Where("task_id = ?", first.TaskID).Count(&count)
	if count != 1 {
		t.Fatalf("billing orders %d", count)
	}
}

func TestExternalGenerationRejectsChangedDraftAndRevokedGrant(t *testing.T) {
	s, db, p, c, n := externalGenerationFixture(t)
	ctx := context.Background()
	q, err := s.ExternalGenerationQuote(ctx, p, ExternalQuoteRequest{CanvasID: c, NodeID: n})
	if err != nil {
		t.Fatal(err)
	}
	node, err := s.ExternalCanvasNode(ctx, p, c, n, "")
	if err != nil {
		t.Fatal(err)
	}
	beforeSpec := authoring.Raw(node.GenerationSpec)
	node.GenerationSpec.Prompt = "Changed prompt"
	_, err = s.ExternalApplyCanvasCommands(ctx, p, c, authoring.CommandsRequest{OperationID: "edit-draft", Commands: []authoring.Command{{Kind: "node.update", NodeID: n, ExpectedHash: node.Hash, ExpectedFields: map[string]json.RawMessage{"generationSpec": beforeSpec}, Patch: map[string]json.RawMessage{"generationSpec": authoring.Raw(node.GenerationSpec)}}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.ExternalGenerationSubmit(ctx, p, ExternalSubmitRequest{OperationID: "stale-quote", QuoteID: q.ID, MaxChargeMicrocredits: q.MaxChargeMicrocredits}); err == nil {
		t.Fatal("changed draft accepted")
	}
	now := time.Now()
	db.Model(&model.ExternalClientGrant{}).Where("id = ?", p.GrantID).Update("revoked_at", now)
	if _, err = s.ExternalGenerationQuote(ctx, p, ExternalQuoteRequest{CanvasID: c, NodeID: n}); err == nil {
		t.Fatal("revoked grant accepted")
	}
}

func TestExternalGenerationConcurrentSingleAdmission(t *testing.T) {
	s, db, p, c, n := externalGenerationFixture(t)
	ctx := context.Background()
	q, err := s.ExternalGenerationQuote(ctx, p, ExternalQuoteRequest{CanvasID: c, NodeID: n})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan *ExternalGenerationReceipt, 4)
	errs := make(chan error, 4)
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, e := s.ExternalGenerationSubmit(ctx, p, ExternalSubmitRequest{OperationID: "same-concurrent-op", QuoteID: q.ID, MaxChargeMicrocredits: q.MaxChargeMicrocredits})
			results <- r
			errs <- e
		}()
	}
	wg.Wait()
	close(results)
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	id := ""
	for r := range results {
		if id != "" && id != r.TaskID {
			t.Fatal("duplicate task")
		}
		id = r.TaskID
	}
	var count int64
	db.Model(&model.AuthoringGeneration{}).Count(&count)
	if count != 1 {
		t.Fatalf("count=%d", count)
	}
}

func TestExternalGenerationWritebackDoesNotOverwriteNewTask(t *testing.T) {
	s, db, p, c, n := externalGenerationFixture(t)
	ctx := context.Background()
	q, err := s.ExternalGenerationQuote(ctx, p, ExternalQuoteRequest{CanvasID: c, NodeID: n})
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.ExternalGenerationSubmit(ctx, p, ExternalSubmitRequest{OperationID: "writeback-one", QuoteID: q.ID, MaxChargeMicrocredits: q.MaxChargeMicrocredits})
	if err != nil {
		t.Fatal(err)
	}
	project, err := s.repo.CanvasProjectForUser(p.UserID, c)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	json.Unmarshal([]byte(project.PayloadJSON), &doc)
	for _, node := range authoring.Nodes(doc) {
		if authoring.String(node["id"]) == n {
			authoring.Metadata(node)["taskId"] = "newer-task"
		}
	}
	b, _ := json.Marshal(doc)
	if err = db.Model(&model.CanvasProject{}).Where("id = ?", c).Update("payload_json", string(b)).Error; err != nil {
		t.Fatal(err)
	}
	db.Model(&model.Task{}).Where("id = ?", r.TaskID).Updates(map[string]any{"status": model.TaskStatusFailed, "error": "test failure"})
	got, err := s.ExternalTask(ctx, p, r.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	if got.WritebackState != "detached" {
		t.Fatalf("state %s", got.WritebackState)
	}
}

func TestExternalGenerationQuoteCannotCrossGrants(t *testing.T) {
	s, db, p, c, n := externalGenerationFixture(t)
	ctx := context.Background()
	q, err := s.ExternalGenerationQuote(ctx, p, ExternalQuoteRequest{OperationID: "durable-quote", CanvasID: c, NodeID: n})
	if err != nil {
		t.Fatal(err)
	}
	replayed, err := s.ExternalGenerationQuote(ctx, p, ExternalQuoteRequest{OperationID: "durable-quote", CanvasID: c, NodeID: n})
	if err != nil || replayed.ID != q.ID {
		t.Fatalf("quote replay: %v %v", replayed, err)
	}
	other := *p
	other.GrantID = "other-grant"
	scopes, _ := json.Marshal(other.Scopes)
	selector, _ := json.Marshal(other.ResourceSelector)
	if err = db.Create(&model.ExternalClientGrant{ID: other.GrantID, UserID: p.UserID, ClientID: p.ClientID, ScopesJSON: string(scopes), SelectorJSON: string(selector), ExpiresAt: time.Now().Add(time.Hour)}).Error; err != nil {
		t.Fatal(err)
	}
	_, err = s.ExternalGenerationSubmit(ctx, &other, ExternalSubmitRequest{OperationID: "cross-grant", QuoteID: q.ID, MaxChargeMicrocredits: q.MaxChargeMicrocredits})
	if err == nil {
		t.Fatal("another grant submitted a frozen quote")
	}
	var count int64
	db.Model(&model.Task{}).Count(&count)
	if count != 0 {
		t.Fatalf("rejected request created %d tasks", count)
	}
}

func TestExternalGenerationTextReferenceRequiresTextNode(t *testing.T) {
	s, _, p, c, n := externalGenerationFixture(t)
	project, err := s.repo.CanvasProjectForUser(p.UserID, c)
	if err != nil {
		t.Fatal(err)
	}
	spec, err := externalNodeSpec(project, n)
	if err != nil {
		t.Fatal(err)
	}
	spec.TextInputMode = "append-sources"
	spec.ReferenceBindings = []contract.ReferenceBinding{{ID: "bad-text", NodeID: n, MediaType: "text", Role: "source-text", Resolution: "latest"}}
	if _, _, _, err = s.externalRequestFromDocument(s.repo, p.UserID, project, n, spec); err == nil {
		t.Fatal("image accepted as source-text")
	}
}

func TestExternalGenerationFailedTaskWritesVisibleFailure(t *testing.T) {
	s, db, p, c, n := externalGenerationFixture(t)
	ctx := context.Background()
	q, err := s.ExternalGenerationQuote(ctx, p, ExternalQuoteRequest{CanvasID: c, NodeID: n})
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.ExternalGenerationSubmit(ctx, p, ExternalSubmitRequest{OperationID: "failed-writeback", QuoteID: q.ID, MaxChargeMicrocredits: q.MaxChargeMicrocredits})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Model(&model.Task{}).Where("id = ?", r.TaskID).Updates(map[string]any{"status": model.TaskStatusFailed, "error": "upstream rejected request"}).Error; err != nil {
		t.Fatal(err)
	}
	result, err := s.ExternalTask(ctx, p, r.TaskID)
	if err != nil || result.WritebackState != "applied" {
		t.Fatalf("failure writeback: %v %v", result, err)
	}
	project, err := s.repo.CanvasProjectForUser(p.UserID, c)
	if err != nil {
		t.Fatal(err)
	}
	doc, _ := creationDocument(project.PayloadJSON)
	nodes, _ := creationObjects(doc["nodes"])
	meta, _ := nodes[n]["metadata"].(map[string]any)
	if meta["taskStatus"] != "failed" || meta["status"] != "error" || meta["errorDetails"] != result.Error {
		t.Fatalf("stale node failure state: %v", meta)
	}
}
