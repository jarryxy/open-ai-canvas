package app

import (
	"encoding/json"
	"os"
	"testing"

	"yingce/backend/internal/model"
	"yingce/backend/internal/providercatalog"
)

func TestApiMartCatalogBuild(t *testing.T) {
	body, err := os.ReadFile("../../../scripts/provider-catalog/catalog.json")
	if err != nil {
		t.Fatal(err)
	}
	catalog, warnings, err := providercatalog.Parse(body, providercatalog.DefaultLogoBase)
	if err != nil || len(warnings) != 0 {
		t.Fatalf("parse: %v %v", err, warnings)
	}
	svc, _ := newChannelModelTestService(t)
	count := 0
	for _, provider := range catalog.Providers {
		if provider.ID != "apimart" {
			continue
		}
		if provider.Connection.BaseURL != "https://api.apimart.ai" || !provider.Permanent {
			t.Fatalf("provider: %+v", provider)
		}
		for _, entry := range provider.Models {
			count++
			t.Run(entry.ModelKey, func(t *testing.T) {
				item, tiers, err := svc.buildCatalogChannelModel(&model.ModelChannel{ID: "apimart-test"}, entry, 3000, 0)
				if err != nil {
					t.Fatal(err)
				}
				if len(tiers) != len(entry.PriceTiers) || string(item.Protocol) != entry.Protocol || item.ProviderModelKey != entry.ProviderModelKey {
					t.Fatalf("model: %+v", item)
				}
				var capability ModelCapabilityConfig
				if err := json.Unmarshal([]byte(item.CapabilityConfigJSON), &capability); err != nil {
					t.Fatal(err)
				}
				if entry.Capability == "image" && (capability.Image == nil || !capability.Image.Resolution.Supported || len(capability.Image.Parameters) != 3) {
					t.Fatalf("image capability: %+v", capability.Image)
				}
				if entry.Capability == "video" && (capability.Video == nil || len(capability.Video.Operations) < 2) {
					t.Fatalf("video capability: %+v", capability.Video)
				}
				for _, tier := range tiers {
					if tier.BillingMode == "token" && tier.CostPricing.ReferenceVideoOutputTokenPriceMicrocredits <= 0 {
						t.Fatal("missing reference token price")
					}
				}
			})
		}
	}
	if count != 15 {
		t.Fatalf("models = %d, want 15", count)
	}
}
