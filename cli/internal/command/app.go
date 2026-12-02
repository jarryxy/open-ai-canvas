package command

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"yingce/cli/internal/auth"
	"yingce/cli/internal/client"
	"yingce/cli/internal/state"
)

type args struct {
	Words []string
	Flags map[string]string
}

var boolFlags = map[string]bool{"json": true, "non-interactive": true, "allow-local-http": true, "no-browser": true, "no-wait": true, "local-only": true, "help": true}

func init() { valueFlags["x"] = true; valueFlags["y"] = true }

var valueFlags = map[string]bool{"profile": true, "server": true, "space": true, "canvas": true, "timeout": true, "input-file": true, "operation-id": true, "credential-store": true, "scopes": true, "device-label": true, "title": true, "project": true, "drama": true, "key": true, "type": true, "node": true, "expected-hash": true, "source": true, "target": true, "connection": true, "output": true, "mode": true, "cursor": true, "limit": true, "max-cost": true, "poll-interval": true, "kind": true, "prompt-file": true, "older-than": true, "format": true, "episode": true, "fps": true, "max-frames": true, "resolution-file": true}

func parse(argv []string) (args, error) {
	a := args{Flags: map[string]string{}}
	for i := 0; i < len(argv); i++ {
		s := argv[i]
		if s == "-h" {
			s = "--help"
		}
		if !strings.HasPrefix(s, "--") {
			a.Words = append(a.Words, s)
			continue
		}
		key, v, has := strings.Cut(strings.TrimPrefix(s, "--"), "=")
		if boolFlags[key] {
			if !has {
				v = "true"
			}
			if v != "true" && v != "false" {
				return a, client.Invalid("布尔参数无效: --" + key)
			}
		} else if valueFlags[key] {
			if !has {
				i++
				if i >= len(argv) || strings.HasPrefix(argv[i], "--") {
					return a, client.Invalid("参数缺值: --" + key)
				}
				v = argv[i]
			}
			if v == "" {
				return a, client.Invalid("参数不能为空: --" + key)
			}
		} else {
			return a, client.Invalid("未知参数: --" + key)
		}
		if _, ok := a.Flags[key]; ok {
			return a, client.Invalid("参数重复: --" + key)
		}
		a.Flags[key] = v
	}
	return a, nil
}
func (a args) flag(k string) string { return a.Flags[k] }
func (a args) yes(k string) bool    { return a.flag(k) == "true" }
func (a args) word(i int) string {
	if i < len(a.Words) {
		return a.Words[i]
	}
	return ""
}

type App struct {
	ctx            context.Context
	args           args
	out, errout    io.Writer
	store          *state.Store
	profile        state.Profile
	profileName    string
	binding        state.Binding
	bindingPath    string
	server, canvas string
	client         *client.Client
	vault          auth.Vault
	version        string
}
type output struct {
	SchemaVersion int               `json:"schemaVersion"`
	OK            bool              `json:"ok"`
	Data          any               `json:"data,omitempty"`
	Error         *client.Error     `json:"error,omitempty"`
	Meta          map[string]string `json:"meta"`
}

func Run(ctx context.Context, argv []string, out, errout io.Writer, version string) int {
	a, e := parse(argv)
	var data any
	if e == nil {
		if a.yes("help") || len(a.Words) == 0 {
			data = help()
		} else if a.word(0) == "version" {
			data = map[string]string{"version": version, "contractVersion": client.Contract}
		} else if a.word(0) == "schema" {
			data = schema()
		} else {
			duration := 5 * time.Minute
			if a.flag("timeout") != "" {
				duration, e = time.ParseDuration(a.flag("timeout"))
				if e != nil || duration <= 0 {
					e = client.Invalid("timeout 必须是正的时间，例如 180s")
				}
			}
			if e == nil {
				runCtx, cancel := context.WithTimeout(ctx, duration)
				defer cancel()
				if a.word(0) == "media" {
					data, e = mediaCommand(runCtx, a, errout)
				} else {
					var app *App
					app, e = newApp(runCtx, a, out, errout, version)
					if e == nil {
						data, e = app.run()
					}
				}
			}
		}
	}
	result := output{SchemaVersion: 1, OK: e == nil, Data: data, Meta: map[string]string{"contractVersion": client.Contract}}
	code := 0
	if e != nil {
		ce := client.AsError(e)
		if errors.Is(e, context.Canceled) {
			ce = &client.Error{Reason: "interrupted", Message: "本地等待已中断；远端任务继续执行"}
			code = 130
		} else if errors.Is(e, context.DeadlineExceeded) {
			ce = &client.Error{Reason: "wait_timeout", Message: "等待超时；可用原任务或 operation ID 继续查询", Retryable: true}
			code = 20
		} else {
			code = ce.ExitCode()
		}
		result.Error = ce
		result.Data = nil
	}
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	if !a.yes("json") {
		enc.SetIndent("", "  ")
	}
	if err := enc.Encode(result); err != nil {
		fmt.Fprintln(errout, "输出失败:", err)
		return 7
	}
	return code
}

func newApp(ctx context.Context, a args, out, errout io.Writer, version string) (*App, error) {
	s, err := state.New()
	if err != nil {
		return nil, err
	}
	pn := a.flag("profile")
	if pn == "" {
		pn = "default"
	}
	p, err := s.Profile(pn)
	if err != nil {
		return nil, err
	}
	binding, bp, err := state.FindBinding()
	if err != nil {
		return nil, err
	}
	server := p.Server
	if binding.Server != "" {
		server = binding.Server
	}
	if a.flag("server") != "" {
		server = a.flag("server")
	}
	if server == "" {
		return nil, client.Invalid("请提供 --server 或先 auth login / workspace bind")
	}
	server, err = client.NormalizeOrigin(server, a.yes("allow-local-http"))
	if err != nil {
		return nil, err
	}
	if binding.Server != "" && server != binding.Server && !(a.word(0) == "workspace" && a.word(1) == "bind") {
		return nil, client.Invalid("server 与当前工作目录绑定不一致；请显式 workspace bind 后操作")
	}
	if a.flag("space") != "" && a.flag("space") != "personal" || binding.Space != "" && binding.Space != "personal" {
		return nil, client.Invalid("当前合同只支持个人空间 personal")
	}
	canvas := p.CanvasID
	if p.Server != server {
		canvas = ""
	}
	if binding.CanvasID != "" && binding.Server == server {
		canvas = binding.CanvasID
	}
	if a.flag("canvas") != "" {
		canvas = a.flag("canvas")
	}
	backend := p.CredentialStore
	if a.flag("credential-store") != "" {
		backend = a.flag("credential-store")
	}
	if backend == "" {
		backend = "keyring"
	}
	app := &App{ctx: ctx, args: a, out: out, errout: errout, store: s, profile: p, profileName: pn, binding: binding, bindingPath: bp, server: server, canvas: canvas, version: version}
	app.vault = auth.Vault{Store: s, Profile: pn, Server: server, Backend: backend}
	app.client = client.New(server)
	app.client.Token = app.token
	return app, nil
}

func (a *App) run() (any, error) {
	if a.args.flag("prompt-file") != "" && a.args.word(0) != "node" {
		return nil, client.Invalid("prompt-file 仅用于 node create/update")
	}
	switch a.args.word(0) {
	case "auth":
		return a.authCommand()
	case "workspace":
		return a.workspace()
	case "state":
		return a.stateCommand()
	case "doctor":
		return a.doctor()
	}
	capabilities, err := a.client.Do(a.ctx, "GET", "/api/external/capabilities", nil, true)
	if err != nil {
		return nil, err
	}
	var cap struct {
		ContractVersion string `json:"contractVersion"`
	}
	if err = json.Unmarshal(capabilities, &cap); err != nil {
		return nil, err
	}
	if cap.ContractVersion != client.Contract {
		return nil, &client.Error{Reason: "contract_mismatch", Message: "CLI 与服务器合同不匹配，请更新到同版本"}
	}
	switch a.args.word(0) {
	case "capabilities":
		return capabilities, nil
	case "canvas":
		return a.canvasCommand()
	case "node":
		return a.nodeCommand()
	case "asset":
		return a.assetCommand()
	case "model":
		return a.modelCommand()
	case "generation":
		return a.generationCommand()
	case "task":
		return a.taskCommand()
	case "operation":
		return a.operationCommand()
	case "drama":
		return a.dramaCommand()
	case "workflow":
		return a.workflowCommand()
	default:
		return nil, client.Invalid("未知或尚未支持的命令；运行 yingce --help")
	}
}
func (a *App) body() (map[string]any, error) {
	p := a.args.flag("input-file")
	if p == "" {
		return map[string]any{}, nil
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	if len(b) > 4<<20 {
		return nil, client.Invalid("input-file 超过 4 MiB")
	}
	var m map[string]any
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.UseNumber()
	if err = dec.Decode(&m); err != nil || m == nil {
		return nil, client.Invalid("input-file 必须是 JSON object")
	}
	var extra any
	if dec.Decode(&extra) != io.EOF {
		return nil, client.Invalid("input-file 包含多余 JSON")
	}
	return m, nil
}
func (a *App) requireCanvas() (string, error) {
	if a.canvas == "" {
		return "", client.Invalid("需要 --canvas 或 workspace bind --canvas")
	}
	return a.canvas, nil
}
func (a *App) id(flag string, index int) (string, error) {
	v := a.args.flag(flag)
	if v == "" {
		v = a.args.word(index)
	}
	if v == "" {
		return "", client.Invalid("缺少 " + flag + " ID")
	}
	return v, nil
}
func (a *App) query() string {
	v := []string{}
	for _, k := range []string{"cursor", "limit", "mode"} {
		if x := a.args.flag(k); x != "" {
			v = append(v, k+"="+escape(x))
		}
	}
	if len(v) > 0 {
		return "?" + strings.Join(v, "&")
	}
	return ""
}

func (a *App) workspace() (any, error) {
	switch a.args.word(1) {
	case "show":
		return a.binding, nil
	case "bind":
		b := a.binding
		if b.Server != a.server {
			b.CanvasID, b.ProjectID, b.DramaID = "", "", ""
		}
		b.SchemaVersion, b.Server, b.Space, b.CanvasID = 1, a.server, "personal", a.canvas
		if a.args.flag("project") != "" {
			b.ProjectID = a.args.flag("project")
		}
		if a.args.flag("drama") != "" {
			b.DramaID = a.args.flag("drama")
		}
		path := a.bindingPath
		if path == "" {
			wd, e := os.Getwd()
			if e != nil {
				return nil, e
			}
			path = filepath.Join(wd, ".yingce", "project.json")
		}
		if err := state.WriteJSON(path, b, 0600); err != nil {
			return nil, err
		}
		return b, nil
	default:
		return nil, client.Invalid("使用 workspace bind 或 show")
	}
}
func (a *App) doctor() (any, error) {
	result := map[string]any{"version": a.version, "server": a.server, "contractVersion": client.Contract, "credentialStore": a.vault.Backend}
	if e := a.vault.Check(); e != nil {
		result["credentialStoreError"] = e.Error()
	}
	data, e := a.client.Do(a.ctx, "GET", "/api/external/capabilities", nil, true)
	if e != nil {
		result["serverError"] = client.AsError(e)
		return result, nil
	}
	result["capabilities"] = data
	return result, nil
}
func (a *App) stateCommand() (any, error) {
	if a.args.word(1) != "prune" {
		return nil, client.Invalid("使用 state prune --older-than 720h")
	}
	d := 30 * 24 * time.Hour
	var err error
	if a.args.flag("older-than") != "" {
		d, err = time.ParseDuration(a.args.flag("older-than"))
		if err != nil || d <= 0 {
			return nil, client.Invalid("older-than 必须为正时间")
		}
	}
	entries, err := os.ReadDir(a.store.Root)
	if err != nil {
		return nil, err
	}
	n := 0
	for _, f := range entries {
		if !strings.HasPrefix(f.Name(), "operation-") || !strings.HasSuffix(f.Name(), ".json") {
			continue
		}
		var j state.Journal
		if a.store.Read(f.Name(), &j) != nil {
			continue
		}
		if j.Stage == "completed" && time.Since(j.UpdatedAt) > d {
			if err = a.store.Remove(f.Name()); err != nil {
				return nil, err
			}
			n++
		}
	}
	return map[string]any{"removed": n, "serverIdempotencyRetained": true}, nil
}

func microcredits(raw string) (string, error) {
	whole, frac, _ := strings.Cut(raw, ".")
	if whole == "" || len(frac) > 6 {
		return "", client.Invalid("max-cost 必须是最多六位小数的非负积分")
	}
	for _, c := range whole + frac {
		if c < '0' || c > '9' {
			return "", client.Invalid("max-cost 必须是非负十进制积分")
		}
	}
	if strings.Count(raw, ".") > 1 {
		return "", client.Invalid("max-cost 格式无效")
	}
	n, err := strconv.ParseInt(strings.TrimLeft(whole+frac+strings.Repeat("0", 6-len(frac)), "0"), 10, 64)
	if whole+frac == "" {
		return "", client.Invalid("max-cost 不能为空")
	}
	if err != nil {
		if strings.Trim(whole+frac, "0") == "" {
			return "0", nil
		}
		return "", client.Invalid("max-cost 超出可表示范围")
	}
	return strconv.FormatInt(n, 10), nil
}

func help() any {
	return map[string]any{
		"commands":    []string{"version", "doctor", "schema", "capabilities", "auth login|wait|status|logout|grants list|grants revoke", "workspace bind|show", "canvas list|create|show|use", "node list|show|create|update|delete|connections|connect|disconnect|arrange", "asset upload|list|download", "model list|describe", "generation submit", "task show|wait|cancel", "operation show|list|resume", "state prune", "drama init|list|status|pause|export|diff|pull|push", "drama episode|cast|chapter|shot list|show", "drama cast create|update", "drama episode|chapter update", "workflow plan|run|status|resume|cancel", "media tools|probe|frames|compose"},
		"globalFlags": []string{"--server HTTPS_ORIGIN", "--profile NAME", "--canvas ID", "--json", "--non-interactive", "--timeout 180s", "--allow-local-http"},
		"auth":        "auth login --server ORIGIN [--credential-store file] [--no-browser] [--no-wait]",
		"write":       "--input-file JSON --operation-id ID (optional; stored before sending)",
		"generation":  "generation submit --node ID [--max-cost POINTS]",
		"sync":        "drama diff|push|pull uses syncMode=canvas text-file entries; no implicit remote deletes",
		"scope":       "个人空间；短剧只读和草稿操作；工作流按节点草稿和依赖直接提交；不开放计费 release 和预演导出",
	}
}
func schema() any {
	return map[string]any{"schemaVersion": 1, "contractVersion": client.Contract, "nodeCreate": map[string]any{"kind": "node.create", "key": "shots/01/image", "nodeType": "image", "title": "第一镜", "generationSpec": map[string]any{"version": 1, "mode": "image", "prompt": "雨夜街头", "modelSelection": map[string]string{"kind": "channel", "channelId": "从 model list 选择", "modelKey": "从 model list 选择"}}}, "nodeUpdate": map[string]any{"nodeId": "ID", "patch": map[string]any{"title": "新标题"}, "expectedFields": map[string]any{"title": "原标题"}}, "generationSubmit": map[string]string{"operationId": "op_...", "canvasId": "CANVAS_ID", "nodeId": "NODE_ID"}, "note": "模型选项与动作以 capabilities/model describe 返回为准；schema 示例不是默认生成参数"}
}
