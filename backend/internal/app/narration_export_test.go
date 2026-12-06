package app

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
)

func TestNarrationAssetPackageStreamingAndOwnership(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	state := NarrationState{Assets: []narration.Asset{{ID: "asset", Name: "主角", Kind: "character", ImagePrompt: "写实主角"}}, Shots: []narration.Shot{{ID: "shot", StartMs: 0, EndMs: 2700, CueIDs: []string{d.Cues[0].ID}, Action: "推门", VideoPrompt: "推门动作"}}}
	if err := db.Model(&model.NarrationEpisode{}).Where("id = ?", d.Episode.ID).Update("state_json", narrationJSON(state)).Error; err != nil {
		t.Fatal(err)
	}
	req := NarrationAssetPackageRequest{EpisodeIDs: []string{d.Episode.ID}, Prompts: true}
	if _, err := s.PrepareNarrationAssetPackage("other", d.Episode.ProjectID, req); err == nil {
		t.Fatal("foreign project exported")
	}
	if _, err := s.PrepareNarrationAssetPackage("owner", d.Episode.ProjectID, NarrationAssetPackageRequest{EpisodeIDs: []string{"foreign"}}); err == nil {
		t.Fatal("foreign episode accepted")
	}
	archive, err := s.PrepareNarrationAssetPackage("owner", d.Episode.ProjectID, req)
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err = s.WriteNarrationArchive(context.Background(), "owner", archive, &output); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}
	var manifest narrationPackageManifest
	var srt string
	for _, entry := range zr.File {
		body, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(body)
		_ = body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(entry.Name, "/资产清单.json") {
			if err = json.Unmarshal(data, &manifest); err != nil {
				t.Fatal(err)
			}
		}
		if strings.HasSuffix(entry.Name, "/文案.srt") {
			srt = string(data)
		}
	}
	if srt != narrationTestSRT || manifest.Format != "yingce.narration-asset-package" || len(manifest.Episodes) != 1 || manifest.Episodes[0].Shots[0].VideoPrompt != "推门动作" || manifest.Episodes[0].Assets[0].ImagePrompt != "写实主角" {
		t.Fatalf("archive contract lost: %+v", manifest)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err = s.WriteNarrationArchive(ctx, "owner", archive, io.Discard); err == nil {
		t.Fatal("cancelled archive continued")
	}
}

func TestNarrationAssetPackageRejectsForeignMediaAndArchiveLimits(t *testing.T) {
	s, db := narrationTestService(t)
	d := narrationTestEpisode(t, s)
	resource := model.Resource{ID: "private-image", UserID: "other", Kind: "image", MimeType: "image/png", Status: model.ResourceStatusReady, Size: 100}
	if err := db.Create(&resource).Error; err != nil {
		t.Fatal(err)
	}
	state := NarrationState{Assets: []narration.Asset{{ID: "asset", Name: "主角", Kind: "character", ResourceID: resource.ID}}}
	if err := db.Model(&model.NarrationEpisode{}).Where("id = ?", d.Episode.ID).Update("state_json", narrationJSON(state)).Error; err != nil {
		t.Fatal(err)
	}
	req := NarrationAssetPackageRequest{EpisodeIDs: []string{d.Episode.ID}, Media: true}
	if _, err := s.PrepareNarrationAssetPackage("owner", d.Episode.ProjectID, req); err == nil {
		t.Fatal("foreign media exported")
	}
	if err := db.Model(&resource).Updates(map[string]any{"user_id": "owner", "size": narrationArchiveMaxBytes + 1}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.PrepareNarrationAssetPackage("owner", d.Episode.ProjectID, req); err == nil {
		t.Fatal("oversized archive accepted")
	}
	req.Media = false
	if _, err := s.PrepareNarrationAssetPackage("owner", d.Episode.ProjectID, req); err != nil {
		t.Fatal("SRT-only export depends on media: ", err)
	}
	if name := narrationArchiveName("../坏\\名字:作品"); strings.ContainsAny(name, "/\\:") || strings.HasPrefix(name, ".") {
		t.Fatalf("unsafe archive name: %q", name)
	}
}
