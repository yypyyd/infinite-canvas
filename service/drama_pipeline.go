package service

import (
	"context"
	"errors"
	"fmt"
	"math"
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
	dramaInspectConcurrency   = 3
)

var (
	dramaPipelineToken = newID("drama-srv")
	dramaPipelineRuns  sync.Map
)

type RunDramaPipelineInput struct {
	ReparseScript  bool `json:"reparseScript"`
	SkipInspect    bool `json:"skipInspect"`
	InspectOnly    bool `json:"inspectOnly"`
	SkipVisionOnly bool `json:"-"` // 内部降级标记：视觉质检模型不可用，但本地语音核对/尾段裁切照常执行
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

// StartDramaEpisodePipeline 启动出片或仅复检。复检在租约接管后也不能进入生成分支。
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
	if input.InspectOnly && (input.ReparseScript || input.SkipInspect || !slices.ContainsFunc(shots, func(s model.DramaShot) bool { return s.VideoStorageKey != "" })) {
		return model.DramaEpisode{}, safeMessageError{message: "仅复检需要已拍摄的分镜，不能同时拆镜或跳过质检"}
	}
	if !input.InspectOnly && (len(shots) == 0 || input.ReparseScript) && models.TextModel == "" {
		return model.DramaEpisode{}, safeMessageError{message: "请先配置可用的文本模型用于剧本拆镜"}
	}
	if !input.InspectOnly && models.ImageModel == "" {
		return model.DramaEpisode{}, safeMessageError{message: "请先配置可用的图片模型"}
	}
	if !input.InspectOnly && models.VideoModel == "" {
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
	ep.PipelineMode = ""
	if input.InspectOnly {
		ep.PipelineMode = "inspect"
		ep.PipelineStage = model.DramaPipelineStageInspect
		ep.PipelineMessage = "仅复检已有镜头，不生成新素材"
	} else if input.SkipInspect {
		ep.PipelineMode = "skip"
	}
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
	input.InspectOnly, input.SkipInspect = ep.PipelineMode == "inspect", ep.PipelineMode == "skip"
	if !input.InspectOnly && (len(shots) == 0 || input.ReparseScript) {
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
	newVideos := map[string]string{}
	finish := func() {
		if err := finishDramaEpisode(ctx, user, project, ep, input, newVideos, setStage); err != nil {
			failPipeline(err)
		}
	}
	if input.InspectOnly {
		finish()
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
		fixedKF := 0
		var failedKF []string
		kfAssetsMap, _ := loadDramaAssetsMap(organizationID, project.ID)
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
			// 开拍前首帧视觉验收：景别拉远/错人/多格分屏时定向重绘一次，避免拿坏底图烧视频算力。
			if lastErr == nil && !input.SkipInspect && ctx.Err() == nil {
				if kfShot, ok, _ := repository.GetDramaShot(organizationID, s.ID); ok && kfShot.KeyframeStorageKey != "" && !kfShot.Locked {
					if okKF, note := inspectDramaKeyframe(ctx, user, project, kfShot, kfAssetsMap, models); !okKF && note != "" {
						reqFix := fmt.Sprintf("drama:%s:kf:%s:fix1", runID, s.ID)
						if _, redrawErr := GenerateDramaShotKeyframe(ctx, user, s.ID, "auto", reqFix, note); redrawErr == nil {
							kfMu.Lock()
							fixedKF++
							kfMu.Unlock()
						} else {
							logWorkerError("drama_pipeline", "kf_redraw_failed", redrawErr, "shot_id", s.ID)
						}
					}
				}
			}
			kfMu.Lock()
			if lastErr != nil {
				failedKF = append(failedKF, fmt.Sprintf("%s（%s）", s.Title, dramaErrMessage(lastErr)))
			} else {
				doneKF++
				setStage(model.DramaPipelineStageKeyframes, fmt.Sprintf("③ 正在生成分镜首帧并做开拍前验收（已完成 %d / %d，定向修正重绘 %d 张）...", doneKF, totalKF, fixedKF))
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
	// Group consecutive continueFromPrev shots into sequential chains; independent chains (hard cuts) run concurrently!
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
	shoot := func(ctx context.Context, chain []model.DramaShot) error {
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
			if audioMode == "tts" && !current.Locked && current.AudioStorageKey == "" && cleanDramaDialogueText(current.Dialogue) != "" {
				ttsReqID := fmt.Sprintf("drama:%s:tts:%s", runID, current.ID)
				updated, ttsErr := GenerateDramaShotAudio(ctx, user, current.ID, "auto", ttsReqID)
				if ttsErr != nil {
					shotMu.Lock()
					failedShotErrs = append(failedShotErrs, current.Title+" 配音："+dramaErrMessage(ttsErr))
					shotMu.Unlock()
					return nil
				}
				current = updated
			}
			if current.Locked || current.VideoStorageKey != "" {
				continue
			}
			// 连续动作直接接前镜当前选中成片的真实尾帧；不在链内串行等待前镜质检，质检统一放到第⑤阶段。
			if idx > 0 && current.ContinueFromPrev {
				all, err := repository.ListDramaShots(organizationID, episodeID)
				i := slices.IndexFunc(all, func(s model.DramaShot) bool { return s.ID == current.ID })
				if err != nil || i <= 0 || all[i-1].ID != chain[idx-1].ID || all[i-1].VideoStorageKey == "" {
					return nil
				}
				prev := all[i-1]
				if current.KeyframeStorageKey == "" || current.TailFrameSourceKey != prev.VideoStorageKey {
					if err := setDramaTailFrame(ctx, user, &current, prev); err != nil {
						shotMu.Lock()
						failedShotErrs = append(failedShotErrs, current.Title+"："+dramaErrMessage(err))
						shotMu.Unlock()
						return nil
					}
				}
			}
			var generated model.DramaShot
			var vidErr error
			for attempt := 0; attempt < 2; attempt++ {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				vidReqID := fmt.Sprintf("drama:%s:vid:%s:r0a%d", runID, current.ID, attempt)
				generated, vidErr = GenerateDramaShotVideo(ctx, user, current.ID, "auto", vidReqID, "")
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
			newVideos[current.ID] = generated.SelectedTakeID
			completedCount++
			setStage(model.DramaPipelineStageVideos, fmt.Sprintf("④ 分镜视频拍摄中（已完成 %d / %d 镜）...", completedCount, totalShots))
			shotMu.Unlock()
		}
		return nil
	}
	// 新集先用第一镜验证生成链路能否出片；只有「完全拍不出视频」才中止全集避免白烧钱。
	// 第一镜有视频但质检提示需复核时，不中断全集、不全局关闭质检，继续拍完其余镜头并统一在第⑤阶段验收返工。
	if !input.SkipInspect && completedCount < totalShots && len(shots) > 1 && !shots[0].Locked && !dramaCheckPassed(project, shots, 0) {
		if err := shoot(ctx, shots[:1]); err != nil {
			return
		}
		if len(failedShotErrs) == 0 {
			first, ok, readErr := repository.GetDramaShot(organizationID, shots[0].ID)
			if readErr != nil || !ok || first.VideoStorageKey == "" {
				if len(failedShotErrs) == 0 {
					failedShotErrs = append(failedShotErrs, "第一镜素材尚未就绪")
				}
			} else {
				if !setStage(model.DramaPipelineStageVideos, "④ 第一镜已出片，正在核对画面、原声与字幕...") {
					return
				}
				checked, checkErr := inspectAndRepairDramaShot(ctx, user, first, runID, first.SelectedTakeID != "" && first.SelectedTakeID == newVideos[first.ID])
				delete(newVideos, first.ID)
				if checkErr != nil || checked.InspectStatus == "unavailable" {
					// 首镜样片质检不可用（如视觉模型被删除/停用）：为保护算力不盲拍后续付费镜头，立即停止并明确告知原因。
					input.SkipInspect = true
					input.SkipVisionOnly = true
					setStage(model.DramaPipelineStageVideos, "④ 首镜已出片，但视觉质检模型暂不可用，已保护算力暂停盲拍剩余镜头（请检查模型配置后继续）")
					finish()
					return
				}
				if checked.InspectStatus == "passed" {
					setStage(model.DramaPipelineStageVideos, "④ 第一镜样片质检通过，继续并行拍摄其余分镜...")
				} else {
					setStage(model.DramaPipelineStageVideos, "④ 第一镜已保留（有复核提示，拍完统一处理），继续拍摄其余分镜...")
				}
			}
		}
	}
	if len(failedShotErrs) == 0 {
		_ = runBoundedParallel(ctx, dramaVideoConcurrency, chains, shoot)
	}
	if ctx.Err() != nil {
		return
	}
	if len(failedShotErrs) > 0 {
		failPipeline(safeMessageError{message: fmt.Sprintf("有 %d 个镜头拍摄失败（已完成镜头已保留，可直接重试）：%s", len(failedShotErrs), strings.Join(failedShotErrs, "；"))})
		return
	}

	finish()
}

// 只允许返工本轮刚拍出的镜头，切换版本、复检或继续未完成的镜头均不得重拍已有视频。
func inspectAndRepairDramaShot(ctx context.Context, user model.AuthUser, shot model.DramaShot, runID string, allowRepair bool) (model.DramaShot, error) {
	checked, inspection, err := InspectDramaShot(ctx, user, shot.ID)
	if err != nil || !allowRepair || checked.Locked || inspection.Status != "needs_revision" {
		return checked, err
	}
	if checked.SelectedTakeID != shot.SelectedTakeID || checked.ManualSubtitles {
		return checked, nil
	}
	repairNote := dramaVisualOnlyRepairNote(firstPricingNonEmpty(inspection.RevisedPrompt, strings.Join(inspection.Issues, "；"), inspection.Summary))
	if repairNote == "" {
		repairNote = "修正画面瑕疵与动作完成度，保持人物造型、景别与场景光影稳定"
	}
	if inspection.Verdict == "fix_reference" {
		if checked.ContinueFromPrev {
			return checked, nil
		}
		kfNote := dramaVisualOnlyRepairNote(strings.Join(inspection.Issues, "；"))
		if kfNote == "" {
			kfNote = repairNote
		}
		// 带具体问题定向重出首帧（不再拿原首帧提示词盲抽），随后再重拍视频。
		if _, err := GenerateDramaShotKeyframe(ctx, user, shot.ID, "auto", fmt.Sprintf("drama:%s:kf:%s:r1", runID, shot.ID), kfNote); err != nil {
			return checked, err
		}
	}
	if _, err := GenerateDramaShotVideo(ctx, user, shot.ID, "repair", fmt.Sprintf("drama:%s:vid:%s:r1", runID, shot.ID), repairNote); err != nil {
		return checked, err
	}
	checked, _, err = InspectDramaShot(ctx, user, shot.ID)
	return checked, err
}

func finishDramaEpisode(ctx context.Context, user model.AuthUser, project model.DramaProject, ep model.DramaEpisode, input RunDramaPipelineInput, newVideos map[string]string, setStage func(model.DramaPipelineStage, string) bool) error {
	shots, err := repository.ListDramaShots(user.OrganizationID, ep.ID)
	if err != nil {
		return err
	}
	if !input.SkipInspect {
		tasks := []int{}
		for i, s := range shots {
			if s.Locked || s.VideoStorageKey == "" || dramaCheckPassed(project, shots, i) {
				continue
			}
			tasks = append(tasks, i)
		}
		var insMu sync.Mutex
		unavailable, doneIns, totalDone, circuitBroken := 0, 0, len(tasks), false
		_ = runBoundedParallel(ctx, dramaInspectConcurrency, tasks, func(ctx context.Context, idx int) error {
			insMu.Lock()
			stop := circuitBroken || ctx.Err() != nil
			doneNow := doneIns
			insMu.Unlock()
			if stop {
				return nil
			}
			s := shots[idx]
			if !setStage(model.DramaPipelineStageInspect, fmt.Sprintf("⑤ 核对画面衔接、台词与字幕（%d/%d）· %s", doneNow, totalDone, s.Title)) {
				return ctx.Err()
			}
			checked, err := inspectAndRepairDramaShot(ctx, user, s, ep.PipelineRunID, !input.InspectOnly && newVideos[s.ID] != "" && newVideos[s.ID] == s.SelectedTakeID)
			insMu.Lock()
			doneIns++
			if err == nil {
				shots[idx] = checked
			}
			if err != nil || checked.InspectStatus == "unavailable" {
				unavailable++
				// 视觉/语音质检服务异常时熔断后续质检（已拍好的视频全部保留），不让质检故障拖垮整集交付。
				if unavailable >= 3 || isDramaBalanceShortageMessage(checked.InspectSummary) {
					circuitBroken = true
				}
			} else {
				unavailable = 0
			}
			insMu.Unlock()
			return nil
		})
		if ctx.Err() != nil {
			return ctx.Err()
		}
	} else if input.SkipVisionOnly {
		// 视觉模型不可用降级模式：对每条已拍视频照常跑本地 ASR 语音核对、字幕对时、闪帧与尾段死静裁切。
		tasks := []int{}
		for i, s := range shots {
			if s.Locked || s.VideoStorageKey == "" || s.InspectStatus != "" || dramaCheckPassed(project, shots, i) {
				continue
			}
			tasks = append(tasks, i)
		}
		_ = runBoundedParallel(ctx, dramaInspectConcurrency, tasks, func(ctx context.Context, idx int) error {
			if ctx.Err() != nil {
				return nil
			}
			s := shots[idx]
			setStage(model.DramaPipelineStageInspect, fmt.Sprintf("⑤ 本地核对配音字幕与裁切保护 · %s", s.Title))
			expected := s.UpdatedAt
			checked, inspection := inspectLocalOnlyDramaShot(ctx, user, project, s, ep.PipelineRunID)
			if inspection.Status == "passed" {
				checked.Status, checked.ErrorMessage = "ready", ""
			}
			checked.UpdatedAt = now()
			checked.InspectBasis = dramaInspectionBasis(project, checked, dramaNeighbor(shots, idx))
			if saved, err := repository.SaveDramaInspection(checked, expected); err == nil && saved {
				shots[idx] = checked
			}
			return nil
		})
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	shots, err = repository.ListDramaShots(user.OrganizationID, ep.ID)
	if err != nil {
		return err
	}
	ep.Status = model.DramaEpisodeStatusReview
	summarizeDramaShots(project, &ep, shots)
	if input.SkipVisionOnly && ep.ReadyShotCount > 0 {
		reason := "模型暂不可用"
		for _, s := range shots {
			if strings.TrimSpace(s.InspectSummary) != "" {
				reason = truncateAgentRunes(s.InspectSummary, 60)
				break
			}
		}
		if input.SkipInspect {
			ep.PipelineMessage = fmt.Sprintf("首镜已拍出（已拍 %d/%d 镜），但视觉质检模型暂不可用（%s），为保护算力已暂停盲拍剩余镜头。请到「模型配置」检查文本/视觉模型后点击「继续生产」，本地语音与裁切保护已执行", ep.ReadyShotCount, ep.ShotCount, reason)
		} else if ep.ReadyShotCount < ep.ShotCount {
			ep.PipelineMessage = fmt.Sprintf("已拍 %d/%d 镜，本地语音字幕核对已执行；视觉质检模型暂不可用，可在模型配置中确认后点「继续/重试质检」", ep.ReadyShotCount, ep.ShotCount)
		} else {
			ep.PipelineMessage = fmt.Sprintf("全部 %d 镜均已拍出并完成本地语音字幕核对（视觉模型暂不可用，未做画面评分）；可直接预览/导出，修复模型后也可点「仅重试质检」", ep.ShotCount)
		}
	}
	if ep.ReadyShotCount == 0 {
		return safeMessageError{message: "本集还没有已拍摄完成的视频分镜"}
	}
	var totalDurMS int
	for _, s := range shots {
		if s.VideoStorageKey == "" {
			continue
		}
		ms := s.VideoDurationMS
		if ms <= 0 {
			ms = s.DurationSec * 1000
		}
		start, end := dramaClipBounds(s, float64(ms)/1000)
		totalDurMS += int(math.Round((end - start) * 1000))
	}
	updated, err := repository.UpdateDramaEpisodePipeline(user.OrganizationID, ep.ID, ep.PipelineRunID, map[string]any{
		"status": ep.Status, "pipeline_stage": model.DramaPipelineStageDone, "composed_duration_ms": totalDurMS,
		"pipeline_message": ep.PipelineMessage, "pipeline_error": "", "pipeline_lease_token": "",
		"queue_status": "", "queue_order": 0, "updated_at": now(),
	})
	if err == nil && updated {
		go advanceDramaProjectQueue(user.OrganizationID, ep.ProjectID)
	}
	return err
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
