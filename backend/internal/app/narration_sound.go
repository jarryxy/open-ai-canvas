package app

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
)

const (
	narrationSilent            = "silent"
	narrationAudible           = "audible"
	narrationSilentSkill       = "yingce-narration-workflow"
	narrationAudioSkill        = "yingce-narration-audio-dialogue"
	narrationUnsupportedSound  = "当前视频模型不支持有声生成，请更换支持音频生成的视频模型，或切换为静音模式"
	narrationAudibleVideo      = "生成有声剧情画面。保留现场环境音、动作音效、特效音及符合剧情的呼吸、惊叫等自然非语言人声，声画同步。仅说正文明确指定的角色台词，口型同步，不自行添加台词。无解说旁白、内心独白、背景音乐、内嵌字幕、字卡或水印。"
	narrationDialogueDirection = "区分画外解说和现场发言。以本集文案、上下文和已提供的原文判断说话人、对象与情绪。只对明确发生且有台词依据的现场发言写角色名、语气和原句，格式为角色说：“台词”。不把解说、心理活动、默念、字幕或系统文字读出，不编造对白。听者沉默反应。逐镜写清声源、动作同步和空间远近。对白按自然语速留出换气、停顿及反应时间，允许素材长于字幕，原 SRT、分镜边界和切点保持不变。"
)

var narrationSkillPaths = map[string]string{
	"bible":  "references/studio-assets.md",
	"script": "references/studio-storyboard.md",
	"prompt": "references/studio-video-prompt.md",
}

func narrationDefaultSkill(mode, step string) *model.NarrationSkillRef {
	ref := &model.NarrationSkillRef{SkillID: narrationSilentSkill, SkillName: "影策文案解说制作工作流", Path: narrationSkillPaths[step]}
	if mode == narrationAudible {
		ref.SkillID, ref.SkillName = narrationAudioSkill, "影策文案解说制作工作流（带音效、对话）"
	}
	return ref
}

// Only follow a mode switch for the exact built-in step files. Cleared steps,
// other files in the same package and custom workflows are intentional.
func applyNarrationSound(settings *model.NarrationSettings, previous string) {
	previous = firstNonEmpty(previous, narrationSilent)
	if settings.SoundMode == "" {
		settings.SoundMode = previous
	}
	if settings.SoundMode == previous {
		return
	}
	for step, path := range narrationSkillPaths {
		ref := settings.Skills[step]
		if ref != nil && ref.Path == path && ref.SkillID == narrationDefaultSkill(previous, step).SkillID {
			settings.Skills[step] = narrationDefaultSkill(settings.SoundMode, step)
		}
	}
}

func narrationPerformance(mode, step string) string {
	if mode == narrationAudible {
		return narrationDialogueDirection + narrationAudibleVideo
	}
	if step == "plan" {
		return narrationActing
	}
	return narrationActing + narrationSilentVideo
}

var (
	narrationDialogue          = regexp.MustCompile(`(?:[：:]|(?:说|喊|问|答|叫|喝)道?|回应|回答)\s*(?:“([^”\n]+)”|"([^"\n]+)"|「([^」\n]+)」)`)
	narrationUnspoken          = regexp.MustCompile(`旁白|画外解说|内心|心想|心里|默念|默读|独白|无声嘴型|字幕|字卡|屏幕显示|显示|写着|文字|系统提示`)
	narrationListener          = regexp.MustCompile(`(?:看向|望向|看着|望着|对着|朝|向|对|冲|指向|盯住|直视|听见|听到|看见|喊住|叫住|见)\s*(?:@\[)?$`)
	narrationSilentInstruction = regexp.MustCompile(`(?:生成|全片|全程|整段|画面|视频|保持|完全|全局|^)(?:为|设为|按|是|须)?静音|不生成人声|禁止(?:一切|所有)?(?:人声|声音|音效)|无对白[、，, ]*无音效`)
	narrationAudioInstruction  = regexp.MustCompile(`生成有声|保留(?:现场(?:环境音|声|音效)|同期声|环境音|动作音效)|(?:生成|加入)(?:现场音|环境音|音效|角色对白|人物对白)`)
	narrationNegatedSound      = regexp.MustCompile(`(?:不|勿|不要|禁止|无需|不得|不必|切勿)\s*(?:再|自行|额外|自动)?$`)
)

func narrationHasInstruction(prompt string, pattern *regexp.Regexp) bool {
	for _, match := range pattern.FindAllStringIndex(prompt, -1) {
		if !narrationNegatedSound.MatchString(prompt[:match[0]]) {
			return true
		}
	}
	return false
}

func narrationSoundConflict(mode, prompt string) string {
	if mode == narrationAudible {
		if narrationHasInstruction(prompt, narrationSilentInstruction) || strings.Contains(prompt, "做无声嘴型") {
			return "正文仍要求静音，请修改或重新生成提示词后再生成有声视频"
		}
	} else if narrationHasInstruction(prompt, narrationAudioInstruction) || (!strings.Contains(prompt, "无声嘴型") && !narrationHasInstruction(prompt, narrationSilentInstruction) && len(narrationSpokenLines(prompt)) > 0) {
		return "正文仍要求生成声音，请修改或重新生成提示词后再生成静音视频"
	}
	return ""
}

type narrationSpokenLine struct {
	lead, text string
}

func narrationSpokenLines(prompt string) []narrationSpokenLine {
	var lines []narrationSpokenLine
	start := 0
	for _, match := range narrationDialogue.FindAllStringSubmatchIndex(prompt, -1) {
		lead := prompt[start:match[0]]
		start = match[1]
		if i := strings.LastIndexAny(lead, "。！？；\n"); i >= 0 {
			lead = strings.TrimLeft(lead[i:], "。！？；\n")
		}
		if narrationUnspoken.MatchString(lead) {
			continue
		}
		for i := 2; i < len(match); i += 2 {
			if match[i] >= 0 {
				lines = append(lines, narrationSpokenLine{lead, prompt[match[i]:match[i+1]]})
				break
			}
		}
	}
	return lines
}

// Estimate only explicitly marked dialogue in the shooting prompt. Never use
// the SRT as a transcript of on-screen speech or modify its timing.
func narrationDialogueMs(prompt string) int64 {
	var duration int64
	for _, line := range narrationSpokenLines(prompt) {
		var speech int64
		for _, r := range line.text {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				speech += 250
			}
		}
		if speech > 0 {
			duration += speech + 500
		}
	}
	if duration > 0 {
		duration += 1000
	}
	return duration
}

func narrationDialogueWarning(mode string, shot narration.Shot, seconds int64) string {
	if mode == narrationAudible && seconds > 0 && narrationDialogueMs(shot.VideoPrompt) > seconds*1000 {
		return "估算对白时长超出当前档位，请核对台词或调整模型和生成时长。"
	}
	return ""
}

func (selectSeconds narrationDurationSelector) forVideo(shot narration.Shot, settings model.NarrationSettings) (int64, error) {
	chosen, err := selectSeconds.forShot(shot.EndMs-shot.StartMs, settings.Storyboard)
	if err != nil || settings.SoundMode != narrationAudible || narrationStoryboard(settings.Storyboard).SegmentMode == "fixed" {
		return chosen, err
	}
	// Try the estimated length first. If it exceeds the model or range, find
	// the longest supported option without changing the SRT or shot boundaries.
	target := min((narrationDialogueMs(shot.VideoPrompt)+999)/1000, 60)
	for next := target; chosen < target; next = (chosen + target + 1) / 2 {
		if seconds, err := selectSeconds.forShot(next*1000, settings.Storyboard); err == nil {
			chosen = seconds
		} else {
			target = next - 1
		}
	}
	return chosen, nil
}

// Only bind named speakers from the shot, never all visible listeners. A
// single character can also be addressed by a pronoun in the shooting prompt.
func narrationSpeakers(shot narration.Shot, pool map[string]narration.Asset) []narration.Asset {
	lines := narrationSpokenLines(shot.VideoPrompt)
	if len(lines) == 0 {
		return nil
	}
	shot.ReferenceAssetIDs = nil
	roles := map[string]narration.Asset{}
	for _, id := range narration.ShotAssetIDs(shot) {
		if a := pool[id]; a.Kind == "character" {
			roles[id] = pool[firstNonEmpty(a.ParentID, a.ID)]
		}
	}
	names := narrationMentionNames(shot, pool)
	seen := map[string]bool{}
	var speakers []narration.Asset
	for _, line := range lines {
		var speaker narration.Asset
		if len(roles) == 1 {
			for _, a := range roles {
				speaker = a
			}
		} else {
			first, longest := len(line.lead), 0
			for name, id := range names {
				a, ok := roles[id]
				if !ok || name == "" {
					continue
				}
				i := strings.Index(line.lead, name)
				if i < 0 || i > first || (i == first && len(name) <= longest) || narrationListener.MatchString(line.lead[:i]) {
					continue
				}
				first, longest, speaker = i, len(name), a
			}
		}
		if speaker.ID != "" && !seen[speaker.ID] {
			seen[speaker.ID] = true
			speakers = append(speakers, speaker)
		}
	}
	return speakers
}

// A costume inherits its base character's voice. Image-only references and
// the independently imported narration track are never voice candidates.
func (s *Service) narrationVideoVoices(user string, req NarrationGenerationRequest, shot narration.Shot, pool map[string]narration.Asset, operation string, hasImages bool) (string, []any, error) {
	var directions strings.Builder
	var speakers []model.DramaCast
	for _, a := range narrationSpeakers(shot, pool) {
		if voice := strings.TrimSpace(a.VoiceInstructions); voice != "" {
			fmt.Fprintf(&directions, "\n%s发言时的声线：%s", a.Name, voice)
		}
		if a.VoiceSampleResourceID != "" {
			speakers = append(speakers, model.DramaCast{ID: a.ID, Name: a.Name, VoiceSampleResourceID: a.VoiceSampleResourceID})
		}
	}
	if len(speakers) == 0 || operation != "reference_to_video" || !hasImages {
		return directions.String(), nil, nil
	}
	profile, err := s.dramaVideoProfile(DramaModelChoice{LogicalModelID: req.LogicalModelID, ChannelID: stringValue(req.Config["channelId"]), ModelKey: req.Model})
	if err != nil {
		return "", nil, err
	}
	request := DramaSegmentRequest{Operation: operation}
	media, err := attachVideoVoices(&request, profile, speakers, hasImages, func(id string) (*model.Resource, error) {
		return s.repo.ResourceForUser(user, id)
	})
	if err != nil {
		return "", nil, err
	}
	for _, ref := range request.AudioReferences {
		if ref.Sent {
			fmt.Fprintf(&directions, "\n%s：仅供%s有明确台词时参考音色，不复述样本内容。", ref.Label, ref.Name)
		}
	}
	return directions.String(), media, nil
}
