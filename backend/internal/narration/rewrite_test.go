package narration

import (
	"reflect"
	"strings"
	"testing"
)

const rewritePair = `{"videoPrompt":"固定中景拿起手机，0.8 秒切到屏幕。","frames":[
{"startMs":0,"endMs":800,"shotSize":"中景","camera":"固定","transition":"cut","action":"拿起手机","imagePrompt":"窗前","movement":"抬起右手","assetIds":["look","room"]},
{"startMs":800,"endMs":2100,"shotSize":"过肩特写","camera":"固定","transition":"cut","action":"查看消息","imagePrompt":"正对屏幕","movement":"手指握边","assetIds":["phone"]}]}`

func TestNarrationRewriteRelativeTimingCastAndPrompt(t *testing.T) {
	refs := []string{"room", "a"}
	original := Shot{ID: "target", StartMs: 1000, EndMs: 3100, CueIDs: []string{"c1", "c2"}, AssetIDs: []string{"room", "a"}, ReferenceAssetIDs: &refs, ResourceID: "saved", SourceInMs: 199, VideoPrompt: "原文"}
	assets := []Asset{{ID: "a", Kind: "character"}, {ID: "look", Kind: "character", ParentID: "a"}, {ID: "room", Kind: "scene"}, {ID: "phone", Kind: "prop"}}
	cues := []Cue{{ID: "c1", StartMs: 900, EndMs: 2000}, {ID: "c2", StartMs: 2000, EndMs: 3100}, {ID: "c3", StartMs: 3100, EndMs: 4000}}
	got, err := RewriteShot(original, assets, cues, "smart", rewritePair)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "target" || got.StartMs != 1000 || got.EndMs != 3100 || len(got.Frames) != 2 || got.Frames[0].EndMs != 1800 || got.Frames[1].StartMs != 1800 || got.Frames[1].Movement != "手指握边" || got.Action != "拿起手机；查看消息" || got.ImagePrompt != "窗前" || got.ShotSize != "中景" || got.Camera != "固定" {
		t.Fatalf("wrong direction: %+v", got)
	}
	if !reflect.DeepEqual(got.Frames[0].CueIDs, []string{"c1"}) || !reflect.DeepEqual(got.Frames[1].CueIDs, []string{"c1", "c2"}) || !reflect.DeepEqual(got.AssetIDs, []string{"room", "look", "phone"}) || got.SourceInMs != 199 || got.ResourceID != "saved" || !reflect.DeepEqual(got.ReferenceAssetIDs, original.ReferenceAssetIDs) {
		t.Fatalf("changed timeline or references: %+v", got)
	}
	again, err := RewriteShot(original, assets, cues, "redesign", rewritePair)
	if err != nil || !reflect.DeepEqual(got, again) {
		t.Fatal("preview and validation must agree")
	}
	// An overlapping subtitle that was deliberately associated elsewhere
	// must not be adopted as a side effect of changing the image.
	extra := append(append([]Cue(nil), cues...), Cue{ID: "off", StartMs: 1000, EndMs: 2000, Text: "另一行字幕"})
	again, err = RewriteShot(original, assets, extra, "smart", rewritePair)
	if err != nil || !reflect.DeepEqual(got, again) {
		t.Fatal("本段改图改变了已选字幕", err)
	}
	body, err := RewriteShot(got, assets, cues, "prompt", "只改正文")
	got.VideoPrompt = "只改正文"
	if err != nil || !reflect.DeepEqual(body, got) {
		t.Fatal("prompt-only changed the shot")
	}
}

func TestNarrationRewriteRejectsInvalidFieldsAndScope(t *testing.T) {
	original := Shot{ID: "target", EndMs: 2100, AssetIDs: []string{"a", "room"}}
	assets := []Asset{{ID: "a", Kind: "character"}, {ID: "b", Kind: "character"}, {ID: "look", Kind: "character", ParentID: "a"}, {ID: "room", Kind: "scene"}, {ID: "phone", Kind: "prop"}}
	for _, tc := range []struct{ from, to string }{
		{`"frames":`, `"startMs":0,"frames":`}, {`"frames":`, `"resourceId":"other","frames":`}, {`"camera":`, `"cueIds":[],"camera":`}, {`"startMs":0`, `"startMs":null`},
		{`"startMs":800`, `"startMs":801`}, {`"startMs":800`, `"startMs":799`}, {`"endMs":2100`, `"endMs":2101`}, {`"endMs":2100`, `"endMs":2099`}, {`"endMs":800`, `"endMs":0`},
		{`"startMs":0`, `"sceneIds":["phone"],"startMs":0`}, {`"startMs":0`, `"sceneIds":["room","room"],"startMs":0`},
		{`"look"`, `"missing"`}, {`"look"`, `"b"`}, {`"look"`, `"a","look"`}, {`"look"`, `"look","look"`}, {`"look",`, ""}, {`"拿起手机"`, `"   "`}, {`"固定"`, `""`},
	} {
		text := strings.Replace(rewritePair, tc.from, tc.to, 1)
		if _, err := RewriteShot(original, assets, nil, "smart", text); err == nil {
			t.Errorf("accepted %s => %s", tc.from, tc.to)
		}
	}
	for _, row := range [][2]string{{"unknown", rewritePair}, {"prompt", rewritePair}, {"redesign", rewritePair + "{}"}, {"smart", "说明"}, {"smart", `{"frames":[],"videoPrompt":"正文"}`}, {"prompt", strings.Repeat("字", 12001)}} {
		if _, err := RewriteShot(original, assets, nil, row[0], row[1]); err == nil {
			t.Errorf("accepted invalid %s response", row[0])
		}
	}
}
