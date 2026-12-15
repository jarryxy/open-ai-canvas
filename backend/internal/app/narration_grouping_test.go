package app

import (
	"context"
	"strings"
	"testing"
	"unicode/utf8"

	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
)

func TestNarrationPlanGroupingRespectsTaskStrategy(t *testing.T) {
	for _, tc := range []struct {
		strategy string
		count    int
	}{{"independent", 3}, {"smart", 2}, {"prefer", 1}} {
		t.Run(tc.strategy, func(t *testing.T) {
			s, db := narrationTestService(t)
			d := narrationTestEpisode(t, s)
			p := narrationTestModels(t, s, d.Episode.ProjectID, 1)
			rules := narrationStoryboard(nil)
			rules.GenerationStrategy = tc.strategy
			p.Settings.Storyboard = &rules
			if err := s.repo.SaveNarrationProject(p); err != nil {
				t.Fatal(err)
			}
			assets := []narration.Asset{{ID: "room", Kind: "scene", Name: "教室"}, {ID: "actor", Kind: "character", Name: "小雨"}}
			d, err := s.PatchNarrationEpisode("owner", d.Episode.ID, NarrationPatch{Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, Assets: &assets})
			if err != nil {
				t.Fatal(err)
			}
			var requests []CreateTaskRequest
			narrationTestTaskAdmission(t, s, db, &requests, model.TaskStatusSucceeded)
			task, err := s.CreateNarrationTask("owner", d.Episode.ID, NarrationGenerationRequest{Kind: "plan", Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, IdempotencyKey: "grouping"})
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(requests[0].Prompt, "groupId") {
				t.Fatal("grouping guidance missing")
			}
			plan := `{"shots":[
 {"id":"a","action":"抬手","movement":"右手抬到肩高后停住","endState":{"cameraSide":"门外","characters":[{"name":"小雨","holding":"右手持钥匙"}]},"startMs":0,"endMs":900,"assetIds":["room","actor"],"sceneIds":["room"],"cueIds":["cue-1"],"groupId":"x"},
 {"id":"b","action":"碰到门","startMs":900,"endMs":1800,"assetIds":["actor","room"],"cueIds":["cue-1"],"groupId":"x","continuity":"restart","link":"reframe","startState":{"cameraSide":"门外"}},
 {"id":"c","action":"门打开","startMs":1800,"endMs":2700,"assetIds":["room","actor"],"cueIds":["cue-1"],"groupId":"x"}]}`
			if err = db.Model(&model.Task{}).Where("id = ?", task.ID).Updates(map[string]any{
				"input_json":  compactTaskInputJSON(narrationJSON(requests[0].Input), true),
				"result_json": narrationJSON(map[string]string{"text": plan}),
			}).Error; err != nil {
				t.Fatal(err)
			}
			rules.GenerationStrategy = "independent"
			if err = s.repo.SaveNarrationProject(p); err != nil {
				t.Fatal(err)
			}
			d, err = s.ApplyNarrationTask("owner", d.Episode.ID, task.ID, d.Episode.Revision)
			if err != nil {
				t.Fatal(err)
			}
			if len(d.Shots) != tc.count || d.Episode.SRT != narrationTestSRT || d.Shots[tc.count-1].EndMs != 2700 || strings.Contains(d.Episode.StateJSON, "groupId") {
				t.Fatalf("unexpected result: %+v", d.Shots)
			}
			if tc.count != 3 && (len(d.Shots[0].Frames) != 4-tc.count || d.Shots[0].Frames[1].ID != "b" || !strings.HasPrefix(narrationCutSeconds(d.Shots[0]), "0.900") || len(d.Shots[0].CueIDs) != 1) {
				t.Fatal("lost frame or cue")
			}
			first := d.Shots[0].Frames[0]
			var second narration.Frame
			if tc.count == 3 {
				second = d.Shots[1].Frames[0]
				if d.Shots[1].Continuity != "" {
					t.Fatal("director overrode user mode")
				}
			} else {
				second = d.Shots[0].Frames[1]
			}
			if first.EndState == nil || len(first.EndState.Characters) != 1 || first.EndState.Characters[0].Holding != "右手持钥匙" || second.StartState == nil || second.StartState.CameraSide != "门外" || second.Link != "reframe" {
				t.Fatal("lost blocking across grouping")
			}
			if d.Shots[0].Frames[0].Movement != "右手抬到肩高后停住" || d.Shots[0].VideoPrompt != "" {
				t.Fatal("拆镜时应保留单镜内运动，整段正文留待生成")
			}
		})
	}
}

func TestNarrationGroupingHardBoundaries(t *testing.T) {
	s, _ := narrationTestService(t)
	profile, err := s.dramaVideoProfile(DramaModelChoice{ChannelID: "test", ModelKey: "video-test"})
	if err != nil {
		t.Fatal(err)
	}
	rules := narrationStoryboard(nil)
	g := narrationGroupingFor(rules, profile, 2)
	pool := map[string]narration.Asset{"a": {Kind: "character"}, "look": {Kind: "character", ParentID: "a"}, "b": {Kind: "scene"}, "c": {Kind: "scene"}, "p": {Kind: "prop"}}
	left := narration.Shot{ID: "1", StartMs: 0, EndMs: 4500, AssetIDs: []string{"a", "b"}}
	right := narration.Shot{ID: "2", StartMs: 4500, EndMs: 9500, AssetIDs: []string{"b", "a"}}
	if !g.canJoin(left, right, pool) {
		t.Fatal("eligible pair rejected")
	}
	closeUp := right
	closeUp.SceneIDs, closeUp.AssetIDs = []string{"b"}, []string{"a"}
	if !g.canJoin(left, closeUp, pool) {
		t.Fatal("同场景近景未画到背景时仍应允许组合")
	}
	closeUp.SceneIDs = []string{}
	if g.canJoin(left, closeUp, pool) {
		t.Fatal("显式未指定地点仍被视为同场景")
	}
	entry := right
	entry.AssetIDs = []string{"a", "b", "p"}
	if narrationGroupingFor(rules, profile, 6).canJoin(left, entry, pool) {
		t.Fatal("prop reference could reveal the next shot")
	}
	entry.AssetIDs = []string{"look", "b"}
	if narrationBoundaryLink(narration.FrameFromShot(left), narration.FrameFromShot(entry), []narration.Asset{{ID: "a", Kind: "character"}, {ID: "look", Kind: "character", ParentID: "a"}}) != "reset" {
		t.Fatal("a wardrobe change inherited the previous frame")
	}
	for _, edit := range []func(*narration.Shot){
		func(r *narration.Shot) { r.StartMs++ }, func(r *narration.Shot) { r.EndMs = 10001 },
		func(r *narration.Shot) { r.AssetIDs = []string{"look", "b"} }, func(r *narration.Shot) { r.AssetIDs = []string{"a", "c"} },
		func(r *narration.Shot) { r.AssetIDs = []string{"a", "b", "p"} }, func(r *narration.Shot) { r.Continuity = "scene_tail" },
	} {
		r := right
		edit(&r)
		if g.canJoin(left, r, pool) {
			t.Fatalf("unsafe pair accepted: %+v", r)
		}
	}
	if narrationGroupingFor(rules, profile, 1).maxFrames != 1 || narrationGroupingFor(rules, dramaVideoProfile{}, 0).maxFrames != 1 {
		t.Fatal("missing capability guard")
	}
	rules.SegmentMode = "fixed"
	rules.SegmentSeconds = 5
	if narrationGroupingFor(rules, profile, 2).canJoin(left, right, pool) {
		t.Fatal("fixed duration exceeded")
	}
	rules.GenerationStrategy = "invalid"
	if validateNarrationStoryboard(&rules) == nil {
		t.Fatal("invalid strategy accepted")
	}
}

func TestNarrationAutomaticPromptFillProtectsEditedSegments(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	narrationTestModels(t, s, d.Episode.ProjectID, 2)
	if err := db.Create(&model.Resource{ID: "adopted", UserID: "owner", Kind: "video", Status: model.ResourceStatusReady, DurationMs: 3000}).Error; err != nil {
		t.Fatal(err)
	}
	state := NarrationState{AssetsPrepared: true, Assets: []narration.Asset{{ID: "room", Kind: "scene", Name: "教室"}}, Shots: []narration.Shot{
		{ID: "a", Action: "抬手", StartMs: 0, EndMs: 800, CueIDs: []string{"cue-1"}},
		{ID: "b", Action: "推门", StartMs: 800, EndMs: 1700, CueIDs: []string{"cue-1"}, VideoPrompt: "手工精修的正文"},
		{ID: "c", Action: "进门", StartMs: 1700, EndMs: 2300, CueIDs: []string{"cue-1"}, AssetIDs: []string{"room"}},
		{ID: "d", Action: "回头", StartMs: 2300, EndMs: 2700, CueIDs: []string{"cue-1"}, AssetIDs: []string{"room"}, ResourceID: "adopted", SourceInMs: 800, Continuity: "scene_tail"},
	}}
	if err := db.Model(d.Episode).Update("state_json", narrationJSON(state)).Error; err != nil {
		t.Fatal(err)
	}
	var requests []CreateTaskRequest
	narrationTestTaskAdmission(t, s, db, &requests, model.TaskStatusSucceeded)
	if _, err := s.CreateNarrationTask("owner", d.Episode.ID, NarrationGenerationRequest{Kind: "prompts", Revision: d.Episode.Revision, FillMissing: true, IdempotencyKey: newID()}); err != nil {
		t.Fatal(err)
	}
	if err := s.advanceNarrationProjects(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 1 || narrationJSON(requests[0].Input["narrationPromptTargets"]) != `{"a":true,"c":true}` || strings.Count(requests[0].Prompt, `"cueSeconds":`) != 2 || strings.Contains(requests[0].Prompt, "手工精修的正文") {
		t.Fatalf("unexpected targets or context, jobs=%d", len(requests))
	}
	d, err := s.NarrationEpisode("owner", d.Episode.ID)
	if err != nil || len(d.Tasks) != 1 {
		t.Fatalf("missing task %v", err)
	}
	id := d.Tasks[0].TaskID
	apply := func(text string) (*NarrationDetail, error) {
		if err := db.Model(&model.Task{}).Where("id = ?", id).Update("result_json", narrationJSON(map[string]string{"text": text})).Error; err != nil {
			t.Fatal(err)
		}
		return s.ApplyNarrationTask("owner", d.Episode.ID, id, d.Episode.Revision)
	}
	if _, err = apply(`{"shots":[{"id":"a","videoPrompt":"抬手"},{"id":"b","videoPrompt":"覆盖"}]}`); err == nil {
		t.Fatal("wrong target accepted")
	}
	got, err := apply(`{"shots":[{"id":"c","videoPrompt":"进门"},{"id":"a","videoPrompt":"抬手"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	if got.Shots[0].VideoPrompt != "抬手" || got.Shots[1].VideoPrompt != "手工精修的正文" || got.Shots[2].VideoPrompt != "进门" || !narrationTargetFilled(got, "prompts", "") {
		t.Fatal("prompt fill changed an edited segment")
	}
	if last := got.Shots[3]; last.VideoPrompt != "" || last.ResourceID != "adopted" || last.SourceInMs != 800 {
		t.Fatal("automatic fill invalidated a previously adopted segment")
	}
}

func TestNarrationDescriptionsPrioritizeUnpicturedIdentity(t *testing.T) {
	assets := []narrationVideoAsset{{"1", "甲", strings.Repeat("红", 20)}, {"2", "乙", "蓝色外套很清楚"}}
	got := narrationVideoDescriptions(assets, []any{map[string]any{"id": "1"}}, 8)
	if got != "甲乙：蓝色外套…" || utf8.RuneCountInString(got) != 8 {
		t.Fatalf("bad description budget: %q", got)
	}
	if got = narrationVideoDescriptions(assets, nil, 0); got != "甲乙" {
		t.Fatal("identity lost")
	}
}
