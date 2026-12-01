package app

import (
	"os"
	"testing"
	"yingce/backend/internal/model"
	"yingce/backend/internal/providercatalog"
)

func TestArkImageModelPixelLimits(t *testing.T) {
	for _, name := range []string{seedream55Model, "doubao-seedream-5-0-pro-260628", "doubao-seedream-5-0-flash-260915"} {
		input := canvasGenerationInput{Config: providerConfig{InterfaceType: "volcengine-ark-image", Model: name, Size: "3840x2160", Count: "1"}}
		err := validateSeedream55Input(input)
		if (err == nil) != (name == seedream55Model) {
			t.Fatalf("%s: %v", name, err)
		}
		input.Config.Size = "2048x2048"
		if err := validateSeedream55Input(input); err != nil {
			t.Fatal(err)
		}
	}
}

func TestArkCatalogBuild(t *testing.T) {
	body, err := os.ReadFile("../../../scripts/provider-catalog/catalog.json")
	if err != nil {
		t.Fatal(err)
	}
	catalog, warnings, err := providercatalog.Parse(body, providercatalog.DefaultLogoBase)
	if err != nil || len(warnings) != 0 {
		t.Fatalf("parse: %v %v", err, warnings)
	}
	svc, _ := newChannelModelTestService(t)
	var entries []providercatalog.Model
	for _, p := range catalog.Providers {
		if p.ID == "volcengine-ark" {
			entries = p.Models
			if got := apiURL(p.Connection.BaseURL, "/models"); got != "https://ark.cn-beijing.volces.com/api/v3/models" {
				t.Fatal(got)
			}
		}
	}
	if len(entries) != 8 {
		t.Fatalf("models = %d", len(entries))
	}
	for _, entry := range entries {
		t.Run(entry.DisplayName, func(t *testing.T) {
			item, tiers, err := svc.buildCatalogChannelModel(&model.ModelChannel{ID: "ark-test"}, entry, 3000, 0)
			if err != nil {
				t.Fatal(err)
			}
			if item.Protocol != model.ChannelInterfaceType(entry.Protocol) || len(tiers) != len(entry.PriceTiers) {
				t.Fatalf("model: %+v", item)
			}
			if entry.Capability == "video" {
				if !item.ReferenceVideoBilling {
					t.Fatal("reference billing not enabled")
				}
				for _, tier := range tiers {
					if tier.ReferenceVideoOutputTokenPriceMicrocredits <= 0 || tier.CostPricing.ReferenceVideoOutputTokenPriceMicrocredits <= 0 {
						t.Fatal("missing reference price")
					}
				}
			} else {
				for _, tier := range tiers {
					if tier.ImagePricing == nil || tier.CostPricing.ImagePricing == nil {
						t.Fatal("missing image pricing")
					}
					if tier.ImagePricing.InputPriceMicrocredits != providercatalog.ApplyMarkup(tier.CostPricing.ImagePricing.InputPriceMicrocredits, 3000) {
						t.Fatal("input markup")
					}
				}
			}
		})
	}
}
