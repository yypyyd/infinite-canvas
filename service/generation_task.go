package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/yypyyd/infinite-canvas/model"
	"github.com/yypyyd/infinite-canvas/repository"
)

const (
	defaultAPIKeyConcurrency = 3
	defaultWebConcurrency    = 5
	maxUserConcurrency       = 1000
)

var ErrGenerationTaskNotRunning = repository.ErrGenerationTaskNotRunning

// apiKeyTaskLocks serializes the running-count check and task insert per user.
// It only covers one API process; separate API instances do not share it.
var apiKeyTaskLocks sync.Map

var (
	generationTaskWaitersMu sync.Mutex
	generationTaskWaiters   = map[string]map[chan struct{}]struct{}{}
)

func subscribeGenerationTask(requestID string) (<-chan struct{}, func()) {
	requestID = strings.TrimSpace(requestID)
	ch := make(chan struct{}, 1)
	if requestID == "" {
		return ch, func() {}
	}
	generationTaskWaitersMu.Lock()
	set := generationTaskWaiters[requestID]
	if set == nil {
		set = map[chan struct{}]struct{}{}
		generationTaskWaiters[requestID] = set
	}
	set[ch] = struct{}{}
	generationTaskWaitersMu.Unlock()
	return ch, func() {
		generationTaskWaitersMu.Lock()
		if set := generationTaskWaiters[requestID]; set != nil {
			delete(set, ch)
			if len(set) == 0 {
				delete(generationTaskWaiters, requestID)
			}
		}
		generationTaskWaitersMu.Unlock()
	}
}

func notifyGenerationTask(requestID string) {
	requestID = strings.TrimSpace(requestID)
	if requestID == "" {
		return
	}
	generationTaskWaitersMu.Lock()
	for ch := range generationTaskWaiters[requestID] {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
	generationTaskWaitersMu.Unlock()
}

type GenerationTaskInput struct {
	UserID          string
	OrganizationID  string
	RequestID       string
	APIKeyID        string
	BatchJobID      string
	BatchItemID     string
	Model           string
	UpstreamModel   string
	ChannelName     string
	ChannelID       string
	Path            string
	Modality        string
	Operation       string
	ResolutionTier  string
	Quantity        int
	Credits         int
	PricingSnapshot model.PricingSnapshot
}

func AdminGeneratedMedia(id string) (model.UserFile, error) {
	return repository.GetAdminGeneratedMedia(id)
}

func ListAdminGenerationActivity(ctx context.Context, q model.Query) (model.AdminGenerationActivityList, error) {
	result, err := repository.ListAdminGenerationActivity(q)
	if err != nil {
		return result, err
	}
	var tasks []*model.GenerationTask
	for _, item := range result.Items {
		if item.Task != nil {
			tasks = append(tasks, item.Task)
		}
	}
	attachPoolAccounts(ctx, tasks)
	return result, nil
}

func ListGenerationTasks(q model.Query) (model.GenerationTaskList, error) {
	items, total, err := repository.ListGenerationTasks(q)
	if err != nil {
		return model.GenerationTaskList{}, err
	}
	tasks := make([]*model.GenerationTask, len(items))
	for i := range items {
		tasks[i] = &items[i]
	}
	attachPoolAccounts(context.Background(), tasks)
	return model.GenerationTaskList{Items: items, Total: int(total)}, nil
}

func ListUserGenerationTasks(organizationID string, userID string, q model.Query) (model.GenerationTaskList, error) {
	items, total, err := repository.ListUserGenerationTasks(organizationID, userID, q)
	if err != nil {
		return model.GenerationTaskList{}, err
	}
	return model.GenerationTaskList{Items: items, Total: int(total)}, nil
}

func RecoverGenerationTask(organizationID, userID, requestID string) (model.GenerationTaskRecovery, error) {
	requestID = strings.TrimSpace(requestID)
	if requestID == "" {
		return model.GenerationTaskRecovery{}, safeMessageError{message: "请求编号不能为空"}
	}
	task, exists, err := repository.GetGenerationTaskByRequest(organizationID, userID, requestID)
	if err != nil {
		return model.GenerationTaskRecovery{}, err
	}
	if !exists {
		return model.GenerationTaskRecovery{}, safeMessageError{message: "生成任务不存在"}
	}
	result := model.GenerationTaskRecovery{
		RequestID: task.RequestID, Model: task.Model, Modality: task.Modality, Path: task.Path,
		Status: task.Status, UpstreamTaskID: task.UpstreamTaskID, ErrorMessage: task.ErrorMessage,
		StorageKeys: task.StorageKeys,
		CreatedAt:   task.CreatedAt, UpdatedAt: task.UpdatedAt,
	}
	if json.Valid([]byte(task.ResultJSON)) {
		result.Result = refreshRecoveredImageURLs(model.AuthUser{ID: userID, OrganizationID: organizationID}, task)
	}
	return result, nil
}

func refreshRecoveredImageURLs(user model.AuthUser, task model.GenerationTask) json.RawMessage {
	result := json.RawMessage(task.ResultJSON)
	if task.Modality != "image" || len(task.StorageKeys) == 0 {
		return result
	}
	var payload map[string]any
	if json.Unmarshal(result, &payload) != nil {
		return result
	}
	items, ok := payload["data"].([]any)
	if !ok {
		return result
	}
	changed := false
	for _, raw := range items {
		item, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		storageKey, _ := item["storage_key"].(string)
		if strings.TrimSpace(storageKey) == "" {
			continue
		}
		if encoded, _ := item["b64_json"].(string); strings.TrimSpace(encoded) != "" {
			if _, hasURL := item["url"]; hasURL {
				delete(item, "url")
				changed = true
			}
			continue
		}
		if fileURL, ok := UserWorkspaceFileURL(user, storageKey, ""); ok {
			item["url"] = fileURL
			changed = true
		}
	}
	if !changed {
		return result
	}
	refreshed, err := json.Marshal(payload)
	if err != nil {
		return result
	}
	return refreshed
}

func UserGenerationTaskByRequest(organizationID, userID, requestID string) (model.GenerationTask, error) {
	task, exists, err := repository.GetGenerationTaskByRequest(organizationID, userID, strings.TrimSpace(requestID))
	if err != nil {
		return model.GenerationTask{}, err
	}
	if !exists {
		return model.GenerationTask{}, safeMessageError{message: "生成任务不存在"}
	}
	return task, nil
}

func UserGenerationTaskByUpstreamID(organizationID, userID, upstreamTaskID string) (model.GenerationTask, bool, error) {
	return repository.GetGenerationTaskByUpstreamID(organizationID, userID, strings.TrimSpace(upstreamTaskID))
}

func AcknowledgeGenerationTaskRecoveries(organizationID, userID string, requestIDs []string) error {
	unique := make([]string, 0, len(requestIDs))
	seen := map[string]bool{}
	for _, requestID := range requestIDs {
		requestID = strings.TrimSpace(requestID)
		if requestID == "" || seen[requestID] {
			continue
		}
		if len(requestID) > 191 || len(unique) >= 50 {
			return safeMessageError{message: "恢复确认参数无效"}
		}
		seen[requestID] = true
		unique = append(unique, requestID)
	}
	if len(unique) == 0 {
		return nil
	}
	return repository.ClearGenerationTaskRecoveryResults(organizationID, userID, unique, now())
}

// BeginGenerationTask is the sole debit entry for interactive, batch-item, agent,
// and protocol generation. Callers must supply Credits + PricingSnapshot from
// PricingResolver (EstimateGenerationPricing). Do not charge CreditLog elsewhere.
func BeginGenerationTask(input GenerationTaskInput) (model.GenerationTask, error) {
	nowText := now()
	creditSource := model.CreditSourcePersonal
	organization, exists, err := repository.GetOrganization(input.OrganizationID)
	if err != nil {
		return model.GenerationTask{}, err
	}
	if !exists || organization.Status != "active" {
		return model.GenerationTask{}, safeMessageError{message: "企业不存在或已停用"}
	}
	if organization.CreditMode == model.OrganizationCreditModeShared {
		creditSource = model.CreditSourceOrganization
	}
	input.RequestID = strings.TrimSpace(input.RequestID)
	if len(input.RequestID) > 191 {
		return model.GenerationTask{}, safeMessageError{message: "请求编号过长"}
	}
	if input.RequestID == "" {
		input.RequestID = newID("request")
	}
	if (input.Modality == "image" || input.Modality == "video") && input.BatchJobID == "" && !IsUserTextModelID(input.Model) {
		viaAPIKey := input.APIKeyID != ""
		lockKey := input.UserID + ":web"
		if viaAPIKey {
			lockKey = input.UserID + ":api_key"
		}
		value, _ := apiKeyTaskLocks.LoadOrStore(lockKey, &sync.Mutex{})
		lock := value.(*sync.Mutex)
		lock.Lock()
		defer lock.Unlock()
		if err := checkUserGenerationConcurrency(input.UserID, viaAPIKey); err != nil {
			return model.GenerationTask{}, err
		}
	}
	task := model.GenerationTask{
		ID:              newID("task"),
		UserID:          input.UserID,
		OrganizationID:  input.OrganizationID,
		RequestID:       input.RequestID,
		APIKeyID:        input.APIKeyID,
		BatchJobID:      strings.TrimSpace(input.BatchJobID),
		BatchItemID:     strings.TrimSpace(input.BatchItemID),
		Model:           input.Model,
		UpstreamModel:   input.UpstreamModel,
		ChannelName:     input.ChannelName,
		ChannelID:       input.ChannelID,
		Path:            input.Path,
		Modality:        input.Modality,
		Operation:       input.Operation,
		ResolutionTier:  input.ResolutionTier,
		Quantity:        input.Quantity,
		Credits:         input.Credits,
		PricingSnapshot: input.PricingSnapshot,
		CreditSource:    creditSource,
		Status:          model.GenerationTaskStatusRunning,
		CreatedAt:       nowText,
		UpdatedAt:       nowText,
	}
	var log *model.CreditLog
	if input.Credits > 0 {
		log = &model.CreditLog{ID: newID("credit"), UserID: input.UserID, OrganizationID: input.OrganizationID, CreditSource: creditSource, Type: model.CreditLogTypeAIConsume, Amount: -input.Credits, Remark: "调用模型 " + input.Model, Extra: generationTaskCreditExtra(input.Model, input.Path, input.PricingSnapshot), CreatedAt: nowText}
	}
	if task.BatchJobID != "" || task.BatchItemID != "" {
		if task.BatchJobID == "" || task.BatchItemID == "" {
			return task, safeMessageError{message: "批量任务扣费关联无效"}
		}
		task, err = repository.CreateBatchGenerationTaskWithCharge(task, log)
	} else {
		task, err = repository.CreateGenerationTaskWithCharge(task, log, agentGenerationRunID(input.RequestID))
	}
	if errors.Is(err, repository.ErrAgentCreditBudgetExceeded) {
		_ = repository.MarkAgentRunBudgetReason(input.OrganizationID, input.UserID, agentGenerationRunID(input.RequestID), "credits", nowText)
		return task, safeMessageError{message: "本次调用将超出助手算力预算，已停止且未扣费"}
	}
	if errors.Is(err, repository.ErrAgentRunNotActive) {
		return task, safeMessageError{message: "助手运行已结束，未发起新的付费请求"}
	}
	if errors.Is(err, repository.ErrInsufficientUserCredits) {
		return task, safeMessageError{message: "个人算力余额不足"}
	}
	if errors.Is(err, repository.ErrInsufficientOrganizationCredits) {
		return task, safeMessageError{message: "企业共享算力余额不足"}
	}
	if errors.Is(err, repository.ErrOrganizationCreditBudgetExceeded) {
		return task, safeMessageError{message: "企业本月算力预算不足"}
	}
	if errors.Is(err, repository.ErrGenerationTaskRequestConflict) {
		return task, safeMessageError{message: "请求已提交，请勿重复操作"}
	}
	return task, err
}

func checkUserGenerationConcurrency(userID string, viaAPIKey bool) error {
	settings, err := repository.GetSettings()
	if err != nil {
		return err
	}
	api := normalizePublicSetting(settings.Public).API
	var user *model.User
	if saved, ok, getErr := repository.GetUserByID(strings.TrimSpace(userID)); getErr != nil {
		return getErr
	} else if ok {
		user = &saved
	}
	var limit int
	if viaAPIKey {
		if user != nil && user.APIKeyConcurrency != nil {
			limit = clampConcurrency(*user.APIKeyConcurrency)
		} else {
			limit = apiKeyConcurrency(api)
		}
	} else {
		if user != nil && user.WebConcurrency != nil {
			limit = clampConcurrency(*user.WebConcurrency)
		} else {
			limit = webConcurrency(api)
		}
	}
	if limit <= 0 {
		return nil
	}
	running, err := repository.CountRunningUserGenerationTasks(userID, viaAPIKey)
	if err != nil {
		return err
	}
	if running >= int64(limit) {
		if viaAPIKey {
			return safeMessageError{message: fmt.Sprintf("API Key 并发已达上限：当前账号最多同时进行 %d 个生图/视频任务，请等待已有任务完成后再试", limit)}
		}
		return safeMessageError{message: fmt.Sprintf("并发已达上限：当前账号网页端最多同时进行 %d 个生图/视频任务，请等待已有任务完成后再试", limit)}
	}
	return nil
}

func clampConcurrency(limit int) int {
	if limit < 0 {
		return 0
	}
	if limit > maxUserConcurrency {
		return maxUserConcurrency
	}
	return limit
}

func apiKeyConcurrency(setting model.PublicAPISetting) int {
	if setting.KeyConcurrency <= 0 {
		return defaultAPIKeyConcurrency
	}
	return clampConcurrency(setting.KeyConcurrency)
}

func webConcurrency(setting model.PublicAPISetting) int {
	if setting.WebConcurrency == nil {
		return defaultWebConcurrency
	}
	return clampConcurrency(*setting.WebConcurrency)
}

// FinishGenerationTask is the sole refund point for generation tasks. Failed
// status refunds exactly once via FailGenerationTaskAndRefund. Success completes
// without a second debit. Late pool delivery after refund uses AILateRecharge
// (DeliverLateAndRecharge), never a duplicate Finish refund.
func FinishGenerationTask(task model.GenerationTask, status model.GenerationTaskStatus, errMessage string) error {
	if task.ID == "" {
		return nil
	}
	task.ErrorMessage = errMessage
	task.UpdatedAt = now()
	if startedAt, err := time.Parse(time.RFC3339, task.CreatedAt); err == nil {
		task.DurationMs = time.Since(startedAt).Milliseconds()
	}
	if status == model.GenerationTaskStatusFailed {
		var log *model.CreditLog
		if task.Credits > 0 {
			log = &model.CreditLog{ID: newID("credit"), UserID: task.UserID, OrganizationID: task.OrganizationID, CreditSource: task.CreditSource, Type: model.CreditLogTypeAIRefund, Amount: task.Credits, Remark: "模型调用失败返还 " + task.Model, Extra: generationTaskCreditExtra(task.Model, task.Path, task.PricingSnapshot), CreatedAt: task.UpdatedAt}
		}
		err := retryGenerationTaskWrite(func() error {
			_, err := repository.FailGenerationTaskAndRefund(task, log)
			return err
		})
		if err == nil {
			notifyGenerationTask(task.RequestID)
		}
		return err
	}
	err := retryGenerationTaskWrite(func() error { return repository.CompleteGenerationTask(task) })
	if err == nil {
		notifyGenerationTask(task.RequestID)
	}
	return err
}

func generationTaskCreditExtra(modelName string, path string, snapshot model.PricingSnapshot) string {
	extra := map[string]any{"model": modelName, "path": path}
	if snapshot.Source != "" {
		extra["pricingSource"] = snapshot.Source
		extra["effectiveRatio"] = snapshot.EffectiveRatio
	}
	if snapshot.Channel != "" {
		extra["channel"] = snapshot.Channel
	}
	if snapshot.ChannelRatio != nil {
		extra["channelRatio"] = *snapshot.ChannelRatio
	}
	value, _ := json.Marshal(extra)
	return string(value)
}

// UpdateGenerationTaskChannelRef persists both channel id and display name.
func UpdateGenerationTaskChannelRef(task *model.GenerationTask, channelID, channelName, upstreamModel string) error {
	updatedAt := now()
	err := retryGenerationTaskWrite(func() error {
		return repository.UpdateRunningGenerationTaskChannelRef(task.ID, channelID, channelName, upstreamModel, updatedAt)
	})
	if err == nil {
		if channelID != "" {
			task.ChannelID = channelID
		}
		task.ChannelName = channelName
		task.UpstreamModel = upstreamModel
		task.UpdatedAt = updatedAt
	}
	return err
}

func UpdateGenerationTaskRecovery(task *model.GenerationTask, upstreamTaskID string, result []byte, storageKeys []string) error {
	if task == nil || task.ID == "" {
		return nil
	}
	updatedAt := now()
	err := retryGenerationTaskWrite(func() error {
		return repository.UpdateGenerationTaskRecovery(task.ID, strings.TrimSpace(upstreamTaskID), string(result), storageKeys, updatedAt, task.ReconcileLeaseToken)
	})
	if err == nil {
		task.UpstreamTaskID = strings.TrimSpace(upstreamTaskID)
		task.ResultJSON = string(result)
		task.StorageKeys = storageKeys
		task.UpdatedAt = updatedAt
	}
	return err
}

func retryGenerationTaskWrite(operation func() error) error {
	var err error
	for attempt := 0; attempt < 4; attempt++ {
		err = operation()
		if !isGenerationTaskWriteConflict(err) || attempt == 3 {
			return err
		}
		time.Sleep(time.Duration(attempt+1) * 100 * time.Millisecond)
	}
	return err
}

func isGenerationTaskWriteConflict(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "database is locked") || strings.Contains(message, "database table is locked") || strings.Contains(message, "sqlite_busy") || strings.Contains(message, "sqlite_locked")
}

func AdminDashboard() (model.AdminDashboard, error) {
	current := time.Now().In(repository.DashboardLocation())
	today := time.Date(current.Year(), current.Month(), current.Day(), 0, 0, 0, 0, current.Location())
	sinceToday := today.UTC().Format(timestampLayout)
	registrations, err := repository.CountUsersSince(sinceToday)
	if err != nil {
		return model.AdminDashboard{}, err
	}
	activeUsers, err := repository.CountActiveUsersSince(sinceToday)
	if err != nil {
		return model.AdminDashboard{}, err
	}
	consumedCredits, err := repository.SumConsumedCreditsSince(sinceToday)
	if err != nil {
		return model.AdminDashboard{}, err
	}
	rechargedCredits, err := repository.SumRechargeCreditsSince(sinceToday)
	if err != nil {
		return model.AdminDashboard{}, err
	}
	rows, err := repository.ListDashboardTaskRowsSince(sinceToday)
	if err != nil {
		return model.AdminDashboard{}, err
	}
	hourly, daily, statuses, modalities, topModels, channelErrors := aggregateDashboardSeries(rows, today, 1)
	todayTasks := int64(0)
	todayFailed := int64(0)
	for _, point := range hourly {
		todayTasks += point.Tasks
		todayFailed += point.Failed
	}
	failureRate := int64(0)
	if todayTasks > 0 {
		failureRate = todayFailed * 100 / todayTasks
	}
	recentTasks, err := repository.RecentGenerationTasksSince(sinceToday, 8)
	if err != nil {
		return model.AdminDashboard{}, err
	}
	return model.AdminDashboard{
		GeneratedAt: now(),
		Metrics: []model.DashboardMetric{
			{Key: "registrations", Label: "今日注册", Value: registrations},
			{Key: "activeUsers", Label: "今日活跃", Value: activeUsers},
			{Key: "tasks", Label: "今日生成", Value: todayTasks},
			{Key: "consumedCredits", Label: "算力消耗", Value: consumedCredits},
			{Key: "failureRate", Label: "失败率", Value: failureRate},
			{Key: "rechargedCredits", Label: "兑换充值", Value: rechargedCredits},
		},
		Hourly:        hourly,
		Daily:         daily,
		Statuses:      statuses,
		Modalities:    modalities,
		RecentTasks:   recentTasks,
		TopModels:     topModels,
		ChannelErrors: channelErrors,
	}, nil
}

func aggregateDashboardSeries(rows []repository.DashboardTaskRow, today time.Time, days int) ([]model.DashboardSeriesPoint, []model.DashboardSeriesPoint, []model.DashboardNameValue, []model.DashboardNameValue, []model.DashboardNameValue, []model.DashboardNameValue) {
	periodStart := today.AddDate(0, 0, -(days - 1))
	todayEnd := today.AddDate(0, 0, 1)
	hourly := make([]model.DashboardSeriesPoint, 24)
	for hour := 0; hour < 24; hour++ {
		hourly[hour] = model.DashboardSeriesPoint{Label: fmt.Sprintf("%02d:00", hour)}
	}
	daily := make([]model.DashboardSeriesPoint, days)
	for index := 0; index < days; index++ {
		daily[index] = model.DashboardSeriesPoint{Label: periodStart.AddDate(0, 0, index).Format("01-02")}
	}
	statusCounts := map[model.GenerationTaskStatus]int64{
		model.GenerationTaskStatusSuccess: 0,
		model.GenerationTaskStatusFailed:  0,
		model.GenerationTaskStatusRunning: 0,
	}
	modalityCounts := map[string]int64{"image": 0, "video": 0, "text": 0, "audio": 0}
	modelCounts := map[string]int64{}
	channelFails := map[string]int64{}
	for _, row := range rows {
		parsed, ok := parseDashboardTime(row.CreatedAt)
		if !ok {
			continue
		}
		local := parsed.In(today.Location())
		dayIndex := int(local.Sub(periodStart).Hours() / 24)
		if !local.Before(periodStart) && dayIndex < days {
			applySeriesPoint(&daily[dayIndex], row)
			statusCounts[row.Status]++
			if _, exists := modalityCounts[row.Modality]; exists {
				modalityCounts[row.Modality]++
			}
			if row.Model != "" {
				modelCounts[row.Model]++
			}
			if row.Status == model.GenerationTaskStatusFailed && row.ChannelName != "" {
				channelFails[row.ChannelName]++
			}
		}
		if !local.Before(today) && local.Before(todayEnd) {
			applySeriesPoint(&hourly[local.Hour()], row)
		}
	}
	return hourly, daily,
		[]model.DashboardNameValue{
			{Name: "成功", Value: statusCounts[model.GenerationTaskStatusSuccess]},
			{Name: "失败", Value: statusCounts[model.GenerationTaskStatusFailed]},
			{Name: "运行中", Value: statusCounts[model.GenerationTaskStatusRunning]},
		},
		[]model.DashboardNameValue{
			{Name: "图片", Value: modalityCounts["image"]},
			{Name: "视频", Value: modalityCounts["video"]},
			{Name: "文本", Value: modalityCounts["text"]},
			{Name: "音频", Value: modalityCounts["audio"]},
		},
		topNameValues(modelCounts, 8),
		topNameValues(channelFails, 8)
}

func applySeriesPoint(point *model.DashboardSeriesPoint, row repository.DashboardTaskRow) {
	point.Tasks++
	point.Credits += int64(row.Credits)
	switch row.Status {
	case model.GenerationTaskStatusSuccess:
		point.Success++
	case model.GenerationTaskStatusFailed:
		point.Failed++
	}
}

func parseDashboardTime(value string) (time.Time, bool) {
	for _, layout := range []string{"2006-01-02T15:04:05.000000000Z", time.RFC3339Nano, time.RFC3339} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

func topNameValues(counts map[string]int64, limit int) []model.DashboardNameValue {
	items := make([]model.DashboardNameValue, 0, len(counts))
	for name, value := range counts {
		items = append(items, model.DashboardNameValue{Name: name, Value: value})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Value > items[j].Value })
	if len(items) > limit {
		return items[:limit]
	}
	return items
}
