package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/yypyyd/infinite-canvas/model"
	"github.com/yypyyd/infinite-canvas/repository"
)

const (
	cloudComposeTimeout       = 10 * time.Minute
	cloudComposeDownloadLimit = 512 << 20
)

var cloudRenderPollInterval = 3 * time.Second

type cloudComposeMedia struct {
	clipURLs       []string
	voiceURLs      []string
	clipDurations  []float64
	voiceDurations []float64
	bgmURL         string
}

func cloudComposeProvider(endpoint string) string {
	parsed, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil {
		return ""
	}
	host := strings.ToLower(parsed.Hostname())
	switch {
	case host == "mcp.json2video.com" || strings.HasSuffix(host, ".json2video.com"):
		return "json2video"
	case host == "mcp.shotstack.io" || strings.HasSuffix(host, ".shotstack.io"):
		return "shotstack"
	default:
		return ""
	}
}

func cloudComposePublicURL(user model.AuthUser, storageKey string) (string, error) {
	item, exists, err := repository.GetUserFile(user.OrganizationID, strings.TrimSpace(storageKey))
	if err != nil {
		return "", err
	}
	if !exists {
		return "", safeMessageError{message: "合片素材不存在或已被清理"}
	}
	if effectiveStorageDriver(item.StorageDriver) == "local" {
		return "", safeMessageError{message: "云端合片需要公网对象存储，当前素材保存在服务器本地，请改用内置合片或先开启对象存储"}
	}
	publicURL, ok := signedOrganizationFileURL(item, "", 30*time.Minute)
	if !ok || !strings.HasPrefix(strings.ToLower(publicURL), "https://") {
		return "", safeMessageError{message: "合片素材无法生成公网可访问的 HTTPS 地址"}
	}
	return publicURL, nil
}

func resolveCloudComposeMedia(ctx context.Context, user model.AuthUser, spec CanvasComposeSpec) (cloudComposeMedia, error) {
	media := cloudComposeMedia{
		clipURLs:       make([]string, len(spec.Clips)),
		voiceURLs:      make([]string, len(spec.Clips)),
		clipDurations:  make([]float64, len(spec.Clips)),
		voiceDurations: make([]float64, len(spec.Clips)),
	}
	if spec.BGMStorageKey != "" {
		bgmURL, err := cloudComposePublicURL(user, spec.BGMStorageKey)
		if err != nil {
			return media, err
		}
		media.bgmURL = bgmURL
	}
	probe := func(storageKey string) (float64, error) {
		source, err := cloudComposePublicURL(user, storageKey)
		if err != nil {
			return 0, err
		}
		info, probeErr := probeFFmpegMedia(ctx, source)
		if probeErr != nil || info.duration <= 0 {
			return 0, errors.New("无法读取媒体时长")
		}
		return info.duration, nil
	}
	for i := range spec.Clips {
		clip := &spec.Clips[i]
		clipURL, err := cloudComposePublicURL(user, clip.StorageKey)
		if err != nil {
			return media, err
		}
		media.clipURLs[i] = clipURL
		if clip.VoiceStorageKey != "" {
			voiceURL, err := cloudComposePublicURL(user, clip.VoiceStorageKey)
			if err != nil {
				return media, err
			}
			media.voiceURLs[i] = voiceURL
			if duration, err := probe(clip.VoiceStorageKey); err == nil {
				media.voiceDurations[i] = duration
			}
		}
		duration := 0.0
		trimStart := 0.0
		if clip.TrimStartSec != nil {
			trimStart = *clip.TrimStartSec
		}
		if clip.Kind == "image" {
			if clip.DurationSec != nil {
				duration = *clip.DurationSec
			} else if media.voiceDurations[i] > 0 {
				duration = math.Min(20, math.Max(2, media.voiceDurations[i]+0.45))
			} else {
				duration = 3.5
			}
		} else if clip.TrimEndSec != nil {
			duration = *clip.TrimEndSec - trimStart
		} else if clip.TrimStartSec != nil {
			if sourceDuration, err := probe(clip.StorageKey); err == nil {
				duration = sourceDuration - trimStart
			}
		} else if clip.DurationSec != nil {
			duration = *clip.DurationSec
		} else if sourceDuration, err := probe(clip.StorageKey); err == nil {
			duration = sourceDuration
		}
		if duration < 0.3 || !finite(duration) {
			return media, safeMessageError{message: "无法确定片段时长，请检查片段素材或入出点"}
		}
		media.clipDurations[i] = duration
	}
	return media, nil
}

func json2VideoSubtitleElements(clip CanvasComposeClip, clipDuration float64, outH int) []map[string]any {
	fontSize := 34
	if outH >= 1920 {
		fontSize = 44
	}
	bottomPadding := 54
	if outH >= 1920 {
		bottomPadding = 96
	}
	textElement := func(text string, start, duration float64) map[string]any {
		return map[string]any{
			"type":     "text",
			"text":     text,
			"start":    start,
			"duration": duration,
			"position": "custom",
			"x":        0,
			"y":        outH - bottomPadding - fontSize*4,
			"width":    "100%",
			"height":   fontSize * 4,
			"settings": map[string]any{
				"font-family":         "Arial, PingFang SC, Microsoft YaHei, sans-serif",
				"font-size":           fmt.Sprintf("%dpx", fontSize),
				"font-weight":         "700",
				"color":               "#FFFFFF",
				"background-color":    "rgba(0,0,0,0.55)",
				"text-align":          "center",
				"horizontal-position": "center",
				"vertical-position":   "bottom",
				"padding":             "8px 16px",
			},
		}
	}
	elements := make([]map[string]any, 0, 4)
	if len(clip.Subtitles) > 0 {
		for _, cue := range clip.Subtitles {
			if cue.StartSec >= clipDuration {
				continue
			}
			end := math.Min(cue.EndSec, clipDuration)
			if end <= cue.StartSec {
				continue
			}
			elements = append(elements, textElement(cue.Text, cue.StartSec, end-cue.StartSec))
		}
		return elements
	}
	text := strings.TrimSpace(clip.Subtitle)
	start := 0.0
	if clip.SubtitleStartSec != nil {
		start = math.Max(0, *clip.SubtitleStartSec)
	}
	duration := clipDuration - start
	if clip.SubtitleEndSec != nil {
		duration = math.Min(*clip.SubtitleEndSec, clipDuration) - start
	}
	if text != "" && start < clipDuration && duration >= 0.25 {
		elements = append(elements, textElement(text, start, duration))
	}
	return elements
}

func buildJSON2VideoMovie(spec CanvasComposeSpec, media cloudComposeMedia, outW, outH int) (map[string]any, error) {
	scenes := make([]map[string]any, 0, len(spec.Clips))
	for i := range spec.Clips {
		clip := &spec.Clips[i]
		duration := media.clipDurations[i]
		scene := map[string]any{
			"duration":         duration,
			"background-color": "#000000",
		}
		if i > 0 && spec.Transition == "fade" && duration >= 0.6 {
			scene["transition"] = map[string]any{"type": "xfade", "style": "fade", "duration": 0.25}
		}
		elements := make([]map[string]any, 0, 6)
		visual := map[string]any{
			"src":      media.clipURLs[i],
			"duration": duration,
			"resize":   "cover",
			"position": "center-center",
		}
		trimStart := 0.0
		if clip.TrimStartSec != nil {
			trimStart = *clip.TrimStartSec
		}
		if clip.Kind == "image" {
			visual["type"] = "image"
			if clip.Motion == "zoom_in" || clip.Motion == "zoom_out" {
				visual["zoom"] = 0.08
			}
		} else {
			visual["type"] = "video"
			visual["seek"] = trimStart
			hasVoice := media.voiceURLs[i] != ""
			if clip.MuteOriginal || hasVoice {
				visual["muted"] = true
			} else {
				visual["volume"] = 1.0
			}
		}
		elements = append(elements, visual)
		if voiceURL := media.voiceURLs[i]; voiceURL != "" {
			voiceDuration := media.voiceDurations[i]
			if voiceDuration <= 0 || voiceDuration > duration {
				voiceDuration = duration
			}
			elements = append(elements, map[string]any{
				"type":     "audio",
				"src":      voiceURL,
				"start":    math.Min(clip.VoiceDelaySec, math.Max(0, duration-0.2)),
				"duration": math.Min(voiceDuration, duration),
				"volume":   1.0,
			})
		}
		elements = append(elements, json2VideoSubtitleElements(*clip, duration, outH)...)
		scene["elements"] = elements
		scenes = append(scenes, scene)
	}
	movie := map[string]any{
		"resolution": "custom",
		"width":      outW,
		"height":     outH,
		"quality":    "high",
		"scenes":     scenes,
	}
	if media.bgmURL != "" {
		volume := 0.18
		if spec.BGMVolume != nil {
			volume = *spec.BGMVolume
		}
		movie["elements"] = []map[string]any{{
			"type":     "audio",
			"src":      media.bgmURL,
			"start":    0,
			"loop":     -1,
			"duration": -2,
			"volume":   volume,
			"fade-in":  0.4,
			"fade-out": 0.6,
		}}
	}
	return movie, nil
}

func shotstackSubtitleClips(clip CanvasComposeClip, cursor, clipDuration float64, outW, outH int) []map[string]any {
	fontSize := 28
	if outH >= 1920 {
		fontSize = 40
	}
	makeClip := func(text string, start, length float64) map[string]any {
		return map[string]any{
			"asset": map[string]any{
				"type":       "rich-text",
				"text":       text,
				"font":       map[string]any{"family": "Arial", "size": fontSize, "color": "#ffffff", "lineHeight": 1.15},
				"alignment":  map[string]any{"horizontal": "center", "vertical": "bottom"},
				"background": "rgba(0,0,0,0.55)",
				"width":      int(float64(outW) * 0.86),
			},
			"start":    start,
			"length":   length,
			"position": "center",
		}
	}
	clips := make([]map[string]any, 0, 4)
	if len(clip.Subtitles) > 0 {
		for _, cue := range clip.Subtitles {
			if cue.StartSec >= clipDuration {
				continue
			}
			end := math.Min(cue.EndSec, clipDuration)
			if end <= cue.StartSec {
				continue
			}
			clips = append(clips, makeClip(cue.Text, cursor+cue.StartSec, end-cue.StartSec))
		}
		return clips
	}
	text := strings.TrimSpace(clip.Subtitle)
	start := 0.0
	if clip.SubtitleStartSec != nil {
		start = math.Max(0, *clip.SubtitleStartSec)
	}
	end := clipDuration
	if clip.SubtitleEndSec != nil {
		end = math.Min(*clip.SubtitleEndSec, clipDuration)
	}
	if text != "" && start < clipDuration && end-start >= 0.25 {
		clips = append(clips, makeClip(text, cursor+start, end-start))
	}
	return clips
}

func buildShotstackEdit(spec CanvasComposeSpec, media cloudComposeMedia, outW, outH int) (map[string]any, error) {
	visualClips := make([]map[string]any, 0, len(spec.Clips))
	audioClips := make([]map[string]any, 0, len(spec.Clips)+1)
	subtitleClips := make([]map[string]any, 0, 6)
	cursor := 0.0
	for i := range spec.Clips {
		clip := &spec.Clips[i]
		duration := media.clipDurations[i]
		asset := map[string]any{
			"type": "image",
			"src":  media.clipURLs[i],
		}
		volume := 1.0
		motion := ""
		if clip.Kind == "image" {
			if clip.Motion == "zoom_in" {
				motion = "zoomIn"
			} else if clip.Motion == "zoom_out" {
				motion = "zoomOut"
			}
		} else {
			asset["type"] = "video"
			trimStart := 0.0
			if clip.TrimStartSec != nil {
				trimStart = *clip.TrimStartSec
			}
			if trimStart > 0 {
				asset["trim"] = trimStart
			}
			hasVoice := media.voiceURLs[i] != ""
			if clip.MuteOriginal || hasVoice {
				volume = 0
			}
			asset["volume"] = volume
		}
		visual := map[string]any{
			"asset":    asset,
			"start":    cursor,
			"length":   duration,
			"fit":      "cover",
			"position": "center",
		}
		if motion != "" {
			visual["effect"] = motion
		}
		if i > 0 && spec.Transition == "fade" && duration >= 0.6 {
			visual["transition"] = map[string]any{"in": "fade", "out": "fade"}
		} else if i < len(spec.Clips)-1 && spec.Transition == "fade" && duration >= 0.6 {
			visual["transition"] = map[string]any{"out": "fade"}
		}
		visualClips = append(visualClips, visual)
		if voiceURL := media.voiceURLs[i]; voiceURL != "" {
			delay := math.Min(clip.VoiceDelaySec, math.Max(0, duration-0.2))
			length := media.voiceDurations[i]
			if length <= 0 || length > duration-delay {
				length = duration - delay
			}
			audioClips = append(audioClips, map[string]any{
				"asset":  map[string]any{"type": "audio", "src": voiceURL, "volume": 1},
				"start":  cursor + delay,
				"length": length,
			})
		}
		subtitleClips = append(subtitleClips, shotstackSubtitleClips(*clip, cursor, duration, outW, outH)...)
		cursor += duration
	}
	tracks := []map[string]any{{"clips": visualClips}}
	if len(audioClips) > 0 {
		tracks = append(tracks, map[string]any{"clips": audioClips})
	}
	if len(subtitleClips) > 0 {
		tracks = append(tracks, map[string]any{"clips": subtitleClips})
	}
	if media.bgmURL != "" && cursor > 0 {
		volume := 0.18
		if spec.BGMVolume != nil {
			volume = *spec.BGMVolume
		}
		tracks = append(tracks, map[string]any{
			"clips": []map[string]any{{
				"asset":  map[string]any{"type": "audio", "src": media.bgmURL, "volume": volume},
				"start":  0,
				"length": cursor,
			}},
		})
	}
	return map[string]any{
		"timeline": map[string]any{
			"background": "#000000",
			"tracks":     tracks,
		},
		"output": map[string]any{
			"format": "mp4",
			"size":   map[string]any{"width": outW, "height": outH},
		},
	}, nil
}

type cloudRenderState struct {
	Status      string
	URL         string
	ID          string
	Error       string
	DurationSec float64
}

func parseCloudRenderState(raw string) cloudRenderState {
	state := cloudRenderState{}
	trimmed := strings.TrimSpace(raw)
	if start, end := strings.Index(trimmed, "{"), strings.LastIndex(trimmed, "}"); start >= 0 && end > start {
		trimmed = trimmed[start : end+1]
	}
	var payload any
	if err := json.Unmarshal([]byte(trimmed), &payload); err != nil {
		return state
	}
	root, ok := payload.(map[string]any)
	if !ok {
		return state
	}
	state.Status = strings.ToLower(stringValue(root["status"]))
	if state.Status == "" {
		state.Status = strings.ToLower(stringValue(root["state"]))
	}
	state.ID = firstNonEmptyString(root["project"], root["renderId"], root["render_id"], root["jobId"], root["job_id"])
	if response, ok := root["response"].(map[string]any); ok {
		if state.ID == "" {
			state.ID = firstNonEmptyString(response["id"], response["renderId"])
		}
		if state.Status == "" {
			state.Status = strings.ToLower(stringValue(response["status"]))
		}
		if url := firstNonEmptyString(response["url"], response["videoUrl"], response["video_url"]); url != "" {
			state.URL = url
		}
		if errObj, ok := response["error"].(map[string]any); ok && state.Error == "" {
			state.Error = stringValue(errObj["message"])
		}
	}
	if state.ID == "" {
		state.ID = firstNonEmptyString(root["id"])
	}
	if state.URL == "" {
		state.URL = firstNonEmptyString(root["url"], root["video_url"], root["videoUrl"], root["output_url"])
	}
	if state.URL == "" {
		state.URL = findStringByKeys(root, map[string]bool{"url": true, "video_url": true, "videoUrl": true, "output_url": true}, 3)
	}
	if state.Error == "" {
		switch value := root["error"].(type) {
		case string:
			state.Error = value
		case map[string]any:
			state.Error = stringValue(value["message"])
		}
	}
	if state.Error == "" {
		state.Error = firstNonEmptyString(root["msg"], root["message"])
	}
	if state.Status == "" && state.URL != "" {
		state.Status = "done"
	}
	for _, value := range []any{root["duration"], root["duration_sec"], root["durationSec"]} {
		if f, ok := floatValue(value); ok && f > 0 {
			state.DurationSec = f
			break
		}
	}
	return state
}

func findStringByKeys(node any, keys map[string]bool, depth int) string {
	if depth < 0 {
		return ""
	}
	object, ok := node.(map[string]any)
	if !ok {
		return ""
	}
	for key, value := range object {
		if keys[key] {
			if text := stringValue(value); strings.HasPrefix(strings.ToLower(text), "http") {
				return text
			}
		}
	}
	for _, value := range object {
		if nested, ok := value.(map[string]any); ok {
			if found := findStringByKeys(nested, keys, depth-1); found != "" {
				return found
			}
		}
	}
	return ""
}

func firstNonEmptyString(values ...any) string {
	for _, value := range values {
		if text := strings.TrimSpace(stringValue(value)); text != "" {
			return text
		}
	}
	return ""
}

func stringValue(value any) string {
	text, _ := value.(string)
	return text
}

func floatValue(value any) (float64, bool) {
	number, ok := value.(float64)
	return number, ok
}

func cloudRenderFinished(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "done", "completed", "complete", "ready", "succeeded", "success":
		return true
	default:
		return false
	}
}

func cloudRenderFailed(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "failed", "error", "cancelled", "canceled", "rejected":
		return true
	default:
		return false
	}
}

func mcpToolAvailable(server model.UserMCPServer, name string) bool {
	for _, tool := range server.Tools {
		if tool.Name == name && !tool.Blocked {
			return true
		}
	}
	return false
}

func downloadCloudComposeVideo(ctx context.Context, sourceURL string) (string, int64, error) {
	parsed, err := url.Parse(strings.TrimSpace(sourceURL))
	if err != nil || !strings.EqualFold(parsed.Scheme, "https") || parsed.User != nil || parsed.Hostname() == "" {
		return "", 0, safeMessageError{message: "云端合片返回的视频地址无效"}
	}
	client := newUserMCPHTTPClient(nil)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, sourceURL, nil)
	if err != nil {
		return "", 0, safeMessageError{message: "无法下载云端成片"}
	}
	response, err := client.Do(request)
	if err != nil {
		return "", 0, safeMessageError{message: "下载云端成片失败，请稍后重试"}
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "", 0, safeMessageError{message: fmt.Sprintf("下载云端成片失败（%d）", response.StatusCode)}
	}
	temp, err := os.CreateTemp("", "canvas-cloud-compose-*.mp4")
	if err != nil {
		return "", 0, safeMessageError{message: "无法保存云端成片"}
	}
	path := temp.Name()
	written, copyErr := io.Copy(temp, io.LimitReader(response.Body, cloudComposeDownloadLimit+1))
	closeErr := temp.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(path)
		return "", 0, safeMessageError{message: "云端成片下载中断"}
	}
	if written <= 0 {
		_ = os.Remove(path)
		return "", 0, safeMessageError{message: "云端成片下载结果为空"}
	}
	if written > cloudComposeDownloadLimit {
		_ = os.Remove(path)
		return "", 0, safeMessageError{message: "云端成片超过 512MB 大小限制"}
	}
	return path, written, nil
}

// composeCanvasVideoViaMCP 通过用户已启用的 JSON2Video / Shotstack 远程 MCP 渲染时间线，再归档回站内存储。
func composeCanvasVideoViaMCP(ctx context.Context, user model.AuthUser, taskID string, spec CanvasComposeSpec, outW, outH int) (CanvasComposeResult, error) {
	server, exists, err := repository.GetUserMCPServer(user.ID, spec.CloudServerID)
	if err != nil {
		return CanvasComposeResult{}, err
	}
	if !exists || !server.Enabled {
		return CanvasComposeResult{}, safeMessageError{message: "所选云端剪辑服务不存在或已停用，请到扩展中心启用"}
	}
	provider := cloudComposeProvider(server.Endpoint)
	if provider == "" {
		return CanvasComposeResult{}, safeMessageError{message: "当前仅支持通过 JSON2Video 或 Shotstack 的远程 MCP 进行云端合片"}
	}
	if !mcpToolAvailable(server, "render_video") {
		return CanvasComposeResult{}, safeMessageError{message: "该 MCP 服务未发现可用的 render_video 工具，请到扩展中心刷新工具列表"}
	}
	renderCtx, cancel := context.WithTimeout(ctx, cloudComposeTimeout)
	defer cancel()
	media, err := resolveCloudComposeMedia(renderCtx, user, spec)
	if err != nil {
		return CanvasComposeResult{}, err
	}
	var submitArguments map[string]any
	statusTool := ""
	if provider == "json2video" {
		statusTool = "check_status"
		movie, buildErr := buildJSON2VideoMovie(spec, media, outW, outH)
		if buildErr != nil {
			return CanvasComposeResult{}, buildErr
		}
		movieJSON, marshalErr := json.Marshal(movie)
		if marshalErr != nil {
			return CanvasComposeResult{}, marshalErr
		}
		submitArguments = map[string]any{"movie": string(movieJSON), "wait": true, "client_request_id": taskID}
	} else {
		statusTool = "get_render_status"
		edit, buildErr := buildShotstackEdit(spec, media, outW, outH)
		if buildErr != nil {
			return CanvasComposeResult{}, buildErr
		}
		submitArguments = map[string]any{"edit": edit}
	}
	session, err := openUserMCPSession(renderCtx, server)
	if err != nil {
		return CanvasComposeResult{}, err
	}
	defer session.Close()

	submitResult, err := callMCPTool(renderCtx, session, "render_video", submitArguments)
	if err != nil {
		return CanvasComposeResult{}, mcpDiscoveryError(renderCtx, err, "云端渲染")
	}
	submitText := mcpCallResultText(submitResult)
	if submitResult != nil && submitResult.IsError {
		return CanvasComposeResult{}, safeMessageError{message: truncateMCPText(firstPricingNonEmpty(submitText, "云端剪辑服务拒绝了渲染请求"), 240)}
	}
	state := parseCloudRenderState(submitText)
	renderID := state.ID
	videoURL := state.URL
	if videoURL == "" && (renderID == "" || statusTool == "") {
		return CanvasComposeResult{}, safeMessageError{message: "云端剪辑服务未返回任务 ID 或成片地址"}
	}
	if !mcpToolAvailable(server, statusTool) && videoURL == "" {
		return CanvasComposeResult{}, safeMessageError{message: "该 MCP 服务缺少状态查询工具，请到扩展中心刷新工具列表"}
	}
	for videoURL == "" {
		if cloudRenderFailed(state.Status) {
			return CanvasComposeResult{}, safeMessageError{message: truncateMCPText(firstPricingNonEmpty(state.Error, "云端渲染失败"), 240)}
		}
		if cloudRenderFinished(state.Status) && renderID == "" {
			return CanvasComposeResult{}, safeMessageError{message: "云端渲染已完成但未返回成片地址"}
		}
		select {
		case <-renderCtx.Done():
			return CanvasComposeResult{}, safeMessageError{message: "云端渲染等待超时，请稍后在服务商控制台查看任务结果"}
		case <-time.After(cloudRenderPollInterval):
		}
		pollArgs := map[string]any{"project": renderID}
		if provider == "shotstack" {
			pollArgs = map[string]any{"id": renderID}
		}
		pollResult, pollErr := callMCPTool(renderCtx, session, statusTool, pollArgs)
		if pollErr != nil {
			return CanvasComposeResult{}, mcpDiscoveryError(renderCtx, pollErr, "云端渲染状态查询")
		}
		pollText := mcpCallResultText(pollResult)
		if pollResult != nil && pollResult.IsError {
			return CanvasComposeResult{}, safeMessageError{message: truncateMCPText(firstPricingNonEmpty(pollText, "云端渲染状态查询失败"), 240)}
		}
		next := parseCloudRenderState(pollText)
		if next.ID != "" {
			renderID = firstPricingNonEmpty(next.ID, renderID)
		}
		if next.Status != "" {
			state.Status = next.Status
		}
		if next.Error != "" {
			state.Error = next.Error
		}
		if next.DurationSec > 0 {
			state.DurationSec = next.DurationSec
		}
		if next.URL != "" {
			videoURL = next.URL
		}
	}
	path, size, err := downloadCloudComposeVideo(renderCtx, videoURL)
	if err != nil {
		return CanvasComposeResult{}, err
	}
	defer os.Remove(path)
	file, err := os.Open(path)
	if err != nil {
		return CanvasComposeResult{}, safeMessageError{message: "无法读取云端成片文件"}
	}
	defer file.Close()
	archived, err := ArchiveGeneratedFile(renderCtx, user, taskID, "video", 0, "video/mp4", size, file)
	if err != nil {
		return CanvasComposeResult{}, err
	}
	totalDuration := 0.0
	for _, duration := range media.clipDurations {
		totalDuration += duration
	}
	if state.DurationSec > 0 {
		totalDuration = state.DurationSec
	}
	return CanvasComposeResult{
		StorageKey: archived.StorageKey,
		DurationMS: int(math.Round(totalDuration * 1000)),
		Width:      outW,
		Height:     outH,
		Spec:       spec,
	}, nil
}
