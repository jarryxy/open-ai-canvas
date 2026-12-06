package database

import (
	"testing"
	"yingce/backend/internal/model"
)

func TestNarrationEpisodeOrderMigration(t *testing.T) {
	db, err := Open(Config{Driver: "sqlite", DSN: ":memory:"})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.Exec(`CREATE TABLE narration_episodes (id TEXT PRIMARY KEY, project_id TEXT NOT NULL, user_id TEXT NOT NULL, title TEXT, revision INTEGER NOT NULL DEFAULT 1, created_at DATETIME)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO narration_episodes (id, project_id, user_id, title, created_at) VALUES ('b', 'p', 'u', 'second', '2026-01-01 00:00:00'), ('a', 'p', 'u', 'first', '2026-01-01 00:00:00'), ('c', 'q', 'u', 'other', '2026-01-02 00:00:00')`).Error; err != nil {
		t.Fatal(err)
	}
	found := false
	for _, migration := range schemaMigrations {
		if migration.version == 125 {
			found = true
			if err := migration.apply(db); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	if !found {
		t.Fatal("migration missing")
	}
	var rows []model.NarrationEpisode
	if err := db.Order("id asc").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || rows[0].SortOrder != 1 || rows[1].SortOrder != 2 || rows[2].SortOrder != 1 || rows[0].Title != "first" {
		t.Fatalf("incorrect migration: %+v", rows)
	}
}
