// Package narration defines the independent subtitle-led production contract.
package narration

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

type Cue struct {
	ID      string `json:"id"`
	StartMs int64  `json:"startMs"`
	EndMs   int64  `json:"endMs"`
	Text    string `json:"text"`
}

type Asset struct {
	ID                    string         `json:"id"`
	Kind                  string         `json:"kind"`
	Name                  string         `json:"name"`
	Description           string         `json:"description"`
	ImagePrompt           string         `json:"imagePrompt"`
	ResourceID            string         `json:"resourceId,omitempty"`
	Category              string         `json:"category,omitempty"`
	Aliases               []string       `json:"aliases,omitempty"`
	ParentID              string         `json:"parentId,omitempty"`
	LookName              string         `json:"lookName,omitempty"`
	ImageStyle            string         `json:"imageStyle,omitempty"`
	VoiceInstructions     string         `json:"voiceInstructions,omitempty"`
	VoiceProfileID        string         `json:"voiceProfileId,omitempty"`
	VoiceSampleResourceID string         `json:"voiceSampleResourceId,omitempty"`
	Locked                bool           `json:"locked"`
	Version               int64          `json:"version"`
	Versions              []AssetVersion `json:"versions,omitempty"`
	SourceProjectID       string         `json:"sourceProjectId,omitempty"`
	SourceAssetID         string         `json:"sourceAssetId,omitempty"`
}

type AssetVersion struct {
	TaskID     string `json:"taskId,omitempty"`
	ID         string `json:"id"`
	ResourceID string `json:"resourceId"`
	Source     string `json:"source"`
	Prompt     string `json:"prompt"`
	CreatedAt  string `json:"createdAt"`
}

type Shot struct {
	SceneIDs              []string  `json:"sceneIds"`
	PromptStatus          string    `json:"promptStatus,omitempty"`
	PromptSource          string    `json:"promptSource,omitempty"`
	PromptSourceHash      string    `json:"promptSourceHash,omitempty"`
	PromptReferenceHash   string    `json:"promptReferenceHash,omitempty"`
	PreviousPrompt        string    `json:"previousPrompt,omitempty"`
	PreviousPromptSource  string    `json:"previousPromptSource,omitempty"`
	PreviousPromptHash    string    `json:"previousPromptHash,omitempty"`
	PreviousReferenceHash string    `json:"previousReferenceHash,omitempty"`
	VideoStatus           string    `json:"videoStatus,omitempty"`
	VideoSourceHash       string    `json:"videoSourceHash,omitempty"`
	VideoReviewHash       string    `json:"videoReviewHash,omitempty"`
	Continuity            string    `json:"continuity,omitempty"`
	ReferenceAssetIDs     *[]string `json:"referenceAssetIds,omitempty"`
	ShotSize              string    `json:"shotSize,omitempty"`
	Camera                string    `json:"camera,omitempty"`
	Transition            string    `json:"transition,omitempty"`
	Frames                []Frame   `json:"frames,omitempty"`
	ID                    string    `json:"id"`
	CueIDs                []string  `json:"cueIds"`
	AssetIDs              []string  `json:"assetIds"`
	StartMs               int64     `json:"startMs"`
	EndMs                 int64     `json:"endMs"`
	Action                string    `json:"action"`
	ImagePrompt           string    `json:"imagePrompt"`
	VideoPrompt           string    `json:"videoPrompt"`
	ResourceID            string    `json:"resourceId,omitempty"`
	SourceInMs            int64     `json:"sourceInMs"`
	AssetsStale           bool      `json:"assetsStale,omitempty"`

	PromptBindings   map[string]string `json:"promptBindings,omitempty"`
	PreviousBindings map[string]string `json:"previousBindings,omitempty"`
}

type SpatialState struct {
	CameraSide string `json:"cameraSide,omitempty"`
	Characters []struct {
		Name           string `json:"name"`
		Position       string `json:"position,omitempty"`
		ScreenPosition string `json:"screenPosition,omitempty"`
		Facing         string `json:"facing,omitempty"`
		Gaze           string `json:"gaze,omitempty"`
		Pose           string `json:"pose,omitempty"`
		Holding        string `json:"holding,omitempty"`
	} `json:"characters,omitempty"`
}

type Blocking struct {
	Link       string        `json:"link,omitempty"`
	StartState *SpatialState `json:"startState,omitempty"`
	EndState   *SpatialState `json:"endState,omitempty"`
}

// Frames retain the SRT timing of individual shots inside one generated video.
type Frame struct {
	Blocking
	SceneIDs    []string `json:"sceneIds"`
	ShotSize    string   `json:"shotSize,omitempty"`
	Camera      string   `json:"camera,omitempty"`
	Transition  string   `json:"transition,omitempty"`
	ID          string   `json:"id"`
	StartMs     int64    `json:"startMs"`
	EndMs       int64    `json:"endMs"`
	CueIDs      []string `json:"cueIds"`
	AssetIDs    []string `json:"assetIds"`
	Action      string   `json:"action"`
	ImagePrompt string   `json:"imagePrompt"`
	Movement    string   `json:"movement"`
}

var timeLine = regexp.MustCompile(`^(\d{2,3}):(\d{2}):(\d{2})[,.](\d{3})\s*-->\s*(\d{2,3}):(\d{2}):(\d{2})[,.](\d{3})$`)
var blankLine = regexp.MustCompile(`\n[\t ]*\n+`)
var numeric = regexp.MustCompile(`^\d+$`)

func ParseSRT(raw string) ([]Cue, []string, error) {
	if len(raw) > 2<<20 || !utf8.ValidString(raw) {
		return nil, nil, errors.New("字幕须为 UTF-8，且不超过 2 MB")
	}
	raw = strings.TrimSpace(strings.TrimPrefix(strings.ReplaceAll(strings.ReplaceAll(raw, "\r\n", "\n"), "\r", "\n"), "\ufeff"))
	if raw == "" {
		return nil, nil, errors.New("字幕文件为空")
	}
	cues, warnings := []Cue{}, []string{}
	for _, block := range blankLine.Split(raw, -1) {
		lines := strings.Split(strings.TrimSpace(block), "\n")
		if len(lines) > 0 && numeric.MatchString(strings.TrimSpace(lines[0])) {
			lines = lines[1:]
		}
		if len(lines) < 2 {
			return nil, nil, fmt.Errorf("第 %d 条字幕缺少时间或正文", len(cues)+1)
		}
		m := timeLine.FindStringSubmatch(strings.TrimSpace(lines[0]))
		if m == nil {
			return nil, nil, fmt.Errorf("第 %d 条字幕时间格式无效", len(cues)+1)
		}
		times := [2]int64{}
		for n := 0; n < 2; n++ {
			var values [4]int64
			for k := 0; k < 4; k++ {
				values[k], _ = strconv.ParseInt(m[1+n*4+k], 10, 64)
			}
			if values[1] > 59 || values[2] > 59 {
				return nil, nil, errors.New("字幕分秒须小于 60")
			}
			times[n] = ((values[0]*60+values[1])*60+values[2])*1000 + values[3]
		}
		if times[1] <= times[0] || times[1] > 20*60*1000 {
			return nil, nil, errors.New("字幕结束时间须晚于开始时间，单集不超过 20 分钟")
		}
		body := strings.TrimSpace(strings.Join(lines[1:], "\n"))
		if body == "" {
			return nil, nil, errors.New("字幕正文不能为空")
		}
		if len(cues) > 0 {
			prev := cues[len(cues)-1]
			if times[0] < prev.StartMs {
				return nil, nil, errors.New("字幕开始时间必须按顺序排列")
			}
			if times[0] < prev.EndMs {
				warnings = append(warnings, fmt.Sprintf("第 %d 条字幕与前条重叠", len(cues)+1))
			}
		}
		cues = append(cues, Cue{ID: fmt.Sprintf("cue-%d", len(cues)+1), StartMs: times[0], EndMs: times[1], Text: body})
		if len(cues) > 5000 {
			return nil, nil, errors.New("单集字幕不能超过 5000 条")
		}
	}
	return cues, warnings, nil
}

func Duration(cues []Cue) int64 {
	var end int64
	for _, cue := range cues {
		if cue.EndMs > end {
			end = cue.EndMs
		}
	}
	return end
}

func ValidatePlan(cues []Cue, assets []Asset, shots []Shot) error {
	if len(assets) > 300 || len(shots) > 2000 {
		return errors.New("素材或镜头数量超限")
	}
	assetIDs := map[string]bool{}
	scenes := map[string]bool{}
	for _, a := range assets {
		if a.ID == "" || assetIDs[a.ID] || strings.TrimSpace(a.Name) == "" {
			return errors.New("素材 ID 和名称必填，ID 不可重复")
		}
		if a.Kind != "character" && a.Kind != "scene" && a.Kind != "prop" {
			return errors.New("素材类型无效")
		}
		assetIDs[a.ID] = true
		scenes[a.ID] = a.Kind == "scene"
	}
	if len(shots) == 0 {
		return nil
	}
	cueMap := map[string]Cue{}
	covered := map[string]bool{}
	for _, c := range cues {
		cueMap[c.ID] = c
	}
	ids := map[string]bool{}
	var end int64
	for _, shot := range shots {
		if !validScenes(shot.SceneIDs, scenes) {
			return errors.New("本段场景归属不存在、重复或类型无效")
		}
		if shot.Continuity != "" && shot.Continuity != "scene_tail" && shot.Continuity != "restart" && shot.Continuity != "reframe" && shot.Continuity != "smart" {
			return errors.New("镜头衔接方式无效")
		}
		if shot.ReferenceAssetIDs != nil {
			seen := map[string]bool{}
			for _, id := range *shot.ReferenceAssetIDs {
				if !assetIDs[id] || seen[id] {
					return errors.New("本段参考资产不存在或重复")
				}
				seen[id] = true
			}
		}
		if shot.ID == "" || ids[shot.ID] {
			return errors.New("镜头 ID 必填且不可重复")
		}
		ids[shot.ID] = true
		if shot.StartMs != end || shot.EndMs <= shot.StartMs || shot.SourceInMs < 0 {
			return errors.New("镜头须从零点连续覆盖时间轴，时长须为正数")
		}
		end = shot.EndMs
		if len(shot.Frames) > 0 {
			cursor := shot.StartMs
			frameIDs := map[string]bool{}
			for _, frame := range shot.Frames {
				switch frame.Link {
				case "", "match", "reframe", "reset":
				default:
					return errors.New("镜头空间衔接标记无效")
				}
				if !validScenes(frame.SceneIDs, scenes) {
					return errors.New("段内分镜的场景归属无效")
				}
				if frame.ID == "" || frameIDs[frame.ID] || frame.StartMs != cursor || frame.EndMs <= cursor || strings.TrimSpace(frame.Action) == "" {
					return errors.New("段内分镜须连续覆盖本段，ID 不重复且动作不能为空")
				}
				frameIDs[frame.ID] = true
				cursor = frame.EndMs
				for _, id := range frame.CueIDs {
					cue, ok := cueMap[id]
					if !ok || cue.EndMs <= frame.StartMs || cue.StartMs >= frame.EndMs {
						return errors.New("段内分镜与字幕时间不相交")
					}
				}
				for _, id := range frame.AssetIDs {
					if !assetIDs[id] {
						return errors.New("段内分镜引用了不存在的素材")
					}
				}
			}
			if cursor != shot.EndMs {
				return errors.New("段内分镜必须完整覆盖本段")
			}
		}
		if strings.TrimSpace(shot.Action) == "" {
			return errors.New("每个镜头需要画面动作描述")
		}
		for _, id := range shot.CueIDs {
			cue, ok := cueMap[id]
			if !ok {
				return fmt.Errorf("镜头 %s 引用的字幕 %s 不存在", shot.ID, id)
			}
			if cue.EndMs <= shot.StartMs || cue.StartMs >= shot.EndMs {
				return fmt.Errorf("镜头 %s（%d–%d ms）与字幕 %s（%d–%d ms）时间不相交", shot.ID, shot.StartMs, shot.EndMs, id, cue.StartMs, cue.EndMs)
			}
			covered[id] = true
		}
		for _, id := range shot.AssetIDs {
			if !assetIDs[id] {
				return errors.New("镜头引用了不存在的素材")
			}
		}
	}
	if end != Duration(cues) || len(covered) != len(cues) {
		return errors.New("镜头必须覆盖完整字幕时间轴和全部字幕")
	}
	return nil
}
