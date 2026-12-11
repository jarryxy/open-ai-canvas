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
	Source     string    `json:"source,omitempty"`
	DurationMs int64     `json:"durationMs,omitempty"`
}

type NarrationFinalRequest struct {
	ResourceID        string `json:"resourceId"`
	RenderHash        string `json:"renderHash"`
	Source            string `json:"source,omitempty"`
	DurationMs        int64  `json:"durationMs,omitempty"`
	ExpectedStateHash string `json:"expectedStateHash,omitempty"`
}

// 只跟踪影响成片的输入，保存成片本身和媒体放行不会使成片过期。
func narrationRenderHash(p *model.NarrationProject, e *model.NarrationEpisode, state NarrationState) string {
	assets := narration.VisualAssets(state.Assets)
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

func (d *NarrationDetail) hasCurrentFinal() bool {
	return d.Final != nil && d.Final.ResourceID != "" && !d.FinalStale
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
	if strings.TrimSpace(req.ResourceID) == "" || len(req.RenderHash) != 64 {
		return nil, BadAuthRequest("需要已上传的成片资源和合成版本")
	}
	if req.Source != "timeline" && req.Source != "storyboard" {
		return nil, BadAuthRequest("成片来源无效")
	}
	if req.DurationMs <= 0 || len(req.ExpectedStateHash) != 64 {
		return nil, BadAuthRequest("本机导出需要视频时长与分集状态")
	}
	state := narrationState(e)
	hash := narrationRenderHash(p, e, state)
	if final := state.Final; final != nil && final.ResourceID == req.ResourceID && final.RenderHash == hash && final.Source == req.Source && !state.NeedsReview && req.RenderHash == hash && req.DurationMs == final.DurationMs {
		return s.NarrationEpisode(user, id)
	}
	if hash != req.RenderHash || req.ExpectedStateHash != fmt.Sprintf("%x", sha256.Sum256([]byte(e.StateJSON))) {
		return nil, &AppError{Status: 409, Code: 409, Reason: "narration_render_conflict", Message: "合成输入已更新，请重新生成成片后保存"}
	}
	if state.NeedsReview || len(state.Shots) == 0 {
		return nil, BadAuthRequest("请先确认分镜并完成本集镜头视频")
	}
	for _, shot := range state.Shots {
		if shot.ResourceID == "" {
			return nil, BadAuthRequest("请先完成本集全部镜头视频")
		}
	}
	resource, err := s.repo.ResourceForUser(user, req.ResourceID)
	if err != nil {
		return nil, narrationError(err)
	}
	if err = validateProductionFinalResource(resource); err != nil {
		return nil, err
	}
	if resource.DurationMs != req.DurationMs {
		return nil, BadAuthRequest("成片资源时长与本机导出不一致")
	}
	if err = s.validateNarrationResources(user, state); err != nil {
		return nil, err
	}
	if state.Final != nil {
		state.FinalHistory = append(state.FinalHistory, *state.Final)
	}
	state.Final = &NarrationFinal{ResourceID: resource.ID, RenderHash: hash, SavedAt: time.Now(), Source: req.Source, DurationMs: resource.DurationMs}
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
