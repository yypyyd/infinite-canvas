package repo

import (
	"context"
	"errors"
	"time"

	"github.com/yypyyd/infinite-canvas/gateway/internal/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// The value is a worker instance ID, never a Google credential.
func (r *TokenRepository) FlowHeartbeat(ctx context.Context, id, worker string, now, stale time.Time, supports2K, video, references bool) error {
	result := r.db.WithContext(ctx).Model(&model.TokenAccount{}).
		Where("id = ? AND pool = 'googleflow' AND status IN ('pending','active') AND dead = false", id).
		Where("status = 'pending' OR value = ? OR COALESCE((meta->>'flow_seen')::bigint,0) < ?", worker, stale.Unix()).
		Updates(map[string]any{
			"status": "active", "value": worker,
			"meta": gorm.Expr("meta || jsonb_build_object('flow_seen', ?::bigint, 'flow_2k', ?::boolean, 'flow_video', ?::boolean, 'flow_refs', ?::boolean)", now.Unix(), supports2K, video, references),
		})
	if result.Error == nil && result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return result.Error
}

func (r *TokenRepository) ReleaseFlowWorker(ctx context.Context, worker string, stale time.Time) error {
	q := r.db.WithContext(ctx).Model(&model.TokenAccount{}).Where("pool = 'googleflow' AND status = 'active'")
	if worker != "" {
		q = q.Where("value = ?", worker)
	} else {
		q = q.Where("COALESCE((meta->>'flow_seen')::bigint,0) < ?", stale.Unix())
	}
	return q.Update("status", "pending").Error
}

func (r *DispatchRepository) QueueFlow(ctx context.Context, eventID, routeID string, job *model.FlowJob) error {
	var attempt model.DispatchAttempt
	if err := r.db.WithContext(ctx).Select("id").Where("event_id = ? AND model_route_id = ? AND account_id = ? AND state = 'submitting'", eventID, routeID, job.AccountID).First(&attempt).Error; err != nil {
		return err
	}
	job.ID = attempt.ID
	return r.db.WithContext(ctx).Create(job).Error
}

// Commit acceptance and erase the input in the same transaction, before a
// browser can press Generate. A dropped HTTP response must never replay a job.
func (r *DispatchRepository) ClaimFlow(ctx context.Context, accountID, worker string, now time.Time) (*model.FlowJob, error) {
	var job model.FlowJob
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		err := tx.Clauses(clause.Locking{Strength: "UPDATE", Table: clause.Table{Name: "googleflow_jobs"}, Options: "SKIP LOCKED"}).
			Joins("JOIN dispatch_attempts d ON d.id = googleflow_jobs.id AND d.account_id = googleflow_jobs.account_id").
			Joins("JOIN event_logs e ON e.id = d.event_id AND e.status = 'pending' AND e.provider = 'googleflow'").
			Joins("JOIN provider_accounts a ON a.id = d.account_id AND a.status = 'active' AND a.value = googleflow_jobs.worker_id").
			Joins("JOIN account_model_routes amr ON amr.account_id = d.account_id AND amr.model_route_id=d.model_route_id AND amr.enabled AND amr.entitled").
			Joins("JOIN model_routes mr ON mr.id = d.model_route_id AND mr.enabled").
			Joins("JOIN logical_models lm ON lm.id = mr.logical_model_id AND lm.enabled").
			Where("googleflow_jobs.account_id = ? AND worker_id = ? AND payload IS NOT NULL AND expires_at > ? AND d.state = 'submitting'", accountID, worker, now).
			Order("googleflow_jobs.expires_at").Limit(1).Find(&job).Error
		if err != nil || job.ID == "" {
			return err
		}
		res := tx.Model(&model.DispatchAttempt{}).Where("id = ? AND state = 'submitting'", job.ID).
			Updates(map[string]any{"state": "accepted", "upstream_task_id": job.ID})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return gorm.ErrRecordNotFound
		}
		job.ExpiresAt = now.Add(40 * time.Minute)
		return tx.Model(&model.FlowJob{}).Where("id = ?", job.ID).UpdateColumns(map[string]any{"payload": nil, "expires_at": job.ExpiresAt}).Error
	})
	if err != nil || job.ID == "" {
		return nil, err
	}
	return &job, nil
}

func (r *DispatchRepository) DropUnclaimedFlow(ctx context.Context, id string) (bool, error) {
	res := r.db.WithContext(ctx).Where("id = ? AND payload IS NOT NULL", id).Delete(&model.FlowJob{})
	return res.RowsAffected == 1, res.Error
}

func (r *DispatchRepository) FlowStatus(ctx context.Context, id, accountID string) (*model.FlowJob, error) {
	var job model.FlowJob
	err := r.db.WithContext(ctx).Omit("payload").Where("id = ? AND account_id = ?", id, accountID).First(&job).Error
	return &job, err
}

func (r *DispatchRepository) FinishFlow(ctx context.Context, id, worker, result string) error {
	res := r.db.WithContext(ctx).Model(&model.FlowJob{}).
		Where("id = ? AND worker_id = ? AND payload IS NULL AND result = ''", id, worker).
		Where("EXISTS (SELECT 1 FROM dispatch_attempts d JOIN event_logs e ON e.id=d.event_id WHERE d.id=googleflow_jobs.id AND d.state='accepted' AND e.status='pending')").
		UpdateColumn("result", result)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return errors.New("Flow job is no longer pending")
	}
	return nil
}

func (r *DispatchRepository) ExpireFlowInputs(ctx context.Context, now time.Time) error {
	return r.db.WithContext(ctx).Where("payload IS NOT NULL AND expires_at < ?", now).Delete(&model.FlowJob{}).Error
}
