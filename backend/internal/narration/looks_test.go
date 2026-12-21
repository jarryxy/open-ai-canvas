package narration

import "testing"

func TestExtractedLooksResolveIdentityAndPreserveEdits(t *testing.T) {
	base := Asset{ID: "existing", Kind: "character", Name: "林舟", Aliases: []string{"小林"}, Description: "日常装", ImagePrompt: "手动提示词", Locked: true, ResourceID: "image"}
	input := []Asset{
		{ID: "look", Kind: "character", ParentID: "model-base", Name: "婚服", Description: "红色婚服", ImagePrompt: "不能保留"},
		{ID: "model-base", Kind: "character", Name: "小林", Description: "不能覆盖"},
		{ID: "other", Kind: "character", Name: "另一人", Description: "常服"},
		{ID: "other-look", Kind: "character", ParentID: "other", Name: "婚服", Description: "红色婚服"},
	}
	assets, ids, err := MergeExtractedAssets([]Asset{base}, nil, input)
	if err != nil {
		t.Fatal(err)
	}
	if len(assets) != 4 || ids["model-base"] != base.ID {
		t.Fatalf("identity not resolved: %+v %+v", assets, ids)
	}
	byID := map[string]Asset{}
	for _, a := range assets {
		byID[a.ID] = a
	}
	if byID[base.ID].ImagePrompt != base.ImagePrompt || !byID[base.ID].Locked || byID["look"].ParentID != base.ID || byID["look"].ImagePrompt != "" || byID["other-look"].ParentID != "other" {
		t.Fatalf("wrong merge: %+v", assets)
	}
	again, mapped, err := MergeExtractedAssets(assets, assets, input)
	if err != nil || len(again) != 4 || mapped["look"] != "look" {
		t.Fatalf("not idempotent: %v %+v", err, again)
	}
	_, mapped, err = MergeExtractedAssets(assets, nil, []Asset{{ID: "renamed", Kind: "character", ParentID: base.ID, Name: "大婚造型", Description: "红色婚服"}})
	if err != nil || mapped["renamed"] != "look" {
		t.Fatalf("same appearance not reused: %v %+v", err, mapped)
	}
	_, mapped, err = MergeExtractedAssets(assets, nil, []Asset{{ID: "default", Kind: "character", ParentID: base.ID, Name: "基础造型", Description: "日常装"}})
	if err != nil || mapped["default"] != base.ID {
		t.Fatalf("base duplicated: %v %+v", err, mapped)
	}
}

func TestExtractedLooksRejectInvalidRelations(t *testing.T) {
	base := Asset{ID: "base", Kind: "character", Name: "人物"}
	for _, input := range [][]Asset{
		{{ID: "look", Kind: "character", Name: "造型", ParentID: "missing", Description: "礼服"}},
		{{ID: "look", Kind: "prop", Name: "造型", ParentID: "base", Description: "礼服"}},
		{{ID: "look", Kind: "character", Name: "造型", ParentID: "base"}},
		{{ID: "look", Kind: "character", Name: "造型", ParentID: "look", Description: "礼服"}},
		{{ID: "x", Kind: "character", Name: "人"}, {ID: "x", Kind: "character", Name: "另一个人"}},
	} {
		if _, _, err := MergeExtractedAssets([]Asset{base}, nil, input); err == nil {
			t.Fatalf("accepted invalid input: %+v", input)
		}
	}
}

func TestExtractedLooksAllowMoreThanSix(t *testing.T) {
	base := Asset{ID: "base", Kind: "character", Name: "人物"}
	input := []Asset{}
	for i := 0; i < 7; i++ {
		name := string(rune('a' + i))
		input = append(input, Asset{ID: name, Kind: "character", ParentID: "base", Name: name, Description: name})
	}
	if _, ids, err := MergeExtractedAssets([]Asset{base}, nil, input); err != nil || len(ids) != len(input) {
		t.Fatalf("resolved %d looks, err = %v", len(ids), err)
	}
}

func TestShotLooksResolveReferencesAndRejectConflicts(t *testing.T) {
	assets := []Asset{{ID: "base", Kind: "character", Name: "人物"}, {ID: "look", Kind: "character", ParentID: "base", Name: "婚服"}, {ID: "other-look", Kind: "character", ParentID: "base", Name: "战损"}}
	shots := []Shot{{AssetIDs: []string{"base", "temp", "temp"}}}
	if err := ResolveShotLooks(assets, shots, map[string]string{"temp": "look"}); err != nil || len(shots[0].AssetIDs) != 1 || shots[0].AssetIDs[0] != "look" {
		t.Fatalf("wrong chosen look: %v %+v", err, shots)
	}
	if err := ResolveShotLooks(assets, []Shot{{AssetIDs: []string{"look", "other-look"}}}, nil); err == nil {
		t.Fatal("conflicting looks accepted")
	}
	if err := ResolveShotLooks(assets, []Shot{{AssetIDs: []string{"missing"}}}, nil); err == nil {
		t.Fatal("unknown asset accepted")
	}
	shots = []Shot{{AssetIDs: []string{"look", "other-look"}, Frames: []Frame{{AssetIDs: []string{"base", "look"}}, {AssetIDs: []string{"base", "other-look"}}}}}
	if err := ResolveShotLooks(assets, shots, nil); err != nil || len(shots[0].Frames[0].AssetIDs) != 1 || len(shots[0].AssetIDs) != 2 {
		t.Fatalf("frame selection failed: %v %+v", err, shots)
	}
	shots = []Shot{{AssetIDs: []string{"base"}, Frames: []Frame{{AssetIDs: []string{"look"}}}}}
	if err := ResolveShotLooks(assets, shots, nil); err != nil || len(shots[0].AssetIDs) != 1 || shots[0].AssetIDs[0] != "look" {
		t.Fatalf("frame-only look not sent: %v %+v", err, shots)
	}
}
