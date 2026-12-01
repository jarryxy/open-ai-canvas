package command

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"yingce/cli/internal/client"
)

func mediaCommand(ctx context.Context, a args, progress io.Writer) (any, error) {
	ffmpeg, ffmpegErr := exec.LookPath("ffmpeg")
	ffprobe, ffprobeErr := exec.LookPath("ffprobe")
	if ffmpegErr == nil {
		ffmpegErr = checkMediaExecutable(ctx, ffmpeg)
	}
	if ffprobeErr == nil {
		ffprobeErr = checkMediaExecutable(ctx, ffprobe)
	}
	if a.word(1) == "tools" {
		return map[string]any{"frames": map[string]any{"available": ffmpegErr == nil, "execution": "local", "maxFrames": 300}, "compose": map[string]any{"available": ffmpegErr == nil, "execution": "local", "mode": "stream-copy-compatible-inputs"}, "probe": map[string]any{"available": ffprobeErr == nil, "execution": "local"}}, nil
	}
	if a.word(1) == "probe" {
		if ffprobeErr != nil {
			return nil, errors.New("本地 ffprobe 不可运行，请检查安装及其动态库")
		}
		input, err := localMediaFile(a.word(2))
		if err != nil {
			return nil, err
		}
		cmd := exec.CommandContext(ctx, ffprobe, "-v", "error", "-protocol_whitelist", "file", "-show_format", "-show_streams", "-of", "json", input)
		raw, err := cmd.Output()
		if err != nil {
			return nil, errors.New("ffprobe 读取媒体失败")
		}
		var data any
		if err = json.Unmarshal(raw, &data); err != nil {
			return nil, err
		}
		return data, nil
	}
	if ffmpegErr != nil {
		return nil, errors.New("本地 ffmpeg 不可运行，请检查安装及其动态库")
	}
	switch a.word(1) {
	case "frames":
		input, err := localMediaFile(a.word(2))
		if err != nil {
			return nil, err
		}
		output := a.flag("output")
		if output == "" {
			return nil, client.Invalid("frames 需要 --output 新目录")
		}
		output, err = filepath.Abs(output)
		if err != nil {
			return nil, err
		}
		count := 12
		if a.flag("max-frames") != "" {
			count, err = strconv.Atoi(a.flag("max-frames"))
			if err != nil || count < 1 || count > 300 {
				return nil, client.Invalid("max-frames 必须在 1–300")
			}
		}
		fps := 1.0
		if a.flag("fps") != "" {
			fps, err = strconv.ParseFloat(a.flag("fps"), 64)
			if err != nil || math.IsNaN(fps) || math.IsInf(fps, 0) || fps <= 0 || fps > 60 {
				return nil, client.Invalid("fps 必须大于 0 且不超过 60")
			}
		}
		if err = os.Mkdir(output, 0700); err != nil {
			return nil, client.Invalid("frames 输出目录必须不存在，父目录必须存在")
		}
		cmd := exec.CommandContext(ctx, ffmpeg, "-nostdin", "-n", "-hide_banner", "-loglevel", "error", "-protocol_whitelist", "file", "-i", input, "-vf", "fps="+strconv.FormatFloat(fps, 'f', 6, 64), "-frames:v", strconv.Itoa(count), filepath.Join(output, "frame-%04d.jpg"))
		cmd.Stderr = progress
		if err = cmd.Run(); err != nil {
			return nil, errors.New("抽帧未完成，已输出的片段保留在指定目录")
		}
		files, err := filepath.Glob(filepath.Join(output, "frame-*.jpg"))
		if err != nil {
			return nil, err
		}
		if len(files) == 0 {
			return nil, errors.New("没有产生任何帧")
		}
		return map[string]any{"output": output, "frames": files}, nil
	case "compose":
		if a.flag("input-file") == "" || a.flag("output") == "" {
			return nil, client.Invalid("compose 需要 --input-file JSON 与 --output 文件")
		}
		raw, err := os.ReadFile(a.flag("input-file"))
		if err != nil {
			return nil, err
		}
		var manifest struct {
			Files []string `json:"files"`
		}
		if err = json.Unmarshal(raw, &manifest); err != nil || len(manifest.Files) < 1 || len(manifest.Files) > 100 {
			return nil, client.Invalid("compose 清单必须包含 1–100 个 files")
		}
		var list strings.Builder
		for _, file := range manifest.Files {
			path, e := localMediaFile(file)
			if e != nil {
				return nil, e
			}
			fmt.Fprintf(&list, "file '%s'\n", strings.ReplaceAll(path, "'", "'\\''"))
		}
		output, err := filepath.Abs(a.flag("output"))
		if err != nil {
			return nil, err
		}
		if _, err = os.Stat(output); !errors.Is(err, os.ErrNotExist) {
			return nil, client.Invalid("compose 不覆盖已有输出")
		}
		f, err := os.CreateTemp("", "yingce-concat-*.txt")
		if err != nil {
			return nil, err
		}
		defer os.Remove(f.Name())
		if _, err = f.WriteString(list.String()); err != nil {
			f.Close()
			return nil, err
		}
		if err = f.Close(); err != nil {
			return nil, err
		}
		cmd := exec.CommandContext(ctx, ffmpeg, "-nostdin", "-n", "-hide_banner", "-loglevel", "error", "-protocol_whitelist", "file", "-f", "concat", "-safe", "0", "-i", f.Name(), "-c", "copy", output)
		cmd.Stderr = progress
		if err = cmd.Run(); err != nil {
			return nil, errors.New("合成失败；stream-copy 要求输入编码、分辨率与音轨兼容，残留输出未标记成功")
		}
		hash, err := fileHash(output)
		if err != nil {
			return nil, err
		}
		return map[string]any{"output": output, "sha256": hash, "mode": "stream-copy"}, nil
	}
	return nil, client.Invalid("使用 media tools|probe|frames|compose")
}
func checkMediaExecutable(ctx context.Context, path string) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, path, "-version").Run()
}
func localMediaFile(raw string) (string, error) {
	if raw == "" || strings.ContainsAny(raw, "\r\n\x00") {
		return "", client.Invalid("需要合法本地媒体文件")
	}
	p, err := filepath.Abs(raw)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(p)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", client.Invalid("媒体输入必须为普通文件")
	}
	return p, nil
}
