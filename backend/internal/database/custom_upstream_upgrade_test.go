package database

import (
	"reflect"
	"testing"

	"yingce/backend/internal/model"
)

func TestUpgradeCustom127PreservesCustomDataAndLedger(t *testing.T) {
	db, err := Open(Config{Driver: "sqlite", DSN: ":memory:"})
	if err != nil {
		t.Fatal(err)
	}
	sql, _ := db.DB()
	t.Cleanup(func() { _ = sql.Close() })
	if err := MigrateSchema(db); err != nil {
		t.Fatal(err)
	}
	// Recreate the pre-128 schema boundary, retaining the released custom ledger.
	for _, table := range []string{"discover_canvases", "discover_canvas_likes", "discover_canvas_clones"} {
		if err := db.Migrator().DropTable(table); err != nil {
			t.Fatal(err)
		}
	}
	for _, column := range [][2]string{{"drama_jobs", "auto_retry"}, {"drama_jobs", "retry_limit"}, {"drama_jobs", "next_retry_at"}, {"drama_episodes", "passthrough"}, {"drama_shots", "source_number"}, {"drama_shots", "delete_after"}, {"drama_segments", "reference_order_json"}} {
		if column[1] == "delete_after" {
			if err := db.Migrator().DropIndex(&model.DramaShot{}, "DeleteAfter"); err != nil {
				t.Fatal(err)
			}
		}
		if err := db.Exec("ALTER TABLE " + column[0] + " DROP COLUMN " + column[1]).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Where("version > ?", 127).Delete(&schemaMigration{}).Error; err != nil {
		t.Fatal(err)
	}
	var before []schemaMigration
	if err := db.Order("version").Find(&before).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO narration_projects (id, user_id, name, assets_json) VALUES (?, ?, ?, ?)", "narration-keep", "owner", "保留文案", `[{"id":"asset-keep"}]`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO external_client_grants (id, user_id) VALUES (?, ?)", "grant-keep", "owner").Error; err != nil {
		t.Fatal(err)
	}
	if err := MigrateSchema(db); err != nil {
		t.Fatal(err)
	}
	if err := MigrateSchema(db); err != nil {
		t.Fatalf("repeat migration: %v", err)
	}
	var after []schemaMigration
	if err := db.Where("version <= ?", 127).Order("version").Find(&after).Error; err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, after) {
		t.Fatal("released migration records changed")
	}
	for _, table := range []string{"discover_canvases", "discover_canvas_likes", "discover_canvas_clones"} {
		if !db.Migrator().HasTable(table) {
			t.Fatalf("missing %s", table)
		}
	}
	for _, column := range [][2]string{{"drama_jobs", "auto_retry"}, {"drama_jobs", "retry_limit"}, {"drama_jobs", "next_retry_at"}, {"drama_episodes", "passthrough"}, {"drama_shots", "source_number"}, {"drama_shots", "delete_after"}, {"drama_segments", "reference_order_json"}} {
		if !db.Migrator().HasColumn(column[0], column[1]) {
			t.Fatalf("missing %v", column)
		}
	}
	if !db.Migrator().HasIndex(&model.DramaShot{}, "DeleteAfter") {
		t.Fatal("missing deletion deadline index")
	}
	var project model.NarrationProject
	if err := db.First(&project, "id = ?", "narration-keep").Error; err != nil {
		t.Fatal(err)
	}
	if project.Name != "保留文案" || project.AssetsJSON != `[{"id":"asset-keep"}]` {
		t.Fatalf("narration data changed: %+v", project)
	}
	var count int64
	if err := db.Table("external_client_grants").Where("id = ? AND user_id = ?", "grant-keep", "owner").Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("CLI grant changed: %d, %v", count, err)
	}
	if err := RequireSchemaVersion(db); err != nil {
		t.Fatal(err)
	}
}
