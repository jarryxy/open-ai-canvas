package clientaccess

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"path/filepath"
	"testing"
	"time"
	"yingce/backend/internal/kernel"
	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"
)

func authFixture(t *testing.T) (*Service, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "auth.db")), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&model.User{}, &model.ExternalAuthChallenge{}, &model.ExternalClientGrant{}, &model.ExternalClientToken{}, &model.ExternalAuthExchange{}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"alice", "bob"} {
		if err = db.Create(&model.User{ID: id, Username: id, Status: model.UserStatusActive}).Error; err != nil {
			t.Fatal(err)
		}
	}
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	block, _ := aes.NewCipher(key)
	aead, _ := cipher.NewGCM(block)
	s := &Service{Repo: repository.New(db), Encrypt: func(s string) (string, error) {
		n := make([]byte, aead.NonceSize())
		if _, err := rand.Read(n); err != nil {
			return "", err
		}
		return base64.RawStdEncoding.EncodeToString(aead.Seal(n, n, []byte(s), nil)), nil
	}, Decrypt: func(s string) (string, error) {
		b, err := base64.RawStdEncoding.DecodeString(s)
		if err != nil {
			return "", err
		}
		p, err := aead.Open(nil, b[:aead.NonceSize()], b[aead.NonceSize():], nil)
		return string(p), err
	}}
	return s, db
}
func challengeFixture(t *testing.T, s *Service) *ChallengeResult {
	t.Helper()
	v, err := s.Challenge(context.Background(), ChallengeRequest{ClientID: "yingce-cli", DeviceLabel: "test device", Space: Space{Type: "personal"}, Scopes: []string{"canvas.read", "canvas.write", "generation.submit"}, ResourceSelector: Selector{Mode: "all_in_space"}})
	if err != nil {
		t.Fatal(err)
	}
	return v
}
func authorizedFixture(t *testing.T, s *Service) (*ChallengeResult, *TokenResult) {
	t.Helper()
	c := challengeFixture(t, s)
	if err := s.Decide(context.Background(), "alice", c.UserCode, Decision{Approve: true, Scopes: []string{"canvas.read", "canvas.write"}}); err != nil {
		t.Fatal(err)
	}
	v, err := s.Exchange(context.Background(), c.DeviceCode, "exchange-123")
	if err != nil {
		t.Fatal(err)
	}
	return c, v
}
func reasonIs(t *testing.T, err error, reason string) {
	t.Helper()
	var e *kernel.AppError
	if !errors.As(err, &e) || string(e.Reason) != reason {
		t.Fatalf("expected reason %s, got %v", reason, err)
	}
}

func TestDeviceAuthorizationReplayAndRevocation(t *testing.T) {
	s, db := authFixture(t)
	ctx := context.Background()
	c, tokens := authorizedFixture(t, s)
	replayed, err := s.Exchange(ctx, c.DeviceCode, "exchange-123")
	if err != nil || replayed.AccessToken != tokens.AccessToken {
		t.Fatalf("lost exchange response not replayed: %v", err)
	}
	var count int64
	db.Model(&model.ExternalClientGrant{}).Count(&count)
	if count != 1 {
		t.Fatalf("duplicate grants: %d", count)
	}
	p, err := s.Authenticate(ctx, tokens.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Authorize(ctx, p, "canvas.write", "canvas-1"); err != nil {
		t.Fatal(err)
	}
	reasonIs(t, s.Authorize(ctx, p, "generation.submit", "canvas-1"), "client_scope_denied")
	reasonIs(t, s.Revoke(ctx, "bob", tokens.GrantID), "not_found")
	if err = s.Revoke(ctx, "alice", tokens.GrantID); err != nil {
		t.Fatal(err)
	}
	_, err = s.Authenticate(ctx, tokens.AccessToken)
	reasonIs(t, err, "client_auth_required")
	_, err = s.Exchange(ctx, c.DeviceCode, "exchange-123")
	reasonIs(t, err, "client_auth_required")
}
func TestRefreshResponseRecoveryAndReuseRevokesFamily(t *testing.T) {
	s, db := authFixture(t)
	ctx := context.Background()
	_, tokens := authorizedFixture(t, s)
	next, err := s.Refresh(ctx, tokens.RefreshToken, "refresh-123")
	if err != nil {
		t.Fatal(err)
	}
	replay, err := s.Refresh(ctx, tokens.RefreshToken, "refresh-123")
	if err != nil || next.AccessToken != replay.AccessToken {
		t.Fatalf("refresh replay failed: %v", err)
	}
	var receipt model.ExternalAuthExchange
	if err = db.Where("grant_id = ?", tokens.GrantID).First(&receipt).Error; err != nil {
		t.Fatal(err)
	}
	if receipt.Ciphertext == "" || receipt.Ciphertext == tokens.AccessToken {
		t.Fatal("receipt must be encrypted")
	}
	_, err = s.Refresh(ctx, tokens.RefreshToken, "refresh-other")
	reasonIs(t, err, "client_auth_required")
	_, err = s.Authenticate(ctx, next.AccessToken)
	reasonIs(t, err, "client_auth_required")
}
func TestChallengeDeniedExpiredAndPollLimits(t *testing.T) {
	s, db := authFixture(t)
	ctx := context.Background()
	c := challengeFixture(t, s)
	v, err := s.Exchange(ctx, c.DeviceCode, "exchange-123")
	if err != nil || v.Status != "pending" {
		t.Fatalf("pending: %v", err)
	}
	_, err = s.Exchange(ctx, c.DeviceCode, "exchange-123")
	reasonIs(t, err, "slow_down")
	if err = s.Decide(ctx, "alice", c.UserCode, Decision{}); err != nil {
		t.Fatal(err)
	}
	_, err = s.Exchange(ctx, c.DeviceCode, "exchange-123")
	reasonIs(t, err, "authorization_denied")
	c = challengeFixture(t, s)
	db.Model(&model.ExternalAuthChallenge{}).Where("user_code = ?", c.UserCode).Update("expires_at", time.Now().Add(-time.Minute))
	_, err = s.Exchange(ctx, c.DeviceCode, "exchange-123")
	reasonIs(t, err, "challenge_expired")
}
func TestGrantScopeAndAccountAreRevalidated(t *testing.T) {
	s, db := authFixture(t)
	ctx := context.Background()
	_, tokens := authorizedFixture(t, s)
	p, err := s.Authenticate(ctx, tokens.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	db.Model(&model.ExternalClientGrant{}).Where("id = ?", p.GrantID).Update("selector_json", `{"mode":"selected","canvasIds":["selected"]}`)
	if err = s.Authorize(ctx, p, "canvas.read", "selected"); err != nil {
		t.Fatal(err)
	}
	reasonIs(t, s.Authorize(ctx, p, "canvas.read", "different"), "not_found")
	reasonIs(t, s.Authorize(ctx, p, "canvas.write", ""), "not_found")
	db.Model(&model.User{}).Where("id = ?", "alice").Update("status", "disabled")
	reasonIs(t, s.Authorize(ctx, p, "canvas.read", "selected"), "client_auth_required")
}
func TestChallengeRejectsUnsupportedSpaceAndScopeEscalation(t *testing.T) {
	s, _ := authFixture(t)
	ctx := context.Background()
	_, err := s.Challenge(ctx, ChallengeRequest{ClientID: "yingce-cli", DeviceLabel: "test", Space: Space{Type: "team", TeamID: "team-1"}, Scopes: []string{"canvas.read"}, ResourceSelector: Selector{Mode: "all_in_space"}})
	reasonIs(t, err, "unsupported_space")
	c := challengeFixture(t, s)
	reasonIs(t, s.Decide(ctx, "alice", c.UserCode, Decision{Approve: true, Scopes: []string{"resource.write"}}), "invalid_argument")
}
