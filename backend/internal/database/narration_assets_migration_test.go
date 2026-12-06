package database

import (
	"testing"
	"yingce/backend/internal/model"
)

func TestNarrationProjectAssetsMigration(t *testing.T) {
	db, err := Open(Config{Driver: "sqlite", DSN: ":memory:"})
	if err != nil {
		t.Fatal(err)
	}
	sql, _ := db.DB()
	t.Cleanup(func() { _ = sql.Close() })
	if err := db.Exec(`CREATE TABLE narration_projects (id TEXT PRIMARY KEY,user_id TEXT,name TEXT,revision INTEGER DEFAULT 1)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO narration_projects(id,user_id,name,revision) VALUES ('p','u','保留作品',3)`).Error; err != nil {
		t.Fatal(err)
	}
	found := false
	for _, m := range schemaMigrations {
		if m.version == 127 {
			found = true
			if err := m.apply(db); err != nil {
				t.Fatal(err)
			}
		}
	}
	if !found {
		t.Fatal("asset migration missing")
	}
	if !db.Migrator().HasColumn(&model.NarrationProject{}, "AssetsJSON") {
		t.Fatal("catalogue column missing")
	}
	var p model.NarrationProject
	if err := db.First(&p, "id = ?", "p").Error; err != nil {
		t.Fatal(err)
	}
	if p.Name != "保留作品" || p.Revision != 3 {
		t.Fatalf("existing identity changed: %+v", p)
	}
}
