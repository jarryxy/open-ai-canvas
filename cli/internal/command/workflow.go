package command

import "yingce/cli/internal/client"

func (a *App) workflowCommand() (any, error) {
	if a.args.flag("max-cost") != "" {
		return nil, client.Invalid("工作流不接受预报价总预算；需要单次费用上限时使用 generation submit --max-cost")
	}
	verb := a.args.word(1)
	if verb == "plan" {
		body, err := a.body()
		if err != nil {
			return nil, err
		}
		if body["items"] == nil {
			return nil, client.Invalid("workflow plan 需要 input-file 的 items [{key,canvasId,nodeId,dependsOn}]")
		}
		return a.write("POST", "/api/external/workflows/plans", body)
	}
	id := a.args.word(2)
	if id == "" {
		return nil, client.Invalid("需要 workflow ID")
	}
	path := "/api/external/workflows/" + escape(id)
	switch verb {
	case "status":
		return a.client.Do(a.ctx, "GET", path, nil, true)
	case "run":
		return a.write("POST", path+"/run", map[string]any{})
	case "resume", "cancel":
		return a.write("POST", path+"/"+verb, map[string]any{})
	}
	return nil, client.Invalid("使用 workflow plan|run|status|resume|cancel")
}
