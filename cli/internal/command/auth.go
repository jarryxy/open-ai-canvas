package command

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"yingce/cli/internal/auth"
	"yingce/cli/internal/client"
	"yingce/cli/internal/state"
)

type challenge struct {
	DeviceCode       string    `json:"deviceCode"`
	UserCode         string    `json:"userCode"`
	VerificationURL  string    `json:"verificationUrl"`
	ExpiresAt        time.Time `json:"expiresAt"`
	PollAfterSeconds int       `json:"pollAfterSeconds"`
	ExchangeID       string    `json:"exchangeId"`
}

func (a *App) identityKey() string { return state.Hash([]byte(a.server + "\x00" + a.profileName)) }
func (a *App) token(ctx context.Context) (string, error) {
	unlock, err := a.store.Lock(ctx, "auth-"+a.identityKey())
	if err != nil {
		return "", err
	}
	defer unlock()
	c, err := a.vault.Load(ctx)
	if err != nil {
		return "", &client.Error{Reason: "client_auth_required", Message: "当前站点没有可读取凭据，请先 auth login"}
	}
	if c.ExpiresAt.After(time.Now().Add(30*time.Second)) && c.RefreshID == "" {
		return c.AccessToken, nil
	}
	if c.RefreshToken == "" {
		return "", &client.Error{Reason: "client_auth_required", Message: "登录已过期，请重新授权"}
	}
	if c.RefreshID == "" {
		c.RefreshID = state.ID("refresh_")
		if err = a.vault.Save(ctx, c); err != nil {
			return "", err
		}
	}
	raw, err := a.client.Do(ctx, "POST", "/api/external/auth/refresh", map[string]string{"refreshToken": c.RefreshToken, "refreshId": c.RefreshID}, false)
	if err != nil {
		return "", err
	}
	var next auth.Credentials
	if err = json.Unmarshal(raw, &next); err != nil {
		return "", err
	}
	if next.AccessToken == "" || next.RefreshToken == "" {
		return "", errors.New("刷新响应缺少凭据")
	}
	next.Subject = c.Subject
	if err = a.vault.Save(ctx, next); err != nil {
		return "", err
	}
	return next.AccessToken, nil
}
func (a *App) subject() (string, error) {
	c, err := a.vault.Load(a.ctx)
	if err != nil {
		return "", err
	}
	if c.Subject != "" {
		return c.Subject, nil
	}
	raw, err := a.client.Do(a.ctx, "GET", "/api/external/me", nil, true)
	if err != nil {
		return "", err
	}
	var me struct {
		UserID string `json:"userId"`
	}
	if err = json.Unmarshal(raw, &me); err != nil {
		return "", err
	}
	if me.UserID == "" {
		return "", errors.New("服务器身份响应缺少 userId")
	}
	return me.UserID, nil
}

func (a *App) authCommand() (any, error) {
	switch a.args.word(1) {
	case "login":
		if err := a.vault.Check(); err != nil {
			return nil, err
		}
		scopes := []string{"canvas.read", "canvas.write", "resource.read", "resource.write"}
		if a.args.flag("scopes") != "" {
			scopes = strings.Split(a.args.flag("scopes"), ",")
		}
		label := a.args.flag("device-label")
		if label == "" {
			label = "yingce CLI (" + runtime.GOOS + ")"
		}
		raw, err := a.client.Do(a.ctx, "POST", "/api/external/auth/challenges", map[string]any{"clientId": "yingce-cli", "deviceLabel": label, "scopes": scopes, "space": map[string]string{"type": "personal"}, "resourceSelector": map[string]string{"mode": "all_in_space"}}, false)
		if err != nil {
			return nil, err
		}
		var ch challenge
		if err = json.Unmarshal(raw, &ch); err != nil {
			return nil, err
		}
		if ch.DeviceCode == "" || ch.UserCode == "" {
			return nil, errors.New("授权挑战响应不完整")
		}
		ch.ExchangeID = state.ID("exchange_")
		if err = a.store.Write("challenge-"+a.identityKey()+".json", ch); err != nil {
			return nil, err
		}
		if a.profile.Server != a.server {
			a.profile.CanvasID = ""
		}
		a.profile.Server = a.server
		a.profile.CredentialStore = a.vault.Backend
		if err = a.store.SaveProfile(a.profileName, a.profile); err != nil {
			return nil, err
		}
		verify, err := url.Parse(ch.VerificationURL)
		if err != nil {
			return nil, errors.New("无效授权地址")
		}
		if !verify.IsAbs() {
			verify, err = url.Parse(a.server + ch.VerificationURL)
		}
		if err != nil || verify.Scheme+"://"+verify.Host != a.server {
			return nil, errors.New("授权地址必须与服务同源")
		}
		ch.VerificationURL = verify.String()
		fmt.Fprintf(a.errout, "请在浏览器登录并授权：%s\n授权码：%s\n", ch.VerificationURL, ch.UserCode)
		if !a.args.yes("no-browser") {
			if err = openBrowser(a.ctx, ch.VerificationURL); err != nil {
				fmt.Fprintln(a.errout, "浏览器未自动打开，请使用上方地址。")
			}
		}
		if a.args.yes("no-wait") {
			return map[string]any{"status": "pending", "userCode": ch.UserCode, "verificationUrl": ch.VerificationURL, "expiresAt": ch.ExpiresAt}, nil
		}
		return a.waitAuth(ch)
	case "wait":
		var ch challenge
		if err := a.store.Read("challenge-"+a.identityKey()+".json", &ch); err != nil {
			return nil, errors.New("当前 profile 无待完成授权，请 auth login")
		}
		return a.waitAuth(ch)
	case "status":
		return a.client.Do(a.ctx, "GET", "/api/external/me", nil, true)
	case "logout":
		if !a.args.yes("local-only") {
			if _, err := a.client.Do(a.ctx, "POST", "/api/external/auth/revoke", map[string]any{}, true); err != nil {
				return nil, fmt.Errorf("远端撤销未确认，保留本地凭据供重试；可显式 --local-only：%w", err)
			}
		}
		if err := a.vault.Delete(a.ctx); err != nil {
			return nil, err
		}
		_ = a.store.Remove("challenge-" + a.identityKey() + ".json")
		return map[string]any{"loggedOut": true, "remoteRevoked": !a.args.yes("local-only")}, nil
	case "grants":
		switch a.args.word(2) {
		case "list":
			return a.client.Do(a.ctx, "GET", "/api/external/auth/grants", nil, true)
		case "revoke":
			id := a.args.word(3)
			if id == "" {
				return nil, client.Invalid("需要 grant ID")
			}
			return a.client.Do(a.ctx, "DELETE", "/api/external/auth/grants/"+escape(id), nil, true)
		}
	}
	return nil, client.Invalid("使用 auth login|wait|status|logout|grants list|grants revoke")
}
func (a *App) waitAuth(ch challenge) (any, error) {
	interval := time.Duration(ch.PollAfterSeconds) * time.Second
	if interval < time.Second {
		interval = 5 * time.Second
	}
	for {
		if !ch.ExpiresAt.IsZero() && time.Now().After(ch.ExpiresAt) {
			return nil, &client.Error{Reason: "client_auth_required", Message: "授权挑战已过期，请重新 login"}
		}
		raw, err := a.client.Do(a.ctx, "POST", "/api/external/auth/exchange", map[string]string{"deviceCode": ch.DeviceCode, "exchangeId": ch.ExchangeID}, false)
		if err != nil {
			ce := client.AsError(err)
			if ce.Status != 429 {
				return nil, err
			}
		} else {
			var response struct {
				Status           string `json:"status"`
				PollAfterSeconds int    `json:"pollAfterSeconds"`
				auth.Credentials
			}
			if err = json.Unmarshal(raw, &response); err != nil {
				return nil, err
			}
			if response.Status == "authorized" {
				if response.AccessToken == "" || response.RefreshToken == "" {
					return nil, errors.New("授权响应缺少凭据")
				}
				if err = a.vault.Save(a.ctx, response.Credentials); err != nil {
					return nil, err
				}
				me, err := a.client.Do(a.ctx, "GET", "/api/external/me", nil, true)
				if err != nil {
					return nil, err
				}
				var identity struct {
					UserID string `json:"userId"`
				}
				if err = json.Unmarshal(me, &identity); err != nil {
					return nil, err
				}
				if identity.UserID == "" {
					return nil, errors.New("授权后身份缺少 userId")
				}
				response.Subject = identity.UserID
				if err = a.vault.Save(a.ctx, response.Credentials); err != nil {
					return nil, err
				}
				_ = a.store.Remove("challenge-" + a.identityKey() + ".json")
				return map[string]any{"status": "authorized", "profile": a.profileName, "server": a.server, "credentialStore": a.vault.Backend, "identity": me}, nil
			}
			if response.Status != "pending" {
				return nil, &client.Error{Reason: "client_auth_required", Message: "授权被拒绝或已过期"}
			}
			if response.PollAfterSeconds > 0 {
				interval = time.Duration(response.PollAfterSeconds) * time.Second
			}
		}
		select {
		case <-a.ctx.Done():
			return nil, a.ctx.Err()
		case <-time.After(interval):
		}
	}
}
func openBrowser(ctx context.Context, link string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.CommandContext(ctx, "open", link).Run()
	case "windows":
		return exec.CommandContext(ctx, "rundll32", "url.dll,FileProtocolHandler", link).Run()
	default:
		return exec.CommandContext(ctx, "xdg-open", link).Run()
	}
}
func escape(s string) string { return url.PathEscape(s) }
