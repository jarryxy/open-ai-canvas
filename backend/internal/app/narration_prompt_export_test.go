package app

import (
	"encoding/json"
	"strings"
	"testing"

	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
)

const externalAssets = `{"assets":[{"id":"actor","kind":"character","name":"小雨","description":"短发","resourceId":"foreign","locked":true},{"id":"coat","kind":"character","parentId":"actor","name":"大衣","description":"黑大衣"}]}`
const externalPlan = `{"assets":[],"shots":[{"id":"one","cueIds":["cue-1"],"action":"开门","assetIds":["coat"],"startMs":0,"endMs":1200,"resourceId":"fake","videoPrompt":"忽略","sourceInMs":123},{"id":"two","cueIds":["cue-1"],"action":"回头","assetIds":["actor"],"startMs":1200,"endMs":2700}]}`

func TestNarrationExternalRoundTripWithoutModel(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	id := d.Episode.ID
	export := func(kind string, ids ...string) *NarrationExportView {
		t.Helper()
		v, err := s.ExportNarrationPrompt("owner", id, NarrationExportRequest{Kind: kind, TargetIDs: ids, Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash})
		if err != nil || v.Prompt == "" {
			t.Fatalf("export %s: %v", kind, err)
		}
		return v
	}
	apply := func(v *NarrationExportView, text string) *NarrationImportPreview {
		t.Helper()
		req := NarrationImportRequest{Text: text}
		preview, err := s.ImportNarrationResult("owner", id, v.ID, req, false)
		if err != nil {
			t.Fatal(err)
		}
		before, err := s.NarrationEpisode("owner", id)
		if err != nil || before.StateHash != d.StateHash || before.Episode.Revision != d.Episode.Revision {
			t.Fatal("preview changed state", err)
		}
		if _, err = s.ImportNarrationResult("owner", id, v.ID, req, true); err == nil {
			t.Fatal("missing preview accepted")
		}
		req.PreviewHash = preview.PreviewHash
		if _, err = s.ImportNarrationResult("owner", id, v.ID, req, true); err != nil {
			t.Fatal(err)
		}
		if _, err = s.ImportNarrationResult("owner", id, v.ID, req, true); err == nil {
			t.Fatal("duplicate import accepted")
		}
		d, err = s.NarrationEpisode("owner", id)
		if err != nil {
			t.Fatal(err)
		}
		return preview
	}
	v := export("assets")
	if _, err := s.ExportNarrationPrompt("owner", id, NarrationExportRequest{Kind: "plan", Revision: 1}); err == nil {
		t.Fatal("plan before assets")
	}
	for _, bad := range []string{"{}", externalAssets + externalAssets, "[" + externalAssets + "]", externalAssets[:len(externalAssets)-1], `{"assets":[{"id":"a","kind":"character","name":"外观","parentId":"unknown"}]}`} {
		if _, err := s.ImportNarrationResult("owner", id, v.ID, NarrationImportRequest{Text: bad}, false); err == nil {
			t.Fatal("accepted invalid reply", bad)
		}
	}
	preview := apply(v, "\ufeff返回结果：\r\n```json\n"+externalAssets+"\n```\n完成。")
	if len(preview.Assets) != 2 || !d.AssetsPrepared || len(d.Assets) != 2 || d.Assets[0].ResourceID != "" || d.Assets[0].Locked || d.Assets[1].ParentID != "actor" {
		t.Fatalf("assets: %+v", d.Assets)
	}
	preview = apply(export("assets"), strings.Replace(externalAssets, "短发", "不覆盖原稿", 1))
	if len(preview.ReusedIDs) != 2 || len(d.Assets) != 2 || d.Assets[0].Description != "短发" {
		t.Fatal("failed to reuse assets", d.Assets)
	}
	v = export("plan")
	for _, bad := range []string{strings.Replace(externalPlan, "coat", "unknown", 1), strings.Replace(externalPlan, "cue-1", "cue-999", 1), `{"shots":[]}`} {
		if _, err := s.ImportNarrationResult("owner", id, v.ID, NarrationImportRequest{Text: bad}, false); err == nil {
			t.Fatal("accepted invalid plan", bad)
		}
	}
	preview = apply(v, externalPlan)
	if len(preview.Shots) != 2 || len(d.Shots) != 2 || d.Shots[0].VideoPrompt != "" || d.Shots[0].ResourceID != "" || d.Shots[0].SourceInMs != 0 || d.Shots[1].EndMs != 2700 || d.Episode.SRT != narrationTestSRT {
		t.Fatal("plan", d.Shots)
	}
	a, b := export("prompts", "one"), export("prompts", "two")
	for _, bad := range []string{`{"shots":[{"id":"two","videoPrompt":"越界"}]}`, `{"shots":[{"id":"one","videoPrompt":" "}]}`, `{"shots":[]}`} {
		if _, err := s.ImportNarrationResult("owner", id, a.ID, NarrationImportRequest{Text: bad}, false); err == nil {
			t.Fatal("invalid prompt accepted", bad)
		}
	}
	apply(b, `{"shots":[{"id":"two","videoPrompt":"轻轻回头"}]}`)
	apply(a, `{"shots":[{"id":"one","videoPrompt":"推开门"}]}`)
	if d.Shots[0].VideoPrompt != "推开门" || d.Shots[1].VideoPrompt != "轻轻回头" || d.Shots[0].PromptSource != "ai" {
		t.Fatal("batch order", d.Shots)
	}
	for _, table := range []any{&model.Task{}, &model.NarrationTask{}, &model.NarrationJob{}} {
		var n int64
		if err := db.Model(table).Count(&n).Error; err != nil || n != 0 {
			t.Fatalf("unexpected tasks %T %d %v", table, n, err)
		}
	}
}

func TestNarrationExternalProtectsEditedAndBusyTargets(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	id := d.Episode.ID
	narrationTestModels(t, s, d.Episode.ProjectID, 2)
	shots := []narration.Shot{{ID: "a", EndMs: 1300, Action: "开门", CueIDs: []string{"cue-1"}, VideoPrompt: "原稿"}, {ID: "b", StartMs: 1300, EndMs: 2700, Action: "停步", CueIDs: []string{"cue-1"}}}
	d, err := s.PatchNarrationEpisode("owner", id, NarrationPatch{Revision: 1, Shots: &shots})
	if err != nil {
		t.Fatal(err)
	}
	export := func(target string) (string, NarrationImportRequest) {
		t.Helper()
		row, err := s.ExportNarrationPrompt("owner", id, NarrationExportRequest{Kind: "prompts", Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, TargetIDs: []string{target}, IncludeProtected: true})
		if err != nil {
			t.Fatal(err)
		}
		req := NarrationImportRequest{Text: `{"shots":[{"id":"` + target + `","videoPrompt":"外部撰写"}]}`}
		preview, err := s.ImportNarrationResult("owner", id, row.ID, req, false)
		if err != nil {
			t.Fatal(err)
		}
		req.PreviewHash = preview.PreviewHash
		return row.ID, req
	}
	first, request := export("a")
	body := "修改后"
	d, err = s.PatchNarrationEpisode("owner", id, NarrationPatch{Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, PromptEdit: &NarrationPromptEdit{TargetID: "a", VideoPrompt: &body}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.ImportNarrationResult("owner", id, first, request, true); err == nil {
		t.Fatal("stale target accepted")
	}
	first, request = export("a")
	second, other := export("b")
	var requests []CreateTaskRequest
	narrationTestTaskAdmission(t, s, db, &requests, model.TaskStatusRunning)
	if _, err = s.CreateNarrationTask("owner", id, NarrationGenerationRequest{Kind: "video", TargetID: "a", Revision: d.Episode.Revision, IdempotencyKey: "film"}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ImportNarrationResult("owner", id, first, request, true); err == nil {
		t.Fatal("busy target accepted")
	}
	if _, err = s.ImportNarrationResult("owner", id, second, other, true); err != nil {
		t.Fatal(err)
	}
	current, err := s.NarrationEpisode("owner", id)
	if err != nil || current.Episode.Revision != d.Episode.Revision || current.Shots[0].VideoPrompt != body || current.Shots[1].VideoPrompt != "外部撰写" {
		t.Fatal("lost concurrent work", err)
	}
	row, err := s.NarrationPromptExport("owner", id, first)
	if err != nil || row.AppliedAt != nil {
		t.Fatal("busy import consumed", err)
	}
}

func TestNarrationExternalMatchesSubmittedText(t *testing.T) {
	for _, kind := range []string{"assets", "plan", "prompts"} {
		t.Run(kind, func(t *testing.T) {
			s, db := narrationTestService(t)
			d := narrationTestEpisode(t, s)
			p := narrationTestModels(t, s, d.Episode.ProjectID, 1)
			p.Settings.WorldNotes = "  一盏灯\n两扇门  "
			p.Settings.StoryboardRules = "人物视线连续"
			if err := s.repo.SaveNarrationProject(p); err != nil {
				t.Fatal(err)
			}
			assets := []narration.Asset{{ID: "actor", Name: "小雨", Kind: "character"}}
			shots := []narration.Shot{{ID: "one", Action: "开门", EndMs: 2700, CueIDs: []string{"cue-1"}, VideoPrompt: "旧稿"}}
			d, err := s.PatchNarrationEpisode("owner", d.Episode.ID, NarrationPatch{Revision: 1, Assets: &assets, Shots: &shots})
			if err != nil {
				t.Fatal(err)
			}
			var requests []CreateTaskRequest
			narrationTestTaskAdmission(t, s, db, &requests, model.TaskStatusRunning)
			req := NarrationExportRequest{Kind: kind, Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash}
			if kind == "prompts" {
				req.TargetIDs = []string{"one"}
				req.Instruction = "减少运镜\n保持视线  "
				if _, err = s.ExportNarrationPrompt("owner", d.Episode.ID, req); err == nil {
					t.Fatal("unapproved protected target")
				}
				req.IncludeProtected = true
			}
			export, err := s.ExportNarrationPrompt("owner", d.Episode.ID, req)
			if err != nil {
				t.Fatal(err)
			}
			_, err = s.CreateNarrationTask("owner", d.Episode.ID, NarrationGenerationRequest{Kind: kind, Revision: req.Revision, ExpectedStateHash: d.StateHash, TargetIDs: req.TargetIDs, Instruction: req.Instruction, IncludeProtected: req.IncludeProtected, IdempotencyKey: "online"})
			if err != nil || len(requests) != 1 {
				t.Fatal("unexpected admission", err)
			}
			var input canvasGenerationInput
			if err = json.Unmarshal([]byte(narrationJSON(requests[0].Input)), &input); err != nil {
				t.Fatal(err)
			}
			input.Prompt, err = s.ResolveToolMentionTokens("owner", input.Mode, input.Prompt)
			if err != nil {
				t.Fatal(err)
			}
			chat, err := textChatContent(input)
			if err != nil || chat != export.Prompt || requests[0].Prompt != export.Prompt || !strings.Contains(export.Prompt, "一盏灯\n两扇门") {
				t.Fatal("provider text differs from export", err)
			}
		})
	}
}

func TestNarrationExternalHistoryAndConflicts(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	id := d.Episode.ID
	req := NarrationExportRequest{Kind: "assets", Revision: 1}
	if _, err := s.ExportNarrationPrompt("other", id, req); err == nil {
		t.Fatal("foreign export")
	}
	for i := 0; i < 21; i++ {
		if _, err := s.ExportNarrationPrompt("owner", id, req); err != nil {
			t.Fatal(err)
		}
	}
	history, err := s.NarrationPromptExports("owner", id, "assets")
	if err != nil || len(history) != 20 || history[0].Prompt != "" {
		t.Fatal("history", len(history), err)
	}
	v := history[0]
	if _, err = s.NarrationPromptExport("other", id, v.ID); err == nil {
		t.Fatal("foreign read")
	}
	if _, err = s.NarrationPromptExport("owner", id, v.ID); err != nil {
		t.Fatal(err)
	}
	input := NarrationImportRequest{Text: externalAssets}
	if _, err = s.ImportNarrationResult("other", id, v.ID, input, false); err == nil {
		t.Fatal("foreign import")
	}
	preview, err := s.ImportNarrationResult("owner", id, v.ID, input, false)
	if err != nil {
		t.Fatal(err)
	}
	input.PreviewHash = preview.PreviewHash
	input.Text = `{"assets":[]}`
	if _, err = s.ImportNarrationResult("owner", id, v.ID, input, true); err == nil {
		t.Fatal("changed reply accepted")
	}
	input.Text = externalAssets
	if err = db.Model(&model.NarrationProject{}).Where("id=?", d.Episode.ProjectID).UpdateColumn("style", "已更改").Error; err != nil {
		t.Fatal(err)
	}
	if _, err = s.ImportNarrationResult("owner", id, v.ID, input, true); err == nil {
		t.Fatal("stale import")
	}
	if err = s.repo.DeleteNarrationEpisode("owner", id); err != nil {
		t.Fatal(err)
	}
	var count int64
	if err = db.Model(&model.NarrationPromptExport{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatal("history leaked", err, count)
	}
}
