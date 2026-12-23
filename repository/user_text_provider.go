package repository

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/yypyyd/infinite-canvas/model"
	"gorm.io/gorm"
)

var (
	ErrUserTextProviderNotFound = errors.New("user text provider not found")
	ErrUserTextProviderLimit    = errors.New("user text provider limit exceeded")
)

func ListUserTextProviders(userID string) ([]model.UserTextProvider, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var items []model.UserTextProvider
	if err := db.Where("user_id = ?", userID).Order("created_at ASC, id ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	if items == nil {
		items = []model.UserTextProvider{}
	}
	return items, nil
}

func GetUserTextProvider(userID, id string) (model.UserTextProvider, bool, error) {
	db, err := DB()
	if err != nil {
		return model.UserTextProvider{}, false, err
	}
	var item model.UserTextProvider
	err = db.Where("user_id = ? AND id = ?", userID, id).First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.UserTextProvider{}, false, nil
	}
	return item, err == nil, err
}

func SaveUserTextProvider(item model.UserTextProvider, isCreate bool, limit int) (model.UserTextProvider, error) {
	db, err := DB()
	if err != nil {
		return model.UserTextProvider{}, err
	}
	err = db.Transaction(func(tx *gorm.DB) error {
		if isCreate {
			var count int64
			if err := tx.Model(&model.UserTextProvider{}).Where("user_id = ?", item.UserID).Count(&count).Error; err != nil {
				return err
			}
			if limit > 0 && count >= int64(limit) {
				return ErrUserTextProviderLimit
			}
			return tx.Create(&item).Error
		}
		encodedModels, err := json.Marshal(item.Models)
		if err != nil {
			return err
		}
		result := tx.Model(&model.UserTextProvider{}).
			Where("user_id = ? AND id = ?", item.UserID, item.ID).
			Updates(map[string]any{
				"modality":          item.Modality,
				"name":              item.Name,
				"base_url":          item.BaseURL,
				"api_key_encrypted": item.APIKeyEncrypted,
				"api_key_hint":      item.APIKeyHint,
				"models":            string(encodedModels),
				"enabled":           item.Enabled,
				"updated_at":        item.UpdatedAt,
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrUserTextProviderNotFound
		}
		return nil
	})
	return item, err
}

func repairUserTextProviderModels(db *gorm.DB) error {
	var rows []struct {
		ID     string
		Models string
	}
	if err := db.Table("user_text_providers").Select("id, models").Find(&rows).Error; err != nil {
		return err
	}
	for _, row := range rows {
		trimmed := strings.TrimSpace(row.Models)
		if trimmed == "" {
			continue
		}
		var parsed []string
		if json.Unmarshal([]byte(trimmed), &parsed) == nil {
			continue
		}
		fixed, err := json.Marshal([]string{trimmed})
		if err != nil {
			return err
		}
		if err := db.Table("user_text_providers").Where("id = ?", row.ID).Update("models", string(fixed)).Error; err != nil {
			return err
		}
	}
	return nil
}

func DeleteUserTextProvider(userID, id string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	result := db.Where("user_id = ? AND id = ?", userID, id).Delete(&model.UserTextProvider{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrUserTextProviderNotFound
	}
	return nil
}
