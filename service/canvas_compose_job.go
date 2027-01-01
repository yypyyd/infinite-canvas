package service

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/yypyyd/infinite-canvas/model"
	"github.com/yypyyd/infinite-canvas/repository"
)

var canvasComposeStartMu sync.Mutex

const (
	// 渲染轮询最多 15 分钟，下载与归档各自最多 5 分钟，留 1 分钟余量。
	canvasComposeJobTimeout                 = cloudComposeTimeout + cloudComposeDownloadTimeout + cloudComposeArchiveTimeout + time.Minute
	canvasComposeJobTTL                     = 7 * 24 * time.Hour
	canvasComposeMaxRunningJobsPerUser      = 2
	canvasComposeCreateWindow               = 10 * time.Minute
	canvasComposeMaxCreatesPerUserPerWindow = 10
	canvasComposeStaleJobMessage            = "云端合片等待超时，请重新发起合片"
	canvasComposeJobBusyMessage             = "当前已有云端合片任务正在进行，请等待完成后再发起新的合片"
	canvasComposeJobRateLimitedMessage      = "云端合片提交过于频繁，请稍后再试"
)

// CanvasComposeJobState 是云端合片异步任务的轮询结果。
type CanvasComposeJobState struct {
	Status string               `json:"status"`
	Result *CanvasComposeResult `json:"result,omitempty"`
	Error  string               `json:"error,omitempty"`
}

func canvasComposeJobSafeError(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "云端合片等待超时，请稍后在服务商控制台查看任务结果"
	}
	if safe, ok := err.(interface{ SafeMessage() string }); ok {
		if message := strings.TrimSpace(safe.SafeMessage()); message != "" {
			return truncateMCPText(message, 240)
		}
	}
	return "云端合片失败，请稍后重试"
}

func runCanvasComposeJob(user model.AuthUser, jobID string, spec CanvasComposeSpec) {
	defer func() {
		if recovered := recover(); recovered != nil {
			log.Printf("canvas compose job panic: %v", recovered)
			_ = repository.FailCanvasComposeJob(jobID, "云端合片失败，请稍后重试", now())
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), canvasComposeJobTimeout)
	defer cancel()
	result, err := ComposeCanvasVideo(ctx, user, "compose-"+jobID, spec)
	if err != nil {
		_ = repository.FailCanvasComposeJob(jobID, canvasComposeJobSafeError(err), now())
		return
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		_ = repository.FailCanvasComposeJob(jobID, "云端合片结果保存失败，请稍后重试", now())
		return
	}
	_ = repository.SucceedCanvasComposeJob(jobID, string(encoded), now())
}

// StartCanvasComposeJob 创建云端合片异步任务并在后台渲染，立即返回任务 ID。
func StartCanvasComposeJob(user model.AuthUser, spec CanvasComposeSpec) (string, error) {
	if err := RequireOrganizationWrite(user); err != nil {
		return "", err
	}
	if err := validateComposeSpec(&spec, agentNodeAuthorization{}, false); err != nil {
		return "", safeMessageError{message: "合片参数无效：" + err.Error()}
	}
	if strings.TrimSpace(spec.CloudServerID) == "" {
		return "", safeMessageError{message: "该合片请求不需要云端任务"}
	}
	jobID := newID("ccj")
	timestamp := now()
	nowTime, parseErr := time.Parse(time.RFC3339, timestamp)
	if parseErr != nil {
		nowTime = time.Now().UTC()
	}
	canvasComposeStartMu.Lock()
	_ = repository.FailStaleUserCanvasComposeJobs(user.ID, nowTime.Add(-canvasComposeJobTimeout-time.Minute).Format(time.RFC3339), canvasComposeStaleJobMessage, timestamp)
	runningCount, err := repository.CountRunningCanvasComposeJobs(user.ID)
	if err != nil {
		canvasComposeStartMu.Unlock()
		return "", err
	}
	if runningCount >= canvasComposeMaxRunningJobsPerUser {
		canvasComposeStartMu.Unlock()
		return "", safeMessageError{message: canvasComposeJobBusyMessage}
	}
	recentCount, err := repository.CountUserCanvasComposeJobsSince(user.ID, nowTime.Add(-canvasComposeCreateWindow).Format(time.RFC3339))
	if err != nil {
		canvasComposeStartMu.Unlock()
		return "", err
	}
	if recentCount >= canvasComposeMaxCreatesPerUserPerWindow {
		canvasComposeStartMu.Unlock()
		return "", safeMessageError{message: canvasComposeJobRateLimitedMessage}
	}
	job := model.CanvasComposeJob{
		ID:             jobID,
		UserID:         user.ID,
		OrganizationID: user.OrganizationID,
		Status:         "running",
		CreatedAt:      timestamp,
		UpdatedAt:      timestamp,
	}
	if err := repository.CreateCanvasComposeJob(job); err != nil {
		canvasComposeStartMu.Unlock()
		return "", err
	}
	canvasComposeStartMu.Unlock()
	_ = repository.PruneUserCanvasComposeJobs(user.ID, nowTime.Add(-canvasComposeJobTTL).Format(time.RFC3339))
	go runCanvasComposeJob(user, jobID, spec)
	return jobID, nil
}

func GetCanvasComposeJob(user model.AuthUser, jobID string) (CanvasComposeJobState, error) {
	if user.ID == "" || user.Role == model.UserRoleGuest {
		return CanvasComposeJobState{}, safeMessageError{message: "请先登录账号"}
	}
	item, exists, err := repository.GetCanvasComposeJob(user.ID, strings.TrimSpace(jobID))
	if err != nil {
		return CanvasComposeJobState{}, err
	}
	if !exists {
		return CanvasComposeJobState{}, safeMessageError{message: "合片任务不存在或已过期，请重新发起合片"}
	}
	if item.Status == "running" {
		if created, parseErr := time.Parse(time.RFC3339, item.CreatedAt); parseErr == nil && time.Since(created) > canvasComposeJobTimeout+time.Minute {
			_ = repository.FailCanvasComposeJob(item.ID, canvasComposeStaleJobMessage, now())
			return CanvasComposeJobState{Status: "failed", Error: canvasComposeStaleJobMessage}, nil
		}
		return CanvasComposeJobState{Status: "running"}, nil
	}
	if item.Status == "success" {
		var result CanvasComposeResult
		if err := json.Unmarshal([]byte(item.ResultJSON), &result); err != nil || result.StorageKey == "" {
			return CanvasComposeJobState{Status: "failed", Error: "云端合片结果读取失败，请重新发起合片"}, nil
		}
		return CanvasComposeJobState{Status: "success", Result: &result}, nil
	}
	message := strings.TrimSpace(item.ErrorMessage)
	if message == "" {
		message = "云端合片失败，请稍后重试"
	}
	return CanvasComposeJobState{Status: "failed", Error: truncateMCPText(message, 240)}, nil
}

// StartCanvasComposeJobRecovery 在服务启动时把上次进程残留的运行中任务标记为失败，避免前端一直轮询。
func StartCanvasComposeJobRecovery() {
	if err := repository.FailInterruptedCanvasComposeJobs("服务重启导致云端合片中断，请重新发起合片", now()); err != nil {
		log.Printf("canvas compose job recovery skipped: %v", err)
	}
}
