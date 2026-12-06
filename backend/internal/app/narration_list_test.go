package app

import (
	"testing"
	"yingce/backend/internal/model"
)

func TestNarrationListProgressAndBilling(t *testing.T) {
	s, db := narrationTestService(t)
	if err := db.AutoMigrate(&model.BillingOrder{}, &model.CanvasProject{}); err != nil {
		t.Fatal(err)
	}
	d := narrationTestEpisode(t, s)
	p, err := s.narrationOwnedProject("owner", d.Episode.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	state := d.NarrationState
	state.Final = &NarrationFinal{ResourceID: "final", RenderHash: narrationRenderHash(p, d.Episode, state)}
	if err := db.Model(&model.NarrationEpisode{}).Where("id = ?", d.Episode.ID).Update("state_json", narrationJSON(state)).Error; err != nil {
		t.Fatal(err)
	}
	for _, status := range []model.BillingStatus{model.BillingStatusSettled, model.BillingStatusReserved, model.BillingStatusRefunded} {
		id := string(status)
		for _, row := range []any{
			&model.Task{ID: id, UserID: "owner", BillingOrderID: id},
			&model.NarrationTask{ID: id, EpisodeID: d.Episode.ID, TaskID: id, RequestKey: id},
			&model.BillingOrder{ID: id, UserID: "owner", TaskID: id, IdempotencyKey: id, Status: status, AmountMicrocredits: 100, ActualAmountMicrocredits: 60},
		} {
			if err := db.Create(row).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	// A duplicate historical binding must not double the settled charge.
	if err := db.Create(&model.NarrationTask{ID: "duplicate", EpisodeID: d.Episode.ID, TaskID: string(model.BillingStatusSettled), RequestKey: "duplicate"}).Error; err != nil {
		t.Fatal(err)
	}
	items, err := s.NarrationProjects("owner")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].EpisodeCount != 1 || items[0].DoneCount != 1 || items[0].SpentMicrocredits != 60 || items[0].HeldMicrocredits != 100 {
		t.Fatalf("unexpected totals: %+v", items)
	}
	state.NeedsReview = true
	for _, row := range []any{
		&model.CanvasProject{ID: "canvas", UserID: "owner"},
		&model.Task{ID: "canvas-task", UserID: "owner", ProjectID: "canvas", BillingOrderID: "canvas-bill"},
		&model.BillingOrder{ID: "canvas-bill", UserID: "owner", TaskID: "canvas-task", IdempotencyKey: "canvas-bill", Status: model.BillingStatusSettled, ActualAmountMicrocredits: 30},
		&model.Task{ID: "foreign-task", UserID: "other", ProjectID: "canvas", BillingOrderID: "foreign-bill"},
		&model.BillingOrder{ID: "foreign-bill", UserID: "other", TaskID: "foreign-task", IdempotencyKey: "foreign-bill", Status: model.BillingStatusSettled, ActualAmountMicrocredits: 900},
	} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Model(&model.NarrationProject{}).Where("id = ?", p.ID).Update("canvas_id", "canvas").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.NarrationEpisode{}).Where("id = ?", d.Episode.ID).Update("state_json", narrationJSON(state)).Error; err != nil {
		t.Fatal(err)
	}
	items, err = s.NarrationProjects("owner")
	if err != nil || items[0].DoneCount != 0 || items[0].SpentMicrocredits != 90 {
		t.Fatalf("stale final counted: %+v %v", items, err)
	}
	foreign, err := s.NarrationProjects("other")
	if err != nil || len(foreign) != 0 {
		t.Fatalf("foreign projects: %+v %v", foreign, err)
	}
	if err := db.Migrator().DropTable(&model.BillingOrder{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.NarrationProjects("owner"); err == nil {
		t.Fatal("billing failure hidden")
	}
}
