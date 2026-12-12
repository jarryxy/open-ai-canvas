package database

import (
	"testing"
	"yingce/backend/internal/model"
)

func TestNarrationManualMigration(t *testing.T) {
	db, err := Open(Config{Driver: "sqlite", DSN: ":memory:"})
	if err != nil {
		t.Fatal(err)
	}
	sql, _ := db.DB()
	t.Cleanup(func() { _ = sql.Close() })
	if err := MigrateSchema(db); err != nil {
		t.Fatal(err)
	}
	if err := db.Where("version=?", 130).Delete(&schemaMigration{}).Error; err != nil {
		t.Fatal(err)
	}
	for _, row := range []any{&model.NarrationProject{ID: "project", UserID: "owner", Status: "running"}, &model.NarrationEpisode{ID: "episode", ProjectID: "project", UserID: "owner", Released: true}, &model.NarrationJob{ID: "old", ProjectID: "project", SlotKey: "old", Status: "queued"}, &model.NarrationJob{ID: "submitted", SlotKey: "submitted", TaskID: "keep", Status: "submitted"}} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := MigrateSchema(db); err != nil {
		t.Fatal(err)
	}
	var p model.NarrationProject
	var e model.NarrationEpisode
	var jobs []model.NarrationJob
	if db.First(&p).Error != nil || p.Status != "idle" || db.First(&e).Error != nil || e.Released {
		t.Fatal("automatic generation still enabled")
	}
	if db.Order("id").Find(&jobs).Error != nil || len(jobs) != 2 || jobs[0].Status != "stale" || jobs[1].TaskID != "keep" || jobs[1].Status != "submitted" {
		t.Fatalf("migration: %+v", jobs)
	}
}
