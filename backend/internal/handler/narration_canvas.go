package handler

import (
	"github.com/gin-gonic/gin"
	"yingce/backend/internal/service"
)

func registerNarrationCanvasRoutes(r *gin.RouterGroup, svc *service.Service) {
	r.POST("/episodes/:episodeId/canvas-prepare", narrationRoute(svc, func(c *gin.Context, u string) (any, error) {
		var req struct {
			Revision int64  `json:"revision"`
			Kind     string `json:"kind"`
			TargetID string `json:"targetId"`
		}
		if err := narrationBind(c, &req); err != nil {
			return nil, err
		}
		return svc.PrepareNarrationCanvasGeneration(u, c.Param("episodeId"), req.Kind, req.TargetID, req.Revision)
	}))
	r.GET("/projects/:projectId/canvas", narrationRoute(svc, func(c *gin.Context, u string) (any, error) { return svc.NarrationCanvas(u, c.Param("projectId")) }))
	r.POST("/projects/:projectId/canvas", narrationRoute(svc, func(c *gin.Context, u string) (any, error) {
		var req struct {
			CanvasID string `json:"canvasId"`
		}
		if err := narrationBind(c, &req); err != nil {
			return nil, err
		}
		return svc.BindNarrationCanvas(u, c.Param("projectId"), req.CanvasID)
	}))
	r.POST("/projects/:projectId/canvas-assets", narrationRoute(svc, func(c *gin.Context, u string) (any, error) {
		var req struct {
			Resources []service.NarrationCanvasAssetInput `json:"resources"`
		}
		if err := narrationBind(c, &req); err != nil {
			return nil, err
		}
		return svc.NarrationCanvasAssets(u, c.Param("projectId"), req.Resources)
	}))
	r.POST("/episodes/:episodeId/canvas-adopt", narrationRoute(svc, func(c *gin.Context, u string) (any, error) {
		var req service.NarrationCanvasAdoptRequest
		if err := narrationBind(c, &req); err != nil {
			return nil, err
		}
		return svc.AdoptNarrationCanvas(u, c.Param("episodeId"), req)
	}))
}
