package handler

import (
	"encoding/json"
	"github.com/gin-gonic/gin"
	"io"
	"net/http"
	"time"
	"yingce/backend/internal/service"
)

func externalGenerationBody(c *gin.Context, out any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
	d := json.NewDecoder(c.Request.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(out); err != nil {
		failService(c, service.BadAuthRequest("外部生成参数无效"))
		return false
	}
	if err := d.Decode(&struct{}{}); err != io.EOF {
		failService(c, service.BadAuthRequest("请求只能包含一个 JSON 对象"))
		return false
	}
	return true
}

func RegisterExternalGenerationRoutes(api *gin.RouterGroup, svc *service.Service) {
	r := api.Group("/external")
	r.GET("/capabilities", func(c *gin.Context) {
		p, okp := RequireExternalPrincipal(c, svc)
		if !okp {
			return
		}
		v, err := svc.ExternalCapabilities(c.Request.Context(), p)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, v)
	})
	r.GET("/models", func(c *gin.Context) {
		p, okp := RequireExternalPrincipal(c, svc)
		if !okp {
			return
		}
		items, err := svc.ExternalModels(c.Request.Context(), p, c.Query("mode"))
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"items": items})
	})
	r.GET("/models/:id", func(c *gin.Context) {
		p, okp := RequireExternalPrincipal(c, svc)
		if !okp {
			return
		}
		items, err := svc.ExternalModels(c.Request.Context(), p, "")
		if err != nil {
			failService(c, err)
			return
		}
		for _, item := range items {
			if item.ID == c.Param("id") {
				ok(c, item)
				return
			}
		}
		failService(c, service.NotFound("模型不存在或不可用"))
	})
	r.POST("/generation/quotes", func(c *gin.Context) {
		p, okp := RequireExternalPrincipal(c, svc)
		if !okp {
			return
		}
		if !enforceRateLimit(c, "external-quote:"+p.UserID, 30, time.Minute) {
			return
		}
		var req service.ExternalQuoteRequest
		if !externalGenerationBody(c, &req) {
			return
		}
		v, err := svc.ExternalGenerationQuote(c.Request.Context(), p, req)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, v)
	})
	r.POST("/generations", func(c *gin.Context) {
		p, okp := RequireExternalPrincipal(c, svc)
		if !okp {
			return
		}
		if !enforceRateLimit(c, "external-submit:"+p.UserID, 30, time.Minute) {
			return
		}
		var req service.ExternalSubmitRequest
		if !externalGenerationBody(c, &req) {
			return
		}
		v, err := svc.ExternalGenerationSubmit(c.Request.Context(), p, req)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, v)
	})
	r.GET("/tasks/:id", func(c *gin.Context) {
		p, okp := RequireExternalPrincipal(c, svc)
		if !okp {
			return
		}
		v, err := svc.ExternalTask(c.Request.Context(), p, c.Param("id"))
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, v)
	})
	r.POST("/tasks/:id/cancel", func(c *gin.Context) {
		p, okp := RequireExternalPrincipal(c, svc)
		if !okp {
			return
		}
		var req struct {
			OperationID string `json:"operationId"`
		}
		if !externalGenerationBody(c, &req) {
			return
		}
		v, err := svc.ExternalCancelTask(c.Request.Context(), p, c.Param("id"), req.OperationID)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, v)
	})
}
