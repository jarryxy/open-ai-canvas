package app

import (
	"encoding/json"
	"math"
	"yingce/backend/internal/model"
)

type narrationCutMedia struct {
	ID          string               `json:"id"`
	ResourceID  string               `json:"resourceId"`
	StartMs     float64              `json:"startMs"`
	EndMs       float64              `json:"endMs"`
	SourceInMs  float64              `json:"sourceInMs"`
	Speed       *float64             `json:"speed"`
	FadeInMs    *float64             `json:"fadeInMs"`
	FadeOutMs   *float64             `json:"fadeOutMs"`
	Framing     *narrationCutFraming `json:"framing"`
	FramingKeys []struct {
		SourceMs float64             `json:"sourceMs"`
		Framing  narrationCutFraming `json:"framing"`
	} `json:"framingKeys"`
}
type narrationCutFraming struct {
	Scale float64 `json:"scale"`
	PanX  float64 `json:"panX"`
	PanY  float64 `json:"panY"`
}
type narrationCutTrack struct {
	ID              string  `json:"id"`
	AudioResourceID string  `json:"audioResourceId"`
	Name            string  `json:"name"`
	Role            string  `json:"role"`
	StartMs         float64 `json:"startMs"`
	SourceInMs      float64 `json:"sourceInMs"`
	Volume          float64 `json:"volume"`
	FadeMs          float64 `json:"fadeMs"`
}
type narrationCutState struct {
	EditClips       *[]narrationCutMedia `json:"editClips"`
	AudioTracks     []narrationCutTrack  `json:"audioTracks"`
	AudioResourceID string               `json:"audioResourceId"`
	AudioOffsetMs   float64              `json:"audioOffsetMs"`
	Volume          *float64             `json:"volume"`
	Trims           map[string]float64   `json:"trims"`
	Overlay         *struct {
		VideoResourceID string  `json:"videoResourceId"`
		StartMs         float64 `json:"startMs"`
		DurationMs      float64 `json:"durationMs"`
		Scale           float64 `json:"scale"`
		Corner          string  `json:"corner"`
	} `json:"overlay"`
}

func (s *Service) validateNarrationCut(user string, cut map[string]any, duration int64, complete bool) error {
	raw, err := json.Marshal(cut)
	if err != nil {
		return BadAuthRequest("剪辑数据无效")
	}
	var edit narrationCutState
	if value, exists := cut["editClips"]; exists && value == nil {
		return BadAuthRequest("剪辑片段不能为空")
	}
	if err = json.Unmarshal(raw, &edit); err != nil {
		return BadAuthRequest("剪辑参数类型无效")
	}
	resource := func(id, kind string) (*model.Resource, error) {
		if id == "" {
			return nil, BadAuthRequest("剪辑媒体资源不能为空")
		}
		r, err := s.repo.ResourceForUser(user, id)
		if err != nil {
			return nil, narrationError(err)
		}
		if r.Kind != kind || r.Status != model.ResourceStatusReady {
			return nil, BadAuthRequest("剪辑素材类型不符或尚未就绪")
		}
		return r, nil
	}
	validFraming := func(f *narrationCutFraming) bool {
		return f == nil || (f.Scale >= 1 && f.Scale <= 2 && math.Abs(f.PanX) <= 1 && math.Abs(f.PanY) <= 1)
	}
	if edit.Volume != nil && (*edit.Volume < 0 || *edit.Volume > 1) {
		return BadAuthRequest("主配音音量无效")
	}
	for _, trim := range edit.Trims {
		if trim < 0 {
			return BadAuthRequest("素材取用起点不能为负数")
		}
	}
	if edit.EditClips != nil {
		clips := *edit.EditClips
		if len(clips) == 0 || len(clips) > 2000 {
			return BadAuthRequest("剪辑需要 1–2000 个片段")
		}
		cursor := float64(0)
		ids := map[string]bool{}
		for _, clip := range clips {
			if clip.ID == "" || ids[clip.ID] || math.Abs(clip.StartMs-cursor) > 0.01 || clip.EndMs <= clip.StartMs || clip.SourceInMs < 0 {
				return BadAuthRequest("剪辑必须连续覆盖本集 SRT 时间轴，片段 ID 不可重复")
			}
			ids[clip.ID] = true
			speed := 1.0
			if clip.Speed != nil {
				speed = *clip.Speed
			}
			if speed != 0.5 && speed != 0.75 && speed != 1 && speed != 1.25 && speed != 1.5 && speed != 2 {
				return BadAuthRequest("剪辑速度无效")
			}
			if !validFraming(clip.Framing) {
				return BadAuthRequest("构图参数无效")
			}
			lastKey := -1.0
			for _, key := range clip.FramingKeys {
				if key.SourceMs < 0 || key.SourceMs <= lastKey || !validFraming(&key.Framing) {
					return BadAuthRequest("构图关键帧无效")
				}
				lastKey = key.SourceMs
			}
			for _, fade := range []*float64{clip.FadeInMs, clip.FadeOutMs} {
				if fade != nil && (*fade < 0 || *fade > (clip.EndMs-clip.StartMs)/2) {
					return BadAuthRequest("淡化时长不能超过片段的一半")
				}
			}
			if clip.ResourceID != "" {
				r, err := resource(clip.ResourceID, "video")
				if err != nil {
					return err
				}
				if r.DurationMs > 0 && clip.SourceInMs+(clip.EndMs-clip.StartMs)*speed > float64(r.DurationMs)+50 {
					return BadAuthRequest("剪辑视频不足以覆盖目标时间段")
				}
			} else if complete {
				return BadAuthRequest("请补齐剪辑时间轴上的全部画面")
			}
			cursor = clip.EndMs
		}
		if math.Abs(cursor-float64(duration)) > 0.01 {
			return BadAuthRequest("剪辑总时长必须与本集 SRT 一致")
		}
	}
	if edit.AudioResourceID != "" {
		r, err := resource(edit.AudioResourceID, "audio")
		if err != nil {
			return err
		}
		if complete && r.DurationMs > 0 && (edit.AudioOffsetMs >= float64(duration) || edit.AudioOffsetMs+float64(r.DurationMs) <= 0 || edit.AudioOffsetMs+float64(r.DurationMs) > float64(duration)+100) {
			return BadAuthRequest("主配音范围超出本集画面")
		}
	}
	if len(edit.AudioTracks) > 32 {
		return BadAuthRequest("最多支持 32 条补充音轨")
	}
	tracks := map[string]bool{}
	music := false
	for _, track := range edit.AudioTracks {
		if track.ID == "" || tracks[track.ID] || track.StartMs < 0 || track.StartMs >= float64(duration) || track.SourceInMs < 0 || track.Volume < 0 || track.Volume > 1 || track.FadeMs < 0 {
			return BadAuthRequest("补充音轨参数无效")
		}
		tracks[track.ID] = true
		if track.Role != "voice" && track.Role != "ambience" && track.Role != "music" {
			return BadAuthRequest("音轨角色无效")
		}
		if track.Role == "music" {
			if music {
				return BadAuthRequest("只能设置一条主配乐")
			}
			music = true
		}
		r, err := resource(track.AudioResourceID, "audio")
		if err != nil {
			return err
		}
		if r.DurationMs > 0 && track.SourceInMs >= float64(r.DurationMs) {
			return BadAuthRequest("音轨素材入点超出范围")
		}
		if complete && track.Role == "voice" && r.DurationMs > 0 && track.StartMs+float64(r.DurationMs)-track.SourceInMs > float64(duration)+100 {
			return BadAuthRequest("补充配音结束时间超过本集画面")
		}
	}
	if overlay := edit.Overlay; overlay != nil {
		if overlay.StartMs < 0 || overlay.DurationMs <= 0 || overlay.StartMs+overlay.DurationMs > float64(duration)+1 || overlay.Scale < 0.15 || overlay.Scale > 0.6 || (overlay.Corner != "tl" && overlay.Corner != "tr" && overlay.Corner != "bl" && overlay.Corner != "br") {
			return BadAuthRequest("画中画参数无效")
		}
		r, err := resource(overlay.VideoResourceID, "video")
		if err != nil {
			return err
		}
		if r.DurationMs > 0 && overlay.DurationMs > float64(r.DurationMs)+50 {
			return BadAuthRequest("画中画素材时长不足")
		}
	}
	return nil
}
