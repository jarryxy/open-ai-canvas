package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const Contract = "external-authoring/2"

type Error struct {
	Code           int    `json:"code"`
	Reason         string `json:"reason"`
	Message        string `json:"message"`
	Retryable      bool   `json:"retryable"`
	RecoveryAction string `json:"recoveryAction,omitempty"`
	OperationID    string `json:"operationId,omitempty"`
	Status         int    `json:"-"`
}

func (e *Error) Error() string { return e.Message }
func Invalid(message string) *Error {
	return &Error{Code: 2, Reason: "invalid_argument", Message: message}
}
func (e *Error) ExitCode() int {
	switch {
	case e.Reason == "wait_timeout":
		return 20
	case e.Reason == "submission_unknown":
		return 8
	case strings.Contains(e.Reason, "quote_") || e.Reason == "cost_limit_exceeded":
		return 6
	case e.Status == 401 || e.Reason == "client_auth_required":
		return 3
	case e.Status == 403:
		return 4
	case e.Status == 409 || strings.Contains(e.Reason, "conflict"):
		return 5
	case e.Status >= 500:
		return 7
	case e.Code == 2 || e.Status == 400 || e.Reason == "contract_mismatch":
		return 2
	default:
		return 7
	}
}

type Client struct {
	Server string
	HTTP   *http.Client
	Token  func(context.Context) (string, error)
}

func New(server string) *Client {
	return &Client{Server: server, HTTP: &http.Client{Timeout: 60 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}
func NormalizeOrigin(raw string, allowLocal bool) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return "", Invalid("server 必须是无路径、凭据、查询参数的 HTTPS origin")
	}
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)
	u.Path = ""
	ip := net.ParseIP(u.Hostname())
	local := u.Hostname() == "localhost" || (ip != nil && ip.IsLoopback())
	if u.Scheme != "https" && !(u.Scheme == "http" && local && allowLocal) {
		return "", Invalid("仅 --allow-local-http 可对 localhost 使用 HTTP")
	}
	return u.String(), nil
}

func (c *Client) Do(ctx context.Context, method, path string, body any, authenticated bool) (json.RawMessage, error) {
	var raw []byte
	var err error
	if body != nil {
		raw, err = json.Marshal(body)
		if err != nil {
			return nil, err
		}
	}
	return c.Raw(ctx, method, path, bytes.NewReader(raw), "application/json", nil, authenticated)
}
func (c *Client) Raw(ctx context.Context, method, path string, body io.Reader, contentType string, headers map[string]string, authenticated bool) (json.RawMessage, error) {
	if !strings.HasPrefix(path, "/api/external/") {
		return nil, Invalid("外部客户端只允许 external 路由")
	}
	req, err := http.NewRequestWithContext(ctx, method, c.Server+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Yingce-Contract", Contract)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if authenticated {
		if c.Token == nil {
			return nil, &Error{Reason: "client_auth_required", Message: "请先登录"}
		}
		token, e := c.Token(ctx)
		if e != nil {
			return nil, e
		}
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, &Error{Reason: "network_error", Message: "无法确认服务器响应", Retryable: true}
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, &Error{Reason: "network_error", Message: "服务器响应读取中断", Retryable: true}
	}
	var env struct {
		Code   int             `json:"code"`
		Data   json.RawMessage `json:"data"`
		Msg    string          `json:"msg"`
		Reason string          `json:"reason"`
	}
	if json.Unmarshal(raw, &env) != nil || len(env.Data) == 0 && env.Msg == "" && env.Reason == "" {
		return nil, &Error{Reason: "invalid_response", Message: fmt.Sprintf("服务器返回无效信封 (HTTP %d)", resp.StatusCode), Status: resp.StatusCode}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || env.Code != 0 {
		msg := env.Msg
		if msg == "" {
			msg = http.StatusText(resp.StatusCode)
		}
		return nil, &Error{Code: env.Code, Reason: env.Reason, Message: msg, Status: resp.StatusCode, Retryable: resp.StatusCode == 429 || resp.StatusCode >= 500}
	}
	return env.Data, nil
}
func AsError(err error) *Error {
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return &Error{Reason: "local_error", Message: err.Error()}
}
