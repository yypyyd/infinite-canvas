package model

import "encoding/json"

type GenerationTaskStatus string
type CreditSource string

const (
	GenerationTaskStatusRunning GenerationTaskStatus = "running"
	GenerationTaskStatusSuccess GenerationTaskStatus = "success"
	GenerationTaskStatusFailed  GenerationTaskStatus = "failed"
)

// PricingSnapshot records the exact pricing inputs and result used when a request is charged.
type PricingSnapshot struct {
	Model           string   `json:"model"`
	Modality        string   `json:"modality"`
	Operation       string   `json:"operation"`
	Unit            string   `json:"unit"`
	ResolutionTier  string   `json:"resolutionTier"`
	Quantity        int      `json:"quantity"`
	BillingMode     string   `json:"billingMode"`
	RuleCredits     int      `json:"ruleCredits"`
	MinCredits      int      `json:"minCredits"`
	ModelRatio      float64  `json:"modelRatio"`
	CompletionRatio float64  `json:"completionRatio"`
	RuleEnabled     bool     `json:"ruleEnabled"`
	UserGroup       string   `json:"userGroup"`
	GroupRatio      float64  `json:"groupRatio"`
	UserSpecRatio   *float64 `json:"userSpecRatio,omitempty"`
	Channel         string   `json:"channel,omitempty"`
	ChannelRatio    *float64 `json:"channelRatio,omitempty"`
	EffectiveRatio  float64  `json:"effectiveRatio"`
	Source          string   `json:"source"`
	Credits         int      `json:"credits"`
}

const (
	CreditSourcePersonal     CreditSource = "personal"
	CreditSourceOrganization CreditSource = "organization"
)

// GenerationTask records backend model requests for user task center and admin operations.
type GenerationTask struct {
	PublicUserID     *int64                      `json:"publicUserId,omitempty" gorm:"->;-:migration"`
	ID               string                      `json:"id" gorm:"primaryKey"`
	OrganizationID   string                      `json:"organizationId" gorm:"index;uniqueIndex:idx_generation_task_request"`
	UserID           string                      `json:"userId" gorm:"index;uniqueIndex:idx_generation_task_request;index:idx_gen_task_user_status_key,priority:1"`
	RequestID        string                      `json:"requestId" gorm:"size:191;uniqueIndex:idx_generation_task_request"`
	APIKeyID         string                      `json:"-" gorm:"size:191;index:idx_gen_task_user_status_key,priority:3"`
	BatchJobID       string                      `json:"batchJobId,omitempty" gorm:"index"`
	BatchItemID      string                      `json:"batchItemId,omitempty" gorm:"index"`
	Model            string                      `json:"model" gorm:"index"`
	UpstreamModel    string                      `json:"upstreamModel"`
	ChannelName      string                      `json:"channelName" gorm:"index"`
	ChannelID        string                      `json:"channelId,omitempty" gorm:"size:191;index"`
	Path             string                      `json:"path"`
	Modality         string                      `json:"modality" gorm:"index"`
	Operation        string                      `json:"operation"`
	ResolutionTier   string                      `json:"resolutionTier"`
	Quantity         int                         `json:"quantity"`
	Credits          int                         `json:"credits"`
	PricingSnapshot  PricingSnapshot             `json:"-" gorm:"serializer:json;type:text"`
	CreditSource     CreditSource                `json:"creditSource" gorm:"size:16;not null;default:personal;index"`
	Status           GenerationTaskStatus        `json:"status" gorm:"index;index:idx_gen_task_user_status_key,priority:2"`
	UpstreamTaskID   string                      `json:"-" gorm:"index"`
	ProtocolSnapshot *GenerationProtocolSnapshot `json:"-" gorm:"serializer:json"`
	ResultJSON       string                      `json:"-"`
	StorageKeys      []string                    `json:"storageKeys,omitempty" gorm:"serializer:json;type:text"`
	ErrorMessage     string                      `json:"errorMessage" gorm:"type:text"`
	DurationMs       int64                       `json:"durationMs"`
	CreatedAt        string                      `json:"createdAt" gorm:"index"`
	UpdatedAt        string                      `json:"updatedAt" gorm:"index"`

	ReconcileLeaseToken     string `json:"-"`
	ReconcileLeaseExpiresAt string `json:"-" gorm:"not null;default:'';index"`
	ReconcileAfter          string `json:"-" gorm:"not null;default:'';index"`

	// PoolAccount names the built-in pool account that served the task. Filled
	// only for admin views; not stored.
	PoolAccount string `json:"poolAccount,omitempty" gorm:"-"`
}

type GenerationTaskRecovery struct {
	RequestID      string               `json:"requestId"`
	Model          string               `json:"model"`
	Modality       string               `json:"modality"`
	Path           string               `json:"path"`
	Status         GenerationTaskStatus `json:"status"`
	UpstreamTaskID string               `json:"upstreamTaskId,omitempty"`
	Result         json.RawMessage      `json:"result,omitempty"`
	StorageKeys    []string             `json:"storageKeys,omitempty"`
	ErrorMessage   string               `json:"errorMessage,omitempty"`
	CreatedAt      string               `json:"createdAt"`
	UpdatedAt      string               `json:"updatedAt"`
}

type AdminGeneratedMedia struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	MimeType string `json:"mimeType"`
}

type AdminGenerationActivity struct {
	ID           string                `json:"id"`
	Kind         string                `json:"kind"`
	CreatedAt    string                `json:"createdAt"`
	UserID       string                `json:"userId"`
	PublicUserID *int64                `json:"publicUserId"`
	Username     string                `json:"username"`
	Task         *GenerationTask       `json:"task,omitempty" gorm:"-"`
	Media        []AdminGeneratedMedia `json:"media,omitempty" gorm:"-"`
	CreditLogs   []CreditLog           `json:"creditLogs" gorm:"-"`
}

type AdminGenerationActivityList struct {
	Items []AdminGenerationActivity `json:"items"`
	Total int64                     `json:"total"`
}

type GenerationTaskList struct {
	Items []GenerationTask `json:"items"`
	Total int              `json:"total"`
}

type DashboardMetric struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Value int64  `json:"value"`
}

type DashboardNameValue struct {
	Name  string `json:"name"`
	Value int64  `json:"value"`
}

type DashboardSeriesPoint struct {
	Label   string `json:"label"`
	Tasks   int64  `json:"tasks"`
	Success int64  `json:"success"`
	Failed  int64  `json:"failed"`
	Credits int64  `json:"credits"`
}

type AdminDashboard struct {
	GeneratedAt    string                 `json:"generatedAt"`
	Metrics        []DashboardMetric      `json:"metrics"`
	Hourly         []DashboardSeriesPoint `json:"hourly"`
	Daily          []DashboardSeriesPoint `json:"daily"`
	Statuses       []DashboardNameValue   `json:"statuses"`
	Modalities     []DashboardNameValue   `json:"modalities"`
	RecentTasks    []GenerationTask       `json:"recentTasks"`
	TopModels      []DashboardNameValue   `json:"topModels"`
	ChannelErrors  []DashboardNameValue   `json:"channelErrors"`
	RecentFailures []GenerationTask       `json:"recentFailures"`
}
