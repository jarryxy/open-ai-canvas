package app

import (
	"strings"
	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
)

// The project profile is optional for editing and writing. Actual submission
// resolves the selected model separately and enforces its declared limits.
func (s *Service) narrationProjectProfile(project *model.NarrationProject) *dramaVideoProfile {
	choice := project.Settings.Models["video"]
	if !narrationChoicePresent(choice) {
		return nil
	}
	v, err := s.dramaVideoProfile(DramaModelChoice{LogicalModelID: choice.LogicalModelID, ChannelID: stringValue(choice.Config["channelId"]), ModelKey: choice.Model})
	if err != nil {
		return nil
	}
	return &v
}

type narrationDecision struct {
	Mode      string `json:"mode"`
	Reason    string `json:"reason"`
	inherited *narration.SpatialState
	previous  *narration.Shot
	shot      *narration.Shot
	smart     bool
}

func narrationContinuity(p *model.NarrationProject, state NarrationState, target string) narrationDecision {
	for i := range state.Shots {
		if state.Shots[i].ID == target {
			return narrationDecideAt(state, i, firstNonEmpty(state.Shots[i].Continuity, p.Settings.VideoContinuity))
		}
	}
	return narrationDecision{Mode: "restart", Reason: "无对应镜头"}
}

func narrationDecideAt(state NarrationState, i int, mode string) narrationDecision {
	shot := &state.Shots[i]
	d := narrationDecision{Mode: "restart", Reason: "首段、时间不连续或没有相同的唯一场景", shot: shot, smart: mode == "smart"}
	prev := narrationAdjacentScene(state, i)
	if prev == nil {
		return d
	}
	end, start := narrationBoundaryFrame(*prev, true), narrationBoundaryFrame(*shot, false)
	link := narrationBoundaryLink(end, start, state.Assets)
	if link == "reset" {
		d.Reason = "时空、造型或剧情发生变化，重新建立空间"
		if shot.Continuity == "" || mode == "smart" || mode == "restart" {
			return d
		}
	} else {
		d.inherited = end.EndState
	}
	switch mode {
	case "smart":
		if link == "reframe" {
			d.Mode, d.Reason = "reframe", "同场换构图，参考前镜站位、视线和动作进度"
		} else {
			d.Mode, d.Reason = "scene_tail", "同场连续且构图可沿用，承接前镜结束帧"
		}
	case "scene_tail", "reframe":
		if shot.Continuity == "" && link == "reframe" {
			d.Reason = "同场景续接遇到切镜，按目标景别起拍"
			return d
		}
		d.Mode, d.Reason = mode, "按作品设置沿用前镜结束帧"
		if shot.Continuity != "" {
			d.Reason = "按本段指定的衔接方式生成"
		}
	default:
		d.Reason = "独立起幅，仅用文字延续同场站位和动作"
	}
	if d.Mode != "restart" {
		d.previous = prev
	}
	return d
}

// Resolve capability before scheduling so a text-only fallback never waits for a video.
func (d narrationDecision) forModel(profile dramaVideoProfile) narrationDecision {
	if d.previous == nil {
		return d
	}
	if d.Mode == "scene_tail" && d.smart && len(d.shot.Frames) > 1 && profile.tailFrameOperation(true) != "reference_to_video" {
		d.Mode, d.Reason = "reframe", "组合段需要保留资产参考，改用前镜空间参考"
	}
	if d.Mode == "scene_tail" && d.smart && !profile.supportsTailFrame() {
		d.Mode, d.Reason = "reframe", "模型不支持续接首帧，使用空间参考"
	}
	if d.Mode == "reframe" && (!profile.supports("reference_to_video") || profile.video == nil || profile.video.maxImagesFor("reference_to_video") < 1) {
		d.Mode, d.Reason, d.previous = "restart", "模型不支持普通参考图，仅用文字继承站位和动作", nil
	}
	return d
}

func narrationSpatialText(label string, state *narration.SpatialState) string {
	if state == nil {
		return ""
	}
	parts := []string{}
	if state.CameraSide != "" {
		parts = append(parts, "机位在"+state.CameraSide)
	}
	for _, c := range state.Characters {
		fields := []string{}
		for _, v := range []string{c.Name, c.Position, c.ScreenPosition, c.Facing, c.Gaze, c.Pose, c.Holding} {
			if strings.TrimSpace(v) != "" {
				fields = append(fields, v)
			}
		}
		if len(fields) > 0 {
			parts = append(parts, strings.Join(fields, "，"))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return "\n" + label + "：" + strings.Join(parts, "；") + "。"
}

func (d narrationDecision) direction(actual string) string {
	var line string
	switch actual {
	case "scene_tail":
		line = "\n承接上一段结束帧的姿态、视线和持物，保持首帧构图，不重复已完成动作。"
	case "reframe":
		line = "\n参考图1仅作前镜空间参考，延续实际站位、视线轴线、持物和动作进度，不交换位置、不重复动作。直接从正文目标景别起拍，不复刻前镜画框，不推拉过渡。"
	default:
		line = "\n按正文重新起幅，首帧直接呈现目标景别。"
	}
	if d.shot == nil {
		return line
	}
	opening, ending := narrationBoundaryFrame(*d.shot, false), narrationBoundaryFrame(*d.shot, true)
	if d.inherited != nil {
		line += narrationSpatialText("前镜结束（延续实际站位与持物，画面位置随构图调整，画外人物不增加出镜）", d.inherited)
	}
	return line + narrationSpatialText("本段起始", opening.StartState) + narrationSpatialText("本段结束", ending.EndState)
}
