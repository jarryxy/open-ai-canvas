package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
	"yingce/backend/internal/auth"
	"yingce/backend/internal/authoring"
	"yingce/backend/internal/canvas/contract"
	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"
	"yingce/backend/internal/service"
)

func TestExternalGenerationHTTPAdmissionErrors(t *testing.T) {
	router, db, _ := profileHandlerFixture(t)
	svc := service.New(repository.New(db), t.TempDir())
	t.Cleanup(func() { _ = svc.Close() })
	RegisterExternalGenerationRoutes(router.Group("/api"), svc)
	p := &service.ExternalPrincipal{UserID: "profile-user", GrantID: "generation-grant", ClientID: "test", Space: "personal", Scopes: []string{"canvas.read", "canvas.write", "generation.submit"}, ResourceSelector: service.ExternalResourceSelector{Mode: "all_in_space"}}
	scopes, _ := json.Marshal(p.Scopes)
	selector, _ := json.Marshal(p.ResourceSelector)
	const token = "yc_at_generation-test"
	capability := service.DefaultModelCapabilityConfigForModel(string(model.ChannelInterfaceOpenAIImage), "gpt-image-2.5-sunburst")
	capability.Image.Resolution.Supported = true
	capability.Image.Resolution.Values = []string{"1k"}
	capability.Image.Resolution.Default = "1k"
	capability.Image.Quality = service.ImageQualityConfig{Supported: true, Values: []string{"medium"}, Default: "medium"}
	config, err := json.Marshal(capability)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []any{
		&model.ExternalClientGrant{ID: p.GrantID, UserID: p.UserID, ClientID: p.ClientID, ScopesJSON: string(scopes), SelectorJSON: string(selector), ExpiresAt: time.Now().Add(time.Hour)},
		&model.ExternalClientToken{Hash: auth.HashToken(token), GrantID: p.GrantID, Kind: "access", ExpiresAt: time.Now().Add(time.Hour)},
		&model.SystemSetting{Key: "feature_availability", ValueJSON: `{"frontendModelsEnabled":true}`},
		&model.ModelChannel{ID: "http-image-channel", Scope: model.ChannelScopeSystem, Name: "HTTP test", Enabled: true},
		&model.ChannelModel{ID: "http-image-model", ChannelID: "http-image-channel", ModelKey: "gpt-image-2.5-sunburst", Capability: "image", Protocol: model.ChannelInterfaceOpenAIImage, CapabilityConfigJSON: string(config), BillingMode: "fixed_request", PriceConfigured: true, Enabled: true},
		&model.ChannelModelPriceTier{ID: "http-image-price", ChannelModelID: "http-image-model", SelectorKey: `{"imageResolution":"1k","quality":"medium"}`, SelectorJSON: `{"imageResolution":"1k","quality":"medium"}`, BillingMode: "fixed_request", UnitPriceMicrocredits: 100, PriceConfigured: true, Enabled: true},
		&model.CreditAccount{UserID: p.UserID},
	} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	canvas, err := svc.ExternalCreateCanvas(ctx, p, service.ExternalCanvasCreate{OperationID: "http-canvas", Title: "HTTP test"})
	if err != nil {
		t.Fatal(err)
	}
	spec := &contract.GenerationSpec{Version: 1, Mode: "image", Prompt: "A square", TextInputMode: "prompt-only", ModelSelection: &contract.ModelSelection{Kind: "channel", ChannelID: "http-image-channel", ModelKey: "gpt-image-2.5-sunburst"}}
	node, err := svc.ExternalApplyCanvasCommands(ctx, p, canvas.CanvasID, authoring.CommandsRequest{OperationID: "http-node", Commands: []authoring.Command{{Kind: "node.create", Key: "shot/one", NodeType: "image", Title: "One", GenerationSpec: spec}}})
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(service.ExternalSubmitRequest{OperationID: "http-submit", CanvasID: canvas.CanvasID, NodeID: node.NodeIDs[0]})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		balance int64
		video   int64
		status  int
		message string
	}{
		{"insufficient_balance", 0, 0, 400, "积分不足，请先使用兑换码充值"},
		{"restricted_pool", 0, 10000, 400, (&repository.InsufficientPoolCreditsError{Capability: model.RedeemCapabilityImage}).Error()},
		{"unknown_internal_error", 10000, 0, 500, internalErrorMessage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			injected := false
			if err := db.Model(&model.CreditAccount{}).Where("user_id = ?", p.UserID).Updates(map[string]any{"available_microcredits": tc.balance, "video_available_microcredits": tc.video}).Error; err != nil {
				t.Fatal(err)
			}
			if tc.status == 500 {
				if err := db.Callback().Create().Before("gorm:create").Register("test:admission-failure", func(tx *gorm.DB) {
					if tx.Statement.Table == "tasks" {
						injected = true
						tx.AddError(errors.New("积分不足 internal database failure"))
					}
				}); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { db.Callback().Create().Remove("test:admission-failure") })
			}
			req := httptest.NewRequest("POST", "/api/external/generations", strings.NewReader(string(body)))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+token)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			var response struct {
				Code    int    `json:"code"`
				Message string `json:"msg"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			if rec.Code != tc.status || response.Code != tc.status || response.Message != tc.message {
				t.Fatalf("HTTP %d: %s", rec.Code, rec.Body.String())
			}
			if tc.status == 500 && !injected {
				t.Fatal("request did not reach injected persistence failure")
			}
		})
	}
}
