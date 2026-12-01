package app

import "context"

func (s *Service) ExternalCapabilities(ctx context.Context, p *ExternalPrincipal) (map[string]any, error) {
	// Authentication already derives the effective grant; every write rechecks it in its transaction.
	if p == nil || len(p.Scopes) == 0 {
		return nil, externalGenerationError(401, "client_auth_required", "请先授权客户端")
	}
	canvasID := ""
	if p.ResourceSelector.Mode == "selected" && len(p.ResourceSelector.CanvasIDs) > 0 {
		canvasID = p.ResourceSelector.CanvasIDs[0]
	}
	if err := s.ExternalAuthorize(ctx, p, p.Scopes[0], canvasID); err != nil {
		return nil, err
	}
	return map[string]any{
		"contractVersion": "external-authoring/1", "space": "personal", "scopes": p.Scopes,
		"limits":     map[string]any{"commandsPerBatch": 20, "pageSize": 100, "quoteTTLSeconds": 300},
		"features":   map[string]any{"deviceAuthorization": true, "canvasCommands": true, "resumableUploads": true, "generationQuotes": true, "taskRecovery": true, "teamSpaces": false, "workflows": true, "previsExport": false, "dramaDrafts": true},
		"workflow":   map[string]any{"frozenQuoteDAG": true, "outputBindings": false, "maxItems": 100},
		"generation": map[string]any{"modes": []string{"image", "video", "audio"}, "modelSelection": []string{"logical"}, "billingModes": []string{"fixed_request", "per_second"}, "moneyUnit": "microcredits", "moneyEncoding": "decimal-string"},
	}, nil
}
