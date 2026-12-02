package app

import (
	"context"
	"fmt"
	"testing"

	"yingce/backend/internal/authoring"
	"yingce/backend/internal/canvas/contract"
	"yingce/backend/internal/model"
)

func TestExternalGenerationTokenReservationAndSettlement(t *testing.T) {
	for _, tokens := range []int64{1, 1000000} {
		t.Run(fmt.Sprintf("output_tokens_%d", tokens), func(t *testing.T) {
			s, db, p, c, _ := externalGenerationFixture(t)
			config := DefaultModelCapabilityConfigForModel(string(model.ChannelInterfaceVolcengineArkVideo), "seedance-test")
			for _, row := range []any{
				&model.ChannelModel{ID: "token-video", ChannelID: "agent-image-channel", ModelKey: "seedance-test", Capability: "video", Protocol: model.ChannelInterfaceVolcengineArkVideo, CapabilityConfigJSON: mustEncodeModelCapabilityConfig(t, config), BillingMode: "token", OutputTokenPriceMicrocredits: 1000, PriceConfigured: true, Enabled: true},
				&model.ChannelModelPriceTier{ID: "token-tier", ChannelModelID: "token-video", SelectorKey: "{}", SelectorJSON: "{}", BillingMode: "token", OutputTokenPriceMicrocredits: 1000, PriceConfigured: true, Enabled: true},
			} {
				if err := db.Create(row).Error; err != nil {
					t.Fatal(err)
				}
			}
			seconds := float64(5)
			spec := &contract.GenerationSpec{Version: 1, Mode: "video", Prompt: "A blue sky", ModelSelection: &contract.ModelSelection{Kind: "channel", ChannelID: "agent-image-channel", ModelKey: "seedance-test"}, Options: contract.Options{DurationSeconds: &seconds}, TextInputMode: "prompt-only", ReferenceBindings: []contract.ReferenceBinding{}}
			nodes, err := s.ExternalApplyCanvasCommands(context.Background(), p, c, authoring.CommandsRequest{OperationID: "token-node", Commands: []authoring.Command{{Kind: "node.create", Key: "token/video", NodeType: "video", Title: "Token video", GenerationSpec: spec}}})
			if err != nil {
				t.Fatal(err)
			}
			req := ExternalSubmitRequest{OperationID: "token-submit", CanvasID: c, NodeID: nodes.NodeIDs[0], MaxChargeMicrocredits: "0"}
			if _, err = s.ExternalGenerationSubmit(context.Background(), p, req); err == nil {
				t.Fatal("budget bypass")
			}
			var count int64
			if err = db.Model(&model.BillingOrder{}).Count(&count).Error; err != nil || count != 0 {
				t.Fatalf("rejected orders=%d err=%v", count, err)
			}
			req.MaxChargeMicrocredits = "10000"
			receipt, err := s.ExternalGenerationSubmit(context.Background(), p, req)
			if err != nil {
				t.Fatal(err)
			}
			replay, err := s.ExternalGenerationSubmit(context.Background(), p, req)
			if err != nil || replay.TaskID != receipt.TaskID {
				t.Fatalf("replay=%+v err=%v", replay, err)
			}
			var order model.BillingOrder
			if err = db.Where("task_id = ?", receipt.TaskID).First(&order).Error; err != nil {
				t.Fatal(err)
			}
			if order.BillingMode != "token" || order.AmountMicrocredits <= 0 || !order.ChargeLimitSet || order.ChargeLimitMicrocredits != order.AmountMicrocredits {
				t.Fatalf("invalid authorization: %+v", order)
			}
			if err = db.Create(&model.ApiCallLog{ID: "token-usage", BillingOrderID: order.ID, Status: model.ApiCallStatusSucceeded, UsageAvailable: true, OutputTokens: tokens}).Error; err != nil {
				t.Fatal(err)
			}
			for i := 0; i < 2; i++ {
				if err = s.repo.SettleBillingOrder(order.ID, "provider-task"); err != nil {
					t.Fatal(err)
				}
			}
			if err = db.First(&order, "id = ?", order.ID).Error; err != nil {
				t.Fatal(err)
			}
			uncapped := (tokens*1000 + 999999) / 1000000
			if order.ActualAmountMicrocredits != min(uncapped, order.ChargeLimitMicrocredits) || order.UncappedAmountMicrocredits != uncapped {
				t.Fatalf("unexpected settlement: %+v", order)
			}
			var account model.CreditAccount
			if err = db.Where("user_id = ?", p.UserID).First(&account).Error; err != nil {
				t.Fatal(err)
			}
			if account.ReservedMicrocredits != 0 || account.AvailableMicrocredits != 10000-order.ActualAmountMicrocredits {
				t.Fatalf("unexpected balance: %+v", account)
			}
		})
	}
}
