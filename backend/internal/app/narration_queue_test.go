package app

import (
	"testing"
	"yingce/backend/internal/model"
)

func TestNarrationQueueBillingUsesOwnedSettlementSummaries(t *testing.T) {
	s, db := narrationTestService(t)
	if err := db.AutoMigrate(&model.BillingOrder{}); err != nil {
		t.Fatal(err)
	}
	d := narrationTestEpisode(t, s)
	for _, status := range []model.BillingStatus{model.BillingStatusSettled, model.BillingStatusReserved, model.BillingStatusRefunded} {
		id := string(status)
		for _, row := range []any{
			&model.Task{ID: id, UserID: "owner", Status: model.TaskStatusSucceeded, BillingOrderID: "bill-" + id},
			&model.NarrationTask{ID: id, EpisodeID: d.Episode.ID, Revision: d.Episode.Revision, Kind: "image", TaskID: id, RequestKey: id},
			&model.BillingOrder{ID: "bill-" + id, UserID: "owner", TaskID: id, IdempotencyKey: id, Status: status, AmountMicrocredits: 100, ActualAmountMicrocredits: 60, RefundedAmountMicrocredits: 40},
		} {
			if err := db.Create(row).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	read, err := s.NarrationEpisode("owner", d.Episode.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(read.Tasks) != 3 {
		t.Fatalf("tasks: %d", len(read.Tasks))
	}
	for _, item := range read.Tasks {
		if item.Billing == nil || item.Billing.ReservedMicrocredits != 100 {
			t.Fatalf("missing billing: %+v", item)
		}
		if item.Billing.Status == model.BillingStatusSettled {
			if item.Billing.ChargedMicrocredits == nil || *item.Billing.ChargedMicrocredits != 60 {
				t.Fatal("settled cost must use actual charge")
			}
		} else if item.Billing.ChargedMicrocredits != nil {
			t.Fatal("held or refunded credit must not be reported as spent")
		}
	}
	if _, err := s.NarrationEpisode("other", d.Episode.ID); err == nil {
		t.Fatal("foreign billing access accepted")
	}
	if err := db.Migrator().DropTable(&model.BillingOrder{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.NarrationEpisode("owner", d.Episode.ID); err == nil {
		t.Fatal("billing read failure must not become a zero-cost success")
	}
}
