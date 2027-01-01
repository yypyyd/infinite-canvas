package model

// CanvasComposeJob 记录云端合片异步任务的结果，避免长时间渲染占用同步 HTTP 连接。
type CanvasComposeJob struct {
	ID             string `json:"id" gorm:"primaryKey;size:64"`
	UserID         string `json:"userId" gorm:"size:64;not null;index"`
	OrganizationID string `json:"organizationId" gorm:"size:64;not null"`
	Status         string `json:"status" gorm:"size:16;not null;index"`
	ResultJSON     string `json:"-" gorm:"type:text;not null"`
	ErrorMessage   string `json:"error,omitempty" gorm:"type:text;not null"`
	CreatedAt      string `json:"createdAt" gorm:"size:64;not null;index"`
	UpdatedAt      string `json:"updatedAt" gorm:"size:64;not null"`
}
