package app

import (
	"errors"
	"gorm.io/gorm"
	"testing"
	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
)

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
	cut := map[string]any{"captions": true, "volume": 1}
	return s, db, d, NarrationFinalRequest{ResourceID: "final-video", RenderHash: d.RenderHash, Cut: &cut}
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
	invalid.Cut = nil
	if _, err := s.SaveNarrationFinal("owner", d.Episode.ID, invalid); err == nil {
		t.Fatal("missing cut accepted")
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
	req.RenderHash, req.Cut = changed.RenderHash, &cut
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
