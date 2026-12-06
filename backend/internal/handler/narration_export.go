package handler

import (
	"log/slog"
	"mime"
	"net/http"

	"github.com/gin-gonic/gin"
	"yingce/backend/internal/service"
)

func registerNarrationExportRoutes(r *gin.RouterGroup, svc *service.Service) {
	r.POST("/projects/:projectId/asset-package", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
		if err = c.Request.ParseForm(); err != nil {
			failService(c, service.BadAuthRequest("资产包请求格式错误或超出限制"))
			return
		}
		archive, err := svc.PrepareNarrationAssetPackage(user.ID, c.Param("projectId"), service.NarrationAssetPackageRequest{EpisodeIDs: c.PostFormArray("episodeId"), Media: c.PostForm("media") == "1", Prompts: c.PostForm("prompts") == "1"})
		if err != nil {
			failService(c, err)
			return
		}
		c.Header("Content-Type", "application/zip")
		c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": archive.FileName}))
		c.Header("Cache-Control", "private, no-store")
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Accel-Buffering", "no")
		c.Status(http.StatusOK)
		c.Writer.Flush()
		if err = svc.WriteNarrationArchive(c.Request.Context(), user.ID, archive, c.Writer); err != nil {
			slog.Warn("narration archive download interrupted", "error", err)
		}
	})
}
