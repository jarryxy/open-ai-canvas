package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"yingce/backend/internal/service"
)

func externalCanvasJSON(c *gin.Context, value any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil {
		failService(c, service.BadAuthRequest("JSON 参数无效: "+err.Error()))
		return false
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		failService(c, service.BadAuthRequest("请求必须只有一个 JSON 对象"))
		return false
	}
	return true
}
func externalCanvasLimit(c *gin.Context) int { n, _ := strconv.Atoi(c.Query("limit")); return n }
func externalCanvasCSV(value string) []string {
	if value == "" {
		return nil
	}
	return strings.Split(value, ",")
}

func RegisterExternalCanvasRoutes(api *gin.RouterGroup, svc *service.Service) {
	r := api.Group("/external")
	r.GET("/canvases", func(c *gin.Context) {
		p, yes := RequireExternalPrincipal(c, svc)
		if !yes {
			return
		}
		v, e := svc.ExternalCanvasList(c.Request.Context(), p, c.Query("cursor"), externalCanvasLimit(c))
		if e != nil {
			failService(c, e)
			return
		}
		ok(c, v)
	})
	r.POST("/canvases", func(c *gin.Context) {
		p, yes := RequireExternalPrincipal(c, svc)
		if !yes {
			return
		}
		var req service.ExternalCanvasCreate
		if !externalCanvasJSON(c, &req) {
			return
		}
		v, e := svc.ExternalCreateCanvas(c.Request.Context(), p, req)
		if e != nil {
			failService(c, e)
			return
		}
		ok(c, v)
	})
	r.GET("/canvases/:id", func(c *gin.Context) {
		p, yes := RequireExternalPrincipal(c, svc)
		if !yes {
			return
		}
		v, e := svc.ExternalCanvasShow(c.Request.Context(), p, c.Param("id"))
		if e != nil {
			failService(c, e)
			return
		}
		ok(c, v)
	})
	r.GET("/canvases/:id/nodes", func(c *gin.Context) {
		p, yes := RequireExternalPrincipal(c, svc)
		if !yes {
			return
		}
		v, e := svc.ExternalCanvasNodes(c.Request.Context(), p, c.Param("id"), c.Query("cursor"), externalCanvasLimit(c), externalCanvasCSV(c.Query("types")), externalCanvasCSV(c.Query("keys")))
		if e != nil {
			failService(c, e)
			return
		}
		ok(c, v)
	})
	r.GET("/canvases/:id/nodes/:nodeId", func(c *gin.Context) {
		p, yes := RequireExternalPrincipal(c, svc)
		if !yes {
			return
		}
		v, e := svc.ExternalCanvasNode(c.Request.Context(), p, c.Param("id"), c.Param("nodeId"), c.Query("key"))
		if e != nil {
			failService(c, e)
			return
		}
		ok(c, v)
	})
	r.GET("/canvases/:id/connections", func(c *gin.Context) {
		p, yes := RequireExternalPrincipal(c, svc)
		if !yes {
			return
		}
		v, e := svc.ExternalCanvasConnections(c.Request.Context(), p, c.Param("id"), c.Query("cursor"), externalCanvasLimit(c))
		if e != nil {
			failService(c, e)
			return
		}
		ok(c, v)
	})
	r.POST("/canvases/:id/commands", func(c *gin.Context) {
		p, yes := RequireExternalPrincipal(c, svc)
		if !yes {
			return
		}
		var req service.ExternalCanvasCommands
		if !externalCanvasJSON(c, &req) {
			return
		}
		v, e := svc.ExternalApplyCanvasCommands(c.Request.Context(), p, c.Param("id"), req)
		if e != nil {
			failService(c, e)
			return
		}
		ok(c, v)
	})
	r.POST("/canvases/:id/edit-leases", func(c *gin.Context) {
		p, yes := RequireExternalPrincipal(c, svc)
		if !yes {
			return
		}
		var req service.CanvasEditLeaseRequest
		if !externalCanvasJSON(c, &req) {
			return
		}
		v, e := svc.ExternalEditLease(c.Request.Context(), p, c.Param("id"), req)
		if e != nil {
			failService(c, e)
			return
		}
		ok(c, v)
	})
	r.POST("/canvases/:id/imports", func(c *gin.Context) {
		p, yes := RequireExternalPrincipal(c, svc)
		if !yes {
			return
		}
		var req service.ExternalImportRequest
		if !externalCanvasJSON(c, &req) {
			return
		}
		v, e := svc.ExternalImportResource(c.Request.Context(), p, c.Param("id"), req)
		if e != nil {
			failService(c, e)
			return
		}
		ok(c, v)
	})
	r.GET("/operations", func(c *gin.Context) {
		p, yes := RequireExternalPrincipal(c, svc)
		if !yes {
			return
		}
		v, e := svc.ExternalOperations(c.Request.Context(), p, c.Query("cursor"), externalCanvasLimit(c))
		if e != nil {
			failService(c, e)
			return
		}
		ok(c, v)
	})
	r.GET("/operations/:id", func(c *gin.Context) {
		p, yes := RequireExternalPrincipal(c, svc)
		if !yes {
			return
		}
		v, e := svc.ExternalOperation(c.Request.Context(), p, c.Param("id"))
		if e != nil {
			failService(c, e)
			return
		}
		ok(c, v)
	})
	r.POST("/uploads", func(c *gin.Context) {
		p, yes := RequireExternalPrincipal(c, svc)
		if !yes {
			return
		}
		policy, available := loadRuntimePolicy(c, svc)
		if !available || !enforceRateLimit(c, "resources-upload:"+p.UserID, policy.Request.ResourceUploadPerMinute, time.Minute) {
			return
		}
		var req service.ExternalUploadRequest
		if !externalCanvasJSON(c, &req) {
			return
		}
		v, e := svc.ExternalCreateUpload(c.Request.Context(), p, req)
		if e != nil {
			failService(c, e)
			return
		}
		ok(c, v)
	})
	r.GET("/uploads/:id", func(c *gin.Context) {
		p, yes := RequireExternalPrincipal(c, svc)
		if !yes {
			return
		}
		v, e := svc.ExternalUploadStatus(c.Request.Context(), p, c.Param("id"))
		if e != nil {
			failService(c, e)
			return
		}
		ok(c, v)
	})
	r.PUT("/uploads/:id/chunks/:index", func(c *gin.Context) {
		p, yes := RequireExternalPrincipal(c, svc)
		if !yes {
			return
		}
		index, e := strconv.Atoi(c.Param("index"))
		if e != nil {
			failService(c, service.BadAuthRequest("分片序号无效"))
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8<<20)
		v, e := svc.ExternalUploadChunk(c.Request.Context(), p, c.Param("id"), index, c.GetHeader("X-Content-SHA256"), c.Request.Body)
		if e != nil {
			failService(c, e)
			return
		}
		ok(c, v)
	})
	r.POST("/uploads/:id/complete", func(c *gin.Context) {
		p, yes := RequireExternalPrincipal(c, svc)
		if !yes {
			return
		}
		v, e := svc.ExternalCompleteUpload(c.Request.Context(), p, c.Param("id"))
		if e != nil {
			failService(c, e)
			return
		}
		ok(c, v)
	})
	r.GET("/resources", func(c *gin.Context) {
		p, yes := RequireExternalPrincipal(c, svc)
		if !yes {
			return
		}
		v, e := svc.ExternalResources(c.Request.Context(), p, externalCanvasLimit(c))
		if e != nil {
			failService(c, e)
			return
		}
		ok(c, gin.H{"items": v})
	})
	r.GET("/resources/:id", func(c *gin.Context) {
		p, yes := RequireExternalPrincipal(c, svc)
		if !yes {
			return
		}
		v, e := svc.ExternalGetResource(c.Request.Context(), p, c.Param("id"), c.Query("canvasId"))
		if e != nil {
			failService(c, e)
			return
		}
		ok(c, v)
	})
	file := func(c *gin.Context) {
		p, yes := RequireExternalPrincipal(c, svc)
		if !yes {
			return
		}
		v, e := svc.ExternalResourceDelivery(c.Request.Context(), p, c.Param("id"), c.Query("canvasId"), c.GetHeader("Range"))
		if e != nil {
			failService(c, e)
			return
		}
		serveResourceDelivery(c, v, "private, no-store", "")
	}
	r.GET("/resources/:id/file", file)
	r.HEAD("/resources/:id/file", file)
}
