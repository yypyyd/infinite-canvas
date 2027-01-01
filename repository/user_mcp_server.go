package repository

import (
	"encoding/json"
	"errors"

	"github.com/yypyyd/infinite-canvas/model"
	"gorm.io/gorm"
)

var (
	ErrUserMCPServerNotFound = errors.New("user mcp server not found")
	ErrUserMCPServerLimit    = errors.New("user mcp server limit exceeded")
)

func ListUserMCPServers(userID string) ([]model.UserMCPServer, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var items []model.UserMCPServer
	if err := db.Where("user_id = ?", userID).Order("created_at ASC, id ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	if items == nil {
		items = []model.UserMCPServer{}
	}
	return items, nil
}

func GetUserMCPServer(userID, id string) (model.UserMCPServer, bool, error) {
	db, err := DB()
	if err != nil {
		return model.UserMCPServer{}, false, err
	}
	var item model.UserMCPServer
	err = db.Where("user_id = ? AND id = ?", userID, id).First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.UserMCPServer{}, false, nil
	}
	return item, err == nil, err
}

func SaveUserMCPServer(item model.UserMCPServer, isCreate bool, limit int) (model.UserMCPServer, error) {
	db, err := DB()
	if err != nil {
		return model.UserMCPServer{}, err
	}
	if item.Tools == nil {
		item.Tools = []model.UserMCPTool{}
	}
	err = db.Transaction(func(tx *gorm.DB) error {
		if isCreate {
			var count int64
			if err := tx.Model(&model.UserMCPServer{}).Where("user_id = ?", item.UserID).Count(&count).Error; err != nil {
				return err
			}
			if limit > 0 && count >= int64(limit) {
				return ErrUserMCPServerLimit
			}
			return tx.Create(&item).Error
		}
		encodedTools, err := json.Marshal(item.Tools)
		if err != nil {
			return err
		}
		result := tx.Model(&model.UserMCPServer{}).
			Where("user_id = ? AND id = ?", item.UserID, item.ID).
			Updates(map[string]any{
				"name":                 item.Name,
				"endpoint":             item.Endpoint,
				"auth_type":            item.AuthType,
				"auth_header":          item.AuthHeader,
				"credential_encrypted": item.CredentialEncrypted,
				"credential_hint":      item.CredentialHint,
				"tools":                string(encodedTools),
				"enabled":              item.Enabled,
				"server_name":          item.ServerName,
				"server_version":       item.ServerVersion,
				"protocol_version":     item.ProtocolVersion,
				"last_status":          item.LastStatus,
				"last_error":           item.LastError,
				"last_tested_at":       item.LastTestedAt,
				"updated_at":           item.UpdatedAt,
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrUserMCPServerNotFound
		}
		return nil
	})
	return item, err
}

func DeleteUserMCPServer(userID, id string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	result := db.Where("user_id = ? AND id = ?", userID, id).Delete(&model.UserMCPServer{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrUserMCPServerNotFound
	}
	return nil
}
