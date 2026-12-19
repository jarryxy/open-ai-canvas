package handler

import (
	"encoding/json"
	"log/slog"
	"mime"
	"net/http"

	"github.com/gin-gonic/gin"
	"yingce/backend/internal/service"
)

func registerNarrationExportRoutes(r *gin.RouterGroup, svc *service.Service) {
	r.POST("/episodes/:episodeId/jianying-draft/preview", narrationRoute(svc, func(c *gin.Context, user string) (any, error) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 512<<10)
		var req service.NarrationJianyingDraftRequest
		if err := narrationBind(c, &req); err != nil {
			return nil, err
		}
		c.Header("Cache-Control", "private, no-store")
		return svc.PreviewNarrationJianyingDraft(user, c.Param("episodeId"), req)
	}))
	r.POST("/episodes/:episodeId/jianying-draft", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 512<<10)
		if err = c.Request.ParseForm(); err != nil {
			failService(c, service.BadAuthRequest("导出请求格式错误或超出限制"))
			return
		}
		req := service.NarrationJianyingDraftRequest{
			Mode: c.PostForm("mode"), DraftRoot: c.PostForm("draftRoot"), Captions: c.PostForm("captions") == "1",
			Revision: c.PostForm("revision"), AllowIncomplete: c.PostForm("allowIncomplete") == "1", AllowStale: c.PostForm("allowStale") == "1",
		}
		if raw := c.PostForm("sourceVolumes"); raw != "" && json.Unmarshal([]byte(raw), &req.SourceVolumes) != nil {
			failService(c, service.BadAuthRequest("原声音量格式无效"))
			return
		}
		archive, err := svc.PrepareNarrationJianyingDraft(user.ID, c.Param("episodeId"), req)
		if err != nil {
			failService(c, err)
			return
		}
		streamNarrationArchive(c, svc, user.ID, archive)
	})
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
		streamNarrationArchive(c, svc, user.ID, archive)
	})
}

func streamNarrationArchive(c *gin.Context, svc *service.Service, user string, archive *service.NarrationArchive) {
	c.Header("Content-Type", "application/zip")
	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": archive.FileName}))
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)
	c.Writer.Flush()
	if err := svc.WriteNarrationArchive(c.Request.Context(), user, archive, c.Writer); err != nil {
		slog.Warn("narration archive download interrupted", "error", err)
		panic(http.ErrAbortHandler)
	}
}
