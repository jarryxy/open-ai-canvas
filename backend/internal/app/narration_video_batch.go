package app

import (
	"fmt"
	"strings"
	"time"

	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"
)

const narrationVideoAccountWait = "等待账号任务空位"

type NarrationVideoBatchRequest struct {
	Revision          int64    `json:"revision"`
	ExpectedRevision  int64    `json:"expectedRevision"`
	ExpectedStateHash string   `json:"expectedStateHash"`
	TargetIDs         []string `json:"targetIds"`
}

func (s *Service) QueueNarrationVideos(user, id string, req NarrationVideoBatchRequest) ([]model.NarrationJob, error) {
	d, err := s.NarrationEpisode(user, id)
	if err != nil {
		return nil, err
	}
	if req.Revision != d.Episode.Revision || req.ExpectedStateHash != d.StateHash {
		return nil, narrationError(repository.ErrNarrationRevision)
	}
	p, err := s.narrationOwnedProject(user, d.Episode.ProjectID)
	if err != nil {
		return nil, err
	}
	if p.Revision != req.ExpectedRevision {
		return nil, narrationSettingsError(repository.ErrNarrationSettingsRevision)
	}
	if d.NeedsReview || len(req.TargetIDs) == 0 || len(req.TargetIDs) > len(d.Shots) {
		return nil, BadAuthRequest("请核对分镜并选择要生成的段落")
	}
	if !narrationChoicePresent(p.Settings.Models["video"]) {
		return nil, BadAuthRequest("请先选择视频模型")
	}
	if p.Settings.SoundMode == narrationAudible {
		profile := s.narrationProjectProfile(p)
		if profile == nil || !profile.GenerateAudio {
			return nil, BadAuthRequest(narrationUnsupportedSound)
		}
	}
	targets := map[string]bool{}
	for _, target := range req.TargetIDs {
		if target == "" || targets[target] {
			return nil, BadAuthRequest("目标段为空或重复")
		}
		targets[target] = true
	}
	batch := newID()
	now := time.Now()
	jobs := make([]model.NarrationJob, 0, len(targets))
	for i, shot := range d.Shots {
		if !targets[shot.ID] {
			continue
		}
		if strings.TrimSpace(shot.VideoPrompt) == "" || shot.PromptStatus == "review" || shot.PromptStatus == "missing" {
			return nil, BadAuthRequest(fmt.Sprintf("第 %d 段提示词未就绪", i+1))
		}
		if conflict := narrationSoundConflict(p.Settings.SoundMode, shot.VideoPrompt); conflict != "" {
			return nil, BadAuthRequest(fmt.Sprintf("第 %d 段%s", i+1, conflict))
		}
		job := newNarrationJob(p, d, "video", shot.ID)
		job.Regenerate = true
		job.BatchID = batch
		job.CreatedAt = now.Add(time.Duration(i) * time.Microsecond)
		jobs = append(jobs, job)
	}
	if len(jobs) != len(targets) {
		return nil, BadAuthRequest("目标段不存在")
	}
	if err = s.repo.EnqueueNarrationJobs(user, p.ID, p.Revision, jobs, d.Episode); err != nil {
		return nil, narrationSettingsError(err)
	}
	return jobs, nil
}

func (s *Service) CancelNarrationVideos(user, id, batch, job string, all bool) (int64, error) {
	e, err := s.narrationOwnedEpisode(user, id)
	if err != nil {
		return 0, err
	}
	if batch == "" || (job == "") != all {
		return 0, BadAuthRequest("请指定撤出的作业或明确停止整批")
	}
	return s.repo.CancelNarrationVideos(user, e, batch, job)
}

// 每轮按分集建立一次索引，避免为每个等待中的段落重新扫描全部任务和分镜。
type narrationVideoQueue struct {
	positions map[string]int
	resources map[string]string
	jobs      map[string]*model.NarrationJob
	latest    map[string]NarrationTaskView
}

func narrationJobsByEpisode(jobs []model.NarrationJob) map[string][]*model.NarrationJob {
	out := map[string][]*model.NarrationJob{}
	for i := range jobs {
		j := &jobs[i]
		out[j.EpisodeID] = append(out[j.EpisodeID], j)
	}
	return out
}

func narrationVideoQueueFor(d *NarrationDetail, jobs []*model.NarrationJob) narrationVideoQueue {
	q := narrationVideoQueue{map[string]int{}, map[string]string{}, map[string]*model.NarrationJob{}, narrationLatestTasks(d)}
	for i, shot := range d.Shots {
		q.positions[shot.ID] = i + 1
		q.resources[shot.ID] = shot.ResourceID
	}
	for _, j := range jobs {
		if j.Kind == "video" && j.Revision == d.Episode.Revision {
			q.jobs[j.TargetID] = j
		}
	}
	return q
}

// 同批重拍必须等待本次任务的采用回执，不能因前镜保留着旧视频就提前派发。
func (q narrationVideoQueue) dependency(job model.NarrationJob) (string, bool) {
	parent := job.ParentID
	if parent == "" {
		return "", false
	}
	if q.positions[parent] == 0 {
		return "前镜已变化，请重新核对分镜", true
	}
	label := fmt.Sprintf("第 %d 段", q.positions[parent])
	row, found := q.latest[narrationTaskSlot("video", parent)]
	if j := q.jobs[parent]; j != nil && j.BatchID == job.BatchID {
		// 用户处理前镜后单独重试后段时，允许使用已采用的较新结果。
		replaced := found && row.Applied && row.CreatedAt.After(j.UpdatedAt) && job.CreatedAt.After(row.CreatedAt)
		switch j.Status {
		case "queued", "dispatching":
			return "等待" + label + "视频生成", false
		case "submitted":
			if !replaced && (!found || row.TaskID != j.TaskID) {
				return label + "任务已变化，请核对后重试", true
			}
		default:
			if !replaced {
				return label + "未完成，请先处理前镜", true
			}
		}
	}
	if found && !row.Applied {
		if row.ApplyError != "" {
			return label + "回写失败，请先重试保存", true
		}
		if row.Task == nil || row.Task.Status == "queued" || row.Task.Status == "running" || row.Task.Status == "pending" {
			return "等待" + label + "视频生成", false
		}
		if row.Task.Status == "succeeded" {
			return "等待" + label + "视频保存", false
		}
		return label + "视频生成失败或取消", true
	}
	if q.resources[parent] == "" {
		return label + "尚未采用视频，请先完成前镜", true
	}
	return "", false
}
