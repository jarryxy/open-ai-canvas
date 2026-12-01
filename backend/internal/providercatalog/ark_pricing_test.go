package providercatalog

import (
	"testing"
	"yingce/backend/internal/model"
)

func TestImageAndReferenceMarkup(t *testing.T) {
	input := &model.ImagePricing{InputPriceMicrocredits: 50000, FreeInputImages: 1, OutputTiers: []model.ImagePriceTier{{MaxPixels: 2610000, UnitPriceMicrocredits: 130000}}}
	got := PriceFor("image", PriceTier{BillingMode: "image_usage", ImagePricing: input}, 3000)
	if got.SaleImage.InputPriceMicrocredits != 65000 || got.SaleImage.OutputTiers[0].UnitPriceMicrocredits != 169000 || got.SaleImage.FreeInputImages != 1 {
		t.Fatalf("price: %+v", got.SaleImage)
	}
	got.SaleImage.OutputTiers[0].UnitPriceMicrocredits = 0
	if input.OutputTiers[0].UnitPriceMicrocredits != 130000 || got.CostImage.OutputTiers[0].UnitPriceMicrocredits != 130000 {
		t.Fatal("price aliases source")
	}
	video := PriceFor("video", PriceTier{BillingMode: "token", OutputPerMillion: 70, ReferenceVideoOutputPerMillion: 42}, 3000)
	if video.SaleOutput != 91000000 || video.SaleReferenceVideoOutput != 54600000 {
		t.Fatalf("video: %+v", video)
	}
}
