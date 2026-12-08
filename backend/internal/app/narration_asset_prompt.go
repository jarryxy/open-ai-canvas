package app

import (
	"strings"
	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
	"yingce/backend/internal/production"
)

// Preview and submission share the same template, custom-prompt and ratio rules.
func buildNarrationAssetImagePrompt(project *model.NarrationProject, asset narration.Asset, catalogue ...narration.Asset) string {
	settings := project.Settings.Assets.Normalized()
	style := firstNonEmpty(asset.ImageStyle, project.Style)
	name := asset.Name
	if asset.ParentID != "" {
		for _, parent := range catalogue {
			if parent.ID == asset.ParentID {
				name = parent.Name
				break
			}
		}
	}
	prompt := strings.TrimSpace(asset.ImagePrompt)
	if prompt == "" {
		prompt = production.CastImagePrompt(settings, asset.Kind, name, asset.Description, style, "")
	} else if asset.ImageStyle != "" {
		style = production.StripFrameDirectives(production.RenderStylePrompt(style))
		if style != "" && !strings.Contains(prompt, style) {
			prompt = "本素材画风以以下设定为准，覆盖正文中的旧画风要求：" + style + "。\n" + prompt
		}
	}
	if asset.ParentID != "" {
		identity := "参考图1仅用于识别同一角色的身份与五官特征，不照搬其年龄、体态、服装或背景。按本次造型描述表现年龄与身体比例，允许幼年、成年等年龄变化；服装、发型、妆容和背景以本次造型为准。输出仍须遵循下述作品角色参考图方案的视图与排版。"
		if !strings.Contains(prompt, identity) {
			prompt = identity + "\n" + prompt
		}
	}
	if notes := strings.TrimSpace(project.Settings.WorldNotes); notes != "" {
		world := "作品世界锚卡（只约束画面，不得改写字幕和时间码）：\n" + notes
		if !strings.Contains(prompt, world) {
			prompt = world + "\n" + prompt
		}
	}
	ratio := production.AssetImageRatio
	if asset.Kind == "character" {
		ratio = settings.CharacterRatio
	}
	if !strings.HasSuffix(prompt, production.WithAssetRatio("", ratio)) {
		prompt = production.WithAssetRatio(prompt, ratio)
	}
	return prompt
}

func (s *Service) PreviewNarrationAssetImagePrompt(user, project string, req NarrationAssetRequest) (map[string]string, error) {
	p, err := s.narrationOwnedProject(user, project)
	if err != nil {
		return nil, err
	}
	assets, err := s.repo.NarrationAssetCatalogue(user, project)
	if err != nil {
		return nil, err
	}
	for _, asset := range assets {
		if asset.ID != req.Asset.ID {
			continue
		}
		asset.Name = strings.TrimSpace(req.Asset.Name)
		asset.Description = strings.TrimSpace(req.Asset.Description)
		asset.ImageStyle = strings.TrimSpace(req.Asset.ImageStyle)
		asset.ImagePrompt = ""
		if len([]rune(asset.Description)) > 12000 || asset.Description == "" {
			return nil, BadAuthRequest("请填写有效的外观描述")
		}
		if err := s.validateNarrationAssetEdits(user, project, []narration.Asset{asset}); err != nil {
			return nil, err
		}
		return map[string]string{"imagePrompt": buildNarrationAssetImagePrompt(p, asset, assets...)}, nil
	}
	return nil, BadAuthRequest("资产不存在")
}
