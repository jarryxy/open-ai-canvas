package command

import (
	"encoding/json"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"yingce/cli/internal/client"
	"yingce/cli/internal/state"
)

func writeBinding(path string, b state.Binding) error { return state.WriteJSON(path, b, 0600) }

func (a *App) canvasCommand() (any, error) {
	switch a.args.word(1) {
	case "list":
		return a.client.Do(a.ctx, "GET", "/api/external/canvases"+a.query(), nil, true)
	case "create":
		body, err := a.body()
		if err != nil {
			return nil, err
		}
		if a.args.flag("title") != "" {
			body["title"] = a.args.flag("title")
		}
		if a.args.flag("project") != "" {
			body["projectId"] = a.args.flag("project")
		}
		if body["title"] == nil {
			return nil, client.Invalid("创建画布需要 --title")
		}
		return a.write("POST", "/api/external/canvases", body)
	case "show", "use":
		id := a.args.word(2)
		if id == "" {
			id = a.canvas
		}
		if id == "" {
			return nil, client.Invalid("需要 canvas ID")
		}
		data, err := a.client.Do(a.ctx, "GET", "/api/external/canvases/"+escape(id), nil, true)
		if err != nil {
			return nil, err
		}
		if a.args.word(1) == "use" {
			a.profile.Server = a.server
			a.profile.CanvasID = id
			if err = a.store.SaveProfile(a.profileName, a.profile); err != nil {
				return nil, err
			}
			if a.bindingPath != "" {
				a.binding.CanvasID = id
				if err = writeBinding(a.bindingPath, a.binding); err != nil {
					return nil, err
				}
			}
		}
		return data, nil
	}
	return nil, client.Invalid("使用 canvas list|create|show|use")
}
func (a *App) nodeCommand() (any, error) {
	canvas, err := a.requireCanvas()
	if err != nil {
		return nil, err
	}
	base := "/api/external/canvases/" + escape(canvas)
	verb := a.args.word(1)
	switch verb {
	case "connections":
		return a.client.Do(a.ctx, "GET", base+"/connections"+a.query(), nil, true)
	case "list":
		q := a.query()
		if a.args.flag("key") != "" {
			if q == "" {
				q = "?"
			} else {
				q += "&"
			}
			q += "keys=" + escape(a.args.flag("key"))
		}
		return a.client.Do(a.ctx, "GET", base+"/nodes"+q, nil, true)
	case "show":
		id, err := a.id("node", 2)
		if err != nil {
			return nil, err
		}
		return a.client.Do(a.ctx, "GET", base+"/nodes/"+escape(id), nil, true)
	}
	body, err := a.body()
	if err != nil {
		return nil, err
	}
	if _, ok := body["commands"]; ok {
		return a.write("POST", base+"/commands", body)
	}
	switch verb {
	case "create", "update", "delete", "connect", "disconnect", "arrange":
		body["kind"] = "node." + verb
	default:
		return nil, client.Invalid("使用 node list|show|create|update|delete|connect|disconnect|arrange")
	}
	for flag, field := range map[string]string{"key": "key", "type": "nodeType", "title": "title", "node": "nodeId", "source": "sourceNodeId", "target": "targetNodeId", "connection": "connectionId", "expected-hash": "expectedHash"} {
		if v := a.args.flag(flag); v != "" {
			body[field] = v
		}
	}
	if a.args.word(2) != "" && body["nodeId"] == nil {
		body["nodeId"] = a.args.word(2)
	}
	if a.args.flag("prompt-file") != "" {
		if verb != "create" && verb != "update" {
			return nil, client.Invalid("prompt-file 仅用于 node create/update")
		}
		prompt, e := readPrompt(a.args.flag("prompt-file"))
		if e != nil {
			return nil, e
		}
		target := body
		if verb == "update" {
			var ok bool
			target, ok = body["patch"].(map[string]any)
			if !ok {
				return nil, client.Invalid("更新提示词需要 input-file 的 patch 和 expectedFields")
			}
		}
		if gs, ok := target["generationSpec"].(map[string]any); ok {
			gs["prompt"] = prompt
		} else if body["nodeType"] == "text" {
			target["content"] = prompt
		} else {
			return nil, client.Invalid("prompt-file 需要 input-file 中的 generationSpec 或 text 节点")
		}
	}
	if verb == "create" && (body["key"] == nil || body["nodeType"] == nil) {
		return nil, client.Invalid("node create 需要 key 与 nodeType")
	}
	if (verb == "update" || verb == "delete" || verb == "arrange") && body["key"] == nil && body["nodeId"] == nil {
		return nil, client.Invalid("需要 --node 或 --key")
	}
	if verb == "delete" && body["expectedHash"] == nil {
		return nil, client.Invalid("删除需 --expected-hash；先 node show 获取")
	}
	return a.write("POST", base+"/commands", map[string]any{"commands": []any{body}})
}

func readPrompt(spec string) (string, error) {
	path, section := spec, ""
	if i := strings.LastIndex(spec, "#"); i >= 0 {
		path, section = spec[:i], spec[i+1:]
		if section == "" {
			return "", client.Invalid("prompt-file section ID 不能为空")
		}
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if len(b) > 4<<20 || !utf8.Valid(b) {
		return "", client.Invalid("prompt-file 必须是最多 4 MiB 的 UTF-8 文本")
	}
	content := string(b)
	if section == "" {
		return content, nil
	}
	marker := "<!-- yingce:section " + section + " -->"
	if strings.Count(content, marker) != 1 {
		return "", client.Invalid("section ID 必须唯一且以 <!-- yingce:section ID --> 标记")
	}
	_, text, _ := strings.Cut(content, marker)
	if i := strings.Index(text, "<!-- yingce:section "); i >= 0 {
		text = text[:i]
	}
	return strings.TrimSpace(text), nil
}
func (a *App) modelCommand() (any, error) {
	switch a.args.word(1) {
	case "list":
		return a.client.Do(a.ctx, "GET", "/api/external/models"+a.query(), nil, true)
	case "describe":
		id := a.args.word(2)
		if id == "" {
			return nil, client.Invalid("需要模型 ID")
		}
		return a.client.Do(a.ctx, "GET", "/api/external/models/"+escape(id), nil, true)
	}
	return nil, client.Invalid("使用 model list|describe")
}
func (a *App) generationCommand() (any, error) {
	body, err := a.body()
	if err != nil {
		return nil, err
	}
	switch a.args.word(1) {
	case "quote":
		if body["canvasId"] == nil {
			canvas, e := a.requireCanvas()
			if e != nil {
				return nil, e
			}
			body["canvasId"] = canvas
		}
		for k, f := range map[string]string{"node": "nodeId", "key": "key"} {
			if a.args.flag(k) != "" {
				body[f] = a.args.flag(k)
			}
		}
		if body["nodeId"] == nil && body["key"] == nil {
			return nil, client.Invalid("报价需 --node 或 --key")
		}
		return a.write("POST", "/api/external/generation/quotes", body)
	case "submit":
		quote := a.args.flag("quote-id")
		if quote == "" {
			if q, ok := body["quoteId"].(string); ok {
				quote = q
			}
		}
		if quote == "" {
			return nil, client.Invalid("需要 --quote-id")
		}
		if a.args.flag("max-cost") == "" {
			return nil, client.Invalid("需要明确 --max-cost 积分授权")
		}
		cost, e := microcredits(a.args.flag("max-cost"))
		if e != nil {
			return nil, e
		}
		return a.write("POST", "/api/external/generations", map[string]any{"quoteId": quote, "maxChargeMicrocredits": cost})
	}
	return nil, client.Invalid("使用 generation quote|submit")
}
func (a *App) taskCommand() (any, error) {
	id, err := a.id("node", 2)
	if err != nil {
		return nil, client.Invalid("需要 task ID")
	}
	path := "/api/external/tasks/" + escape(id)
	switch a.args.word(1) {
	case "show":
		return a.client.Do(a.ctx, "GET", path, nil, true)
	case "cancel":
		return a.write("POST", path+"/cancel", map[string]any{})
	case "wait":
		interval := 2 * time.Second
		if a.args.flag("poll-interval") != "" {
			interval, err = time.ParseDuration(a.args.flag("poll-interval"))
			if err != nil || interval < 250*time.Millisecond {
				return nil, client.Invalid("poll-interval 至少 250ms")
			}
		}
		for {
			raw, e := a.client.Do(a.ctx, "GET", path, nil, true)
			if e != nil {
				return nil, e
			}
			var task struct {
				Status      string   `json:"status"`
				ResourceIDs []string `json:"resourceIds"`
			}
			if e = json.Unmarshal(raw, &task); e != nil {
				return nil, e
			}
			switch strings.ToLower(task.Status) {
			case "succeeded", "completed":
				if a.args.flag("output") != "" {
					downloads, e := a.downloadTaskResources(task.ResourceIDs, a.args.flag("output"))
					if e != nil {
						return nil, e
					}
					return map[string]any{"task": raw, "downloads": downloads}, nil
				}
				return raw, nil
			case "failed", "cancelled":
				return nil, &client.Error{Reason: "task_" + task.Status, Message: "任务已结束，状态: " + task.Status}
			case "uncertain":
				return nil, &client.Error{Reason: "submission_unknown", Message: "上游结果尚未确认；继续查询原任务", RecoveryAction: "lookup_task", Retryable: true}
			}
			select {
			case <-a.ctx.Done():
				return nil, a.ctx.Err()
			case <-time.After(interval):
			}
		}
	}
	return nil, client.Invalid("使用 task show|wait|cancel")
}
