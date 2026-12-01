package app

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"yingce/backend/internal/clientaccess"
	"yingce/backend/internal/repository"
)

type ExternalPrincipal = clientaccess.Principal
type ExternalResourceSelector = clientaccess.Selector
type ExternalSpace = clientaccess.Space
type ExternalChallengeRequest = clientaccess.ChallengeRequest
type ExternalChallengeResult = clientaccess.ChallengeResult
type ExternalChallengeView = clientaccess.ChallengeView
type ExternalAuthDecision = clientaccess.Decision
type ExternalTokenResult = clientaccess.TokenResult
type ExternalGrantView = clientaccess.GrantView

func (s *Service) externalAccess(repo *repository.Repository) *clientaccess.Service {
	return &clientaccess.Service{Repo: repo, Encrypt: s.encryptSettingSecret, Decrypt: s.decryptSettingSecret}
}
func (s *Service) ExternalChallenge(ctx context.Context, req ExternalChallengeRequest) (*ExternalChallengeResult, error) {
	return s.externalAccess(s.repo).Challenge(ctx, req)
}
func (s *Service) ExternalChallengeView(ctx context.Context, userID, code string) (*ExternalChallengeView, error) {
	return s.externalAccess(s.repo).View(ctx, userID, code)
}
func (s *Service) ExternalDecide(ctx context.Context, userID, code string, decision ExternalAuthDecision) error {
	return s.externalAccess(s.repo).Decide(ctx, userID, code, decision)
}
func (s *Service) ExternalExchange(ctx context.Context, device, exchangeID string) (*ExternalTokenResult, error) {
	return s.externalAccess(s.repo).Exchange(ctx, device, exchangeID)
}
func (s *Service) ExternalRefresh(ctx context.Context, refresh, refreshID string) (*ExternalTokenResult, error) {
	return s.externalAccess(s.repo).Refresh(ctx, refresh, refreshID)
}
func (s *Service) ExternalAuthenticate(ctx context.Context, token string) (*ExternalPrincipal, error) {
	return s.externalAccess(s.repo).Authenticate(ctx, token)
}
func (s *Service) ExternalAuthorize(ctx context.Context, p *ExternalPrincipal, scope, canvasID string) error {
	return s.externalAccess(s.repo).Authorize(ctx, p, scope, canvasID)
}
func (s *Service) ExternalAuthorizeScope(ctx context.Context, p *ExternalPrincipal, scope string) error {
	return s.externalAccess(s.repo).AuthorizeScope(ctx, p, scope)
}

// The grant row lock serializes revocation and transaction-scoped admission.
func (s *Service) ExternalAuthorizeRepository(ctx context.Context, r *repository.Repository, p *ExternalPrincipal, scope, canvasID string) error {
	if p == nil {
		return clientaccess.Error(401, "client_auth_required", "请先授权客户端")
	}
	if _, err := r.ExternalGrant(p.GrantID, true); err != nil {
		return clientaccess.Error(401, "client_auth_required", "客户端授权已失效")
	}
	return s.externalAccess(r).Authorize(ctx, p, scope, canvasID)
}
func (s *Service) ExternalGrants(ctx context.Context, userID string) ([]ExternalGrantView, error) {
	return s.externalAccess(s.repo).Grants(ctx, userID)
}
func (s *Service) ExternalRevoke(ctx context.Context, userID, id string) error {
	return s.externalAccess(s.repo).Revoke(ctx, userID, id)
}
func (s *Service) ExternalCSRF(session, purpose string) (string, error) {
	key, err := s.settingsEncryptionKey()
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte("external-client-csrf\x00" + session + "\x00" + purpose))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}
