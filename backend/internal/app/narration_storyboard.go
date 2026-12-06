package app

import (
	"fmt"
	"yingce/backend/internal/model"
)

func narrationStoryboard(value *model.NarrationStoryboard) model.NarrationStoryboard {
	if value != nil {
		return *value
	}
	return model.NarrationStoryboard{SegmentMode: "auto", SegmentSeconds: 10, SegmentMinSeconds: 4, SegmentMaxSeconds: 10, Pacing: "standard", Performance: 7, CameraMotion: 5, Transition: "cut", TransitionMs: 150}
}

func validateNarrationStoryboard(value *model.NarrationStoryboard) error {
	r := narrationStoryboard(value)
	if r.SegmentMode != "auto" && r.SegmentMode != "fixed" && r.SegmentMode != "range" {
		return BadAuthRequest("视频生成时长模式无效")
	}
	if r.SegmentSeconds < 1 || r.SegmentSeconds > 60 || r.SegmentMinSeconds < 1 || r.SegmentMaxSeconds > 60 || r.SegmentMinSeconds > r.SegmentMaxSeconds {
		return BadAuthRequest("视频生成时长须为 1–60 秒且范围有效")
	}
	if _, ok := narrationPacing[r.Pacing]; !ok {
		return BadAuthRequest("镜头节奏无效")
	}
	if r.Performance < 1 || r.Performance > 10 || r.CameraMotion < 1 || r.CameraMotion > 10 {
		return BadAuthRequest("表演和运镜档位须为 1–10")
	}
	if r.Transition != "auto" && r.Transition != "cut" && r.Transition != "fadeblack" && r.Transition != "fadewhite" {
		return BadAuthRequest("转场类型无效")
	}
	if r.TransitionMs < 150 || r.TransitionMs > 1500 {
		return BadAuthRequest("转场时长须为 150–1500 毫秒")
	}
	return nil
}

var narrationPacing = map[string]string{"rapid": "极快，1.5–3秒短镜连切", "fast": "快，2–4秒短镜为主", "standard": "标准，2–5秒为主，关键动作可延长", "relaxed": "舒缓，3–6秒，保留完整动作和反应", "slow": "慢，4–8秒长镜，允许空镜营造情绪"}

func narrationStoryboardPrompt(value *model.NarrationStoryboard) string {
	r := narrationStoryboard(value)
	duration := "智能选择能覆盖镜头的最短模型档位"
	if r.SegmentMode == "fixed" {
		duration = fmt.Sprintf("每次请求固定%d秒，镜头实际采用时长不得超过%d秒", r.SegmentSeconds, r.SegmentSeconds)
	}
	if r.SegmentMode == "range" {
		duration = fmt.Sprintf("每次请求从%d–%d秒范围内选择模型档位，镜头实际采用时长不得超过%d秒", r.SegmentMinSeconds, r.SegmentMaxSeconds, r.SegmentMaxSeconds)
	}
	return fmt.Sprintf("\n结构化分镜规则：%s。镜头节奏：%s（目标节奏，不机械切字幕）。表演强度%d/10（1内敛、5自然、10夸张外放）；运镜动感%d/10（1固定机位、5有动机运动、10强烈运动）。不得改变字幕或时间覆盖；一个镜头对应一个视频请求，允许一条字幕多镜头或多条字幕同镜头。转场在剪辑层处理，不在生成画面里添加黑白闪场。", duration, narrationPacing[r.Pacing], r.Performance, r.CameraMotion)
}

func (s *Service) narrationRuleVideoSeconds(logicalID string, config map[string]any, targetMs int64, value *model.NarrationStoryboard) (int64, error) {
	if err := validateNarrationStoryboard(value); err != nil {
		return 0, err
	}
	r := narrationStoryboard(value)
	minimum := (targetMs + 999) / 1000
	if r.SegmentMode == "fixed" {
		if minimum > int64(r.SegmentSeconds) {
			return 0, BadAuthRequest("镜头超过固定生成时长，请重新拆分")
		}
		minimum = int64(r.SegmentSeconds)
	}
	if r.SegmentMode == "range" && minimum < int64(r.SegmentMinSeconds) {
		minimum = int64(r.SegmentMinSeconds)
	}
	selected, err := s.narrationSelectedVideoSeconds(logicalID, config, minimum)
	if err != nil {
		return 0, err
	}
	if r.SegmentMode == "fixed" && selected != int64(r.SegmentSeconds) || r.SegmentMode == "range" && selected > int64(r.SegmentMaxSeconds) {
		return 0, BadAuthRequest("所选生成时长内没有能覆盖镜头的模型档位")
	}
	return selected, nil
}
