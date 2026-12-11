package repo

import (
	"context"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/yypyyd/infinite-canvas/gateway/internal/model"
	"gorm.io/gorm"
)

const siteSettingCachePrefix = "setting:"

// siteSettingCacheTTL is a safety-net expiry; writes invalidate eagerly, so this
// only bounds staleness if an invalidation is ever missed (e.g. Redis blip).
const siteSettingCacheTTL = 5 * time.Minute

// siteSettingLocalTTL bounds in-process caching when Redis is absent or to avoid
// redundant round-trips on the hot dispatch path.
const siteSettingLocalTTL = 5 * time.Second

type localSiteSettingEntry struct {
	value     string
	expiresAt int64
}

type SiteSettingRepository struct {
	db    *gorm.DB
	cache *redis.Client

	mu    sync.RWMutex
	local map[string]localSiteSettingEntry
}

// NewSiteSettingRepository wires the config KV store. cache may be nil, in which
// case the repository uses a short in-process TTL cache backed by DB.
func NewSiteSettingRepository(db *gorm.DB, cache *redis.Client) *SiteSettingRepository {
	return &SiteSettingRepository{
		db:    db,
		cache: cache,
		local: map[string]localSiteSettingEntry{},
	}
}

func (r *SiteSettingRepository) cacheKey(key string) string {
	return siteSettingCachePrefix + key
}

func (r *SiteSettingRepository) localGet(key string, nowNano int64) (string, bool) {
	r.mu.RLock()
	entry, ok := r.local[key]
	r.mu.RUnlock()
	if ok && entry.expiresAt > nowNano {
		return entry.value, true
	}
	return "", false
}

func (r *SiteSettingRepository) localSet(key, value string, expiresAt int64) {
	r.mu.Lock()
	if r.local == nil {
		r.local = map[string]localSiteSettingEntry{}
	}
	r.local[key] = localSiteSettingEntry{value: value, expiresAt: expiresAt}
	r.mu.Unlock()
}

func (r *SiteSettingRepository) GetValue(ctx context.Context, key string) (string, error) {
	nowNano := time.Now().UnixNano()
	if v, ok := r.localGet(key, nowNano); ok {
		return v, nil
	}
	if r.cache != nil {
		if v, err := r.cache.Get(ctx, r.cacheKey(key)).Result(); err == nil {
			r.localSet(key, v, nowNano+int64(siteSettingLocalTTL))
			return v, nil
		}
		// redis.Nil (miss) or any transient cache error -> fall through to DB.
	}

	value := ""
	var setting model.SiteSetting
	if err := r.db.WithContext(ctx).First(&setting, "key = ?", key).Error; err != nil {
		if err != gorm.ErrRecordNotFound {
			return "", err
		}
		// Not found stays as "" — still cached below to absorb repeated misses.
	} else {
		value = setting.Value
	}

	r.localSet(key, value, nowNano+int64(siteSettingLocalTTL))
	if r.cache != nil {
		_ = r.cache.Set(ctx, r.cacheKey(key), value, siteSettingCacheTTL).Err()
	}
	return value, nil
}

// GetValues fetches multiple setting keys with one batch DB query for any
// local cache misses, collapsing 12-24 serial lookups into a single query.
func (r *SiteSettingRepository) GetValues(ctx context.Context, keys []string) (map[string]string, error) {
	out := make(map[string]string, len(keys))
	if len(keys) == 0 {
		return out, nil
	}
	nowNano := time.Now().UnixNano()
	missing := make([]string, 0, len(keys))
	r.mu.RLock()
	for _, key := range keys {
		if entry, ok := r.local[key]; ok && entry.expiresAt > nowNano {
			out[key] = entry.value
		} else {
			missing = append(missing, key)
		}
	}
	r.mu.RUnlock()
	if len(missing) == 0 {
		return out, nil
	}

	var rows []model.SiteSetting
	if err := r.db.WithContext(ctx).Where("key IN ?", missing).Find(&rows).Error; err != nil {
		return nil, err
	}
	found := make(map[string]string, len(rows))
	for _, row := range rows {
		found[row.Key] = row.Value
	}
	expiresAt := nowNano + int64(siteSettingLocalTTL)
	r.mu.Lock()
	if r.local == nil {
		r.local = map[string]localSiteSettingEntry{}
	}
	for _, key := range missing {
		val := found[key]
		out[key] = val
		r.local[key] = localSiteSettingEntry{value: val, expiresAt: expiresAt}
	}
	r.mu.Unlock()
	if r.cache != nil {
		for _, key := range missing {
			_ = r.cache.Set(ctx, r.cacheKey(key), out[key], siteSettingCacheTTL).Err()
		}
	}
	return out, nil
}

func (r *SiteSettingRepository) UpsertValue(ctx context.Context, key, value string) error {
	if err := r.db.WithContext(ctx).Save(&model.SiteSetting{
		Key:   key,
		Value: value,
	}).Error; err != nil {
		return err
	}
	r.invalidate(ctx, key)
	return nil
}

func (r *SiteSettingRepository) UpsertValues(ctx context.Context, values map[string]string) error {
	if err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for key, value := range values {
			if err := tx.Save(&model.SiteSetting{
				Key:   key,
				Value: value,
			}).Error; err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	for key := range values {
		r.invalidate(ctx, key)
	}
	return nil
}

// invalidate drops the cached entry so the next read repopulates from the DB.
// Deleting (rather than overwriting) keeps writes simple and race-tolerant.
func (r *SiteSettingRepository) invalidate(ctx context.Context, key string) {
	r.mu.Lock()
	delete(r.local, key)
	r.mu.Unlock()
	if r.cache == nil {
		return
	}
	_ = r.cache.Del(ctx, r.cacheKey(key)).Err()
}
