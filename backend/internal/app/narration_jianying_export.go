package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"
	"yingce/backend/internal/jianying"
	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
)

type NarrationJianyingDraftRequest struct {
	DraftRoot  string `json:"draftRoot"`
	Captions   bool   `json:"captions"`
	Revision   string `json:"revision,omitempty"`
	AllowStale bool   `json:"allowStale,omitempty"`
}
type NarrationJianyingSegment struct {
	Index             int    `json:"index"`
	Title             string `json:"title"`
	Included          bool   `json:"included"`
	Stale             bool   `json:"stale"`
	Reason            string `json:"reason,omitempty"`
	DurationMs        int64  `json:"durationMs"`
	SourceDurationMs  int64  `json:"sourceDurationMs"`
	DurationEstimated bool   `json:"durationEstimated"`
}
type NarrationJianyingPreview struct {
	DraftRoot         string                     `json:"draftRoot"`
	Revision          string                     `json:"revision"`
	TotalSegments     int                        `json:"totalSegments"`
	AvailableSegments int                        `json:"availableSegments"`
	MissingSegments   int                        `json:"missingSegments"`
	StaleSegments     int                        `json:"staleSegments"`
	DurationMs        int64                      `json:"durationMs"`
	MediaBytes        int64                      `json:"mediaBytes"`
	CaptionCount      int                        `json:"captionCount"`
	Segments          []NarrationJianyingSegment `json:"segments"`
	Warnings          []string                   `json:"warnings"`
}
type narrationJianyingMedia struct {
	Resource   *model.Resource
	Clip       jianying.Clip
	SourceInMs int64
}
type narrationJianyingPlan struct {
	Preview       NarrationJianyingPreview
	Title         string
	Width, Height int
	Media         []narrationJianyingMedia
	Captions      []jianying.Caption
}

func (s *Service) PreviewNarrationJianyingDraft(user, id string, req NarrationJianyingDraftRequest) (*NarrationJianyingPreview, error) {
	plan, err := s.planNarrationJianyingDraft(user, id, req)
	if err != nil {
		return nil, err
	}
	return &plan.Preview, nil
}

func (s *Service) planNarrationJianyingDraft(user, id string, req NarrationJianyingDraftRequest) (*narrationJianyingPlan, error) {
	e, err := s.narrationOwnedEpisode(user, id)
	if err != nil {
		return nil, err
	}
	p, err := s.narrationOwnedProject(user, e.ProjectID)
	if err != nil {
		return nil, err
	}
	root, err := jianying.NormalizeRoot(req.DraftRoot)
	if err != nil {
		return nil, BadAuthRequest(err.Error())
	}
	state := narrationState(e)
	if state.NeedsReview {
		return nil, NewAppError(409, "请先核对本集文案与分镜")
	}
	sort.SliceStable(state.Shots, func(i, j int) bool { return state.Shots[i].StartMs < state.Shots[j].StartMs })
	plan := &narrationJianyingPlan{Title: e.Title, Width: 720, Height: 1280, Preview: NarrationJianyingPreview{DraftRoot: root, TotalSegments: len(state.Shots), DurationMs: e.DurationMs, Segments: []NarrationJianyingSegment{}, Warnings: []string{}}}
	if p.AspectRatio == "16:9" {
		plan.Width, plan.Height = 1280, 720
	} else if p.AspectRatio == "1:1" {
		plan.Height = 720
	}
	fingerprints := []any{}
	var cursor int64
	for i, shot := range state.Shots {
		item := NarrationJianyingSegment{Index: i, Title: fmt.Sprintf("镜头 %d", i+1), Stale: shot.AssetsStale, DurationMs: shot.EndMs - shot.StartMs}
		if shot.StartMs != cursor || item.DurationMs <= 0 || shot.SourceInMs < 0 {
			return nil, BadAuthRequest("分镜必须连续覆盖本集 SRT 时间轴")
		}
		cursor = shot.EndMs
		var resource *model.Resource
		if shot.ResourceID == "" {
			item.Reason = "视频尚未就绪"
		} else {
			resource, err = s.repo.ResourceForUser(user, shot.ResourceID)
			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, err
			}
			if err != nil || resource.Status != model.ResourceStatusReady || resource.Kind != "video" || resource.Size <= 0 {
				item.Reason = "视频资源不可用"
			} else {
				item.SourceDurationMs, item.DurationEstimated, err = s.narrationExportDuration(user, resource, state.VideoTakes[shot.ID])
				if err != nil {
					return nil, err
				}
				switch {
				case item.SourceDurationMs <= 0:
					item.Reason = "视频未记录实测时长，且没有可核对的生成时长记录"
				case shot.SourceInMs+item.DurationMs > item.SourceDurationMs:
					label := "视频时长"
					if item.DurationEstimated {
						label = "生成记录估算时长"
					}
					item.Reason = fmt.Sprintf("素材不足：分镜需要 %.3f 秒，取用起点 %.3f 秒，%s %.3f 秒", float64(item.DurationMs)/1000, float64(shot.SourceInMs)/1000, label, float64(item.SourceDurationMs)/1000)
				case !s.narrationDraftResourceReadable(user, resource):
					item.Reason = "视频文件暂不可读取，请检查存储或稍后重试"
				}
			}
		}
		if item.Reason != "" {
			plan.Preview.MissingSegments++
		} else {
			if resource.Size > narrationArchiveMaxBytes-plan.Preview.MediaBytes {
				return nil, BadAuthRequest("本集导出超过 8 GB，请分批下载素材")
			}
			item.Included = true
			plan.Preview.AvailableSegments++
			plan.Preview.MediaBytes += resource.Size
			if item.Stale {
				plan.Preview.StaleSegments++
			}
			ext := strings.ToLower(filepath.Ext(resource.ObjectKey))
			if ext != ".mp4" && ext != ".webm" && ext != ".mov" && ext != ".mkv" {
				ext = map[string]string{"video/webm": ".webm", "video/quicktime": ".mov"}[resource.MimeType]
				if ext == "" {
					ext = ".mp4"
				}
			}
			plan.Media = append(plan.Media, narrationJianyingMedia{Resource: resource, SourceInMs: shot.SourceInMs, Clip: jianying.Clip{FileName: fmt.Sprintf("%03d%s", i+1, ext), Name: item.Title, SourceDurationUs: item.SourceDurationMs * 1000, DurationUs: item.DurationMs * 1000, Width: resource.Width, Height: resource.Height}})
			fingerprints = append(fingerprints, []any{resource.ID, resource.ObjectKey, resource.ETag, resource.Size, resource.DurationMs, resource.UpdatedAt, resource.Provider, resource.StorageSettingID, resource.Endpoint, resource.Bucket, resource.Width, resource.Height})
		}
		plan.Preview.Segments = append(plan.Preview.Segments, item)
	}
	if len(state.Shots) > 0 && cursor != e.DurationMs {
		return nil, BadAuthRequest("分镜没有完整覆盖本集 SRT 时间轴")
	}
	if req.Captions {
		cues, _, err := narration.ParseSRT(e.SRT)
		if err != nil {
			return nil, err
		}
		for _, cue := range cues {
			plan.Captions = append(plan.Captions, jianying.Caption{Text: cue.Text, StartUs: cue.StartMs * 1000, DurationUs: (cue.EndMs - cue.StartMs) * 1000})
		}
	}
	plan.Preview.CaptionCount = len(plan.Captions)
	for _, item := range plan.Preview.Segments {
		if item.Included && item.DurationEstimated {
			plan.Preview.Warnings = append(plan.Preview.Warnings, "部分视频缺少实测时长，已按对应生成记录估算；请在剪映核对片段末尾。估算值不会回写为实测时长。")
			break
		}
	}
	if plan.Preview.MissingSegments > 0 {
		plan.Preview.Warnings = append(plan.Preview.Warnings, "请补齐不可用视频，文案解说不能跳过缺段后压缩 SRT 时间")
	}
	if plan.Preview.StaleSegments > 0 {
		plan.Preview.Warnings = append(plan.Preview.Warnings, "部分镜头使用旧版本视频，下载前需要确认")
	}
	payload, err := json.Marshal([]any{user, id, p.AspectRatio, e.Title, e.SRT, e.DurationMs, root, req.Captions, state.Shots, plan.Preview.Segments, fingerprints})
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(payload)
	plan.Preview.Revision = hex.EncodeToString(digest[:])
	return plan, nil
}

func (s *Service) narrationDraftResourceReadable(user string, resource *model.Resource) bool {
	stream, err := s.OpenResourceRange(user, resource.ID, "bytes=0-0")
	if err != nil {
		return false
	}
	defer stream.Body.Close()
	if file, ok := stream.Body.(*os.File); ok {
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() || info.Size() != resource.Size {
			return false
		}
	}
	_, err = io.CopyN(io.Discard, stream.Body, 1)
	return err == nil
}

func (s *Service) PrepareNarrationJianyingDraft(user, id string, req NarrationJianyingDraftRequest) (*NarrationArchive, error) {
	plan, err := s.planNarrationJianyingDraft(user, id, req)
	if err != nil {
		return nil, err
	}
	preview := plan.Preview
	if req.Revision == "" || req.Revision != preview.Revision {
		return nil, NewAppError(409, "导出清单已变化或尚未检查，请重新检查后再下载")
	}
	if preview.AvailableSegments == 0 || preview.MissingSegments > 0 {
		return nil, BadAuthRequest("请先补齐全部分镜视频，保持原 SRT 时间轴")
	}
	if preview.StaleSegments > 0 && !req.AllowStale {
		return nil, BadAuthRequest("存在过期视频，请确认导出当前旧版本")
	}
	now := time.Now()
	name := jianying.SafeName(plan.Title, "文案解说", 40) + "-" + newID()[:8]
	archive := &NarrationArchive{FileName: name + ".zip", modified: now}
	draft := jianying.Draft{Name: name, Root: preview.DraftRoot, Width: plan.Width, Height: plan.Height, FPS: 30, Now: now, Captions: plan.Captions}
	for _, media := range plan.Media {
		draft.Clips = append(draft.Clips, media.Clip)
		archive.size += media.Resource.Size
		archive.entries = append(archive.entries, narrationArchiveEntry{path: name + "/materials/" + media.Clip.FileName, resourceID: media.Resource.ID, size: media.Resource.Size})
	}
	content, meta, err := jianying.Build(draft)
	if err != nil {
		return nil, err
	}
	// 文案解说的源入点和静音规则由独立适配层表达，不修改短剧的格式生成器。
	var document map[string]any
	if err = json.Unmarshal(content, &document); err != nil {
		return nil, err
	}
	tracks := document["tracks"].([]any)
	segments := tracks[0].(map[string]any)["segments"].([]any)
	for i, value := range segments {
		segment := value.(map[string]any)
		segment["volume"] = 0
		segment["last_nonzero_volume"] = 0
		segment["source_timerange"].(map[string]any)["start"] = plan.Media[i].SourceInMs * 1000
	}
	content, err = json.Marshal(document)
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{"draft_content.json": content, "draft_info.json": content, "draft_meta_info.json": meta, "导入说明.txt": []byte("关闭剪映，将整个草稿文件夹直接解压到填写的草稿目录，不要改名或多套文件夹。重新打开剪映并查看草稿列表。若素材丢失，重新链接 materials 目录。原视频随包提供，草稿按分镜取用起点和 SRT 时码剪辑，原声静音；本机精修与混音不包含在此分镜草稿中。不同剪映版本需实际导入核对。")}
	if req.Captions {
		files["文案字幕.srt"] = []byte(jianying.SRT(plan.Captions))
	}
	if len(preview.Warnings) > 0 {
		files["导入说明.txt"] = append(files["导入说明.txt"], []byte("\n\n本次导出提示：\n"+strings.Join(preview.Warnings, "\n"))...)
	}
	for path, data := range files {
		if err = archive.addData(name+"/"+path, data); err != nil {
			return nil, err
		}
	}
	return archive, nil
}
