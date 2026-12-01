package handler

import (
	"crypto/subtle"
	"github.com/gin-gonic/gin"
	"net/http"
	"strings"
	"time"
	"yingce/backend/internal/service"
)

// External credentials are accepted only on the explicit external route surface.
func RequireExternalPrincipal(c *gin.Context, svc *service.Service) (*service.ExternalPrincipal, bool) {
	c.Header("Cache-Control", "no-store")
	parts := strings.Fields(c.GetHeader("Authorization"))
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		failService(c, &service.AppError{Status: 401, Code: 401, Reason: service.ErrorReason("client_auth_required"), Message: "请先登录客户端"})
		return nil, false
	}
	p, err := svc.ExternalAuthenticate(c.Request.Context(), parts[1])
	if err != nil {
		failService(c, err)
		return nil, false
	}
	if !externalStorageReadOnlyExempt(c.Request.Method, c.FullPath()) {
		if err := svc.RequireStorageWritable(p.UserID); err != nil {
			failService(c, err)
			return nil, false
		}
	}
	return p, true
}

func externalStorageReadOnlyExempt(method, path string) bool {
	if method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions || method == http.MethodDelete {
		return true
	}
	route := strings.TrimPrefix(path, "/api")
	if strings.HasPrefix(route, "/external/auth/") {
		return true
	}
	switch route {
	case "/external/tasks/:id/cancel", "/external/generation/quotes", "/external/canvases/:id/edit-leases", "/external/dramas/:id/pause", "/external/workflows/:id/cancel":
		return true
	}
	return false
}
func externalAuthBody(c *gin.Context, out any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
	if err := c.ShouldBindJSON(out); err != nil {
		failService(c, service.BadAuthRequest("客户端授权参数无效"))
		return false
	}
	return true
}
func externalCSRF(c *gin.Context, svc *service.Service, purpose string) bool {
	expected, err := svc.ExternalCSRF(sessionCookie(c), purpose)
	if err != nil {
		failService(c, err)
		return false
	}
	provided := c.GetHeader("X-Canvas-CSRF")
	if provided == "" || subtle.ConstantTimeCompare([]byte(expected), []byte(provided)) != 1 {
		failService(c, service.Forbidden("页面授权凭据已失效，请重新加载"))
		return false
	}
	return true
}
func RegisterExternalAuthRoutes(api *gin.RouterGroup, svc *service.Service) {
	auth := api.Group("/external/auth")
	auth.Use(func(c *gin.Context) { c.Header("Cache-Control", "no-store") })
	auth.POST("/challenges", func(c *gin.Context) {
		if !enforceRateLimit(c, "external-challenge:"+c.ClientIP(), 20, 10*time.Minute) {
			return
		}
		var req service.ExternalChallengeRequest
		if !externalAuthBody(c, &req) {
			return
		}
		v, err := svc.ExternalChallenge(c.Request.Context(), req)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, v)
	})
	auth.POST("/exchange", func(c *gin.Context) {
		if !enforceRateLimit(c, "external-exchange:"+c.ClientIP(), 180, time.Minute) {
			return
		}
		var req struct {
			DeviceCode string `json:"deviceCode"`
			ExchangeID string `json:"exchangeId"`
		}
		if !externalAuthBody(c, &req) {
			return
		}
		v, err := svc.ExternalExchange(c.Request.Context(), req.DeviceCode, req.ExchangeID)
		if err != nil {
			c.Header("Retry-After", "5")
			failService(c, err)
			return
		}
		ok(c, v)
	})
	auth.POST("/refresh", func(c *gin.Context) {
		if !enforceRateLimit(c, "external-refresh:"+c.ClientIP(), 60, time.Minute) {
			return
		}
		var req struct {
			RefreshToken string `json:"refreshToken"`
			RefreshID    string `json:"refreshId"`
		}
		if !externalAuthBody(c, &req) {
			return
		}
		v, err := svc.ExternalRefresh(c.Request.Context(), req.RefreshToken, req.RefreshID)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, v)
	})
	auth.POST("/revoke", func(c *gin.Context) {
		p, good := RequireExternalPrincipal(c, svc)
		if !good {
			return
		}
		if err := svc.ExternalRevoke(c.Request.Context(), p.UserID, p.GrantID); err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"revoked": true})
	})
	auth.GET("/grants", func(c *gin.Context) {
		p, good := RequireExternalPrincipal(c, svc)
		if !good {
			return
		}
		v, err := svc.ExternalGrants(c.Request.Context(), p.UserID)
		if err != nil {
			failService(c, err)
			return
		}
		items := make([]service.ExternalGrantView, 0, 1)
		for _, item := range v {
			if item.ID == p.GrantID {
				items = append(items, item)
			}
		}
		ok(c, gin.H{"items": items})
	})
	auth.DELETE("/grants/:id", func(c *gin.Context) {
		p, good := RequireExternalPrincipal(c, svc)
		if !good {
			return
		}
		if c.Param("id") != p.GrantID {
			failService(c, service.Forbidden("客户端只能撤销自身授权；其他授权请在网页设置管理"))
			return
		}
		if err := svc.ExternalRevoke(c.Request.Context(), p.UserID, c.Param("id")); err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"revoked": true})
	})
	api.GET("/external/me", func(c *gin.Context) {
		p, good := RequireExternalPrincipal(c, svc)
		if good {
			ok(c, p)
		}
	})
	api.GET("/auth/device-challenges/:userCode", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		u, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		if !enforceRateLimit(c, "external-device-view:"+u.ID, 30, time.Minute) {
			return
		}
		v, err := svc.ExternalChallengeView(c.Request.Context(), u.ID, c.Param("userCode"))
		if err != nil {
			failService(c, err)
			return
		}
		v.CSRFToken, err = svc.ExternalCSRF(sessionCookie(c), "decision:"+v.UserCode)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, v)
	})
	api.POST("/auth/device-challenges/:userCode/decision", func(c *gin.Context) {
		u, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		code := strings.ToUpper(strings.TrimSpace(c.Param("userCode")))
		if !externalCSRF(c, svc, "decision:"+code) {
			return
		}
		var req service.ExternalAuthDecision
		if !externalAuthBody(c, &req) {
			return
		}
		if err = svc.ExternalDecide(c.Request.Context(), u.ID, code, req); err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"approved": req.Approve})
	})
	api.GET("/profile/client-grants", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		u, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		v, err := svc.ExternalGrants(c.Request.Context(), u.ID)
		if err != nil {
			failService(c, err)
			return
		}
		csrf, err := svc.ExternalCSRF(sessionCookie(c), "grants")
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"items": v, "csrfToken": csrf})
	})
	api.DELETE("/profile/client-grants/:id", func(c *gin.Context) {
		u, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		if !externalCSRF(c, svc, "grants") {
			return
		}
		if err = svc.ExternalRevoke(c.Request.Context(), u.ID, c.Param("id")); err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"revoked": true})
	})
}
