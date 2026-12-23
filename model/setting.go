package model

import "encoding/json"

type SettingKey string

const (
	SettingKeyPublic  SettingKey = "public"
	SettingKeyPrivate SettingKey = "private"
)

// ModelChannel stores a private upstream channel.
type ModelChannel struct {
	ID         string         `json:"id,omitempty"`
	Protocol   string         `json:"protocol"`
	TemplateID string         `json:"templateId,omitempty"`
	Name       string         `json:"name"`
	BaseURL    string         `json:"baseUrl"`
	APIKey     string         `json:"apiKey"`
	Models     []ChannelModel `json:"models"`
	Weight     int            `json:"weight"`
	// Priority orders sources: higher goes first, a weighted pick runs
	// among sources of equal priority. Third-party channels default to 0.
	Priority int    `json:"priority"`
	Enabled  bool   `json:"enabled"`
	Remark   string `json:"remark"`
}

// ChannelModel stores one public model's upstream mapping and channel-specific capabilities.
type ChannelModel struct {
	QualityLevels []string `json:"qualityLevels,omitempty"`
	// Backgrounds / OutputFormats list non-default image outputs, e.g. transparent and gif.
	Backgrounds         []string               `json:"backgrounds,omitempty"`
	OutputFormats       []string               `json:"outputFormats,omitempty"`
	Model               string                 `json:"model"`
	UpstreamModel       string                 `json:"upstreamModel"`
	Modality            string                 `json:"modality"`
	Operations          []string               `json:"operations"`
	AspectRatios        []string               `json:"aspectRatios"`
	ResolutionTiers     []string               `json:"resolutionTiers"`
	Durations           []int                  `json:"durations"`
	MaxReferenceImages  int                    `json:"maxReferenceImages"`
	MaxReferenceVideos  int                    `json:"maxReferenceVideos"`
	MaxReferenceAudios  int                    `json:"maxReferenceAudios"`
	MaxReferenceMedia   int                    `json:"maxReferenceMedia"`
	SupportsAudioOutput bool                   `json:"supportsAudioOutput"`
	ReferenceMode       string                 `json:"referenceMode"`
	Workflow            *ComfyUIWorkflowConfig `json:"workflow,omitempty"`
	// Disabled takes this model out of the channel without deleting its mapping.
	Disabled bool `json:"disabled,omitempty"`
	// Priority and Weight override the channel values for this model only.
	Priority *int `json:"priority,omitempty"`
	Weight   *int `json:"weight,omitempty"`
}

// ComfyUIWorkflowConfig maps the unified generation request to one configured workflow.
type ComfyUIWorkflowConfig struct {
	WorkflowID      string `json:"workflowId"`
	RequestTemplate string `json:"requestTemplate"`
	ValueMaps       string `json:"valueMaps"`
}

type DiscoveredModel struct {
	ID                          string   `json:"id"`
	Kind                        string   `json:"kind"`
	Modality                    string   `json:"modality"`
	SupportedRatios             []string `json:"supportedRatios"`
	SupportedResolutions        []string `json:"supportedResolutions"`
	SupportedDurations          []int    `json:"supportedDurations"`
	MaxReferenceImages          int      `json:"maxReferenceImages"`
	MaxReferenceVideos          int      `json:"maxReferenceVideos"`
	MaxReferenceAudios          int      `json:"maxReferenceAudios"`
	MaxReferenceMedia           int      `json:"maxReferenceMedia"`
	SupportsAudioOutput         bool     `json:"supportsAudioOutput"`
	ReferenceMode               string   `json:"referenceMode"`
	ReferenceCapabilityProvided bool     `json:"referenceCapabilityProvided"`
	ReferenceVideosProvided     bool     `json:"referenceVideosProvided"`
	ReferenceAudiosProvided     bool     `json:"referenceAudiosProvided"`
	ReferenceMediaProvided      bool     `json:"referenceMediaProvided"`
	AudioOutputProvided         bool     `json:"audioOutputProvided"`
}

// ModelDefinition stores public model management metadata.
type ModelDefinition struct {
	QualityLevels []string `json:"qualityLevels,omitempty"`
	Backgrounds   []string `json:"backgrounds,omitempty"`
	OutputFormats []string `json:"outputFormats,omitempty"`
	ID            string   `json:"id"`
	// MaxImageCount caps images per request; 0 means no extra limit. It is
	// derived from the serving channels (the built-in pool renders one).
	MaxImageCount       int      `json:"maxImageCount,omitempty"`
	Name                string   `json:"name"`
	Modality            string   `json:"modality"`
	Operations          []string `json:"operations"`
	Enabled             bool     `json:"enabled"`
	Sort                int      `json:"sort"`
	AspectRatios        []string `json:"aspectRatios"`
	ResolutionTiers     []string `json:"resolutionTiers"`
	Durations           []int    `json:"durations"`
	MaxReferenceImages  int      `json:"maxReferenceImages"`
	MaxReferenceVideos  int      `json:"maxReferenceVideos"`
	MaxReferenceAudios  int      `json:"maxReferenceAudios"`
	MaxReferenceMedia   int      `json:"maxReferenceMedia"`
	SupportsAudioOutput bool     `json:"supportsAudioOutput"`
	ReferenceMode       string   `json:"referenceMode"`
	Remark              string   `json:"remark"`
	// SupportsTools 标记文本模型是否支持 function calling；nil 表示未标注，画布 Agent 视为支持。
	SupportsTools *bool `json:"supportsTools,omitempty"`
}

// PublicAPIModel describes one non-text model exposed to API Key callers.
type PublicAPIModel struct {
	QualityLevels       []string `json:"qualityLevels,omitempty"`
	Backgrounds         []string `json:"backgrounds,omitempty"`
	OutputFormats       []string `json:"outputFormats,omitempty"`
	ID                  string   `json:"id"`
	Object              string   `json:"object"`
	Created             int64    `json:"created"`
	OwnedBy             string   `json:"owned_by"`
	Name                string   `json:"name"`
	Modality            string   `json:"modality"`
	Operations          []string `json:"operations"`
	AspectRatios        []string `json:"aspectRatios"`
	ResolutionTiers     []string `json:"resolutionTiers"`
	Durations           []int    `json:"durations"`
	MaxReferenceImages  int      `json:"max_reference_images"`
	MaxReferenceVideos  int      `json:"max_reference_videos"`
	MaxReferenceAudios  int      `json:"max_reference_audios"`
	MaxReferenceMedia   int      `json:"max_reference_media"`
	SupportsAudioOutput bool     `json:"supports_audio_output"`
	ReferenceMode       string   `json:"reference_mode"`
}

type PublicAPIModelList struct {
	Object string           `json:"object"`
	Data   []PublicAPIModel `json:"data"`
}

// PricingRule stores model credit billing rules.
type PricingRule struct {
	Model           string  `json:"model"`
	Modality        string  `json:"modality"`
	Operation       string  `json:"operation"`
	Unit            string  `json:"unit"`
	ResolutionTier  string  `json:"resolutionTier"`
	BillingMode     string  `json:"billingMode"`
	Credits         int     `json:"credits"`
	MinCredits      int     `json:"minCredits"`
	ModelRatio      float64 `json:"modelRatio"`
	CompletionRatio float64 `json:"completionRatio"`
	Enabled         bool    `json:"enabled"`
	// Draft marks a placeholder rule created for an unpriced pool spec. It is
	// never enabled or used for billing until an admin sets a price and clears it.
	Draft  bool   `json:"draft,omitempty"`
	Remark string `json:"remark"`
}

// PublicModelChannelSetting stores frontend-visible model channel settings.
type PublicModelChannelSetting struct {
	AvailableModels   []string            `json:"availableModels"`
	Models            []ModelDefinition   `json:"models"`
	PricingRules      []PricingRule       `json:"pricingRules"`
	GroupRatios       map[string]float64  `json:"groupRatios"`
	ModelAspectRatios map[string][]string `json:"modelAspectRatios"`
	DefaultModel      string              `json:"defaultModel"`
	DefaultImageModel string              `json:"defaultImageModel"`
	DefaultVideoModel string              `json:"defaultVideoModel"`
	DefaultTextModel  string              `json:"defaultTextModel"`
	SystemPrompt      string              `json:"systemPrompt"`
}

// PublicSetting stores frontend-visible settings.
type PublicSetting struct {
	ModelChannel   PublicModelChannelSetting `json:"modelChannel"`
	Auth           PublicAuthSetting         `json:"auth"`
	Access         PublicAccessSetting       `json:"access"`
	Announcements  AnnouncementSetting       `json:"announcements"`
	CheckIn        CheckInSetting            `json:"checkIn"`
	API            PublicAPISetting          `json:"api"`
	FileMaxAgeDays int                       `json:"fileMaxAgeDays,omitempty"`
}

type PublicAccessSetting struct {
	BlockChina bool `json:"blockChina"`
}

type PublicAPISetting struct {
	KeyConcurrency       int      `json:"keyConcurrency"`
	WebConcurrency       *int     `json:"webConcurrency,omitempty"`
	APIKeyEnabled        *bool    `json:"apiKeyEnabled,omitempty"`
	WebBillingRatio      *float64 `json:"webBillingRatio,omitempty"`
	WebVideoBillingRatio *float64 `json:"webVideoBillingRatio,omitempty"`
	APIKeyBillingRatio   *float64 `json:"apiKeyBillingRatio,omitempty"`
}

type PublicAuthSetting struct {
	AllowRegister          *bool    `json:"allowRegister"`
	EmailVerification      bool     `json:"emailVerification"`
	EmailDomainRestriction bool     `json:"emailDomainRestriction"`
	EmailDomains           []string `json:"emailDomains"`
	NewUserReward          bool     `json:"newUserReward"`
	NewUserRewardCredits   int      `json:"newUserRewardCredits"`
}

type Announcement struct {
	ID        int    `json:"id"`
	Title     string `json:"title"`
	Content   string `json:"content"`
	Type      string `json:"type"`
	PublishAt string `json:"publishAt"`
	Enabled   bool   `json:"enabled"`
}

type AnnouncementSetting struct {
	Enabled bool           `json:"enabled"`
	Items   []Announcement `json:"items"`
}

type CheckInSetting struct {
	Enabled       bool `json:"enabled"`
	Reward        bool `json:"reward"`
	RewardCredits int  `json:"rewardCredits"`
}

// PrivateSetting stores backend-only settings.
type PrivateSetting struct {
	Channels          []ModelChannel         `json:"channels"`
	ProtocolTemplates []ProtocolTemplate     `json:"protocolTemplates"`
	Storage           StorageSetting         `json:"storage"`
	PromptSync        PromptSyncSetting      `json:"promptSync"`
	Email             EmailSetting           `json:"email"`
	Payment           PaymentSetting         `json:"payment"`
	Referral          ReferralSetting        `json:"referral"`
	OperationsAlerts  OperationsAlertSetting `json:"operationsAlerts"`
	// PoolModelAliases is legacy global alias list. Prefer BuiltinProviders[].ModelMappings.
	// nil means "not sent" and keeps the saved list; migration copies into providers.
	PoolModelAliases []PoolModelAlias `json:"poolModelAliases"`
	// BuiltinPool is the legacy single virtual pool source. Prefer BuiltinProviders.
	// nil means "not sent" and keeps the saved value.
	BuiltinPool *BuiltinPoolSource `json:"builtinPool,omitempty"`
	// BuiltinProviders configures ChatGPT/Grok/BytePlus/Adobe as first-class
	// channels (NewAPI-style). Empty means use defaults + migrate from BuiltinPool.
	BuiltinProviders []BuiltinProviderSource `json:"builtinProviders,omitempty"`
}

// BuiltinProviderSource is one built-in provider channel's site-side settings.
type BuiltinProviderSource struct {
	Provider string `json:"provider"`
	Enabled  *bool  `json:"enabled,omitempty"`
	Priority *int   `json:"priority,omitempty"`
	Weight   *int   `json:"weight,omitempty"`
	// Models overrides priority/weight/disabled for one public model on this provider.
	Models []BuiltinPoolModelSource `json:"models,omitempty"`
	// ModelMappings is per-channel model mapping (replaces global PoolModelAliases).
	ModelMappings []PoolModelAlias `json:"modelMappings,omitempty"`
}

// BuiltinPoolSource sets the pool's enable switch, priority and weight, with
// optional per-public-model overrides. Unset values use the defaults, which
// keep the pool ahead of third-party channels.
type BuiltinPoolSource struct {
	Enabled  *bool                    `json:"enabled,omitempty"`
	Priority *int                     `json:"priority,omitempty"`
	Weight   *int                     `json:"weight,omitempty"`
	Models   []BuiltinPoolModelSource `json:"models,omitempty"`
}

// BuiltinPoolModelSource overrides the pool source for one public model.
type BuiltinPoolModelSource struct {
	Model    string `json:"model"`
	Disabled bool   `json:"disabled,omitempty"`
	Priority *int   `json:"priority,omitempty"`
	Weight   *int   `json:"weight,omitempty"`
}

// PoolModelAlias serves the public model Name from the built-in account pool
// model Target (a gateway logical model ID). The alias inherits the target's
// capabilities; requests are forwarded with the target ID. Third-party
// channels may serve the same Name too.
type PoolModelAlias struct {
	Name    string `json:"name"`
	Target  string `json:"target"`
	Enabled bool   `json:"enabled"`
	Remark  string `json:"remark"`
}

type StorageSetting struct {
	Driver                   string `json:"driver"`
	RetentionDays            int    `json:"retentionDays"`
	MaxAgeDays               int    `json:"maxAgeDays"`
	LocalPath                string `json:"localPath"`
	QiniuAccessKey           string `json:"qiniuAccessKey"`
	QiniuSecretKey           string `json:"qiniuSecretKey"`
	QiniuBucket              string `json:"qiniuBucket"`
	QiniuRegion              string `json:"qiniuRegion"`
	QiniuDownloadDomain      string `json:"qiniuDownloadDomain"`
	QiniuSecretKeyConfigured bool   `json:"qiniuSecretKeyConfigured"`
}

type OperationsAlertSetting struct {
	Enabled                              *bool  `json:"enabled"`
	BatchQueuedThreshold                 *int64 `json:"batchQueuedThreshold"`
	BatchExpiredLeasesThreshold          *int64 `json:"batchExpiredLeasesThreshold"`
	EmailPendingThreshold                *int64 `json:"emailPendingThreshold"`
	EmailFailedThreshold                 *int64 `json:"emailFailedThreshold"`
	EmailExpiredLeasesThreshold          *int64 `json:"emailExpiredLeasesThreshold"`
	ObjectDeletionPendingThreshold       *int64 `json:"objectDeletionPendingThreshold"`
	ObjectDeletionFailedThreshold        *int64 `json:"objectDeletionFailedThreshold"`
	ObjectDeletionExpiredLeasesThreshold *int64 `json:"objectDeletionExpiredLeasesThreshold"`
}

type EmailSetting struct {
	SMTPHost           string `json:"smtpHost"`
	SMTPPort           int    `json:"smtpPort"`
	SMTPUsername       string `json:"smtpUsername"`
	SMTPPassword       string `json:"smtpPassword"`
	SMTPFromEmail      string `json:"smtpFromEmail"`
	SMTPFromName       string `json:"smtpFromName"`
	SMTPSecurity       string `json:"smtpSecurity"`
	PasswordConfigured bool   `json:"passwordConfigured"`
}

type PromptSyncSetting struct {
	Enabled *bool  `json:"enabled"`
	Cron    string `json:"cron"`
}

// Setting stores a JSON settings row.
type Setting struct {
	Key       SettingKey      `json:"key" gorm:"primaryKey"`
	Value     json.RawMessage `json:"value" gorm:"serializer:json"`
	CreatedAt string          `json:"createdAt"`
	UpdatedAt string          `json:"updatedAt"`
}

// Settings stores public and private settings together.
type Settings struct {
	Public  PublicSetting  `json:"public"`
	Private PrivateSetting `json:"private"`
}
