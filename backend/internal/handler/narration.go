package handler

import (
	"github.com/gin-gonic/gin"
	"mime"
	"net/http"
	"yingce/backend/internal/service"
)

func narrationRoute(svc *service.Service, fn func(*gin.Context, string) (any, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4<<20)
		data, err := fn(c, user.ID)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, data)
	}
}
func narrationBind(c *gin.Context, v any) error {
	if err := c.ShouldBindJSON(v); err != nil {
		return service.BadAuthRequest("请求格式错误")
	}
	return nil
}
func RegisterNarrationRoutes(api *gin.RouterGroup, svc *service.Service) {
	r := api.Group("/narration")
	r.POST("/episodes/:episodeId/review", narrationRoute(svc, func(c *gin.Context, u string) (any, error) {
		var req service.NarrationReviewRequest
		if err := narrationBind(c, &req); err != nil {
			return nil, err
		}
		return svc.ReviewNarrationShot(u, c.Param("episodeId"), req)
	}))
	r.POST("/episodes/:episodeId/prompt-rewrite-preview", narrationRoute(svc, func(c *gin.Context, u string) (any, error) {
		var req service.NarrationPatch
		if err := narrationBind(c, &req); err != nil {
			return nil, err
		}
		return svc.PreviewNarrationRewrite(u, c.Param("episodeId"), req)
	}))
	r.POST("/episodes/:episodeId/prompt-rewrite-prepare", narrationRoute(svc, func(c *gin.Context, u string) (any, error) {
		var req service.NarrationGenerationRequest
		if err := narrationBind(c, &req); err != nil {
			return nil, err
		}
		return svc.PrepareNarrationPromptRewrite(u, c.Param("episodeId"), req)
	}))
	r.POST("/episodes/:episodeId/video-prepare", narrationRoute(svc, func(c *gin.Context, u string) (any, error) {
		var req service.NarrationGenerationRequest
		if err := narrationBind(c, &req); err != nil {
			return nil, err
		}
		return svc.PrepareNarrationStudio(u, c.Param("episodeId"), req)
	}))
	r.POST("/episodes/:episodeId/video-restore", narrationRoute(svc, func(c *gin.Context, u string) (any, error) {
		var req service.NarrationRestoreTakeRequest
		if err := narrationBind(c, &req); err != nil {
			return nil, err
		}
		return svc.RestoreNarrationVideoTake(u, c.Param("episodeId"), req)
	}))
	batches := r.Group("/projects/:projectId/asset-batches")
	batches.GET("", narrationRoute(svc, func(c *gin.Context, u string) (any, error) {
		return svc.NarrationImageBatch(u, c.Param("projectId"), "")
	}))
	for _, path := range []string{"", "/preview"} {
		batches.POST(path, narrationRoute(svc, func(c *gin.Context, u string) (any, error) {
			var req service.NarrationBatchRequest
			if err := narrationBind(c, &req); err != nil {
				return nil, err
			}
			return svc.PlanNarrationBatch(u, c.Param("projectId"), req, path != "")
		}))
	}
	batches.POST("/:batchId/:action", narrationRoute(svc, func(c *gin.Context, u string) (any, error) {
		var req service.NarrationBatchControl
		if err := narrationBind(c, &req); err != nil {
			return nil, err
		}
		return svc.ControlNarrationImages(c.Request.Context(), u, c.Param("projectId"), c.Param("batchId"), c.Param("action"), req)
	}))
	r.POST("/projects/:projectId/assets/:assetId/cancel-generation", narrationRoute(svc, func(c *gin.Context, u string) (any, error) {
		var req struct {
			TaskID string `json:"taskId"`
		}
		if err := narrationBind(c, &req); err != nil {
			return nil, err
		}
		return svc.CancelNarrationImage(c.Request.Context(), u, c.Param("projectId"), c.Param("assetId"), req.TaskID)
	}))
	r.POST("/projects/:projectId/assets/generate", narrationRoute(svc, func(c *gin.Context, u string) (any, error) {
		var req service.NarrationAssetBatch
		if err := narrationBind(c, &req); err != nil {
			return nil, err
		}
		return svc.GenerateNarrationAssets(u, c.Param("projectId"), req)
	}))
	r.POST("/projects/:projectId/assets/status", narrationRoute(svc, func(c *gin.Context, u string) (any, error) {
		var req struct {
			IDs []string `json:"ids" binding:"required,min=1"`
		}
		if err := narrationBind(c, &req); err != nil {
			return nil, err
		}
		return svc.NarrationSelectedAssetStates(u, c.Param("projectId"), req.IDs)
	}))
	r.GET("/projects/:projectId/assets", narrationRoute(svc, func(c *gin.Context, u string) (any, error) { return svc.NarrationAssets(u, c.Param("projectId")) }))
	r.POST("/projects/:projectId/assets/image-prompt", narrationRoute(svc, func(c *gin.Context, u string) (any, error) {
		var req service.NarrationAssetRequest
		if err := narrationBind(c, &req); err != nil {
			return nil, err
		}
		return svc.PreviewNarrationAssetImagePrompt(u, c.Param("projectId"), req)
	}))
	r.POST("/projects/:projectId/assets", narrationRoute(svc, func(c *gin.Context, u string) (any, error) {
		var req service.NarrationAssetRequest
		if err := narrationBind(c, &req); err != nil {
			return nil, err
		}
		detail, err := svc.MutateNarrationAsset(u, c.Param("projectId"), req)
		if err == nil && req.EpisodeID == "" {
			return svc.NarrationAssets(u, c.Param("projectId"))
		}
		return detail, err
	}))
	r.GET("/projects", narrationRoute(svc, func(c *gin.Context, u string) (any, error) { return svc.NarrationProjects(u) }))
	r.POST("/projects", narrationRoute(svc, func(c *gin.Context, u string) (any, error) {
		var req service.NarrationProjectRequest
		if err := narrationBind(c, &req); err != nil {
			return nil, err
		}
		return svc.SaveNarrationProject(u, "", req)
	}))
	r.GET("/projects/:projectId", narrationRoute(svc, func(c *gin.Context, u string) (any, error) { return svc.NarrationProject(u, c.Param("projectId")) }))
	r.GET("/projects/:projectId/queue", narrationRoute(svc, func(c *gin.Context, u string) (any, error) {
		return svc.NarrationQueuePage(u, c.Param("projectId"), c.Query("scope") == "history", c.Query("before"))
	}))
	r.GET("/projects/:projectId/workbench", narrationRoute(svc, func(c *gin.Context, u string) (any, error) { return svc.NarrationWorkbench(u, c.Param("projectId")) }))
	r.PATCH("/projects/:projectId/settings", narrationRoute(svc, func(c *gin.Context, u string) (any, error) {
		var req service.NarrationSettingsRequest
		if err := narrationBind(c, &req); err != nil {
			return nil, err
		}
		return svc.SaveNarrationSettings(u, c.Param("projectId"), req)
	}))
	r.POST("/projects/:projectId/retry-failed", narrationRoute(svc, func(c *gin.Context, u string) (any, error) {
		var req service.NarrationRunRequest
		if err := narrationBind(c, &req); err != nil {
			return nil, err
		}
		return svc.RetryFailedNarration(u, c.Param("projectId"), req)
	}))
	r.PATCH("/projects/:projectId", narrationRoute(svc, func(c *gin.Context, u string) (any, error) {
		var req service.NarrationProjectRequest
		if err := narrationBind(c, &req); err != nil {
			return nil, err
		}
		return svc.SaveNarrationProject(u, c.Param("projectId"), req)
	}))
	r.DELETE("/projects/:projectId", narrationRoute(svc, func(c *gin.Context, u string) (any, error) {
		return nil, svc.DeleteNarrationProject(u, c.Param("projectId"))
	}))
	r.POST("/projects/:projectId/episodes", narrationRoute(svc, func(c *gin.Context, u string) (any, error) {
		var req service.NarrationSRTRequest
		if err := narrationBind(c, &req); err != nil {
			return nil, err
		}
		return svc.CreateNarrationEpisode(u, c.Param("projectId"), req)
	}))
	r.GET("/episodes/:episodeId", narrationRoute(svc, func(c *gin.Context, u string) (any, error) { return svc.NarrationEpisode(u, c.Param("episodeId")) }))

	r.POST("/episodes/:episodeId/final", narrationRoute(svc, func(c *gin.Context, u string) (any, error) {
		var req service.NarrationFinalRequest
		if err := narrationBind(c, &req); err != nil {
			return nil, err
		}
		return svc.SaveNarrationFinal(u, c.Param("episodeId"), req)
	}))
	r.PATCH("/episodes/:episodeId", narrationRoute(svc, func(c *gin.Context, u string) (any, error) {
		var req service.NarrationPatch
		if err := narrationBind(c, &req); err != nil {
			return nil, err
		}
		return svc.PatchNarrationEpisode(u, c.Param("episodeId"), req)
	}))
	r.DELETE("/episodes/:episodeId", narrationRoute(svc, func(c *gin.Context, u string) (any, error) {
		return nil, svc.DeleteNarrationEpisode(u, c.Param("episodeId"))
	}))
	r.POST("/episodes/:episodeId/srt", narrationRoute(svc, func(c *gin.Context, u string) (any, error) {
		var req service.NarrationSRTRequest
		if err := narrationBind(c, &req); err != nil {
			return nil, err
		}
		return svc.ReplaceNarrationSRT(u, c.Param("episodeId"), req)
	}))
	r.GET("/episodes/:episodeId/srt", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		name, srt, err := svc.NarrationSRT(user.ID, c.Param("episodeId"))
		if err != nil {
			failService(c, err)
			return
		}
		c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
		c.Header("Cache-Control", "private, no-store")
		c.Header("X-Content-Type-Options", "nosniff")
		c.Data(200, "application/x-subrip; charset=utf-8", []byte(srt))
	})
	r.POST("/episodes/:episodeId/video-batches", narrationRoute(svc, func(c *gin.Context, u string) (any, error) {
		var req service.NarrationVideoBatchRequest
		if err := narrationBind(c, &req); err != nil {
			return nil, err
		}
		return svc.QueueNarrationVideos(u, c.Param("episodeId"), req)
	}))
	r.POST("/episodes/:episodeId/video-batches/:batchId/cancel", narrationRoute(svc, func(c *gin.Context, u string) (any, error) {
		var req struct {
			JobID string `json:"jobId"`
			All   bool   `json:"all"`
		}
		if err := narrationBind(c, &req); err != nil {
			return nil, err
		}
		return svc.CancelNarrationVideos(u, c.Param("episodeId"), c.Param("batchId"), req.JobID, req.All)
	}))
	exports := r.Group("/episodes/:episodeId/prompt-exports", func(c *gin.Context) { c.Header("Cache-Control", "private, no-store") })
	exports.POST("", narrationRoute(svc, func(c *gin.Context, u string) (any, error) {
		var req service.NarrationExportRequest
		if err := narrationBind(c, &req); err != nil {
			return nil, err
		}
		return svc.ExportNarrationPrompt(u, c.Param("episodeId"), req)
	}))
	exports.GET("", narrationRoute(svc, func(c *gin.Context, u string) (any, error) {
		return svc.NarrationPromptExports(u, c.Param("episodeId"), c.Query("kind"))
	}))
	exports.GET("/:exportId", narrationRoute(svc, func(c *gin.Context, u string) (any, error) {
		return svc.NarrationPromptExport(u, c.Param("episodeId"), c.Param("exportId"))
	}))
	importResult := func(apply bool) gin.HandlerFunc {
		return narrationRoute(svc, func(c *gin.Context, u string) (any, error) {
			var req service.NarrationImportRequest
			if err := narrationBind(c, &req); err != nil {
				return nil, err
			}
			return svc.ImportNarrationResult(u, c.Param("episodeId"), c.Param("exportId"), req, apply)
		})
	}
	exports.POST("/:exportId/preview", importResult(false))
	exports.POST("/:exportId/apply", importResult(true))
	r.POST("/episodes/:episodeId/tasks", narrationRoute(svc, func(c *gin.Context, u string) (any, error) {
		var req service.NarrationGenerationRequest
		if err := narrationBind(c, &req); err != nil {
			return nil, err
		}
		return svc.CreateNarrationTask(u, c.Param("episodeId"), req)
	}))
	r.POST("/episodes/:episodeId/tasks/:taskId/apply", narrationRoute(svc, func(c *gin.Context, u string) (any, error) {
		var req struct {
			Revision int64 `json:"revision"`
		}
		if err := narrationBind(c, &req); err != nil {
			return nil, err
		}
		return svc.ApplyNarrationTask(u, c.Param("episodeId"), c.Param("taskId"), req.Revision)
	}))
	registerNarrationExportRoutes(r, svc)
	registerNarrationCanvasRoutes(r, svc)
}
