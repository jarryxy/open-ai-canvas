package app

import (
	"reflect"
	"strings"
	"testing"

	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
)

const linkedResult = `{"frames":[{"startMs":0,"endMs":525,"shotSize":"过肩特写","camera":"固定","transition":"cut","imagePrompt":"从人物肩后看完整屏幕","action":"阅读消息","movement":"手指握边","assetIds":["person","room","phone"]},{"startMs":525,"endMs":1700,"shotSize":"近景","camera":"固定","transition":"cut","imagePrompt":"人物面部","action":"抬眼","movement":"停住视线","assetIds":["person","room"]}],"videoPrompt":"先从肩后看清手机屏幕，0.525 秒直接切面部近景。"}`

func TestNarrationRewriteLocksAndReferenceOrder(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	narrationTestModels(t, s, d.Episode.ProjectID, 1)
	for _, id := range []string{"photo", "set"} {
		if err := db.Create(&model.Resource{UserID: "owner", ID: id, Kind: "image", MimeType: "image/png", Status: model.ResourceStatusReady}).Error; err != nil {
			t.Fatal(err)
		}
	}
	assets := []narration.Asset{{ID: "actor", Kind: "character", Name: "林晚", ResourceID: "photo"}, {ID: "room", Kind: "scene", Name: "门前", ResourceID: "set"}}
	shots := []narration.Shot{{ID: "s", EndMs: 2700, AssetIDs: []string{"actor", "room"}, CueIDs: []string{"cue-1"}, Action: "推门", VideoPrompt: "原稿"}}
	d, err := s.PatchNarrationEpisode("owner", d.Episode.ID, NarrationPatch{Revision: d.Episode.Revision, Assets: &assets, Shots: &shots})
	if err != nil {
		t.Fatal(err)
	}
	id := d.Episode.ID
	video, err := s.PrepareNarrationStudio("owner", id, NarrationGenerationRequest{Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, Kind: "video", TargetID: "s"})
	if err != nil {
		t.Fatal(err)
	}
	if len(video.References) == 0 {
		t.Fatal("reference fixture is empty")
	}
	body := "固定近景，参考图1中的林晚推开门。"
	r := &NarrationRewrite{Mode: "prompt", TargetID: "s", Candidate: body, Video: video.Choice, ReferenceIDs: []string{"room"}}
	req := NarrationPatch{Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, Rewrite: r}
	if _, err = s.PreviewNarrationRewrite("owner", id, req); err == nil || !strings.Contains(err.Error(), "参考图顺序") {
		t.Fatalf("incorrectly accepted renumbered reference: %v", err)
	}
	r.ReferenceIDs = nil
	for _, ref := range video.References {
		r.ReferenceIDs = append(r.ReferenceIDs, ref.(map[string]any)["id"].(string))
	}
	task := &model.Task{ID: "pending-video", UserID: "owner", Status: model.TaskStatusRunning}
	if err = db.Create(task).Error; err != nil {
		t.Fatal(err)
	}
	binding := &model.NarrationTask{ID: "link", TaskID: task.ID, EpisodeID: id, RequestKey: "pending", Kind: "video", TargetID: "s", Revision: d.Episode.Revision}
	if err = db.Create(binding).Error; err != nil {
		t.Fatal(err)
	}
	if _, err = s.PreviewNarrationRewrite("owner", id, req); err != nil {
		t.Fatal(err)
	}
	if _, err = s.PatchNarrationEpisode("owner", id, req); err == nil || !strings.Contains(err.Error(), "待写入") {
		t.Fatalf("adoption must wait for pending write: %v", err)
	}
	if err = db.Model(task).Update("status", model.TaskStatusFailed).Error; err != nil {
		t.Fatal(err)
	}
	got, err := s.PatchNarrationEpisode("owner", id, req)
	if err != nil {
		t.Fatal(err)
	}
	want := d.Shots[0]
	want.VideoPrompt = body
	if !reflect.DeepEqual(narration.WithoutReview(got.Shots[0]), narration.WithoutReview(want)) || got.Shots[0].PromptSource != "rewrite" || got.Shots[0].PreviousPrompt != "原稿" {
		t.Fatalf("prompt-only modified shot fields: %+v", got.Shots[0])
	}
}

func TestNarrationRewritePreviewAdoptionAndNextVideo(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	p := narrationTestModels(t, s, d.Episode.ProjectID, 1)
	p.Settings.VideoContinuity = "scene_tail"
	p.Settings.TextThinking = map[string]string{"prompt": "high"}
	if err := s.repo.SaveNarrationProject(p); err != nil {
		t.Fatal(err)
	}
	assets := []narration.Asset{{ID: "room", Name: "教室", Kind: "scene"}, {ID: "person", Name: "小张", Kind: "character"}, {ID: "phone", Name: "手机", Kind: "prop"}, {ID: "other", Kind: "character", Name: "另一个人"}}
	shots := []narration.Shot{
		{ID: "before", EndMs: 400, Action: "从左侧进门", ShotSize: "全景", CueIDs: []string{"cue-1"}, AssetIDs: []string{"room"}, ResourceID: "prior"},
		{ID: "edit", StartMs: 400, EndMs: 2100, Action: "低头", ShotSize: "全景", Camera: "慢推", CueIDs: []string{"cue-1"}, AssetIDs: []string{"person", "room"}, ResourceID: "adopted", SourceInMs: 118, VideoPrompt: "旧正文"},
		{ID: "next", StartMs: 2100, EndMs: 2700, Action: "离开", ImagePrompt: "走到窗前", CueIDs: []string{"cue-1"}, AssetIDs: []string{"room"}, ResourceID: "next-video", Continuity: "scene_tail"},
	}
	for _, shot := range shots {
		if err := db.Create(&model.Resource{UserID: "owner", ID: shot.ResourceID, Kind: "video", Status: model.ResourceStatusReady, DurationMs: 4000}).Error; err != nil {
			t.Fatal(err)
		}
	}
	// Start with three already-adopted takes, including the scene-tail successor.
	state := NarrationState{Assets: assets, Shots: shots, AssetsPrepared: true}
	if err := s.recordNarrationVideoTakes("owner", NarrationState{}, &state, "uploaded", ""); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(d.Episode).Update("state_json", narrationJSON(state)).Error; err != nil {
		t.Fatal(err)
	}
	d, err := s.NarrationEpisode("owner", d.Episode.ID)
	if err != nil {
		t.Fatal(err)
	}
	id := d.Episode.ID
	for _, mode := range []string{"smart", "redesign", "prompt"} {
		prep, err := s.PrepareNarrationPromptRewrite("owner", id, NarrationGenerationRequest{Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, RewriteMode: mode, TargetID: "edit"})
		if err != nil {
			t.Fatal(err)
		}
		if prep["thinkingLevel"] != "high" {
			t.Fatal("wrong thinking level")
		}
		if mode == "prompt" {
			checkNarrationDirection(t, prep["prompt"], []string{"完整纯正文"}, []string{"重新设计本段镜头"})
			continue
		}
		checkNarrationDirection(t, prep["prompt"], []string{map[string]string{"smart": "智能联动修改", "redesign": "重新设计本段镜头"}[mode], "1700 毫秒", "从左侧进门", "走到窗前", "手机", "固定机位", "手指", `"movement"`}, []string{"完整纯正文", "不重新拆镜", "另一个人", "旧正文", "next-video", "adopted"})
	}
	req := NarrationPatch{Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, Rewrite: &NarrationRewrite{TargetID: "edit", Mode: "smart", Candidate: linkedResult}}
	preview, err := s.PreviewNarrationRewrite("owner", id, req)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Frames) != 2 || preview.Frames[0].EndMs != 925 || !preview.AssetsStale || preview.Continuity != "restart" || preview.ResourceID != "adopted" || preview.SourceInMs != 118 {
		t.Fatalf("incorrect preview: %+v", preview)
	}
	current, err := s.NarrationEpisode("owner", id)
	if err != nil || current.StateHash != d.StateHash || len(current.Tasks) != 0 {
		t.Fatal("preview persisted or submitted a task")
	}
	if _, err = s.PreviewNarrationRewrite("other", id, req); err == nil {
		t.Fatal("foreign preview accepted")
	}
	bad := req
	bad.Shots = &shots
	if _, err = s.PreviewNarrationRewrite("owner", id, bad); err == nil {
		t.Fatal("mixed preview accepted")
	}
	if _, err = s.PatchNarrationEpisode("owner", id, bad); err == nil {
		t.Fatal("mixed patch accepted")
	}
	bad = req
	bad.ExpectedStateHash = ""
	if _, err = s.PatchNarrationEpisode("owner", id, bad); err == nil {
		t.Fatal("missing hash accepted")
	}
	for _, invalid := range []string{strings.Replace(linkedResult, "1700", "1701", 1), strings.Replace(linkedResult, "手机屏幕", "参考图9", 1), strings.Replace(linkedResult, "person", "other", 1)} {
		bad = req
		bad.Rewrite = &NarrationRewrite{TargetID: "edit", Mode: "redesign", Candidate: invalid}
		if _, err = s.PatchNarrationEpisode("owner", id, bad); err == nil {
			t.Fatal("adoption bypassed validation")
		}
	}
	after, err := s.PatchNarrationEpisode("owner", id, req)
	if err != nil {
		t.Fatal(err)
	}
	if after.Episode.Revision != d.Episode.Revision+1 || after.Episode.SRT != d.Episode.SRT || !reflect.DeepEqual(after.Shots[0], d.Shots[0]) || !reflect.DeepEqual(after.Shots[2], d.Shots[2]) || !reflect.DeepEqual(after.Shots[1], *preview) || !reflect.DeepEqual(after.VideoTakes, d.VideoTakes) {
		t.Fatalf("adoption changed neighbors, preview or history: %+v", after.Shots)
	}
	if _, err = s.PatchNarrationEpisode("owner", id, req); err == nil {
		t.Fatal("replayed old candidate")
	}
	actual, err := s.PrepareNarrationStudio("owner", id, NarrationGenerationRequest{Revision: after.Episode.Revision, ExpectedStateHash: after.StateHash, TargetID: "edit", Kind: "video"})
	if err != nil {
		t.Fatal(err)
	}
	checkNarrationDirection(t, actual.Prompt, []string{"0.525", "手机", "面部近景"}, []string{"慢推", "旧正文", `"frames"`})
}
