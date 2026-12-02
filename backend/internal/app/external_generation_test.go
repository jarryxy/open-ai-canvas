package app

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"
	"yingce/backend/internal/authoring"
	"yingce/backend/internal/canvas/contract"
	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"
)

func TestExternalGenerationInsufficientCreditsRollbackAndRetry(t *testing.T) {
	for _, restricted := range []bool{false, true} {
		name := "empty_balance"
		if restricted {
			name = "video_only_pool"
		}
		t.Run(name, func(t *testing.T) {
			s, db, p, c, n := externalGenerationFixture(t)
			ctx := context.Background()
			updates := map[string]any{"available_microcredits": 0}
			want := "积分不足，请先使用兑换码充值"
			if restricted {
				updates["video_available_microcredits"] = 10000
				want = (&repository.InsufficientPoolCreditsError{Capability: model.RedeemCapabilityImage}).Error()
			}
			if err := db.Model(&model.CreditAccount{}).Where("user_id = ?", p.UserID).Updates(updates).Error; err != nil {
				t.Fatal(err)
			}
			account := func() model.CreditAccount {
				t.Helper()
				var a model.CreditAccount
				if err := db.Where("user_id = ?", p.UserID).First(&a).Error; err != nil {
					t.Fatal(err)
				}
				return a
			}
			before := account()
			canvasBefore, err := s.repo.CanvasProjectForUser(p.UserID, c)
			if err != nil {
				t.Fatal(err)
			}
			req := ExternalSubmitRequest{OperationID: "retry-after-funding", CanvasID: c, NodeID: n}
			got, err := s.ExternalGenerationSubmit(ctx, p, req)
			var appErr *AppError
			if got != nil || !errors.As(err, &appErr) || appErr.Status != 400 || appErr.Message != want {
				t.Fatalf("receipt=%v error=%v", got, err)
			}
			assertCount := func(row any, expected int64) {
				t.Helper()
				var count int64
				query := db.Model(row)
				if _, ok := row.(*model.AuthoringOperation); ok {
					query = query.Where("id = ?", req.OperationID)
				}
				if err := query.Count(&count).Error; err != nil {
					t.Fatal(err)
				}
				if count != expected {
					t.Fatalf("%T count=%d want=%d", row, count, expected)
				}
			}
			rows := []any{&model.Task{}, &model.BillingOrder{}, &model.AuthoringGeneration{}, &model.AuthoringOperation{}}
			for _, row := range rows {
				assertCount(row, 0)
			}
			if after := account(); !reflect.DeepEqual(before, after) {
				t.Fatalf("account changed on rejection: before=%+v after=%+v", before, after)
			}
			canvasAfter, err := s.repo.CanvasProjectForUser(p.UserID, c)
			if err != nil {
				t.Fatal(err)
			}
			if canvasBefore.PayloadJSON != canvasAfter.PayloadJSON {
				t.Fatal("rejected submission modified canvas")
			}
			if err := db.Model(&model.CreditAccount{}).Where("user_id = ?", p.UserID).Update("available_microcredits", 10000).Error; err != nil {
				t.Fatal(err)
			}
			first, err := s.ExternalGenerationSubmit(ctx, p, req)
			if err != nil {
				t.Fatal(err)
			}
			funded := account()
			if funded.ReservedMicrocredits != 100 || funded.AvailableMicrocredits != 9900 {
				t.Fatalf("unexpected reservation: %+v", funded)
			}
			second, err := s.ExternalGenerationSubmit(ctx, p, req)
			if err != nil || !reflect.DeepEqual(first, second) {
				t.Fatalf("replay=%+v error=%v", second, err)
			}
			for _, row := range rows {
				assertCount(row, 1)
			}
			if after := account(); !reflect.DeepEqual(funded, after) {
				t.Fatal("replay changed account")
			}
		})
	}
}

func externalGenerationFixture(t *testing.T) (*Service, *gorm.DB, *ExternalPrincipal, string, string) {
	t.Helper()
	s, db, _, _ := creationTestService(t)
	seedAgentLogicalImageModel(t, s, db)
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
	spec := &contract.GenerationSpec{Version: 1, Mode: "image", Prompt: "A small blue square", ModelSelection: &contract.ModelSelection{Kind: "channel", ChannelID: "agent-image-channel", ModelKey: "gpt-image-2.5-sunburst"}, TextInputMode: "prompt-only", ReferenceBindings: []contract.ReferenceBinding{}}
	n, err := s.ExternalApplyCanvasCommands(context.Background(), p, c.CanvasID, authoring.CommandsRequest{OperationID: "fixture-node", Commands: []authoring.Command{{Kind: "node.create", Key: "shot/one", NodeType: "image", Title: "One", GenerationSpec: spec}}})
	if err != nil {
		t.Fatal(err)
	}
	return s, db, p, c.CanvasID, n.NodeIDs[0]
}

func TestExternalGenerationAtomicReplayAndBudget(t *testing.T) {
	s, db, p, c, n := externalGenerationFixture(t)
	ctx := context.Background()
	bad := ExternalSubmitRequest{OperationID: "budget-rejected", CanvasID: c, NodeID: n, MaxChargeMicrocredits: "0"}
	if _, err := s.ExternalGenerationSubmit(ctx, p, bad); err == nil {
		t.Fatal("budget bypass")
	}
	var count int64
	db.Model(&model.AuthoringGeneration{}).Count(&count)
	if count != 0 {
		t.Fatal("rejected budget created generation")
	}
	req := ExternalSubmitRequest{OperationID: "submission-one", CanvasID: c, NodeID: n}
	first, err := s.ExternalGenerationSubmit(ctx, p, req)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.ExternalGenerationSubmit(ctx, p, req)
	if err != nil || first.TaskID != second.TaskID {
		t.Fatalf("replay: %v %v", second, err)
	}
	req.MaxChargeMicrocredits = "999999"
	if _, err = s.ExternalGenerationSubmit(ctx, p, req); err == nil {
		t.Fatal("operation accepted changed request")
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
	node, err := s.ExternalCanvasNode(ctx, p, c, n, "")
	if err != nil {
		t.Fatal(err)
	}
	expectedHash := creationHash(node.GenerationSpec)
	beforeSpec := authoring.Raw(node.GenerationSpec)
	node.GenerationSpec.Prompt = "Changed prompt"
	_, err = s.ExternalApplyCanvasCommands(ctx, p, c, authoring.CommandsRequest{OperationID: "edit-draft", Commands: []authoring.Command{{Kind: "node.update", NodeID: n, ExpectedHash: node.Hash, ExpectedFields: map[string]json.RawMessage{"generationSpec": beforeSpec}, Patch: map[string]json.RawMessage{"generationSpec": authoring.Raw(node.GenerationSpec)}}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.ExternalGenerationSubmit(ctx, p, ExternalSubmitRequest{OperationID: "changed-draft", CanvasID: c, NodeID: n, ExpectedSpecHash: expectedHash}); err == nil {
		t.Fatal("changed draft accepted")
	}
	now := time.Now()
	db.Model(&model.ExternalClientGrant{}).Where("id = ?", p.GrantID).Update("revoked_at", now)
	if _, err = s.ExternalGenerationSubmit(ctx, p, ExternalSubmitRequest{OperationID: "revoked", CanvasID: c, NodeID: n}); err == nil {
		t.Fatal("revoked grant accepted")
	}
}

func TestExternalGenerationConcurrentSingleAdmission(t *testing.T) {
	s, db, p, c, n := externalGenerationFixture(t)
	ctx := context.Background()
	var wg sync.WaitGroup
	results := make(chan *ExternalGenerationReceipt, 4)
	errs := make(chan error, 4)
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, e := s.ExternalGenerationSubmit(ctx, p, ExternalSubmitRequest{OperationID: "same-concurrent-op", CanvasID: c, NodeID: n})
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
	r, err := s.ExternalGenerationSubmit(ctx, p, ExternalSubmitRequest{OperationID: "writeback-one", CanvasID: c, NodeID: n})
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

func TestExternalGenerationReplayCannotCrossGrants(t *testing.T) {
	s, db, p, c, n := externalGenerationFixture(t)
	ctx := context.Background()
	req := ExternalSubmitRequest{OperationID: "grant-replay", CanvasID: c, NodeID: n}
	if _, err := s.ExternalGenerationSubmit(ctx, p, req); err != nil {
		t.Fatal(err)
	}
	other := *p
	other.GrantID = "other-grant"
	scopes, _ := json.Marshal(other.Scopes)
	selector, _ := json.Marshal(other.ResourceSelector)
	if err := db.Create(&model.ExternalClientGrant{ID: other.GrantID, UserID: p.UserID, ClientID: p.ClientID, ScopesJSON: string(scopes), SelectorJSON: string(selector), ExpiresAt: time.Now().Add(time.Hour)}).Error; err != nil {
		t.Fatal(err)
	}
	_, err := s.ExternalGenerationSubmit(ctx, &other, req)
	if err == nil {
		t.Fatal("another grant replayed the original submission")
	}
	var count int64
	db.Model(&model.Task{}).Count(&count)
	if count != 1 {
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
	r, err := s.ExternalGenerationSubmit(ctx, p, ExternalSubmitRequest{OperationID: "failed-writeback", CanvasID: c, NodeID: n})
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

func TestExternalModelsUseSystemCatalogWithoutLogicalModels(t *testing.T) {
	s, db, p, _, _ := externalGenerationFixture(t)
	if err := db.Where("1 = 1").Delete(&model.LogicalModel{}).Error; err != nil {
		t.Fatal(err)
	}
	s.invalidateRouteCatalog()
	items, err := s.ExternalModels(context.Background(), p, "image")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ID != "agent-image-cm" || items[0].ModelSelection["kind"] != "channel" || items[0].ModelSelection["channelId"] != "agent-image-channel" {
		t.Fatalf("catalog: %+v", items)
	}
	all, err := s.ExternalModels(context.Background(), p, "")
	if err != nil || len(all) != len(items) {
		t.Fatalf("unfiltered catalog: %+v %v", all, err)
	}
}

func TestExternalVideoCatalogDoesNotRequireGenerationInputs(t *testing.T) {
	s, db, p, _, _ := externalGenerationFixture(t)
	config := DefaultModelCapabilityConfigForModel(string(model.ChannelInterfaceVolcengineArkVideo), "reference-only")
	config.Video.Operations = []string{"image_to_video"}
	config.Video.DefaultOperation = "image_to_video"
	if err := db.Create(&model.ChannelModel{ID: "external-video", ChannelID: "agent-image-channel", ModelKey: "reference-only", Capability: "video", Protocol: model.ChannelInterfaceVolcengineArkVideo, CapabilityConfigJSON: mustEncodeModelCapabilityConfig(t, config), BillingMode: "per_second", PriceConfigured: true, Enabled: true}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.ChannelModelPriceTier{ID: "external-video-tier", ChannelModelID: "external-video", SelectorKey: "{}", SelectorJSON: "{}", BillingMode: "per_second", UnitPriceMicrocredits: 1, PriceConfigured: true, Enabled: true}).Error; err != nil {
		t.Fatal(err)
	}
	items, err := s.ExternalModels(context.Background(), p, "video")
	if err != nil || len(items) != 1 || items[0].ID != "external-video" {
		t.Fatalf("video catalog: %+v %v", items, err)
	}
}
