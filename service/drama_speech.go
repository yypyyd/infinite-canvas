package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os/exec"
	"time"

	"github.com/yypyyd/infinite-canvas/model"
)

// 模型进程按镜释放内存。多个剧目同时出片时也只运行一份 CPU 模型。
var dramaSpeechSlot = make(chan struct{}, 1)

type dramaSpeechResult struct {
	Truncated bool   `json:"truncated"`
	Text      string `json:"text"`
	Issue     string `json:"issue"`
	Cues      []struct {
		Start float64 `json:"start"`
		End   float64 `json:"end"`
	} `json:"cues"`
}

func recognizeDramaSpeech(ctx context.Context, src string, lines []string) (dramaSpeechResult, error) {
	var result dramaSpeechResult
	select {
	case dramaSpeechSlot <- struct{}{}:
		defer func() { <-dramaSpeechSlot }()
	case <-ctx.Done():
		return result, ctx.Err()
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	pcm, err := exec.CommandContext(ctx, ffmpegBinary(), "-v", "error", "-threads", "1", "-i", src,
		"-t", "31", "-vn", "-ac", "1", "-ar", "16000", "-f", "f32le", "pipe:1").Output()
	if err != nil || len(pcm) == 0 {
		return result, safeMessageError{message: "音轨读取失败，未完成对时"}
	}
	payload, err := json.Marshal(map[string]any{"lines": lines, "pcm": pcm})
	if err != nil {
		return result, err
	}
	cmd := exec.CommandContext(ctx, "node", "scripts/drama-asr/index.cjs")
	cmd.Stdin = bytes.NewReader(payload)
	out, err := cmd.Output()
	if err != nil || json.Unmarshal(out, &result) != nil {
		return result, safeMessageError{message: "中文语音识别不可用，请检查服务端模型后仅重试质检"}
	}
	return result, nil
}

func dramaSpeechProblem(issue string) AgentToolInspection {
	return AgentToolInspection{Status: "needs_revision", Verdict: "review_audio", Summary: issue, Issues: []string{issue}}
}

// 只有明确缺音、截断或旁白时间错位才建议返工。识别存疑先保留原片。
func dramaNativeSpeechRetry(s model.DramaShot, issue string) AgentToolInspection {
	check := dramaSpeechProblem(issue)
	// RevisedPrompt 只给发声时机与清晰度指令：原动作 VisualPrompt 与逐字台词由编译器统一注入，避免重复两遍或把指令念出来。
	check.RevisedPrompt = fmt.Sprintf("表演与发声紧凑衔接，开场起势后在第 %.1f 秒左右自然清晰开口，语速利落适中、把每个字完整说完，句尾干净收声不拖长", s.DialogueStartSec)
	return check
}

// 时间均以原素材开头为 0。播放器和导出仅在裁切时换算一次。
func inspectDramaSpeech(ctx context.Context, project model.DramaProject, shot *model.DramaShot, source string, hasAudio bool, duration float64) AgentToolInspection {
	lines := dramaDialogueLines(shot.Dialogue)
	if len(lines) == 0 {
		return AgentToolInspection{}
	}
	if len(lines) > 12 {
		return dramaSpeechProblem("台词超过单镜字幕容量，请拆分镜头")
	}
	if !shot.ManualSubtitles {
		shot.Subtitles = nil
	}
	offset := 0.0
	voiceLimit := duration
	tts := firstPricingNonEmpty(shot.AudioMode, project.VoiceMode) == "tts"
	if tts {
		if shot.AudioStorageKey == "" {
			return dramaSpeechProblem("缺少独立配音，请先生成配音")
		}
		voice, voiceDuration, ok, err := agentVideoSourceAndDuration(ctx, shot.OrganizationID, shot.AudioStorageKey)
		if err != nil || !ok {
			return agentUnavailableInspection("独立配音文件不可读")
		}
		offset = shot.DialogueStartSec
		voiceLimit = math.Min(duration, offset+voiceDuration)
		if offset+voiceDuration > duration+0.05 {
			return dramaSpeechProblem("配音超出镜头时长，请缩短台词或提前配音")
		}
		// TTS 镜头成片只使用独立配音轨（导出默认静音原片），不再用 ASR 扫描无意义的环境音底轨：
		// 风声/衣料摩擦/配乐极易触发 ASR 幻听出 3 个以上汉字，误判「旁白底片仍有人声」造成无限重拍与门禁卡死。
		source = voice
	} else if !hasAudio {
		return dramaNativeSpeechRetry(*shot, "分镜有台词但原片没有音轨")
	}
	result, err := recognizeDramaSpeech(ctx, source, lines)
	if err != nil {
		return agentUnavailableInspection(dramaErrMessage(err))
	}
	if result.Issue != "" {
		if !tts && result.Truncated {
			return dramaNativeSpeechRetry(*shot, result.Issue+"。识别内容："+truncateAgentRunes(result.Text, 120))
		}
		return dramaSpeechProblem(result.Issue + "。识别内容：" + truncateAgentRunes(result.Text, 120))
	}
	if len(result.Cues) != len(lines) {
		return agentUnavailableInspection("语音识别未返回完整时间戳")
	}
	var aligned []model.DramaSubtitleLine
	start, end := dramaClipBounds(*shot, duration)
	if shot.TrimAuto && !shot.ManualSubtitles && len(result.Cues) > 0 {
		// 自动裁切对称保护起点与终点：语音起点提前则入点前拉、结尾超规划则出点后延（手动裁切 TrimAuto=false 不干涉，且不再把 TrimAuto 关掉）。
		firstSpeechStart := math.Max(0, offset+result.Cues[0].Start)
		lastSpeechEnd := math.Min(voiceLimit, offset+result.Cues[len(result.Cues)-1].End)
		if firstSpeechStart < start+0.12 {
			newStart := math.Max(0, math.Round((firstSpeechStart-0.12)*100)/100)
			if newStart < start {
				start = newStart
				if start <= 0.001 {
					shot.TrimStartSec = nil
				} else {
					s := start
					shot.TrimStartSec = &s
				}
			}
		}
		needEnd := math.Min(duration, lastSpeechEnd+0.25)
		if needEnd > end+0.01 {
			end = needEnd
			shot.TrimEndSec = &end
		}
	}
	for i, c := range result.Cues {
		a := math.Max(0, math.Round((offset+c.Start)*100)/100)
		b := math.Min(voiceLimit, math.Round((offset+c.End)*100)/100)
		if a >= start && a < start+0.06 {
			a = start
		}
		if b > end && b <= end+0.15 {
			b = end
		}
		if b <= a {
			b = math.Min(voiceLimit, math.Round((a+0.25)*100)/100)
		}
		if a < start-0.01 || a >= end || b <= a || b > end+0.1 {
			return dramaSpeechProblem("当前裁切区间可能截断对白，请调整裁切点")
		}
		aligned = append(aligned, model.DramaSubtitleLine{Text: lines[i], StartSec: a, EndSec: math.Max(a+0.15, min(b, end))})
	}
	if !shot.ManualSubtitles {
		shot.Subtitles = aligned
	}
	if shot.DialogueMode == "voiceover" && math.Abs(aligned[0].StartSec-shot.DialogueStartSec) > 1.5 {
		issue := fmt.Sprintf("旁白应在第 %.1f 秒开始，实际在第 %.1f 秒，请核对动作顺序", shot.DialogueStartSec, aligned[0].StartSec)
		if !tts {
			return dramaNativeSpeechRetry(*shot, issue)
		}
		return dramaSpeechProblem(issue)
	}
	if shot.ManualSubtitles && len(shot.Subtitles) > 0 {
		for i, sub := range shot.Subtitles {
			if sub.EndSec <= sub.StartSec || sub.EndSec > duration+0.05 || i > 0 && shot.Subtitles[i-1].EndSec > sub.StartSec {
				return dramaSpeechProblem("手动字幕重叠或超出素材时长")
			}
		}
	}
	return AgentToolInspection{Summary: fmt.Sprintf("语音核对 %d 句，首句 %.2f 秒", len(lines), aligned[0].StartSec)}
}
