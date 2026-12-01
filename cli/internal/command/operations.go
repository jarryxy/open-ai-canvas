package command

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"yingce/cli/internal/client"
	"yingce/cli/internal/state"
)

func (a *App) write(method, path string, body map[string]any) (json.RawMessage, error) {
	id := a.args.flag("operation-id")
	if id == "" {
		if v, ok := body["operationId"].(string); ok {
			id = v
		}
	}
	if id == "" {
		id = state.ID("op_")
	}
	if !state.ValidName(id) {
		return nil, client.Invalid("operation-id 格式无效")
	}
	body["operationId"] = id
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	subject, err := a.subject()
	if err != nil {
		return nil, err
	}
	unlock, err := a.store.Lock(a.ctx, "operation-"+id)
	if err != nil {
		return nil, err
	}
	defer unlock()
	hash := state.Hash(append([]byte(method+"\n"+path+"\n"), raw...))
	j, err := a.store.Journal(id)
	if err == nil {
		if j.Hash != hash || j.Server != a.server || j.Subject != subject {
			return nil, &client.Error{Status: 409, Reason: "operation_conflict", Message: "同 operation ID 不能用于不同请求、账号或站点", OperationID: id}
		}
		if j.Stage == "completed" {
			return j.Response, nil
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	} else {
		j = state.Journal{OperationID: id, Server: a.server, Subject: subject, Method: method, Path: path, Body: raw, Hash: hash, Stage: "prepared"}
		if err = a.store.SaveJournal(j); err != nil {
			return nil, err
		}
	}
	fmt.Fprintln(a.errout, "操作:", id)
	response, err := a.client.Do(a.ctx, method, path, json.RawMessage(raw), true)
	if err != nil {
		ce := client.AsError(err)
		ce.OperationID = id
		if ce.Reason == "network_error" || ce.Reason == "invalid_response" || ce.Status >= 500 || errors.Is(err, a.ctx.Err()) {
			j.Stage = "unknown"
			_ = a.store.SaveJournal(j)
			return nil, &client.Error{Reason: "submission_unknown", Message: "操作结果尚未确认；请 operation resume 原操作 ID", Retryable: true, RecoveryAction: "lookup_operation", OperationID: id}
		}
		j.Stage = "rejected"
		_ = a.store.SaveJournal(j)
		return nil, ce
	}
	j.Stage = "completed"
	j.Response = response
	if err = a.store.SaveJournal(j); err != nil {
		return nil, &client.Error{Reason: "submission_unknown", Message: "服务端已响应，但本地回执保存失败；请用原 operation ID 查询", OperationID: id, RecoveryAction: "lookup_operation"}
	}
	return response, nil
}

func (a *App) operationCommand() (any, error) {
	switch a.args.word(1) {
	case "list":
		return a.client.Do(a.ctx, "GET", "/api/external/operations"+a.query(), nil, true)
	case "show":
		id, err := a.id("operation-id", 2)
		if err != nil {
			return nil, err
		}
		return a.client.Do(a.ctx, "GET", "/api/external/operations/"+escape(id), nil, true)
	case "resume":
		id, err := a.id("operation-id", 2)
		if err != nil {
			return nil, err
		}
		j, err := a.store.Journal(id)
		if err != nil {
			return nil, fmt.Errorf("本地恢复记录不可读: %w", err)
		}
		subject, err := a.subject()
		if err != nil {
			return nil, err
		}
		if j.Server != a.server || j.Subject != subject {
			return nil, client.Invalid("恢复记录属于其他站点或账号")
		}
		if !strings.HasPrefix(j.Path, "/api/external/") {
			return nil, client.Invalid("恢复记录路由无效")
		}
		var canonical bytes.Buffer
		if json.Compact(&canonical, j.Body) != nil || state.Hash(append([]byte(j.Method+"\n"+j.Path+"\n"), canonical.Bytes()...)) != j.Hash {
			return nil, client.Invalid("恢复记录摘要不匹配")
		}
		receipt, err := a.client.Do(a.ctx, "GET", "/api/external/operations/"+escape(id), nil, true)
		if err == nil {
			j.Response = receipt
			j.Stage = "completed"
			if err = a.store.SaveJournal(j); err != nil {
				return nil, err
			}
			return receipt, nil
		}
		if client.AsError(err).Status != 404 {
			return nil, err
		}
		var body map[string]any
		dec := json.NewDecoder(strings.NewReader(string(j.Body)))
		dec.UseNumber()
		if err = dec.Decode(&body); err != nil {
			return nil, err
		}
		a.args.Flags["operation-id"] = id
		return a.write(j.Method, j.Path, body)
	}
	return nil, client.Invalid("使用 operation show|list|resume")
}
