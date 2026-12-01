package command

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	merge "yingce/cli/internal/sync"
)

func TestResolutionIsBoundToBothVersions(t *testing.T) {
	items := []syncItem{{Key: "story/1", Status: merge.Conflict, BaseHash: "base", LocalHash: "local", RemoteHash: "remote"}}
	p := filepath.Join(t.TempDir(), "resolution.json")
	raw, _ := json.Marshal(map[string]any{"entries": []any{map[string]string{"key": "story/1", "choice": "local", "baseHash": "base", "localHash": "local", "remoteHash": "stale"}}})
	os.WriteFile(p, raw, 0600)
	if e := applySyncResolution(p, "push", items); e == nil || items[0].Status != merge.Conflict {
		t.Fatal("stale version was approved", e)
	}
	raw, _ = json.Marshal(map[string]any{"entries": []any{map[string]string{"key": "story/1", "choice": "local", "baseHash": "base", "localHash": "local", "remoteHash": "remote"}}})
	os.WriteFile(p, raw, 0600)
	if e := applySyncResolution(p, "pull", items); e == nil {
		t.Fatal("opposite direction accepted")
	}
	if e := applySyncResolution(p, "push", items); e != nil || items[0].Status != merge.Push {
		t.Fatal(e, items)
	}
}
func TestManifestCannotEscapeWorkspace(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.md")
	os.WriteFile(outside, []byte("private"), 0600)
	for _, p := range []string{"../secret.md", outside, ".yingce/project.json"} {
		if _, e := localSyncPath(root, p); e == nil {
			t.Fatal("accepted", p)
		}
	}
	if e := os.Symlink(outside, filepath.Join(root, "linked.md")); e == nil {
		if _, e = localSyncPath(root, "linked.md"); e == nil {
			t.Fatal("followed escaping symlink")
		}
	}
}
func TestPromptSectionExplicitAndUnique(t *testing.T) {
	p := filepath.Join(t.TempDir(), "prompt.md")
	os.WriteFile(p, []byte("before\n<!-- yingce:section one -->\nselected\n<!-- yingce:section two -->\nother"), 0600)
	got, e := readPrompt(p + "#one")
	if e != nil || got != "selected" {
		t.Fatal(got, e)
	}
	if _, e = readPrompt(p + "#missing"); e == nil {
		t.Fatal("missing section accepted")
	}
}
