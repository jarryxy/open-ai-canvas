package handler

import (
	"github.com/gin-gonic/gin"
	"yingce/backend/internal/service"
)

func RegisterExternalWorkflowRoutes(api *gin.RouterGroup, svc *service.Service) {
	r := api.Group("/external/workflows")
	r.POST("/plans", func(c *gin.Context) {
		p, good := RequireExternalPrincipal(c, svc)
		if !good {
			return
		}
		var req service.ExternalWorkflowPlanRequest
		if !externalCanvasJSON(c, &req) {
			return
		}
		v, e := svc.ExternalPlanWorkflow(c.Request.Context(), p, req)
		if e != nil {
			failService(c, e)
			return
		}
		ok(c, v)
	})
	r.GET("/:id", func(c *gin.Context) {
		p, good := RequireExternalPrincipal(c, svc)
		if !good {
			return
		}
		v, e := svc.ExternalWorkflow(c.Request.Context(), p, c.Param("id"))
		if e != nil {
			failService(c, e)
			return
		}
		ok(c, v)
	})
	for _, action := range []string{"run", "resume", "cancel"} {
		action := action
		r.POST("/:id/"+action, func(c *gin.Context) {
			p, good := RequireExternalPrincipal(c, svc)
			if !good {
				return
			}
			var req service.ExternalWorkflowActionRequest
			if !externalCanvasJSON(c, &req) {
				return
			}
			v, e := svc.ExternalWorkflowAction(c.Request.Context(), p, c.Param("id"), action, req)
			if e != nil {
				failService(c, e)
				return
			}
			ok(c, v)
		})
	}
}
