package app

import (
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"yingce/backend/internal/model"
)

// Generation estimates are bound to the selected resource, never to the current
// model settings or the storyboard duration. They do not repair measured metadata.
func (s *Service) narrationExportDuration(user string, resource *model.Resource, takes []NarrationVideoTake) (int64, bool, error) {
	if resource.DurationMs > 0 {
		return resource.DurationMs, false, nil
	}
	for _, take := range takes {
		if take.ResourceID != resource.ID || take.Source != "generated" || take.TaskID == "" {
			continue
		}
		task, err := s.repo.TaskForUser(user, take.TaskID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			continue
		}
		if err != nil {
			return 0, false, err
		}
		if task.Status != model.TaskStatusSucceeded || task.Type != "canvas_video" {
			continue
		}
		var result struct {
			Video struct {
				ResourceID string `json:"resourceId"`
			} `json:"video"`
		}
		if json.Unmarshal([]byte(task.ResultJSON), &result) != nil || result.Video.ResourceID != resource.ID {
			continue
		}
		seconds, err := s.repo.NarrationVideoRequestedSeconds(user, task.ID, task.ProviderRequestID)
		if err != nil {
			return 0, false, err
		}
		if seconds > 0 {
			return int64(seconds) * 1000, true, nil
		}
	}
	return 0, false, nil
}
