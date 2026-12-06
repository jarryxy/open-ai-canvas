package app

import (
	"encoding/json"
	"os"
	"testing"

	"yingce/backend/internal/model"
	"yingce/backend/internal/providercatalog"
)

func TestCompShareCatalogBuild(t *testing.T) {
	body, err := os.ReadFile("../../../scripts/provider-catalog/catalog.json")
	if err != nil {
		t.Fatal(err)
	}
	catalog, warnings, err := providercatalog.Parse(body, providercatalog.DefaultLogoBase)
	if err != nil || len(warnings) != 0 {
		t.Fatalf("parse: %v %v", err, warnings)
	}
	svc, _ := newChannelModelTestService(t)
	for _, provider := range catalog.Providers {
		if provider.ID != "compshare" {
			continue
		}
		if provider.Name != "优云智算" || provider.Connection.BaseURL != "https://cp.compshare.cn" || !provider.Permanent || len(provider.Models) != 1 {
			t.Fatalf("provider: %+v", provider)
		}
		item, tiers, err := svc.buildCatalogChannelModel(&model.ModelChannel{ID: "compshare-test"}, provider.Models[0], 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		if string(item.Protocol) != "compshare-minimax-video" || item.ProviderModelKey != "MiniMax-H3" || len(tiers) != 5 {
			t.Fatalf("model: %+v tiers: %+v", item, tiers)
		}
		for _, tier := range tiers {
			if tier.BillingMode != "per_second" || tier.CostPricing.UnitPriceMicrocredits != 500000 {
				t.Fatalf("tier: %+v", tier)
			}
		}
		var capability ModelCapabilityConfig
		if err := json.Unmarshal([]byte(item.CapabilityConfigJSON), &capability); err != nil {
			t.Fatal(err)
		}
		if capability.Video == nil {
			t.Fatal("video capability missing")
		}
		return
	}
	t.Fatal("compshare provider missing")
}
