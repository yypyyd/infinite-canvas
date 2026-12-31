package muse

import (
	"context"
	"fmt"
	"strings"
	"time"
)

const defaultVideoTurnTimeout = 15 * time.Minute

// MediaReference carries one uploaded reference video or audio payload for a
// Muse multimodal video turn.
type MediaReference struct {
	Data        []byte
	ContentType string
	Filename    string
}

// VideoRequest mirrors the provider-neutral video request. muse's native video
// tool produces a 4s–30s 720p clip with synthesized audio and accepts
// natural-language aspect ratio, duration, and multimodal references (up to
// 20 images, 5 videos, and 5 audios).
type VideoRequest struct {
	Model           string
	Prompt          string
	AspectRatio     string
	Resolution      string
	DurationSeconds int
	GenerateAudio   bool
	References      [][]byte
	VideoReferences []MediaReference
	AudioReferences []MediaReference
	DownloadResult  bool
}

// GenerateVideo sends one chat turn asking the account's VM agent to render a
// native video clip and returns the workspace artifact URL (or downloaded MP4).
func (c *Client) GenerateVideo(ctx context.Context, cookie string, request VideoRequest) ([]byte, map[string]any, error) {
	prompt := strings.TrimSpace(request.Prompt)
	if prompt == "" {
		return nil, nil, fmt.Errorf("%w: prompt is required", ErrInvalidParams)
	}
	return c.runMediaTurn(ctx, cookie, buildVideoPrompt(prompt, request), request.References, request.VideoReferences, request.AudioReferences, defaultVideoTurnTimeout, "video", request.DownloadResult)
}

func buildVideoPrompt(prompt string, request VideoRequest) string {
	// 漫剧显式标记（向后兼容普通画布不带标记、靠「首帧」字样触发的请求）：
	// DIRECTOR_KF_ANCHOR_V1 = 第 1 张是首帧锚点；DIRECTOR_REF_ONLY_V1 = 全部图片仅作参考、不得强绑 start_image（即使用户备注含「首帧」二字）。
	hasKfAnchor := strings.Contains(prompt, "DIRECTOR_KF_ANCHOR_V1")
	refOnlyAnchor := strings.Contains(prompt, "DIRECTOR_REF_ONLY_V1")
	cleanPrompt := strings.NewReplacer("DIRECTOR_KF_ANCHOR_V1", "", "DIRECTOR_REF_ONLY_V1", "").Replace(prompt)
	var b strings.Builder
	b.WriteString("请使用内置视频生成工具直接生成一段原生视频，不要用 ffmpeg 裁剪或拼接，直接输出生成的视频文件。\n")
	b.WriteString(cleanPrompt)
	if ratio := strings.TrimSpace(request.AspectRatio); ratio != "" {
		b.WriteString("\n\n画面比例：")
		b.WriteString(ratio)
	}
	if request.DurationSeconds > 0 {
		fmt.Fprintf(&b, "\n视频时长：原生单段输出 %d 秒（不要自行缩短或加长）", request.DurationSeconds)
	}
	if len(request.References) > 0 {
		if hasKfAnchor || (!refOnlyAnchor && strings.Contains(cleanPrompt, "首帧")) {
			// 调用方在提示词里指定了首帧锚点：明确告诉上游 Agent 附件顺序与工具首帧参数的对应关系，
			// 避免外层 LLM 把多张图全当普通参考图后重新抽一帧构图，导致与分镜首帧不一致。
			fmt.Fprintf(&b, "\n\n【附件图片传递规则·务必照做】本次共附带 %d 张图片，按附件顺序编号：第 1 张是首帧起始图。调用内置视频生成工具时，必须把第 1 张图片作为视频的首帧（start_image / first_frame 等首帧参数）传给工具，让画面从这张图直接动起来；", len(request.References))
			if len(request.References) > 1 {
				b.WriteString("第 2 张到最后一张只作为角色长相、服装、道具或场景的参考图（reference images）传给工具，不要用它们替换第 1 张首帧，也不要因为参考图而改变首帧构图。")
			}
			b.WriteString("请直接把完整提示词要求传给视频生成工具，不要压缩掉动作、光影、镜头运动或台词细节。")
		} else {
			fmt.Fprintf(&b, "\n请参考附带的 %d 张图片素材中的主体外观、服装与场景进行视频生成，保持参考主体一致。", len(request.References))
		}
	}
	if len(request.VideoReferences) > 0 {
		fmt.Fprintf(&b, "\n本次同时附带 %d 段参考视频（按附件顺序对应视频1至视频%d），请参考其中的动作、运镜、画面衔接或风格进行视频生成。", len(request.VideoReferences), len(request.VideoReferences))
	}
	if len(request.AudioReferences) > 0 {
		fmt.Fprintf(&b, "\n本次同时附带 %d 段参考音频（按附件顺序对应音频1至音频%d），请参考其中的人声音色、节奏或音效氛围进行视频生成。", len(request.AudioReferences), len(request.AudioReferences))
	}
	if !request.GenerateAudio {
		b.WriteString("\n音频设置：本条视频不需要任何人声说话或旁白（若视频生成工具支持关闭人声/配音选项请关闭），只保留轻微自然的环境音。")
	}
	return b.String()
}
