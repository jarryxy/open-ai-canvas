package narration

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestNormalizeSegmentPreservesOriginalBodyAndMotion(t *testing.T) {
	raw := `{"id":"s","assetIds":["room","phone"],"cueIds":["c"],"startMs":100,"endMs":2100,"action":"拿起手机","imagePrompt":"窗前","videoPrompt":"原精修正文","resourceId":"video","sourceInMs":123}`
	var old Shot
	if err := json.Unmarshal([]byte(raw), &old); err != nil {
		t.Fatal(err)
	}
	assets := []Asset{{ID: "room", Kind: "scene", Name: "办公室"}, {ID: "phone", Kind: "prop", Name: "手机"}}
	cues := []Cue{{ID: "c", StartMs: 100, EndMs: 2100, Text: "看短信"}}
	s := NormalizeShot(old, assets, cues)
	if len(s.Frames) != 1 || s.Frames[0].Movement != "" || s.VideoPrompt != "原精修正文" || s.SourceInMs != 123 || s.ResourceID != "video" || !reflect.DeepEqual(s.SceneIDs, []string{"room"}) {
		t.Fatalf("损坏原单镜: %+v", s)
	}
	var legacy Frame
	if err := json.Unmarshal([]byte(`{"id":"f","action":"抬手","videoPrompt":"手指收拢"}`), &legacy); err != nil || legacy.Movement != "手指收拢" || legacy.ID != "f" {
		t.Fatalf("旧运动转换失败 %+v %v", legacy, err)
	}
	data, _ := json.Marshal(legacy)
	if strings.Contains(string(data), "videoPrompt") || !strings.Contains(string(data), "movement") {
		t.Fatal("写入旧帧字段", string(data))
	}
	f := s.Frames[0]
	f.ID = "insert"
	f.Action = "屏幕停稳"
	f.ImagePrompt = "手机正面"
	f.AssetIDs = []string{"phone"}
	f.SceneIDs = nil
	s.Frames = []Frame{f}
	s = NormalizeShot(s, assets, cues)
	if s.Action != "屏幕停稳" || s.ImagePrompt != "手机正面" || !reflect.DeepEqual(s.AssetIDs, []string{"phone"}) || !reflect.DeepEqual(s.SceneIDs, []string{"room"}) {
		t.Fatal("删第一镜没有汇总，或物件特写丢场景", s)
	}
	s.Frames[0].SceneIDs = []string{}
	if len(NormalizeShot(s, assets, cues).SceneIDs) != 0 {
		t.Fatal("显式无场景被错误继承")
	}
}
func TestPromptBasisUsesContentAndRelativeTiming(t *testing.T) {
	assets := []Asset{{ID: "p", Kind: "prop", Name: "手机"}}
	s := Shot{ID: "segment", StartMs: 2000, EndMs: 3000, Action: "拿手机", AssetIDs: []string{"p"}, CueIDs: []string{"c"}}
	cues := []Cue{{ID: "c", StartMs: 2100, EndMs: 2800, Text: "一条短信"}}
	key := PromptBasis(s, assets, cues)
	shifted := NormalizeShot(s, assets, cues)
	shifted.ID = "different"
	shifted.Frames[0].ID = "new"
	shifted.VideoPrompt = "精修"
	shifted.PromptStatus = "ready"
	shifted.SourceInMs = 100
	shifted.ResourceID = "take"
	shifted.StartMs += 600
	shifted.EndMs += 600
	shifted.Frames[0].StartMs += 600
	shifted.Frames[0].EndMs += 600
	translated := []Cue{{ID: "c", StartMs: 2700, EndMs: 3400, Text: "一条短信"}}
	if key != PromptBasis(shifted, assets, translated) {
		t.Fatal("平移或管理字段错误触发待核对")
	}
	translated[0].Text = "一封信"
	if key == PromptBasis(shifted, assets, translated) {
		t.Fatal("字幕正文变化未识别")
	}
	shifted.Frames[0].Movement = "压低手机"
	if key == PromptBasis(shifted, assets, []Cue{{ID: "c", StartMs: 2700, EndMs: 3400, Text: "一条短信"}}) {
		t.Fatal("单镜运动变化未识别")
	}
}

func TestPromptBasisFollowsOnlyReferencedVisualsAndOrder(t *testing.T) {
	assets := []Asset{
		{ID: "base", Name: "林晚", Kind: "character"},
		{ID: "look", Name: "婚服", Kind: "character", ParentID: "base"},
		{ID: "room", Name: "书房", Kind: "scene"},
		{ID: "phone", Name: "手机", Kind: "prop"},
		{ID: "other", Name: "路人", Kind: "character"},
	}
	refs := []string{"phone", "look"}
	s := Shot{ID: "s", EndMs: 2000, AssetIDs: []string{"look"}, SceneIDs: []string{"room"}, ReferenceAssetIDs: &refs}
	baseline := PromptBasis(s, assets, nil)
	assets[4].Description = "不在本段"
	if PromptBasis(s, assets, nil) != baseline {
		t.Fatal("不相关人物影响写作依据")
	}
	for _, i := range []int{0, 1, 2, 3} {
		assets[i].Description = "新的视觉设定"
		if PromptBasis(s, assets, nil) == baseline {
			t.Fatalf("未发现关联资产变化: %s", assets[i].ID)
		}
		assets[i].Description = ""
	}
	refs[0], refs[1] = refs[1], refs[0]
	if PromptBasis(s, assets, nil) == baseline {
		t.Fatal("未发现参考图顺序变化")
	}
}
