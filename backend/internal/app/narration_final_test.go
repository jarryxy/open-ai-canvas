package app

import (
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"strings"
	"testing"
	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
)

func TestNarrationHistoricalFinalAndReviewOnlyChanges(t *testing.T) {
	const legacyShots = `[{"id":"s","cueIds":["cue-1"],"assetIds":[],"startMs":0,"endMs":2700,"action":"回头","imagePrompt":"门前","videoPrompt":"手工精修","resourceId":"video","sourceInMs":100}]`
	e := &model.NarrationEpisode{SRT: narrationTestSRT, DurationMs: 2700, StateJSON: `{"shots":` + legacyShots + `}`}
	p := &model.NarrationProject{AspectRatio: "9:16"}
	before := narrationState(e)
	oldHash := narrationRenderWithShots(p, e, before, json.RawMessage(legacyShots))
	e.StateJSON = narrationJSON(map[string]any{"shots": json.RawMessage(legacyShots), "final": NarrationFinal{ResourceID: "published", RenderHash: oldHash}})
	current := narrationState(e)
	narrationUpgradeFinal(p, e, &current)
	currentHash := narrationRenderHash(p, e, current)
	if currentHash == oldHash || current.Final.RenderHash != currentHash || len(current.Shots[0].Frames) != 1 {
		t.Fatal("旧成片未认可新格式等价镜头")
	}
	current.Shots[0].PromptSourceHash = "accepted"
	current.Shots[0].PreviousPrompt = "更早的正文"
	current.Shots[0].VideoReviewHash = "confirmed"
	current.Shots[0].AssetsStale = true
	if narrationRenderHash(p, e, current) != currentHash || narrationPlanChanged(before, current) {
		t.Fatal("复核元数据变动使成片或分镜过期")
	}
	current.Shots[0].SourceInMs++
	if narrationRenderHash(p, e, current) == currentHash || narrationPlanChanged(before, current) {
		t.Fatal("入点改动应使成片过期并保留分镜审批")
	}
	current.Final.RenderHash = strings.Repeat("1", 64)
	narrationUpgradeFinal(p, e, &current)
	if current.Final.RenderHash == narrationRenderHash(p, e, current) {
		t.Fatal("旧成片已过期却被自动认可")
	}
}

func narrationReadyFinal(t *testing.T) (*Service, *gorm.DB, *NarrationDetail, NarrationFinalRequest) {
	t.Helper()
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	for _, id := range []string{"shot-video", "final-video"} {
		if err := db.Create(&model.Resource{ID: id, UserID: "owner", Kind: "video", Status: model.ResourceStatusReady, MimeType: "video/mp4", DurationMs: d.Episode.DurationMs}).Error; err != nil {
			t.Fatal(err)
		}
	}
	state := narrationState(d.Episode)
	state.AssetsPrepared = true
	state.Shots = []narration.Shot{{ID: "shot", StartMs: 0, EndMs: 2700, CueIDs: []string{d.Cues[0].ID}, Action: "推门", VideoPrompt: "推门", ResourceID: "shot-video"}}
	if err := db.Model(d.Episode).Update("state_json", narrationJSON(state)).Error; err != nil {
		t.Fatal(err)
	}
	d, err := s.NarrationEpisode("owner", d.Episode.ID)
	if err != nil {
		t.Fatal(err)
	}
	return s, db, d, NarrationFinalRequest{ResourceID: "final-video", RenderHash: d.RenderHash, Source: "timeline", DurationMs: d.Episode.DurationMs, ExpectedStateHash: d.StateHash}
}

func TestNarrationFinalPersistenceIdempotencyAndReferences(t *testing.T) {
	s, _, d, req := narrationReadyFinal(t)
	saved, err := s.SaveNarrationFinal("owner", d.Episode.ID, req)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Final == nil || saved.Final.ResourceID != req.ResourceID || saved.FinalStale || saved.Final.RenderHash != saved.RenderHash || saved.Episode.Revision != d.Episode.Revision {
		t.Fatalf("invalid final: %+v", saved)
	}
	again, err := s.SaveNarrationFinal("owner", d.Episode.ID, req)
	if err != nil || again.StateHash != saved.StateHash {
		t.Fatalf("idempotency: %v", err)
	}
	fresh := &Service{repo: s.repo}
	read, err := fresh.NarrationEpisode("owner", d.Episode.ID)
	if err != nil || read.Final == nil || read.Final.ResourceID != req.ResourceID || read.FinalStale {
		t.Fatalf("reload: %+v %v", read, err)
	}
	refs, err := s.repo.NarrationResourceReferences("owner", []string{req.ResourceID})
	if err != nil || len(refs) != 1 {
		t.Fatalf("saved final must prevent resource deletion: %+v %v", refs, err)
	}
}

func TestNarrationFinalRejectsInvalidOrForeignResources(t *testing.T) {
	s, db, d, req := narrationReadyFinal(t)
	if _, err := s.SaveNarrationFinal("other", d.Episode.ID, req); err == nil {
		t.Fatal("foreign episode accepted")
	}
	for _, resource := range []model.Resource{
		{ID: "foreign-final", UserID: "other", Kind: "video", Status: model.ResourceStatusReady, MimeType: "video/mp4", DurationMs: 2700},
		{ID: "image-final", UserID: "owner", Kind: "image", Status: model.ResourceStatusReady, MimeType: "image/png"},
		{ID: "wrong-duration", UserID: "owner", Kind: "video", Status: model.ResourceStatusReady, MimeType: "video/mp4", DurationMs: 1000},
	} {
		if err := db.Create(&resource).Error; err != nil {
			t.Fatal(err)
		}
		invalid := req
		invalid.ResourceID = resource.ID
		if _, err := s.SaveNarrationFinal("owner", d.Episode.ID, invalid); err == nil {
			t.Fatalf("accepted %s", resource.ID)
		}
	}
	invalid := req
	invalid.RenderHash = ""
	if _, err := s.SaveNarrationFinal("owner", d.Episode.ID, invalid); err == nil {
		t.Fatal("missing hash accepted")
	}
	invalid = req
	invalid.Source = ""
	if _, err := s.SaveNarrationFinal("owner", d.Episode.ID, invalid); err == nil {
		t.Fatal("missing source accepted")
	}
}

func TestNarrationFinalStaleAfterEditingAndProjectChange(t *testing.T) {
	s, _, d, req := narrationReadyFinal(t)
	saved, err := s.SaveNarrationFinal("owner", d.Episode.ID, req)
	if err != nil {
		t.Fatal(err)
	}
	cut := map[string]any{"captions": false}
	changed, err := s.PatchNarrationEpisode("owner", d.Episode.ID, NarrationPatch{Revision: saved.Episode.Revision, ExpectedStateHash: saved.StateHash, Cut: &cut})
	if err != nil || !changed.FinalStale || changed.Final == nil {
		t.Fatalf("cut invalidation: %+v %v", changed, err)
	}
	_, err = s.SaveNarrationFinal("owner", d.Episode.ID, req)
	var api *AppError
	if !errors.As(err, &api) || api.Status != 409 || api.Reason != "narration_render_conflict" {
		t.Fatalf("stale render accepted: %v", err)
	}
	req.RenderHash, req.ExpectedStateHash = changed.RenderHash, changed.StateHash
	saved, err = s.SaveNarrationFinal("owner", d.Episode.ID, req)
	if err != nil || saved.FinalStale {
		t.Fatal(err)
	}
	_, err = s.SaveNarrationProject("owner", d.Episode.ProjectID, NarrationProjectRequest{Name: "解说测试", AspectRatio: "9:16"})
	if err != nil {
		t.Fatal(err)
	}
	read, err := s.NarrationEpisode("owner", d.Episode.ID)
	if err != nil || !read.FinalStale {
		t.Fatalf("project change did not invalidate final: %v", err)
	}
}

func TestNarrationFinalRejectsMediaChangedWithinRevision(t *testing.T) {
	s, db, d, req := narrationReadyFinal(t)
	state := narrationState(d.Episode)
	state.Shots[0].ResourceID = "final-video"
	if err := db.Model(&model.NarrationEpisode{}).Where("id = ?", d.Episode.ID).Update("state_json", narrationJSON(state)).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveNarrationFinal("owner", d.Episode.ID, req); err == nil {
		t.Fatal("same-revision media change accepted")
	}
	p, err := s.narrationOwnedProject("owner", d.Episode.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.repo.SaveNarrationFinalState(d.Episode, d.Episode.StateJSON, p.Revision); err == nil {
		t.Fatal("stale state CAS accepted")
	}
}

func TestNarrationFinalLocalExportsKeepSourceAndVersionHistory(t *testing.T) {
	s, db, d, first := narrationReadyFinal(t)
	saved, err := s.SaveNarrationFinal("owner", d.Episode.ID, first)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []model.Resource{
		{ID: "extended", UserID: "owner", DurationMs: 4200},
		{ID: "foreign", UserID: "other", DurationMs: 4200},
	} {
		r.Kind, r.MimeType, r.Status = "video", "video/mp4", model.ResourceStatusReady
		if err := db.Create(&r).Error; err != nil {
			t.Fatal(err)
		}
	}
	req := NarrationFinalRequest{ResourceID: "extended", Source: "timeline", DurationMs: 4200, ExpectedStateHash: saved.StateHash, RenderHash: saved.RenderHash}
	for name, change := range map[string]func(*NarrationFinalRequest){
		"unknown source":   func(r *NarrationFinalRequest) { r.Source = "other" },
		"invalid duration": func(r *NarrationFinalRequest) { r.DurationMs = 2700 },
		"missing duration": func(r *NarrationFinalRequest) { r.DurationMs = 0 },
		"foreign file":     func(r *NarrationFinalRequest) { r.ResourceID = "foreign" },
		"missing state":    func(r *NarrationFinalRequest) { r.ExpectedStateHash = "" },
		"old state":        func(r *NarrationFinalRequest) { r.ExpectedStateHash = d.StateHash },
		"old render":       func(r *NarrationFinalRequest) { r.RenderHash = strings.Repeat("0", 64) },
	} {
		t.Run(name, func(t *testing.T) {
			bad := req
			change(&bad)
			if _, err := s.SaveNarrationFinal("owner", d.Episode.ID, bad); err == nil {
				t.Fatal("accepted invalid timeline")
			}
		})
	}
	got, err := s.SaveNarrationFinal("owner", d.Episode.ID, req)
	if err != nil {
		t.Fatal(err)
	}
	if got.Final == nil || got.Final.Source != "timeline" || got.Final.DurationMs != 4200 || got.FinalStale || got.Episode.DurationMs != 2700 || got.RenderHash != saved.RenderHash || narrationJSON(got.Cut) != narrationJSON(saved.Cut) || got.Episode.SRT != saved.Episode.SRT {
		t.Fatalf("unexpected timeline result: %+v", got)
	}
	if len(got.FinalHistory) != 1 || got.FinalHistory[0].ResourceID != first.ResourceID {
		t.Fatalf("missing archived final: %+v", got.FinalHistory)
	}
	if refs, err := s.repo.NarrationResourceReferences("owner", []string{first.ResourceID}); err != nil || len(refs) != 1 {
		t.Fatalf("archived final must prevent resource deletion: %+v %v", refs, err)
	}
	if retry, err := s.SaveNarrationFinal("owner", d.Episode.ID, req); err != nil || retry.StateHash != got.StateHash || len(retry.FinalHistory) != 1 {
		t.Fatalf("idempotent retry: %v", err)
	}
	req.Source = "storyboard"
	var conflict *AppError
	if _, err = s.SaveNarrationFinal("owner", d.Episode.ID, req); !errors.As(err, &conflict) || conflict.Status != 409 || conflict.Reason != "narration_render_conflict" {
		t.Fatalf("stale state should not overwrite timeline: %v", err)
	}
	req.ExpectedStateHash = got.StateHash
	if original, err := s.SaveNarrationFinal("owner", d.Episode.ID, req); err != nil || original.Final.Source != "storyboard" || original.Final.DurationMs != 4200 || len(original.FinalHistory) != 2 || original.FinalHistory[1].ResourceID != "extended" || narrationJSON(original.Cut) != narrationJSON(saved.Cut) {
		t.Fatalf("storyboard save: %v", err)
	}
}

func TestNarrationFinalTimelineRequiresConfirmedVideos(t *testing.T) {
	s, db, d, req := narrationReadyFinal(t)
	for _, review := range []bool{true, false} {
		state := narrationState(d.Episode)
		state.NeedsReview = review
		if !review {
			state.Shots[0].ResourceID = ""
		}
		if err := db.Model(d.Episode).Update("state_json", narrationJSON(state)).Error; err != nil {
			t.Fatal(err)
		}
		detail, err := s.NarrationEpisode("owner", d.Episode.ID)
		if err != nil {
			t.Fatal(err)
		}
		input := NarrationFinalRequest{ResourceID: req.ResourceID, Source: "timeline", DurationMs: d.Episode.DurationMs, ExpectedStateHash: detail.StateHash, RenderHash: detail.RenderHash}
		if _, err = s.SaveNarrationFinal("owner", d.Episode.ID, input); err == nil {
			t.Fatal("timeline bypassed review or missing video")
		}
	}
}
