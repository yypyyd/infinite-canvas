package service

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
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
		s.CameraMove, s.LightingNote, s.EndState, s.TrimStartSec, s.TrimEndSec, s.ManualSubtitles,
		s.ShotSize, s.CameraAngle, s.Staging, s.Performance, s.SoundDesign}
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
		missingVideo := max(0, ep.ShotCount-ep.ReadyShotCount)
		if missingVideo > 0 {
			ep.PipelineMessage = fmt.Sprintf("已拍 %d/%d 镜（%d 镜缺视频未导出），质检通过 %d 镜；已拍好的镜头可直接预览或导出预览片段", ep.ReadyShotCount, ep.ShotCount, missingVideo, ep.PassedShotCount)
		} else {
			ep.PipelineMessage = fmt.Sprintf("全部 %d 镜均已拍出并核对配音字幕（视觉质检通过 %d 镜）；可直接连播预览或导出 MP4，也可点「仅重试质检」继续复核画面", ep.ShotCount, ep.PassedShotCount)
		}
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
	if prev != nil && prev.VideoStorageKey != "" {
		src, dur, _, err := agentVideoSourceAndDuration(ctx, s.OrganizationID, prev.VideoStorageKey)
		if err == nil {
			_, end := dramaClipBounds(*prev, dur)
			last, frameErr := inspectionFrame(ctx, src, max(0, end-0.09))
			if frameErr == nil {
				frames = append(frames, last)
				if s.ContinueFromPrev {
					desc = "第一张是前镜真实尾帧（本镜开启尾帧接力 continueFromPrev=true，属同机位连续动作）：本镜起始姿态、人物位置、手持道具与画面方向应与第一张自然无缝承接，明显跳变需指出。随后才是本镜抽帧。前镜收尾状态：" + prev.EndState + "。"
				} else {
					desc = "第一张仅为同场前一镜收尾参考（本镜是硬切/正反打或推进了时间，continueFromPrev=false，绝非尾帧接力）：绝不要求本镜首帧姿态、景别或构图与第一张相同！只用它核对角色服装发型、道具归属、场景陈设左右方位与时段光影是否连戏。随后才是本镜抽帧。前镜收尾状态：" + prev.EndState + "。"
				}
			}
		}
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
	return inspectDramaMediaWithOptions(ctx, user, p, s, prev, models, false)
}

func dramaModelConfigFailureMessage(msg string) bool {
	return containsDramaAny(msg, "自定义模型不存在", "已停用", "模型不存在", "模型未在", "未开通模型", "无效的模型", "model not found", "invalid model")
}

func inspectDramaMediaWithOptions(ctx context.Context, user model.AuthUser, p model.DramaProject, s *model.DramaShot, prev *model.DramaShot, models resolvedDramaModels, skipVision bool) AgentToolInspection {
	src, duration, hasAudio, err := agentVideoSourceAndDuration(ctx, s.OrganizationID, s.VideoStorageKey)
	if err != nil {
		return agentUnavailableInspection("无法读取分镜原片，请检查素材")
	}
	s.VideoDurationMS = int(math.Round(duration * 1000))
	speech := inspectDramaSpeech(ctx, p, s, src, hasAudio, duration)
	if speech.Status != "" {
		return speech
	}
	if s.TrimStartSec == nil && !s.ManualSubtitles && duration > 0.5 {
		raw, err := exec.CommandContext(ctx, ffmpegBinary(), "-v", "error", "-threads", "1", "-i", src, "-an", "-vf", "fps=60,scale=48:48,format=gray", "-frames:v", "18", "-f", "rawvideo", "pipe:1").Output()
		if err != nil {
			return agentUnavailableInspection("片头连续帧读取失败")
		}
		if flash := dramaFlashEnd(raw); flash > 0 && (len(s.Subtitles) == 0 || s.Subtitles[0].StartSec > flash+0.1) {
			s.TrimStartSec = &flash
		}
	}
	// 本地零算力检测并裁掉片尾模型罚站死静段（即使视觉模型不可用也照跑）
	applyDramaMotionTailTrim(ctx, s, src, duration)
	if skipVision || models.VisionModel == "" {
		return agentUnavailableInspection("视觉质检模型暂不可用，已完成本地语音核对与片头片尾裁切保护；可在模型配置修复后点击「仅重试质检」")
	}
	frames, desc, err := inspectDramaFrames(ctx, src, s, prev, duration)
	if err != nil {
		return agentUnavailableInspection(dramaErrMessage(err))
	}
	criteria := fmt.Sprintf("分镜：%s\n景别要求：%s（%s）\n机位与运镜：%s %s\n站位朝向：%s\n起幅：%s\n动作：%s\n微表情：%s\n收尾：%s\n画风与光影：%s %s\n重点核对：多格分屏或设定板拼贴、人物分身/多余头脸、五官脸型或发型服装严重偏离、把仅画外音的人物画进画面、景别被严重拉远偏离要求、武器道具形态突变、意外闪帧、动作缺失与顺序颠倒、画风跑偏成真人实拍或无关媒介。不得从静帧猜测声音。若需返工，revisedPrompt 只写对画面构图、站位、动作、道具与光影的具体修正短句，严禁写入台词原文、引号对白或配音发声说明。",
		s.Title, firstPricingNonEmpty(s.ShotSize, "按起幅描述"), dramaFramingCutline(dramaEffectiveShotSize(*s)), s.CameraAngle, s.CameraMove,
		firstPricingNonEmpty(s.Staging, "按动作描述"), s.KeyframePrompt, s.VisualPrompt, s.Performance, s.EndState, dramaVideoStyleShort(p), s.LightingNote)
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
		if isDramaBalanceShortageMessage(inspection.Summary) {
			break
		}
		// 「自定义模型已删除/模型不存在」属于单个模型配置失效，应继续尝试下一个候选模型而非整轮放弃。
		if stage == "create_task" && !dramaModelConfigFailureMessage(inspection.Summary) {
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
		start, end = min(start, duration-0.5), min(end, duration)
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
	if inspection.Status == "unavailable" && dramaModelConfigFailureMessage(inspection.Summary) {
		inspection.Summary = "视觉质检模型当前不可用（未开通或已停用），已完成本地语音核对与片头片尾死静保护。请到「模型配置」启用可用视觉模型后点「仅重试质检」复核画面。" + speech.Summary
	}
	return inspection
}

// inspectLocalOnlyDramaShot 在视觉模型不可用降级模式下只执行本地语音核对、字幕对时与静止尾段裁切，不调用付费视觉模型。
func inspectLocalOnlyDramaShot(ctx context.Context, user model.AuthUser, p model.DramaProject, s model.DramaShot, runID string) (model.DramaShot, AgentToolInspection) {
	shots, _ := repository.ListDramaShots(s.OrganizationID, s.EpisodeID)
	prev := dramaNeighbor(shots, slices.IndexFunc(shots, func(item model.DramaShot) bool { return item.ID == s.ID }))
	inspection := inspectDramaMediaWithOptions(ctx, user, p, &s, prev, resolvedDramaModels{}, true)
	s.InspectStatus, s.InspectVerdict, s.InspectSummary = inspection.Status, inspection.Verdict, inspection.Summary
	if s.InspectStatus == "passed" {
		s.Status, s.ErrorMessage = "ready", ""
	}
	return s, inspection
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

// dramaImageInspectFrame 把任意工作区图片编码为质检用 JPEG data URL。
func dramaImageInspectFrame(ctx context.Context, organizationID, storageKey string) (string, error) {
	src, err := agentMediaReadableSource(organizationID, storageKey)
	if err != nil {
		return "", err
	}
	frame, err := exec.CommandContext(ctx, ffmpegBinary(), "-v", "error", "-threads", "1", "-i", src,
		"-frames:v", "1", "-vf", "scale='min(768,iw)':-2", "-f", "image2pipe", "-c:v", "mjpeg", "-q:v", "4", "pipe:1").Output()
	if err != nil || len(frame) == 0 {
		return "", err
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(frame), nil
}

// inspectDramaKeyframe 首帧生成后的开拍前视觉验收（只返回修正要点，绝不写入 shot.InspectStatus 视频质检字段）。
// 返回 pass=true 表示可开拍；视觉服务不可用时放行，避免验收故障阻塞出片。
func inspectDramaKeyframe(ctx context.Context, user model.AuthUser, p model.DramaProject, s model.DramaShot, assets map[string]model.DramaAsset, models resolvedDramaModels) (bool, string) {
	if models.VisionModel == "" || strings.TrimSpace(s.KeyframeStorageKey) == "" {
		return true, ""
	}
	checkCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	kfImg, err := dramaImageInspectFrame(checkCtx, s.OrganizationID, s.KeyframeStorageKey)
	if err != nil {
		return true, ""
	}
	images := []string{kfImg}
	orderDesc := []string{"第1张是待验收的分镜首帧图"}
	seen := map[string]bool{s.KeyframeStorageKey: true}
	for _, cid := range s.CharacterAssetIDs {
		if len(images) >= 4 {
			break
		}
		c, ok := assets[cid]
		if !ok || c.ImageStorageKey == "" || seen[c.ImageStorageKey] {
			continue
		}
		img, imgErr := dramaImageInspectFrame(checkCtx, s.OrganizationID, c.ImageStorageKey)
		if imgErr != nil {
			continue
		}
		seen[c.ImageStorageKey] = true
		images = append(images, img)
		orderDesc = append(orderDesc, fmt.Sprintf("第%d张是角色「%s」的定妆母图", len(images), c.Name))
	}
	ss := dramaEffectiveShotSize(s)
	criteria := fmt.Sprintf("首帧规划：景别=%s（%s）；机位=%s；站位=%s；起幅动作=%s；画风=%s；光影=%s。\n核对四点硬伤：1) 景别与构图：严禁多格分屏/三视图设定板拼贴；要求特写/近景时人物面部必须足够大且清晰，不能被拉成全景远景小人；2) 身份一致：入画角色与对应定妆母图是否明显同一人（脸型发型发色、服装主色款式不跑偏、性别年龄不串）；3) 人物数量与结构：有无多余清晰人物闯入（尤其画外音说话人）、多头多手等重度畸形；4) 画风与文字：是否跑偏成实拍照片或无关画风，有无乱码大字水印。",
		ss, dramaFramingCutline(ss), firstPricingNonEmpty(s.CameraAngle, "平视"), s.Staging, s.KeyframePrompt, dramaVideoStyleShort(p), s.LightingNote)
	if s.SpeakerAssetID != "" && !slices.Contains(s.CharacterAssetIDs, s.SpeakerAssetID) {
		criteria += "\n特别注意：本镜为画外音旁白，说话人绝不应出现在画面中。"
	}
	criteria += "\n宽松项（不算硬伤，必须放过）：姿态与文字描述略有出入但自然合理、局部背景陈设发挥、色温轻微冷暖差异、笔触细节差异。"
	sourceDesc := strings.Join(orderDesc, "；") + "。请按图片顺序核对首帧与定妆母图。"
	for _, id := range []string{models.VisionModel, models.VisionFallbackModel} {
		if id == "" || checkCtx.Err() != nil {
			break
		}
		inspection := requestVisualInspection(checkCtx, user, id, dramaInspectionID(s.ID)+":kf:"+newID("i"), criteria, sourceDesc, false, 0, images)
		if inspection.Status == "unavailable" {
			continue
		}
		if inspection.Status == "passed" {
			return true, ""
		}
		notes := append([]string{}, inspection.Issues...)
		if len(notes) == 0 && inspection.Summary != "" {
			notes = append(notes, inspection.Summary)
		}
		note := dramaVisualOnlyRepairNote(strings.Join(notes, "；"))
		if note == "" {
			return true, ""
		}
		return false, note
	}
	return true, ""
}
