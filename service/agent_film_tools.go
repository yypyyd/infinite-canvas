package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/disintegration/imaging"
	"github.com/yypyyd/infinite-canvas/model"
	_ "golang.org/x/image/webp"
)

const (
	agentFilmToolTimeout    = 10 * time.Minute
	agentComposeMaxClips    = 24
	agentSplitGridMaxSide   = 6
	agentComposeMaxTotalSec = 180.0
)

var agentAudioStreamPattern = regexp.MustCompile(`Stream #\d+:\d+.*Audio:`)

type AgentToolAudio struct {
	NodeID     string `json:"nodeId"`
	StorageKey string `json:"storageKey"`
	DurationMS int    `json:"durationMs,omitempty"`
}

type imageSplitGridArguments struct {
	NodeID     string  `json:"nodeId"`
	Rows       int     `json:"rows"`
	Columns    int     `json:"columns"`
	InsetRatio float64 `json:"insetRatio,omitempty"`
}

type videoExtractFrameArguments struct {
	NodeID   string   `json:"nodeId"`
	Position string   `json:"position,omitempty"`
	Seconds  *float64 `json:"seconds,omitempty"`
}

type audioGenerateArguments struct {
	Text          string   `json:"text"`
	Model         string   `json:"model,omitempty"`
	Voice         string   `json:"voice,omitempty"`
	Speed         string   `json:"speed,omitempty"`
	Format        string   `json:"format,omitempty"`
	Instructions  string   `json:"instructions,omitempty"`
	SourceNodeIDs []string `json:"sourceNodeIds,omitempty"`
}

type CanvasComposeSubtitle struct {
	Text     string  `json:"text"`
	StartSec float64 `json:"startSec"`
	EndSec   float64 `json:"endSec"`
}

type CanvasComposeClip struct {
	NodeID           string                  `json:"nodeId"`
	StorageKey       string                  `json:"storageKey,omitempty"`
	Kind             string                  `json:"kind,omitempty"`
	TrimStartSec     *float64                `json:"trimStartSec,omitempty"`
	TrimEndSec       *float64                `json:"trimEndSec,omitempty"`
	DurationSec      *float64                `json:"durationSec,omitempty"`
	Motion           string                  `json:"motion,omitempty"`
	MuteOriginal     bool                    `json:"muteOriginal,omitempty"`
	VoiceNodeID      string                  `json:"voiceNodeId,omitempty"`
	VoiceStorageKey  string                  `json:"voiceStorageKey,omitempty"`
	Subtitle         string                  `json:"subtitle,omitempty"`
	SubtitleStartSec *float64                `json:"subtitleStartSec,omitempty"`
	SubtitleEndSec   *float64                `json:"subtitleEndSec,omitempty"`
	Subtitles        []CanvasComposeSubtitle `json:"subtitles,omitempty"`
}

type CanvasComposeSpec struct {
	Title         string              `json:"title,omitempty"`
	ReplaceNodeID string              `json:"replaceNodeId,omitempty"`
	Clips         []CanvasComposeClip `json:"clips"`
	AspectRatio   string              `json:"aspectRatio,omitempty"`
	Resolution    string              `json:"resolution,omitempty"`
	BGMNodeID     string              `json:"bgmNodeId,omitempty"`
	BGMStorageKey string              `json:"bgmStorageKey,omitempty"`
	BGMVolume     *float64            `json:"bgmVolume,omitempty"`
	Transition    string              `json:"transition,omitempty"`
}

type CanvasComposeResult struct {
	StorageKey string            `json:"storageKey"`
	DurationMS int               `json:"durationMs"`
	Width      int               `json:"width"`
	Height     int               `json:"height"`
	Spec       CanvasComposeSpec `json:"spec"`
}

func agentTaskStorageID(callID string) string {
	sum := sha256.Sum256([]byte(callID))
	return "film-" + hex.EncodeToString(sum[:10])
}

func NewFilmTaskID() string {
	return newID("film")
}

func resolveAgentFilmToolPresentation(run model.AgentRun, steps []model.AgentStep, name, callID string, arguments any) (agentMediaPresentation, bool) {
	switch input := arguments.(type) {
	case imageSplitGridArguments:
		rows, cols := max(1, min(input.Rows, agentSplitGridMaxSide)), max(1, min(input.Columns, agentSplitGridMaxSide))
		return agentMediaPresentation{
			Type:          "image",
			NodeIDs:       agentGeneratedNodeIDs("image", callID, rows*cols),
			Prompt:        fmt.Sprintf("分镜切分（%d×%d）", rows, cols),
			SourceNodeIDs: []string{input.NodeID},
			Model:         "grid-split",
		}, true
	case videoExtractFrameArguments:
		return agentMediaPresentation{
			Type:          "image",
			NodeIDs:       agentGeneratedNodeIDs("image", callID, 1),
			Prompt:        "视频抽帧参考",
			SourceNodeIDs: []string{input.NodeID},
			Model:         "frame-extract",
		}, true
	case audioGenerateArguments:
		return agentMediaPresentation{
			Type:          "audio",
			NodeIDs:       agentGeneratedNodeIDs("audio", callID, 1),
			Prompt:        truncateAgentRunes(strings.TrimSpace(input.Text), 300),
			SourceNodeIDs: input.SourceNodeIDs,
			Model:         strings.TrimSpace(input.Model),
		}, true
	case CanvasComposeSpec:
		sources := make([]string, 0, len(input.Clips)+1)
		for _, clip := range input.Clips {
			if clip.NodeID != "" && !slices.Contains(sources, clip.NodeID) {
				sources = append(sources, clip.NodeID)
			}
			if clip.VoiceNodeID != "" && !slices.Contains(sources, clip.VoiceNodeID) {
				sources = append(sources, clip.VoiceNodeID)
			}
		}
		if input.BGMNodeID != "" && !slices.Contains(sources, input.BGMNodeID) {
			sources = append(sources, input.BGMNodeID)
		}
		title := strings.TrimSpace(input.Title)
		if title == "" {
			title = "合成成片"
		}
		return agentMediaPresentation{
			Type:          "video",
			NodeIDs:       []string{agentVideoComposeTargetNodeID(steps, callID, input)},
			Prompt:        title,
			SourceNodeIDs: sources,
			Model:         "ffmpeg-compose",
			Size:          firstPricingNonEmpty(strings.TrimSpace(input.AspectRatio), "9:16"),
			Resolution:    firstPricingNonEmpty(strings.TrimSpace(input.Resolution), "720p"),
			ComposeSpec:   &input,
		}, true
	}
	return agentMediaPresentation{}, false
}

// agentVideoComposeTargetNodeID 决定合片落地节点：显式 replaceNodeId 优先；同轮再次合片（如验收后裁切微调）自动原地更新上一次成片节点，避免画布堆积重复成片和交叉连线。
func agentVideoComposeTargetNodeID(steps []model.AgentStep, callID string, input CanvasComposeSpec) string {
	if id := strings.TrimSpace(input.ReplaceNodeID); id != "" {
		return id
	}
	for i := len(steps) - 1; i >= 0; i-- {
		step := steps[i]
		if step.ToolCallID == callID || step.ToolName != "video.compose" || step.Status != model.AgentStepStatusCompleted {
			continue
		}
		var result SubmitAgentToolResultRequest
		if json.Unmarshal([]byte(step.Output), &result) != nil || result.Status != "success" || result.Video == nil {
			continue
		}
		targetID := strings.TrimSpace(result.Video.NodeID)
		if targetID == "" {
			continue
		}
		usedAsClip := false
		for _, clip := range input.Clips {
			if strings.TrimSpace(clip.NodeID) == targetID {
				usedAsClip = true
				break
			}
		}
		if !usedAsClip {
			return targetID
		}
	}
	return agentGeneratedNodeIDs("video", callID, 1)[0]
}

// executeAgentSplitGrid 将画布上的分镜宫格图服务端切分为独立图片节点并归档。
func executeAgentSplitGrid(ctx context.Context, user model.AuthUser, run model.AgentRun, steps []model.AgentStep, callID string, input imageSplitGridArguments) ([]AgentToolImage, error) {
	_, nodes, err := agentRunCanvas(run, steps)
	if err != nil {
		return nil, err
	}
	source := nodes[input.NodeID]
	if source.Type != "image" || source.StorageKey == "" {
		return nil, safeMessageError{message: "未找到可切分的图片节点，图片需要先保存到账号工作区"}
	}
	data, _, err := readOrganizationFile(ctx, run.OrganizationID, source.StorageKey, "", agentReferenceImageBytes)
	if err != nil {
		return nil, safeMessageError{message: "源图片读取失败，无法切分"}
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, safeMessageError{message: "源图片解码失败，无法切分"}
	}
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w < input.Columns*16 || h < input.Rows*16 {
		return nil, safeMessageError{message: "源图片尺寸过小，无法按指定行列切分"}
	}
	inset := input.InsetRatio
	if inset <= 0 {
		inset = 0.015
	}
	if inset > 0.12 {
		inset = 0.12
	}
	nodeIDs := agentGeneratedNodeIDs("image", callID, input.Rows*input.Columns)
	taskID := agentTaskStorageID(callID)
	results := make([]AgentToolImage, 0, len(nodeIDs))
	index := 0
	for r := 0; r < input.Rows; r++ {
		y0 := bounds.Min.Y + int(math.Round(float64(h*r)/float64(input.Rows)))
		y1 := bounds.Min.Y + int(math.Round(float64(h*(r+1))/float64(input.Rows)))
		dy := int(math.Round(float64(y1-y0) * inset))
		if y1-y0 > dy*2+8 {
			y0 += dy
			y1 -= dy
		}
		for c := 0; c < input.Columns; c++ {
			x0 := bounds.Min.X + int(math.Round(float64(w*c)/float64(input.Columns)))
			x1 := bounds.Min.X + int(math.Round(float64(w*(c+1))/float64(input.Columns)))
			dx := int(math.Round(float64(x1-x0) * inset))
			if x1-x0 > dx*2+8 {
				x0 += dx
				x1 -= dx
			}
			tile := imaging.Crop(img, image.Rect(x0, y0, x1, y1))
			var buf bytes.Buffer
			if err := png.Encode(&buf, tile); err != nil {
				return nil, fmt.Errorf("encode split tile %d: %w", index, err)
			}
			file, err := ArchiveGeneratedFile(ctx, user, taskID, "image", index, "image/png", int64(buf.Len()), bytes.NewReader(buf.Bytes()))
			if err != nil {
				return nil, err
			}
			results = append(results, AgentToolImage{NodeID: nodeIDs[index], StorageKey: file.StorageKey})
			index++
		}
	}
	return results, nil
}

// ExtractCanvasVideoFrame 抽离公共抽帧逻辑，供 Agent 工具与画布「抽尾帧续拍」按钮复用。
func ExtractCanvasVideoFrame(ctx context.Context, user model.AuthUser, taskID, storageKey, position string, seconds *float64) (*AgentToolImage, error) {
	source, duration, _, err := agentVideoSourceAndDuration(ctx, user.OrganizationID, storageKey)
	if err != nil {
		return nil, safeMessageError{message: "视频读取失败，无法抽取关键帧"}
	}
	targetSec := max(0.0, duration-0.08)
	switch strings.ToLower(strings.TrimSpace(position)) {
	case "first":
		targetSec = min(0.05, max(0.0, duration-0.05))
	case "seconds":
		if seconds != nil {
			targetSec = min(max(0.0, *seconds), max(0.0, duration-0.05))
		}
	default:
		if seconds != nil {
			targetSec = min(max(0.0, *seconds), max(0.0, duration-0.05))
		}
	}
	frameCtx, cancel := context.WithTimeout(ctx, agentInspectionFrameTimeout)
	defer cancel()
	raw, err := exec.CommandContext(frameCtx, ffmpegBinary(),
		"-hide_banner", "-loglevel", "error",
		"-ss", strconv.FormatFloat(targetSec, 'f', 3, 64),
		"-i", source,
		"-an", "-frames:v", "1", "-f", "image2pipe", "-c:v", "mjpeg", "-q:v", "2", "pipe:1",
	).Output()
	if err != nil || len(raw) == 0 {
		fallbackSec := max(0.0, targetSec-0.3)
		retryCtx, retryCancel := context.WithTimeout(ctx, agentInspectionFrameTimeout)
		defer retryCancel()
		raw, err = exec.CommandContext(retryCtx, ffmpegBinary(),
			"-hide_banner", "-loglevel", "error",
			"-ss", strconv.FormatFloat(fallbackSec, 'f', 3, 64),
			"-i", source,
			"-an", "-frames:v", "1", "-f", "image2pipe", "-c:v", "mjpeg", "-q:v", "2", "pipe:1",
		).Output()
		if err != nil || len(raw) == 0 {
			return nil, safeMessageError{message: "视频抽帧失败，请检查视频文件是否有效"}
		}
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, safeMessageError{message: "抽取的视频帧图像无效"}
	}
	file, err := ArchiveGeneratedFile(ctx, user, taskID, "image", 0, "image/jpeg", int64(len(raw)), bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	_ = cfg
	return &AgentToolImage{StorageKey: file.StorageKey}, nil
}

// executeAgentExtractFrame 从画布视频节点抽取指定帧（默认尾帧）作为下一镜参考图并归档。
func executeAgentExtractFrame(ctx context.Context, user model.AuthUser, run model.AgentRun, steps []model.AgentStep, callID string, input videoExtractFrameArguments) ([]AgentToolImage, error) {
	_, nodes, err := agentRunCanvas(run, steps)
	if err != nil {
		return nil, err
	}
	node := nodes[input.NodeID]
	if node.Type != "video" || node.StorageKey == "" {
		return nil, safeMessageError{message: "未找到可抽帧的视频节点，视频需要先保存到账号工作区"}
	}
	img, err := ExtractCanvasVideoFrame(ctx, user, agentTaskStorageID(callID), node.StorageKey, input.Position, input.Seconds)
	if err != nil {
		return nil, err
	}
	img.NodeID = agentGeneratedNodeIDs("image", callID, 1)[0]
	return []AgentToolImage{*img}, nil
}

// executeAgentAudioGenerate 走同源 /audio/speech 渠道生成口播配音并归档为画布音频节点。
func executeAgentAudioGenerate(ctx context.Context, user model.AuthUser, run model.AgentRun, steps []model.AgentStep, callID string, input audioGenerateArguments) (*AgentToolAudio, error) {
	canvas, _, err := agentRunCanvas(run, steps)
	if err != nil {
		return nil, err
	}
	settings, err := PublicSettings()
	if err != nil {
		return nil, err
	}
	modelName := firstPricingNonEmpty(strings.TrimSpace(input.Model), strings.TrimSpace(canvas.Defaults["audioModel"]))
	if modelName == "" {
		for _, item := range settings.ModelChannel.Models {
			if item.Enabled && item.Modality == "audio" {
				modelName = item.ID
				break
			}
		}
	}
	if modelName == "" {
		modelName = FirstEnabledUserProviderModel(user.ID, "audio")
	}
	if modelName == "" {
		return nil, safeMessageError{message: "当前未配置可用的音频/配音模型，请在「模型配置」中接入自有音频模型或联系管理员启用"}
	}
	voice := firstPricingNonEmpty(strings.TrimSpace(input.Voice), strings.TrimSpace(canvas.Defaults["audioVoice"]), "alloy")
	format := strings.ToLower(firstPricingNonEmpty(strings.TrimSpace(input.Format), strings.TrimSpace(canvas.Defaults["audioFormat"]), "mp3"))
	if format != "mp3" && format != "wav" && format != "opus" && format != "aac" && format != "flac" {
		format = "mp3"
	}
	speedVal := 1.0
	if rawSpeed := firstPricingNonEmpty(strings.TrimSpace(input.Speed), strings.TrimSpace(canvas.Defaults["audioSpeed"])); rawSpeed != "" {
		if parsed, parseErr := strconv.ParseFloat(rawSpeed, 64); parseErr == nil && parsed >= 0.25 && parsed <= 4.0 {
			speedVal = parsed
		}
	}
	payload := map[string]any{
		"model":           modelName,
		"input":           strings.TrimSpace(input.Text),
		"voice":           voice,
		"response_format": format,
		"speed":           speedVal,
	}
	if instructions := firstPricingNonEmpty(strings.TrimSpace(input.Instructions), strings.TrimSpace(canvas.Defaults["audioInstructions"])); instructions != "" {
		payload["instructions"] = instructions
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	requestID := "agent:" + run.ID + ":" + callID
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case resp := <-requestAgentAI(ctx, user, "/audio/speech", "application/json", requestID, body):
		if len(resp) == 0 {
			return nil, safeMessageError{message: "音频生成无响应，请重试"}
		}
		if errMsg := agentAudioErrorMessage(resp); errMsg != "" {
			return nil, safeMessageError{message: errMsg}
		}
		mimeType := audioMimeTypeForFormat(format)
		file, err := ArchiveGeneratedFile(ctx, user, agentTaskStorageID(callID), "audio", 0, mimeType, int64(len(resp)), bytes.NewReader(resp))
		if err != nil {
			return nil, err
		}
		durationMS := 0
		if src, srcErr := agentMediaReadableSource(run.OrganizationID, file.StorageKey); srcErr == nil {
			if info, probeErr := probeFFmpegMedia(ctx, src); probeErr == nil && info.duration > 0 {
				durationMS = int(math.Round(info.duration * 1000))
			}
		}
		nodeID := agentGeneratedNodeIDs("audio", callID, 1)[0]
		return &AgentToolAudio{NodeID: nodeID, StorageKey: file.StorageKey, DurationMS: durationMS}, nil
	}
}

func agentAudioErrorMessage(body []byte) string {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return ""
	}
	var payload struct {
		Code  *int   `json:"code"`
		Msg   string `json:"msg"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(trimmed, &payload) != nil {
		return ""
	}
	if payload.Code != nil && *payload.Code != 0 {
		return firstPricingNonEmpty(payload.Msg, "音频生成失败")
	}
	if payload.Error != nil && strings.TrimSpace(payload.Error.Message) != "" {
		return strings.TrimSpace(payload.Error.Message)
	}
	return ""
}

func audioMimeTypeForFormat(format string) string {
	switch format {
	case "wav":
		return "audio/wav"
	case "opus":
		return "audio/opus"
	case "aac":
		return "audio/aac"
	case "flac":
		return "audio/flac"
	default:
		return "audio/mpeg"
	}
}

// executeAgentVideoCompose 是 Agent 的 video.compose 后台执行入口：解析画布节点后调用统一合片引擎。
func executeAgentVideoCompose(ctx context.Context, user model.AuthUser, run model.AgentRun, steps []model.AgentStep, callID string, input CanvasComposeSpec) (*AgentToolVideo, error) {
	_, nodes, err := agentRunCanvas(run, steps)
	if err != nil {
		return nil, err
	}
	resolved := input
	resolved.Clips = make([]CanvasComposeClip, len(input.Clips))
	for i, clip := range input.Clips {
		node := nodes[clip.NodeID]
		if (node.Type != "video" && node.Type != "image") || node.StorageKey == "" {
			return nil, safeMessageError{message: fmt.Sprintf("第 %d 个片段素材不可用，素材需要先保存到账号工作区", i+1)}
		}
		clip.Kind = node.Type
		clip.StorageKey = node.StorageKey
		if clip.VoiceNodeID != "" {
			voiceNode := nodes[clip.VoiceNodeID]
			if voiceNode.Type != "audio" || voiceNode.StorageKey == "" {
				return nil, safeMessageError{message: fmt.Sprintf("第 %d 个片段的配音节点不可用", i+1)}
			}
			clip.VoiceStorageKey = voiceNode.StorageKey
		}
		resolved.Clips[i] = clip
	}
	if resolved.BGMNodeID != "" {
		bgmNode := nodes[resolved.BGMNodeID]
		if bgmNode.Type != "audio" || bgmNode.StorageKey == "" {
			return nil, safeMessageError{message: "指定的背景音乐节点不可用"}
		}
		resolved.BGMStorageKey = bgmNode.StorageKey
	}
	res, err := ComposeCanvasVideo(ctx, user, agentTaskStorageID(callID), resolved)
	if err != nil {
		return nil, err
	}
	nodeID := agentVideoComposeTargetNodeID(steps, callID, input)
	return &AgentToolVideo{NodeID: nodeID, StorageKey: res.StorageKey, DurationMS: res.DurationMS, ComposeSpec: &res.Spec}, nil
}

type ffmpegMediaProbe struct {
	duration float64
	hasAudio bool
}

func probeFFmpegMedia(ctx context.Context, source string) (ffmpegMediaProbe, error) {
	probeCtx, cancel := context.WithTimeout(ctx, agentInspectionFrameTimeout)
	defer cancel()
	out, _ := exec.CommandContext(probeCtx, ffmpegBinary(), "-hide_banner", "-i", source).CombinedOutput()
	text := string(out)
	match := agentVideoDurationPattern.FindStringSubmatch(text)
	var duration float64
	if match != nil {
		hours, _ := strconv.ParseFloat(match[1], 64)
		minutes, _ := strconv.ParseFloat(match[2], 64)
		seconds, _ := strconv.ParseFloat(match[3], 64)
		duration = hours*3600 + minutes*60 + seconds
	}
	return ffmpegMediaProbe{
		duration: duration,
		hasAudio: agentAudioStreamPattern.MatchString(text),
	}, nil
}

// ComposeCanvasVideo 把画布上的视频/图片片段、分镜口播、BGM 与字幕通过 FFmpeg 合成完整 MP4 并归档。
// 供 Agent 的 video.compose 工具与画布成片节点的「重新合片」接口共用。
func ComposeCanvasVideo(ctx context.Context, user model.AuthUser, taskID string, spec CanvasComposeSpec) (CanvasComposeResult, error) {
	if err := RequireOrganizationWrite(user); err != nil {
		return CanvasComposeResult{}, err
	}
	if err := validateComposeSpec(&spec, agentNodeAuthorization{}, false); err != nil {
		return CanvasComposeResult{}, safeMessageError{message: "合片参数无效：" + err.Error()}
	}
	spec.ReplaceNodeID = ""
	if strings.TrimSpace(taskID) == "" {
		taskID = "compose-" + newID("cv")
	}
	ratio := normalizeComposeAspectRatio(spec.AspectRatio)
	resolution := normalizeComposeResolution(spec.Resolution)
	outW, outH := composeOutputDimensions(ratio, resolution)
	spec.AspectRatio, spec.Resolution = ratio, resolution
	transition := strings.ToLower(strings.TrimSpace(spec.Transition))
	if transition != "fade" {
		transition = "cut"
	}
	spec.Transition = transition

	workDir, err := ensureWorkDir("canvas-compose-")
	if err != nil {
		return CanvasComposeResult{}, err
	}
	defer func() { _ = os.RemoveAll(workDir) }()

	const fps = 30
	args := []string{"-y", "-hide_banner", "-loglevel", "error"}
	filterParts := []string{}
	concatLabels := []string{}

	type voicePlacement struct {
		source  string
		startMS int
	}
	type subtitlePlacement struct {
		text     string
		startSec float64
		endSec   float64
	}
	voices := []voicePlacement{}
	subtitles := []subtitlePlacement{}

	inputIndex := 0
	cursorSec := 0.0
	for i, clip := range spec.Clips {
		kind := strings.ToLower(strings.TrimSpace(clip.Kind))
		if kind == "" {
			if strings.HasPrefix(clip.StorageKey, "image:") {
				kind = "image"
			} else {
				kind = "video"
			}
		}
		if kind != "video" && kind != "image" {
			return CanvasComposeResult{}, safeMessageError{message: fmt.Sprintf("第 %d 个片段仅支持视频或图片", i+1)}
		}
		src, err := agentMediaReadableSource(user.OrganizationID, clip.StorageKey)
		if err != nil {
			return CanvasComposeResult{}, safeMessageError{message: fmt.Sprintf("第 %d 个片段素材不可读", i+1)}
		}
		var voiceSrc string
		var voiceDur float64
		if clip.VoiceStorageKey != "" {
			vSrc, vErr := agentMediaReadableSource(user.OrganizationID, clip.VoiceStorageKey)
			if vErr != nil {
				return CanvasComposeResult{}, safeMessageError{message: fmt.Sprintf("第 %d 个片段配音不可读", i+1)}
			}
			voiceSrc = vSrc
			if vInfo, pErr := probeFFmpegMedia(ctx, voiceSrc); pErr == nil && vInfo.duration > 0 {
				voiceDur = vInfo.duration
			}
		}

		clipDur := 0.0
		vLabel := fmt.Sprintf("v%d", i)
		aLabel := fmt.Sprintf("a%d", i)
		if kind == "image" {
			clipDur = 3.5
			if clip.DurationSec != nil && *clip.DurationSec > 0 {
				clipDur = *clip.DurationSec
			} else if voiceDur > 0 {
				clipDur = max(2.0, voiceDur+0.45)
			}
			clipDur = min(max(clipDur, 0.5), 20.0)
			motion := strings.ToLower(strings.TrimSpace(clip.Motion))
			frames := max(15, int(math.Round(clipDur*fps)))
			if motion == "zoom_in" || motion == "zoom_out" || motion == "pan_left" || motion == "pan_right" {
				args = append(args, "-i", src)
				expr := composeImageMotionFilter(inputIndex, outW, outH, frames, fps, motion)
				filterParts = append(filterParts, expr+composeFadeSuffix(transition, i, len(spec.Clips), clipDur)+fmt.Sprintf("[%s]", vLabel))
			} else {
				args = append(args, "-loop", "1", "-t", fmt.Sprintf("%.3f", clipDur), "-i", src)
				filterParts = append(filterParts, fmt.Sprintf("[%d:v]scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d,setsar=1,fps=%d,format=yuv420p%s[%s]",
					inputIndex, outW, outH, outW, outH, fps, composeFadeSuffix(transition, i, len(spec.Clips), clipDur), vLabel))
			}
			inputIndex++
			filterParts = append(filterParts, fmt.Sprintf("anullsrc=r=44100:cl=stereo,atrim=0:%.3f,asetpts=PTS-STARTPTS[%s]", clipDur, aLabel))
		} else {
			info, err := probeFFmpegMedia(ctx, src)
			if err != nil || info.duration <= 0 {
				return CanvasComposeResult{}, safeMessageError{message: fmt.Sprintf("第 %d 个视频片段探测失败", i+1)}
			}
			trimStart := 0.0
			if clip.TrimStartSec != nil && *clip.TrimStartSec > 0 {
				trimStart = min(*clip.TrimStartSec, max(0.0, info.duration-0.3))
			}
			trimEnd := info.duration
			if clip.TrimEndSec != nil && *clip.TrimEndSec > trimStart+0.25 {
				trimEnd = min(*clip.TrimEndSec, info.duration)
			} else if clip.DurationSec != nil && *clip.DurationSec > 0.25 {
				trimEnd = min(trimStart+*clip.DurationSec, info.duration)
			}
			clipDur = max(0.3, trimEnd-trimStart)
			args = append(args, "-ss", fmt.Sprintf("%.3f", trimStart), "-t", fmt.Sprintf("%.3f", clipDur), "-i", src)
			filterParts = append(filterParts, fmt.Sprintf("[%d:v]scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d,setsar=1,fps=%d,format=yuv420p%s[%s]",
				inputIndex, outW, outH, outW, outH, fps, composeFadeSuffix(transition, i, len(spec.Clips), clipDur), vLabel))
			if info.hasAudio && !clip.MuteOriginal {
				origVol := 1.0
				if voiceSrc != "" {
					origVol = 0.28
				}
				fadeFilter := ""
				if clipDur >= 0.6 {
					fadeFilter = fmt.Sprintf(",afade=t=in:st=0:d=0.025,afade=t=out:st=%.3f:d=0.025", max(0.0, clipDur-0.025))
				}
				filterParts = append(filterParts, fmt.Sprintf("[%d:a]aresample=44100,aformat=sample_fmts=fltp:channel_layouts=stereo,dynaudnorm=f=150:g=11:p=0.85,volume=%.2f,apad,atrim=0:%.3f,asetpts=PTS-STARTPTS%s[%s]",
					inputIndex, origVol, clipDur, fadeFilter, aLabel))
			} else {
				filterParts = append(filterParts, fmt.Sprintf("anullsrc=r=44100:cl=stereo,atrim=0:%.3f,asetpts=PTS-STARTPTS[%s]", clipDur, aLabel))
			}
			inputIndex++
		}

		concatLabels = append(concatLabels, fmt.Sprintf("[%s][%s]", vLabel, aLabel))
		if voiceSrc != "" {
			voices = append(voices, voicePlacement{source: voiceSrc, startMS: int(math.Round(cursorSec * 1000))})
		}
		if len(clip.Subtitles) > 0 {
			for _, cue := range clip.Subtitles {
				text := strings.TrimSpace(cue.Text)
				if text == "" {
					continue
				}
				relStart := max(0.0, min(cue.StartSec, max(0.0, clipDur-0.25)))
				relEnd := max(relStart+0.25, min(cue.EndSec, clipDur))
				subtitles = append(subtitles, subtitlePlacement{text: text, startSec: cursorSec + relStart, endSec: cursorSec + relEnd})
			}
		} else if sub := strings.TrimSpace(clip.Subtitle); sub != "" {
			relStart := 0.1
			relEnd := max(0.4, clipDur-0.1)
			if voiceDur > 0 && clip.SubtitleStartSec == nil && clip.SubtitleEndSec == nil {
				relStart = 0.05
				relEnd = min(clipDur, max(0.5, voiceDur+0.2))
			}
			if clip.SubtitleStartSec != nil {
				relStart = max(0.0, min(*clip.SubtitleStartSec, max(0.0, clipDur-0.25)))
			}
			if clip.SubtitleEndSec != nil {
				relEnd = max(relStart+0.25, min(*clip.SubtitleEndSec, clipDur))
			}
			subtitles = append(subtitles, subtitlePlacement{text: sub, startSec: cursorSec + relStart, endSec: cursorSec + relEnd})
		}
		cursorSec += clipDur
		if cursorSec > agentComposeMaxTotalSec {
			return CanvasComposeResult{}, safeMessageError{message: fmt.Sprintf("合成成片总时长不能超过 %.0f 秒", agentComposeMaxTotalSec)}
		}
	}

	filterParts = append(filterParts, fmt.Sprintf("%sconcat=n=%d:v=1:a=1[vcat][acat]", strings.Join(concatLabels, ""), len(spec.Clips)))
	videoOut := "[vcat]"

	// 烧录中文字幕：按短边计算字号并逐行居中绘制，兼容 FFmpeg 5.x 且避免竖屏字号过大或左对齐。
	if len(subtitles) > 0 {
		fontPath := findComposeSubtitleFont()
		fontArg := ""
		if fontPath != "" {
			fontArg = fmt.Sprintf(":fontfile='%s'", ffmpegFilterPathEscape(fontPath))
		}
		portrait := outH > outW
		shortEdge := min(outW, outH)
		fontSize := max(30, int(math.Round(float64(shortEdge)*0.048)))
		lineStep := int(math.Round(float64(fontSize) * 1.32))
		bottomY := int(math.Round(float64(outH) * 0.90))
		if portrait {
			bottomY = int(math.Round(float64(outH) * 0.85))
		}
		borderW := max(3, int(math.Round(float64(shortEdge)*0.0055)))
		subFilterIdx := 0
		for i, sub := range subtitles {
			lines := wrapComposeSubtitleLines(sub.text, portrait)
			for lineIdx, line := range lines {
				textFile := filepath.Join(workDir, fmt.Sprintf("sub_%d_%d.txt", i, lineIdx))
				if err := os.WriteFile(textFile, []byte(line), 0o600); err != nil {
					return CanvasComposeResult{}, err
				}
				lineY := max(fontSize, bottomY-(len(lines)-lineIdx)*lineStep)
				nextLabel := fmt.Sprintf("[vsub%d]", subFilterIdx)
				subFilterIdx++
				filterParts = append(filterParts, fmt.Sprintf("%sdrawtext=textfile='%s'%s:fontsize=%d:fontcolor=white:borderw=%d:bordercolor=black@0.95:shadowx=0:shadowy=3:shadowcolor=black@0.55:x=(w-text_w)/2:y=%d:enable='between(t,%.3f,%.3f)'%s",
					videoOut, ffmpegFilterPathEscape(textFile), fontArg, fontSize, borderW, lineY, sub.startSec, sub.endSec, nextLabel))
				videoOut = nextLabel
			}
		}
	}

	// 混入各镜口播音频与可选背景音乐。
	audioMixInputs := []string{"[acat]"}
	for i, voice := range voices {
		args = append(args, "-i", voice.source)
		voLabel := fmt.Sprintf("vo%d", i)
		filterParts = append(filterParts, fmt.Sprintf("[%d:a]aresample=44100,aformat=sample_fmts=fltp:channel_layouts=stereo,adelay=%d|%d,apad=whole_dur=%.3f,atrim=0:%.3f[%s]",
			inputIndex, voice.startMS, voice.startMS, cursorSec, cursorSec, voLabel))
		audioMixInputs = append(audioMixInputs, "["+voLabel+"]")
		inputIndex++
	}
	if spec.BGMStorageKey != "" {
		bgmSrc, err := agentMediaReadableSource(user.OrganizationID, spec.BGMStorageKey)
		if err != nil {
			return CanvasComposeResult{}, safeMessageError{message: "背景音乐不可读"}
		}
		bgmVol := 0.18
		if spec.BGMVolume != nil && *spec.BGMVolume >= 0.01 && *spec.BGMVolume <= 1.0 {
			bgmVol = *spec.BGMVolume
		}
		fadeOutDur := min(0.8, cursorSec/3)
		fadeOutStart := max(0.0, cursorSec-fadeOutDur)
		args = append(args, "-stream_loop", "-1", "-i", bgmSrc)
		filterParts = append(filterParts, fmt.Sprintf("[%d:a]aresample=44100,aformat=sample_fmts=fltp:channel_layouts=stereo,atrim=0:%.3f,asetpts=PTS-STARTPTS,volume=%.3f,afade=t=in:st=0:d=%.3f,afade=t=out:st=%.3f:d=%.3f[bgm]",
			inputIndex, cursorSec, bgmVol, min(0.5, cursorSec/4), fadeOutStart, fadeOutDur))
		audioMixInputs = append(audioMixInputs, "[bgm]")
		inputIndex++
	}

	audioOut := "[aout]"
	if len(audioMixInputs) == 1 {
		filterParts = append(filterParts, "[acat]dynaudnorm=f=150:g=15:p=0.9,alimiter=limit=0.92[aout]")
	} else {
		filterParts = append(filterParts, fmt.Sprintf("%samix=inputs=%d:duration=first:normalize=0,dynaudnorm=f=150:g=15:p=0.9,alimiter=limit=0.92[aout]",
			strings.Join(audioMixInputs, ""), len(audioMixInputs)))
	}

	outputPath := filepath.Join(workDir, "composed.mp4")
	args = append(args,
		"-filter_complex", strings.Join(filterParts, ";"),
		"-map", videoOut,
		"-map", audioOut,
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "22",
		"-c:a", "aac", "-b:a", "128k",
		"-movflags", "+faststart",
		"-t", fmt.Sprintf("%.3f", cursorSec),
		outputPath,
	)

	renderCtx, cancel := context.WithTimeout(ctx, agentFilmToolTimeout)
	defer cancel()
	if err := runVideoRenderFFmpeg(renderCtx, args); err != nil {
		return CanvasComposeResult{}, safeMessageError{message: "成片合成失败：" + truncateAgentRunes(err.Error(), 240)}
	}
	info, err := os.Stat(outputPath)
	if err != nil || info.Size() <= 0 {
		return CanvasComposeResult{}, safeMessageError{message: "成片文件生成异常"}
	}
	outFile, err := os.Open(outputPath)
	if err != nil {
		return CanvasComposeResult{}, err
	}
	defer outFile.Close()
	archived, err := ArchiveGeneratedFile(ctx, user, taskID, "video", 0, "video/mp4", info.Size(), outFile)
	if err != nil {
		return CanvasComposeResult{}, err
	}
	return CanvasComposeResult{
		StorageKey: archived.StorageKey,
		DurationMS: int(math.Round(cursorSec * 1000)),
		Width:      outW,
		Height:     outH,
		Spec:       spec,
	}, nil
}

func composeImageMotionFilter(inputIndex, outW, outH, frames, fps int, motion string) string {
	scaleW, scaleH := outW*2, outH*2
	var zExpr, xExpr, yExpr string
	switch motion {
	case "zoom_in":
		zExpr = fmt.Sprintf("1+0.12*(on/%d)", frames)
		xExpr = "iw/2-(iw/zoom/2)"
		yExpr = "ih/2-(ih/zoom/2)"
	case "zoom_out":
		zExpr = fmt.Sprintf("1.12-0.12*(on/%d)", frames)
		xExpr = "iw/2-(iw/zoom/2)"
		yExpr = "ih/2-(ih/zoom/2)"
	case "pan_left":
		zExpr = "1.12"
		xExpr = fmt.Sprintf("(iw-iw/zoom)*(1-on/%d)", frames)
		yExpr = "(ih-ih/zoom)/2"
	case "pan_right":
		zExpr = "1.12"
		xExpr = fmt.Sprintf("(iw-iw/zoom)*(on/%d)", frames)
		yExpr = "(ih-ih/zoom)/2"
	}
	return fmt.Sprintf("[%d:v]scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d,zoompan=z='%s':x='%s':y='%s':d=%d:s=%dx%d:fps=%d,setsar=1,format=yuv420p",
		inputIndex, scaleW, scaleH, scaleW, scaleH, zExpr, xExpr, yExpr, frames, outW, outH, fps)
}

func composeFadeSuffix(transition string, index, total int, clipDur float64) string {
	if transition != "fade" || total <= 1 || clipDur < 0.6 {
		return ""
	}
	d := min(0.22, clipDur/4)
	parts := []string{}
	if index > 0 {
		parts = append(parts, fmt.Sprintf("fade=t=in:st=0:d=%.3f", d))
	}
	if index < total-1 {
		parts = append(parts, fmt.Sprintf("fade=t=out:st=%.3f:d=%.3f", max(0.0, clipDur-d), d))
	}
	if len(parts) == 0 {
		return ""
	}
	return "," + strings.Join(parts, ",")
}

func normalizeComposeAspectRatio(raw string) string {
	switch strings.TrimSpace(raw) {
	case "16:9", "9:16", "1:1", "3:4", "4:3":
		return strings.TrimSpace(raw)
	default:
		return "9:16"
	}
}

func normalizeComposeResolution(raw string) string {
	if strings.EqualFold(strings.TrimSpace(raw), "1080p") {
		return "1080p"
	}
	return "720p"
}

func composeOutputDimensions(ratio, resolution string) (int, int) {
	short := 720
	if resolution == "1080p" {
		short = 1080
	}
	switch ratio {
	case "16:9":
		return short * 16 / 9, short
	case "1:1":
		return short, short
	case "3:4":
		return short, short * 4 / 3
	case "4:3":
		return short * 4 / 3, short
	default: // 9:16
		return short, short * 16 / 9
	}
}

func wrapComposeSubtitleLines(text string, portrait bool) []string {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
	if text == "" {
		return nil
	}
	limit := 20
	if portrait {
		limit = 13
	}
	rawLines := strings.Split(text, "\n")
	result := make([]string, 0, len(rawLines)+1)
	for _, raw := range rawLines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		result = append(result, splitComposeSubtitleLine(line, limit)...)
	}
	return result
}

func splitComposeSubtitleLine(text string, limit int) []string {
	runes := []rune(text)
	if len(runes) <= limit {
		return []string{text}
	}
	// 优先在中段标点或空格处自然折行，并去掉行尾停顿逗号让字幕更干净。
	mid := len(runes) / 2
	splitAt := -1
	for offset := 0; offset <= 5; offset++ {
		for _, pos := range []int{mid + offset, mid - offset} {
			if pos > 2 && pos < len(runes)-2 {
				r := runes[pos]
				if r == '，' || r == '。' || r == '、' || r == '；' || r == '！' || r == '？' || r == ',' || r == ' ' {
					splitAt = pos + 1
					break
				}
			}
		}
		if splitAt > 0 {
			break
		}
	}
	if splitAt <= 0 {
		splitAt = min(limit, len(runes)-1)
	}
	line1 := strings.TrimRight(strings.TrimSpace(string(runes[:splitAt])), "，,、；;")
	line2 := strings.TrimSpace(string(runes[splitAt:]))
	if line1 == "" {
		return []string{line2}
	}
	if line2 == "" {
		return []string{line1}
	}
	if len([]rune(line2)) > limit+3 {
		return append([]string{line1}, splitComposeSubtitleLine(line2, limit)...)
	}
	return []string{line1, line2}
}

func ffmpegFilterPathEscape(p string) string {
	cleaned := filepath.ToSlash(p)
	replacer := strings.NewReplacer("\\", "\\\\", ":", "\\:", "'", "\\'")
	return replacer.Replace(cleaned)
}

func findComposeSubtitleFont() string {
	candidates := []string{
		"/usr/share/fonts/opentype/noto/NotoSansCJK-Bold.ttc",
		"/usr/share/fonts/noto-cjk/NotoSansCJK-Bold.ttc",
		"/usr/share/fonts/truetype/noto/NotoSansCJK-Bold.ttc",
		"/usr/share/fonts/truetype/wqy/wqy-zenhei.ttc",
		"/usr/share/fonts/truetype/wqy/wqy-microhei.ttc",
		"/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf",
	}
	if runtime.GOOS == "windows" {
		candidates = append([]string{
			`C:\Windows\Fonts\msyhbd.ttc`,
			`C:\Windows\Fonts\msyh.ttc`,
			`C:\Windows\Fonts\simhei.ttf`,
		}, candidates...)
	} else if runtime.GOOS == "darwin" {
		candidates = append([]string{
			"/System/Library/Fonts/PingFang.ttc",
			"/System/Library/Fonts/STHeiti Medium.ttc",
		}, candidates...)
	}
	for _, path := range candidates {
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return ""
}

func validateComposeSpec(spec *CanvasComposeSpec, authorization agentNodeAuthorization, requireAuth bool) error {
	if len(spec.Clips) == 0 || len(spec.Clips) > agentComposeMaxClips {
		return errors.New("video.compose clips must contain 1..24 items")
	}
	spec.Title = truncateAgentRunes(strings.TrimSpace(spec.Title), 120)
	spec.ReplaceNodeID = strings.TrimSpace(spec.ReplaceNodeID)
	if spec.ReplaceNodeID != "" && requireAuth {
		if _, ok := authorization.VideoNodeIDs[spec.ReplaceNodeID]; !ok {
			return errors.New("video.compose replaceNodeId unauthorized")
		}
	}
	spec.AspectRatio = normalizeComposeAspectRatio(spec.AspectRatio)
	spec.Resolution = normalizeComposeResolution(spec.Resolution)
	spec.Transition = strings.ToLower(strings.TrimSpace(spec.Transition))
	if spec.Transition != "" && spec.Transition != "cut" && spec.Transition != "fade" {
		return errors.New("video.compose transition invalid")
	}
	if spec.BGMVolume != nil && (*spec.BGMVolume < 0.01 || *spec.BGMVolume > 1.0) {
		return errors.New("video.compose bgmVolume must be between 0.01 and 1")
	}
	if spec.BGMNodeID = strings.TrimSpace(spec.BGMNodeID); spec.BGMNodeID != "" && requireAuth {
		if _, ok := authorization.AudioNodeIDs[spec.BGMNodeID]; !ok {
			return errors.New("video.compose bgmNodeId unauthorized")
		}
	}
	for i := range spec.Clips {
		clip := &spec.Clips[i]
		clip.NodeID = strings.TrimSpace(clip.NodeID)
		clip.VoiceNodeID = strings.TrimSpace(clip.VoiceNodeID)
		clip.Motion = strings.ToLower(strings.TrimSpace(clip.Motion))
		clip.Subtitle = truncateAgentRunes(strings.TrimSpace(clip.Subtitle), 200)
		if clip.NodeID == "" {
			return errors.New("video.compose clip nodeId required")
		}
		if spec.ReplaceNodeID != "" && clip.NodeID == spec.ReplaceNodeID {
			return errors.New("video.compose replaceNodeId cannot be in clips")
		}
		if requireAuth {
			_, isVideo := authorization.VideoNodeIDs[clip.NodeID]
			_, isImage := authorization.ImageNodeIDs[clip.NodeID]
			if !isVideo && !isImage {
				return errors.New("video.compose clip nodeId unauthorized")
			}
			if clip.VoiceNodeID != "" {
				if _, ok := authorization.AudioNodeIDs[clip.VoiceNodeID]; !ok {
					return errors.New("video.compose voiceNodeId unauthorized")
				}
			}
		}
		if clip.Motion != "" && clip.Motion != "none" && clip.Motion != "zoom_in" && clip.Motion != "zoom_out" && clip.Motion != "pan_left" && clip.Motion != "pan_right" {
			return errors.New("video.compose motion invalid")
		}
		if clip.TrimStartSec != nil && (*clip.TrimStartSec < 0 || !finite(*clip.TrimStartSec)) {
			return errors.New("video.compose trimStartSec invalid")
		}
		if clip.TrimEndSec != nil && (*clip.TrimEndSec <= 0 || !finite(*clip.TrimEndSec)) {
			return errors.New("video.compose trimEndSec invalid")
		}
		if clip.DurationSec != nil && (*clip.DurationSec < 0.3 || *clip.DurationSec > 30 || !finite(*clip.DurationSec)) {
			return errors.New("video.compose durationSec invalid")
		}
		if utf8.RuneCountInString(clip.Subtitle) > 200 {
			return errors.New("video.compose subtitle too long")
		}
		if clip.SubtitleStartSec != nil && (*clip.SubtitleStartSec < 0 || !finite(*clip.SubtitleStartSec)) {
			return errors.New("video.compose subtitleStartSec invalid")
		}
		if clip.SubtitleEndSec != nil && (*clip.SubtitleEndSec <= 0 || !finite(*clip.SubtitleEndSec)) {
			return errors.New("video.compose subtitleEndSec invalid")
		}
		if len(clip.Subtitles) > 12 {
			return errors.New("video.compose subtitles too many")
		}
		for j := range clip.Subtitles {
			cue := &clip.Subtitles[j]
			cue.Text = truncateAgentRunes(strings.TrimSpace(cue.Text), 200)
			if cue.Text == "" || cue.StartSec < 0 || !finite(cue.StartSec) || cue.EndSec <= cue.StartSec || !finite(cue.EndSec) {
				return errors.New("video.compose subtitles item invalid")
			}
		}
	}
	return nil
}
