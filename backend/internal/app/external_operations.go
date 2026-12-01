package app

import (
	"context"
	"encoding/json"
	"strings"
	"yingce/backend/internal/model"
)

type ExternalOperationView struct {
	model.AuthoringOperation
	Receipt json.RawMessage `json:"receipt"`
}

func (s *Service) ExternalOperation(ctx context.Context, p *ExternalPrincipal, id string) (*ExternalOperationView, error) {
	if err := s.ExternalAuthorizeScope(ctx, p, "canvas.read"); err != nil {
		return nil, err
	}
	op, err := s.repo.WithContext(ctx).AuthoringOperation(p.UserID, id)
	if err != nil {
		return nil, externalNotFound(err)
	}
	if strings.HasPrefix(op.Kind, "drama.") {
		if err := s.ExternalAuthorizeScope(ctx, p, "drama.read"); err != nil {
			return nil, err
		}
	}
	if err := s.ExternalAuthorize(ctx, p, "canvas.read", op.CanvasID); err != nil {
		return nil, err
	}
	if op.CanvasID != "" {
		if _, err := s.UserCanvasProjectMetadata(p.UserID, op.CanvasID); err != nil {
			return nil, externalNotFound(err)
		}
	}
	return &ExternalOperationView{AuthoringOperation: *op, Receipt: json.RawMessage(op.ReceiptJSON)}, nil
}
func (s *Service) ExternalOperations(ctx context.Context, p *ExternalPrincipal, after string, limit int) (ExternalPage[ExternalOperationView], error) {
	out := ExternalPage[ExternalOperationView]{Items: []ExternalOperationView{}}
	if err := s.ExternalAuthorizeScope(ctx, p, "canvas.read"); err != nil {
		return out, err
	}
	limit = externalLimit(limit)
	rows, err := s.repo.WithContext(ctx).AuthoringOperations(p.UserID, after, limit+1)
	if err != nil {
		return out, err
	}
	for _, op := range rows {
		if len(out.Items) == limit {
			out.NextCursor = out.Items[len(out.Items)-1].ID
			break
		}
		view, err := s.ExternalOperation(ctx, p, op.ID)
		if err == nil {
			out.Items = append(out.Items, *view)
		}
	}
	if len(rows) > limit && out.NextCursor == "" {
		out.NextCursor = rows[len(rows)-1].ID
	}
	return out, nil
}
