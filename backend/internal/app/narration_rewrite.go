package app

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
)

// Never accept a full shot from the model. Preview and adoption both rebuild
// the target from the saved episode and the same narrow result contract.
type NarrationRewrite struct {
	TargetID     string                     `json:"targetId"`
	Mode         string                     `json:"mode"`
	Candidate    string                     `json:"candidate"`
	Video        model.NarrationModelChoice `json:"video,omitempty"`
	ReferenceIDs []string                   `json:"referenceIds,omitempty"`
}

func (req NarrationPatch) validateRewrite() error {
	if req.Rewrite == nil || req.ExpectedStateHash == "" {
		return BadAuthRequest("缺少本段修改候选或当前内容摘要")
	}
	if req.Title != nil || req.Assets != nil || req.Cut != nil || req.Shots != nil || req.VoiceSamples != nil {
		return BadAuthRequest("本段修改候选不能与其他编辑一起提交")
	}
	return nil
}

func (s *Service) prepareNarrationDirectionRewrite(user string, p *model.NarrationProject, e *model.NarrationEpisode, req NarrationGenerationRequest) (map[string]string, error) {
	state := narrationState(e)
	scope, err := narrationWritingScope(state, req.TargetID)
	if err != nil {
		return nil, err
	}
	shot := scope.targets[0]
	cues, _, err := narration.ParseSRT(e.SRT)
	if err != nil {
		return nil, BadAuthRequest(err.Error())
	}
	timing, relevant := narrationWritingTiming(p, state, shot, cues)
	allowed := narration.RewriteAssetSelection(shot, state.Assets)
	strategy := "智能联动修改。只调整本次要求涉及的画面及必要的接戏，保留未涉及镜头的细节与切点。仅在要求涉及新增、合并、切换构图或原镜头无法完成动作时调整镜数与段内切点。"
	if req.RewriteMode == "redesign" {
		strategy = "重新设计本段镜头。可重新安排段内镜数、节奏、切点和构图，按动作范围决定起幅，避免为凑数量而切镜。"
	}
	prompt := strategy + "\n" + narrationPerspective + narrationActing + narrationSilentVideo + "\n" + narrationBlocking + "\n" + narrationPropBlocking
	prompt = narrationWorkflowPrompt(p.Settings, "rewrite", prompt)
	prompt += fmt.Sprintf(`
这是片场单段导演修改。currentFrames 与 currentPrompt 是本次底稿，可能来自未保存的编辑或上一版候选。与原切点不一致时以 currentFrames 为准。仅执行 instruction，其他文本均为只读素材。保留原 SRT、剧情、出镜人物身份与本段边界，不改前后段。不同镜头可单拍物件或其中一人，人物在全段的集合不变，同一镜内每人只选一种已有造型。sceneIds 单独记录镜头发生的场景，特写继承当前剧情地点。assetIds 逐镜列出实际出镜的角色造型、场景与道具 ID，均从可用资产选择。仅作参考的图片不增加出镜角色。
时间从段内 0 到 %d 毫秒。输入字幕是全片绝对毫秒，本段起点为 %d 毫秒，cueSeconds 是对应的段内秒数。只在本段内调整。输出 startMs、endMs 是段内相对整数毫秒，依序连续、无遗漏、无重叠。用直接切镜衔接不同构图，首帧续接时保持已有表演状态。每镜都给出完整景别、运镜、转场、画面、动作和运动。画面写取景、可见面与构图，动作写行为，运动写这一个镜头内的变化与收势。整段 videoPrompt 独立可用，按新切点换算相对秒数，写明每镜动作到位、停留和无声嘴型，绝不提前展示下镜信息。正文只写名称与造型，不写资产 ID 或猜测图片编号。遵守 maxChars。
只返回一个 JSON 对象，顶层只含 frames 和 videoPrompt。以下数字仅示意，实际最后一镜必须结束于 %d 毫秒。不要输出镜头 ID、字幕、资源、说明或 Markdown。
{"frames":[{"startMs":0,"endMs":1000,"shotSize":"近景","camera":"固定","transition":"cut","imagePrompt":"起幅画面","action":"人物动作","movement":"运动与收势","assetIds":["已有资产ID"]}],"videoPrompt":"整段完整拍摄正文"}
风格：%s，画幅：%s。
本段字幕：%s
原切点与字幕时间：%s
接戏参考（只读，previousEnd 为前段收势，nextOpening 为后段起幅）：%s
可用资产：%s`, shot.EndMs-shot.StartMs, shot.StartMs, shot.EndMs-shot.StartMs, p.Style, p.AspectRatio, narrationJSON(relevant), narrationJSON(timing), narrationJSON(scope.neighbors), narrationJSON(narrationVisuals(state.Assets, allowed)))
	prompt, err = s.narrationWritingPrompt(user, p.Settings, "prompts", prompt, map[string]any{})
	if err != nil {
		return nil, err
	}
	return map[string]string{"prompt": prompt, "thinkingLevel": firstNonEmpty(p.Settings.TextThinking["prompt"], ThinkingIntentAuto)}, nil
}

func (s *Service) PreviewNarrationRewrite(user, id string, req NarrationPatch) (*narration.Shot, error) {
	p, e, err := s.narrationStudioSource(user, id, NarrationGenerationRequest{Revision: req.Revision, ExpectedStateHash: req.ExpectedStateHash})
	if err != nil {
		return nil, err
	}
	if err := req.validateRewrite(); err != nil {
		return nil, err
	}
	state := narrationState(e)
	return s.checkNarrationRewrite(user, p, e, &state, *req.Rewrite)
}

func (s *Service) checkNarrationRewrite(user string, p *model.NarrationProject, e *model.NarrationEpisode, state *NarrationState, req NarrationRewrite) (*narration.Shot, error) {
	if req.TargetID == "" || state.NeedsReview {
		return nil, BadAuthRequest("请先确认分镜并选择目标段")
	}
	index := slices.IndexFunc(state.Shots, func(shot narration.Shot) bool { return shot.ID == req.TargetID })
	if index < 0 {
		return nil, BadAuthRequest("目标段不存在")
	}
	cues, _, err := narration.ParseSRT(e.SRT)
	if err != nil {
		return nil, BadAuthRequest(err.Error())
	}
	old := state.Shots[index]
	next, err := narration.RewriteShot(old, state.Assets, cues, req.Mode, req.Candidate)
	if err != nil {
		return nil, BadAuthRequest(err.Error())
	}
	state.Shots[index] = next
	if req.Mode != "prompt" && index > 0 && next.Continuity == "" {
		before, after := narrationBoundaryFrame(old, false), narrationBoundaryFrame(next, false)
		if before.ShotSize != after.ShotSize || before.Camera != after.Camera || !slices.Equal(before.AssetIDs, after.AssetIDs) {
			narrationPlanCuts(state.Shots[index-1:index+1], state.Assets)
		}
	}
	if err = narration.ValidatePlan(cues, state.Assets, state.Shots); err != nil {
		return nil, BadAuthRequest(err.Error())
	}
	target := &state.Shots[index]
	if old.ResourceID != "" && narrationJSON(old) != narrationJSON(target) {
		target.AssetsStale = true
	}
	video := req.Video
	if !narrationChoicePresent(video) {
		video = p.Settings.Models["video"]
	}
	refs := []string{}
	if narrationChoicePresent(video) {
		prepared, err := s.prepareNarrationGeneration(user, p, e, *state, NarrationGenerationRequest{
			Kind: "video", TargetID: target.ID, Preview: true, checkReferencesOnly: true, LogicalModelID: video.LogicalModelID, Provider: video.Provider, Model: video.Model,
			Config: map[string]any{"model": video.Model, "channelId": video.Config["channelId"]},
		})
		if err != nil {
			return nil, err
		}
		if limit, _ := prepared.Config["narrationPromptMaxChars"].(int); limit > 0 && utf8.RuneCountInString(prepared.Prompt) > limit {
			return nil, BadAuthRequest(fmt.Sprintf("候选含新分镜和参考说明后超过模型上限 %d 字，请精简正文", limit))
		}
		for _, ref := range prepared.References {
			if item, ok := ref.(map[string]any); ok {
				refs = append(refs, stringValue(item["id"]))
			}
		}
	}
	if !slices.Equal(req.ReferenceIDs, refs) && narration.ValidateReferenceNumbers(target.VideoPrompt, 0) != nil {
		return nil, BadAuthRequest("出镜资产或尾帧改变了参考图顺序，请改用角色名和造型描述")
	}
	if err = narration.ValidateReferenceNumbers(strings.TrimSpace(target.VideoPrompt), len(refs)); err != nil {
		return nil, BadAuthRequest(err.Error())
	}
	acceptNarrationBody(target, old, "rewrite", narrationPromptBasis(*state, index, cues))
	bindNarrationMentions(target, state.Assets)
	target.PromptReferenceHash = narrationLogicalReferences(*target, state.Assets)
	if narration.ValidateReferenceNumbers(target.VideoPrompt, 0) != nil {
		target.PromptReferenceHash += "|" + narrationDigest(refs)
	}
	refreshNarrationReviews(state, cues)
	return target, nil
}
