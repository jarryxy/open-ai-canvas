package app

import (
	"testing"

	"yingce/backend/internal/narration"
)

func TestNarrationMentionSaveAndRestore(t *testing.T) {
	s, _ := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	assets := []narration.Asset{{ID: "lin", Kind: "character", Name: "林晚", Description: "长发"}}
	shots := []narration.Shot{{ID: "one", EndMs: 2700, CueIDs: []string{"cue-1"}, AssetIDs: []string{"lin"}, Action: "回头", VideoPrompt: "@[林晚]回头", PromptBindings: map[string]string{"林晚": "wrong"}}}
	d, err := s.PatchNarrationEpisode("owner", d.Episode.ID, NarrationPatch{Revision: d.Episode.Revision, Assets: &assets, Shots: &shots})
	if err != nil {
		t.Fatal(err)
	}
	if d.MentionNames["one"]["@[林晚]"] != "lin" {
		t.Fatal(d.MentionNames)
	}
	d.Shots[0].VideoPrompt = "转身离开"
	d, err = s.PatchNarrationEpisode("owner", d.Episode.ID, NarrationPatch{Revision: d.Episode.Revision, Shots: &d.Shots})
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Shots[0].PromptBindings) != 0 {
		t.Fatal("removed binding persisted")
	}
	d, err = s.ReviewNarrationShot("owner", d.Episode.ID, NarrationReviewRequest{Revision: d.Episode.Revision, ExpectedStateHash: d.StateHash, TargetID: "one", Action: "restore-prompt"})
	if err != nil {
		t.Fatal(err)
	}
	if d.Shots[0].PromptBindings["林晚"] != "lin" || d.Shots[0].VideoPrompt != "@[林晚]回头" {
		t.Fatal(d.Shots[0])
	}
}

func TestNarrationMentionSlots(t *testing.T) {
	pool := map[string]narration.Asset{
		"actor": {ID: "actor", Name: "林晚", Aliases: []string{"晚晚"}},
		"look":  {ID: "look", Name: "婚服", ParentID: "actor"},
		"other": {ID: "other", Name: "校服", ParentID: "actor"},
		"room":  {ID: "room", Name: "客厅"},
		"prop":  {ID: "prop", Name: "客厅挂钟"},
	}
	shot := narration.Shot{AssetIDs: []string{"look", "prop"}, SceneIDs: []string{"room"}, VideoPrompt: "林晚进入客厅，晚晚看向客厅挂钟。@[林晚 · 婚服]回头。"}
	refs := []any{map[string]any{"id": "continuation"}, map[string]any{"id": "room"}, map[string]any{"id": "look"}}
	if got := narrationRenderMentions(shot, pool, refs, narrationSilent); got != "林晚（参考图3）进入客厅（参考图2），晚晚（参考图3）看向客厅挂钟。林晚 · 婚服（参考图3）回头。" {
		t.Fatal(got)
	}
	speech := shot
	speech.VideoPrompt = `林晚说：“我叫林晚。”指着@[客厅]说：「去@[客厅]。」又说："晚晚。"`
	if got := narrationRenderMentions(speech, pool, refs, narrationAudible); got != `林晚（参考图3）说：“我叫林晚。”指着客厅（参考图2）说：「去客厅。」又说："晚晚。"` {
		t.Fatal(got)
	}
	if got := narrationRenderMentions(speech, pool, refs, narrationSilent); got != `林晚（参考图3）说：“我叫林晚（参考图3）。”指着客厅（参考图2）说：「去客厅（参考图2）。」又说："晚晚（参考图3）。"` {
		t.Fatal(got)
	}
	bindNarrationMentions(&shot, []narration.Asset{pool["actor"], pool["look"]})
	shot.AssetIDs = append(shot.AssetIDs, "other")
	shot.VideoPrompt = "林晚，@[林晚 · 婚服]，参考图1"
	pool["look"] = narration.Asset{ID: "look", Name: "红衣", ParentID: "actor"}
	if got := narrationRenderMentions(shot, pool, refs[1:], narrationSilent); got != "林晚，林晚 · 婚服（参考图2），参考图1" {
		t.Fatal(got)
	}
	if got := narrationRenderMentions(shot, pool, nil, narrationSilent); got != "林晚，林晚 · 婚服，参考图1" {
		t.Fatal(got)
	}
}
