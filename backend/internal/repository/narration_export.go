package repository

import "yingce/backend/internal/model"

// NarrationVideoRequestedSeconds reads only successful creation records for the
// completed task's upstream request. Conflicting records are not a usable estimate.
func (r *Repository) NarrationVideoRequestedSeconds(userID, taskID, providerRequestID string) (int, error) {
	if userID == "" || taskID == "" || providerRequestID == "" {
		return 0, nil
	}
	var seconds []int
	err := r.db.Model(&model.ApiCallLog{}).
		Where("user_id = ? AND task_id = ? AND provider_request_id = ? AND capability = ? AND request_kind = ? AND status = ? AND status_code >= 200 AND status_code < 300 AND video_seconds > 0", userID, taskID, providerRequestID, "video", "create", model.ApiCallStatusSucceeded).
		Distinct("video_seconds").Limit(2).Pluck("video_seconds", &seconds).Error
	if err != nil {
		return 0, err
	}
	if len(seconds) != 1 || seconds[0] > 86400 {
		return 0, nil
	}
	return seconds[0], nil
}
