package protocol

import (
	"context"
	"testing"
)

func TestArkCatalogImageLayerOptionsAreModelSpecific(t *testing.T) {
	adapter := officialPackageAdapter(t, "volcengine-ark-seedream.yingce-plugin", "volcengine-ark-image")
	for _, name := range []string{"doubao-seedream-5-5-261028", "doubao-seedream-5-0-pro-260628", "doubao-seedream-5-0-flash-260915"} {
		spec, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{Model: name, Images: []MediaReference{{URL: "https://example.com/image.png"}}, ProviderOptions: map[string]map[string]any{"volcengine-ark-image": {"layer_decomposition": true}}}})
		if err != nil {
			t.Fatal(err)
		}
		body := manifestTestBody(t, spec)
		if body["layer_decomposition"] != true || body["size"] != "auto" {
			t.Fatalf("%s: %#v", name, body)
		}
		_, hasOptions := body["layer_decomposition_options"]
		if hasOptions != (name == "doubao-seedream-5-5-261028") {
			t.Fatalf("%s: unexpected layer options %#v", name, body)
		}
	}
}
