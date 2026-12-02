package providercatalog

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSourceEnvironmentConfiguration(t *testing.T) {
	t.Setenv("CANVAS_PROVIDER_CATALOG_URL", "")
	t.Setenv("CANVAS_PROVIDER_CATALOG_LOGO_BASE", "")
	t.Setenv("CANVAS_PROVIDER_CATALOG_DISABLED", "0")
	source := NewSource(t.TempDir(), nil)
	if source.url != DefaultURL || source.logoBase != DefaultLogoBase || source.disabled {
		t.Fatalf("defaults: %+v", source)
	}
	t.Setenv("CANVAS_PROVIDER_CATALOG_URL", " https://catalog.example/v1/catalog.json ")
	t.Setenv("CANVAS_PROVIDER_CATALOG_LOGO_BASE", " https://cdn.example/ ")
	t.Setenv("CANVAS_PROVIDER_CATALOG_DISABLED", "1")
	source = NewSource(t.TempDir(), nil)
	if source.url != "https://catalog.example/v1/catalog.json" || source.logoBase != "https://cdn.example" || !source.disabled {
		t.Fatalf("overrides: %+v", source)
	}
}

func TestSourceCacheIsBoundToConfiguredOrigin(t *testing.T) {
	path := filepath.Join(t.TempDir(), "catalog.json")
	source := NewSourceForTest("https://one.example/catalog.json", "https://one.example", nil, path, time.Now)
	source.snapshot = Snapshot{FetchedAt: time.Now(), ETag: "old"}
	source.persistLocked([]byte(sampleCatalog))
	same := NewSourceForTest(source.url, source.logoBase, nil, path, time.Now)
	same.loadLocked()
	if same.snapshot.Catalog == nil || same.snapshot.ETag != "old" {
		t.Fatal("same origin cache was not restored")
	}
	for _, pair := range [][2]string{{"https://two.example/catalog.json", source.logoBase}, {source.url, "https://cdn.example"}} {
		changed := NewSourceForTest(pair[0], pair[1], nil, path, time.Now)
		changed.loadLocked()
		if changed.snapshot.Catalog != nil || changed.snapshot.ETag != "" {
			t.Fatal("reused another source's cache")
		}
	}
	if err := os.WriteFile(path, []byte(`{"body":`+sampleCatalog+`}`), 0600); err != nil {
		t.Fatal(err)
	}
	legacy := NewSourceForTest(source.url, source.logoBase, nil, path, time.Now)
	legacy.loadLocked()
	if legacy.snapshot.Catalog != nil {
		t.Fatal("accepted unbound legacy cache")
	}
}
