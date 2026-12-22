package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/yypyyd/infinite-canvas/model"
	"github.com/yypyyd/infinite-canvas/repository"
)

const (
	dramaPipelineLease        = 90 * time.Second
	dramaPipelineScanInterval = 30 * time.Second
	dramaPipelineTimeout      = 2 * time.Hour
	dramaImageConcurrency     = 3
	dramaVideoConcurrency     = 2
)

var (
	dramaPipelineToken = newID("drama-srv")
	dramaPipelineRuns  sync.Map
)

type RunDramaPipelineInput struct {
	ReparseScript bool `json:"reparseScript"`
	SkipInspect   bool `json:"skipInspect"`
}

// StartDramaPipelineWorker 定时扫描并恢复服务重启后中断的短剧全自动流水线（复用与画布后台工具一致的租约恢复机制）。
func StartDramaPipelineWorker() {
	go func() {
		for {
			expiredBefore := time.Now().UTC().Add(-dramaPipelineLease).Format(timestampLayout)
			orphans, err := repository.ListOrphanedDramaEpisodes(expiredBefore, 20)
			if err != nil {
				logWorkerError("drama_pipeline", "orphan_list_failed", err)
			}
			for _, ep := range orphans {
				launchDramaPipeline(ep.OrganizationID, ep.UserID, ep.ID, ep.PipelineRunID, RunDramaPipelineInput{})
			}
			if queued, qErr := repository.ListReadyQueuedDramaEpisodes(20); qErr == nil {
				for _, ep := range queued {
					advanceDramaProjectQueue(ep.OrganizationID, ep.ProjectID)
				}
			}
			time.Sleep(dramaPipelineScanInterval)
		}
	}()
}

// StartDramaEpisodePipeline 启动一集的全自动 6 步后台生产流水线（拆镜 → 设定集 → 首帧 → 视频/尾帧接力 → 质检对时 → FFmpeg 合片）。
func StartDramaEpisodePipeline(user model.AuthUser, episodeID string, input RunDramaPipelineInput) (model.DramaEpisode, error) {
	if err := RequireOrganizationWrite(user); err != nil {
		return model.DramaEpisode{}, err
	}
	ep, ok, err := repository.GetDramaEpisode(user.OrganizationID, strings.TrimSpace(episodeID))
	if err != nil || !ok {
		return model.DramaEpisode{}, safeMessageError{message: "分集不存在"}
	}
	if ep.Status == model.DramaEpisodeStatusRunning {
		return ep, nil
	}
	if _, parsing := dramaParseInFlight.Load(ep.ID); parsing {
		return model.DramaEpisode{}, safeMessageError{message: "本集正在拆镜中，请稍候拆镜完成后再启动一键出片"}
	}
	shots, err := repository.ListDramaShots(user.OrganizationID, ep.ID)
	if err != nil {
		return model.DramaEpisode{}, err
	}
	if strings.TrimSpace(ep.Script) == "" && len(shots) == 0 {
		return model.DramaEpisode{}, safeMessageError{message: "请先粘贴本集剧本，或手动添加分镜后再启动全自动生成"}
	}
	project, ok, err := repository.GetDramaProject(user.OrganizationID, ep.ProjectID)
	if err != nil || !ok {
		return model.DramaEpisode{}, safeMessageError{message: "剧目不存在"}
	}
	models, err := resolveDramaModels(user, project)
	if err != nil {
		return model.DramaEpisode{}, err
	}
	if (len(shots) == 0 || input.ReparseScript) && models.TextModel == "" {
		return model.DramaEpisode{}, safeMessageError{message: "请先配置可用的文本模型用于剧本拆镜"}
	}
	if models.ImageModel == "" {
		return model.DramaEpisode{}, safeMessageError{message: "请先配置可用的图片模型"}
	}
	if models.VideoModel == "" {
		return model.DramaEpisode{}, safeMessageError{message: "请先配置可用的视频模型"}
	}

	runID := newID("drun")
	timestamp := now()
	ep.UserID = user.ID
	ep.Status = model.DramaEpisodeStatusRunning
	ep.PipelineStage = model.DramaPipelineStageScript
	ep.PipelineMessage = "已进入后台全自动生产队列..."
	ep.PipelineError = ""
	ep.PipelineRunID = runID
	ep.PipelineLeaseToken = ""
	ep.PipelineLeaseAt = ""
	ep.QueueStatus = ""
	ep.QueueOrder = 0
	ep.UpdatedAt = timestamp
	if err := repository.SaveDramaEpisode(ep, timestamp); err != nil {
		return model.DramaEpisode{}, err
	}
	launchDramaPipeline(user.OrganizationID, user.ID, ep.ID, runID, input)
	return ep, nil
}

func CancelDramaEpisodePipeline(user model.AuthUser, episodeID string) (model.DramaEpisode, error) {
	if err := RequireOrganizationWrite(user); err != nil {
		return model.DramaEpisode{}, err
	}
	ep, ok, err := repository.GetDramaEpisode(user.OrganizationID, strings.TrimSpace(episodeID))
	if err != nil || !ok {
		return model.DramaEpisode{}, safeMessageError{message: "分集不存在"}
	}
	timestamp := now()
	ep.Status = model.DramaEpisodeStatusCancelled
	ep.PipelineMessage = "已手动停止，已完成的分镜均已保留，可随时点击继续"
	ep.PipelineRunID = ""
	ep.PipelineLeaseToken = ""
	ep.PipelineLeaseAt = ""
	ep.QueueStatus = ""
	ep.QueueOrder = 0
	ep.UpdatedAt = timestamp
	if err := repository.SaveDramaEpisode(ep, timestamp); err != nil {
		return model.DramaEpisode{}, err
	}
	_ = repository.ResetInFlightDramaStatuses(user.OrganizationID, ep.ProjectID, ep.ID, timestamp)
	return ep, nil
}

func launchDramaPipeline(organizationID, userID, episodeID, runID string, input RunDramaPipelineInput) {
	key := episodeID + ":" + runID
	if _, loaded := dramaPipelineRuns.LoadOrStore(key, struct{}{}); loaded {
		return
	}
	go func() {
		defer dramaPipelineRuns.Delete(key)
		executeDramaEpisodePipeline(organizationID, userID, episodeID, runID, input)
	}()
}

func executeDramaEpisodePipeline(organizationID, userID, episodeID, runID string, input RunDramaPipelineInput) {
	claim := func() bool {
		t := time.Now().UTC()
		ok, err := repository.ClaimDramaEpisodePipelineLease(
			organizationID, episodeID, runID, dramaPipelineToken,
			t.Format(timestampLayout), t.Add(-dramaPipelineLease).Format(timestampLayout),
		)
		return err == nil && ok
	}
	if !claim() {
		return
	}
	user, err := agentRunUser(model.AgentRun{OrganizationID: organizationID, UserID: userID})
	if err != nil {
		_, _ = repository.UpdateDramaEpisodePipeline(organizationID, episodeID, runID, map[string]any{
			"status":               model.DramaEpisodeStatusFailed,
			"pipeline_error":       "账号状态不可用，流水线已停止",
			"pipeline_lease_token": "",
			"updated_at":           now(),
		})
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), dramaPipelineTimeout)
	defer cancel()

	// Lease renewal ticker — stops immediately if user cancels the episode.
	go func() {
		ticker := time.NewTicker(dramaPipelineLease / 3)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if !claim() {
					cancel()
					return
				}
			}
		}
	}()

	setStage := func(stage model.DramaPipelineStage, msg string) bool {
		if ctx.Err() != nil {
			return false
		}
		ok, _ := repository.UpdateDramaEpisodePipeline(organizationID, episodeID, runID, map[string]any{
			"pipeline_stage":   stage,
			"pipeline_message": msg,
			"updated_at":       now(),
		})
		return ok
	}
	failPipeline := func(err error) {
		if ctx.Err() != nil {
			// Check if cancelled by user rather than failed
			if current, ok, _ := repository.GetDramaEpisode(organizationID, episodeID); ok && current.Status == model.DramaEpisodeStatusCancelled {
				return
			}
		}
		msg := dramaErrMessage(err)
		ts := now()
		_, _ = repository.UpdateDramaEpisodePipeline(organizationID, episodeID, runID, map[string]any{
			"status":               model.DramaEpisodeStatusFailed,
			"pipeline_error":       msg,
			"pipeline_message":     "执行中断：" + msg,
			"pipeline_lease_token": "",
			"updated_at":           ts,
		})
		if curEp, ok, _ := repository.GetDramaEpisode(organizationID, episodeID); ok {
			_ = repository.ResetInFlightDramaStatuses(organizationID, curEp.ProjectID, episodeID, ts)
			if isDramaBalanceShortageMessage(msg) {
				_ = repository.SetProjectDramaQueueStatus(organizationID, curEp.ProjectID, "queued", "paused", ts)
			} else if curEp.Status != model.DramaEpisodeStatusCancelled {
				go advanceDramaProjectQueue(organizationID, curEp.ProjectID)
			}
		}
	}

	defer func() {
		if rec := recover(); rec != nil {
			logWorkerError("drama_pipeline", "panicked", fmt.Errorf("%v", rec), "episode_id", episodeID)
			failPipeline(safeMessageError{message: "后台流水线异常中断，请点击继续重试"})
		}
	}()

	// Stage 1: Script breakdown
	ep, ok, err := repository.GetDramaEpisode(organizationID, episodeID)
	if err != nil || !ok {
		return
	}
	shots, err := repository.ListDramaShots(organizationID, episodeID)
	if err != nil {
		failPipeline(err)
		return
	}
	if len(shots) == 0 || input.ReparseScript {
		if !setStage(model.DramaPipelineStageScript, "① 正在解析剧本、匹配已有角色并拆解高密度分镜...") {
			return
		}
		detail, err := ParseDramaEpisodeScript(ctx, user, episodeID, input.ReparseScript)
		if err != nil {
			failPipeline(err)
			return
		}
		shots = detail.Shots
	}

	project, ok, err := repository.GetDramaProject(organizationID, ep.ProjectID)
	if err != nil || !ok {
		failPipeline(safeMessageError{message: "剧目不存在"})
		return
	}
	models, err := resolveDramaModels(user, project)
	if err != nil {
		failPipeline(err)
		return
	}

	// Stage 2: Generate missing assets referenced by this episode
	referencedAssets := collectEpisodeReferencedAssetIDs(shots)
	assets, err := repository.ListDramaAssets(organizationID, project.ID)
	if err != nil {
		failPipeline(err)
		return
	}
	pendingAssets := []model.DramaAsset{}
	for _, a := range assets {
		if !a.Locked && a.ImageStorageKey == "" && (len(referencedAssets) == 0 || slices.Contains(referencedAssets, a.ID)) {
			pendingAssets = append(pendingAssets, a)
		}
	}
	if len(pendingAssets) > 0 {
		totalAssets := len(pendingAssets)
		if !setStage(model.DramaPipelineStageAssets, fmt.Sprintf("② 正在批量生成 %d 个新角色与场景锚点图（0 / %d）...", totalAssets, totalAssets)) {
			return
		}
		var assetMu sync.Mutex
		doneAssets := 0
		var failedAssets []string
		_ = runBoundedParallel(ctx, dramaImageConcurrency, pendingAssets, func(ctx context.Context, asset model.DramaAsset) error {
			var lastErr error
			for attempt := 0; attempt < 2; attempt++ {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				reqID := fmt.Sprintf("drama:%s:asset:%s:a%d", runID, asset.ID, attempt)
				_, lastErr = GenerateDramaAssetImage(ctx, user, asset.ID, reqID)
				if lastErr == nil {
					break
				}
				if !dramaPipelineShouldRetry(lastErr) {
					break
				}
			}
			assetMu.Lock()
			if lastErr != nil {
				failedAssets = append(failedAssets, fmt.Sprintf("%s（%s）", asset.Name, dramaErrMessage(lastErr)))
			} else {
				doneAssets++
				setStage(model.DramaPipelineStageAssets, fmt.Sprintf("② 正在生成角色与场景锚点图（已完成 %d / %d）...", doneAssets, totalAssets))
			}
			assetMu.Unlock()
			return nil
		})
		if ctx.Err() != nil {
			return
		}
		if len(failedAssets) > 0 {
			failPipeline(safeMessageError{message: fmt.Sprintf("有 %d 个设定锚点图生成失败（已完成 %d/%d，可直接点击继续重试）：%s", len(failedAssets), doneAssets, totalAssets, strings.Join(failedAssets, "；"))})
			return
		}
	}
	// If native voice mode + Seedance supports reference_audios + audio model exists, prepare missing speaker reference voice samples (best-effort)
	vidDef, _ := agentModelDefinition(models.Settings.ModelChannel.Models, models.VideoModel)
	if project.VoiceMode == "native" && vidDef.MaxReferenceAudios > 0 && models.AudioModel != "" {
		if freshAssets, listErr := repository.ListDramaAssets(organizationID, project.ID); listErr == nil {
			for _, a := range freshAssets {
				if a.Kind == model.DramaAssetKindCharacter && !a.Locked && a.RefAudioStorageKey == "" && a.VoiceID != "" && slices.Contains(referencedAssets, a.ID) {
					if ctx.Err() != nil {
						return
					}
					_, _ = GenerateDramaAssetVoiceSample(ctx, user, a.ID)
				}
			}
		}
	}

	// Stage 3: Keyframes for unlocked jump-cut shots (continueFromPrev shots wait for previous video's tail frame!)
	shots, err = repository.ListDramaShots(organizationID, episodeID)
	if err != nil {
		failPipeline(err)
		return
	}
	pendingKeyframes := []model.DramaShot{}
	for i, s := range shots {
		if s.Locked || s.KeyframeStorageKey != "" || s.VideoStorageKey != "" {
			continue
		}
		if s.ContinueFromPrev && i > 0 {
			continue
		}
		pendingKeyframes = append(pendingKeyframes, s)
	}
	if len(pendingKeyframes) > 0 {
		totalKF := len(pendingKeyframes)
		if !setStage(model.DramaPipelineStageKeyframes, fmt.Sprintf("③ 正在并行生成 %d 个分镜首帧锚点图（0 / %d）...", totalKF, totalKF)) {
			return
		}
		var kfMu sync.Mutex
		doneKF := 0
		var failedKF []string
		_ = runBoundedParallel(ctx, dramaImageConcurrency, pendingKeyframes, func(ctx context.Context, s model.DramaShot) error {
			var lastErr error
			for attempt := 0; attempt < 2; attempt++ {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				reqID := fmt.Sprintf("drama:%s:kf:%s:a%d", runID, s.ID, attempt)
				_, lastErr = GenerateDramaShotKeyframe(ctx, user, s.ID, "auto", reqID)
				if lastErr == nil {
					break
				}
				if !dramaPipelineShouldRetry(lastErr) {
					break
				}
			}
			kfMu.Lock()
			if lastErr != nil {
				failedKF = append(failedKF, fmt.Sprintf("%s（%s）", s.Title, dramaErrMessage(lastErr)))
			} else {
				doneKF++
				setStage(model.DramaPipelineStageKeyframes, fmt.Sprintf("③ 正在生成分镜首帧（已完成 %d / %d）...", doneKF, totalKF))
			}
			kfMu.Unlock()
			return nil
		})
		if ctx.Err() != nil {
			return
		}
		if len(failedKF) > 0 {
			failPipeline(safeMessageError{message: fmt.Sprintf("有 %d 个分镜首帧失败（已完成 %d/%d，可直接点击继续重试）：%s", len(failedKF), doneKF, totalKF, strings.Join(failedKF, "；"))})
			return
		}
	}

	// Stage 4: Video shooting + Tail-frame continuity chains + TTS dubbing
	shots, err = repository.ListDramaShots(organizationID, episodeID)
	if err != nil {
		failPipeline(err)
		return
	}
	// Group consecutive continueFromPrev shots into sequential chains; independent chains run concurrently!
	chains := [][]model.DramaShot{}
	for i, s := range shots {
		if i > 0 && s.ContinueFromPrev && len(chains) > 0 {
			chains[len(chains)-1] = append(chains[len(chains)-1], s)
		} else {
			chains = append(chains, []model.DramaShot{s})
		}
	}
	totalShots := len(shots)
	if !setStage(model.DramaPipelineStageVideos, fmt.Sprintf("④ 正在分镜开拍（共 %d 镜，跳切并行 / 同场景尾帧自动接力）...", totalShots)) {
		return
	}
	var shotMu sync.Mutex
	completedCount := 0
	for _, s := range shots {
		if s.VideoStorageKey != "" {
			completedCount++
		}
	}
	var failedShotErrs []string
	_ = runBoundedParallel(ctx, dramaVideoConcurrency, chains, func(ctx context.Context, chain []model.DramaShot) error {
		for idx, item := range chain {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			current, ok, getErr := repository.GetDramaShot(organizationID, item.ID)
			if getErr != nil || !ok {
				continue
			}
			// Generate TTS dubbing if TTS mode & dialogue present
			audioMode := firstPricingNonEmpty(current.AudioMode, project.VoiceMode, "native")
			if audioMode == "tts" && !current.Locked && current.AudioStorageKey == "" && cleanDramaDialogueText(current.Dialogue) != "" && models.AudioModel != "" {
				ttsReqID := fmt.Sprintf("drama:%s:tts:%s", runID, current.ID)
				if updated, ttsErr := GenerateDramaShotAudio(ctx, user, current.ID, "auto", ttsReqID); ttsErr == nil {
					current = updated
				}
			}
			if current.Locked || current.VideoStorageKey != "" {
				continue
			}
			// If chaining from previous shot in same chain, extract real tail frame first
			if idx > 0 && current.ContinueFromPrev && current.KeyframeStorageKey == "" {
				prevShot, prevOK, _ := repository.GetDramaShot(organizationID, chain[idx-1].ID)
				if prevOK && prevShot.VideoStorageKey != "" {
					if extracted, extErr := ExtractCanvasVideoFrame(ctx, user, "drama-tail-"+current.ID, prevShot.VideoStorageKey, "last", nil); extErr == nil && extracted != nil && extracted.StorageKey != "" {
						current.KeyframeStorageKey = extracted.StorageKey
						current.UpdatedAt = now()
						_ = repository.SaveDramaShot(current, current.UpdatedAt)
					}
				}
			}
			var vidErr error
			for attempt := 0; attempt < 2; attempt++ {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				vidReqID := fmt.Sprintf("drama:%s:vid:%s:r0a%d", runID, current.ID, attempt)
				_, vidErr = GenerateDramaShotVideo(ctx, user, current.ID, "auto", vidReqID, "")
				if vidErr == nil || !dramaPipelineShouldRetry(vidErr) {
					break
				}
			}
			if vidErr != nil {
				shotMu.Lock()
				failedShotErrs = append(failedShotErrs, fmt.Sprintf("%s：%s", current.Title, dramaErrMessage(vidErr)))
				shotMu.Unlock()
				// Stop this continuity chain since tail frame is unavailable, but let other chains continue!
				return nil
			}
			shotMu.Lock()
			completedCount++
			setStage(model.DramaPipelineStageVideos, fmt.Sprintf("④ 分镜视频拍摄中（已完成 %d / %d 镜）...", completedCount, totalShots))
			shotMu.Unlock()
		}
		return nil
	})
	if ctx.Err() != nil {
		return
	}
	if len(failedShotErrs) > 0 {
		failPipeline(safeMessageError{message: fmt.Sprintf("有 %d 个镜头拍摄失败（已完成镜头已保留，可直接重试）：%s", len(failedShotErrs), strings.Join(failedShotErrs, "；"))})
		return
	}

	// Stage 5: Visual inspection + speech-aligned subtitles + at most 1 auto-retry on hard defect
	if !input.SkipInspect {
		shots, err = repository.ListDramaShots(organizationID, episodeID)
		if err != nil {
			failPipeline(err)
			return
		}
		if !setStage(model.DramaPipelineStageInspect, "⑤ 正在进行画面质检与音频发声区间对时...") {
			return
		}
		for i, s := range shots {
			if ctx.Err() != nil {
				return
			}
			if s.Locked || s.VideoStorageKey == "" || s.InspectStatus == "passed" {
				continue
			}
			setStage(model.DramaPipelineStageInspect, fmt.Sprintf("⑤ 正在质检与对时第 %d / %d 镜（%s）...", i+1, len(shots), s.Title))
			_, inspection, inspErr := InspectDramaShot(ctx, user, s.ID)
			if inspErr != nil {
				continue
			}
			// Auto-retry at most ONCE if hard defect detected with revised prompt
			if inspection.Status == "needs_revision" && inspection.RevisedPrompt != "" {
				if inspection.Verdict == "fix_reference" && !s.ContinueFromPrev {
					setStage(model.DramaPipelineStageInspect, fmt.Sprintf("⑤ 第 %d 镜首帧底图检测到硬伤，自动重绘首帧并重拍...", i+1))
					kfRetryID := fmt.Sprintf("drama:%s:kf:%s:r1", runID, s.ID)
					_, _ = GenerateDramaShotKeyframe(ctx, user, s.ID, "auto", kfRetryID)
				} else {
					setStage(model.DramaPipelineStageInspect, fmt.Sprintf("⑤ 第 %d 镜检测到硬伤，自动按修订提示词重拍一次...", i+1))
				}
				retryReqID := fmt.Sprintf("drama:%s:vid:%s:r1", runID, s.ID)
				if _, retryErr := GenerateDramaShotVideo(ctx, user, s.ID, "auto", retryReqID, inspection.RevisedPrompt); retryErr == nil {
					_, _, _ = InspectDramaShot(ctx, user, s.ID)
				}
			}
		}
	}

	// Stage 6: 汇总整集时长并交付前端无缝连播与浏览器本地硬件合成导出 MP4（不再在服务端运行重型 FFmpeg 合片，彻底消除服务器 OOM 风险）
	shots, err = repository.ListDramaShots(organizationID, episodeID)
	if err != nil {
		failPipeline(err)
		return
	}
	readyCount := 0
	totalDurMS := 0
	for _, s := range shots {
		if s.VideoStorageKey == "" {
			continue
		}
		readyCount++
		durSec := float64(max(s.VideoDurationMS, s.DurationSec*1000)) / 1000.0
		trimStart := 0.0
		if s.TrimStartSec != nil && *s.TrimStartSec > 0 && *s.TrimStartSec < durSec {
			trimStart = *s.TrimStartSec
		}
		trimEnd := durSec
		if s.TrimEndSec != nil && *s.TrimEndSec > trimStart+0.25 && *s.TrimEndSec <= durSec {
			trimEnd = *s.TrimEndSec
		}
		totalDurMS += int((trimEnd - trimStart) * 1000)
	}
	if readyCount == 0 {
		failPipeline(safeMessageError{message: "本集没有已拍摄完成的视频分镜"})
		return
	}
	_, _ = repository.UpdateDramaEpisodePipeline(organizationID, episodeID, runID, map[string]any{
		"status":               model.DramaEpisodeStatusCompleted,
		"pipeline_stage":       model.DramaPipelineStageDone,
		"composed_duration_ms": totalDurMS,
		"pipeline_message":     fmt.Sprintf("全部分镜已拍完（%d 镜 · 共 %.1f 秒），右侧可直接无缝连播预览，或在浏览器本地合成导出 MP4", readyCount, float64(totalDurMS)/1000.0),
		"pipeline_error":       "",
		"pipeline_lease_token": "",
		"queue_status":         "",
		"queue_order":          0,
		"updated_at":           now(),
	})
	go advanceDramaProjectQueue(organizationID, ep.ProjectID)
}

func isDramaBalanceShortageMessage(msg string) bool {
	lower := strings.ToLower(msg)
	return strings.Contains(lower, "算力不足") || strings.Contains(lower, "余额不足") || strings.Contains(lower, "额度不足")
}

// EnqueueDramaProjectEpisodes 将勾选的多集加入同剧目后台串行连拍队列；若当前剧目空闲则立即启动第 1 集。
func EnqueueDramaProjectEpisodes(user model.AuthUser, projectID string, episodeIDs []string) (int, error) {
	if err := RequireOrganizationWrite(user); err != nil {
		return 0, err
	}
	project, ok, err := repository.GetDramaProject(user.OrganizationID, strings.TrimSpace(projectID))
	if err != nil || !ok {
		return 0, safeMessageError{message: "剧目不存在"}
	}
	models, err := resolveDramaModels(user, project)
	if err != nil {
		return 0, err
	}
	if models.ImageModel == "" || models.VideoModel == "" {
		return 0, safeMessageError{message: "请先在剧目设置中配置可用的图片与视频模型"}
	}
	allEps, err := repository.ListDramaEpisodes(user.OrganizationID, project.ID)
	if err != nil {
		return 0, err
	}
	wanted := map[string]bool{}
	for _, id := range episodeIDs {
		if trimmed := strings.TrimSpace(id); trimmed != "" {
			wanted[trimmed] = true
		}
	}
	orderedIDs := make([]string, 0, len(wanted))
	for _, ep := range allEps {
		if wanted[ep.ID] && ep.Status != model.DramaEpisodeStatusRunning {
			orderedIDs = append(orderedIDs, ep.ID)
		}
	}
	if len(orderedIDs) == 0 {
		return 0, safeMessageError{message: "请选择至少一个可排队的分集"}
	}
	count, err := repository.EnqueueDramaEpisodes(user.OrganizationID, project.ID, orderedIDs, now())
	if err != nil {
		return 0, err
	}
	go advanceDramaProjectQueue(user.OrganizationID, project.ID)
	return count, nil
}

func PauseDramaProjectQueue(user model.AuthUser, projectID string) error {
	if err := RequireOrganizationWrite(user); err != nil {
		return err
	}
	return repository.SetProjectDramaQueueStatus(user.OrganizationID, strings.TrimSpace(projectID), "queued", "paused", now())
}

func ResumeDramaProjectQueue(user model.AuthUser, projectID string) error {
	if err := RequireOrganizationWrite(user); err != nil {
		return err
	}
	pid := strings.TrimSpace(projectID)
	if err := repository.SetProjectDramaQueueStatus(user.OrganizationID, pid, "paused", "queued", now()); err != nil {
		return err
	}
	go advanceDramaProjectQueue(user.OrganizationID, pid)
	return nil
}

func ClearDramaProjectQueue(user model.AuthUser, projectID string) error {
	if err := RequireOrganizationWrite(user); err != nil {
		return err
	}
	return repository.SetProjectDramaQueueStatus(user.OrganizationID, strings.TrimSpace(projectID), "", "", now())
}

var dramaQueueAdvanceMu sync.Mutex

func advanceDramaProjectQueue(organizationID, projectID string) {
	dramaQueueAdvanceMu.Lock()
	defer dramaQueueAdvanceMu.Unlock()

	nextEp, found, err := repository.NextQueuedDramaEpisodeForProject(organizationID, projectID)
	if err != nil || !found {
		return
	}
	if _, parsing := dramaParseInFlight.Load(nextEp.ID); parsing {
		return
	}
	userID := nextEp.UserID
	if userID == "" {
		if proj, ok, _ := repository.GetDramaProject(organizationID, projectID); ok {
			userID = proj.UserID
		}
	}
	user, err := agentRunUser(model.AgentRun{OrganizationID: organizationID, UserID: userID})
	if err != nil {
		_ = repository.SetProjectDramaQueueStatus(organizationID, projectID, "queued", "paused", now())
		return
	}
	_, _ = StartDramaEpisodePipeline(user, nextEp.ID, RunDramaPipelineInput{})
}

func dramaPipelineShouldRetry(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}
	msg := strings.ToLower(dramaErrMessage(err))
	// Never burn credits retrying insufficient balance, content policy violations, or invalid model config
	for _, stop := range []string{"算力不足", "余额不足", "审核", "违规", "安全策略", "未配置", "请选择", "不支持"} {
		if strings.Contains(msg, stop) {
			return false
		}
	}
	return true
}

func collectEpisodeReferencedAssetIDs(shots []model.DramaShot) []string {
	ids := []string{}
	add := func(id string) {
		id = strings.TrimSpace(id)
		if id != "" && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	for _, s := range shots {
		add(s.SceneAssetID)
		add(s.SpeakerAssetID)
		for _, cid := range s.CharacterAssetIDs {
			add(cid)
		}
		for _, pid := range s.PropAssetIDs {
			add(pid)
		}
	}
	return ids
}

func runBoundedParallel[T any](ctx context.Context, limit int, items []T, fn func(context.Context, T) error) error {
	if len(items) == 0 {
		return nil
	}
	if limit <= 1 {
		for _, item := range items {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err := fn(ctx, item); err != nil {
				return err
			}
		}
		return nil
	}
	sem := make(chan struct{}, limit)
	var wg sync.WaitGroup
	var errMu sync.Mutex
	var firstErr error
	for _, item := range items {
		if ctx.Err() != nil {
			break
		}
		sem <- struct{}{}
		wg.Add(1)
		go func(v T) {
			defer wg.Done()
			defer func() { <-sem }()
			if err := fn(ctx, v); err != nil {
				errMu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				errMu.Unlock()
			}
		}(item)
	}
	wg.Wait()
	if firstErr != nil {
		return firstErr
	}
	return ctx.Err()
}
