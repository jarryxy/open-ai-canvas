package command

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"yingce/cli/internal/client"
	"yingce/cli/internal/state"
	merge "yingce/cli/internal/sync"
)

type syncBaseline struct {
	Subject string            `json:"subject"`
	Entries map[string]string `json:"entries"`
}
type syncNode struct {
	ID      string `json:"id"`
	Key     string `json:"key"`
	Type    string `json:"type"`
	Content string `json:"content"`
}
type syncItem struct {
	Key        string       `json:"key"`
	File       string       `json:"file"`
	NodeID     string       `json:"nodeId,omitempty"`
	Status     merge.Status `json:"status"`
	BaseHash   string       `json:"baseHash"`
	LocalHash  string       `json:"localHash"`
	RemoteHash string       `json:"remoteHash"`
	Local      string       `json:"-"`
	Remote     string       `json:"-"`
	Base       string       `json:"-"`
	Path       string       `json:"-"`
	Entry      state.Entry  `json:"-"`
}

func (a *App) syncCommand(verb string) (any, error) {
	if a.bindingPath == "" || len(a.binding.Entries) == 0 {
		return nil, client.Invalid("需要 .yingce/project.json 的 entries 清单；每项包含 key、objectType:text、file")
	}
	if a.binding.SyncMode != "" && a.binding.SyncMode != "canvas" {
		return nil, client.Invalid("当前本地三方同步仅支持 syncMode=canvas；制作台对象请使用显式 drama 命令")
	}
	canvas, err := a.requireCanvas()
	if err != nil {
		return nil, err
	}
	subject, err := a.subject()
	if err != nil {
		return nil, err
	}
	baseName := "sync-" + state.Hash([]byte(a.server+"\x00"+subject+"\x00"+canvas+"\x00"+a.bindingPath)) + ".json"
	unlock, err := a.store.Lock(a.ctx, strings.TrimSuffix(baseName, ".json"))
	if err != nil {
		return nil, err
	}
	defer unlock()
	baseline := syncBaseline{Subject: subject, Entries: map[string]string{}}
	if e := a.store.Read(baseName, &baseline); e != nil && !errors.Is(e, os.ErrNotExist) {
		return nil, e
	}
	if baseline.Subject != subject {
		return nil, client.Invalid("同步基线属于其他账号")
	}
	nodes := map[string]syncNode{}
	cursor := ""
	for {
		route := "/api/external/canvases/" + escape(canvas) + "/nodes?limit=100"
		if cursor != "" {
			route += "&cursor=" + escape(cursor)
		}
		raw, e := a.client.Do(a.ctx, "GET", route, nil, true)
		if e != nil {
			return nil, e
		}
		var page struct {
			Items      []syncNode `json:"items"`
			NextCursor string     `json:"nextCursor"`
		}
		if e = json.Unmarshal(raw, &page); e != nil {
			return nil, e
		}
		for _, n := range page.Items {
			if n.Key != "" {
				nodes[n.Key] = n
			}
		}
		if page.NextCursor == "" {
			break
		}
		if page.NextCursor == cursor {
			return nil, errors.New("服务器分页游标未前进")
		}
		cursor = page.NextCursor
	}
	root := filepath.Dir(filepath.Dir(a.bindingPath))
	items := []syncItem{}
	seen := map[string]bool{}
	seenFiles := map[string]bool{}
	conflicts := false
	for _, entry := range a.binding.Entries {
		if entry.Key == "" || seen[entry.Key] {
			return nil, client.Invalid("manifest 存在空 key 或重复 key")
		}
		seen[entry.Key] = true
		if entry.ObjectType != "text" {
			return nil, client.Invalid("canvas 同步首版只接收 objectType=text")
		}
		if entry.SectionID != "" {
			return nil, client.Invalid("当前同步按整文件；sectionId 尚未开放，不能忽略后覆盖整文件")
		}
		p, e := localSyncPath(root, entry.File)
		if e != nil {
			return nil, e
		}
		if seenFiles[p] {
			return nil, client.Invalid("多个 key 不能写同一个文件")
		}
		seenFiles[p] = true
		local, readErr := os.ReadFile(p)
		if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
			return nil, readErr
		}
		if !utf8.Valid(local) || len(local) > 64<<10 || strings.ContainsRune(string(local), '\x00') {
			return nil, client.Invalid("同步文件必须是最多 64 KiB 的 UTF-8 文本")
		}
		remote, exists := nodes[entry.Key]
		if exists && remote.Type != "text" {
			return nil, client.Invalid("目标 key 不是文本节点")
		}
		base, hasBase := baseline.Entries[entry.Key]
		status := merge.Compare(base, string(local), remote.Content, hasBase, readErr == nil, exists)
		item := syncItem{Key: entry.Key, File: entry.File, NodeID: remote.ID, Status: status, Local: string(local), Remote: remote.Content, Base: base, Path: p, Entry: entry, BaseHash: state.Hash([]byte(base)), LocalHash: state.Hash(local), RemoteHash: state.Hash([]byte(remote.Content))}
		items = append(items, item)
		if status == merge.Conflict || status == merge.Deleted || status == merge.Missing {
			conflicts = true
		}
	}
	if a.args.flag("resolution-file") != "" {
		if verb == "diff" {
			return nil, client.Invalid("diff 只读；resolution-file 用于 push 或 pull")
		}
		if err = applySyncResolution(a.args.flag("resolution-file"), verb, items); err != nil {
			return nil, err
		}
		conflicts = false
		for _, item := range items {
			if item.Status == merge.Conflict || item.Status == merge.Deleted || item.Status == merge.Missing {
				conflicts = true
			}
		}
	}
	if verb == "diff" {
		return map[string]any{"syncMode": "canvas", "items": items, "hasConflicts": conflicts}, nil
	}
	if conflicts {
		folder := filepath.Join(a.store.Root, "conflicts-"+state.ID(""))
		if err = state.PrivateDir(folder); err != nil {
			return nil, err
		}
		for _, item := range items {
			if item.Status != merge.Conflict && item.Status != merge.Deleted && item.Status != merge.Missing {
				continue
			}
			prefix := state.Hash([]byte(item.Key))[:16]
			for suffix, content := range map[string]string{"base": item.Base, "local": item.Local, "remote": item.Remote} {
				if err = os.WriteFile(filepath.Join(folder, prefix+"."+suffix+".md"), []byte(content), 0600); err != nil {
					return nil, err
				}
			}
		}
		if err = state.WriteJSON(filepath.Join(folder, "manifest.json"), items, 0600); err != nil {
			return nil, err
		}
		return nil, &client.Error{Status: 409, Reason: "sync_conflict", Message: "同步冲突；原文对照保存在私有目录 " + folder, RecoveryAction: "resolve_sync_conflict"}
	}
	changed := 0
	receipts := []json.RawMessage{}
	if verb == "push" {
		commands := []any{}
		batchItems := []syncItem{}
		flush := func() error {
			if len(commands) == 0 {
				return nil
			}
			saved := a.args.flag("operation-id")
			a.args.Flags["operation-id"] = state.ID("sync_")
			receipt, e := a.write("POST", "/api/external/canvases/"+escape(canvas)+"/commands", map[string]any{"commands": commands})
			a.args.Flags["operation-id"] = saved
			if e != nil {
				return e
			}
			receipts = append(receipts, receipt)
			for _, item := range batchItems {
				baseline.Entries[item.Key] = item.Local
				changed++
			}
			if e = a.store.Write(baseName, baseline); e != nil {
				return e
			}
			commands = nil
			batchItems = nil
			return nil
		}
		for _, item := range items {
			if item.Status == merge.Equal {
				baseline.Entries[item.Key] = item.Local
				continue
			}
			if item.Status != merge.Push && item.Status != merge.Create {
				continue
			}
			if item.Status == merge.Create {
				title := item.Entry.Title
				if title == "" {
					title = item.Key
				}
				commands = append(commands, map[string]any{"kind": "node.create", "key": item.Key, "nodeType": "text", "title": title, "content": item.Local})
			} else {
				commands = append(commands, map[string]any{"kind": "node.update", "nodeId": item.NodeID, "patch": map[string]any{"content": item.Local}, "expectedFields": map[string]any{"content": item.Remote}})
			}
			batchItems = append(batchItems, item)
			if len(commands) == 20 {
				if err = flush(); err != nil {
					return nil, err
				}
			}
		}
		if err = flush(); err != nil {
			return nil, err
		}
	} else {
		for _, item := range items {
			if item.Status == merge.Equal {
				baseline.Entries[item.Key] = item.Local
				continue
			}
			if item.Status != merge.Pull {
				continue
			}
			before, e := os.ReadFile(item.Path)
			if e != nil {
				return nil, e
			}
			if string(before) != item.Local {
				return nil, &client.Error{Status: 409, Reason: "sync_conflict", Message: "同步期间本地文件发生变化"}
			}
			backup := "sync-backup-" + state.ID("") + ".json"
			if e = a.store.Write(backup, map[string]string{"file": item.File, "content": item.Local}); e != nil {
				return nil, e
			}
			if e = atomicText(item.Path, item.Remote); e != nil {
				return nil, e
			}
			baseline.Entries[item.Key] = item.Remote
			changed++
			if e = a.store.Write(baseName, baseline); e != nil {
				return nil, e
			}
		}
	}
	if err = a.store.Write(baseName, baseline); err != nil {
		return nil, err
	}
	return map[string]any{"syncMode": "canvas", "direction": verb, "changed": changed, "items": items, "receipts": receipts}, nil
}

func applySyncResolution(path, verb string, items []syncItem) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if len(b) > 1<<20 {
		return client.Invalid("resolution-file 超过 1 MiB")
	}
	var resolutions struct {
		Entries []struct {
			Key        string `json:"key"`
			Choice     string `json:"choice"`
			BaseHash   string `json:"baseHash"`
			LocalHash  string `json:"localHash"`
			RemoteHash string `json:"remoteHash"`
		} `json:"entries"`
	}
	if json.Unmarshal(b, &resolutions) != nil || len(resolutions.Entries) == 0 {
		return client.Invalid("resolution-file 需要 entries [{key,choice:local|remote,baseHash,localHash,remoteHash}]")
	}
	seen := map[string]bool{}
	for _, r := range resolutions.Entries {
		if seen[r.Key] {
			return client.Invalid("重复的冲突解决 key")
		}
		seen[r.Key] = true
		found := false
		for i := range items {
			item := &items[i]
			if item.Key != r.Key {
				continue
			}
			found = true
			if item.Status != merge.Conflict {
				return client.Invalid("仅可显式解决双方内容冲突，不能复活删除对象")
			}
			if item.BaseHash != r.BaseHash || item.LocalHash != r.LocalHash || item.RemoteHash != r.RemoteHash {
				return &client.Error{Status: 409, Reason: "sync_conflict", Message: "冲突快照已变化，请重新 diff"}
			}
			switch {
			case r.Choice == "local" && verb == "push":
				item.Status = merge.Push
			case r.Choice == "remote" && verb == "pull":
				item.Status = merge.Pull
			default:
				return client.Invalid("local 解决使用 push；remote 解决使用 pull。手工合并后重新 diff 并选择 local")
			}
		}
		if !found {
			return client.Invalid("冲突解决 key 不在 manifest 中")
		}
	}
	return nil
}
func localSyncPath(root, relative string) (string, error) {
	if relative == "" || filepath.IsAbs(relative) {
		return "", client.Invalid("同步 file 必须是项目内相对路径")
	}
	clean := filepath.Clean(relative)
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", client.Invalid("同步路径不能越过项目目录")
	}
	if strings.HasPrefix(clean, ".yingce"+string(filepath.Separator)) || clean == ".yingce" {
		return "", client.Invalid("不能把绑定文件作为创作正文")
	}
	path := filepath.Join(root, clean)
	resolved, e := filepath.EvalSymlinks(path)
	if errors.Is(e, os.ErrNotExist) {
		resolvedParent, e2 := filepath.EvalSymlinks(filepath.Dir(path))
		if e2 == nil {
			resolved = filepath.Join(resolvedParent, filepath.Base(path))
			e = nil
		}
	}
	if e != nil {
		return "", fmt.Errorf("同步文件目录必须已存在: %w", e)
	}
	rel, e := filepath.Rel(root, resolved)
	if e != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", client.Invalid("同步文件 symlink 指向项目外")
	}
	return path, nil
}
func atomicText(path, content string) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".yingce-sync-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if e = f.Chmod(0600); e == nil {
		_, e = f.WriteString(content)
	}
	if e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}
