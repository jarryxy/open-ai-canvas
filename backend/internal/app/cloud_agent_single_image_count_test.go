package app

import "testing"

func TestCloudAgentSingleImageCountApproval(t *testing.T) {
	image := map[string]any{"mode": "image", "config": map[string]any{}, "capabilityOptions": map[string]any{}}
	if err := validateCloudAgentResolvedMediaOptions(map[string]any{"count": "1"}, image); err != nil {
		t.Fatalf("implicit single image must match count=1: %v", err)
	}
	if err := validateCloudAgentResolvedMediaOptions(map[string]any{"count": "2"}, image); err == nil {
		t.Fatal("multiple images must not match an implicit single image")
	}
	image["capabilityOptions"] = map[string]any{"count": "2"}
	if err := validateCloudAgentResolvedMediaOptions(map[string]any{"count": "1"}, image); err == nil {
		t.Fatal("explicit changed output count must remain a conflict")
	}
}
