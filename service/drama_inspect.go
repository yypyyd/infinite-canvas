package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/yypyyd/infinite-canvas/model"
	"github.com/yypyyd/infinite-canvas/repository"
)

var dramaInspectInFlight sync.Map

func clearDramaInspection(s *model.DramaShot, clearAutoSubs bool) {
	s.InspectBasis, s.InspectStatus, s.InspectVerdict, s.InspectSummary = "", "", "", ""
	if clearAutoSubs && !s.ManualSubtitles {
		s.Subtitles = []model.DramaSubtitleLine{}
	}
}

func dramaClipBounds(s model.DramaShot, duration float64) (start, end float64) {
	end = duration
	if s.TrimStartSec != nil {
		start = max(0, min(*s.TrimStartSec, duration-0.3))
	}
	if s.TrimEndSec != nil && *s.TrimEndSec > start+0.25 {
		end = min(*s.TrimEndSec, duration)
	}
	return start, end
}

func dramaNeighbor(shots []model.DramaShot, i int) *model.DramaShot {
	if i <= 0 || i >= len(shots) || !shots[i].ContinueFromPrev && (shots[i].SceneAssetID == "" || shots[i-1].SceneAssetID != shots[i].SceneAssetID) {
		return nil
	}
	return &shots[i-1]
}

func dramaCheckPassed(p model.DramaProject, shots []model.DramaShot, i int) bool {
	s := shots[i]
	return s.VideoStorageKey != "" && s.Status == "ready" && s.InspectStatus == "passed" && s.InspectBasis == dramaInspectionBasis(p, s, dramaNeighbor(shots, i))
}

// 换版、改台词、调整裁切或更换同场前镜后，旧的质检结论不能用于交付。
func dramaInspectionBasis(p model.DramaProject, s model.DramaShot, prev *model.DramaShot) string {
	fields := []any{p.VoiceMode, p.StylePrompt, s.SelectedTakeID, s.VideoStorageKey, s.AudioStorageKey, s.AudioMode,
		s.Dialogue, s.DialogueMode, s.DialogueStartSec, s.SpeakerAssetID, s.SceneAssetID, s.ContinueFromPrev,
		strings.Join(s.CharacterAssetIDs, ","), strings.Join(s.PropAssetIDs, ","), s.KeyframePrompt, s.VisualPrompt,
		s.CameraMove, s.LightingNote, s.EndState, s.TrimStartSec, s.TrimEndSec, s.ManualSubtitles}
	if s.ManualSubtitles {
		fields = append(fields, s.Subtitles)
	}
	if prev != nil {
		fields = append(fields, prev.ID, prev.VideoStorageKey, prev.TrimEndSec, prev.EndState)
	}
	body, _ := json.Marshal(fields)
	return fmt.Sprintf("%x", sha256.Sum256(body))
}

func summarizeDramaShots(p model.DramaProject, ep *model.DramaEpisode, shots []model.DramaShot) {
	ep.ShotCount, ep.ReadyShotCount, ep.PassedShotCount = len(shots), 0, 0
	for i := range shots {
		s := &shots[i]
		if s.InspectStatus == "passed" && !dramaCheckPassed(p, shots, i) {
			clearDramaInspection(s, false)
		}
		if s.VideoStorageKey != "" {
			ep.ReadyShotCount++
			if s.InspectStatus == "passed" && s.Status == "ready" {
				ep.PassedShotCount++
			}
		}
	}
	refreshDramaDelivery(ep)
}

func refreshDramaDelivery(ep *model.DramaEpisode) {
	if ep.Status != model.DramaEpisodeStatusCompleted && ep.Status != model.DramaEpisodeStatusReview && !(ep.Status == model.DramaEpisodeStatusDraft && ep.ReadyShotCount > 0) {
		return
	}
	if ep.ShotCount > 0 && ep.PassedShotCount == ep.ShotCount && ep.ReadyShotCount == ep.ShotCount {
		ep.Status = model.DramaEpisodeStatusCompleted
		ep.PipelineMessage = fmt.Sprintf("全片 %d 镜均已通过质检，可导出成片", ep.ShotCount)
	} else {
		ep.Status = model.DramaEpisodeStatusReview
		ep.PipelineMessage = fmt.Sprintf("已拍 %d/%d 镜，质检通过 %d 镜。待复核的内容仅供预览和草稿导出", ep.ReadyShotCount, ep.ShotCount, ep.PassedShotCount)
	}
}

// 仅处理开头不足 0.15 秒的孤立参考帧。正常摇镜、动作和场景切换留给视觉质检。
func dramaFlashEnd(gray []byte) float64 {
	const pixels = 48 * 48
	if len(gray) < 18*pixels {
		return 0
	}
	jump := 0
	for i := 1; i < 18; i++ {
		sum := 0
		for j := i * pixels; j < (i+1)*pixels; j++ {
			sum += max(int(gray[j])-int(gray[j-pixels]), int(gray[j-pixels])-int(gray[j]))
		}
		if sum >= 22*pixels && i <= 8 && jump == 0 {
			jump = i
		} else if sum > 9*pixels {
			return 0
		}
	}
	return float64(jump) / 60
}

func inspectDramaFrames(ctx context.Context, source string, s *model.DramaShot, prev *model.DramaShot, duration float64) ([]string, string, error) {
	var frames []string
	desc := ""
	if prev != nil {
		if prev.VideoStorageKey == "" {
			return nil, "", safeMessageError{message: "同场前镜尚未拍完，无法核对衔接"}
		}
		src, dur, _, err := agentVideoSourceAndDuration(ctx, s.OrganizationID, prev.VideoStorageKey)
		if err != nil {
			return nil, "", safeMessageError{message: "前镜素材读取失败"}
		}
		_, end := dramaClipBounds(*prev, dur)
		last, err := inspectionFrame(ctx, src, max(0, end-0.09))
		if err != nil {
			return nil, "", err
		}
		frames = append(frames, last)
		desc = "第一张仅为同场前镜的实际收尾，随后才是本镜。核对前后人物位置、姿态、手持道具和动作因果，允许换机位；无过渡瞬移、姿态重置或道具突变需返工。前镜计划收尾：" + prev.EndState + "。"
	}
	start, end := dramaClipBounds(*s, duration)
	var times []string
	for _, fraction := range []float64{0, 0.025, 0.18, 0.36, 0.55, 0.74, 0.9, 1} {
		t := min(end-0.09, start+(end-start)*fraction)
		frame, err := inspectionFrame(ctx, source, max(0, t))
		if err != nil {
			return nil, "", err
		}
		frames = append(frames, frame)
		times = append(times, fmt.Sprintf("%.2f", t))
	}
	return frames, desc + "本镜按原片时间顺序抽帧（秒）：" + strings.Join(times, "、"), nil
}

func dramaInspectionID(shotID string) string {
	return "drama-inspect:" + shotID + ":" + newID("ins")
}

func inspectDramaMedia(ctx context.Context, user model.AuthUser, p model.DramaProject, s *model.DramaShot, prev *model.DramaShot, models resolvedDramaModels) AgentToolInspection {
	src, duration, hasAudio, err := agentVideoSourceAndDuration(ctx, s.OrganizationID, s.VideoStorageKey)
	if err != nil {
		return agentUnavailableInspection("无法读取分镜原片，请检查素材")
	}
	s.VideoDurationMS = int(math.Round(duration * 1000))
	speech := inspectDramaSpeech(ctx, p, s, src, hasAudio, duration)
	if speech.Status != "" {
		return speech
	}
	if models.VisionModel == "" {
		return agentUnavailableInspection("未配置可用的视觉质检模型")
	}
	if s.TrimStartSec == nil && !s.ManualSubtitles && duration > 0.5 {
		raw, err := exec.CommandContext(ctx, ffmpegBinary(), "-v", "error", "-threads", "1", "-i", src, "-an", "-vf", "fps=60,scale=48:48,format=gray", "-frames:v", "18", "-f", "rawvideo", "pipe:1").Output()
		if err != nil || len(raw) == 0 {
			return agentUnavailableInspection("片头连续帧读取失败")
		}
		if flash := dramaFlashEnd(raw); flash > 0 && (len(s.Subtitles) == 0 || s.Subtitles[0].StartSec > flash+0.1) {
			s.TrimStartSec = &flash
		}
	}
	frames, desc, err := inspectDramaFrames(ctx, src, s, prev, duration)
	if err != nil {
		return agentUnavailableInspection(dramaErrMessage(err))
	}
	criteria := fmt.Sprintf("分镜：%s\n起幅：%s\n动作：%s\n收尾：%s\n风格与光影：%s %s\n核对多格分屏、人物复制、多余头脸、武器形态、意外闪帧、动作缺失与顺序。不得从静帧猜测声音。", s.Title, s.KeyframePrompt, s.VisualPrompt, s.EndState, p.StylePrompt, s.LightingNote)
	if s.DialogueMode == "voiceover" {
		criteria += "\n" + dramaVoiceoverRule(*s)
	}
	if s.Dialogue != "" {
		criteria += fmt.Sprintf("\n台词应在 %.1f 秒左右开始：%s。%s。若语义明确是行动前的决定，检查画面是否提前展示了结果。", s.DialogueStartSec, s.Dialogue, speech.Summary)
	}
	var inspection AgentToolInspection
	for _, id := range []string{models.VisionModel, models.VisionFallbackModel} {
		if id == "" || ctx.Err() != nil {
			break
		}
		requestID := dramaInspectionID(s.ID)
		inspection = requestVisualInspection(ctx, user, id, requestID, criteria, desc, true, duration, frames)
		if inspection.Status != "unavailable" {
			break
		}
		stage := "response"
		if strings.HasPrefix(inspection.Summary, "质检请求失败：") {
			// 进程内代理用相同的业务响应包装本地错误和上游错误。只有实际建单后才可尝试备用通道。
			if _, created, err := repository.GetGenerationTaskByRequest(user.OrganizationID, user.ID, requestID); err != nil || !created {
				stage = "create_task"
			} else {
				stage = "upstream"
			}
		}
		logWorkerError("drama_pipeline", "inspection_unavailable", nil, "request_id", requestID, "shot_id", s.ID, "model", id, "stage", stage)
		if stage == "create_task" || isDramaBalanceShortageMessage(inspection.Summary) {
			break
		}
	}
	if inspection.Status == "passed" && inspection.Verdict == "trim" && !s.ManualSubtitles {
		start, end := dramaClipBounds(*s, duration)
		if len(s.Subtitles) > 0 {
			start = max(start, min(*inspection.TrimStartSec, s.Subtitles[0].StartSec-0.15))
			end = min(end, max(*inspection.TrimEndSec, s.Subtitles[len(s.Subtitles)-1].EndSec+0.15))
		} else {
			start, end = max(start, *inspection.TrimStartSec), min(end, *inspection.TrimEndSec)
		}
		if end <= start+0.4 {
			return agentUnavailableInspection("建议裁切与现有时间范围冲突，请复核")
		}
		s.TrimStartSec, s.TrimEndSec = &start, &end
	}
	if inspection.Status == "passed" {
		inspection.Verdict = "keep"
		inspection.TrimStartSec, inspection.TrimEndSec = s.TrimStartSec, s.TrimEndSec
		if s.TrimStartSec != nil || s.TrimEndSec != nil {
			inspection.Verdict = "trim"
		}
	}
	inspection.Summary = strings.TrimSpace(inspection.Summary + " " + speech.Summary)
	return inspection
}

func InspectDramaShot(ctx context.Context, user model.AuthUser, shotID string) (model.DramaShot, AgentToolInspection, error) {
	if err := RequireOrganizationWrite(user); err != nil {
		return model.DramaShot{}, AgentToolInspection{}, err
	}
	s, ok, err := repository.GetDramaShot(user.OrganizationID, strings.TrimSpace(shotID))
	if err != nil || !ok || s.VideoStorageKey == "" {
		return s, AgentToolInspection{}, safeMessageError{message: "分镜不存在或尚未生成视频"}
	}
	if s.Status == "video_running" || s.Status == "keyframe_running" {
		return s, AgentToolInspection{}, safeMessageError{message: "分镜正在生成，请完成后再质检"}
	}
	if _, busy := dramaInspectInFlight.LoadOrStore(s.ID, true); busy {
		return s, AgentToolInspection{}, safeMessageError{message: "该镜头正在质检"}
	}
	defer dramaInspectInFlight.Delete(s.ID)
	project, ok, err := repository.GetDramaProject(user.OrganizationID, s.ProjectID)
	if err != nil || !ok {
		return s, AgentToolInspection{}, safeMessageError{message: "剧目不存在"}
	}
	models, err := resolveDramaModels(user, project)
	if err != nil {
		return s, AgentToolInspection{}, err
	}
	shots, err := repository.ListDramaShots(user.OrganizationID, s.EpisodeID)
	if err != nil {
		return s, AgentToolInspection{}, err
	}
	prev := dramaNeighbor(shots, slices.IndexFunc(shots, func(item model.DramaShot) bool { return item.ID == s.ID }))
	expected := s.UpdatedAt
	checkCtx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	inspection := inspectDramaMedia(checkCtx, user, project, &s, prev, models)
	if ctx.Err() != nil {
		return s, inspection, ctx.Err()
	}
	if checkCtx.Err() != nil {
		inspection = agentUnavailableInspection("分镜质检超时，请仅重试质检")
	}
	s.InspectBasis = dramaInspectionBasis(project, s, prev)
	s.InspectStatus, s.InspectVerdict, s.InspectSummary = inspection.Status, inspection.Verdict, inspection.Summary
	if s.InspectStatus == "passed" {
		s.Status, s.ErrorMessage = "ready", ""
	}
	s.UpdatedAt = now()
	saved, err := repository.SaveDramaInspection(s, expected)
	if err != nil {
		return s, inspection, err
	}
	if !saved {
		return s, inspection, safeMessageError{message: "镜头已更新，已丢弃过期质检结果，请复检当前版本"}
	}
	return s, inspection, nil
}
