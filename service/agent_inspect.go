package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/yypyyd/infinite-canvas/model"
	"github.com/yypyyd/infinite-canvas/repository"
)

const (
	agentInspectionFrameCount   = 6
	agentInspectionFrameTimeout = time.Minute
)

var (
	agentVideoDurationPattern = regexp.MustCompile(`Duration:\s*(\d+):(\d+):(\d+(?:\.\d+)?)`)
	agentSilenceStartPattern  = regexp.MustCompile(`silence_start:\s*([0-9]+(?:\.[0-9]+)?)`)
	agentSilenceEndPattern    = regexp.MustCompile(`silence_end:\s*([0-9]+(?:\.[0-9]+)?)`)
)

func agentUnavailableInspection(summary string) AgentToolInspection {
	return AgentToolInspection{Status: "unavailable", Summary: summary, Issues: []string{}}
}

// inspectAgentImages 用视觉模型对照目标验收图片；读不到图片或模型不可用时返回“验收暂不可用”，不让整轮失败。
func inspectAgentImages(ctx context.Context, user model.AuthUser, run model.AgentRun, steps []model.AgentStep, callID string, input imageInspectArguments) AgentToolInspection {
	_, nodes, err := agentRunCanvas(run, steps)
	if err != nil {
		return agentUnavailableInspection("待验收图片暂时无法读取")
	}
	images := make([]string, 0, len(input.NodeIDs))
	for _, id := range input.NodeIDs {
		node := nodes[id]
		if node.Type != "image" {
			return agentUnavailableInspection("待验收图片已不在当前画布中")
		}
		image, err := agentInspectionImage(ctx, user, node.StorageKey)
		if err != nil {
			return agentUnavailableInspection("待验收图片暂时无法读取")
		}
		images = append(images, image)
	}
	return requestVisualInspection(ctx, user, run.Model, "agent-inspect:"+run.ID+":"+callID, input.Criteria, fmt.Sprintf("附带的 %d 张图片", len(images)), false, 0, images)
}

// inspectAgentVideo 按时间顺序抽取关键帧并探测音频发声区间后交给视觉模型验收。
func inspectAgentVideo(ctx context.Context, user model.AuthUser, run model.AgentRun, steps []model.AgentStep, callID string, input videoInspectArguments) AgentToolInspection {
	_, nodes, err := agentRunCanvas(run, steps)
	if err != nil || nodes[input.NodeID].Type != "video" {
		return agentUnavailableInspection("待验收视频已不在当前画布中")
	}
	frames, duration, audioNote, err := agentVideoKeyFrames(ctx, run.OrganizationID, nodes[input.NodeID].StorageKey)
	if err != nil {
		logWorkerError("agent_tool", "video_frames_failed", err, "run_id", run.ID, "call_id", callID)
		return agentUnavailableInspection("视频关键帧提取失败")
	}
	sourceDesc := fmt.Sprintf("按时间顺序提取的 %d 张视频关键帧（总时长约 %.1f 秒）", len(frames), duration)
	if audioNote != "" {
		sourceDesc += "；" + audioNote
	}
	inspection := requestVisualInspection(ctx, user, run.Model, "agent-inspect:"+run.ID+":"+callID, input.Criteria, sourceDesc, true, duration, frames)
	if audioNote != "" && inspection.Status != "unavailable" {
		inspection.Summary = truncateAgentRunes(strings.TrimSpace(inspection.Summary)+"（"+audioNote+"）", 1000)
	}
	return inspection
}

// 请求编号由调用方生成。只有真实的画布助手运行才使用 agent-inspect: 并计入助手预算。
func requestVisualInspection(ctx context.Context, user model.AuthUser, modelID, requestID, criteria, source string, isVideo bool, duration float64, images []string) AgentToolInspection {
	triage := "验收尺度要务实：只要主体身份/核心服装特征清晰、场景与主动作基本成立、构图完整且无明显畸变/穿模/乱字/多余水印，即判通过；不要因为笔触纹理略柔和、细小配饰或表情幅度略含蓄等 AI 生图常见细微偏差反复打回。通过时输出 {\"status\":\"passed\",\"verdict\":\"keep\",\"summary\":\"简洁中文结论\",\"issues\":[]}；仅在存在明显硬伤（主体错乱、肢体畸形、严重穿模、完全跑题或大段乱字水印）时输出 {\"status\":\"needs_revision\",\"verdict\":\"regenerate|fix_reference\",\"summary\":\"简洁中文结论\",\"issues\":[\"具体可见硬伤\"],\"revisedPrompt\":\"一段可直接重新生成的完整提示词\"}。verdict 选择：底图/参考图本身存在明显错漏需先修首帧母图用 fix_reference，单次抽风用 regenerate。"
	if isVideo {
		triage = "验收尺度要务实并按缺陷轻重分流：1) 主体一致、动作流畅可用（即便细小配饰或次要表情略含蓄）→ status=\"passed\", verdict=\"keep\"；2) 仅片头呆立/空白停顿，或片尾微崩/多出破坏包袱的收尾动作、掐头去尾后核心动作完整 → 优先给 status=\"passed\", verdict=\"trim\"，并给出可用区间 trimStartSec 与 trimEndSec（秒，0 至总时长之间，不浪费算力重拍）；3) 明显是首帧/参考垫图从第 1 帧就错（错人/错服/错场景）→ status=\"needs_revision\", verdict=\"fix_reference\"；4) 中段严重穿模、明显换脸、服装头饰大变形、完全跑题或乱字水印且无法靠裁切避让 → status=\"needs_revision\", verdict=\"regenerate\" 并给 revisedPrompt。注意：绝不建议把崩坏废图传回当参考。通过时输出 {\"status\":\"passed\",\"verdict\":\"keep|trim\",\"summary\":\"简洁中文结论\",\"issues\":[],\"trimStartSec\":0.4,\"trimEndSec\":4.8}（verdict 为 keep 时省略 trim 字段）；需返工时输出 {\"status\":\"needs_revision\",\"verdict\":\"fix_reference|regenerate\",\"summary\":\"简洁中文结论\",\"issues\":[\"具体可见硬伤\"],\"revisedPrompt\":\"可直接重新生成的完整提示词\"}。"
	}
	content := []any{map[string]any{"type": "text", "text": "你是务实的影视与视觉媒体质量验收员。请查看" + source + "，只依据可见内容按以下标准验收：\n" + criteria + "\n\n只输出一个合法 JSON 对象，不要 Markdown、代码块或额外文字。" + triage + "issues 最多 6 条；revisedPrompt 必须保留原目标并明确修正核心问题，不得臆造不可见事实。"}}
	for _, image := range images {
		content = append(content, map[string]any{"type": "image_url", "image_url": map[string]any{"url": image}})
	}
	cfg := UserTextModelSettings(user.ID)
	reqPayload := map[string]any{
		"model":    modelID,
		"stream":   true,
		"messages": []any{map[string]any{"role": "user", "content": content}},
	}
	if cfg.ReasoningEffort == "high" || cfg.ReasoningEffort == "xhigh" {
		reqPayload["reasoning_effort"] = "low"
	} else if cfg.ReasoningEffort != "" {
		reqPayload["reasoning_effort"] = cfg.ReasoningEffort
	}
	body, err := json.Marshal(reqPayload)
	if err != nil {
		return agentUnavailableInspection("视觉质检请求编码失败")
	}
	select {
	case <-ctx.Done():
		return agentUnavailableInspection("视觉模型响应超时")
	case response := <-requestAgentAI(ctx, user, "/chat/completions", "application/json", requestID, body):
		raw := bytes.TrimSpace(response)
		var message agentUpstreamMessage
		if bytes.HasPrefix(raw, []byte("{")) {
			if msg := agentAIResponseError(raw); msg != "" {
				return agentUnavailableInspection("质检请求失败：" + truncateAgentRunes(msg, 160))
			}
			message, err = parseAgentCompletionJSON(raw)
		} else {
			message, err = parseAgentCompletionStream(bytes.NewReader(raw), nil, nil, nil)
			if err == nil && !message.StreamDone && message.FinishReason == "" {
				return agentUnavailableInspection("质检请求失败：视觉模型响应中断")
			}
		}
		if err != nil {
			return agentUnavailableInspection("视觉模型未返回有效的对话结果")
		}
		inspection, ok := parseAgentMediaInspection(message.Content, isVideo, duration)
		if !ok {
			return agentUnavailableInspection("视觉模型返回的质检结论格式不正确")
		}
		return inspection
	}
}

// parseAgentMediaInspection 解析视觉模型给出的验收结论，并整理成工具结果允许的形状；结论缺失或自相矛盾时返回 false。
func parseAgentMediaInspection(answer string, isVideo bool, duration float64) (AgentToolInspection, bool) {
	// 模型常把 JSON 包在代码块或说明文字里，只取最外层的对象。
	start, end := strings.Index(answer, "{"), strings.LastIndex(answer, "}")
	var inspection AgentToolInspection
	if start < 0 || end < start || json.Unmarshal([]byte(answer[start:end+1]), &inspection) != nil {
		return inspection, false
	}
	inspection.Status = strings.TrimSpace(inspection.Status)
	inspection.Verdict = strings.ToLower(strings.TrimSpace(inspection.Verdict))
	inspection.Summary = truncateAgentRunes(strings.TrimSpace(inspection.Summary), 1000)
	inspection.RevisedPrompt = truncateAgentRunes(strings.TrimSpace(inspection.RevisedPrompt), 8000)
	issues := []string{}
	for _, issue := range inspection.Issues {
		if issue = truncateAgentRunes(strings.TrimSpace(issue), 300); issue != "" && len(issues) < 6 {
			issues = append(issues, issue)
		}
	}
	inspection.Issues = issues
	switch inspection.Status {
	case "passed":
		if len(issues) != 0 || inspection.Verdict != "keep" && !(isVideo && inspection.Verdict == "trim" && inspection.TrimStartSec != nil && inspection.TrimEndSec != nil) {
			return inspection, false
		}
		inspection.RevisedPrompt = ""
		if isVideo && inspection.Verdict == "trim" && inspection.TrimStartSec != nil && inspection.TrimEndSec != nil {
			s, e := *inspection.TrimStartSec, *inspection.TrimEndSec
			if s >= 0 && e > s+0.3 && (duration <= 0 || e <= duration+0.2) {
				if duration > 0 && e > duration {
					e = duration
					inspection.TrimEndSec = &e
				}
			} else {
				return inspection, false
			}
		} else {
			inspection.Verdict, inspection.TrimStartSec, inspection.TrimEndSec = "keep", nil, nil
		}
		inspection.Issues = []string{}
	case "unavailable":
		inspection.Verdict, inspection.Issues, inspection.RevisedPrompt, inspection.TrimStartSec, inspection.TrimEndSec = "", []string{}, "", nil, nil
	case "needs_revision":
		inspection.TrimStartSec, inspection.TrimEndSec = nil, nil
		if inspection.Verdict != "fix_reference" && inspection.Verdict != "regenerate" {
			inspection.Verdict = "regenerate"
		}
		if len(issues) == 0 || inspection.RevisedPrompt == "" {
			return inspection, false
		}
	default:
		return inspection, false
	}
	return inspection, inspection.Summary != ""
}

// agentInspectionImage 读取一张待验收图片的预览图（与页面查看大图用的 preview 规格一致），返回 data URL。
func agentInspectionImage(ctx context.Context, user model.AuthUser, storageKey string) (string, error) {
	if storageKey == "" {
		return "", errors.New("inspection image is not stored")
	}
	if file, mimeType, _, ok := OpenLocalUserWorkspaceImageVariant(user, storageKey, "preview"); ok {
		defer file.Close()
		data, err := io.ReadAll(io.LimitReader(file, agentReferenceImageBytes))
		if err != nil || len(data) == 0 {
			return "", errors.New("inspection image is unreadable")
		}
		return "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(data), nil
	}
	data, mimeType, err := readOrganizationFile(ctx, user.OrganizationID, storageKey, "preview", agentReferenceImageBytes)
	if err != nil {
		return "", err
	}
	return "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}

// agentVideoKeyFrames 用 ffmpeg 按时间顺序抽取关键帧、视频时长与音频发声区间；本机没有 ffmpeg 或视频读不出来时返回错误。
func agentVideoKeyFrames(ctx context.Context, organizationID, storageKey string) ([]string, float64, string, error) {
	source, duration, hasAudio, err := agentVideoSourceAndDuration(ctx, organizationID, storageKey)
	if err != nil {
		return nil, 0, "", err
	}
	frames := make([]string, 0, agentInspectionFrameCount)
	for index := range agentInspectionFrameCount {
		position := min(max(0, duration-0.05), duration*(0.05+float64(index)/float64(agentInspectionFrameCount-1)*0.9))
		frame, err := inspectionFrame(ctx, source, position)
		if err != nil {
			return nil, 0, "", fmt.Errorf("video frame %d extraction failed: %w", index+1, err)
		}
		frames = append(frames, frame)
	}
	audioNote := ""
	if !hasAudio {
		audioNote = fmt.Sprintf("总长 %.1fs，无音轨", duration)
	} else if segments := agentVideoAudioSegments(ctx, source, duration); len(segments) > 0 {
		audioNote = fmt.Sprintf("总长 %.1fs，音频发声区间 %s（裁切请勿截断发声区间，字幕可按此区间对时）", duration, strings.Join(segments, "、"))
	} else {
		audioNote = fmt.Sprintf("总长 %.1fs，全程有连续音频/背景音", duration)
	}
	return frames, duration, audioNote, nil
}

func inspectionFrame(ctx context.Context, source string, position float64) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, agentInspectionFrameTimeout)
	defer cancel()
	frame, err := exec.CommandContext(ctx, ffmpegBinary(), "-hide_banner", "-loglevel", "error", "-threads", "1", "-ss", strconv.FormatFloat(position, 'f', 3, 64), "-i", source,
		"-an", "-frames:v", "1", "-vf", "scale='min(768,iw)':-2", "-f", "image2pipe", "-c:v", "mjpeg", "-q:v", "4", "pipe:1").Output()
	if err != nil || len(frame) == 0 {
		return "", errors.New("无法读取视频关键帧")
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(frame), nil
}

// agentVideoAudioSegments 提取画布助手视频中的声音活跃区间，不能用作对白识别结果。
func agentVideoAudioSegments(ctx context.Context, source string, duration float64) []string {
	probeCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	runDetect := func(filter string) []byte {
		out, _ := exec.CommandContext(probeCtx, ffmpegBinary(), "-hide_banner", "-threads", "1", "-i", source, "-vn", "-af", filter, "-f", "null", "-").CombinedOutput()
		return out
	}
	type interval struct{ start, end float64 }
	parseSilences := func(raw []byte) []interval {
		var silences []interval
		curStart := -1.0
		for _, line := range strings.Split(string(raw), "\n") {
			if m := agentSilenceStartPattern.FindStringSubmatch(line); m != nil {
				if v, err := strconv.ParseFloat(m[1], 64); err == nil {
					curStart = max(0.0, min(v, duration))
				}
			} else if m := agentSilenceEndPattern.FindStringSubmatch(line); m != nil {
				if v, err := strconv.ParseFloat(m[1], 64); err == nil {
					end := max(0.0, min(v, duration))
					start := curStart
					if start < 0 {
						start = 0
					}
					if end > start {
						silences = append(silences, interval{start: start, end: end})
					}
					curStart = -1
				}
			}
		}
		if curStart >= 0 && duration > curStart {
			silences = append(silences, interval{start: curStart, end: duration})
		}
		return silences
	}
	// Strip low-frequency rumble/wind so speech boundaries stay clear even in stormy scenes
	silences := parseSilences(runDetect("highpass=f=220,lowpass=f=3400,silencedetect=n=-26dB:d=0.3"))
	if len(silences) == 0 {
		silences = parseSilences(runDetect("highpass=f=240,lowpass=f=3400,silencedetect=n=-20dB:d=0.3"))
	}
	if len(silences) == 0 {
		return nil
	}
	var active []interval
	cursor := 0.0
	for _, s := range silences {
		if s.start > cursor+0.15 {
			active = append(active, interval{start: cursor, end: s.start})
		}
		if s.end > cursor {
			cursor = s.end
		}
	}
	if duration > cursor+0.15 {
		active = append(active, interval{start: cursor, end: duration})
	}
	// 合并间隔极短的片段，最多输出 8 段供模型清晰参考。
	merged := make([]interval, 0, len(active))
	for _, seg := range active {
		if len(merged) > 0 && seg.start-merged[len(merged)-1].end < 0.25 {
			merged[len(merged)-1].end = seg.end
			continue
		}
		merged = append(merged, seg)
	}
	if len(merged) > 8 {
		merged = merged[:8]
	}
	formatted := make([]string, 0, len(merged))
	for _, seg := range merged {
		formatted = append(formatted, fmt.Sprintf("%.1f–%.1fs", seg.start, seg.end))
	}
	return formatted
}

// agentVideoSourceAndDuration 解析工作区视频的可读源（本地路径或签名 URL）、时长（秒）及是否含音轨。
func agentVideoSourceAndDuration(ctx context.Context, organizationID, storageKey string) (string, float64, bool, error) {
	source, err := agentMediaReadableSource(organizationID, storageKey)
	if err != nil {
		return "", 0, false, err
	}
	probeCtx, cancelProbe := context.WithTimeout(ctx, agentInspectionFrameTimeout)
	info, _ := exec.CommandContext(probeCtx, ffmpegBinary(), "-hide_banner", "-i", source).CombinedOutput()
	cancelProbe()
	match := agentVideoDurationPattern.FindSubmatch(info)
	if match == nil {
		return "", 0, false, fmt.Errorf("video duration is unavailable: %s", truncateAgentRunes(strings.TrimSpace(string(info)), 200))
	}
	hours, _ := strconv.ParseFloat(string(match[1]), 64)
	minutes, _ := strconv.ParseFloat(string(match[2]), 64)
	seconds, _ := strconv.ParseFloat(string(match[3]), 64)
	duration := hours*3600 + minutes*60 + seconds
	if duration <= 0 {
		return "", 0, false, errors.New("video duration is invalid")
	}
	return source, duration, agentAudioStreamPattern.Match(info), nil
}

// agentMediaReadableSource 将工作区文件的 storageKey 解析为本机路径或 30 分钟有效签名 URL。
func agentMediaReadableSource(organizationID, storageKey string) (string, error) {
	item, ok, err := repository.GetUserFile(organizationID, storageKey)
	if err != nil || !ok {
		return "", errors.New("media file is not stored")
	}
	if effectiveStorageDriver(item.StorageDriver) == "local" {
		setting, err := currentUserStorageSetting()
		if err != nil {
			return "", err
		}
		return localStorageObjectPath(setting, item.ObjectKey)
	}
	source, ok := signedOrganizationFileURL(item, "", 30*time.Minute)
	if !ok {
		return "", errors.New("media URL is unavailable")
	}
	return source, nil
}
