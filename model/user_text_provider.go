package model

// UserTextProvider 保存用户自行接入的 OpenAI 兼容文本/音频模型接口配置，API Key 仅在服务端加密保存。
type UserTextProvider struct {
	ID              string   `json:"id" gorm:"primaryKey;size:64"`
	UserID          string   `json:"userId" gorm:"size:64;not null;index"`
	Modality        string   `json:"modality" gorm:"size:16;not null;default:text;index"`
	Name            string   `json:"name" gorm:"size:100;not null"`
	BaseURL         string   `json:"baseUrl" gorm:"size:512;not null"`
	APIKeyEncrypted string   `json:"-" gorm:"type:text;not null"`
	APIKeyHint      string   `json:"apiKeyHint" gorm:"size:64;not null"`
	Models          []string `json:"models" gorm:"serializer:json;type:text"`
	Enabled         bool     `json:"enabled" gorm:"not null;default:true"`
	CreatedAt       string   `json:"createdAt" gorm:"size:64"`
	UpdatedAt       string   `json:"updatedAt" gorm:"size:64"`
}
