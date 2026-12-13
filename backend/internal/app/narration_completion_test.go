package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
)

func TestNarrationPromptCompletionScope(t *testing.T) {
	for _, mode := range []string{"selected", "legacy", "legacy-edited", "legacy-changed", "legacy-wrong-id", "wrong-count", "invalid-json"} {
		t.Run(mode, func(t *testing.T) {
			s, db := narrationTestService(t)
			if err := db.AutoMigrate(storageQuotaTestModels()...); err != nil {
				t.Fatal(err)
			}
			d := narrationTestEpisode(t, s)
			narrationTestModels(t, s, d.Episode.ProjectID, 2)
			state := NarrationState{AssetsPrepared: true}
			for i := 1; i <= 132; i++ {
				shot := narration.Shot{ID: fmt.Sprintf("s%d", i), StartMs: int64(i-1) * 1000, EndMs: int64(i) * 1000, CueIDs: []string{"cue-1"}, Action: "开门", VideoPrompt: "已写"}
				if i == 15 {
					shot.VideoPrompt = ""
					shot.Frames = []narration.Frame{
						{ID: "a", StartMs: 14000, EndMs: 14500, Action: "开门", CueIDs: shot.CueIDs},
						{ID: "b", StartMs: 14500, EndMs: 15000, Action: "进门", CueIDs: shot.CueIDs},
					}
				}
				state.Shots = append(state.Shots, shot)
			}
			save := func() {
				if err := db.Model(d.Episode).Updates(map[string]any{"state_json": narrationJSON(state), "duration_ms": 132000, "srt": "1\n00:00:00,000 --> 00:02:12,000\n推门。"}).Error; err != nil {
					t.Fatal(err)
				}
			}
			save()
			d, err := s.NarrationEpisode("owner", d.Episode.ID)
			if err != nil {
				t.Fatal(err)
			}
			var requests []CreateTaskRequest
			narrationTestTaskAdmission(t, s, db, &requests, model.TaskStatusRunning)
			task, err := s.CreateNarrationTask("owner", d.Episode.ID, NarrationGenerationRequest{Kind: "prompts", Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, TargetIDs: []string{"s15"}, IdempotencyKey: newID()})
			if err != nil {
				t.Fatal(err)
			}
			task.Prompt = requests[0].Prompt
			text := `{"shots":[{"id":"s15","videoPrompt":"开门，切镜进门"}]}`
			wantErr := ""
			switch mode {
			case "legacy-wrong-id":
				text, wantErr = `{"shots":[{"id":"s16","videoPrompt":"错误的片场"}]}`, "镜头不匹配"
			case "wrong-count":
				text, wantErr = `{"shots":[]}`, "预期 1 段，实际返回 0 段"
			case "invalid-json":
				text, wantErr = "{", "JSON"
			}
			if err := s.saveTaskCompletionWithinStorageQuota(task, []byte(narrationJSON(map[string]string{"mode": "text", "text": text})), nil, false); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(taskForOutput(*task).InputJSON, "narrationPrompt") {
				t.Fatal("private snapshot exposed")
			}
			if strings.HasPrefix(mode, "legacy") {
				if err := db.Model(task).Update("input_json", publicTaskInputJSON(task.InputJSON)).Error; err != nil {
					t.Fatal(err)
				}
				if mode == "legacy-edited" {
					state.Shots[14].VideoPrompt = "手写稿"
					wantErr = "无法核对"
					save()
				}
				if mode == "legacy-changed" {
					state.Shots[14].Frames[1].Action = "离开"
					wantErr = "无法核对"
					save()
				}
			} else if !strings.Contains(task.InputJSON, "narrationPromptTargets") || !strings.Contains(task.InputJSON, "narrationPromptBases") {
				t.Fatal("completion dropped targets or bases")
			}
			got, err := s.ApplyNarrationTask("owner", d.Episode.ID, task.ID, d.Episode.Revision)
			if wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), wantErr) {
					t.Fatalf("want %q, got %v", wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(requests) != 1 || len(got.Shots) != 132 || len(got.Shots[14].Frames) != 2 || got.Shots[14].VideoPrompt != "开门，切镜进门" {
				t.Fatal("unexpected selection or duplicate model request")
			}
			for i, shot := range got.Shots {
				if i != 14 && shot.VideoPrompt != "已写" {
					t.Fatalf("changed %s", shot.ID)
				}
			}
		})
	}
}

func TestNarrationStoredSnapshotIsPrivateAndStable(t *testing.T) {
	for kind, keys := range map[string][]string{
		"prompts": {"narrationPromptTargets", "narrationPromptBases", "narrationSelectedPrompts", "narrationIncludeProtected"},
		"image":   {"narrationAssetVersion"},
		"video":   {"narrationAssetVersions", "narrationVideoSourceHash", "narrationPredecessor"},
		"plan":    {"narrationStoryboard", "narrationReferenceLimit", "narrationVideoChoice"},
	} {
		input := map[string]any{
			"metadata": map[string]string{"source": "narration", "kind": kind},
			"config":   map[string]string{"apiKey": "private"}, "prompt": "private",
			"narrationPromptTargets": map[string]bool{"s15": true}, "narrationPromptBases": map[string]string{"s15": "hash"},
			"narrationSelectedPrompts": true, "narrationIncludeProtected": false,
			"narrationAssetVersion": 3, "narrationAssetVersions": map[string]int{"a": 4},
			"narrationVideoSourceHash": "hash", "narrationPredecessor": "tail",
			"narrationStoryboard": map[string]string{"segmentMode": "range"}, "narrationReferenceLimit": 2,
			"narrationVideoChoice": model.NarrationModelChoice{Model: "video", Config: map[string]any{"channelId": "channel", "apiKey": "private"}},
		}
		raw := narrationJSON(input)
		stored := compactTaskInputJSON(raw, true)
		var fields map[string]any
		if json.Unmarshal([]byte(stored), &fields) != nil || len(fields) != len(keys)+1 || strings.Contains(stored, "private") || compactTaskInputJSON(stored, true) != stored {
			t.Fatalf("invalid %s snapshot", kind)
		}
		for _, key := range keys {
			if fields[key] == nil || strings.Contains(publicTaskInputJSON(stored), key) {
				t.Fatalf("%s missing or public", key)
			}
		}
		if kind == "plan" && !strings.Contains(stored, `"channelId":"channel"`) {
			t.Fatal("missing video channel")
		}
	}
}
