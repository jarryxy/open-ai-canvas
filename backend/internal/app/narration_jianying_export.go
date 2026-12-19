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
	SourceVolumes map[string]struct {
		ResourceID string   `json:"resourceId"`
		Volume     *float64 `json:"volume"`
	} `json:"sourceVolumes,omitempty"`
	Mode            string `json:"mode,omitempty"`
	DraftRoot       string `json:"draftRoot"`
	Captions        bool   `json:"captions"`
	Revision        string `json:"revision,omitempty"`
	AllowIncomplete bool   `json:"allowIncomplete,omitempty"`
	AllowStale      bool   `json:"allowStale,omitempty"`
}
type NarrationJianyingSegment struct {
	Volume            float64 `json:"volume"`
	Index             int     `json:"index"`
	Title             string  `json:"title"`
	Included          bool    `json:"included"`
	Stale             bool    `json:"stale"`
	Reason            string  `json:"reason,omitempty"`
	DurationMs        int64   `json:"durationMs"`
	SourceDurationMs  int64   `json:"sourceDurationMs"`
	DurationEstimated bool    `json:"durationEstimated"`
}
type NarrationJianyingPreview struct {
	Mode              string                     `json:"mode"`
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
	Resource *model.Resource
	Clip     jianying.Clip
}
type narrationJianyingPlan struct {
	OriginalSRT   string
	EditList      strings.Builder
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
	plan := &narrationJianyingPlan{Title: e.Title, Width: 720, Height: 1280, Preview: NarrationJianyingPreview{DraftRoot: root, TotalSegments: len(state.Shots), Segments: []NarrationJianyingSegment{}, Warnings: []string{}}}
	if req.Mode == "" {
		req.Mode = "formal"
	}
	if req.Mode != "formal" && req.Mode != "rough" {
		return nil, BadAuthRequest("请选择正式交付或可用素材粗剪")
	}
	formal := req.Mode == "formal"
	plan.Preview.Mode = req.Mode
	if p.AspectRatio == "16:9" {
		plan.Width, plan.Height = 1280, 720
	} else if p.AspectRatio == "1:1" {
		plan.Height = 720
	}
	fingerprints := []any{}
	var cues []narration.Cue
	if req.Captions || formal {
		cues, _, err = narration.ParseSRT(e.SRT)
		if err != nil {
			return nil, BadAuthRequest(err.Error())
		}
	}
	if formal {
		var cursor int64
		for i, shot := range state.Shots {
			if shot.StartMs != cursor || shot.EndMs <= cursor {
				return nil, BadAuthRequest(fmt.Sprintf("第 %d 段时间轴有空缺、重叠或时长无效，请先核对分镜", i+1))
			}
			cursor = shot.EndMs
		}
		if cursor == 0 || cursor != e.DurationMs || cursor != narration.Duration(cues) {
			return nil, BadAuthRequest("正式交付需要分镜从零完整覆盖原 SRT 时间轴")
		}
		if req.Captions {
			plan.OriginalSRT = e.SRT
			for _, cue := range cues {
				plan.Captions = append(plan.Captions, jianying.Caption{Text: cue.Text, StartUs: cue.StartMs * 1000, DurationUs: (cue.EndMs - cue.StartMs) * 1000})
			}
		}
	}
	plan.EditList.WriteString("逐镜剪辑清单（时间单位为毫秒，区间含起点、不含终点）\n")
	for i, shot := range state.Shots {
		item := NarrationJianyingSegment{Index: i, Title: fmt.Sprintf("镜头 %d", i+1), Stale: shot.AssetsStale}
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
				case item.SourceDurationMs > 24*60*60*1000 || shot.SourceInMs < 0 || shot.SourceInMs >= item.SourceDurationMs:
					item.Reason = "视频时长或取用起点无效"
				case formal && item.SourceDurationMs-shot.SourceInMs < shot.EndMs-shot.StartMs:
					item.Reason = fmt.Sprintf("可用时长不足，取用起点后剩余 %d 毫秒，需要 %d 毫秒", item.SourceDurationMs-shot.SourceInMs, shot.EndMs-shot.StartMs)
				case !s.narrationDraftResourceReadable(user, resource):
					item.Reason = "视频文件暂不可读取，请检查存储或稍后重试"
				}
			}
		}
		if item.Reason != "" {
			plan.Preview.MissingSegments++
			fmt.Fprintf(&plan.EditList, "\n第 %d 段  原时间 %d–%d  跳过（%s）\n", i+1, shot.StartMs, shot.EndMs, item.Reason)
		} else {
			if resource.Size > narrationArchiveMaxBytes-plan.Preview.MediaBytes {
				return nil, BadAuthRequest("本集导出超过 8 GB，请分批下载素材")
			}
			item.DurationMs = shot.EndMs - shot.StartMs
			if !formal {
				item.DurationMs = item.SourceDurationMs - shot.SourceInMs
				for _, take := range state.VideoTakes[shot.ID] {
					if take.ResourceID == shot.ResourceID {
						if take.ContentDurationMs > 0 {
							item.DurationMs = min(item.DurationMs, take.ContentDurationMs)
						}
						break
					}
				}
				plan.Captions = append(plan.Captions, narrationDraftCaptions(cues, shot, plan.Preview.DurationMs, item.DurationMs)...)
			}
			plan.Preview.DurationMs += item.DurationMs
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
			if p.Settings.SoundMode == narrationAudible {
				item.Volume = 1
			}
			if mix, ok := req.SourceVolumes[shot.ID]; ok && mix.ResourceID == resource.ID {
				if mix.Volume == nil || *mix.Volume < 0 || *mix.Volume > 1 {
					return nil, BadAuthRequest("素材原声音量须在 0 到 1 之间")
				}
				item.Volume = *mix.Volume
			}
			plan.Media = append(plan.Media, narrationJianyingMedia{Resource: resource, Clip: jianying.Clip{Volume: &item.Volume, SourceInUs: shot.SourceInMs * 1000, FileName: fmt.Sprintf("%03d%s", i+1, ext), Name: item.Title, SourceDurationUs: item.SourceDurationMs * 1000, DurationUs: item.DurationMs * 1000, Width: resource.Width, Height: resource.Height}})
			fmt.Fprintf(&plan.EditList, "\n第 %d 段  %03d%s  原时间 %d–%d  草稿 %d–%d  素材取用 %d–%d", i+1, i+1, ext, shot.StartMs, shot.EndMs, plan.Preview.DurationMs-item.DurationMs, plan.Preview.DurationMs, shot.SourceInMs, shot.SourceInMs+item.DurationMs)
			if item.Stale {
				plan.EditList.WriteString("  旧版本")
			}
			if item.DurationEstimated {
				plan.EditList.WriteString("  时长估算")
			}
			plan.EditList.WriteString("\n")
			for j, frame := range narrationVisualFrames(shot) {
				fmt.Fprintf(&plan.EditList, "  镜 %d  段内计划 %d–%d  %s\n", j+1, frame.StartMs-shot.StartMs, frame.EndMs-shot.StartMs, frame.Action)
			}
			fingerprints = append(fingerprints, []any{resource.ID, resource.ObjectKey, resource.ETag, resource.Size, resource.DurationMs, resource.UpdatedAt, resource.Provider, resource.StorageSettingID, resource.Endpoint, resource.Bucket, resource.Width, resource.Height})
		}
		plan.Preview.Segments = append(plan.Preview.Segments, item)
	}
	plan.Preview.CaptionCount = len(plan.Captions)
	for _, item := range plan.Preview.Segments {
		if item.Included && item.DurationEstimated {
			plan.Preview.Warnings = append(plan.Preview.Warnings, "部分视频缺少实测时长，已按对应生成记录估算；请在剪映核对片段末尾。估算值不会回写为实测时长。")
			break
		}
	}
	if formal && plan.Preview.MissingSegments > 0 {
		plan.Preview.Warnings = append(plan.Preview.Warnings, "正式交付需补齐全部镜头，也可切换到可用素材粗剪")
	} else if plan.Preview.MissingSegments > 0 {
		plan.Preview.Warnings = append(plan.Preview.Warnings, fmt.Sprintf("%d 个不可用镜头将被跳过，剩余片段按原顺序相接", plan.Preview.MissingSegments))
	}
	if plan.Preview.StaleSegments > 0 {
		plan.Preview.Warnings = append(plan.Preview.Warnings, "部分镜头使用旧版本视频，下载前需要确认")
	}
	shots := make([]narration.Shot, len(state.Shots))
	for i, shot := range state.Shots {
		shots[i] = narration.WithoutReview(shot)
	}
	payload, err := json.Marshal([]any{user, id, p.AspectRatio, e.Title, e.SRT, e.DurationMs, root, req.Mode, req.Captions, shots, plan.Preview.Segments, plan.Captions, fingerprints})
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(payload)
	plan.Preview.Revision = hex.EncodeToString(digest[:])
	return plan, nil
}

// 只将当前镜头覆盖的字幕映射到实际导出的片段。缺段不占时间，也不带入对应字幕。
func narrationDraftCaptions(cues []narration.Cue, shot narration.Shot, offsetMs, durationMs int64) []jianying.Caption {
	span := shot.EndMs - shot.StartMs
	if span <= 0 || durationMs <= 0 {
		return nil
	}
	var captions []jianying.Caption
	for _, cue := range cues {
		if cue.StartMs >= shot.EndMs {
			break
		}
		if cue.EndMs <= shot.StartMs {
			continue
		}
		start := (max(cue.StartMs, shot.StartMs) - shot.StartMs) * durationMs / span
		end := (min(cue.EndMs, shot.EndMs) - shot.StartMs) * durationMs / span
		if end > start {
			captions = append(captions, jianying.Caption{Text: cue.Text, StartUs: (offsetMs + start) * 1000, DurationUs: (end - start) * 1000})
		}
	}
	return captions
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
	if preview.AvailableSegments == 0 {
		return nil, BadAuthRequest("本集没有可导出的视频，请先生成或修复素材")
	}
	if preview.MissingSegments > 0 && preview.Mode == "formal" {
		return nil, BadAuthRequest("正式交付需补齐全部镜头及有效时长")
	}
	if preview.MissingSegments > 0 && !req.AllowIncomplete {
		return nil, BadAuthRequest("存在缺失镜头，请确认只导出可用片段")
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
	note := "正式交付。各段按原 SRT 时间轴取用，超出部分保留在原素材中。"
	if preview.Mode == "rough" {
		note = "可用素材粗剪。可用片段顺接，选配的字幕按实际片段重新计时，请勿直接套用原解说音轨。"
	}
	note += "\n关闭剪映，将整个草稿文件夹直接解压到填写的草稿目录，不要改名或多套文件夹。重新打开剪映并查看草稿列表。若素材丢失，重新链接 materials 目录。草稿保留原声，不包含本机剪辑与混音。请按逐镜剪辑清单核对段内切点、动作衔接、对话口型及揭露时机，再添加画外解说。"
	files := map[string][]byte{"draft_content.json": content, "draft_info.json": content, "draft_meta_info.json": meta, "导入说明.txt": []byte(note), "逐镜剪辑清单.txt": []byte(plan.EditList.String())}
	if req.Captions {
		if preview.Mode == "formal" {
			files["文案字幕.srt"] = []byte(plan.OriginalSRT)
		} else {
			files["文案字幕.srt"] = []byte(jianying.SRT(plan.Captions))
		}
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
