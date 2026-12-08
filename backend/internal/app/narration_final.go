package app

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"time"
	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
)

type NarrationFinal struct {
	ResourceID string    `json:"resourceId"`
	RenderHash string    `json:"renderHash"`
	SavedAt    time.Time `json:"savedAt"`
}

type NarrationFinalRequest struct {
	ResourceID string          `json:"resourceId"`
	RenderHash string          `json:"renderHash"`
	Cut        *map[string]any `json:"cut"`
}

// 只跟踪影响成片的输入，保存成片本身和媒体放行不会使成片过期。
func narrationRenderHash(p *model.NarrationProject, e *model.NarrationEpisode, state NarrationState) string {
	assets := append([]narration.Asset(nil), state.Assets...)
	for i := range assets {
		assets[i].Versions = nil
		assets[i].Version = 0
		assets[i].Locked = false
		assets[i].Category = ""
		assets[i].Aliases = nil
		assets[i].SourceProjectID = ""
		assets[i].SourceAssetID = ""
	}
	input := map[string]any{"srt": e.SRT, "durationMs": e.DurationMs, "assets": assets, "shots": state.Shots, "cut": state.Cut, "aspectRatio": p.AspectRatio, "storyboard": p.Settings.Storyboard}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(narrationJSON(input))))
}

func (s *Service) SaveNarrationFinal(user, id string, req NarrationFinalRequest) (*NarrationDetail, error) {
	e, err := s.narrationOwnedEpisode(user, id)
	if err != nil {
		return nil, err
	}
	p, err := s.narrationOwnedProject(user, e.ProjectID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.ResourceID) == "" || len(req.RenderHash) != 64 || req.Cut == nil {
		return nil, BadAuthRequest("需要已上传的成片资源、合成版本和剪辑设置")
	}
	state := narrationState(e)
	hash := narrationRenderHash(p, e, state)
	if state.Final != nil && state.Final.ResourceID == req.ResourceID && state.Final.RenderHash == hash && narrationJSON(state.Cut) == narrationJSON(*req.Cut) && !state.NeedsReview {
		return s.NarrationEpisode(user, id)
	}
	if hash != req.RenderHash {
		return nil, &AppError{Status: 409, Code: 409, Reason: "narration_render_conflict", Message: "合成输入已更新，请重新生成成片后保存"}
	}
	if state.NeedsReview || len(state.Shots) == 0 {
		return nil, BadAuthRequest("请先确认分镜并完成本集镜头视频")
	}
	if _, edited := (*req.Cut)["editClips"]; !edited {
		for _, shot := range state.Shots {
			if shot.ResourceID == "" {
				return nil, BadAuthRequest("请先完成本集全部镜头视频")
			}
		}
	}
	if err = s.validateNarrationCut(user, *req.Cut, e.DurationMs, true); err != nil {
		return nil, err
	}
	resource, err := s.repo.ResourceForUser(user, req.ResourceID)
	if err != nil {
		return nil, narrationError(err)
	}
	if err = validateProductionFinalResource(resource); err != nil {
		return nil, err
	}
	// 与 30fps 合成的帧边界误差一致；不能把别的时长视频登记为本集成片。
	if delta := resource.DurationMs - e.DurationMs; delta < -100 || delta > 100 {
		return nil, BadAuthRequest("成片时长与本集 SRT 不一致")
	}
	state.Cut = *req.Cut
	if err = s.validateNarrationResources(user, state); err != nil {
		return nil, err
	}
	state.Final = &NarrationFinal{ResourceID: resource.ID, RenderHash: narrationRenderHash(p, e, state), SavedAt: time.Now()}
	previous := e.StateJSON
	e.StateJSON = narrationJSON(state)
	if len(e.StateJSON) > 2<<20 {
		return nil, BadAuthRequest("本集编辑数据过大")
	}
	if err = s.repo.SaveNarrationFinalState(e, previous, p.Revision); err != nil {
		return nil, narrationError(err)
	}
	return s.NarrationEpisode(user, id)
}

func validateProductionFinalResource(resource *model.Resource) error {
	if resource.Kind != "video" || resource.Status != model.ResourceStatusReady || resource.MimeType != "video/mp4" || resource.DurationMs <= 0 {
		return BadAuthRequest("成片必须是已就绪且带时长的 MP4 视频")
	}
	return nil
}
