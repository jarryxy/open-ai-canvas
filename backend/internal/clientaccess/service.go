package clientaccess

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
	"yingce/backend/internal/kernel"
	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"
)

var Scopes = []string{"canvas.read", "canvas.write", "resource.read", "resource.write", "generation.submit", "drama.read", "drama.write"}

type Selector struct {
	Mode      string   `json:"mode"`
	CanvasIDs []string `json:"canvasIds,omitempty"`
}
type Space struct {
	Type   string `json:"type"`
	TeamID string `json:"teamId,omitempty"`
}
type Principal struct {
	UserID           string    `json:"userId"`
	GrantID          string    `json:"grantId"`
	ClientID         string    `json:"clientId"`
	Space            string    `json:"space"`
	Scopes           []string  `json:"scopes"`
	ResourceSelector Selector  `json:"resourceSelector"`
	ExpiresAt        time.Time `json:"expiresAt"`
}
type ChallengeRequest struct {
	ClientID         string   `json:"clientId"`
	DeviceLabel      string   `json:"deviceLabel"`
	Scopes           []string `json:"scopes"`
	Space            Space    `json:"space"`
	ResourceSelector Selector `json:"resourceSelector"`
}
type ChallengeResult struct {
	DeviceCode       string    `json:"deviceCode"`
	UserCode         string    `json:"userCode"`
	VerificationURL  string    `json:"verificationUrl"`
	ExpiresAt        time.Time `json:"expiresAt"`
	PollAfterSeconds int       `json:"pollAfterSeconds"`
}
type ChallengeView struct {
	UserCode         string    `json:"userCode"`
	ClientID         string    `json:"clientId"`
	DeviceLabel      string    `json:"deviceLabel"`
	Scopes           []string  `json:"scopes"`
	ResourceSelector Selector  `json:"resourceSelector"`
	Space            string    `json:"space"`
	Status           string    `json:"status"`
	ExpiresAt        time.Time `json:"expiresAt"`
	CSRFToken        string    `json:"csrfToken,omitempty"`
}
type Decision struct {
	Approve bool     `json:"approve"`
	Scopes  []string `json:"scopes"`
}
type TokenResult struct {
	Status           string    `json:"status"`
	AccessToken      string    `json:"accessToken,omitempty"`
	RefreshToken     string    `json:"refreshToken,omitempty"`
	GrantID          string    `json:"grantId,omitempty"`
	TokenType        string    `json:"tokenType,omitempty"`
	ExpiresAt        time.Time `json:"expiresAt,omitempty"`
	RefreshExpiresAt time.Time `json:"refreshExpiresAt,omitempty"`
	PollAfterSeconds int       `json:"pollAfterSeconds,omitempty"`
}
type GrantView struct {
	model.ExternalClientGrant
	Scopes           []string `json:"scopes"`
	ResourceSelector Selector `json:"resourceSelector"`
	Space            string   `json:"space"`
}
type Service struct {
	Repo    *repository.Repository
	Encrypt func(string) (string, error)
	Decrypt func(string) (string, error)
}

func Error(status int, reason, message string) error {
	return &kernel.AppError{Status: status, Code: status, Reason: kernel.ErrorReason(reason), Message: message}
}
func secret() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
func hash(v string) string { b := sha256.Sum256([]byte(v)); return hex.EncodeToString(b[:]) }
func validRequestID(v string) bool {
	return len(v) >= 8 && len(v) <= 80 && !strings.ContainsAny(v, "\r\n\x00")
}
func validateScopes(v []string) error {
	if len(v) == 0 || len(v) > len(Scopes) {
		return Error(400, "invalid_argument", "请选择授权权限")
	}
	seen := map[string]bool{}
	for _, x := range v {
		if !slices.Contains(Scopes, x) || seen[x] {
			return Error(400, "invalid_argument", "授权权限无效")
		}
		seen[x] = true
	}
	return nil
}
func authRequired() error {
	return Error(401, "client_auth_required", "客户端授权已失效，请重新登录")
}
func missing(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Error(404, "not_found", "授权请求不存在或已失效")
	}
	return err
}
func activeUser(r *repository.Repository, id string) error {
	u, err := r.User(id)
	if err != nil || u.Status != model.UserStatusActive {
		return authRequired()
	}
	return nil
}
func activeGrant(r *repository.Repository, id string, lock bool) (*model.ExternalClientGrant, error) {
	g, err := r.ExternalGrant(id, lock)
	if err != nil {
		return nil, authRequired()
	}
	if g.RevokedAt != nil || !time.Now().Before(g.ExpiresAt) {
		return nil, authRequired()
	}
	if err = activeUser(r, g.UserID); err != nil {
		return nil, err
	}
	return g, nil
}

func (s *Service) Challenge(ctx context.Context, req ChallengeRequest) (*ChallengeResult, error) {
	if req.ClientID != "yingce-cli" || !utf8.ValidString(req.DeviceLabel) || len(req.DeviceLabel) > 160 || strings.TrimSpace(req.DeviceLabel) == "" {
		return nil, Error(400, "invalid_argument", "客户端或设备名称无效")
	}
	if req.Space.Type != "personal" || req.Space.TeamID != "" {
		return nil, Error(400, "unsupported_space", "当前客户端仅支持个人空间")
	}
	if err := validateScopes(req.Scopes); err != nil {
		return nil, err
	}
	if req.ResourceSelector.Mode != "all_in_space" && req.ResourceSelector.Mode != "selected" {
		return nil, Error(400, "invalid_argument", "授权对象范围无效")
	}
	if req.ResourceSelector.Mode == "selected" && (len(req.ResourceSelector.CanvasIDs) == 0 || len(req.ResourceSelector.CanvasIDs) > 100) {
		return nil, Error(400, "invalid_argument", "请选择 1 至 100 个画布")
	}
	if req.ResourceSelector.Mode == "all_in_space" && len(req.ResourceSelector.CanvasIDs) > 0 {
		return nil, Error(400, "invalid_argument", "全部画布范围不能同时指定画布")
	}
	if err := s.Repo.WithContext(ctx).PruneExternalAuth(time.Now()); err != nil {
		return nil, err
	}
	device, err := secret()
	if err != nil {
		return nil, err
	}
	codeRaw, err := secret()
	if err != nil {
		return nil, err
	}
	code := strings.ToUpper(hash(codeRaw)[:8])
	code = code[:4] + "-" + code[4:]
	sc, _ := json.Marshal(req.Scopes)
	sel, _ := json.Marshal(req.ResourceSelector)
	now := time.Now()
	v := &model.ExternalAuthChallenge{ID: hash(device), DeviceHash: hash(device), UserCode: code, ClientID: req.ClientID, DeviceLabel: strings.TrimSpace(req.DeviceLabel), ScopesJSON: string(sc), SelectorJSON: string(sel), Status: "pending", ExpiresAt: now.Add(10 * time.Minute), CreatedAt: now}
	if err = s.Repo.WithContext(ctx).CreateExternalChallenge(v); err != nil {
		return nil, err
	}
	return &ChallengeResult{DeviceCode: device, UserCode: code, VerificationURL: "/auth/device", ExpiresAt: v.ExpiresAt, PollAfterSeconds: 5}, nil
}
func normalizedCode(code string) string { return strings.ToUpper(strings.TrimSpace(code)) }
func (s *Service) View(ctx context.Context, userID, code string) (*ChallengeView, error) {
	r := s.Repo.WithContext(ctx)
	if err := activeUser(r, userID); err != nil {
		return nil, err
	}
	v, err := r.ExternalChallenge("user_code", normalizedCode(code), false)
	if err != nil {
		return nil, missing(err)
	}
	if !time.Now().Before(v.ExpiresAt) || (v.UserID != "" && v.UserID != userID) {
		return nil, Error(404, "not_found", "授权请求不存在或已失效")
	}
	out := &ChallengeView{UserCode: v.UserCode, ClientID: v.ClientID, DeviceLabel: v.DeviceLabel, Space: "personal", Status: v.Status, ExpiresAt: v.ExpiresAt}
	_ = json.Unmarshal([]byte(v.ScopesJSON), &out.Scopes)
	_ = json.Unmarshal([]byte(v.SelectorJSON), &out.ResourceSelector)
	return out, nil
}
func (s *Service) Decide(ctx context.Context, userID, code string, decision Decision) error {
	return s.Repo.WithContext(ctx).Transaction(func(r *repository.Repository) error {
		if err := activeUser(r, userID); err != nil {
			return err
		}
		v, err := r.ExternalChallenge("user_code", normalizedCode(code), true)
		if err != nil {
			return missing(err)
		}
		if v.Status != "pending" || !time.Now().Before(v.ExpiresAt) {
			return Error(409, "challenge_closed", "授权请求已处理或已过期")
		}
		v.UserID = userID
		v.Status = "denied"
		if !decision.Approve {
			return r.SaveExternalChallenge(v)
		}
		if err = validateScopes(decision.Scopes); err != nil {
			return err
		}
		var requested []string
		_ = json.Unmarshal([]byte(v.ScopesJSON), &requested)
		for _, scope := range decision.Scopes {
			if !slices.Contains(requested, scope) {
				return Error(400, "invalid_argument", "不能增加客户端未申请的权限")
			}
		}
		var selector Selector
		_ = json.Unmarshal([]byte(v.SelectorJSON), &selector)
		for _, id := range selector.CanvasIDs {
			if _, err = r.CanvasProjectMetadata(userID, id); err != nil {
				return Error(404, "not_found", "授权画布不存在")
			}
		}
		raw, err := secret()
		if err != nil {
			return err
		}
		sc, _ := json.Marshal(decision.Scopes)
		g := &model.ExternalClientGrant{ID: "grant_" + hash(raw)[:32], UserID: userID, ClientID: v.ClientID, DeviceLabel: v.DeviceLabel, ScopesJSON: string(sc), SelectorJSON: v.SelectorJSON, CreatedAt: time.Now(), ExpiresAt: time.Now().Add(90 * 24 * time.Hour)}
		if err = r.CreateExternalGrant(g); err != nil {
			return err
		}
		v.GrantID = g.ID
		v.Status = "approved"
		return r.SaveExternalChallenge(v)
	})
}
func (s *Service) issue(r *repository.Repository, g *model.ExternalClientGrant, receiptID string) (*TokenResult, error) {
	a, err := secret()
	if err != nil {
		return nil, err
	}
	refresh, err := secret()
	if err != nil {
		return nil, err
	}
	now := time.Now()
	refreshExpiry := now.Add(30 * 24 * time.Hour)
	if refreshExpiry.After(g.ExpiresAt) {
		refreshExpiry = g.ExpiresAt
	}
	expiry := now.Add(15 * time.Minute)
	if expiry.After(g.ExpiresAt) {
		expiry = g.ExpiresAt
	}
	out := &TokenResult{Status: "authorized", AccessToken: "yc_at_" + a, RefreshToken: "yc_rt_" + refresh, GrantID: g.ID, TokenType: "Bearer", ExpiresAt: expiry, RefreshExpiresAt: refreshExpiry}
	for _, t := range []model.ExternalClientToken{{Hash: hash(out.AccessToken), GrantID: g.ID, Kind: "access", ExpiresAt: expiry, CreatedAt: now}, {Hash: hash(out.RefreshToken), GrantID: g.ID, Kind: "refresh", ExpiresAt: refreshExpiry, CreatedAt: now}} {
		if err = r.CreateExternalToken(&t); err != nil {
			return nil, err
		}
	}
	body, _ := json.Marshal(out)
	cipher, err := s.Encrypt(string(body))
	if err != nil {
		return nil, err
	}
	if err = r.CreateExternalExchange(&model.ExternalAuthExchange{ID: receiptID, GrantID: g.ID, Ciphertext: cipher, ExpiresAt: now.Add(2 * time.Minute)}); err != nil {
		return nil, err
	}
	return out, nil
}
func (s *Service) replay(r *repository.Repository, receiptID string) (*TokenResult, error) {
	v, err := r.ExternalExchange(receiptID)
	if err != nil || !time.Now().Before(v.ExpiresAt) {
		return nil, authRequired()
	}
	if _, err = activeGrant(r, v.GrantID, false); err != nil {
		return nil, err
	}
	raw, err := s.Decrypt(v.Ciphertext)
	if err != nil {
		return nil, err
	}
	var out TokenResult
	err = json.Unmarshal([]byte(raw), &out)
	return &out, err
}
func (s *Service) Exchange(ctx context.Context, device, exchangeID string) (*TokenResult, error) {
	if !validRequestID(exchangeID) || len(device) < 32 || len(device) > 100 {
		return nil, Error(400, "invalid_argument", "兑换参数无效")
	}
	var out *TokenResult
	err := s.Repo.WithContext(ctx).Transaction(func(r *repository.Repository) error {
		v, err := r.ExternalChallenge("device_hash", hash(device), true)
		if err != nil {
			return authRequired()
		}
		if !time.Now().Before(v.ExpiresAt) {
			return Error(401, "challenge_expired", "授权请求已过期")
		}
		if v.Status == "denied" {
			return Error(403, "authorization_denied", "用户已拒绝授权")
		}
		if v.Status == "pending" {
			now := time.Now()
			if v.LastPolledAt != nil && now.Sub(*v.LastPolledAt) < 5*time.Second {
				return Error(429, "slow_down", "请等待五秒后再次查询")
			}
			v.LastPolledAt = &now
			if err = r.SaveExternalChallenge(v); err != nil {
				return err
			}
			out = &TokenResult{Status: "pending", PollAfterSeconds: 5}
			return nil
		}
		if v.ExchangeID != "" {
			if v.ExchangeID != exchangeID {
				return authRequired()
			}
			out, err = s.replay(r, hash("exchange:"+v.ID+":"+exchangeID))
			return err
		}
		g, err := activeGrant(r, v.GrantID, true)
		if err != nil {
			return err
		}
		out, err = s.issue(r, g, hash("exchange:"+v.ID+":"+exchangeID))
		if err != nil {
			return err
		}
		v.ExchangeID = exchangeID
		v.Status = "exchanged"
		return r.SaveExternalChallenge(v)
	})
	return out, err
}
func (s *Service) Refresh(ctx context.Context, refresh, refreshID string) (*TokenResult, error) {
	if !validRequestID(refreshID) || !strings.HasPrefix(refresh, "yc_rt_") || len(refresh) > 100 {
		return nil, Error(400, "invalid_argument", "刷新参数无效")
	}
	var out *TokenResult
	reused := false
	err := s.Repo.WithContext(ctx).Transaction(func(r *repository.Repository) error {
		t, err := r.ExternalToken(hash(refresh), "refresh")
		if err != nil {
			return authRequired()
		}
		g, err := activeGrant(r, t.GrantID, true)
		if err != nil {
			return err
		}
		// Read again after grant lock so concurrent refreshes observe the winner.
		t, err = r.ExternalToken(hash(refresh), "refresh")
		if err != nil {
			return err
		}
		receiptID := hash("refresh:" + t.Hash + ":" + refreshID)
		if t.UsedBy != "" {
			if t.UsedBy == refreshID {
				out, err = s.replay(r, receiptID)
				if err == nil {
					return nil
				}
			}
			reused = true
			return r.RevokeExternalGrant(g.ID, g.UserID, time.Now())
		}
		if !time.Now().Before(t.ExpiresAt) {
			return authRequired()
		}
		out, err = s.issue(r, g, receiptID)
		if err != nil {
			return err
		}
		return r.UseExternalToken(t.Hash, refreshID)
	})
	if err == nil && reused {
		return nil, authRequired()
	}
	return out, err
}
func principal(g *model.ExternalClientGrant) *Principal {
	p := &Principal{UserID: g.UserID, GrantID: g.ID, ClientID: g.ClientID, Space: "personal", ExpiresAt: g.ExpiresAt}
	_ = json.Unmarshal([]byte(g.ScopesJSON), &p.Scopes)
	_ = json.Unmarshal([]byte(g.SelectorJSON), &p.ResourceSelector)
	return p
}
func (s *Service) Authenticate(ctx context.Context, token string) (*Principal, error) {
	if !strings.HasPrefix(token, "yc_at_") || len(token) > 100 {
		return nil, authRequired()
	}
	r := s.Repo.WithContext(ctx)
	t, err := r.ExternalToken(hash(token), "access")
	if err != nil || !time.Now().Before(t.ExpiresAt) {
		return nil, authRequired()
	}
	g, err := activeGrant(r, t.GrantID, false)
	if err != nil {
		return nil, err
	}
	if g.LastUsedAt == nil || time.Since(*g.LastUsedAt) > time.Minute {
		if err = r.TouchExternalGrant(g.ID, time.Now()); err != nil {
			return nil, err
		}
	}
	p := principal(g)
	p.ExpiresAt = t.ExpiresAt
	return p, nil
}
func (s *Service) authorizeScope(ctx context.Context, p *Principal, scope string) (*Principal, error) {
	if p == nil {
		return nil, authRequired()
	}
	g, err := activeGrant(s.Repo.WithContext(ctx), p.GrantID, false)
	if err != nil {
		return nil, err
	}
	actual := principal(g)
	if actual.UserID != p.UserID || !slices.Contains(actual.Scopes, scope) {
		return nil, Error(403, "client_scope_denied", "客户端没有此操作权限")
	}
	return actual, nil
}
func (s *Service) AuthorizeScope(ctx context.Context, p *Principal, scope string) error {
	_, err := s.authorizeScope(ctx, p, scope)
	return err
}
func (s *Service) Authorize(ctx context.Context, p *Principal, scope, canvasID string) error {
	actual, err := s.authorizeScope(ctx, p, scope)
	if err != nil {
		return err
	}
	if actual.ResourceSelector.Mode == "selected" && !slices.Contains(actual.ResourceSelector.CanvasIDs, canvasID) {
		return Error(404, "not_found", "对象不在授权范围内")
	}
	return nil
}
func (s *Service) Grants(ctx context.Context, userID string) ([]GrantView, error) {
	r := s.Repo.WithContext(ctx)
	if err := activeUser(r, userID); err != nil {
		return nil, err
	}
	items, err := r.ExternalGrants(userID)
	if err != nil {
		return nil, err
	}
	out := make([]GrantView, 0, len(items))
	for _, g := range items {
		p := principal(&g)
		out = append(out, GrantView{ExternalClientGrant: g, Scopes: p.Scopes, ResourceSelector: p.ResourceSelector, Space: "personal"})
	}
	return out, nil
}
func (s *Service) Revoke(ctx context.Context, userID, id string) error {
	r := s.Repo.WithContext(ctx)
	g, err := r.ExternalGrant(id, false)
	if err != nil || g.UserID != userID {
		return Error(404, "not_found", "授权不存在")
	}
	return r.RevokeExternalGrant(id, userID, time.Now())
}
