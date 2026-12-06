package app

import (
	"strings"
	"testing"
	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
)

func TestNarrationStoryboardDurationAndPrompt(t *testing.T) {
	s, _ := narrationTestService(t)
	config := map[string]any{"channelId": "test", "model": "video-test", "videoSeconds": 3}
	rules := narrationStoryboard(nil)
	seconds, err := s.narrationRuleVideoSeconds("", config, 2700, &rules)
	if err != nil || seconds != 5 {
		t.Fatalf("auto: %d %v", seconds, err)
	}
	rules.SegmentMode = "fixed"
	rules.SegmentSeconds = 10
	seconds, err = s.narrationRuleVideoSeconds("", config, 2700, &rules)
	if err != nil || seconds != 10 {
		t.Fatalf("fixed: %d %v", seconds, err)
	}
	rules.SegmentSeconds = 6
	if _, err = s.narrationRuleVideoSeconds("", config, 2700, &rules); err == nil {
		t.Fatal("unsupported fixed duration accepted")
	}
	rules.SegmentMode = "range"
	rules.SegmentMinSeconds = 6
	rules.SegmentMaxSeconds = 9
	if _, err = s.narrationRuleVideoSeconds("", config, 2700, &rules); err == nil {
		t.Fatal("unsupported range accepted")
	}
	rules.SegmentMinSeconds = 4
	rules.SegmentMaxSeconds = 5
	if _, err = s.narrationRuleVideoSeconds("", config, 5100, &rules); err == nil {
		t.Fatal("long shot accepted")
	}
	rules.Pacing = "rapid"
	rules.Performance = 9
	rules.CameraMotion = 2
	for _, kind := range []string{"plan", "prompts", "video"} {
		prompt := narrationWorkflowPrompt(model.NarrationSettings{Storyboard: &rules, StoryboardRules: "保留红色信封"}, kind, "原提示")
		for _, want := range []string{"极快", "表演强度9/10", "运镜动感2/10", "保留红色信封", "原提示"} {
			if !strings.Contains(prompt, want) {
				t.Fatalf("%s lacks %s", kind, want)
			}
		}
	}
	rules.TransitionMs = 149
	if validateNarrationStoryboard(&rules) == nil {
		t.Fatal("invalid transition accepted")
	}
}

func TestNarrationStoryboardReachesVideoTask(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	p := narrationTestModels(t, s, d.Episode.ProjectID, 1)
	rules := narrationStoryboard(nil)
	rules.SegmentMode, rules.SegmentSeconds, rules.Performance, rules.CameraMotion = "fixed", 10, 9, 2
	p.Settings.Storyboard = &rules
	p.Settings.StoryboardRules = "保留红色信封"
	if err := s.repo.SaveNarrationProject(p); err != nil {
		t.Fatal(err)
	}
	state := NarrationState{AssetsPrepared: true, Shots: []narration.Shot{{ID: "s1", CueIDs: []string{"cue-1"}, StartMs: 0, EndMs: 2700, Action: "推门", VideoPrompt: "跟拍"}}}
	if err := db.Model(&model.NarrationEpisode{}).Where("id = ?", d.Episode.ID).Update("state_json", narrationJSON(state)).Error; err != nil {
		t.Fatal(err)
	}
	requests := []CreateTaskRequest{}
	narrationTestTaskAdmission(t, s, db, &requests, model.TaskStatusSucceeded)
	if _, err := s.CreateNarrationTask("owner", d.Episode.ID, NarrationGenerationRequest{Revision: 1, Kind: "video", TargetID: "s1", IdempotencyKey: "rules-video"}); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 1 {
		t.Fatalf("requests: %d", len(requests))
	}
	config := requests[0].Input["config"].(map[string]any)
	if config["videoSeconds"] != "10" {
		t.Fatalf("wrong duration: %+v", config)
	}
	for _, want := range []string{"表演强度9/10", "运镜动感2/10", "保留红色信封", "目标画面时长 2.700 秒", "静音"} {
		if !strings.Contains(requests[0].Prompt, want) {
			t.Fatalf("missing %s", want)
		}
	}
}
