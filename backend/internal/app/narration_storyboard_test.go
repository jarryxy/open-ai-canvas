package app

import (
	"fmt"
	"strings"
	"testing"
	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
)

func TestNarrationStoryboardDurationAndPrompt(t *testing.T) {
	s, _ := narrationTestService(t)
	config := map[string]any{"channelId": "test", "model": "video-test", "videoSeconds": 3}
	rules := narrationStoryboard(nil)
	if rules.CameraMotion != 2 || rules.Transition != "cut" {
		t.Fatalf("unexpected default camera: %+v", rules)
	}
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
		for _, want := range []string{"表演强度9/10", "运镜动感2/10", "保留红色信封", "原提示", "默认固定机位", "不推近、不拉远、不变焦", "动作结束即停"} {
			if !strings.Contains(prompt, want) {
				t.Fatalf("%s lacks %s", kind, want)
			}
		}
		if strings.Contains(prompt, "极快") != (kind != "video") || strings.Contains(prompt, "模型档位") != (kind == "plan") {
			t.Fatalf("wrong stage for pacing or scheduling: %s %s", kind, prompt)
		}
	}
	rules.TransitionMs = 149
	if validateNarrationStoryboard(&rules) == nil {
		t.Fatal("invalid transition accepted")
	}
}

func TestNarrationCutBetweenPlannedFramings(t *testing.T) {
	for _, tc := range []struct {
		name, prev, next, mode, want string
	}{
		{"salute", "近景", "全景", "", "restart"},
		{"phone", "中景", "特写", "", "restart"},
		{"same", " 中景", "中景 ", "", ""},
		{"descriptive", "陈浩近景", "侧脸近景", "", ""},
		{"boundary", "双人全景转中景", "中景转近景", "", ""},
		{"mediumClose", "双人中近景", "双人中景", "", "restart"},
		{"unrecognized", "平视", "近景", "", ""},
		{"unknown", "", "近景", "", ""},
		{"reverse", "近景", "近景", "restart", "restart"},
		{"sameScaleReverse", "过肩中近景", "服务员反打中近景", "", "restart"},
		{"stayOnSpeaker", "服务员反打中近景", "服务员反打中近景", "", ""},
		{"returnFromReverse", "服务员反打中近景", "陈浩中近景", "", "restart"},
		{"detailChange", "面部特写", "手机与手部特写", "", "restart"},
		{"keepDetail", "手机与手部特写", "手机与手部特写", "", ""},
		{"explicitDetail", "面部特写", "信封特写", "scene_tail", "scene_tail"},
		{"explicit", "近景", "全景", "scene_tail", "scene_tail"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			shots := []narration.Shot{
				{ShotSize: "段首", Frames: []narration.Frame{{ShotSize: "全景"}, {ShotSize: tc.prev}}},
				{ShotSize: "段尾", Frames: []narration.Frame{{ShotSize: tc.next}, {ShotSize: "特写"}}, Continuity: tc.mode},
			}
			shots[0].SceneIDs = []string{"room"}
			shots[1].SceneIDs = []string{"room"}
			decision := narrationDecideAt(NarrationState{Shots: shots}, 1, firstNonEmpty(tc.mode, "scene_tail"))
			if decision.Mode != firstNonEmpty(tc.want, "scene_tail") || shots[1].Continuity != tc.mode {
				t.Fatalf("unexpected cut: %+v", shots)
			}
		})
	}
}

func TestNarrationCameraCutOnlyUsesBoundaryLabels(t *testing.T) {
	shots := []narration.Shot{
		{ShotSize: "全景", Frames: []narration.Frame{{Camera: "反打"}, {ShotSize: "近景", Camera: "固定"}}},
		{ShotSize: "全景", Frames: []narration.Frame{{ShotSize: "近景", Camera: "固定反打"}, {ShotSize: "近景", Camera: "反打"}}},
		{ShotSize: "近景", Camera: "固定机位，反打"},
		{ShotSize: "近景", Camera: "固定"},
		{ShotSize: "近景", Camera: "固定，不做反打", Action: "手指插入口袋", ImagePrompt: "后续才反打"},
	}
	for i, want := range []string{"", "reframe", "match", "reframe", "match"} {
		if i == 0 {
			continue
		}
		if got := narrationBoundaryLink(narrationBoundaryFrame(shots[i-1], true), narrationBoundaryFrame(shots[i], false), nil); got != want {
			t.Errorf("shot %d: got %q, want %q", i, got, want)
		}
	}
}

func TestNarrationCardSecondsMatchPreparation(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	narrationTestModels(t, s, d.Episode.ProjectID, 1)
	video := dramaVideoFixture()
	video.Duration = VideoDurationConfig{Selection: "range", Min: 4, Max: 30, Step: 1, Default: 15}
	if err := db.Model(&model.ChannelModel{}).Where("id = ?", "narration-video").Update("capability_config_json", narrationJSON(ModelCapabilityConfig{Version: 1, Video: &video})).Error; err != nil {
		t.Fatal(err)
	}
	state := NarrationState{Shots: []narration.Shot{{ID: "a", EndMs: 3400, VideoPrompt: "开门"}, {ID: "b", StartMs: 3400, EndMs: 10600, VideoPrompt: "进屋"}}}
	if err := db.Model(d.Episode).Update("state_json", narrationJSON(state)).Error; err != nil {
		t.Fatal(err)
	}
	d, err := s.NarrationEpisode("owner", d.Episode.ID)
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]int64{"a": 4, "b": 8} {
		preview, err := s.PrepareNarrationStudio("owner", d.Episode.ID, NarrationGenerationRequest{Kind: "video", Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, TargetID: id})
		if err != nil {
			t.Fatal(err)
		}
		if d.VideoRequestSeconds[id] != want || preview.Config["videoSeconds"] != fmt.Sprint(want) {
			t.Fatalf("card %v / preview %v", d.VideoRequestSeconds, preview.Config)
		}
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
