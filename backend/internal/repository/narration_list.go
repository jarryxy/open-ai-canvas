package repository

import "yingce/backend/internal/model"

type NarrationBillingTotal struct {
	ProjectID         string
	SpentMicrocredits int64
	HeldMicrocredits  int64
}

func (r *Repository) NarrationListEpisodes(user string, ids []string) ([]model.NarrationEpisode, error) {
	out := []model.NarrationEpisode{}
	if len(ids) == 0 {
		return out, nil
	}
	err := r.db.Where("user_id = ? AND project_id IN ?", user, ids).Find(&out).Error
	return out, err
}

// EXISTS prevents duplicate task bindings from counting the same order twice.
func (r *Repository) NarrationBillingTotals(user string, ids []string) ([]NarrationBillingTotal, error) {
	out := []NarrationBillingTotal{}
	if len(ids) == 0 {
		return out, nil
	}
	err := r.db.Table("narration_projects AS p").
		Select(`p.id AS project_id,
COALESCE(SUM(CASE WHEN b.status = ? THEN b.actual_amount_microcredits ELSE 0 END), 0) AS spent_microcredits,
COALESCE(SUM(CASE WHEN b.status IN (?, ?) THEN 0 ELSE b.amount_microcredits END), 0) AS held_microcredits`, model.BillingStatusSettled, model.BillingStatusSettled, model.BillingStatusRefunded).
		Joins(`JOIN tasks AS t ON t.user_id = p.user_id AND (
EXISTS (SELECT 1 FROM narration_tasks AS nt JOIN narration_episodes AS e ON e.id = nt.episode_id WHERE nt.task_id = t.id AND e.project_id = p.id AND e.user_id = p.user_id)
OR EXISTS (SELECT 1 FROM canvas_projects AS c WHERE c.id = p.canvas_id AND c.user_id = p.user_id AND t.project_id = c.id))`).
		Joins("JOIN billing_orders AS b ON b.id = t.billing_order_id AND b.user_id = p.user_id").
		Where("p.user_id = ? AND p.id IN ?", user, ids).
		Group("p.id").Scan(&out).Error
	return out, err
}
