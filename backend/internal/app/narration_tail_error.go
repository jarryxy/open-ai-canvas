package app

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

var tailFrameMissingLibrary = regexp.MustCompile(`(?m)Library not loaded: [^\r\n]*[/\\]([A-Za-z0-9_.+-]+\.(?:dylib|so(?:\.[0-9]+)*))\s*$`)

// Only classified diagnostics are public; raw media/tool errors can contain paths or signed URLs.
func narrationTailFrameError(err error) error {
	message := "读取上一段视频或保存尾帧失败，请检查视频资源及存储服务后重试"
	reason := "narration_tail_frame_resource_failed"
	detail := err.Error()
	var public *AppError
	if errors.As(err, &public) {
		copy := *public
		copy.Message = "上一段尾帧准备失败：" + public.Message
		return &copy
	}
	switch {
	case tailFrameMissingLibrary.MatchString(detail):
		library := tailFrameMissingLibrary.FindStringSubmatch(detail)[1]
		message = "FFmpeg 无法启动：缺少依赖库 " + library + "，请修复后端 FFmpeg 安装后重试"
		reason = "narration_tail_frame_ffmpeg_unavailable"
	case strings.Contains(detail, "后端未安装 ffmpeg"), errors.Is(err, exec.ErrNotFound):
		message = "后端未找到 FFmpeg，请安装或通过 CANVAS_FFMPEG_PATH 指定可用程序后重试"
		reason = "narration_tail_frame_ffmpeg_unavailable"
	case strings.Contains(detail, "读取段视频超时"):
		message = "读取上一段视频超时，请检查视频存储服务后重试"
	case errors.Is(err, context.DeadlineExceeded), strings.Contains(detail, "context deadline exceeded"):
		message = "抽取上一段尾帧超时，请检查视频文件和后端负载后重试"
		reason = "narration_tail_frame_timeout"
	case strings.Contains(detail, "尾帧来源不是视频"):
		message = "上一段资源不是视频，请重新采用有效视频"
	case strings.Contains(detail, "抽取尾帧失败"):
		message = "FFmpeg 抽取上一段尾帧失败，请检查视频是否可解码及 FFmpeg 是否正常运行"
		reason = "narration_tail_frame_extract_failed"
	case errors.Is(err, os.ErrNotExist):
		message = "上一段视频文件或抽取的尾帧文件不存在，请检查资源存储及视频内容"
	}
	return &AppError{Status: 500, Code: 500, Reason: ErrorReason(reason), Message: message, Cause: err}
}
