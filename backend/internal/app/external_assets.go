package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
	"yingce/backend/internal/authoring"
	"yingce/backend/internal/kernel"
	"yingce/backend/internal/model"
)

const externalChunkSize int64 = 8 << 20

type ExternalUploadRequest struct {
	OperationID string `json:"operationId"`
	CanvasID    string `json:"canvasId,omitempty"`
	FileName    string `json:"fileName"`
	Kind        string `json:"kind"`
	Size        int64  `json:"size"`
	SHA256      string `json:"sha256"`
}
type ExternalUploadView struct {
	UploadID        string    `json:"uploadId"`
	ChunkSize       int64     `json:"chunkSize"`
	ChunkCount      int       `json:"chunkCount"`
	ConfirmedChunks []int     `json:"confirmedChunks"`
	ResourceID      string    `json:"resourceId,omitempty"`
	SHA256          string    `json:"sha256"`
	ExpiresAt       time.Time `json:"expiresAt"`
}
type ExternalResource struct {
	ID         string               `json:"id"`
	Kind       string               `json:"kind"`
	Status     model.ResourceStatus `json:"status"`
	MimeType   string               `json:"mimeType"`
	Size       int64                `json:"size"`
	Width      int                  `json:"width"`
	Height     int                  `json:"height"`
	DurationMs int64                `json:"durationMs"`
	ETag       string               `json:"etag,omitempty"`
}

func externalResource(r *model.Resource) ExternalResource {
	return ExternalResource{r.ID, r.Kind, r.Status, r.MimeType, r.Size, r.Width, r.Height, r.DurationMs, r.ETag}
}
func validSHA256(value string) bool {
	b, e := hex.DecodeString(value)
	return e == nil && len(b) == 32 && value == strings.ToLower(value)
}
func (s *Service) externalUploadView(ctx context.Context, row *model.ExternalUploadSession) (ExternalUploadView, error) {
	out := ExternalUploadView{UploadID: row.ID, ChunkSize: row.ChunkSize, ChunkCount: row.ChunkCount, ConfirmedChunks: []int{}, ResourceID: row.ResourceID, SHA256: row.SHA256, ExpiresAt: row.ExpiresAt}
	chunks, err := s.repo.WithContext(ctx).ExternalUploadChunks(row.ID)
	if err != nil {
		return out, err
	}
	for _, c := range chunks {
		if row.ResourceID != "" {
			out.ConfirmedChunks = append(out.ConfirmedChunks, c.Index)
			continue
		}
		info, err := os.Stat(s.externalChunkPath(row.ID, c.Index, c.SHA256))
		if err == nil && info.Size() == c.Size {
			out.ConfirmedChunks = append(out.ConfirmedChunks, c.Index)
		}
	}
	return out, nil
}
func (s *Service) ExternalCreateUpload(ctx context.Context, p *ExternalPrincipal, req ExternalUploadRequest) (ExternalUploadView, error) {
	if err := s.ExternalAuthorize(ctx, p, "resource.write", req.CanvasID); err != nil {
		return ExternalUploadView{}, err
	}
	if req.CanvasID != "" {
		if _, err := s.UserCanvasProjectMetadata(p.UserID, req.CanvasID); err != nil {
			return ExternalUploadView{}, externalNotFound(err)
		}
	}
	if err := authoring.ValidateOperationID(req.OperationID); err != nil {
		return ExternalUploadView{}, err
	}
	if err := s.cleanupExternalUploadSpool(ctx, p.UserID); err != nil {
		return ExternalUploadView{}, err
	}
	if req.FileName == "" || len(req.FileName) > 255 || req.Size <= 0 || !validSHA256(req.SHA256) {
		return ExternalUploadView{}, kernel.BadAuthRequest("文件名称、大小或 SHA-256 无效")
	}
	existing, err := s.repo.WithContext(ctx).ExternalUploadByOperation(p.UserID, req.OperationID)
	if err == nil {
		if existing.RequestHash != authoring.Hash(req) {
			return ExternalUploadView{}, authoring.Conflict("operation_conflict", "同一上传操作内容不一致")
		}
		return s.externalUploadView(ctx, existing)
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return ExternalUploadView{}, err
	}
	now := time.Now().UTC()
	row := model.ExternalUploadSession{ID: kernel.NewID(), UserID: p.UserID, OperationID: req.OperationID, GrantID: p.GrantID, CanvasID: req.CanvasID, RequestHash: authoring.Hash(req), FileName: filepath.Base(req.FileName), Kind: req.Kind, Size: req.Size, SHA256: req.SHA256, ChunkSize: externalChunkSize, ChunkCount: int((req.Size + externalChunkSize - 1) / externalChunkSize), ExpiresAt: now.Add(90 * time.Minute), CreatedAt: now}
	// Existing upload reservations use local database timestamps on SQLite.
	if err := s.ReserveChunkUploadSession(p.UserID, row.ID, row.Size, row.ExpiresAt.Local(), 32); err != nil {
		return ExternalUploadView{}, err
	}
	if err := s.repo.WithContext(ctx).CreateExternalUpload(&row); err != nil {
		_ = s.ReleaseChunkUploadSession(p.UserID, row.ID)
		existing, readErr := s.repo.WithContext(ctx).ExternalUploadByOperation(p.UserID, req.OperationID)
		if readErr == nil && existing.RequestHash == row.RequestHash {
			return s.externalUploadView(ctx, existing)
		}
		return ExternalUploadView{}, err
	}
	return s.externalUploadView(ctx, &row)
}
func (s *Service) externalUpload(ctx context.Context, p *ExternalPrincipal, id string) (*model.ExternalUploadSession, error) {
	if err := s.ExternalAuthorizeScope(ctx, p, "resource.write"); err != nil {
		return nil, err
	}
	row, err := s.repo.WithContext(ctx).ExternalUpload(p.UserID, id)
	if err != nil {
		return nil, externalNotFound(err)
	}
	if err := s.ExternalAuthorize(ctx, p, "resource.write", row.CanvasID); err != nil {
		return nil, err
	}
	if row.ResourceID == "" && !row.ExpiresAt.After(time.Now().UTC()) {
		e := kernel.NewAppError(410, "上传会话已过期，请显式开始新上传")
		e.Reason = "upload_expired"
		return nil, e
	}
	return row, nil
}
func (s *Service) ExternalUploadStatus(ctx context.Context, p *ExternalPrincipal, id string) (ExternalUploadView, error) {
	r, e := s.externalUpload(ctx, p, id)
	if e != nil {
		return ExternalUploadView{}, e
	}
	return s.externalUploadView(ctx, r)
}
func (s *Service) externalUploadDir(id string) string {
	return filepath.Join(s.dataDir, "external-uploads", id)
}
func (s *Service) externalChunkPath(id string, index int, hash string) string {
	return filepath.Join(s.externalUploadDir(id), strconv.Itoa(index)+"-"+hash)
}
func (s *Service) ExternalUploadChunk(ctx context.Context, p *ExternalPrincipal, id string, index int, hash string, body io.Reader) (ExternalUploadView, error) {
	row, err := s.externalUpload(ctx, p, id)
	if err != nil {
		return ExternalUploadView{}, err
	}
	if row.ResourceID != "" {
		return s.externalUploadView(ctx, row)
	}
	if index < 0 || index >= row.ChunkCount || !validSHA256(hash) {
		return ExternalUploadView{}, kernel.BadAuthRequest("分片序号或 SHA-256 无效")
	}
	size := row.ChunkSize
	if index == row.ChunkCount-1 {
		size = row.Size - int64(index)*row.ChunkSize
	}
	dir := s.externalUploadDir(row.ID)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return ExternalUploadView{}, err
	}
	file, err := os.CreateTemp(dir, ".part-")
	if err != nil {
		return ExternalUploadView{}, err
	}
	tmp := file.Name()
	defer os.Remove(tmp)
	h := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(file, h), io.LimitReader(body, size+1))
	closeErr := file.Close()
	if copyErr != nil {
		return ExternalUploadView{}, copyErr
	}
	if closeErr != nil {
		return ExternalUploadView{}, closeErr
	}
	if written != size || hex.EncodeToString(h.Sum(nil)) != hash {
		return ExternalUploadView{}, kernel.BadAuthRequest("分片长度或 SHA-256 不匹配")
	}
	chunks, err := s.repo.WithContext(ctx).ExternalUploadChunks(id)
	if err != nil {
		return ExternalUploadView{}, err
	}
	for _, c := range chunks {
		if c.Index == index && c.SHA256 != hash {
			return ExternalUploadView{}, authoring.Conflict("upload_chunk_conflict", "同一分片的内容不一致")
		}
	}
	if err := os.Rename(tmp, s.externalChunkPath(id, index, hash)); err != nil {
		return ExternalUploadView{}, err
	}
	created, err := s.repo.WithContext(ctx).TryCreateExternalUploadChunk(&model.ExternalUploadChunk{UploadID: id, Index: index, SHA256: hash, Size: size})
	if err != nil {
		return ExternalUploadView{}, err
	}
	if !created {
		chunks, err = s.repo.WithContext(ctx).ExternalUploadChunks(id)
		if err != nil {
			return ExternalUploadView{}, err
		}
		for _, c := range chunks {
			if c.Index == index && c.SHA256 != hash {
				return ExternalUploadView{}, authoring.Conflict("upload_chunk_conflict", "同一分片的内容不一致")
			}
		}
	}
	return s.externalUploadView(ctx, row)
}
func (s *Service) ExternalCompleteUpload(ctx context.Context, p *ExternalPrincipal, id string) (ExternalResource, error) {
	row, err := s.externalUpload(ctx, p, id)
	if err != nil {
		return ExternalResource{}, err
	}
	if row.ResourceID != "" {
		r, err := s.Resource(p.UserID, row.ResourceID)
		if err != nil {
			return ExternalResource{}, err
		}
		return externalResource(r), nil
	}
	// A failed physical publication releases its reservation. Re-establish it before
	// retrying the same logical upload; a completed resource reuses its upload key.
	existing, err := s.resourceForUploadKey(p.UserID, normalizedResourceUploadKey([]string{"external-upload:" + row.ID}))
	if err != nil {
		return ExternalResource{}, err
	}
	if existing == nil {
		reserved, err := s.repo.WithContext(ctx).HasUploadReservation(p.UserID, row.ID)
		if err != nil {
			return ExternalResource{}, err
		}
		if !reserved {
			if err := s.ReserveChunkUploadSession(p.UserID, row.ID, row.Size, row.ExpiresAt.Local(), 32); err != nil {
				return ExternalResource{}, err
			}
		}
	}
	chunks, err := s.repo.WithContext(ctx).ExternalUploadChunks(id)
	if err != nil {
		return ExternalResource{}, err
	}
	if len(chunks) != row.ChunkCount {
		return ExternalResource{}, authoring.Conflict("upload_incomplete", "尚有分片未上传")
	}
	dir := s.externalUploadDir(id)
	merged, err := os.CreateTemp(dir, ".merge-")
	if err != nil {
		return ExternalResource{}, err
	}
	defer os.Remove(merged.Name())
	defer merged.Close()
	h := sha256.New()
	var total int64
	for i, c := range chunks {
		if c.Index != i {
			return ExternalResource{}, authoring.Conflict("upload_incomplete", "分片序号不完整")
		}
		file, err := os.Open(s.externalChunkPath(id, c.Index, c.SHA256))
		if err != nil {
			return ExternalResource{}, authoring.Conflict("upload_incomplete", "分片文件不可用，请查询并补传")
		}
		n, err := io.Copy(io.MultiWriter(merged, h), file)
		file.Close()
		if err != nil {
			return ExternalResource{}, err
		}
		total += n
	}
	if total != row.Size || hex.EncodeToString(h.Sum(nil)) != row.SHA256 {
		return ExternalResource{}, kernel.BadAuthRequest("完整文件长度或 SHA-256 不匹配")
	}
	if _, err := merged.Seek(0, io.SeekStart); err != nil {
		return ExternalResource{}, err
	}
	width, height, duration := 0, 0, int64(0)
	if config, _, err := image.DecodeConfig(merged); err == nil && config.Width > 0 && config.Height > 0 && config.Width <= mediaProbeMaxDimension && config.Height <= mediaProbeMaxDimension {
		width, height = config.Width, config.Height
	} else if mediaProbeAvailable() {
		if info, err := probeMediaFile(ctx, merged.Name()); err == nil {
			width, height, duration = info.Width, info.Height, info.DurationMs
		}
	}
	if _, err := merged.Seek(0, io.SeekStart); err != nil {
		return ExternalResource{}, err
	}
	r, err := s.UploadReservedResourceFile(p.UserID, row.ID, row.FileName, row.Size, row.Kind, width, height, duration, merged, "external-upload:"+row.ID)
	if err != nil {
		return ExternalResource{}, err
	}
	if err := s.repo.WithContext(ctx).CompleteExternalUpload(p.UserID, id, r.ID); err != nil {
		return ExternalResource{}, err
	}
	// The committed resource and hash survive; the spool is no longer a recovery dependency.
	if err := os.RemoveAll(s.externalUploadDir(row.ID)); err == nil {
		_ = s.repo.WithContext(ctx).MarkExternalUploadSpoolCleaned(p.UserID, row.ID)
	}
	return externalResource(r), nil
}

func (s *Service) cleanupExternalUploadSpool(ctx context.Context, userID string) error {
	ids, err := s.repo.WithContext(ctx).ExpiredExternalUploadIDs(userID, time.Now().UTC())
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := s.ReleaseChunkUploadSession(userID, id); err != nil {
			return err
		}
		if err := os.RemoveAll(s.externalUploadDir(id)); err != nil {
			return err
		}
		if err := s.repo.WithContext(ctx).MarkExternalUploadSpoolCleaned(userID, id); err != nil {
			return err
		}
	}
	return nil
}

type ExternalImportRequest struct {
	OperationID string              `json:"operationId"`
	ResourceID  string              `json:"resourceId"`
	Key         string              `json:"key"`
	Title       string              `json:"title"`
	Position    *authoring.Position `json:"position,omitempty"`
}

func (s *Service) ExternalImportResource(ctx context.Context, p *ExternalPrincipal, canvasID string, req ExternalImportRequest) (authoring.Receipt, error) {
	if err := s.externalAuthorizeResource(ctx, p, req.ResourceID, canvasID); err != nil {
		return authoring.Receipt{}, err
	}
	r, err := s.Resource(p.UserID, req.ResourceID)
	if err != nil {
		return authoring.Receipt{}, externalNotFound(err)
	}
	if r.Status != model.ResourceStatusReady {
		return authoring.Receipt{}, kernel.BadAuthRequest("资源尚未就绪")
	}
	if r.Kind != "image" && r.Kind != "video" && r.Kind != "audio" {
		return authoring.Receipt{}, kernel.BadAuthRequest("首版画布导入支持图片、视频和音频")
	}
	if req.Title == "" {
		req.Title = r.Kind + "素材"
	}
	return s.externalApplyCanvasCommands(ctx, p, canvasID, authoring.CommandsRequest{OperationID: req.OperationID, Commands: []authoring.Command{{Kind: "node.create", Key: req.Key, NodeType: r.Kind, Title: req.Title, Position: req.Position}}}, r.ID, r)
}
func (s *Service) externalAuthorizeResource(ctx context.Context, p *ExternalPrincipal, id, canvasID string) error {
	if err := s.ExternalAuthorize(ctx, p, "resource.read", canvasID); err != nil {
		return err
	}
	if p.ResourceSelector.Mode != "selected" {
		return nil
	}
	uploaded, err := s.repo.WithContext(ctx).ExternalUploadResourceInCanvas(p.UserID, canvasID, id)
	if err != nil {
		return err
	}
	if uploaded {
		return nil
	}
	doc, err := s.externalCanvasDocument(ctx, p, canvasID, "canvas.read")
	if err != nil {
		return err
	}
	for _, node := range authoring.Nodes(doc) {
		switch authoring.String(node["type"]) {
		case "image", "video", "audio":
		default:
			continue
		}
		m := authoring.Metadata(node)
		if authoring.String(m["resourceId"]) == id || authoring.String(m["storageKey"]) == "resource:"+id {
			return nil
		}
		contentURL, err := url.Parse(authoring.String(m["content"]))
		if err == nil && contentURL.Path == "/api/resources/"+id+"/file" {
			return nil
		}
	}
	return kernel.NotFound("资源未绑定授权画布")
}
func (s *Service) ExternalGetResource(ctx context.Context, p *ExternalPrincipal, id, canvasID string) (ExternalResource, error) {
	if err := s.externalAuthorizeResource(ctx, p, id, canvasID); err != nil {
		return ExternalResource{}, err
	}
	r, err := s.Resource(p.UserID, id)
	if err != nil {
		return ExternalResource{}, externalNotFound(err)
	}
	return externalResource(r), nil
}
func (s *Service) ExternalResourceDelivery(ctx context.Context, p *ExternalPrincipal, id, canvasID, rangeHeader string) (*ResourceDelivery, error) {
	if err := s.externalAuthorizeResource(ctx, p, id, canvasID); err != nil {
		return nil, err
	}
	return s.PrepareResourceDelivery(p.UserID, id, ResourceAccessOptions{}, rangeHeader)
}
func (s *Service) ExternalResources(ctx context.Context, p *ExternalPrincipal, limit int) ([]ExternalResource, error) {
	if err := s.ExternalAuthorize(ctx, p, "resource.read", ""); err != nil {
		return nil, err
	}
	rows, err := s.Resources(p.UserID, externalLimit(limit))
	if err != nil {
		return nil, err
	}
	out := make([]ExternalResource, 0, len(rows))
	for i := range rows {
		out = append(out, externalResource(&rows[i]))
	}
	return out, nil
}
