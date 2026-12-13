package app

import (
	"fmt"
	"yingce/backend/internal/model"
)

func narrationStoryboard(value *model.NarrationStoryboard) model.NarrationStoryboard {
	if value != nil {
		r := *value
		if r.GenerationStrategy == "" {
			r.GenerationStrategy = "smart"
		}
		return r
	}
	return model.NarrationStoryboard{GenerationStrategy: "smart", SegmentMode: "auto", SegmentSeconds: 10, SegmentMinSeconds: 4, SegmentMaxSeconds: 10, Pacing: "standard", Performance: 7, CameraMotion: 2, Transition: "cut", TransitionMs: 150}
}

func validateNarrationStoryboard(value *model.NarrationStoryboard) error {
	r := narrationStoryboard(value)
	if r.GenerationStrategy != "independent" && r.GenerationStrategy != "smart" && r.GenerationStrategy != "prefer" {
		return BadAuthRequest("视频生成策略无效")
	}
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

func narrationStoryboardPrompt(value *model.NarrationStoryboard, kind string) string {
	r := narrationStoryboard(value)
	performance := fmt.Sprintf("表演强度%d/10，运镜动感%d/10（只控制必要跟拍的幅度）。", r.Performance, r.CameraMotion)
	camera := "默认固定机位、固定焦距，由人物和物件在画面内运动。不推近、不拉远、不变焦。只有固定构图无法拍清连续动作时，才短暂跟随主体，动作结束即停。"
	if kind == "video" {
		return "\n" + performance + camera + "首帧留足动作范围，固定镜头的画框和背景边缘保持稳定。按正文时点完成动作，余时保持收势。"
	}
	direction := "\n镜头节奏：" + narrationPacing[r.Pacing] + "，服从实际动作和反应。" + performance + camera +
		"对白、心理反应、情绪加强和道具揭示均不构成推拉理由。需要换景别时直接切镜，保持视线、动作方向和持物连续。确需移动时写清跟随对象、动作原因和停止位置。转场在剪辑层处理，不添加黑白闪场。"
	if kind == "rewrite" {
		return direction
	}
	if kind == "prompts" {
		return direction + "保留已定镜头、段内切点和实际采用时长，不重新拆镜。"
	}
	duration := "智能选择能覆盖镜头的最短模型档位"
	if r.SegmentMode == "fixed" {
		duration = fmt.Sprintf("每次请求固定%d秒，镜头实际采用时长不得超过%d秒", r.SegmentSeconds, r.SegmentSeconds)
	}
	if r.SegmentMode == "range" {
		duration = fmt.Sprintf("每次请求从%d–%d秒范围内选择模型档位，镜头实际采用时长不得超过%d秒", r.SegmentMinSeconds, r.SegmentMaxSeconds, r.SegmentMaxSeconds)
	}
	return direction + "\n生成时长：" + duration + "。每个 shots 条目是一个画面镜头。相邻镜头可按本次组合规则形成一次视频请求，不能按模型档位改变字幕时间。"
}

func (s *Service) narrationRuleVideoSeconds(logicalID string, config map[string]any, targetMs int64, value *model.NarrationStoryboard) (int64, error) {
	selectSeconds, err := s.narrationDurationSelector(logicalID, config)
	if err != nil {
		return 0, err
	}
	return selectSeconds.forShot(targetMs, value)
}

func (selectSeconds narrationDurationSelector) forShot(targetMs int64, value *model.NarrationStoryboard) (int64, error) {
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
	selected, err := selectSeconds(minimum)
	if err != nil {
		return 0, err
	}
	if r.SegmentMode == "fixed" && selected != int64(r.SegmentSeconds) || r.SegmentMode == "range" && selected > int64(r.SegmentMaxSeconds) {
		return 0, BadAuthRequest("所选生成时长内没有能覆盖镜头的模型档位")
	}
	return selected, nil
}
