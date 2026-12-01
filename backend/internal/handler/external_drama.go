package handler

import (
	"encoding/json"
	"github.com/gin-gonic/gin"
	"io"
	"net/http"
	"strconv"
	"yingce/backend/internal/service"
)

func externalDramaJSON(c *gin.Context, value any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8<<20)
	d := json.NewDecoder(c.Request.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(value); err != nil {
		failService(c, service.BadAuthRequest("短剧 JSON 参数无效"))
		return false
	}
	if err := d.Decode(&struct{}{}); err != io.EOF {
		failService(c, service.BadAuthRequest("请求只能包含一个 JSON 对象"))
		return false
	}
	return true
}
func RegisterExternalDramaRoutes(api *gin.RouterGroup, svc *service.Service) {
	r := api.Group("/external/dramas")
	r.GET("", func(c *gin.Context) {
		p, good := RequireExternalPrincipal(c, svc)
		if !good {
			return
		}
		page, _ := strconv.Atoi(c.Query("page"))
		size, _ := strconv.Atoi(c.Query("pageSize"))
		v, err := svc.ExternalDramaList(c.Request.Context(), p, service.DramaListRequest{Page: page, PageSize: size, Query: c.Query("q"), Status: c.Query("status")})
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, v)
	})
	r.POST("", func(c *gin.Context) {
		p, good := RequireExternalPrincipal(c, svc)
		if !good {
			return
		}
		var req service.ExternalDramaCreateRequest
		if !externalDramaJSON(c, &req) {
			return
		}
		v, err := svc.ExternalCreateDrama(c.Request.Context(), p, req)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, v)
	})
	r.GET("/:id", func(c *gin.Context) {
		p, good := RequireExternalPrincipal(c, svc)
		if !good {
			return
		}
		v, err := svc.ExternalDramaShow(c.Request.Context(), p, c.Param("id"))
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, v)
	})
	r.GET("/:id/objects", func(c *gin.Context) {
		p, good := RequireExternalPrincipal(c, svc)
		if !good {
			return
		}
		v, err := svc.ExternalDramaObjects(c.Request.Context(), p, c.Param("id"), c.Query("kind"), c.Query("episodeId"), c.Query("cursor"), externalCanvasLimit(c))
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, v)
	})
	r.POST("/:id/commands", func(c *gin.Context) {
		p, good := RequireExternalPrincipal(c, svc)
		if !good {
			return
		}
		var req service.ExternalDramaCommandRequest
		if !externalDramaJSON(c, &req) {
			return
		}
		v, err := svc.ExternalDramaCommand(c.Request.Context(), p, c.Param("id"), req)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, v)
	})
	r.GET("/:id/export", func(c *gin.Context) {
		p, good := RequireExternalPrincipal(c, svc)
		if !good {
			return
		}
		v, err := svc.ExternalDramaArchive(c.Request.Context(), p, c.Param("id"), c.Query("format"), c.Query("episodeId"))
		if err != nil {
			failService(c, err)
			return
		}
		streamDramaArchive(c, svc, p.UserID, v)
	})
	r.POST("/:id/pause", func(c *gin.Context) {
		p, good := RequireExternalPrincipal(c, svc)
		if !good {
			return
		}
		var req struct {
			OperationID string `json:"operationId"`
		}
		if !externalDramaJSON(c, &req) {
			return
		}
		v, err := svc.ExternalDramaCommand(c.Request.Context(), p, c.Param("id"), service.ExternalDramaCommandRequest{OperationID: req.OperationID, Kind: "pause"})
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, v)
	})
}
