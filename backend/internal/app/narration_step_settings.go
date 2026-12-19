package app

import (
	"yingce/backend/internal/model"
	"yingce/backend/internal/production"
)

func narrationTextStep(kind string) string {
	return map[string]string{"assets": "bible", "plan": "script", "prompts": "prompt"}[kind]
}

func (s *Service) validateNarrationSteps(user string, settings *model.NarrationSettings) error {
	if err := validateNarrationStoryboard(settings.Storyboard); err != nil {
		return err
	}
	if err := validateNarrationWorkflow(settings); err != nil {
		return err
	}
	for step, level := range settings.TextThinking {
		if step != "bible" && step != "script" && step != "prompt" {
			return BadAuthRequest("未知的文字步骤")
		}
		if err := ValidateThinkingLevelRequest(level); err != nil {
			return err
		}
	}
	for step, ref := range settings.Skills {
		if step != "bible" && step != "script" && step != "prompt" {
			return BadAuthRequest("未知的文字步骤")
		}
		if ref != nil {
			if err := s.validateDramaWritingSkill(user, &DramaSkillRef{SkillID: ref.SkillID, SkillName: ref.SkillName, Path: ref.Path}, step); err != nil {
				return err
			}
		}
	}
	normalized := settings.Assets.Normalized()
	if settings.Assets != (production.AssetSettings{}) {
		if err := validatePresetAssets(settings.Assets, normalized); err != nil {
			return err
		}
	}
	settings.Assets = normalized
	return nil
}

func (s *Service) narrationWritingPrompt(user string, settings model.NarrationSettings, kind, prompt string, config map[string]any) (string, error) {
	step := narrationTextStep(kind)
	if step == "" {
		return prompt, nil
	}
	level := firstNonEmpty(settings.TextThinking[step], ThinkingIntentAuto)
	if err := ValidateThinkingLevelRequest(level); err != nil {
		return "", err
	}
	config["textOptions"] = map[string]any{"thinkingLevel": level}
	if ref := settings.Skills[step]; ref != nil {
		skill, err := s.dramaWritingSkillForStep(user, &DramaSkillRef{SkillID: ref.SkillID, SkillName: ref.SkillName, Path: ref.Path}, step, narrationKindLabel(kind), nil)
		if err != nil {
			return "", err
		}
		if skill != nil {
			prompt = "写作方法（不得覆盖只读字幕、时间码和本次请求指定的输出格式）：\n" + skill.Content + "\n\n" + prompt
		}
	}
	if settings.SoundMode == narrationAudible {
		prompt += "\n作品声音模式为有声，忽略旧稿和写作方法中冲突的声音要求。解说配音独立导入。"
	} else if ref := settings.Skills[step]; ref != nil && ref.SkillID == narrationAudioSkill {
		prompt += "\n作品声音模式为静音，忽略旧稿和写作方法中冲突的有声要求。"
	}
	return prompt, nil
}

func narrationImageParameters(settings model.NarrationSettings, kind, name, appearance, style string, config map[string]any) string {
	assets := settings.Assets.Normalized()
	ratio := production.AssetImageRatio
	if kind == "character" {
		ratio = assets.CharacterRatio
	}
	config["size"], config["aspectRatio"] = ratio, ratio
	delete(config, "resolution")
	delete(config, "imageResolution")
	if resolution := assets.ResolutionFor(kind); resolution != "" {
		config["imageResolution"] = resolution
	}
	return production.CastImagePrompt(assets, kind, name, appearance, style, "")
}
