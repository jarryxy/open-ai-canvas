package app

import (
	"crypto/sha256"
	"fmt"
	"strings"

	"yingce/backend/internal/repository"
)

type NarrationWorkflowAction struct {
	Revision          int64  `json:"revision"`
	ExpectedStateHash string `json:"expectedStateHash"`
	Action            string `json:"action"`
}

// Workflow decisions do not change content revisions or orphan in-flight tasks.
func (s *Service) ActNarrationEpisode(user, id string, req NarrationWorkflowAction) (*NarrationDetail, error) {
	d, err := s.NarrationEpisode(user, id)
	if err != nil {
		return nil, err
	}
	if req.Revision != d.Episode.Revision {
		return nil, narrationError(repository.ErrNarrationRevision)
	}
	previous := d.Episode.StateJSON
	if req.ExpectedStateHash == "" || req.ExpectedStateHash != fmt.Sprintf("%x", sha256.Sum256([]byte(previous))) {
		return nil, &AppError{Status: 409, Code: 409, Reason: "narration_state_conflict", Message: "本集内容已更新，请重新载入后确认"}
	}
	p, err := s.narrationOwnedProject(user, d.Episode.ProjectID)
	if err != nil {
		return nil, err
	}
	if d.NeedsReview || len(d.Shots) == 0 {
		return nil, BadAuthRequest("请先核对当前 SRT 与分镜")
	}
	for _, shot := range d.Shots {
		if shot.PromptStatus == "review" {
			return nil, BadAuthRequest("请先核对变更分镜的视频提示词")
		}
		if strings.TrimSpace(shot.VideoPrompt) == "" && shot.ResourceID == "" {
			return nil, BadAuthRequest("请先完成本集全部视频提示词")
		}
	}
	switch req.Action {
	case "approve":
		if !narrationNeedsApproval(p, d) {
			return nil, BadAuthRequest("本集当前无需审阅")
		}
		d.Approved = true
	case "generate-media":
		if p.Settings.MediaMode != "manual" || d.MediaReleased {
			return nil, BadAuthRequest("本集当前无需手动开始生成")
		}
		if narrationNeedsApproval(p, d) {
			return nil, BadAuthRequest("请先通过本集审阅")
		}
		d.MediaReleased = true
	case "approve-sample":
		episodes, readErr := s.repo.NarrationEpisodes(user, p.ID)
		if readErr != nil {
			return nil, readErr
		}
		if p.Settings.ReviewMode != "sample" || len(episodes) == 0 || episodes[0].ID != id || d.SampleApproved {
			return nil, BadAuthRequest("仅可确认当前作品的首集样片")
		}
		if !d.hasCurrentFinal() {
			return nil, BadAuthRequest("请先合成并保存最新版首集样片")
		}
		for _, shot := range d.Shots {
			if shot.ResourceID == "" {
				return nil, BadAuthRequest("请先完成首集全部镜头视频")
			}
		}
		d.SampleApproved = true
	default:
		return nil, BadAuthRequest("未知的制作操作")
	}
	if err = s.validateNarrationResources(user, d.NarrationState); err != nil {
		return nil, err
	}
	d.Episode.StateJSON = narrationJSON(d.NarrationState)
	if err = s.repo.ApplyNarrationWorkflow(d.Episode, previous, p.Revision); err != nil {
		return nil, narrationSettingsError(err)
	}
	return s.NarrationEpisode(user, id)
}
