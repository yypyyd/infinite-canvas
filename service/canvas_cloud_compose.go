package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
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
	cloudComposeTimeout          = 15 * time.Minute
	cloudComposeDownloadTimeout  = 5 * time.Minute
	cloudComposeArchiveTimeout   = 5 * time.Minute
	cloudComposeDownloadLimit    = 512 << 20
	cloudShotstackFontFamily     = "NotoSansSC-Regular"
	cloudShotstackFontSource     = "https://shotstack-assets.s3.amazonaws.com/fonts/NotoSansSC-Regular.otf"
	cloudComposeSubtitleMargin   = 0.115
	cloudComposePortraitMargin   = 0.155
	cloudRenderMaxTransientFails = 3
	cloudComposeMediaURLTTL      = 2 * time.Hour
)

var cloudRenderPollInterval = 3 * time.Second

type cloudComposeMedia struct {
	clipURLs       []string
	voiceURLs      []string
	clipStarts     []float64
	clipDurations  []float64
	voiceDurations []float64
	bgmURL         string
	bgmDuration    float64
}

type cloudSubtitleCue struct {
	text     string
	startSec float64
	endSec   float64
}

type cloudRenderState struct {
	Status      string
	URL         string
	ID          string
	Error       string
	DurationSec float64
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

func cloudComposeStatusTool(provider string) string {
	if provider == "json2video" {
		return "check_status"
	}
	if provider == "shotstack" {
		return "get_render_status"
	}
	return ""
}

func mcpToolAvailable(server model.UserMCPServer, name string) bool {
	for _, tool := range server.Tools {
		if tool.Name == name && tool.Enabled && !tool.Blocked {
			return true
		}
	}
	return false
}

func supportsCloudComposeServer(server model.UserMCPServer) bool {
	if !server.Enabled {
		return false
	}
	provider := cloudComposeProvider(server.Endpoint)
	if provider == "" {
		return false
	}
	return mcpToolAvailable(server, "render_video") && mcpToolAvailable(server, cloudComposeStatusTool(provider))
}

func agentCloudComposePrompt(userID string) string {
	servers, err := repository.ListUserMCPServers(strings.TrimSpace(userID))
	if err != nil {
		return ""
	}
	lines := make([]string, 0, len(servers))
	for _, server := range servers {
		if !supportsCloudComposeServer(server) {
			continue
		}
		provider := "Shotstack"
		if cloudComposeProvider(server.Endpoint) == "json2video" {
			provider = "JSON2Video"
		}
		name := truncateMCPText(server.Name, 40)
		lines = append(lines, fmt.Sprintf("- 服务名称「%s」（%s），cloudServerId：%s", name, provider, server.ID))
	}
	if len(lines) == 0 {
		return ""
	}
	return "## 云端合片服务\n用户已在扩展中心启用并授权以下云端合片服务：\n" + strings.Join(lines, "\n") +
		"\n仅当用户明确要求使用云端合片/指定服务商，或已确认愿意承担服务商费用时，才在 video_compose 传入对应的 cloudServerId；用户未明确要求时一律使用平台内置本地渲染，避免擅自产生第三方费用。不要向用户展示 cloudServerId 或服务内部 ID，只在工具调用中使用。"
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
	publicURL, ok := signedOrganizationFileURL(item, "", cloudComposeMediaURLTTL)
	if !ok || !strings.HasPrefix(strings.ToLower(publicURL), "https://") {
		return "", safeMessageError{message: "合片素材无法生成公网可访问的 HTTPS 地址"}
	}
	return publicURL, nil
}

func cloudClipKind(clip CanvasComposeClip) string {
	kind := strings.ToLower(strings.TrimSpace(clip.Kind))
	if kind == "" {
		if strings.HasPrefix(strings.TrimSpace(clip.StorageKey), "image:") {
			kind = "image"
		} else {
			kind = "video"
		}
	}
	return kind
}

func cloudSubtitleCues(clip CanvasComposeClip, clipDuration float64, voiceDuration float64) []cloudSubtitleCue {
	cues := make([]cloudSubtitleCue, 0, max(1, len(clip.Subtitles)))
	if len(clip.Subtitles) > 0 {
		for _, cue := range clip.Subtitles {
			text := strings.TrimSpace(cue.Text)
			if text == "" {
				continue
			}
			start := max(0.0, cue.StartSec)
			end := min(cue.EndSec, clipDuration)
			if end <= start {
				continue
			}
			cues = append(cues, cloudSubtitleCue{text: text, startSec: start, endSec: end})
		}
		return cues
	}
	text := strings.TrimSpace(clip.Subtitle)
	if text == "" {
		return cues
	}
	start := 0.1
	end := max(0.4, clipDuration-0.1)
	if voiceDuration > 0 && clip.SubtitleStartSec == nil && clip.SubtitleEndSec == nil {
		start = 0.05
		end = min(clipDuration, max(0.5, voiceDuration+0.2))
	}
	if clip.SubtitleStartSec != nil {
		start = max(0.0, min(*clip.SubtitleStartSec, max(0.0, clipDuration-0.25)))
	}
	if clip.SubtitleEndSec != nil {
		end = max(start+0.25, min(*clip.SubtitleEndSec, clipDuration))
	}
	end = min(end, clipDuration)
	if end <= start {
		return cues
	}
	cues = append(cues, cloudSubtitleCue{text: text, startSec: start, endSec: end})
	return cues
}

func resolveCloudComposeMedia(ctx context.Context, user model.AuthUser, spec CanvasComposeSpec) (cloudComposeMedia, error) {
	media := cloudComposeMedia{
		clipURLs:       make([]string, len(spec.Clips)),
		voiceURLs:      make([]string, len(spec.Clips)),
		clipStarts:     make([]float64, len(spec.Clips)),
		clipDurations:  make([]float64, len(spec.Clips)),
		voiceDurations: make([]float64, len(spec.Clips)),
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
	if spec.BGMStorageKey != "" {
		bgmURL, err := cloudComposePublicURL(user, spec.BGMStorageKey)
		if err != nil {
			return media, err
		}
		media.bgmURL = bgmURL
		if duration, err := probe(spec.BGMStorageKey); err == nil {
			media.bgmDuration = duration
		}
	}
	totalDuration := 0.0
	for i := range spec.Clips {
		clip := &spec.Clips[i]
		kind := cloudClipKind(*clip)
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
		if kind == "image" {
			duration = 3.5
			if clip.DurationSec != nil && *clip.DurationSec > 0 {
				duration = *clip.DurationSec
			} else if media.voiceDurations[i] > 0 {
				duration = max(2.0, media.voiceDurations[i]+0.45)
			}
			duration = min(max(duration, 0.5), 20.0)
		} else {
			sourceDuration := 0.0
			if probed, err := probe(clip.StorageKey); err == nil {
				sourceDuration = probed
			}
			trimStart := 0.0
			if clip.TrimStartSec != nil && *clip.TrimStartSec > 0 {
				if sourceDuration > 0 {
					trimStart = min(*clip.TrimStartSec, max(0.0, sourceDuration-0.3))
				} else {
					trimStart = *clip.TrimStartSec
				}
			}
			hasExplicitDuration := false
			if clip.TrimEndSec != nil && *clip.TrimEndSec > trimStart+0.25 {
				trimEnd := *clip.TrimEndSec
				if sourceDuration > 0 {
					trimEnd = min(trimEnd, sourceDuration)
				}
				duration = trimEnd - trimStart
				hasExplicitDuration = true
			} else if clip.DurationSec != nil && *clip.DurationSec > 0.25 {
				trimEnd := trimStart + *clip.DurationSec
				if sourceDuration > 0 {
					trimEnd = min(trimEnd, sourceDuration)
				}
				duration = trimEnd - trimStart
				hasExplicitDuration = true
			} else if sourceDuration > 0 {
				duration = sourceDuration - trimStart
			}
			if !finite(duration) || duration <= 0 || (!hasExplicitDuration && sourceDuration <= 0) {
				return media, safeMessageError{message: fmt.Sprintf("第 %d 个视频片段无法确定时长，请检查素材或入出点", i+1)}
			}
			duration = max(0.3, duration)
			media.clipStarts[i] = trimStart
		}
		media.clipDurations[i] = duration
		totalDuration += duration
		if totalDuration > agentComposeMaxTotalSec {
			return media, safeMessageError{message: fmt.Sprintf("合成成片总时长不能超过 %.0f 秒", agentComposeMaxTotalSec)}
		}
	}
	return media, nil
}

func cloudClipStart(media cloudComposeMedia, index int) float64 {
	if index >= 0 && index < len(media.clipStarts) {
		return media.clipStarts[index]
	}
	return 0
}

func cloudVoiceURL(media cloudComposeMedia, index int) string {
	if index >= 0 && index < len(media.voiceURLs) {
		return media.voiceURLs[index]
	}
	return ""
}

func cloudVoiceDuration(media cloudComposeMedia, index int) float64 {
	if index >= 0 && index < len(media.voiceDurations) {
		return media.voiceDurations[index]
	}
	return 0
}
func cloudClipDuration(media cloudComposeMedia, index int) float64 {
	if index >= 0 && index < len(media.clipDurations) && media.clipDurations[index] > 0 {
		return media.clipDurations[index]
	}
	return 3.0
}

func json2VideoSubtitleElements(clip CanvasComposeClip, clipDuration, voiceDuration float64, outW, outH int) []map[string]any {
	cues := cloudSubtitleCues(clip, clipDuration, voiceDuration)
	if len(cues) == 0 {
		return nil
	}
	portrait := outH > outW
	shortEdge := min(outW, outH)
	fontSize := max(30, int(math.Round(float64(shortEdge)*0.048)))
	borderW := max(3, int(math.Round(float64(shortEdge)*0.0055)))
	bottomY := int(math.Round(float64(outH) * 0.90))
	if portrait {
		bottomY = int(math.Round(float64(outH) * 0.85))
	}
	elements := make([]map[string]any, 0, len(cues))
	for _, cue := range cues {
		lines := wrapComposeSubtitleLines(cue.text, portrait)
		if len(lines) == 0 {
			continue
		}
		for i := range lines {
			lines[i] = html.EscapeString(lines[i])
		}
		lineHeight := float64(fontSize) * 1.32
		height := int(math.Round(float64(len(lines))*lineHeight + float64(fontSize)*0.5))
		y := max(0, int(math.Round(float64(bottomY)-float64(height)+float64(fontSize)*0.25)))
		elements = append(elements, map[string]any{
			"type":     "text",
			"style":    "001",
			"text":     strings.Join(lines, "\n"),
			"start":    cue.startSec,
			"duration": cue.endSec - cue.startSec,
			"position": "custom",
			"x":        0,
			"y":        y,
			"width":    "100%",
			"height":   height,
			"settings": map[string]any{
				"font-family": "Noto Sans SC",
				"font-size":   fmt.Sprintf("%dpx", fontSize),
				"font-weight": "600",
				"color":       "#FFFFFF",
				"text-align":  "center",
				"line-height": "1.32",
				"margin":      "0px",
				"padding":     "0px",
				"text-shadow": fmt.Sprintf("-%dpx 0 0 rgba(0,0,0,0.95), %dpx 0 0 rgba(0,0,0,0.95), 0 -%dpx 0 rgba(0,0,0,0.95), 0 %dpx 0 rgba(0,0,0,0.95), 0 3px 6px rgba(0,0,0,0.55)", borderW, borderW, borderW, borderW),
			},
		})
	}
	return elements
}

func buildJSON2VideoMovie(spec CanvasComposeSpec, media cloudComposeMedia, outW, outH int) (map[string]any, error) {
	scenes := make([]map[string]any, 0, len(spec.Clips))
	totalDuration := 0.0
	for i := range spec.Clips {
		clip := &spec.Clips[i]
		duration := cloudClipDuration(media, i)
		totalDuration += duration
		scene := map[string]any{
			"duration":         duration,
			"background-color": "#000000",
		}
		elements := make([]map[string]any, 0, 6)
		visual := map[string]any{
			"src":      media.clipURLs[i],
			"duration": duration,
			"resize":   "cover",
			"position": "center-center",
		}
		if spec.Transition == "fade" && duration >= 0.6 && len(spec.Clips) > 1 {
			fade := math.Min(0.22, duration/4)
			if i > 0 {
				visual["fade-in"] = fade
			}
			if i < len(spec.Clips)-1 {
				visual["fade-out"] = fade
			}
		}
		kind := cloudClipKind(*clip)
		motion := strings.ToLower(strings.TrimSpace(clip.Motion))
		if kind == "image" {
			visual["type"] = "image"
			switch motion {
			case "zoom_in":
				visual["zoom"] = 1
			case "zoom_out":
				visual["zoom"] = -1
			case "pan_left":
				visual["zoom"] = 1
				visual["pan"] = "left"
				visual["pan-distance"] = 0.12
			case "pan_right":
				visual["zoom"] = 1
				visual["pan"] = "right"
				visual["pan-distance"] = 0.12
			}
		} else {
			visual["type"] = "video"
			if trimStart := cloudClipStart(media, i); trimStart > 0 {
				visual["seek"] = trimStart
			}
			hasVoice := cloudVoiceURL(media, i) != ""
			if clip.MuteOriginal {
				visual["muted"] = true
			} else if hasVoice {
				visual["volume"] = 0.28
			} else {
				visual["volume"] = 1.0
			}
		}
		elements = append(elements, visual)
		if voiceURL := cloudVoiceURL(media, i); voiceURL != "" {
			delay := max(0.0, clip.VoiceDelaySec)
			delay = min(delay, max(0.0, duration-0.05))
			offset := max(0.0, clip.VoiceOffsetSec)
			voiceDuration := cloudVoiceDuration(media, i)
			remaining := duration - delay
			if voiceDuration > 0 {
				if offset >= voiceDuration-0.05 {
					remaining = 0
				} else {
					remaining = min(remaining, voiceDuration-offset)
				}
			}
			if remaining >= 0.1 {
				voiceElement := map[string]any{
					"type":     "audio",
					"src":      voiceURL,
					"start":    delay,
					"duration": remaining,
					"volume":   1.0,
				}
				if offset > 0 {
					voiceElement["seek"] = offset
				}
				elements = append(elements, voiceElement)
			}
		}
		elements = append(elements, json2VideoSubtitleElements(*clip, duration, cloudVoiceDuration(media, i), outW, outH)...)
		scene["elements"] = elements
		scenes = append(scenes, scene)
	}
	movie := map[string]any{
		"resolution": "custom",
		"width":      outW,
		"height":     outH,
		"quality":    "high",
		"fps":        30,
		"scenes":     scenes,
	}
	if media.bgmURL != "" {
		volume := 0.18
		if spec.BGMVolume != nil {
			volume = *spec.BGMVolume
		}
		fadeOut := math.Min(0.6, math.Max(0.05, totalDuration/4))
		movie["elements"] = []map[string]any{{
			"type":     "audio",
			"src":      media.bgmURL,
			"start":    0,
			"loop":     -1,
			"duration": -2,
			"volume":   volume,
			"fade-in":  0.4,
			"fade-out": fadeOut,
		}}
	}
	return movie, nil
}

func shotstackSubtitleClips(clip CanvasComposeClip, cursor, clipDuration, voiceDuration float64, outW, outH int) []map[string]any {
	cues := cloudSubtitleCues(clip, clipDuration, voiceDuration)
	if len(cues) == 0 {
		return nil
	}
	portrait := outH > outW
	shortEdge := min(outW, outH)
	fontSize := max(30, int(math.Round(float64(shortEdge)*0.048)))
	borderW := max(3, int(math.Round(float64(shortEdge)*0.0055)))
	offsetY := cloudComposeSubtitleMargin
	if portrait {
		offsetY = cloudComposePortraitMargin
	}
	clips := make([]map[string]any, 0, len(cues))
	for _, cue := range cues {
		lines := wrapComposeSubtitleLines(cue.text, portrait)
		if len(lines) == 0 {
			continue
		}
		height := int(math.Round(float64(len(lines))*float64(fontSize)*1.32 + float64(fontSize)*0.6))
		clips = append(clips, map[string]any{
			"asset": map[string]any{
				"type": "rich-text",
				"text": strings.Join(lines, "\n"),
				"font": map[string]any{
					"family": cloudShotstackFontFamily,
					"size":   fontSize,
					"color":  "#ffffff",
				},
				"style": map[string]any{"lineHeight": 1.32},
				"stroke": map[string]any{
					"width":   borderW,
					"color":   "#000000",
					"opacity": 0.95,
				},
				"shadow": map[string]any{
					"offsetX": 0,
					"offsetY": 3,
					"blur":    6,
					"color":   "#000000",
					"opacity": 0.55,
				},
				"align":  map[string]any{"horizontal": "center", "vertical": "bottom"},
				"width":  int(float64(outW) * 0.86),
				"height": height,
			},
			"start":    cursor + cue.startSec,
			"length":   cue.endSec - cue.startSec,
			"position": "bottom",
			"offset":   map[string]any{"y": offsetY},
		})
	}
	return clips
}

func buildShotstackEdit(spec CanvasComposeSpec, media cloudComposeMedia, outW, outH int) (map[string]any, error) {
	visualClips := make([]map[string]any, 0, len(spec.Clips))
	audioClips := make([]map[string]any, 0, len(spec.Clips))
	subtitleClips := make([]map[string]any, 0, 6)
	cursor := 0.0
	for i := range spec.Clips {
		clip := &spec.Clips[i]
		duration := cloudClipDuration(media, i)
		kind := cloudClipKind(*clip)
		asset := map[string]any{
			"type": "image",
			"src":  media.clipURLs[i],
		}
		motion := ""
		if kind == "image" {
			switch strings.ToLower(strings.TrimSpace(clip.Motion)) {
			case "zoom_in":
				motion = "zoomIn"
			case "zoom_out":
				motion = "zoomOut"
			case "pan_left":
				motion = "slideLeft"
			case "pan_right":
				motion = "slideRight"
			}
		} else {
			asset["type"] = "video"
			if trimStart := cloudClipStart(media, i); trimStart > 0 {
				asset["trim"] = trimStart
			}
			hasVoice := cloudVoiceURL(media, i) != ""
			volume := 1.0
			if clip.MuteOriginal {
				volume = 0
			} else if hasVoice {
				volume = 0.28
			}
			asset["volume"] = volume
		}
		visual := map[string]any{
			"asset":    asset,
			"start":    cursor,
			"length":   duration,
			"fit":      "crop",
			"position": "center",
		}
		if motion != "" {
			visual["effect"] = motion
		}
		if spec.Transition == "fade" && duration >= 1.5 && len(spec.Clips) > 1 {
			transition := map[string]any{}
			if i > 0 {
				transition["in"] = "fadeFast"
			}
			if i < len(spec.Clips)-1 {
				transition["out"] = "fadeFast"
			}
			if len(transition) > 0 {
				visual["transition"] = transition
			}
		}
		visualClips = append(visualClips, visual)
		if voiceURL := cloudVoiceURL(media, i); voiceURL != "" {
			delay := max(0.0, clip.VoiceDelaySec)
			delay = min(delay, max(0.0, duration-0.05))
			offset := max(0.0, clip.VoiceOffsetSec)
			length := duration - delay
			voiceDuration := cloudVoiceDuration(media, i)
			if voiceDuration > 0 {
				if offset >= voiceDuration-0.05 {
					length = 0
				} else {
					length = min(length, voiceDuration-offset)
				}
			}
			if length >= 0.1 {
				voiceAsset := map[string]any{
					"type":   "audio",
					"src":    voiceURL,
					"volume": 1.0,
				}
				if offset > 0 {
					voiceAsset["trim"] = offset
				}
				audioClips = append(audioClips, map[string]any{
					"asset":  voiceAsset,
					"start":  cursor + delay,
					"length": length,
				})
			}
		}
		subtitleClips = append(subtitleClips, shotstackSubtitleClips(*clip, cursor, duration, cloudVoiceDuration(media, i), outW, outH)...)
		cursor += duration
	}
	tracks := make([]map[string]any, 0, 4)
	if len(subtitleClips) > 0 {
		tracks = append(tracks, map[string]any{"clips": subtitleClips})
	}
	if len(audioClips) > 0 {
		tracks = append(tracks, map[string]any{"clips": audioClips})
	}
	if media.bgmURL != "" {
		volume := 0.18
		if spec.BGMVolume != nil {
			volume = *spec.BGMVolume
		}
		bgmClips := make([]map[string]any, 0, 4)
		bgmDuration := media.bgmDuration
		if bgmDuration > 0.5 && cursor > bgmDuration+0.05 {
			for pos, index := 0.0, 0; pos < cursor-0.01 && index < 60; index++ {
				length := math.Min(bgmDuration, cursor-pos)
				asset := map[string]any{
					"type":   "audio",
					"src":    media.bgmURL,
					"volume": volume,
				}
				switch {
				case index == 0 && pos+length >= cursor-0.01:
					asset["effect"] = "fadeInFadeOut"
				case index == 0:
					asset["effect"] = "fadeIn"
				case pos+length >= cursor-0.01:
					asset["effect"] = "fadeOut"
				}
				bgmClips = append(bgmClips, map[string]any{
					"asset":  asset,
					"start":  pos,
					"length": length,
				})
				pos += length
			}
		}
		if len(bgmClips) == 0 {
			bgmClips = append(bgmClips, map[string]any{
				"asset": map[string]any{
					"type":   "audio",
					"src":    media.bgmURL,
					"volume": volume,
					"effect": "fadeInFadeOut",
				},
				"start":  0,
				"length": cursor,
			})
		}
		tracks = append(tracks, map[string]any{"clips": bgmClips})
	}
	tracks = append(tracks, map[string]any{"clips": visualClips})
	timeline := map[string]any{"tracks": tracks, "background": "#000000"}
	if len(subtitleClips) > 0 {
		timeline["fonts"] = []map[string]any{{"src": cloudShotstackFontSource}}
	}
	output := map[string]any{
		"format": "mp4",
		"size":   map[string]any{"width": outW, "height": outH},
		"fps":    30,
	}
	return map[string]any{"timeline": timeline, "output": output}, nil
}

func cloudErrorText(value any) string {
	switch item := value.(type) {
	case string:
		return strings.TrimSpace(item)
	case map[string]any:
		return firstNonEmptyString(item["message"], item["msg"], item["detail"], item["error"], item["code"])
	case []any:
		parts := make([]string, 0, len(item))
		for _, entry := range item {
			if text := cloudErrorText(entry); text != "" {
				parts = append(parts, text)
			}
		}
		return strings.Join(parts, "；")
	default:
		return ""
	}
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
	successFalse := false
	message := ""
	errorText := ""
	var walk func(map[string]any, int)
	walk = func(node map[string]any, depth int) {
		if node == nil || depth > 8 {
			return
		}
		if success, ok := node["success"].(bool); ok && !success {
			successFalse = true
			nodeMessage := firstNonEmptyString(node["message"], node["msg"])
			nodeError := cloudErrorText(node["errors"])
			if nodeError == "" {
				nodeError = cloudErrorText(node["error"])
			}
			switch {
			case nodeMessage != "" && nodeError != "" && nodeError != nodeMessage:
				errorText = nodeMessage + "：" + nodeError
			case nodeMessage != "":
				errorText = nodeMessage
			case nodeError != "":
				errorText = nodeError
			}
		} else {
			if text := cloudErrorText(node["error"]); text != "" {
				errorText = text
			}
			if text := cloudErrorText(node["errors"]); text != "" {
				errorText = text
			}
		}
		if text := firstNonEmptyString(node["message"], node["msg"]); text != "" {
			message = text
		}
		if status := strings.ToLower(firstNonEmptyString(node["status"], node["state"])); status != "" {
			state.Status = status
		}
		for _, key := range []string{"project", "renderId", "render_id", "jobId", "job_id", "id"} {
			text := strings.TrimSpace(stringValue(node[key]))
			if text == "" || (key == "id" && len(text) < 4) {
				continue
			}
			state.ID = text
			break
		}
		for _, key := range []string{"url", "videoUrl", "video_url", "output_url", "outputUrl", "download_url", "downloadUrl"} {
			text := strings.TrimSpace(stringValue(node[key]))
			if strings.HasPrefix(strings.ToLower(text), "http") {
				state.URL = text
				break
			}
		}
		for _, key := range []string{"duration", "duration_sec", "durationSec", "duration_ms", "durationMs"} {
			if number, ok := floatValue(node[key]); ok && number > 0 {
				if key == "duration_ms" || key == "durationMs" {
					number /= 1000
				}
				state.DurationSec = number
				break
			}
			if text, ok := node[key].(string); ok {
				var parsed float64
				if _, scanErr := fmt.Sscanf(strings.TrimSpace(text), "%f", &parsed); scanErr == nil && parsed > 0 {
					state.DurationSec = parsed
				}
			}
		}
		for _, key := range []string{"response", "result", "data"} {
			if nested, ok := node[key].(map[string]any); ok {
				walk(nested, depth+1)
			}
		}
	}
	walk(root, 0)
	if successFalse {
		if state.Status == "" {
			state.Status = "failed"
		}
		if errorText == "" {
			errorText = message
		}
	}
	if cloudRenderFailed(state.Status) && errorText == "" {
		errorText = message
	}
	if state.Status == "" && state.URL != "" {
		state.Status = "done"
	}
	state.Error = errorText
	return state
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
	case "done", "completed", "complete", "finished", "ready", "succeeded", "success":
		return true
	default:
		return false
	}
}

func cloudRenderFailed(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "failed", "failure", "error", "errored", "cancelled", "canceled", "rejected", "expired", "stopped", "aborted":
		return true
	default:
		return false
	}
}

func downloadCloudComposeVideo(ctx context.Context, sourceURL string) (string, int64, error) {
	parsed, err := url.Parse(strings.TrimSpace(sourceURL))
	if err != nil || !strings.EqualFold(parsed.Scheme, "https") || parsed.User != nil || parsed.Hostname() == "" {
		return "", 0, safeMessageError{message: "云端合片返回的视频地址无效"}
	}
	client := newUserMCPHTTPClient(nil)
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 4 {
			return errors.New("too many redirects")
		}
		if req.URL == nil || !strings.EqualFold(req.URL.Scheme, "https") || req.URL.User != nil || req.URL.Hostname() == "" {
			return errors.New("unsafe redirect")
		}
		return nil
	}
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
		return "", 0, safeMessageError{message: fmt.Sprintf("下载云端成片失败（HTTP %d）", response.StatusCode)}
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
	statusTool := cloudComposeStatusTool(provider)
	if !mcpToolAvailable(server, "render_video") {
		return CanvasComposeResult{}, safeMessageError{message: "该 MCP 服务的 render_video 工具未启用，请到扩展中心开启该工具"}
	}
	if statusTool == "" || !mcpToolAvailable(server, statusTool) {
		return CanvasComposeResult{}, safeMessageError{message: fmt.Sprintf("该 MCP 服务的 %s 状态查询工具未启用，请到扩展中心开启该工具", statusTool)}
	}
	renderCtx, cancel := context.WithTimeout(ctx, cloudComposeTimeout)
	defer cancel()
	media, err := resolveCloudComposeMedia(renderCtx, user, spec)
	if err != nil {
		return CanvasComposeResult{}, err
	}
	var submitArguments map[string]any
	if provider == "json2video" {
		movie, buildErr := buildJSON2VideoMovie(spec, media, outW, outH)
		if buildErr != nil {
			return CanvasComposeResult{}, buildErr
		}
		movieJSON, marshalErr := json.Marshal(movie)
		if marshalErr != nil {
			return CanvasComposeResult{}, marshalErr
		}
		submitArguments = map[string]any{"movie": string(movieJSON), "wait": false, "client_request_id": taskID}
	} else {
		edit, buildErr := buildShotstackEdit(spec, media, outW, outH)
		if buildErr != nil {
			return CanvasComposeResult{}, buildErr
		}
		submitArguments = edit
	}
	session, err := openUserMCPSession(renderCtx, server)
	if err != nil {
		return CanvasComposeResult{}, err
	}
	defer func() {
		if session != nil {
			session.Close()
		}
	}()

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
	if cloudRenderFailed(state.Status) {
		return CanvasComposeResult{}, safeMessageError{message: truncateMCPText(firstNonEmptyString(state.Error, "云端剪辑服务拒绝了渲染请求"), 240)}
	}
	if videoURL == "" && state.Error != "" && renderID == "" {
		return CanvasComposeResult{}, safeMessageError{message: truncateMCPText(state.Error, 240)}
	}
	if videoURL == "" && renderID == "" {
		return CanvasComposeResult{}, safeMessageError{message: truncateMCPText(firstNonEmptyString(state.Error, "云端剪辑服务未返回任何 ID 或成片地址"), 240)}
	}
	transientFailures := 0
	for videoURL == "" {
		if cloudRenderFailed(state.Status) {
			return CanvasComposeResult{}, safeMessageError{message: truncateMCPText(firstNonEmptyString(state.Error, "云端渲染失败"), 240)}
		}
		if cloudRenderFinished(state.Status) && state.URL == "" {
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
		var pollErrorText string
		if pollErr == nil && pollResult != nil && pollResult.IsError {
			pollErrorText = firstPricingNonEmpty(mcpCallResultText(pollResult), "云端渲染状态查询失败")
			pollErr = errors.New(pollErrorText)
		}
		if pollErr != nil {
			if renderCtx.Err() != nil {
				return CanvasComposeResult{}, mcpDiscoveryError(renderCtx, pollErr, "云端渲染状态查询")
			}
			transientFailures++
			if transientFailures >= cloudRenderMaxTransientFails {
				if pollErrorText != "" {
					return CanvasComposeResult{}, safeMessageError{message: truncateMCPText(pollErrorText, 240)}
				}
				return CanvasComposeResult{}, mcpDiscoveryError(renderCtx, pollErr, "云端渲染状态查询")
			}
			_ = session.Close()
			session = nil
			if reopened, openErr := openUserMCPSession(renderCtx, server); openErr == nil {
				session = reopened
			} else {
				return CanvasComposeResult{}, openErr
			}
			continue
		}
		transientFailures = 0
		pollText := mcpCallResultText(pollResult)
		next := parseCloudRenderState(pollText)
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
			state.URL = next.URL
		}
		if cloudRenderFailed(state.Status) {
			return CanvasComposeResult{}, safeMessageError{message: truncateMCPText(firstNonEmptyString(state.Error, "云端渲染失败"), 240)}
		}
		if state.URL != "" && (cloudRenderFinished(state.Status) || state.Status == "") {
			videoURL = state.URL
		} else if cloudRenderFinished(state.Status) && state.URL == "" {
			return CanvasComposeResult{}, safeMessageError{message: "云端渲染已完成但未返回成片地址"}
		}
	}
	downloadCtx, cancelDownload := context.WithTimeout(context.Background(), cloudComposeDownloadTimeout)
	defer cancelDownload()
	path, size, err := downloadCloudComposeVideo(downloadCtx, videoURL)
	if err != nil {
		return CanvasComposeResult{}, err
	}
	defer os.Remove(path)
	probeCtx, cancelProbe := context.WithTimeout(context.Background(), 30*time.Second)
	info, probeErr := probeFFmpegMedia(probeCtx, path)
	cancelProbe()
	if probeErr != nil || info.duration <= 0 {
		return CanvasComposeResult{}, safeMessageError{message: "云端成片文件校验失败，请检查素材格式后重试"}
	}
	if state.DurationSec <= 0 {
		state.DurationSec = info.duration
	}
	archiveCtx, cancelArchive := context.WithTimeout(context.Background(), cloudComposeArchiveTimeout)
	defer cancelArchive()
	file, err := os.Open(path)
	if err != nil {
		return CanvasComposeResult{}, safeMessageError{message: "无法读取云端成片文件"}
	}
	defer file.Close()
	archived, err := ArchiveGeneratedFile(archiveCtx, user, taskID, "video", 0, "video/mp4", size, file)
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
