package command

import "yingce/cli/internal/client"

func (a *App) workflowCommand() (any, error) {
	verb := a.args.word(1)
	if verb == "plan" {
		body, err := a.body()
		if err != nil {
			return nil, err
		}
		if body["items"] == nil {
			return nil, client.Invalid("workflow plan 需要 input-file 的 items [{key,quoteId,dependsOn}]")
		}
		return a.write("POST", "/api/external/workflows/plans", body)
	}
	id := a.args.word(2)
	if id == "" {
		return nil, client.Invalid("需要 workflow ID")
	}
	path := "/api/external/workflows/" + escape(id)
	switch verb {
	case "status", "quote":
		return a.client.Do(a.ctx, "GET", path, nil, true)
	case "run":
		if a.args.flag("max-cost") == "" {
			return nil, client.Invalid("workflow run 需要 --max-cost 总积分上限")
		}
		cost, err := microcredits(a.args.flag("max-cost"))
		if err != nil {
			return nil, err
		}
		return a.write("POST", path+"/run", map[string]any{"maxChargeMicrocredits": cost})
	case "resume", "cancel":
		return a.write("POST", path+"/"+verb, map[string]any{})
	}
	return nil, client.Invalid("使用 workflow plan|quote|run|status|resume|cancel")
}
