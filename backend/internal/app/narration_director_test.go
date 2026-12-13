package app

import (
	"strings"
	"testing"

	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
)

func checkNarrationDirection(t *testing.T, prompt string, required, excluded []string) {
	t.Helper()
	for _, part := range required {
		if !strings.Contains(prompt, part) {
			t.Errorf("missing %q in %s", part, prompt)
		}
	}
	for _, part := range excluded {
		if strings.Contains(prompt, part) {
			t.Errorf("unexpected %q in %s", part, prompt)
		}
	}
}

func TestNarrationDefaultDirectingFilesReachStudioAndWritingTasks(t *testing.T) {
	s, db := newTimelineTaskTestService(t)
	s.dataDir = t.TempDir()
	if err := db.Create(&model.User{ID: "owner", Username: "owner", Role: model.UserRoleUser, Status: model.UserStatusActive}).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.EnsureBuiltinSkills(); err != nil {
		t.Fatal(err)
	}
	p, err := s.SaveNarrationProject("owner", "", NarrationProjectRequest{Name: "小说推广", Style: "水墨动画", AspectRatio: "9:16"})
	if err != nil {
		t.Fatal(err)
	}
	d, err := s.CreateNarrationEpisode("owner", p.ID, NarrationSRTRequest{FileName: "开门.srt", SRT: narrationTestSRT})
	if err != nil {
		t.Fatal(err)
	}
	shots := []narration.Shot{{ID: "s", CueIDs: []string{"cue-1"}, EndMs: 2700, Action: "推开房门", VideoPrompt: "原始底稿"}}
	d, err = s.PatchNarrationEpisode("owner", d.Episode.ID, NarrationPatch{Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, Shots: &shots})
	if err != nil {
		t.Fatal(err)
	}
	for kind, heading := range map[string]string{"assets": "先识别谁在讲", "plan": "逐镜判断是否有人开口", "prompts": "让每段正文能独立执行"} {
		req := NarrationGenerationRequest{Kind: kind}
		if kind == "prompts" {
			req.TargetID = "s" // The editor explicitly chose this protected draft.
		}
		prepared, err := s.prepareNarrationGeneration("owner", p, d.Episode, d.NarrationState, req)
		if err != nil {
			t.Fatal(err)
		}
		checkNarrationDirection(t, prepared.Prompt, []string{heading, "水墨动画"}, []string{"# 影策短剧制作工作流"})
		if kind == "plan" || kind == "prompts" {
			checkNarrationDirection(t, prepared.Prompt, []string{"固定机位", "直接切", "restart", "动作结束即停", "持有者肩后", "手指", "封口"}, []string{"揭示信息可推近", "保留定稿景别和运镜意图"})
		}
	}
	req := NarrationGenerationRequest{Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, TargetID: "s"}
	preview, err := s.PrepareNarrationPromptRewrite("owner", d.Episode.ID, req)
	if err != nil {
		t.Fatal(err)
	}
	checkNarrationDirection(t, preview["prompt"], []string{"让每段正文能独立执行", "完整纯正文", "水墨动画", "9:16", "推开房门", "默认固定机位", "不加切点", "让关键特征真正可见", "cue-1 0.000–2.700"}, []string{"原始底稿", "逐镜判断是否有人开口"})
}

func TestNarrationDirectionWithoutSkillAndAcrossStages(t *testing.T) {
	s, _ := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	p := narrationTestModels(t, s, d.Episode.ProjectID, 1)
	state := NarrationState{AssetsPrepared: true, Assets: []narration.Asset{
		{ID: "a1", Kind: "character", Name: "林晚", Aliases: []string{"小晚"}, Versions: []narration.AssetVersion{{TaskID: "private-task"}}},
	}, Shots: []narration.Shot{
		{ID: "one", Action: "握住门把手", StartMs: 0, EndMs: 1000, AssetIDs: []string{"a1"}},
		{ID: "two", Action: "推开门", StartMs: 1000, EndMs: 2700, AssetIDs: []string{"a1"}},
	}}
	normalizeNarrationShots(&state, d.Cues)
	refreshNarrationReviews(&state, d.Cues)
	before := narrationJSON(state)
	for _, kind := range []string{"assets", "plan", "prompts"} {
		prepared, err := s.prepareNarrationGeneration("owner", p, d.Episode, state, NarrationGenerationRequest{Kind: kind})
		if err != nil {
			t.Fatal(err)
		}
		checkNarrationDirection(t, prepared.Prompt, []string{"叙述者", "第一人称", "我推开门。"}, []string{"private-task", "一个镜头对应一个视频请求"})
		if kind != "assets" {
			checkNarrationDirection(t, prepared.Prompt, []string{"动作最大范围", "头顶、双脚", "发言者反打", "手指握边", "肩后", "信息面", "普通随身物件不抢焦点"}, nil)
		}
		switch kind {
		case "assets":
			checkNarrationDirection(t, prepared.Prompt, []string{"跨集别名", "隐藏身份"}, []string{"握住门把手", "默认固定机位"})
		case "plan":
			checkNarrationDirection(t, prepared.Prompt, []string{"通读整集", "情绪转折", "爽点", "结束状态", "无声嘴型", "小晚", `"videoPrompt":""`, `"camera"`, "2700", "模型档位", "默认固定机位", "直接切镜", "restart"}, []string{`"videoPrompt":"动作`, "返回已有资产"})
		case "prompts":
			checkNarrationDirection(t, prepared.Prompt, []string{"握住门把手", "推开门", "无声嘴型", "心理活动", "内嵌字幕", "完整拍摄正文", "默认固定机位", "不加切点"}, []string{"模型档位", "currentPrompt"})
		}
	}
	if narrationJSON(state) != before {
		t.Fatal("writing changed the source plan")
	}
}

func TestNarrationNewPlanCutsBeforeWritingAndPreparingVideo(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	p := narrationTestModels(t, s, d.Episode.ProjectID, 1)
	p.Settings.VideoContinuity = "scene_tail"
	rules := narrationStoryboard(nil)
	rules.CameraMotion = 10
	p.Settings.Storyboard = &rules
	if err := s.repo.SaveNarrationProject(p); err != nil {
		t.Fatal(err)
	}
	assets := []narration.Asset{{ID: "room", Kind: "scene", Name: "教室"}}
	d, err := s.PatchNarrationEpisode("owner", d.Episode.ID, NarrationPatch{Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, Assets: &assets})
	if err != nil {
		t.Fatal(err)
	}
	plan := NarrationState{Shots: []narration.Shot{
		{ID: "wide", StartMs: 0, EndMs: 1200, CueIDs: []string{"cue-1"}, AssetIDs: []string{"room"}, ShotSize: "中景", Action: "我抬手"},
		{ID: "insert", StartMs: 1200, EndMs: 2700, CueIDs: []string{"cue-1"}, AssetIDs: []string{"room"}, ShotSize: "特写", Action: "手推开门"},
	}}
	requests := []CreateTaskRequest{}
	narrationTestTaskAdmission(t, s, db, &requests, model.TaskStatusSucceeded)
	task, err := s.CreateNarrationTask("owner", d.Episode.ID, NarrationGenerationRequest{Kind: "plan", Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, IdempotencyKey: "plan-cut"})
	if err != nil {
		t.Fatal(err)
	}
	checkNarrationDirection(t, requests[0].Prompt, []string{"运镜动感10/10", "默认固定机位", "重新起幅"}, []string{"运镜从固定到强烈"})
	if err := db.Model(&model.Task{}).Where("id = ?", task.ID).Update("result_json", narrationJSON(map[string]string{"text": narrationJSON(plan)})).Error; err != nil {
		t.Fatal(err)
	}
	d, err = s.ApplyNarrationTask("owner", d.Episode.ID, task.ID, d.Episode.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Shots) != 2 || d.Shots[1].Continuity != "" || d.ContinuityPlan["insert"].Mode != "reframe" || d.Shots[1].StartMs != 1200 || d.Episode.SRT != narrationTestSRT || narrationContinuity(p, d.NarrationState, "insert").previous != nil {
		t.Fatalf("expected independent insert at original cut: %+v", d.Shots)
	}
	writing, err := s.prepareNarrationGeneration("owner", p, d.Episode, d.NarrationState, NarrationGenerationRequest{Kind: "prompts", TargetID: "insert"})
	if err != nil {
		t.Fatal(err)
	}
	checkNarrationDirection(t, writing.Prompt, []string{`"usePreviousFrame":false`, "cue-1 0.000–1.500", "手推开门", "默认固定机位"}, nil)
	preview, err := s.PrepareNarrationStudio("owner", d.Episode.ID, NarrationGenerationRequest{Kind: "video", TargetID: "insert", Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash})
	if err != nil {
		t.Fatal(err)
	}
	if preview.Config["narrationFirstFramePending"] != nil || preview.Config["narrationPredecessor"] != nil {
		t.Fatal("cut should not wait for the previous shot")
	}
	checkNarrationDirection(t, preview.Header, []string{"重新起幅", "单镜连续拍摄", "固定焦距"}, []string{"承接上一段", "段内切点"})
}

func TestNarrationWritingSeparatesCueTimingFromCutsAndKeepsOpening(t *testing.T) {
	p := &model.NarrationProject{Settings: model.NarrationSettings{VideoContinuity: "scene_tail"}}
	cues := []narration.Cue{
		{ID: "previous", StartMs: 0, EndMs: 12000, Text: "前段内容"},
		{ID: "a", StartMs: 11900, EndMs: 12330, Text: "啪"},
		{ID: "b", StartMs: 12330, EndMs: 13216, Text: "立正敬礼"},
		{ID: "c", StartMs: 13216, EndMs: 15400, Text: "老板"},
	}
	state := NarrationState{
		Assets: []narration.Asset{{ID: "field", Kind: "scene", Name: "操场"}},
		Shots: []narration.Shot{
			{ID: "before", EndMs: 12000, CueIDs: []string{"previous"}, AssetIDs: []string{"field"}, ShotSize: "全景"},
			{ID: "salute", StartMs: 12000, EndMs: 14560, CueIDs: []string{"b", "a"}, AssetIDs: []string{"field"}, Frames: []narration.Frame{
				{StartMs: 12000, EndMs: 13500, CueIDs: []string{"a", "b", "c"}, ShotSize: "全景"},
				{StartMs: 13500, EndMs: 14560, CueIDs: []string{"c"}, ShotSize: "近景"},
			}},
		},
	}
	before := narrationJSON(state)
	for _, req := range []NarrationGenerationRequest{{}, {TargetID: "salute"}, {TargetID: "salute", Preview: true}} {
		scope, err := narrationWritingScope(state, req.TargetID)
		if err != nil {
			t.Fatal(err)
		}
		prompt := scope.videoWritingPrompt(p, state, cues, req)
		checkNarrationDirection(t, prompt, []string{
			`"usePreviousFrame":true`, `"cueSeconds":["a 0.000–0.330","b 0.330–1.216","c 1.216–2.560"]`,
			`"cutSeconds":"1.500"`, "老板", "立正敬礼", "字幕边界不是切点",
		}, nil)
		if req.TargetID != "" {
			checkNarrationDirection(t, prompt, []string{`"previousEnd":{"shotSize":"全景"`}, []string{"前段内容", "previous 0.000"})
		}
	}
	if narrationJSON(state) != before {
		t.Fatal("writing changed the saved timeline")
	}
	state.Shots[1].Continuity = "restart"
	timing, _ := narrationWritingTiming(p, state, state.Shots[1], cues, nil)
	if timing.UsePreviousFrame {
		t.Fatal("manual restart retained the previous composition")
	}
}

func TestNarrationPropDirectionOnlyForOnScreenProps(t *testing.T) {
	s, _ := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	p := narrationTestModels(t, s, d.Episode.ProjectID, 1)
	const body = "手指扣住信封边缘，露出封蜡。"
	shot := narration.Shot{ID: "s", EndMs: 2700, ReferenceAssetIDs: &[]string{"letter"}, VideoPrompt: body}
	state := NarrationState{Assets: []narration.Asset{{ID: "letter", Kind: "prop", Name: "信封"}}}
	req := NarrationGenerationRequest{Kind: "video", TargetID: shot.ID, Model: "video-test", Config: p.Settings.Models["video"].Config}
	for _, source := range []string{"reference", "shot", "frame"} {
		current := shot
		switch source {
		case "shot":
			current.AssetIDs = []string{"letter"}
		case "frame":
			current.Frames = []narration.Frame{{EndMs: 2700, AssetIDs: []string{"letter"}}}
		}
		state.Shots = []narration.Shot{current}
		prepared, err := s.prepareNarrationGeneration("owner", p, d.Episode, state, req)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(prepared.Header, "正对待辨认的一面") != (source != "reference") || prepared.Prompt != prepared.Header+"\n\n"+body {
			t.Fatalf("%s: wrong prop direction or changed body: %s", source, prepared.Prompt)
		}
		checkNarrationDirection(t, prepared.Header, []string{"画框和背景边缘保持稳定"}, []string{"cueSeconds", "usePreviousFrame", "嘴型", "手机"})
	}
}

func TestNarrationRewriteUsesOnlyBoundaryFramesAndTargetCues(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	p := narrationTestModels(t, s, d.Episode.ProjectID, 1)
	p.Settings.TextThinking = map[string]string{"prompt": "high"}
	p.Settings.WorldNotes, p.Settings.StoryboardRules = "民国上海", "保持伞柄朝下"
	if err := s.repo.SaveNarrationProject(p); err != nil {
		t.Fatal(err)
	}
	state := NarrationState{AssetsPrepared: true, Assets: []narration.Asset{
		{ID: "person", Name: "林晚", Kind: "character"},
		{ID: "look", Name: "雨衣", Kind: "character", ParentID: "person"},
		{ID: "unused", Name: "无关角色", Kind: "character"},
	}, Shots: []narration.Shot{
		{ID: "before", StartMs: 0, EndMs: 1000, Frames: []narration.Frame{{Action: "不相关的前段动作"}, {Action: "左手收伞"}}, VideoPrompt: "上段旧稿", ResourceID: "unavailable-previous-video"},
		{ID: "target", StartMs: 1000, EndMs: 2000, CueIDs: []string{"cue-2"}, AssetIDs: []string{"look"}, Action: "攥紧伞柄", VideoPrompt: "已保存底稿"},
		{ID: "after", StartMs: 2000, EndMs: 3000, Frames: []narration.Frame{{ImagePrompt: "背向窗台", Action: "揭示秘密", AssetIDs: []string{"unused"}}, {ImagePrompt: "后续房间"}}, VideoPrompt: "下段旧稿"},
	}}
	srt := "1\n00:00:00,000 --> 00:00:01,000\n前段原文\n\n2\n00:00:01,000 --> 00:00:02,000\n我突然有些不安。\n\n3\n00:00:02,000 --> 00:00:03,000\n下段原文"
	if err := db.Model(&model.NarrationEpisode{}).Where("id = ?", d.Episode.ID).Updates(map[string]any{"srt": srt, "duration_ms": 3000, "state_json": narrationJSON(state)}).Error; err != nil {
		t.Fatal(err)
	}
	d, err := s.NarrationEpisode("owner", d.Episode.ID)
	if err != nil {
		t.Fatal(err)
	}
	req := NarrationGenerationRequest{Kind: "prompts", TargetID: "target", Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash}
	normal, err := s.prepareNarrationGeneration("owner", p, d.Episode, state, req)
	if err != nil {
		t.Fatal(err)
	}
	candidate, err := s.PrepareNarrationPromptRewrite("owner", d.Episode.ID, req)
	if err != nil || candidate["thinkingLevel"] != "high" {
		t.Fatalf("candidate: %v %v", candidate, err)
	}
	for _, prompt := range []string{normal.Prompt, candidate["prompt"]} {
		checkNarrationDirection(t, prompt,
			[]string{"左手收伞", "背向窗台", "攥紧伞柄", "我突然有些不安。", "林晚", "雨衣", "民国上海", "保持伞柄朝下", narrationActing},
			[]string{"上段旧稿", "下段旧稿", "前段原文", "下段原文", "不相关的前段动作", "揭示秘密", "后续房间", "无关角色", `"id":"before"`, `"id":"after"`})
	}
	checkNarrationDirection(t, normal.Prompt, []string{"已保存底稿", "完整拍摄正文"}, []string{"currentPrompt"})
	checkNarrationDirection(t, candidate["prompt"], []string{"currentPrompt", "纯正文"}, []string{"已保存底稿", "完整拍摄正文"})
	for _, target := range []string{"", "unknown"} {
		req.TargetID = target
		if _, err := s.PrepareNarrationPromptRewrite("owner", d.Episode.ID, req); err == nil {
			t.Fatal("invalid target accepted")
		}
	}
}

func TestNarrationVideoUsesEditableBodyAndOnlyActualCutTimes(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	p := narrationTestModels(t, s, d.Episode.ProjectID, 1)
	p.Settings.VideoContinuity = "scene_tail"
	if err := s.repo.SaveNarrationProject(p); err != nil {
		t.Fatal(err)
	}
	const body = "林晚推门，门外有人靠近。1.125 秒直接切到她回头的近景。"
	shot := narration.Shot{ID: "one", AssetIDs: []string{"look"}, StartMs: 12000, EndMs: 14700, Action: "快步跑远", ImagePrompt: "旧起幅", Camera: "缓慢推近", VideoPrompt: body, Frames: []narration.Frame{
		{ID: "internal-frame", StartMs: 12000, EndMs: 13125, Movement: "过期的段内提示"},
		{ID: "second", StartMs: 13125, EndMs: 14700, Action: "旧表演"},
	}}
	state := NarrationState{Shots: []narration.Shot{shot}, Assets: []narration.Asset{{ID: "base", Kind: "character", Name: "林晚"}, {ID: "look", Kind: "character", ParentID: "base", Name: "婚服", Description: "红衣"}}}
	if err := db.Model(&model.NarrationEpisode{}).Where("id = ?", d.Episode.ID).Update("state_json", narrationJSON(state)).Error; err != nil {
		t.Fatal(err)
	}
	d, err := s.NarrationEpisode("owner", d.Episode.ID)
	if err != nil {
		t.Fatal(err)
	}
	req := NarrationGenerationRequest{Kind: "video", Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, TargetID: shot.ID, IdempotencyKey: "director"}
	preview, err := s.PrepareNarrationStudio("owner", d.Episode.ID, req)
	if err != nil {
		t.Fatal(err)
	}
	checkNarrationDirection(t, preview.Header, []string{"1.125", "2.700", "重新起幅", "林晚 · 婚服", "无声嘴型", "内嵌字幕", "标题字卡", "水印", "默认固定机位", "直接切镜"},
		[]string{body, "12000", "internal-frame", "旧表演", "过期的段内提示", "快步跑远", "旧起幅", "缓慢推近", "单镜连续拍摄", "模型档位", "承接上一段", "cueIds", "镜头节奏"})
	if preview.Prompt != preview.Header+"\n\n"+body || preview.Config["videoGenerateAudio"] != "false" {
		t.Fatalf("unexpected video request: %+v", preview)
	}
	canvas, err := s.PrepareNarrationCanvasGeneration("owner", d.Episode.ID, "video", shot.ID, d.Episode.Revision)
	if err != nil || canvas.(*narrationPreparedGeneration).Prompt != preview.Prompt {
		t.Fatalf("canvas vs studio: %v %+v", err, canvas)
	}
	requests := []CreateTaskRequest{}
	narrationTestTaskAdmission(t, s, db, &requests, model.TaskStatusSucceeded)
	if _, err := s.CreateNarrationTask("owner", d.Episode.ID, req); err != nil || len(requests) != 1 || requests[0].Prompt != preview.Prompt {
		t.Fatalf("preview vs actual submission: %v %+v", err, requests)
	}
	state.Shots[0].AssetIDs = nil
	state.Shots[0].ReferenceAssetIDs = &[]string{"look"}
	state.Shots[0].VideoPrompt = "窗外雨滴落在玻璃上。"
	req.Model, req.Config = "video-test", p.Settings.Models["video"].Config
	empty, err := s.prepareNarrationGeneration("owner", p, d.Episode, state, req)
	if err != nil || strings.Contains(empty.Prompt, "嘴型") || strings.Contains(empty.Prompt, "交谈") || !strings.Contains(empty.Prompt, "仅作参考") {
		t.Fatalf("empty scene got speech direction: %v %+v", err, empty)
	}
}
