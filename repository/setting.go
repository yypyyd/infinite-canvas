package repository

import (
	"encoding/json"
	"sync/atomic"
	"time"

	"github.com/yypyyd/infinite-canvas/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const settingsCacheTTL = 5 * time.Second

type cachedSettingsSnapshot struct {
	db         *gorm.DB
	publicRaw  []byte
	privateRaw []byte
	expiresAt  int64
}

var settingsSnapshotCache atomic.Pointer[cachedSettingsSnapshot]

// InvalidateSettingsCache drops the in-process settings snapshot so the next
// GetSettings reads fresh rows from the database.
func InvalidateSettingsCache() {
	settingsSnapshotCache.Store(nil)
}

func decodeSettingsSnapshot(publicRaw, privateRaw []byte) model.Settings {
	result := model.Settings{}
	if len(privateRaw) > 0 {
		_ = json.Unmarshal(privateRaw, &result.Private)
	}
	if len(publicRaw) > 0 {
		_ = json.Unmarshal(publicRaw, &result.Public)
	}
	return result
}

// GetSettings 返回 public 和 private 两行配置。
func GetSettings() (model.Settings, error) {
	db, err := DB()
	if err != nil {
		return model.Settings{}, err
	}
	nowNano := time.Now().UnixNano()
	if cached := settingsSnapshotCache.Load(); cached != nil && cached.db == db && cached.expiresAt > nowNano {
		return decodeSettingsSnapshot(cached.publicRaw, cached.privateRaw), nil
	}
	var items []model.Setting
	if err := db.Find(&items).Error; err != nil {
		return model.Settings{}, err
	}
	var publicRaw, privateRaw []byte
	for _, item := range items {
		if item.Key == model.SettingKeyPrivate {
			privateRaw = append([]byte(nil), item.Value...)
		} else if item.Key == model.SettingKeyPublic {
			publicRaw = append([]byte(nil), item.Value...)
		}
	}
	settingsSnapshotCache.Store(&cachedSettingsSnapshot{
		db:         db,
		publicRaw:  publicRaw,
		privateRaw: privateRaw,
		expiresAt:  nowNano + int64(settingsCacheTTL),
	})
	return decodeSettingsSnapshot(publicRaw, privateRaw), nil
}

// SaveSettings 保存 public 和 private 两行配置。
func SaveSettings(settings model.Settings, now string) (model.Settings, error) {
	db, err := DB()
	if err != nil {
		return settings, err
	}
	publicValue, _ := json.Marshal(settings.Public)
	privateValue, _ := json.Marshal(settings.Private)
	items := []model.Setting{
		{Key: model.SettingKeyPublic, Value: publicValue, CreatedAt: now, UpdatedAt: now},
		{Key: model.SettingKeyPrivate, Value: privateValue, CreatedAt: now, UpdatedAt: now},
	}
	err = db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "key"}},
		DoUpdates: clause.AssignmentColumns([]string{"value", "updated_at"}),
	}).Create(&items).Error
	if err == nil {
		settingsSnapshotCache.Store(&cachedSettingsSnapshot{
			db:         db,
			publicRaw:  append([]byte(nil), publicValue...),
			privateRaw: append([]byte(nil), privateValue...),
			expiresAt:  time.Now().Add(settingsCacheTTL).UnixNano(),
		})
	} else {
		InvalidateSettingsCache()
	}
	return settings, err
}
