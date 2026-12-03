package repository

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/yypyyd/infinite-canvas/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrInsufficientUserCredits          = errors.New("insufficient user credits")
	ErrInsufficientOrganizationCredits  = errors.New("insufficient organization credits")
	ErrOrganizationCreditBudgetExceeded = errors.New("organization credit budget exceeded")
	ErrGenerationTaskRequestConflict    = errors.New("generation task request conflict")
	ErrAgentCreditBudgetExceeded        = errors.New("agent credit budget exceeded")
	ErrAgentRunNotActive                = errors.New("agent run is no longer active")
)

// The archive writer also stores upstream reference images in generated/. Only expose outputs.
func generatedImageFiles(db *gorm.DB) *gorm.DB {
	return db.Model(&model.UserFile{}).Where("user_files.mime_type IN ?", []string{"image/png", "image/jpeg", "image/webp", "image/gif", "image/avif"}).
		Where("(user_files.object_key LIKE ? AND user_files.storage_key LIKE ? AND user_files.storage_key NOT LIKE ?) OR (user_files.object_key LIKE ? AND user_files.storage_key LIKE ?)",
			"organizations/%/generated/%", "image:generated-%", "%-reference-%", "organizations/%/batch-results/%", "image:batch-result-%")
}

func ListAdminGeneratedImages(q model.Query) (model.AdminGeneratedImageList, error) {
	var result model.AdminGeneratedImageList
	db, err := DB()
	if err != nil {
		return result, err
	}
	q.Normalize()
	tx := generatedImageFiles(db).Joins("LEFT JOIN users ON users.id = user_files.user_id")
	if keyword := strings.TrimSpace(q.Keyword); keyword != "" {
		if number := searchUserNumber(keyword); number >= 0 {
			tx = tx.Where("users.public_id = ? OR users.username = ?", number, keyword)
		} else {
			tx = tx.Where("users.username LIKE ?", "%"+keyword+"%")
		}
	}
	if err := tx.Count(&result.Total).Error; err != nil {
		return result, err
	}
	err = tx.Select("user_files.id, user_files.created_at, users.username, users.public_id AS public_user_id").Order("user_files.created_at DESC, user_files.id DESC").Offset(q.Offset()).Limit(q.PageSize).Scan(&result.Items).Error
	return result, err
}

func GetAdminGeneratedImage(id string) (model.UserFile, error) {
	db, err := DB()
	if err != nil {
		return model.UserFile{}, err
	}
	var file model.UserFile
	err = generatedImageFiles(db).Select("organization_id, storage_key").Where("user_files.id = ?", id).Take(&file).Error
	return file, err
}

func ListGenerationTasks(q model.Query) ([]model.GenerationTask, int64, error) {
	db, err := DB()
	if err != nil {
		return nil, 0, err
	}
	q.Normalize()
	tx := applyGenerationTaskFilters(db.Model(&model.GenerationTask{}), q)
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var items []model.GenerationTask
	err = tx.Select("generation_tasks.*, (SELECT public_id FROM users WHERE users.id = generation_tasks.user_id) AS public_user_id").Order("created_at desc").Offset(q.Offset()).Limit(q.PageSize).Find(&items).Error
	return items, total, err
}

func ListUserGenerationTasks(organizationID string, userID string, q model.Query) ([]model.GenerationTask, int64, error) {
	db, err := DB()
	if err != nil {
		return nil, 0, err
	}
	q.Normalize()
	tx := applyGenerationTaskFilters(db.Model(&model.GenerationTask{}).Where("organization_id = ? AND user_id = ?", organizationID, userID), q)
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var items []model.GenerationTask
	err = tx.Order("created_at desc").Offset(q.Offset()).Limit(q.PageSize).Find(&items).Error
	return items, total, err
}

func CreateGenerationTaskWithCharge(task model.GenerationTask, log *model.CreditLog, agentRunIDs ...string) (model.GenerationTask, error) {
	db, err := DB()
	if err != nil {
		return task, err
	}
	err = transactionWithSQLiteRetry(db, func(tx *gorm.DB) error {
		if len(agentRunIDs) > 0 && agentRunIDs[0] != "" {
			var run model.AgentRun
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("organization_id = ? AND user_id = ? AND id = ?", task.OrganizationID, task.UserID, agentRunIDs[0]).First(&run).Error; err != nil {
				return err
			}
			if run.Status != model.AgentRunStatusRunning && run.Status != model.AgentRunStatusWaitingTool {
				return ErrAgentRunNotActive
			}
			var spent int
			if err := agentRunCreditQuery(tx, run.OrganizationID, run.UserID, run.ID).Select("COALESCE(SUM(credits), 0)").Scan(&spent).Error; err != nil {
				return err
			}
			if spent+task.Credits > run.MaxCredits {
				return ErrAgentCreditBudgetExceeded
			}
		}
		if err := tx.Create(&task).Error; err != nil {
			return err
		}
		if task.Credits <= 0 {
			return nil
		}
		if task.CreditSource == model.CreditSourceOrganization {
			var organization model.Organization
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND status = ?", task.OrganizationID, "active").First(&organization).Error; err != nil {
				return err
			}
			budgetMonth := creditBudgetMonth(task.CreatedAt)
			if organization.CreditBudgetMonth != budgetMonth {
				if err := tx.Model(&model.Organization{}).Where("id = ?", organization.ID).Updates(map[string]any{"monthly_credits_used": 0, "credit_budget_month": budgetMonth}).Error; err != nil {
					return err
				}
				organization.MonthlyCreditsUsed, organization.CreditBudgetMonth = 0, budgetMonth
			}
			if organization.Credits-organization.ReservedCredits < task.Credits {
				return ErrInsufficientOrganizationCredits
			}
			if organization.MonthlyCreditBudget > 0 && organization.MonthlyCreditsUsed+organization.ReservedCredits+task.Credits > organization.MonthlyCreditBudget {
				return ErrOrganizationCreditBudgetExceeded
			}
			result := tx.Model(&model.Organization{}).Where("id = ? AND credits - reserved_credits >= ? AND (monthly_credit_budget = 0 OR monthly_credits_used + reserved_credits + ? <= monthly_credit_budget)", organization.ID, task.Credits, task.Credits).Updates(map[string]any{
				"credits": gorm.Expr("credits - ?", task.Credits), "monthly_credits_used": gorm.Expr("monthly_credits_used + ?", task.Credits), "updated_at": task.UpdatedAt,
			})
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return ErrOrganizationCreditBudgetExceeded
			}
			organization.Credits -= task.Credits
			log.RelatedID, log.OrganizationID, log.CreditSource, log.Balance = task.ID, task.OrganizationID, model.CreditSourceOrganization, organization.Credits
			return tx.Create(log).Error
		}
		result := tx.Model(&model.User{}).Where("id = ? AND credits - reserved_credits >= ?", task.UserID, task.Credits).Updates(map[string]any{
			"credits":    gorm.Expr("credits - ?", task.Credits),
			"updated_at": task.UpdatedAt,
		})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrInsufficientUserCredits
		}
		var user model.User
		if err := tx.First(&user, "id = ?", task.UserID).Error; err != nil {
			return err
		}
		log.RelatedID = task.ID
		log.OrganizationID = task.OrganizationID
		log.CreditSource = model.CreditSourcePersonal
		log.Balance = user.Credits
		return tx.Create(log).Error
	})
	if err != nil && task.RequestID != "" {
		var total int64
		if countErr := db.Model(&model.GenerationTask{}).Where("organization_id = ? AND user_id = ? AND request_id = ?", task.OrganizationID, task.UserID, task.RequestID).Count(&total).Error; countErr == nil && total > 0 {
			err = ErrGenerationTaskRequestConflict
		}
	}
	return task, err
}

func CreateBatchGenerationTaskWithCharge(task model.GenerationTask, log *model.CreditLog) (model.GenerationTask, error) {
	db, err := DB()
	if err != nil {
		return task, err
	}
	err = db.Transaction(func(tx *gorm.DB) error {
		var existing model.GenerationTask
		if err := tx.Where("organization_id = ? AND user_id = ? AND request_id = ?", task.OrganizationID, task.UserID, task.RequestID).First(&existing).Error; err == nil {
			return ErrGenerationTaskRequestConflict
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		var job model.BatchProductionJob
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("organization_id = ? AND id = ? AND created_by = ? AND status NOT IN ?", task.OrganizationID, task.BatchJobID, task.UserID, []model.BatchProductionStatus{model.BatchProductionStatusCompleted, model.BatchProductionStatusCancelled}).First(&job).Error; err != nil {
			return err
		}
		if err := tx.Where("organization_id = ? AND job_id = ? AND id = ? AND estimated_credits = ?", task.OrganizationID, task.BatchJobID, task.BatchItemID, task.Credits).First(&model.BatchProductionItem{}).Error; err != nil {
			return err
		}
		if err := tx.Where("organization_id = ? AND user_id = ? AND request_id = ?", task.OrganizationID, task.UserID, task.RequestID).First(&existing).Error; err == nil {
			return ErrGenerationTaskRequestConflict
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		task.CreditSource = job.CreditSource
		if log != nil {
			log.CreditSource = job.CreditSource
		}
		if task.Credits < 0 || job.ReservedCredits-job.SettledCredits < task.Credits {
			return errors.New("batch production reserved credits are insufficient")
		}
		if task.CreditSource == model.CreditSourceOrganization {
			var organization model.Organization
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND status = ?", task.OrganizationID, "active").First(&organization).Error; err != nil {
				return err
			}
			budgetMonth := creditBudgetMonth(task.CreatedAt)
			if organization.CreditBudgetMonth != budgetMonth {
				if err := tx.Model(&model.Organization{}).Where("id = ?", organization.ID).Updates(map[string]any{"monthly_credits_used": 0, "credit_budget_month": budgetMonth}).Error; err != nil {
					return err
				}
				organization.MonthlyCreditsUsed, organization.CreditBudgetMonth = 0, budgetMonth
			}
			if organization.Credits < task.Credits || organization.ReservedCredits < task.Credits {
				return ErrInsufficientOrganizationCredits
			}
			if organization.MonthlyCreditBudget > 0 && organization.MonthlyCreditsUsed+organization.ReservedCredits > organization.MonthlyCreditBudget {
				return ErrOrganizationCreditBudgetExceeded
			}
			result := tx.Model(&model.Organization{}).Where("id = ? AND credits >= ? AND reserved_credits >= ? AND (monthly_credit_budget = 0 OR monthly_credits_used + reserved_credits <= monthly_credit_budget)", organization.ID, task.Credits, task.Credits).Updates(map[string]any{"credits": gorm.Expr("credits - ?", task.Credits), "reserved_credits": gorm.Expr("reserved_credits - ?", task.Credits), "monthly_credits_used": gorm.Expr("monthly_credits_used + ?", task.Credits), "updated_at": task.UpdatedAt})
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return ErrOrganizationCreditBudgetExceeded
			}
			if log != nil {
				log.RelatedID, log.OrganizationID, log.CreditSource, log.Balance = task.ID, task.OrganizationID, model.CreditSourceOrganization, organization.Credits-task.Credits
			}
		} else if task.CreditSource == model.CreditSourcePersonal {
			var user model.User
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", task.UserID).First(&user).Error; err != nil {
				return err
			}
			if user.Credits < task.Credits || user.ReservedCredits < task.Credits {
				return ErrInsufficientUserCredits
			}
			result := tx.Model(&model.User{}).Where("id = ? AND credits >= ? AND reserved_credits >= ?", user.ID, task.Credits, task.Credits).Updates(map[string]any{"credits": gorm.Expr("credits - ?", task.Credits), "reserved_credits": gorm.Expr("reserved_credits - ?", task.Credits), "updated_at": task.UpdatedAt})
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return ErrInsufficientUserCredits
			}
			if log != nil {
				log.RelatedID, log.OrganizationID, log.CreditSource, log.Balance = task.ID, task.OrganizationID, model.CreditSourcePersonal, user.Credits-task.Credits
			}
		} else {
			return errors.New("batch production credit source is invalid")
		}
		result := tx.Model(&model.BatchProductionJob{}).Where("organization_id = ? AND id = ? AND settled_credits + ? <= reserved_credits", task.OrganizationID, task.BatchJobID, task.Credits).Updates(map[string]any{"settled_credits": gorm.Expr("settled_credits + ?", task.Credits), "actual_credits": gorm.Expr("actual_credits + ?", task.Credits), "updated_at": task.UpdatedAt})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errors.New("batch production reservation settlement conflict")
		}
		if err := tx.Create(&task).Error; err != nil {
			if isDuplicateKeyError(err) {
				return ErrGenerationTaskRequestConflict
			}
			return err
		}
		if log != nil {
			return tx.Create(log).Error
		}
		return nil
	})
	return task, err
}

func GetGenerationTaskByRequest(organizationID, userID, requestID string) (model.GenerationTask, bool, error) {
	db, err := DB()
	if err != nil {
		return model.GenerationTask{}, false, err
	}
	var task model.GenerationTask
	err = db.Where("organization_id = ? AND user_id = ? AND request_id = ?", organizationID, userID, requestID).First(&task).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.GenerationTask{}, false, nil
	}
	return task, err == nil, err
}

func GetGenerationTaskByUpstreamID(organizationID, userID, upstreamTaskID string) (model.GenerationTask, bool, error) {
	db, err := DB()
	if err != nil {
		return model.GenerationTask{}, false, err
	}
	var task model.GenerationTask
	err = db.Where("organization_id = ? AND user_id = ? AND upstream_task_id = ?", organizationID, userID, upstreamTaskID).Order("created_at desc").First(&task).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.GenerationTask{}, false, nil
	}
	return task, err == nil, err
}

func ListStaleRunningGenerationTasks(createdBefore string, timestamp string, limit int) ([]model.GenerationTask, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 100 {
		limit = 100
	}
	var tasks []model.GenerationTask
	err = db.Where("status = ? AND batch_job_id = '' AND batch_item_id = ''", model.GenerationTaskStatusRunning).
		Where("created_at <= ? OR (protocol_snapshot IS NOT NULL AND protocol_snapshot <> '' AND protocol_snapshot <> 'null')", createdBefore).
		Where("reconcile_after <= ? AND reconcile_lease_expires_at <= ?", timestamp, timestamp).
		Order("reconcile_after asc, created_at asc").
		Limit(limit).
		Find(&tasks).Error
	return tasks, err
}

func ClaimGenerationTaskReconcile(taskID, token, timestamp, expiresAt string) (model.GenerationTask, bool, error) {
	db, err := DB()
	if err != nil {
		return model.GenerationTask{}, false, err
	}
	var task model.GenerationTask
	claimed := false
	err = transactionWithSQLiteRetry(db, func(tx *gorm.DB) error {
		claimed = false
		result := tx.Model(&model.GenerationTask{}).
			Where("id = ? AND status = ? AND batch_job_id = '' AND batch_item_id = '' AND reconcile_after <= ? AND reconcile_lease_expires_at <= ?", taskID, model.GenerationTaskStatusRunning, timestamp, timestamp).
			Updates(map[string]any{"reconcile_lease_token": token, "reconcile_lease_expires_at": expiresAt})
		if result.Error != nil || result.RowsAffected != 1 {
			return result.Error
		}
		claimed = true
		return tx.First(&task, "id = ?", taskID).Error
	})
	return task, claimed && err == nil, err
}

func ReleaseGenerationTaskReconcile(taskID, token, nextAttemptAt string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Model(&model.GenerationTask{}).Where("id = ? AND reconcile_lease_token = ?", taskID, token).
		Updates(map[string]any{"reconcile_lease_token": "", "reconcile_lease_expires_at": "", "reconcile_after": nextAttemptAt}).Error
}

func generationTaskReconcileScope(tx *gorm.DB, token, timestamp string) *gorm.DB {
	if token != "" {
		return tx.Where("reconcile_lease_token = ? AND reconcile_lease_expires_at > ?", token, timestamp)
	}
	return tx
}

func UpdateGenerationTaskRecovery(taskID, upstreamTaskID, resultJSON string, storageKeys []string, updatedAt string, leaseToken ...string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return transactionWithSQLiteRetry(db, func(tx *gorm.DB) error {
		token := ""
		if len(leaseToken) > 0 {
			token = leaseToken[0]
		}
		var task model.GenerationTask
		if err := generationTaskReconcileScope(tx, token, updatedAt).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND status IN ?", taskID, []model.GenerationTaskStatus{model.GenerationTaskStatusRunning, model.GenerationTaskStatusSuccess}).First(&task).Error; err != nil {
			return err
		}
		result := generationTaskReconcileScope(tx.Model(&task), token, updatedAt).Select("UpstreamTaskID", "ResultJSON", "StorageKeys", "UpdatedAt").Updates(model.GenerationTask{UpstreamTaskID: upstreamTaskID, ResultJSON: resultJSON, StorageKeys: storageKeys, UpdatedAt: updatedAt})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errors.New("generation task recovery is unavailable")
		}
		return replaceUserFileReferences(tx, task.OrganizationID, "generation_task", task.ID, task.ID+"-file", storageKeys, false, updatedAt)
	})
}

func ClearGenerationTaskRecoveryResults(organizationID, userID string, requestIDs []string, updatedAt string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return transactionWithSQLiteRetry(db, func(tx *gorm.DB) error {
		var tasks []model.GenerationTask
		if err := tx.Where("organization_id = ? AND user_id = ? AND request_id IN ? AND status = ?", organizationID, userID, requestIDs, model.GenerationTaskStatusSuccess).Find(&tasks).Error; err != nil {
			return err
		}
		for _, task := range tasks {
			if err := replaceUserFileReferences(tx, organizationID, "generation_task", task.ID, task.ID+"-file", nil, true, updatedAt); err != nil {
				return err
			}
		}
		return tx.Model(&model.GenerationTask{}).Where("organization_id = ? AND user_id = ? AND request_id IN ? AND status = ?", organizationID, userID, requestIDs, model.GenerationTaskStatusSuccess).Updates(map[string]any{"result_json": "", "storage_keys": nil}).Error
	})
}

func CompleteGenerationTask(task model.GenerationTask) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return generationTaskReconcileScope(db.Model(&model.GenerationTask{}), task.ReconcileLeaseToken, task.UpdatedAt).Where("id = ? AND status = ?", task.ID, model.GenerationTaskStatusRunning).Updates(map[string]any{
		"status":        model.GenerationTaskStatusSuccess,
		"error_message": "",
		"duration_ms":   task.DurationMs,
		"updated_at":    task.UpdatedAt,
	}).Error
}

// UpdateRunningGenerationTaskChannel records the channel currently handling a running task.
func UpdateRunningGenerationTaskChannel(taskID string, channelName string, upstreamModel string, updatedAt string) error {
	return UpdateRunningGenerationTaskChannelRef(taskID, "", channelName, upstreamModel, updatedAt)
}

func UpdateRunningGenerationTaskChannelRef(taskID, channelID, channelName, upstreamModel, updatedAt string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	patch := map[string]any{
		"channel_name":   channelName,
		"upstream_model": upstreamModel,
		"updated_at":     updatedAt,
	}
	if strings.TrimSpace(channelID) != "" {
		patch["channel_id"] = channelID
	}
	result := db.Model(&model.GenerationTask{}).Where("id = ? AND status = ?", taskID, model.GenerationTaskStatusRunning).Updates(patch)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return errors.New("generation task is not running")
	}
	return nil
}

func ReconcileCompletedBatchGenerationTasks(timestamp string, limit int) (scanned int, repaired int, rejected int, err error) {
	db, err := DB()
	if err != nil {
		return 0, 0, 0, err
	}
	if limit <= 0 {
		limit = 100
	}
	if limit > 100 {
		limit = 100
	}
	type candidate struct {
		TaskID         string `gorm:"column:task_id"`
		OrganizationID string `gorm:"column:organization_id"`
		BatchItemID    string `gorm:"column:batch_item_id"`
		BatchJobID     string `gorm:"column:batch_job_id"`
		RequestID      string `gorm:"column:request_id"`
		RunNumber      int    `gorm:"column:run_number"`
	}
	var candidates []candidate
	err = db.Table("generation_tasks AS tasks").
		Select("tasks.id AS task_id, tasks.organization_id AS organization_id, tasks.batch_item_id AS batch_item_id, tasks.batch_job_id AS batch_job_id, tasks.request_id AS request_id, items.run_number AS run_number").
		Joins("JOIN batch_production_items AS items ON items.id = tasks.batch_item_id AND items.organization_id = tasks.organization_id AND items.job_id = tasks.batch_job_id").
		Joins("JOIN batch_production_jobs AS jobs ON jobs.id = items.job_id AND jobs.organization_id = items.organization_id").
		Where("tasks.status = ? AND tasks.batch_item_id <> '' AND tasks.batch_job_id <> ''", model.GenerationTaskStatusRunning).
		Where("items.status = ? AND items.result_storage_key <> ''", model.BatchProductionStatusCompleted).
		Order("items.finished_at asc, tasks.id asc").
		Limit(limit).
		Scan(&candidates).Error
	if err != nil {
		return 0, 0, 0, err
	}
	scanned = len(candidates)
	for _, candidate := range candidates {
		if candidate.RequestID != batchGenerationTaskRequestID(candidate.BatchItemID, candidate.RunNumber) {
			rejected++
			continue
		}
		result := db.Model(&model.GenerationTask{}).
			Where("id = ? AND status = ? AND organization_id = ? AND batch_item_id = ? AND batch_job_id = ? AND request_id = ?", candidate.TaskID, model.GenerationTaskStatusRunning, candidate.OrganizationID, candidate.BatchItemID, candidate.BatchJobID, candidate.RequestID).
			Where("EXISTS (SELECT 1 FROM batch_production_items AS items JOIN batch_production_jobs AS jobs ON jobs.id = items.job_id AND jobs.organization_id = items.organization_id WHERE items.id = generation_tasks.batch_item_id AND items.organization_id = generation_tasks.organization_id AND items.job_id = generation_tasks.batch_job_id AND items.status = ? AND items.result_storage_key <> '' AND items.run_number = ?)", model.BatchProductionStatusCompleted, candidate.RunNumber).
			Updates(map[string]any{"status": model.GenerationTaskStatusSuccess, "error_message": "", "updated_at": timestamp})
		if result.Error != nil {
			rejected++
			if err == nil {
				err = result.Error
			}
			continue
		}
		if result.RowsAffected == 1 {
			repaired++
		}
	}
	return scanned, repaired, rejected, err
}

func batchGenerationTaskRequestID(itemID string, runNumber int) string {
	return fmt.Sprintf("batch:%s:%d", itemID, runNumber)
}

func FailGenerationTaskAndRefund(task model.GenerationTask, log *model.CreditLog) (bool, error) {
	db, err := DB()
	if err != nil {
		return false, err
	}
	refunded := false
	err = transactionWithSQLiteRetry(db, func(tx *gorm.DB) error {
		refunded = false
		var saved model.GenerationTask
		if err := generationTaskReconcileScope(tx, task.ReconcileLeaseToken, task.UpdatedAt).Clauses(clause.Locking{Strength: "UPDATE"}).First(&saved, "id = ?", task.ID).Error; err != nil {
			return err
		}
		if saved.Status != model.GenerationTaskStatusRunning {
			return nil
		}
		result := tx.Model(&model.GenerationTask{}).Where("id = ? AND status = ?", saved.ID, model.GenerationTaskStatusRunning).Updates(map[string]any{
			"status":        model.GenerationTaskStatusFailed,
			"error_message": task.ErrorMessage,
			"duration_ms":   task.DurationMs,
			"updated_at":    task.UpdatedAt,
		})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return nil
		}
		if saved.Credits <= 0 {
			return nil
		}
		if saved.BatchJobID != "" {
			result := tx.Model(&model.BatchProductionJob{}).Where("organization_id = ? AND id = ? AND actual_credits >= ?", saved.OrganizationID, saved.BatchJobID, saved.Credits).Update("actual_credits", gorm.Expr("actual_credits - ?", saved.Credits))
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return errors.New("batch production actual credits refund conflict")
			}
		}
		if saved.CreditSource == model.CreditSourceOrganization {
			var organization model.Organization
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&organization, "id = ?", saved.OrganizationID).Error; err != nil {
				return err
			}
			monthlyUsed := organization.MonthlyCreditsUsed
			budgetMonth := creditBudgetMonth(task.UpdatedAt)
			if organization.CreditBudgetMonth != budgetMonth {
				monthlyUsed = 0
			}
			if creditBudgetMonth(saved.CreatedAt) == budgetMonth {
				monthlyUsed -= saved.Credits
				if monthlyUsed < 0 {
					monthlyUsed = 0
				}
			}
			result := tx.Model(&model.Organization{}).Where("id = ?", organization.ID).Updates(map[string]any{"credits": gorm.Expr("credits + ?", saved.Credits), "monthly_credits_used": monthlyUsed, "credit_budget_month": budgetMonth, "updated_at": task.UpdatedAt})
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return gorm.ErrRecordNotFound
			}
			if log != nil {
				log.RelatedID, log.OrganizationID, log.CreditSource, log.Balance = saved.ID, saved.OrganizationID, model.CreditSourceOrganization, organization.Credits+saved.Credits
				if err := tx.Create(log).Error; err != nil {
					return err
				}
			}
			refunded = true
			return nil
		}
		result = tx.Model(&model.User{}).Where("id = ?", saved.UserID).Updates(map[string]any{
			"credits":    gorm.Expr("credits + ?", saved.Credits),
			"updated_at": task.UpdatedAt,
		})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return gorm.ErrRecordNotFound
		}
		var user model.User
		if err := tx.First(&user, "id = ?", saved.UserID).Error; err != nil {
			return err
		}
		if log != nil {
			log.RelatedID = saved.ID
			log.OrganizationID = saved.OrganizationID
			log.CreditSource = model.CreditSourcePersonal
			log.Balance = user.Credits
			if err := tx.Create(log).Error; err != nil {
				return err
			}
		}
		refunded = true
		return nil
	})
	return refunded, err
}

func creditBudgetMonth(timestamp string) string {
	if len(timestamp) >= 7 {
		return timestamp[:7]
	}
	return time.Now().UTC().Format("2006-01")
}

func CountUsersSince(since string) (int64, error) {
	db, err := DB()
	if err != nil {
		return 0, err
	}
	var total int64
	err = db.Model(&model.User{}).Where("created_at >= ?", since).Count(&total).Error
	return total, err
}

func CountActiveUsersSince(since string) (int64, error) {
	db, err := DB()
	if err != nil {
		return 0, err
	}
	var total int64
	err = db.Model(&model.User{}).Where("last_login_at >= ?", since).Count(&total).Error
	return total, err
}

func CountRunningAPIKeyGenerationTasks(userID string) (int64, error) {
	db, err := DB()
	if err != nil {
		return 0, err
	}
	var total int64
	err = db.Model(&model.GenerationTask{}).Where("user_id = ? AND status = ? AND api_key_id <> ''", userID, model.GenerationTaskStatusRunning).Count(&total).Error
	return total, err
}

func CountGenerationTasksSince(since string) (int64, error) {
	db, err := DB()
	if err != nil {
		return 0, err
	}
	var total int64
	err = db.Model(&model.GenerationTask{}).Where("created_at >= ?", since).Count(&total).Error
	return total, err
}

func CountFailedGenerationTasksSince(since string) (int64, error) {
	db, err := DB()
	if err != nil {
		return 0, err
	}
	var total int64
	err = db.Model(&model.GenerationTask{}).Where("created_at >= ? AND status = ?", since, model.GenerationTaskStatusFailed).Count(&total).Error
	return total, err
}

func SumConsumedCreditsSince(since string) (int64, error) {
	db, err := DB()
	if err != nil {
		return 0, err
	}
	var total int64
	err = db.Model(&model.CreditLog{}).Where("created_at >= ? AND type = ?", since, model.CreditLogTypeAIConsume).Select("COALESCE(SUM(-amount), 0)").Scan(&total).Error
	return total, err
}

func SumRechargeCreditsSince(since string) (int64, error) {
	db, err := DB()
	if err != nil {
		return 0, err
	}
	var total int64
	err = db.Model(&model.CreditLog{}).Where("created_at >= ? AND type = ?", since, model.CreditLogTypeRedeem).Select("COALESCE(SUM(amount), 0)").Scan(&total).Error
	return total, err
}

func TopGenerationTaskModelsSince(since string, limit int) ([]model.DashboardNameValue, error) {
	return groupedGenerationTaskCounts(since, "model", "model <> ''", limit)
}

func ChannelGenerationErrorsSince(since string, limit int) ([]model.DashboardNameValue, error) {
	return groupedGenerationTaskCounts(since, "channel_name", "status = 'failed' AND channel_name <> ''", limit)
}

func RecentGenerationTasks(limit int) ([]model.GenerationTask, error) {
	return RecentGenerationTasksSince("", limit)
}

func RecentGenerationTasksSince(since string, limit int) ([]model.GenerationTask, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var items []model.GenerationTask
	query := db.Select("id, model, channel_name, path, modality, credits, status, substr(error_message, 1, 160) AS error_message, created_at").Order("created_at desc").Limit(limit)
	if since != "" {
		query = query.Where("created_at >= ?", since)
	}
	err = query.Find(&items).Error
	return items, err
}

func RecentFailedGenerationTasks(limit int) ([]model.GenerationTask, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var items []model.GenerationTask
	err = db.Where("status = ?", model.GenerationTaskStatusFailed).Order("created_at desc").Limit(limit).Find(&items).Error
	return items, err
}

func groupedGenerationTaskCounts(since string, column string, extraWhere string, limit int) ([]model.DashboardNameValue, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	type row struct {
		Name  string
		Value int64
	}
	var rows []row
	tx := db.Model(&model.GenerationTask{}).Where("created_at >= ?", since)
	if extraWhere != "" {
		tx = tx.Where(extraWhere)
	}
	err = tx.Select(column + " AS name, COUNT(*) AS value").Group(column).Order("value desc").Limit(limit).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	items := make([]model.DashboardNameValue, 0, len(rows))
	for _, item := range rows {
		items = append(items, model.DashboardNameValue{Name: item.Name, Value: item.Value})
	}
	return items, nil
}

func applyGenerationTaskFilters(tx *gorm.DB, q model.Query) *gorm.DB {
	if q.Keyword != "" {
		like := "%" + q.Keyword + "%"
		tx = tx.Where("model LIKE ? OR upstream_model LIKE ? OR channel_name LIKE ? OR error_message LIKE ? OR user_id LIKE ? OR user_id IN (SELECT id FROM users WHERE public_id = ?)", like, like, like, like, like, searchUserNumber(q.Keyword))
	}
	if q.Type != "" && q.Type != "all" {
		tx = tx.Where("status = ?", q.Type)
	}
	if q.Category != "" && q.Category != "all" {
		tx = tx.Where("modality = ?", q.Category)
	}
	return tx
}

func DayStartRFC3339() string {
	return LocalDayStartUTC(0)
}

func LocalDayStartUTC(daysAgo int) string {
	now := time.Now().In(dashboardLocation)
	start := time.Date(now.Year(), now.Month(), now.Day()-daysAgo, 0, 0, 0, 0, dashboardLocation)
	return start.UTC().Format("2006-01-02T15:04:05.000000000Z")
}

// 运营看板的「今天」按北京时间，不跟容器时区。任务时间入库是 UTC，按容器的 UTC 切小时会把晚上的生成画到上午。
var dashboardLocation = time.FixedZone("Asia/Shanghai", 8*60*60)

func DashboardLocation() *time.Location { return dashboardLocation }

type DashboardTaskRow struct {
	CreatedAt   string
	Status      model.GenerationTaskStatus
	Credits     int
	Modality    string
	Model       string
	ChannelName string
}

func ListDashboardTaskRowsSince(since string) ([]DashboardTaskRow, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var items []DashboardTaskRow
	err = db.Model(&model.GenerationTask{}).Select("created_at, status, credits, modality, model, channel_name").Where("created_at >= ?", since).Scan(&items).Error
	return items, err
}

// ListGenerationTasksByChannelSince returns tasks of one channel created at or
// after since (RFC3339), newest first, capped by limit.
func ListGenerationTasksByChannelSince(channelName, since string, limit int) ([]model.GenerationTask, error) {
	return ListGenerationTasksByChannelsSince([]string{channelName}, since, limit)
}

func ListGenerationTasksByChannelsSince(channelNames []string, since string, limit int) ([]model.GenerationTask, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var items []model.GenerationTask
	tx := db.Select("id", "request_id", "model", "modality", "channel_name", "channel_id", "credits", "credit_source", "status", "upstream_task_id", "created_at").
		Where("created_at >= ?", since)
	if len(channelNames) == 1 {
		tx = tx.Where("channel_name = ? OR channel_id = ?", channelNames[0], channelNames[0])
	} else if len(channelNames) > 1 {
		tx = tx.Where("channel_name IN ? OR channel_id IN ?", channelNames, channelNames)
	}
	err = tx.Order("created_at desc").Limit(limit).Find(&items).Error
	return items, err
}

// ListLateDeliveryCandidates lists failed tasks of one channel and modality
// that failed at or after since and are due for a late-result check.
func ListLateDeliveryCandidates(channelName, modality, since, timestamp string, limit int) ([]model.GenerationTask, error) {
	return ListLateDeliveryCandidatesForChannels([]string{channelName}, modality, since, timestamp, limit)
}

func ListLateDeliveryCandidatesForChannels(channelNames []string, modality, since, timestamp string, limit int) ([]model.GenerationTask, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var tasks []model.GenerationTask
	tx := db.Where("status = ? AND modality = ? AND updated_at >= ?", model.GenerationTaskStatusFailed, modality, since)
	if len(channelNames) == 1 {
		tx = tx.Where("channel_name = ? OR channel_id = ?", channelNames[0], channelNames[0])
	} else if len(channelNames) > 1 {
		tx = tx.Where("channel_name IN ? OR channel_id IN ?", channelNames, channelNames)
	}
	err = tx.Where("reconcile_after <= ? AND reconcile_lease_expires_at <= ?", timestamp, timestamp).
		Order("updated_at asc").Limit(limit).Find(&tasks).Error
	return tasks, err
}

// ClaimFailedGenerationTaskCheck leases a failed task for one late-result check.
func ClaimFailedGenerationTaskCheck(taskID, token, timestamp, expiresAt string) (model.GenerationTask, bool, error) {
	db, err := DB()
	if err != nil {
		return model.GenerationTask{}, false, err
	}
	var task model.GenerationTask
	claimed := false
	err = transactionWithSQLiteRetry(db, func(tx *gorm.DB) error {
		claimed = false
		result := tx.Model(&model.GenerationTask{}).
			Where("id = ? AND status = ? AND reconcile_after <= ? AND reconcile_lease_expires_at <= ?", taskID, model.GenerationTaskStatusFailed, timestamp, timestamp).
			Updates(map[string]any{"reconcile_lease_token": token, "reconcile_lease_expires_at": expiresAt})
		if result.Error != nil || result.RowsAffected != 1 {
			return result.Error
		}
		claimed = true
		return tx.First(&task, "id = ?", taskID).Error
	})
	return task, claimed && err == nil, err
}

// DeliverLateAndRecharge turns a failed (already refunded) task into a success
// with its late result and charges the original credits again, in one
// transaction. Only the failed->success transition charges, so the re-charge
// happens at most once per task. The balance may go negative: delivery is
// never blocked by insufficient credits, and later top-ups repay the debt.
func DeliverLateAndRecharge(taskID, resultJSON string, storageKeys []string, updatedAt string, log *model.CreditLog) (bool, error) {
	db, err := DB()
	if err != nil {
		return false, err
	}
	recharged := false
	err = transactionWithSQLiteRetry(db, func(tx *gorm.DB) error {
		recharged = false
		var saved model.GenerationTask
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&saved, "id = ?", taskID).Error; err != nil {
			return err
		}
		if saved.Status != model.GenerationTaskStatusFailed {
			return nil
		}
		encodedKeys, err := json.Marshal(storageKeys)
		if err != nil {
			return err
		}
		result := tx.Model(&model.GenerationTask{}).Where("id = ? AND status = ?", saved.ID, model.GenerationTaskStatusFailed).Updates(map[string]any{
			"status": model.GenerationTaskStatusSuccess, "error_message": "", "result_json": resultJSON, "storage_keys": string(encodedKeys),
			"updated_at": updatedAt, "reconcile_lease_token": "", "reconcile_lease_expires_at": "",
		})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return nil
		}
		if err := replaceUserFileReferences(tx, saved.OrganizationID, "generation_task", saved.ID, saved.ID+"-file", storageKeys, false, updatedAt); err != nil {
			return err
		}
		recharged = true
		if saved.Credits <= 0 {
			return nil
		}
		if saved.BatchJobID != "" {
			if err := tx.Model(&model.BatchProductionJob{}).Where("organization_id = ? AND id = ?", saved.OrganizationID, saved.BatchJobID).Update("actual_credits", gorm.Expr("actual_credits + ?", saved.Credits)).Error; err != nil {
				return err
			}
		}
		balance := 0
		if saved.CreditSource == model.CreditSourceOrganization {
			var organization model.Organization
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&organization, "id = ?", saved.OrganizationID).Error; err != nil {
				return err
			}
			monthlyUsed := organization.MonthlyCreditsUsed
			budgetMonth := creditBudgetMonth(updatedAt)
			if organization.CreditBudgetMonth != budgetMonth {
				monthlyUsed = 0
			}
			if creditBudgetMonth(saved.CreatedAt) == budgetMonth {
				monthlyUsed += saved.Credits
			}
			if err := tx.Model(&model.Organization{}).Where("id = ?", organization.ID).Updates(map[string]any{"credits": gorm.Expr("credits - ?", saved.Credits), "monthly_credits_used": monthlyUsed, "credit_budget_month": budgetMonth, "updated_at": updatedAt}).Error; err != nil {
				return err
			}
			balance = organization.Credits - saved.Credits
			log.CreditSource = model.CreditSourceOrganization
		} else {
			result := tx.Model(&model.User{}).Where("id = ?", saved.UserID).Updates(map[string]any{"credits": gorm.Expr("credits - ?", saved.Credits), "updated_at": updatedAt})
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return gorm.ErrRecordNotFound
			}
			var user model.User
			if err := tx.First(&user, "id = ?", saved.UserID).Error; err != nil {
				return err
			}
			balance = user.Credits
			log.CreditSource = model.CreditSourcePersonal
		}
		log.UserID, log.RelatedID, log.OrganizationID, log.Amount, log.Balance = saved.UserID, saved.ID, saved.OrganizationID, -saved.Credits, balance
		if balance < 0 {
			log.Remark += fmt.Sprintf("（余额不足，欠费 %d，充值后自动抵扣）", -balance)
		}
		return tx.Create(log).Error
	})
	return recharged, err
}
