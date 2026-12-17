package muse

import (
	"context"
	"fmt"
	"strings"
	"time"
)

const defaultVideoTurnTimeout = 15 * time.Minute

// VideoRequest mirrors the provider-neutral video request. muse's native video
// tool produces a ~10s or ~30s 720p clip with synthesized audio and accepts
// natural-language aspect ratio, duration, and reference images (up to 4).
type VideoRequest struct {
	Model           string
	Prompt          string
	AspectRatio     string
	Resolution      string
	DurationSeconds int
	GenerateAudio   bool
	References      [][]byte
	DownloadResult  bool
}

// GenerateVideo sends one chat turn asking the account's VM agent to render a
// native video clip and returns the workspace artifact URL (or downloaded MP4).
func (c *Client) GenerateVideo(ctx context.Context, cookie string, request VideoRequest) ([]byte, map[string]any, error) {
	prompt := strings.TrimSpace(request.Prompt)
	if prompt == "" {
		return nil, nil, fmt.Errorf("%w: prompt is required", ErrInvalidParams)
	}
	return c.runMediaTurn(ctx, cookie, buildVideoPrompt(prompt, request), request.References, defaultVideoTurnTimeout, "video", request.DownloadResult)
}

func buildVideoPrompt(prompt string, request VideoRequest) string {
	var b strings.Builder
	b.WriteString("请使用内置视频生成工具直接生成一段原生视频，不要用 ffmpeg 裁剪或拼接，直接输出生成的视频文件。\n")
	b.WriteString(prompt)
	if ratio := strings.TrimSpace(request.AspectRatio); ratio != "" {
		b.WriteString("\n\n画面比例：")
		b.WriteString(ratio)
	}
	if request.DurationSeconds > 0 {
		fmt.Fprintf(&b, "\n视频时长：约 %d 秒（原生单段输出）", request.DurationSeconds)
	}
	if len(request.References) > 0 {
		b.WriteString("\n请参考附带的图片素材进行视频生成。")
	}
	return b.String()
}
