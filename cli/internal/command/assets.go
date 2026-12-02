package command

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"yingce/cli/internal/client"
	"yingce/cli/internal/state"
)

type uploadView struct {
	UploadID   string `json:"uploadId"`
	ChunkSize  int64  `json:"chunkSize"`
	ChunkCount int    `json:"chunkCount"`
	Confirmed  []int  `json:"confirmedChunks"`
	ResourceID string `json:"resourceId"`
	SHA256     string `json:"sha256"`
}
type uploadResume struct {
	Position    *uploadPosition `json:"position,omitempty"`
	OperationID string          `json:"operationId"`
	Server      string          `json:"server"`
	Subject     string          `json:"subject"`
	SHA256      string          `json:"sha256"`
	Size        int64           `json:"size"`
	FileName    string          `json:"fileName"`
	CanvasID    string          `json:"canvasId"`
	Key         string          `json:"key"`
	Title       string          `json:"title"`
	Kind        string          `json:"kind"`
	UploadID    string          `json:"uploadId"`
	ResourceID  string          `json:"resourceId"`
}
type uploadPosition struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

func parseUploadPosition(x, y string) (*uploadPosition, error) {
	if x == "" && y == "" {
		return nil, nil
	}
	if x == "" || y == "" {
		return nil, client.Invalid("--x 与 --y 必须同时提供")
	}
	px, ex := strconv.ParseFloat(x, 64)
	py, ey := strconv.ParseFloat(y, 64)
	if ex != nil || ey != nil || math.IsNaN(px) || math.IsNaN(py) || math.IsInf(px, 0) || math.IsInf(py, 0) || math.Abs(px) > 1e6 || math.Abs(py) > 1e6 {
		return nil, client.Invalid("坐标必须是画布范围内的有限数值")
	}
	return &uploadPosition{X: px, Y: py}, nil
}

type resource struct {
	ID       string `json:"id"`
	Size     int64  `json:"size"`
	SHA256   string `json:"sha256"`
	ETag     string `json:"etag"`
	MimeType string `json:"mimeType"`
	FileName string `json:"fileName"`
}

func (a *App) assetCommand() (any, error) {
	switch a.args.word(1) {
	case "list":
		q := a.query()
		if a.canvas != "" {
			if q == "" {
				q = "?"
			} else {
				q += "&"
			}
			q += "canvasId=" + escape(a.canvas)
		}
		return a.client.Do(a.ctx, "GET", "/api/external/resources"+q, nil, true)
	case "upload":
		return a.upload()
	case "download":
		id := a.args.word(2)
		if id == "" || a.args.flag("output") == "" {
			return nil, client.Invalid("asset download 需要 resource ID 与 --output 文件路径")
		}
		return a.download(id, a.args.flag("output"))
	}
	return nil, client.Invalid("使用 asset upload|list|download")
}

func (a *App) upload() (any, error) {
	position, err := parseUploadPosition(a.args.flag("x"), a.args.flag("y"))
	if err != nil {
		return nil, err
	}
	file := a.args.word(2)
	if file == "" {
		return nil, client.Invalid("asset upload 需要本地文件路径")
	}
	canvas, err := a.requireCanvas()
	if err != nil {
		return nil, err
	}
	key := a.args.flag("key")
	if key == "" {
		return nil, client.Invalid("asset upload 需要 --key")
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return nil, client.Invalid("上传文件必须是非空普通文件")
	}
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return nil, err
	}
	hash := hex.EncodeToString(h.Sum(nil))
	subject, err := a.subject()
	if err != nil {
		return nil, err
	}
	op := a.args.flag("operation-id")
	if op == "" {
		op = state.ID("op_")
	}
	if !state.ValidName(op) || len(op) > 100 {
		return nil, client.Invalid("上传 operation ID 最长 100 字符")
	}
	name := "upload-" + op + ".json"
	unlock, err := a.store.Lock(a.ctx, "upload-"+op)
	if err != nil {
		return nil, err
	}
	defer unlock()
	kind := a.args.flag("kind")
	if kind == "" {
		buf := make([]byte, 512)
		n, _ := f.ReadAt(buf, 0)
		mime := http.DetectContentType(buf[:n])
		kind = strings.Split(mime, "/")[0]
		if kind != "image" && kind != "video" && kind != "audio" {
			return nil, client.Invalid("无法识别媒体类型，请显式 --kind image|video|audio")
		}
	}
	title := a.args.flag("title")
	if title == "" {
		title = filepath.Base(file)
	}
	r := uploadResume{OperationID: op, Server: a.server, Subject: subject, SHA256: hash, Size: info.Size(), FileName: filepath.Base(file), CanvasID: canvas, Key: key, Title: title, Kind: kind}
	r.Position = position
	var old uploadResume
	if e := a.store.Read(name, &old); e == nil {
		if (old.Position == nil) != (r.Position == nil) || (old.Position != nil && r.Position != nil && *old.Position != *r.Position) {
			return nil, &client.Error{Status: 409, Reason: "operation_conflict", Message: "不能为同一上传操作修改坐标", OperationID: op}
		}
		if old.Server != r.Server || old.Subject != r.Subject || old.SHA256 != r.SHA256 || old.Size != r.Size || old.CanvasID != r.CanvasID || old.Key != r.Key || old.Kind != r.Kind || old.Title != r.Title {
			return nil, &client.Error{Status: 409, Reason: "operation_conflict", Message: "不能将不同文件或目标用于同一上传操作", OperationID: op}
		}
		r = old
	} else if !errors.Is(e, os.ErrNotExist) {
		return nil, e
	} else if err = a.store.Write(name, r); err != nil {
		return nil, err
	}
	fmt.Fprintln(a.errout, "上传操作:", op, "；中断后使用相同文件、key 和 --operation-id 继续")
	previousOp := a.args.flag("operation-id")
	defer func() { a.args.Flags["operation-id"] = previousOp }()
	if r.ResourceID == "" {
		var view uploadView
		if r.UploadID == "" {
			a.args.Flags["operation-id"] = op + "_start"
			raw, e := a.write("POST", "/api/external/uploads", map[string]any{"fileName": r.FileName, "kind": r.Kind, "size": r.Size, "sha256": r.SHA256, "canvasId": r.CanvasID})
			if e != nil {
				return nil, e
			}
			if err = json.Unmarshal(raw, &view); err != nil {
				return nil, err
			}
			r.UploadID = view.UploadID
			if r.UploadID == "" {
				return nil, errors.New("上传响应缺少 uploadId")
			}
			if err = a.store.Write(name, r); err != nil {
				return nil, err
			}
		}
		raw, e := a.client.Do(a.ctx, "GET", "/api/external/uploads/"+escape(r.UploadID), nil, true)
		if e != nil {
			return nil, e
		}
		if err = json.Unmarshal(raw, &view); err != nil {
			return nil, err
		}
		if view.SHA256 != r.SHA256 {
			return nil, errors.New("服务器上传会话文件摘要不匹配")
		}
		if view.ChunkSize < 1 || view.ChunkSize > 32<<20 || view.ChunkCount != int((r.Size+view.ChunkSize-1)/view.ChunkSize) {
			return nil, errors.New("服务器上传分片规格无效")
		}
		if view.ResourceID != "" {
			r.ResourceID = view.ResourceID
		} else {
			confirmed := map[int]bool{}
			for _, i := range view.Confirmed {
				confirmed[i] = true
			}
			for i := 0; i < view.ChunkCount; i++ {
				if confirmed[i] {
					continue
				}
				length := view.ChunkSize
				if remain := r.Size - int64(i)*view.ChunkSize; remain < length {
					length = remain
				}
				data := make([]byte, length)
				if _, err = f.ReadAt(data, int64(i)*view.ChunkSize); err != nil {
					return nil, err
				}
				_, err = a.client.Raw(a.ctx, "PUT", "/api/external/uploads/"+escape(r.UploadID)+"/chunks/"+strconv.Itoa(i), bytes.NewReader(data), "application/octet-stream", map[string]string{"X-Content-SHA256": state.Hash(data)}, true)
				if err != nil {
					return nil, err
				}
				fmt.Fprintf(a.errout, "上传分片 %d/%d\n", i+1, view.ChunkCount)
			}
			a.args.Flags["operation-id"] = op + "_complete"
			raw, e = a.write("POST", "/api/external/uploads/"+escape(r.UploadID)+"/complete", map[string]any{})
			if e != nil {
				return nil, e
			}
			var res resource
			if err = json.Unmarshal(raw, &res); err != nil {
				return nil, err
			}
			if res.ID == "" {
				return nil, errors.New("上传完成响应缺少 resource ID")
			}
			r.ResourceID = res.ID
		}
		if err = a.store.Write(name, r); err != nil {
			return nil, err
		}
	}
	a.args.Flags["operation-id"] = op + "_import"
	body := map[string]any{"resourceId": r.ResourceID, "key": r.Key, "title": r.Title}
	if r.Position != nil {
		body["position"] = r.Position
	}
	receipt, err := a.write("POST", "/api/external/canvases/"+escape(canvas)+"/imports", body)
	if err != nil {
		return nil, err
	}
	return map[string]any{"operationId": op, "resourceId": r.ResourceID, "sha256": r.SHA256, "import": receipt}, nil
}

type downloadMeta struct {
	Server, ResourceID, SHA256, ETag string
	Size                             int64
}

func (a *App) download(id, path string) (any, error) {
	route := "/api/external/resources/" + escape(id)
	query := ""
	if a.canvas != "" {
		query = "?canvasId=" + escape(a.canvas)
	}
	raw, err := a.client.Do(a.ctx, "GET", route+query, nil, true)
	if err != nil {
		return nil, err
	}
	var res resource
	if err = json.Unmarshal(raw, &res); err != nil {
		return nil, err
	}
	if res.Size <= 0 {
		return nil, errors.New("资源大小无效，拒绝标记下载成功")
	}
	expected := strings.Trim(res.SHA256, "\"")
	if expected == "" && len(strings.Trim(res.ETag, "\"")) == 64 {
		expected = strings.Trim(res.ETag, "\"")
	}
	if info, e := os.Stat(path); e == nil {
		if info.IsDir() {
			return nil, client.Invalid("output 必须是文件路径")
		}
		if expected != "" {
			sum, e := fileHash(path)
			if e == nil && sum == expected {
				return map[string]any{"path": path, "resourceId": id, "sha256": sum, "alreadyPresent": true}, nil
			}
		}
		return nil, client.Invalid("目标文件已存在且未确认内容一致，不覆盖")
	} else if !errors.Is(e, os.ErrNotExist) {
		return nil, e
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	part := path + ".part"
	metaPath := part + ".json"
	meta := downloadMeta{Server: a.server, ResourceID: id, SHA256: expected, ETag: res.ETag, Size: res.Size}
	offset := int64(0)
	if info, e := os.Stat(part); e == nil {
		b, e := os.ReadFile(metaPath)
		var prior downloadMeta
		if e != nil || json.Unmarshal(b, &prior) != nil || prior != meta {
			return nil, client.Invalid("已有下载片段属于不同资源或版本，请另选 output")
		}
		offset = info.Size()
		if offset > res.Size {
			return nil, errors.New("下载片段超出资源长度")
		}
	}
	if err = state.WriteJSON(metaPath, meta, 0600); err != nil {
		return nil, err
	}
	if offset < res.Size {
		req, e := http.NewRequestWithContext(a.ctx, "GET", a.server+route+"/file"+query, nil)
		if e != nil {
			return nil, e
		}
		token, e := a.token(a.ctx)
		if e != nil {
			return nil, e
		}
		req.Header.Set("Authorization", "Bearer "+token)
		if offset > 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
			if res.ETag != "" {
				req.Header.Set("If-Range", res.ETag)
			}
		}
		resp, e := a.client.HTTP.Do(req)
		if e != nil {
			return nil, errors.New("下载中断，保留片段可重试")
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
			return nil, &client.Error{Status: resp.StatusCode, Reason: "download_failed", Message: "资源下载被拒绝"}
		}
		flags := os.O_WRONLY | os.O_CREATE
		if resp.StatusCode == http.StatusOK {
			flags |= os.O_TRUNC
			offset = 0
		} else {
			if !strings.HasPrefix(resp.Header.Get("Content-Range"), fmt.Sprintf("bytes %d-", offset)) {
				return nil, errors.New("Range 响应位置不匹配")
			}
			flags |= os.O_APPEND
		}
		if res.ETag != "" && resp.Header.Get("ETag") != "" && resp.Header.Get("ETag") != res.ETag {
			return nil, errors.New("下载资源 ETag 发生变化")
		}
		f, e := os.OpenFile(part, flags, 0600)
		if e != nil {
			return nil, e
		}
		n, e := io.Copy(f, io.LimitReader(resp.Body, res.Size-offset+1))
		syncErr := f.Sync()
		closeErr := f.Close()
		if e != nil {
			return nil, e
		}
		if syncErr != nil {
			return nil, syncErr
		}
		if closeErr != nil {
			return nil, closeErr
		}
		if n+offset != res.Size {
			return nil, errors.New("下载长度校验失败，片段未标记完成")
		}
	}
	sum, err := fileHash(part)
	if err != nil {
		return nil, err
	}
	if expected != "" && sum != expected {
		return nil, errors.New("下载 SHA-256 校验失败")
	}
	if _, err = os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		return nil, errors.New("目标文件在下载时被创建，拒绝覆盖")
	}
	if err = publishDownload(part, path); err != nil {
		return nil, err
	}
	_ = os.Remove(metaPath)
	return map[string]any{"path": path, "resourceId": id, "sha256": sum, "verifiedServerHash": expected != "", "size": res.Size}, nil
}

// Linking within one directory publishes the complete file without a rename's overwrite race.
func publishDownload(part, path string) error {
	if err := os.Link(part, path); err != nil {
		return err
	}
	return os.Remove(part)
}
func fileHash(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
func (a *App) downloadTaskResources(ids []string, dir string) ([]any, error) {
	if len(ids) == 0 {
		return nil, errors.New("成功任务未返回可下载资源，未将下载标为完成")
	}
	result := []any{}
	for _, id := range ids {
		if !state.ValidName(id) {
			return nil, errors.New("资源 ID 不适合作为本地文件名")
		}
		data, err := a.download(id, filepath.Join(dir, id))
		if err != nil {
			return nil, err
		}
		result = append(result, data)
	}
	return result, nil
}
