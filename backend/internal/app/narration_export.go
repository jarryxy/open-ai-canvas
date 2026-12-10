package app

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
)

const narrationArchiveMaxBytes = int64(8) << 30

type NarrationAssetPackageRequest struct {
	EpisodeIDs []string
	Media      bool
	Prompts    bool
}

type NarrationArchive struct {
	FileName string
	entries  []narrationArchiveEntry
	size     int64
	modified time.Time
}

type narrationArchiveEntry struct {
	path       string
	resourceID string
	size       int64
	data       []byte
}

type narrationPackageAsset struct {
	ID                string   `json:"id,omitempty"`
	ParentID          string   `json:"parentId,omitempty"`
	Category          string   `json:"category,omitempty"`
	Aliases           []string `json:"aliases,omitempty"`
	ImageStyle        string   `json:"imageStyle,omitempty"`
	LookName          string   `json:"lookName,omitempty"`
	Kind              string   `json:"kind"`
	Name              string   `json:"name"`
	Description       string   `json:"description,omitempty"`
	ImagePrompt       string   `json:"imagePrompt,omitempty"`
	Image             string   `json:"image,omitempty"`
	Voice             string   `json:"voice,omitempty"`
	VoiceInstructions string   `json:"voiceInstructions,omitempty"`
}

type narrationPackageShot struct {
	StartMs     int64    `json:"startMs"`
	EndMs       int64    `json:"endMs"`
	CueIDs      []string `json:"cueIds"`
	Action      string   `json:"action,omitempty"`
	ImagePrompt string   `json:"imagePrompt,omitempty"`
	VideoPrompt string   `json:"videoPrompt,omitempty"`
	Video       string   `json:"video,omitempty"`
}

type narrationPackageEpisode struct {
	Number   int                     `json:"number"`
	Title    string                  `json:"title"`
	FileName string                  `json:"fileName"`
	SRT      string                  `json:"srt"`
	Cues     []narration.Cue         `json:"cues"`
	Assets   []narrationPackageAsset `json:"assets"`
	Shots    []narrationPackageShot  `json:"shots"`
	Audio    string                  `json:"audio,omitempty"`
	Cut      map[string]any          `json:"cut,omitempty"`
	CutMedia map[string]string       `json:"cutMedia,omitempty"`
}

type narrationPackageManifest struct {
	Format     string `json:"format"`
	Version    int    `json:"version"`
	ExportedAt string `json:"exportedAt"`
	Project    struct {
		Name        string `json:"name"`
		AspectRatio string `json:"aspectRatio"`
	} `json:"project"`
	Includes struct {
		Media   bool `json:"media"`
		Prompts bool `json:"prompts"`
	} `json:"includes"`
	Episodes []narrationPackageEpisode `json:"episodes"`
}

func narrationArchiveName(raw string) string {
	name := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`/\\:*?"<>|`, r) {
			return '-'
		}
		return r
	}, raw)
	name = strings.Trim(strings.TrimSpace(name), ". ")
	if name == "" {
		name = "文案解说"
	}
	return string([]rune(name)[:min(60, len([]rune(name)))])
}

func (a *NarrationArchive) addData(path string, data []byte) error {
	if a.size+int64(len(data)) > narrationArchiveMaxBytes {
		return BadAuthRequest("本次导出超过 8 GB，请减少集数或取消媒体文件")
	}
	a.size += int64(len(data))
	a.entries = append(a.entries, narrationArchiveEntry{path: path, data: data})
	return nil
}

func (s *Service) narrationPackageResource(user, id, kind, base string, archive *NarrationArchive) (string, error) {
	if id == "" {
		return "", nil
	}
	resource, err := s.repo.ResourceForUser(user, id)
	if err != nil || resource.Status != model.ResourceStatusReady || !strings.HasPrefix(resource.MimeType, kind+"/") {
		return "", BadAuthRequest("所选集包含缺失、未就绪或无权读取的媒体，请先修复素材后再打包")
	}
	if resource.Size < 0 || archive.size+resource.Size > narrationArchiveMaxBytes {
		return "", BadAuthRequest("本次导出超过 8 GB，请减少集数或取消媒体文件")
	}
	extensions := map[string]string{"image/png": ".png", "image/jpeg": ".jpg", "image/webp": ".webp", "video/mp4": ".mp4", "video/webm": ".webm", "video/quicktime": ".mov", "audio/mpeg": ".mp3", "audio/wav": ".wav", "audio/x-wav": ".wav", "audio/mp4": ".m4a"}
	ext := extensions[strings.ToLower(strings.Split(resource.MimeType, ";")[0])]
	if ext == "" {
		ext = strings.ToLower(filepath.Ext(resource.ObjectKey))
		if len(ext) < 2 || len(ext) > 6 || strings.ContainsAny(ext, `/\\ `) {
			ext = ".bin"
		}
	}
	path := base + ext
	archive.size += resource.Size
	archive.entries = append(archive.entries, narrationArchiveEntry{path: path, resourceID: id, size: resource.Size})
	return path, nil
}

// PrepareNarrationAssetPackage validates ownership before writing headers; media
// bytes remain in resource storage until WriteNarrationArchive streams them.
func (s *Service) PrepareNarrationAssetPackage(user, projectID string, req NarrationAssetPackageRequest) (*NarrationArchive, error) {
	project, err := s.narrationOwnedProject(user, projectID)
	if err != nil {
		return nil, err
	}
	if len(req.EpisodeIDs) == 0 || len(req.EpisodeIDs) > 500 {
		return nil, BadAuthRequest("请选择 1–500 集进行打包")
	}
	episodes, err := s.repo.NarrationEpisodes(user, projectID)
	if err != nil {
		return nil, err
	}
	selected := map[string]bool{}
	for _, id := range req.EpisodeIDs {
		selected[id] = true
	}
	for _, episode := range episodes {
		delete(selected, episode.ID)
	}
	if len(selected) > 0 {
		return nil, BadAuthRequest("所选集不存在或不属于当前作品")
	}
	for _, id := range req.EpisodeIDs {
		selected[id] = true
	}
	now := time.Now()
	root := narrationArchiveName(project.Name) + "-资产包"
	archive := &NarrationArchive{FileName: root + "-" + now.UTC().Format("20060102-150405") + ".zip", modified: now}
	manifest := narrationPackageManifest{Format: "yingce.narration-asset-package", Version: 1, ExportedAt: now.Format(time.RFC3339), Episodes: []narrationPackageEpisode{}}
	manifest.Project.Name, manifest.Project.AspectRatio = project.Name, project.AspectRatio
	manifest.Includes.Media, manifest.Includes.Prompts = req.Media, req.Prompts
	var sourceBytes int
	for _, episode := range episodes {
		if selected[episode.ID] {
			sourceBytes += len(episode.SRT) + len(episode.StateJSON)
			if sourceBytes > 20<<20 {
				return nil, BadAuthRequest("所选集的文案与镜头数据超过 20 MB，请分批导出")
			}
		}
	}
	for index, episode := range episodes {
		if !selected[episode.ID] {
			continue
		}
		cues, _, err := narration.ParseSRT(episode.SRT)
		if err != nil {
			return nil, err
		}
		state := narrationState(&episode)
		base := fmt.Sprintf("%s/第%02d集-%s", root, index+1, narrationArchiveName(episode.Title))
		item := narrationPackageEpisode{Number: index + 1, Title: episode.Title, FileName: episode.FileName, SRT: base + "/文案.srt", Cues: cues, Assets: []narrationPackageAsset{}, Shots: []narrationPackageShot{}}
		if err = archive.addData(item.SRT, []byte(episode.SRT)); err != nil {
			return nil, err
		}
		var prompts strings.Builder
		fmt.Fprintf(&prompts, "# 第 %d 集 · %s\n", index+1, episode.Title)
		for pos, asset := range state.Assets {
			pack := narrationPackageAsset{ID: asset.ID, ParentID: asset.ParentID, Kind: asset.Kind, Name: asset.Name}
			if req.Prompts {
				pack.Category, pack.Aliases, pack.ImageStyle, pack.LookName = asset.Category, asset.Aliases, asset.ImageStyle, asset.LookName
				pack.Description, pack.ImagePrompt = asset.Description, asset.ImagePrompt
				pack.VoiceInstructions = asset.VoiceInstructions
				fmt.Fprintf(&prompts, "\n## %s · %s\n\n%s\n\n%s\n", asset.Kind, asset.Name, asset.Description, asset.ImagePrompt)
			}
			if req.Media {
				pack.Image, err = s.narrationPackageResource(user, asset.ResourceID, "image", fmt.Sprintf("%s/资产/%03d-%s", base, pos+1, narrationArchiveName(asset.Name)), archive)
				if err != nil {
					return nil, err
				}
				pack.Voice, err = s.narrationPackageResource(user, asset.VoiceSampleResourceID, "audio", fmt.Sprintf("%s/音色/%03d-%s", base, pos+1, narrationArchiveName(asset.Name)), archive)
				if err != nil {
					return nil, err
				}
			}
			item.Assets = append(item.Assets, pack)
		}
		for pos, shot := range state.Shots {
			pack := narrationPackageShot{StartMs: shot.StartMs, EndMs: shot.EndMs, CueIDs: shot.CueIDs}
			if req.Prompts {
				pack.Action, pack.ImagePrompt, pack.VideoPrompt = shot.Action, shot.ImagePrompt, shot.VideoPrompt
				fmt.Fprintf(&prompts, "\n## 镜头 %d · %d–%d ms\n\n%s\n\n%s\n\n%s\n", pos+1, shot.StartMs, shot.EndMs, shot.Action, shot.ImagePrompt, shot.VideoPrompt)
			}
			if req.Media {
				pack.Video, err = s.narrationPackageResource(user, shot.ResourceID, "video", fmt.Sprintf("%s/镜头/%03d", base, pos+1), archive)
				if err != nil {
					return nil, err
				}
			}
			item.Shots = append(item.Shots, pack)
		}
		if req.Media {
			if audio, ok := state.Cut["audioResourceId"].(string); ok {
				item.Audio, err = s.narrationPackageResource(user, audio, "audio", base+"/外部配音", archive)
				if err != nil {
					return nil, err
				}
			}
			item.Cut = state.Cut
			item.CutMedia = map[string]string{}
			var walk func(any) error
			walk = func(value any) error {
				switch node := value.(type) {
				case map[string]any:
					for key, value := range node {
						if strings.HasSuffix(strings.ToLower(key), "resourceid") {
							id, _ := value.(string)
							if id == "" || item.CutMedia[id] != "" {
								continue
							}
							resource, err := s.repo.ResourceForUser(user, id)
							if err != nil {
								return narrationError(err)
							}
							path, err := s.narrationPackageResource(user, id, resource.Kind, fmt.Sprintf("%s/剪辑素材/%03d", base, len(item.CutMedia)+1), archive)
							if err != nil {
								return err
							}
							item.CutMedia[id] = path
						} else if err := walk(value); err != nil {
							return err
						}
					}
				case []any:
					for _, item := range node {
						if err := walk(item); err != nil {
							return err
						}
					}
				}
				return nil
			}
			if err = walk(state.Cut); err != nil {
				return nil, err
			}
		}
		if req.Prompts {
			if err = archive.addData(base+"/提示词.md", []byte(prompts.String())); err != nil {
				return nil, err
			}
		}
		manifest.Episodes = append(manifest.Episodes, item)
	}
	encoded, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, err
	}
	if len(encoded) > 20<<20 {
		return nil, BadAuthRequest("资产清单超过 20 MB，请减少所选集数")
	}
	if err = archive.addData(root+"/资产清单.json", encoded); err != nil {
		return nil, err
	}
	return archive, nil
}

func (s *Service) WriteNarrationArchive(ctx context.Context, user string, archive *NarrationArchive, out io.Writer) error {
	writer := zip.NewWriter(out)
	for _, entry := range archive.entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		target, err := writer.CreateHeader(&zip.FileHeader{Name: entry.path, Method: zip.Store, Modified: archive.modified})
		if err != nil {
			return err
		}
		if entry.resourceID == "" {
			_, err = target.Write(entry.data)
		} else {
			_, body, openErr := s.OpenResource(user, entry.resourceID)
			if openErr != nil {
				return openErr
			}
			written, copyErr := io.Copy(target, io.LimitReader(body, entry.size+1))
			closeErr := body.Close()
			if copyErr != nil {
				return copyErr
			}
			if closeErr != nil {
				return closeErr
			}
			if written != entry.size {
				return fmt.Errorf("资产包媒体大小变化，下载已中断")
			}
		}
		if err != nil {
			return err
		}
		if err = writer.Flush(); err != nil {
			return err
		}
	}
	return writer.Close()
}
