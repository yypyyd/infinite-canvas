package repo

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/yypyyd/infinite-canvas/gateway/internal/model"
	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type TokenRepository struct {
	db *gorm.DB
}

func NewTokenRepository(db *gorm.DB) *TokenRepository {
	return &TokenRepository{db: db}
}

func (r *TokenRepository) List(ctx context.Context) ([]model.TokenAccount, error) {
	var items []model.TokenAccount
	if err := r.db.WithContext(ctx).
		Order("pool asc, created_at desc").
		Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

func (r *TokenRepository) ListByPool(ctx context.Context, pool string) ([]model.TokenAccount, error) {
	var items []model.TokenAccount
	if err := r.db.WithContext(ctx).
		Where("pool = ?", pool).
		Order("created_at desc").
		Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

// SchedulingAccountColumns omits credential material. Admission reloads the
// chosen row with Get before any provider call.
func SchedulingAccountColumns() []string {
	return append([]string(nil), schedulingAccountColumns...)
}

var schedulingAccountColumns = []string{
	"id", "pool", "status", "fails", "fail_total", "upstream_fails", "success_total",
	"dead", "meta", "added_at", "last_used_at", "cached_quota_reset_after", "quota_recover_at",
	"image_limited", "video_limited", "account_email", "account_display_name",
	"weight", "concurrency", "created_at", "updated_at", "identity_hash",
}

func markSchedulingStubs(items []model.TokenAccount) []model.TokenAccount {
	for i := range items {
		items[i].SchedulingStub = true
		items[i].Value = ""
		items[i].ARPSessionToken = ""
	}
	return items
}

// ListSchedulingByPool loads pool rows for candidate ranking without cookies or
// session tokens. Empty-credential rows never enter the candidate set.
func (r *TokenRepository) ListSchedulingByPool(ctx context.Context, pool string) ([]model.TokenAccount, error) {
	var items []model.TokenAccount
	if err := r.db.WithContext(ctx).
		Select(schedulingAccountColumns).
		Where("pool = ? AND value <> ''", pool).
		Find(&items).Error; err != nil {
		return nil, err
	}
	return markSchedulingStubs(items), nil
}

// ListSchedulingByIDs refreshes queued candidates without credential material.
func (r *TokenRepository) ListSchedulingByIDs(ctx context.Context, pool string, ids []string) ([]model.TokenAccount, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var items []model.TokenAccount
	err := r.db.WithContext(ctx).
		Select(schedulingAccountColumns).
		Where("pool = ? AND id IN ? AND value <> ''", pool, ids).
		Find(&items).Error
	return markSchedulingStubs(items), err
}

// ListStalePending returns only rows still stuck in pending past olderThan.
// ChatGPT re-probe needs Value; Adobe pending rows usually have an empty
// token and keep the cookie on the refresh profile. Either way this query
// never loads the rest of the pool.
func (r *TokenRepository) ListStalePending(ctx context.Context, pool string, olderThan time.Time) ([]model.TokenAccount, error) {
	var items []model.TokenAccount
	err := r.db.WithContext(ctx).
		Where("pool = ? AND status = ? AND dead = ? AND updated_at <= ?", pool, "pending", false, olderThan).
		Find(&items).Error
	return items, err
}

// ListChatGPTExpiryCandidates reads only credentials that could still enter
// scheduling. Their JWT exp claim is separate from the quota reset marker.
func (r *TokenRepository) ListChatGPTExpiryCandidates(ctx context.Context) ([]model.TokenAccount, error) {
	var items []model.TokenAccount
	err := r.db.WithContext(ctx).
		Select("id", "value").
		Where("pool = ? AND dead = ? AND status IN ?", "chatgpt", false, []string{"active", "quota", "pending"}).
		Find(&items).Error
	return items, err
}

// MarkChatGPTExpired cannot disable a credential that was reimported while the
// expiry sweep was running. A fresh token changes value before this update.
func (r *TokenRepository) MarkChatGPTExpired(ctx context.Context, id, expectedValue string) (bool, error) {
	result := r.db.WithContext(ctx).Model(&model.TokenAccount{}).
		Where("pool = ? AND id = ? AND value = ? AND dead = ? AND status IN ?", "chatgpt", id, expectedValue, false, []string{"active", "quota", "pending"}).
		Updates(map[string]any{"status": "disabled", "dead": true, "updated_at": time.Now()})
	return result.RowsAffected == 1, result.Error
}

// ListIdentityByIDs returns only id and pool for the requested accounts.
// Callers that need a credential must Get or ListByIDs afterwards.
func (r *TokenRepository) ListIdentityByIDs(ctx context.Context, ids []string) ([]model.TokenAccount, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var items []model.TokenAccount
	err := r.db.WithContext(ctx).
		Select("id", "pool").
		Where("id IN ?", ids).
		Find(&items).Error
	return items, err
}

func (r *TokenRepository) Get(ctx context.Context, pool, id string) (*model.TokenAccount, error) {
	var item model.TokenAccount
	if err := r.db.WithContext(ctx).
		First(&item, "pool = ? AND id = ?", pool, id).Error; err != nil {
		return nil, err
	}
	return &item, nil
}

// GetByPoolEmail finds an account in a pool by its account_email (the logical
// identity for import dedup). Returns (nil, nil) when none / email is blank.
func (r *TokenRepository) GetByPoolEmail(ctx context.Context, pool, email string) (*model.TokenAccount, error) {
	email = strings.TrimSpace(email)
	if email == "" {
		return nil, nil
	}
	var item model.TokenAccount
	err := r.db.WithContext(ctx).
		Where("pool = ? AND account_email = ?", pool, email).
		First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func (r *TokenRepository) Create(ctx context.Context, item *model.TokenAccount) error {
	return r.db.WithContext(ctx).Create(item).Error
}

// Rotating the useapi.net token must preserve manual disables, weights and usage.
func (r *TokenRepository) UpsertGoogleFlow(ctx context.Context, item *model.TokenAccount) error {
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "id"}},
		DoUpdates: clause.Assignments(map[string]any{
			"value": item.Value, "meta": item.Meta, "updated_at": item.UpdatedAt,
			"status": gorm.Expr("CASE WHEN provider_accounts.dead THEN 'active' ELSE provider_accounts.status END"),
			"dead":   false, "fails": 0,
		}),
	}).Create(item).Error
}

func (r *TokenRepository) Update(ctx context.Context, pool, id string, patch map[string]any) (*model.TokenAccount, error) {
	patch["updated_at"] = time.Now()
	if err := r.db.WithContext(ctx).
		Model(&model.TokenAccount{}).
		Where("pool = ? AND id = ?", pool, id).
		Updates(patch).Error; err != nil {
		return nil, err
	}
	return r.Get(ctx, pool, id)
}

// UpdateMergingMeta atomically merges selected JSON keys while updating any
// accompanying scalar columns. This avoids replacing provider credentials or
// quota fields written concurrently from a stale in-memory account snapshot.
func (r *TokenRepository) UpdateMergingMeta(ctx context.Context, pool, id string, metaPatch map[string]any, patch map[string]any) error {
	raw, err := json.Marshal(metaPatch)
	if err != nil {
		return err
	}
	updates := make(map[string]any, len(patch)+2)
	for key, value := range patch {
		updates[key] = value
	}
	updates["meta"] = gorm.Expr("COALESCE(meta, '{}'::jsonb) || CAST(? AS jsonb)", string(raw))
	updates["updated_at"] = time.Now()
	return r.db.WithContext(ctx).
		Model(&model.TokenAccount{}).
		Where("pool = ? AND id = ?", pool, id).
		Updates(updates).Error
}

// SettleQuotaTracked commits a completed/possibly accepted generation's hold.
// When an upstream snapshot is available, cached remaining becomes upstream
// remaining minus every *other* in-flight hold. This prevents a late balance
// refresh from erasing reservations made by concurrent generations.
func (r *TokenRepository) SettleQuotaTracked(ctx context.Context, pool, id string, amount float64, upstreamRemaining *float64, metaPatch map[string]any) error {
	amountTenths, ok := quotaTenths(amount)
	if !ok || amountTenths < 0 {
		return errors.New("quota settlement amount must be non-negative")
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var item model.TokenAccount
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			First(&item, "pool = ? AND id = ?", pool, id).Error; e != nil {
			return e
		}
		reserved, _ := metaTenths(item.Meta, "cached_quota_reserved")
		released := amountTenths
		if released > reserved {
			released = reserved
		}
		remainingReserved := reserved - released
		meta := cloneMeta(item.Meta)
		for key, value := range metaPatch {
			meta[key] = value
		}
		meta["cached_quota_reserved"] = canonicalTenths(remainingReserved)
		if upstreamRemaining != nil {
			upstreamTenths, valid := quotaTenths(*upstreamRemaining)
			if !valid {
				return errors.New("invalid upstream quota remaining")
			}
			available := upstreamTenths - remainingReserved
			if available < 0 {
				available = 0
			}
			meta["cached_quota_remaining"] = canonicalTenths(available)
		}
		return tx.Model(&model.TokenAccount{}).
			Where("pool = ? AND id = ?", pool, id).
			Updates(map[string]any{"meta": meta, "updated_at": time.Now()}).Error
	})
}

func quotaTenths(value float64) (int64, bool) {
	if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 {
		return 0, false
	}
	return int64(math.Round(value * 10)), true
}

func metaTenths(meta datatypes.JSONMap, key string) (int64, bool) {
	if meta == nil {
		return 0, false
	}
	value, exists := meta[key]
	if !exists || value == nil {
		return 0, false
	}
	var number float64
	switch typed := value.(type) {
	case int:
		number = float64(typed)
	case int64:
		number = float64(typed)
	case float64:
		number = typed
	case json.Number:
		parsed, err := typed.Float64()
		if err != nil {
			return 0, false
		}
		number = parsed
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(typed), 64)
		if err != nil {
			return 0, false
		}
		number = parsed
	default:
		return 0, false
	}
	return quotaTenths(number)
}

func canonicalTenths(value int64) any {
	if value%10 == 0 {
		return int(value / 10)
	}
	return float64(value) / 10
}

func cloneMeta(m datatypes.JSONMap) datatypes.JSONMap {
	out := datatypes.JSONMap{}
	for k, v := range m {
		out[k] = v
	}
	return out
}

// TouchLastUsed stamps last_used_at at the moment a token is SELECTED, so the
// accounts view and least-recently-used image routing see the same selection.
func (r *TokenRepository) TouchLastUsed(ctx context.Context, id string) error {
	return r.db.WithContext(ctx).
		Model(&model.TokenAccount{}).
		Where("id = ?", id).
		Update("last_used_at", time.Now()).Error
}

// IncrementFail bumps an account's failure counters by one. Used to attribute
// an abandoned (purged) generation's failure back to the account it was using,
// since that generation never reached the normal markTokenFailure path.
func (r *TokenRepository) IncrementFail(ctx context.Context, id string) error {
	return r.db.WithContext(ctx).
		Model(&model.TokenAccount{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"fail_total": gorm.Expr("fail_total + 1"),
			"fails":      gorm.Expr("fails + 1"),
			"updated_at": time.Now(),
		}).Error
}

func (r *TokenRepository) Delete(ctx context.Context, pool, id string) (int64, error) {
	res := r.db.WithContext(ctx).
		Delete(&model.TokenAccount{}, "pool = ? AND id = ?", pool, id)
	return res.RowsAffected, res.Error
}

// DeleteByIDs removes accounts by id across pools (ids are globally unique),
// for bulk delete. Returns the number of rows removed.
func (r *TokenRepository) DeleteByIDs(ctx context.Context, ids []string) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	res := r.db.WithContext(ctx).Delete(&model.TokenAccount{}, "id IN ?", ids)
	return res.RowsAffected, res.Error
}

// RecoverQuota reactivates quota-exhausted tokens whose reset time has passed.
// Reset source: cached_quota_reset_after (upstream marker) first, else the
// quota_recover_at fallback stamped when the token was marked quota-exhausted.
// Mirrors Python TokenPool.recover_quota; returns the count reactivated.
// RecoverQuota reactivates quota-exhausted tokens whose reset time has passed and
// returns the accounts it recovered, so the caller can re-sync their real balance
// (the providers only sync quota when accessed).
func (r *TokenRepository) RecoverQuota(ctx context.Context) ([]model.TokenAccount, error) {
	// Also pick up accounts that are only single-kind limited (image_limited /
	// video_limited) — those keep status "active" and would otherwise never have
	// their per-kind flag cleared. Non-renewing Adobe tastes require a fresh
	// upstream model preflight, never a guessed midnight reset.
	var items []model.TokenAccount
	if err := r.db.WithContext(ctx).
		Where("status = ? OR image_limited = ? OR video_limited = ?", "quota", true, true).
		Find(&items).Error; err != nil {
		return nil, err
	}
	now := time.Now()
	var recovered []model.TokenAccount
	for i := range items {
		t := &items[i]
		// Runway's reset marker is the JWT expiry, not a quota-refresh time, and
		// there's no way to refresh a bare JWT. Oreate's marker is the expiry of
		// its current positive point bucket, not proof that a new grant arrived.
		// Both therefore require their provider-specific lifecycle instead of an
		// optimistic status flip here.
		if t.Pool == "runway" || t.Pool == "oreate" {
			continue
		}
		reset := parseResetMarker(t.CachedQuotaResetAfter)
		if reset == nil {
			reset = t.QuotaRecoverAt
		}
		if reset == nil || now.Before(*reset) {
			continue
		}
		patch := map[string]any{
			"fails":            0,
			"quota_recover_at": nil,
			"image_limited":    false,
			"video_limited":    false,
		}
		if t.Pool == "adobe" {
			imgExhausted := t.Meta["adobe_image_trial_exhausted"] == true
			vidExhausted := t.Meta["adobe_video_trial_exhausted"] == true
			patch["image_limited"] = imgExhausted
			patch["video_limited"] = vidExhausted
			// Permanently exhausted free accounts cannot be revived by general credit reset.
			if imgExhausted && vidExhausted && t.Status == "quota" && t.ImageLimited && t.VideoLimited && t.QuotaRecoverAt == nil {
				continue
			}
		}
		// Only flip status back to active if it was sunk to "quota" (both kinds
		// limited); a single-kind limit left status untouched.
		revived := false
		if t.Status == "quota" && !(patch["image_limited"] == true && patch["video_limited"] == true) {
			patch["status"] = "active"
			revived = true
		} else if t.ImageLimited && patch["image_limited"] == false || t.VideoLimited && patch["video_limited"] == false {
			revived = true
		}
		if _, err := r.Update(ctx, t.Pool, t.ID, patch); err != nil {
			return recovered, err
		}
		if revived {
			recovered = append(recovered, *t)
		}
	}
	return recovered, nil
}

// RollResetMarkers advances a stale (past) daily-reset marker to its next future
// occurrence — same time-of-day, +N whole days — for ACTIVE accounts of the given
// daily-reset pools, so the 恢复时间 column always shows the upcoming reset rather
// than yesterday's. Only active accounts are rolled: a 限额 account must keep its
// past marker so RecoverQuota can recover it (rolling it forward early would
// prevent recovery). Returns the number advanced.
func (r *TokenRepository) RollResetMarkers(ctx context.Context, pools []string) (int, error) {
	var items []model.TokenAccount
	if err := r.db.WithContext(ctx).
		Where("pool IN ? AND dead = ? AND status = ? AND image_limited = ? AND video_limited = ? AND cached_quota_reset_after <> ''",
			pools, false, "active", false, false).
		Find(&items).Error; err != nil {
		return 0, err
	}
	now := time.Now()
	n := 0
	for i := range items {
		t := &items[i]
		reset := parseResetMarker(t.CachedQuotaResetAfter)
		if reset == nil || !reset.Before(now) {
			continue // unparseable or already in the future
		}
		next := *reset
		for !next.After(now) {
			next = next.Add(24 * time.Hour)
		}
		if _, err := r.Update(ctx, t.Pool, t.ID, map[string]any{
			"cached_quota_reset_after": next.UTC().Format(time.RFC3339),
		}); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// parseResetMarker best-effort parses a quota reset marker into a time. Accepts
// epoch seconds (numeric string) or ISO-8601 (e.g. Adobe's available_until
// "2026-06-16T23:59:59.999Z"). Returns nil if unparseable.
func parseResetMarker(v string) *time.Time {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	if f, err := strconv.ParseFloat(v, 64); err == nil && f > 946684800 {
		t := time.Unix(int64(f), 0)
		return &t
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05.999Z07:00", "2006-01-02T15:04:05Z07:00"} {
		if t, err := time.Parse(layout, v); err == nil {
			return &t
		}
	}
	return nil
}
