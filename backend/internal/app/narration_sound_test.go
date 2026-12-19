package app

import (
	"context"
	"strings"
	"testing"

	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
)

func TestNarrationSoundSettingsAndWriting(t *testing.T) {
	s, db := newTimelineTaskTestService(t)
	s.dataDir = t.TempDir()
	if err := db.Create(&model.User{ID: "owner", Username: "owner", Role: model.UserRoleUser, Status: model.UserStatusActive}).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.EnsureBuiltinSkills(); err != nil {
		t.Fatal(err)
	}
	p, err := s.SaveNarrationProject("owner", "", NarrationProjectRequest{Name: "声音测试"})
	if err != nil || p.Settings.SoundMode != narrationSilent {
		t.Fatalf("new project: %v %v", p, err)
	}
	d, err := s.CreateNarrationEpisode("owner", p.ID, NarrationSRTRequest{FileName: "开门.srt", SRT: narrationTestSRT})
	if err != nil {
		t.Fatal(err)
	}
	shots := []narration.Shot{{ID: "s", CueIDs: []string{"cue-1"}, EndMs: 2700, Action: "推开房门", VideoPrompt: "保留的旧稿"}}
	d, err = s.PatchNarrationEpisode("owner", d.Episode.ID, NarrationPatch{Revision: d.Episode.Revision, Shots: &shots})
	if err != nil {
		t.Fatal(err)
	}
	settings := p.Settings
	settings.SoundMode = narrationAudible
	saved, err := s.SaveNarrationSettings("owner", p.ID, NarrationSettingsRequest{ExpectedRevision: p.Revision, Settings: settings})
	if err != nil {
		t.Fatal(err)
	}
	p, err = s.narrationOwnedProject("owner", p.ID)
	if err != nil || saved.Project.Settings.SoundMode != narrationAudible || p.Settings.SoundMode != narrationAudible {
		t.Fatal("mode not saved", err)
	}
	unchanged, err := s.NarrationEpisode("owner", d.Episode.ID)
	if err != nil || unchanged.StateHash != d.StateHash || unchanged.Episode.SRT != d.Episode.SRT || unchanged.Episode.Revision != d.Episode.Revision {
		t.Fatal("switch edited episode", err)
	}
	for _, kind := range []string{"assets", "plan", "prompts"} {
		step := narrationTextStep(kind)
		ref := p.Settings.Skills[step]
		if ref == nil || ref.SkillID != narrationAudioSkill || ref.Path != narrationSkillPaths[step] {
			t.Fatalf("wrong %s skill: %+v", step, ref)
		}
		req := NarrationGenerationRequest{Kind: kind}
		if kind == "prompts" {
			req.TargetID = "s"
		}
		result, err := s.prepareNarrationGeneration("owner", p, d.Episode, d.NarrationState, req)
		if err != nil {
			t.Fatal(err)
		}
		checkNarrationDirection(t, result.Prompt, []string{"作品声音模式为有声", "解说配音、角色对白与现场声音"}, []string{"生成静音剧情画面", "做无声嘴型"})
		if kind != "assets" {
			checkNarrationDirection(t, result.Prompt, []string{"对时、审片与交付", "不编造对白", "现场环境音"}, nil)
		}
	}
	for _, mode := range []string{"prompt", "smart", "redesign"} {
		result, err := s.PrepareNarrationPromptRewrite("owner", d.Episode.ID, NarrationGenerationRequest{Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, TargetID: "s", RewriteMode: mode})
		if err != nil {
			t.Fatal(mode, err)
		}
		checkNarrationDirection(t, result["prompt"], []string{"生成有声剧情画面", "口型同步", "对时、审片与交付"}, []string{"生成静音剧情画面", "无声嘴型"})
	}
	settings = p.Settings
	settings.SoundMode = narrationSilent
	settings.Skills["script"] = nil
	settings.Skills["bible"] = &model.NarrationSkillRef{SkillID: narrationAudioSkill, Path: "references/voice-and-sound.md"}
	applyNarrationSound(&settings, narrationAudible)
	if settings.Skills["script"] != nil || settings.Skills["bible"].Path != "references/voice-and-sound.md" || settings.Skills["prompt"].SkillID != narrationSilentSkill {
		t.Fatal("overwrote cleared or custom choice")
	}
	settings.SoundMode = "other"
	if validateNarrationWorkflow(&settings) == nil {
		t.Fatal("invalid mode accepted")
	}
}

func TestNarrationSoundVideoPreviewSubmissionAndVoices(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	p := narrationTestModels(t, s, d.Episode.ProjectID, 2)
	p.Settings.SoundMode = narrationAudible
	if err := s.repo.SaveNarrationProject(p); err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.VoiceProfile{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.VoiceProfile{ID: "profile", UserID: "owner", SampleResourceID: "voice", Status: "active"}).Error; err != nil {
		t.Fatal(err)
	}
	for _, r := range []model.Resource{
		{ID: "voice", Kind: "audio", DurationMs: 3000, MimeType: "audio/wav"},
		{ID: "photo", Kind: "image", MimeType: "image/png"},
		{ID: "narrator", Kind: "audio", MimeType: "audio/wav"},
	} {
		r.UserID, r.Status = "owner", model.ResourceStatusReady
		if err := db.Create(&r).Error; err != nil {
			t.Fatal(err)
		}
	}
	video := dramaVideoFixture()
	video.References.MaxAudios = 1
	saveCapability := func() {
		t.Helper()
		if err := db.Model(&model.ChannelModel{}).Where("id=?", "narration-video").UpdateColumn("capability_config_json", narrationJSON(ModelCapabilityConfig{Version: 1, Video: &video})).Error; err != nil {
			t.Fatal(err)
		}
	}
	saveCapability()
	state := NarrationState{AssetsPrepared: true, Assets: []narration.Asset{
		{ID: "base", Kind: "character", Name: "林晚", VoiceInstructions: "柔和低沉", VoiceProfileID: "profile", VoiceSampleResourceID: "voice"},
		{ID: "look", Kind: "character", Name: "婚服", ParentID: "base", ResourceID: "photo"},
	}, Shots: []narration.Shot{{ID: "s", AssetIDs: []string{"look"}, CueIDs: []string{"cue-1"}, EndMs: 2700, Action: "推开房门", VideoPrompt: "林晚低声说：“你怎么不早点告诉我这件事，我一直在等你。”门被推开，门轴吱呀。"}}, Cut: map[string]any{"audioResourceId": "narrator"}}
	if err := db.Model(d.Episode).UpdateColumn("state_json", narrationJSON(state)).Error; err != nil {
		t.Fatal(err)
	}
	d, err := s.NarrationEpisode("owner", d.Episode.ID)
	if err != nil {
		t.Fatal(err)
	}
	req := NarrationGenerationRequest{Kind: "video", Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, TargetID: "s", IdempotencyKey: "audio-shot", UseCurrentPrompt: true}
	preview, err := s.PrepareNarrationStudio("owner", d.Episode.ID, req)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Config["videoGenerateAudio"] != "true" || preview.Config["videoSeconds"] != "10" || d.VideoRequestSeconds["s"] != 10 || d.Shots[0].EndMs != 2700 || len(preview.References) != 1 || len(preview.ReferenceAudios) != 1 {
		t.Fatalf("wrong preview: %+v", preview)
	}
	checkNarrationDirection(t, preview.Header, []string{"生成有声剧情画面", "柔和低沉", "参考音频1", "林晚", "惊叫"}, []string{"无声嘴型", "生成静音", "我推开门。"})
	canvas, err := s.PrepareNarrationCanvasGeneration("owner", d.Episode.ID, "video", "s", d.Episode.Revision)
	if err != nil || canvas.(*narrationPreparedGeneration).Prompt != preview.Prompt {
		t.Fatal("canvas request mismatch", err)
	}
	var calls []CreateTaskRequest
	narrationTestTaskAdmission(t, s, db, &calls, model.TaskStatusRunning)
	req.ExpectedSoundMode = narrationSilent
	if _, err := s.CreateNarrationTask("owner", d.Episode.ID, req); err == nil || !strings.Contains(err.Error(), "声音模式已改变") || len(calls) > 0 {
		t.Fatal("accepted a stale preview", err)
	}
	req.ExpectedSoundMode = narrationAudible
	if _, err := s.CreateNarrationTask("owner", d.Episode.ID, req); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 || calls[0].Prompt != preview.Prompt || calls[0].Input["config"].(map[string]any)["videoGenerateAudio"] != "true" || !strings.Contains(narrationJSON(calls[0].Input["referenceAudios"]), "resource:voice") || strings.Contains(narrationJSON(calls[0].Input), "narrator") {
		t.Fatalf("wrong task: %+v", calls)
	}
	intent := ModelRequestIntentFromTaskInput(calls[0].Input, calls[0].Type, calls[0].Operation)
	price := skuSelectorForIntent(intent)
	if intent.Inputs["audio"] != 1 || intent.Inputs["image"] != 1 || price["videoGenerateAudio"] != "true" || price["videoSeconds"] != "10" {
		t.Fatalf("wrong billing inputs: %+v %+v", intent, price)
	}
	video.References.MaxAudios = 0
	saveCapability()
	preview, err = s.PrepareNarrationStudio("owner", d.Episode.ID, req)
	if err != nil || len(preview.ReferenceAudios) != 0 || !strings.Contains(preview.Header, "柔和低沉") {
		t.Fatal("unsupported voice fallback", err)
	}
	video.GenerateAudio = VideoBooleanConfig{}
	saveCapability()
	if _, err = s.PrepareNarrationStudio("owner", d.Episode.ID, req); err == nil || !strings.Contains(err.Error(), "不支持有声") {
		t.Fatal("unsupported model", err)
	}
	req.IdempotencyKey = "unsupported"
	if _, err = s.CreateNarrationTask("owner", d.Episode.ID, req); err == nil || len(calls) != 1 {
		t.Fatal("charged unsupported request", err)
	}
	if _, err = s.QueueNarrationVideos("owner", d.Episode.ID, NarrationVideoBatchRequest{Revision: d.Episode.Revision, ExpectedRevision: p.Revision, ExpectedStateHash: d.StateHash, TargetIDs: []string{"s"}}); err == nil || !strings.Contains(err.Error(), "不支持有声") {
		t.Fatal("queued unsupported model", err)
	}
}

func TestNarrationSoundQueueSnapshotAndRetry(t *testing.T) {
	for _, start := range []string{narrationSilent, narrationAudible} {
		t.Run(start, func(t *testing.T) {
			s, db := narrationTestService(t)
			d := narrationTestEpisode(t, s)
			p := narrationTestModels(t, s, d.Episode.ProjectID, 1)
			p.Settings.SoundMode = start
			if err := s.repo.SaveNarrationProject(p); err != nil {
				t.Fatal(err)
			}
			shots := []narration.Shot{{ID: "s", EndMs: 2700, CueIDs: []string{"cue-1"}, Action: "推门", VideoPrompt: "开门后停步"}}
			d, err := s.PatchNarrationEpisode("owner", d.Episode.ID, NarrationPatch{Revision: 1, Shots: &shots})
			if err != nil {
				t.Fatal(err)
			}
			_, err = s.QueueNarrationVideos("owner", d.Episode.ID, NarrationVideoBatchRequest{Revision: d.Episode.Revision, ExpectedRevision: p.Revision, ExpectedStateHash: d.StateHash, TargetIDs: []string{"s"}})
			if err != nil {
				t.Fatal(err)
			}
			p, err = s.narrationOwnedProject("owner", p.ID)
			if err != nil {
				t.Fatal(err)
			}
			p.Settings.SoundMode = narrationAudible
			want := "false"
			if start == narrationAudible {
				p.Settings.SoundMode = narrationSilent
				want = "true"
			}
			if err = s.repo.SaveNarrationProject(p); err != nil {
				t.Fatal(err)
			}
			var calls []CreateTaskRequest
			narrationTestTaskAdmission(t, s, db, &calls, model.TaskStatusRunning)
			dispatch := func(n int) {
				t.Helper()
				if err := s.advanceNarrationProject(context.Background(), "owner", p.ID); err != nil {
					t.Fatal(err)
				}
				if len(calls) != n || calls[n-1].Input["config"].(map[string]any)["videoGenerateAudio"] != want || calls[n-1].Input["narrationSoundMode"] != start {
					t.Fatalf("wrong mode at dispatch %d: %+v", n, calls)
				}
			}
			dispatch(1)
			raw := narrationJSON(calls[0].Input)
			if strings.Contains(publicTaskInputJSON(raw), "narrationSoundMode") || strings.Contains(publicTaskInputJSON(compactTaskInputJSON(raw, true)), "channelId") {
				t.Fatal("internal snapshot leaked")
			}
			p, err = s.narrationOwnedProject("owner", p.ID)
			if err != nil {
				t.Fatal(err)
			}
			delete(p.Settings.Models, "video")
			if err = s.repo.SaveNarrationProject(p); err != nil {
				t.Fatal(err)
			}
			if err = db.Model(&model.Task{}).Where("status=?", "running").Updates(map[string]any{"status": "failed", "input_json": compactTaskInputJSON(raw, true)}).Error; err != nil {
				t.Fatal(err)
			}
			wb, err := s.NarrationWorkbench("owner", p.ID)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = s.RetryFailedNarration("owner", p.ID, NarrationRunRequest{ExpectedRevision: wb.Project.Revision, Scope: "videos"}); err != nil {
				t.Fatal(err)
			}
			dispatch(2)
		})
	}
}

func TestNarrationSoundDurationAndConflict(t *testing.T) {
	selector := narrationDurationSelector(func(minimum int64) (int64, error) {
		return channelNarrationSeconds(dramaVideoFixture().Duration, minimum)
	})
	shot := narration.Shot{EndMs: 2700, VideoPrompt: "林晚低声说：“你怎么不早点告诉我这件事，我一直在等你。”"}
	rules := narrationStoryboard(nil)
	settings := model.NarrationSettings{SoundMode: narrationAudible, Storyboard: &rules}
	check := func(want int64) {
		t.Helper()
		got, err := selector.forVideo(shot, settings)
		if err != nil || got != want {
			t.Fatal(got, err)
		}
	}
	check(10)
	rules.SegmentMode = "fixed"
	rules.SegmentSeconds = 5
	check(5)
	if narrationDialogueWarning(narrationAudible, shot, 5) == "" || narrationDialogueWarning(narrationSilent, shot, 5) != "" || narrationDialogueWarning(narrationAudible, shot, 10) != "" {
		t.Fatal("dialogue warning must respect the selected mode and duration")
	}
	rules.SegmentMode = "range"
	rules.SegmentMaxSeconds = 5
	check(5)
	rules.SegmentMode = "auto"
	settings.SoundMode = narrationSilent
	check(5)
	if narrationSoundConflict(narrationAudible, "生成静音剧情画面，不生成人声") == "" || narrationSoundConflict(narrationSilent, "完整保留现场环境音、动作音效") == "" {
		t.Fatal("missed incompatible prompt")
	}
	settings.SoundMode = narrationAudible
	shot.VideoPrompt = "房门无声打开，远处传来一声惊叫，无对白。"
	if narrationSoundConflict(narrationAudible, shot.VideoPrompt) != "" || narrationDialogueMs(shot.VideoPrompt) != 0 {
		t.Fatal("invented dialogue")
	}
	check(5)
}

func TestNarrationSoundOnlyExplicitSpeakers(t *testing.T) {
	pool := map[string]narration.Asset{
		"listener": {ID: "listener", Kind: "character", Name: "林舟"},
		"speaker":  {ID: "speaker", Kind: "character", Name: "林晚", Aliases: []string{"小晚"}},
		"look":     {ID: "look", Kind: "character", ParentID: "speaker", Name: "婚服"},
	}
	shot := narration.Shot{AssetIDs: []string{"listener", "look"}, VideoPrompt: "林舟沉默。@[小晚]对林舟低声说：“开门。”她又喊“快！”"}
	got := narrationSpeakers(shot, pool)
	if len(got) != 1 || got[0].ID != "speaker" || narrationDialogueMs(shot.VideoPrompt) != 2750 {
		t.Fatal(got, narrationDialogueMs(shot.VideoPrompt))
	}
	shot.VideoPrompt += "林舟答道：「等一下。」"
	if got = narrationSpeakers(shot, pool); len(got) != 2 || got[0].ID != "speaker" || got[1].ID != "listener" {
		t.Fatal("wrong speaker order", got)
	}
	shot.VideoPrompt = "屏幕显示：“开门”。林晚心想：“再等等。”此时旁白：“后来呢？”"
	if len(narrationSpeakers(shot, pool)) != 0 || narrationDialogueMs(shot.VideoPrompt) != 0 {
		t.Fatal("read silent text")
	}
	for _, prompt := range []string{"保留现场布局，不生成音效。", "林晚做无声嘴型说：“开门。”全程静音。", "不要加入角色对白。"} {
		if narrationSoundConflict(narrationSilent, prompt) != "" {
			t.Fatal("false conflict", prompt)
		}
	}
	if narrationSoundConflict(narrationAudible, "不要全程静音，保留现场声。") != "" {
		t.Fatal("negated instruction")
	}
}
