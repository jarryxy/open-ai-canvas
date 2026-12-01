package command

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"yingce/cli/internal/client"
)

func (a *App) dramaCommand() (any, error) {
	verb := a.args.word(1)
	if verb == "diff" || verb == "pull" || verb == "push" {
		return a.syncCommand(verb)
	}
	if verb == "list" {
		return a.client.Do(a.ctx, "GET", "/api/external/dramas", nil, true)
	}
	if verb == "init" {
		input, err := a.body()
		if err != nil {
			return nil, err
		}
		input["start"] = false
		return a.write("POST", "/api/external/dramas", map[string]any{"input": input})
	}
	id := a.args.flag("drama")
	if id == "" {
		id = a.binding.DramaID
	}
	if id == "" && verb == "status" {
		id = a.args.word(2)
	}
	if id == "" {
		return nil, client.Invalid("需要 --drama 或 workspace bind --drama")
	}
	path := "/api/external/dramas/" + escape(id)
	if verb == "status" {
		return a.client.Do(a.ctx, "GET", path, nil, true)
	}
	if verb == "pause" {
		return a.write("POST", path+"/pause", map[string]any{})
	}
	if verb == "export" {
		format := a.args.flag("format")
		if format == "" {
			format = "assets"
		}
		if format != "assets" && format != "jianying" {
			return nil, client.Invalid("format 仅支持 assets|jianying")
		}
		query := "?format=" + format
		if a.args.flag("episode") != "" {
			query += "&episodeId=" + escape(a.args.flag("episode"))
		}
		return a.exportArchive(path+"/export"+query, a.args.flag("output"))
	}
	if verb != "episode" && verb != "cast" && verb != "shot" && verb != "chapter" {
		return nil, client.Invalid("使用 drama init|list|status|episode|cast|shot|chapter|pause|export|diff|pull|push")
	}
	action := a.args.word(2)
	if action == "list" || action == "show" {
		q := "?kind=" + verb
		if a.args.flag("episode") != "" {
			q += "&episodeId=" + escape(a.args.flag("episode"))
		}
		raw, err := a.client.Do(a.ctx, "GET", path+"/objects"+q, nil, true)
		if err != nil || action == "list" {
			return raw, err
		}
		objectID := a.args.word(3)
		if objectID == "" {
			return nil, client.Invalid("show 需要对象 ID")
		}
		var page struct {
			Items []json.RawMessage `json:"items"`
		}
		if err = json.Unmarshal(raw, &page); err != nil {
			return nil, err
		}
		for _, item := range page.Items {
			var obj struct {
				ID string `json:"id"`
			}
			if json.Unmarshal(item, &obj) == nil && obj.ID == objectID {
				return item, nil
			}
		}
		return nil, &client.Error{Status: 404, Reason: "not_found", Message: "当前范围未找到该对象"}
	}
	if action != "update" && !(verb == "cast" && action == "create") {
		return nil, client.Invalid("当前合同支持 list/show、cast create/update 与 episode/chapter update")
	}
	if verb == "shot" {
		return nil, client.Invalid("当前 shot 仅支持读取")
	}
	input, err := a.body()
	if err != nil {
		return nil, err
	}
	body := map[string]any{"kind": verb + "." + action, "input": input}
	if action == "update" {
		if a.args.word(3) == "" || a.args.flag("expected-hash") == "" {
			return nil, client.Invalid("更新需要对象 ID 与 --expected-hash")
		}
		body["id"] = a.args.word(3)
		body["expectedHash"] = a.args.flag("expected-hash")
	}
	return a.write("POST", path+"/commands", body)
}
func (a *App) exportArchive(route, path string) (any, error) {
	if path == "" {
		return nil, client.Invalid("导出需要 --output ZIP文件")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		return nil, client.Invalid("导出目标已存在或不可访问")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(a.ctx, "GET", a.server+route, nil)
	if err != nil {
		return nil, err
	}
	token, err := a.token(a.ctx)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := a.client.HTTP.Do(req)
	if err != nil {
		return nil, errors.New("导出请求失败")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, &client.Error{Status: resp.StatusCode, Reason: "export_failed", Message: "服务器拒绝导出"}
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".yingce-export-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(f.Name())
	n, copyErr := io.Copy(f, resp.Body)
	closeErr := f.Close()
	if copyErr != nil {
		return nil, copyErr
	}
	if closeErr != nil {
		return nil, closeErr
	}
	if n < 4 {
		return nil, errors.New("导出文件为空")
	}
	header := make([]byte, 4)
	check, err := os.Open(f.Name())
	if err != nil {
		return nil, err
	}
	_, err = check.Read(header)
	check.Close()
	if err != nil || string(header[:2]) != "PK" {
		return nil, errors.New("导出响应不是 ZIP")
	}
	hash, err := fileHash(f.Name())
	if err != nil {
		return nil, err
	}
	if _, err = os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		return nil, client.Invalid("导出时目标被创建，拒绝覆盖")
	}
	if err = publishDownload(f.Name(), path); err != nil {
		return nil, err
	}
	return map[string]any{"path": path, "size": n, "sha256": hash}, nil
}
