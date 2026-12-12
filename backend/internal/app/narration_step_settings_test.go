package app

import (
	"archive/zip"
	"bytes"
	"context"
	"strings"
	"testing"
	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
	"yingce/backend/internal/production"
)

func TestNarrationWritingSkillReadsSelectedFileAndReferences(t *testing.T) {
	s, upstream := newDramaTestService(t)
	s.dataDir = t.TempDir()
	if err := upstream.db.Create(&model.User{ID: "narration-writer", Username: "narration-writer", Role: model.UserRoleAdmin, Status: model.UserStatusActive}).Error; err != nil {
		t.Fatal(err)
	}
	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	for path, body := range map[string]string{"SKILL.md": "---\nname: narration-method\ndescription: test\n---\n[方法](references/method.md)", "references/method.md": "镜头必须突出红色信封 NARRATION_SKILL_MARKER"} {
		entry, err := writer.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = entry.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	skill, err := s.InstallSkillUpload("narration-writer", "zip", multipartFileHeader(t, "narration.zip", "application/zip", archive.Bytes()), SkillInstallRequest{Tag: "drama"})
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"assets", "plan", "prompts"} {
		settings := model.NarrationSettings{Skills: map[string]*model.NarrationSkillRef{narrationTextStep(kind): {SkillID: skill.SkillID, Path: "SKILL.md"}}}
		prompt, err := s.narrationWritingPrompt("narration-writer", settings, kind, "保留字幕与时间码", map[string]any{})
		if err != nil || !strings.Contains(prompt, "NARRATION_SKILL_MARKER") || !strings.Contains(prompt, "保留字幕与时间码") {
			t.Fatalf("skill missing for %s: %s %v", kind, prompt, err)
		}
	}
}

func TestNarrationStepSettingsReachTaskAdmission(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	p := narrationTestModels(t, s, d.Episode.ProjectID, 1)
	p.Settings.TextThinking = map[string]string{"bible": "low", "script": "high", "prompt": "medium"}
	for _, step := range []string{"bible", "script", "prompt"} {
		p.Settings.Models[step+"Text"] = model.NarrationModelChoice{Provider: "system", Model: step, Config: map[string]any{"channelId": "test", "model": step}}
	}
	p.Settings.Assets = production.AssetSettings{Mode: "custom", CharacterRatio: "3:4", CharacterPrompt: "角色：{{角色名称}}；{{角色设定}}；{{项目画风}}", Resolution: "2k"}.Normalized()
	if err := s.repo.SaveNarrationProject(p); err != nil {
		t.Fatal(err)
	}
	requests := []CreateTaskRequest{}
	narrationTestTaskAdmission(t, s, db, &requests, model.TaskStatusSucceeded)
	results := []string{
		narrationJSON(NarrationState{Assets: []narration.Asset{{ID: "a1", Kind: "character", Name: "主角", Description: "红衣"}}}),
		narrationJSON(NarrationState{Shots: []narration.Shot{{ID: "s1", CueIDs: []string{"cue-1"}, AssetIDs: []string{"a1"}, StartMs: 0, EndMs: 2700, Action: "推门"}}}),
		`{"shots":[{"id":"s1","videoPrompt":"缓慢推门"}]}`,
	}
	for i, step := range []string{"bible", "script", "prompt"} {
		if err := s.advanceNarrationProjects(context.Background()); err != nil {
			t.Fatal(err)
		}
		if len(requests) != i {
			t.Fatal("unexpected automatic submission")
		}
		if _, err := s.CreateNarrationTask("owner", d.Episode.ID, NarrationGenerationRequest{Revision: d.Episode.Revision, Kind: []string{"assets", "plan", "prompts"}[i], IdempotencyKey: newID(), FillMissing: i == 2}); err != nil {
			t.Fatal(err)
		}
		if len(requests) != i+1 {
			t.Fatalf("stage %s: got %d requests", step, len(requests))
		}
		req := requests[i]
		if req.Model != step || req.Input["textOptions"].(map[string]any)["thinkingLevel"] != p.Settings.TextThinking[step] {
			t.Fatalf("settings missing: %+v", req)
		}
		current, err := s.NarrationEpisode("owner", d.Episode.ID)
		if err != nil {
			t.Fatal(err)
		}
		taskID := current.Tasks[0].TaskID
		if err = db.Model(&model.Task{}).Where("id = ?", taskID).Update("result_json", narrationJSON(map[string]any{"text": results[i]})).Error; err != nil {
			t.Fatal(err)
		}
		if err = s.syncNarrationResults("owner", p.ID); err != nil {
			t.Fatal(err)
		}
		if len(requests) != i+1 {
			t.Fatal("result sync dispatched new work")
		}
		current, err = s.NarrationEpisode("owner", d.Episode.ID)
		if err != nil {
			t.Fatal(err)
		}
		d = current
		if !current.Tasks[0].Applied {
			t.Fatal("successful text result was not adopted")
		}
	}
	if err := s.advanceNarrationProjects(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 3 {
		t.Fatal("automatically submitted images")
	}
	if _, err := s.CreateNarrationTask("owner", d.Episode.ID, NarrationGenerationRequest{Revision: d.Episode.Revision, Kind: "image", TargetID: "a1", IdempotencyKey: newID()}); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 4 || requests[3].Type != "canvas_image" {
		t.Fatalf("image stage: %d", len(requests))
	}
	cfg := requests[3].Input["config"].(map[string]any)
	if cfg["size"] != "3:4" || cfg["imageResolution"] != "2k" || !strings.Contains(requests[3].Prompt, "红衣") {
		t.Fatalf("image settings missing: %+v", requests[3])
	}
}

func TestNarrationRejectsUnknownStepsAndInaccessibleSkills(t *testing.T) {
	s, _ := narrationTestService(t)
	for _, settings := range []model.NarrationSettings{
		{TextThinking: map[string]string{"plan": "high"}},
		{TextThinking: map[string]string{"bible": "invalid"}},
		{Skills: map[string]*model.NarrationSkillRef{"bible": {SkillID: "not-accessible"}}},
	} {
		if err := s.validateNarrationSteps("owner", &settings); err == nil {
			t.Fatal("invalid step settings accepted")
		}
	}
}
