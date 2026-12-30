package model

type DramaAssetKind string

const (
	DramaAssetKindCharacter DramaAssetKind = "character"
	DramaAssetKindScene     DramaAssetKind = "scene"
	DramaAssetKindProp      DramaAssetKind = "prop"
)

type DramaEpisodeStatus string

const (
	DramaEpisodeStatusDraft     DramaEpisodeStatus = "draft"
	DramaEpisodeStatusRunning   DramaEpisodeStatus = "running"
	DramaEpisodeStatusReview    DramaEpisodeStatus = "review"
	DramaEpisodeStatusCompleted DramaEpisodeStatus = "completed"
	DramaEpisodeStatusFailed    DramaEpisodeStatus = "failed"
	DramaEpisodeStatusCancelled DramaEpisodeStatus = "cancelled"
)

type DramaPipelineStage string

const (
	DramaPipelineStageIdle      DramaPipelineStage = "idle"
	DramaPipelineStageScript    DramaPipelineStage = "script"
	DramaPipelineStageAssets    DramaPipelineStage = "assets"
	DramaPipelineStageKeyframes DramaPipelineStage = "keyframes"
	DramaPipelineStageVideos    DramaPipelineStage = "videos"
	DramaPipelineStageInspect   DramaPipelineStage = "inspect"
	DramaPipelineStageCompose   DramaPipelineStage = "compose"
	DramaPipelineStageDone      DramaPipelineStage = "done"
)

type DramaSubtitleLine struct {
	Text     string  `json:"text"`
	StartSec float64 `json:"startSec"`
	EndSec   float64 `json:"endSec"`
}

type DramaStylePreset struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Description string `json:"description"`
	StylePrompt string `json:"stylePrompt"`
}

type DramaProject struct {
	ID              string `json:"id" gorm:"primaryKey"`
	OrganizationID  string `json:"organizationId" gorm:"not null;index"`
	UserID          string `json:"userId" gorm:"index"`
	Title           string `json:"title"`
	Description     string `json:"description" gorm:"type:text"`
	AspectRatio     string `json:"aspectRatio"`
	Resolution      string `json:"resolution"`
	StyleKey        string `json:"styleKey"`
	StylePrompt     string `json:"stylePrompt" gorm:"type:text"`
	WorldSummary    string `json:"worldSummary" gorm:"type:text"`
	VoiceMode       string `json:"voiceMode"`
	PaceStyle       string `json:"paceStyle"` // standard | fast
	TextModel       string `json:"textModel"`
	ImageModel      string `json:"imageModel"`
	VideoModel      string `json:"videoModel"`
	AudioModel      string `json:"audioModel"`
	CoverStorageKey string `json:"coverStorageKey"`
	EpisodeCount    int    `json:"episodeCount" gorm:"-"`
	AssetCount      int    `json:"assetCount" gorm:"-"`
	CreatedAt       string `json:"createdAt"`
	UpdatedAt       string `json:"updatedAt" gorm:"index"`
}

type DramaAsset struct {
	ID                 string         `json:"id" gorm:"primaryKey"`
	OrganizationID     string         `json:"organizationId" gorm:"not null;index"`
	ProjectID          string         `json:"projectId" gorm:"not null;index"`
	Kind               DramaAssetKind `json:"kind" gorm:"index"`
	Name               string         `json:"name"`
	Description        string         `json:"description" gorm:"type:text"`
	LockPrompt         string         `json:"lockPrompt" gorm:"type:text"`
	ImageStorageKey    string         `json:"imageStorageKey"`
	VoiceID            string         `json:"voiceId"`
	VoiceInstructions  string         `json:"voiceInstructions" gorm:"type:text"`
	RefAudioStorageKey string         `json:"refAudioStorageKey"`
	Status             string         `json:"status" gorm:"index"`
	ActiveRequestID    string         `json:"-" gorm:"index"`
	ErrorMessage       string         `json:"errorMessage" gorm:"type:text"`
	Locked             bool           `json:"locked"`
	CreatedAt          string         `json:"createdAt"`
	UpdatedAt          string         `json:"updatedAt"`
}

type DramaVolume struct {
	ID                     string `json:"id" gorm:"primaryKey"`
	OrganizationID         string `json:"organizationId" gorm:"not null;index"`
	ProjectID              string `json:"projectId" gorm:"not null;index"`
	VolumeNo               int    `json:"volumeNo" gorm:"index"`
	Title                  string `json:"title"`
	Outline                string `json:"outline" gorm:"type:text"`
	Highlights             string `json:"highlights" gorm:"type:text"`
	Summary                string `json:"summary" gorm:"type:text"`
	PaceMode               string `json:"paceMode"`
	Status                 string `json:"status" gorm:"index"`
	AdaptMessage           string `json:"adaptMessage" gorm:"type:text"`
	AdaptError             string `json:"adaptError" gorm:"type:text"`
	AdaptCheckpoint        string `json:"-" gorm:"type:text"`
	AdaptRunID             string `json:"-"`
	CanResume              bool   `json:"canResume" gorm:"-"`
	ResumeReplaceUnstarted *bool  `json:"resumeReplaceUnstarted,omitempty" gorm:"-"`
	ChapterCount           int    `json:"chapterCount" gorm:"-"`
	WordCount              int    `json:"wordCount" gorm:"-"`
	EpisodeCount           int    `json:"episodeCount" gorm:"-"`
	CreatedAt              string `json:"createdAt"`
	UpdatedAt              string `json:"updatedAt"`
}

type DramaSourceChapter struct {
	ID             string `json:"id" gorm:"primaryKey"`
	OrganizationID string `json:"organizationId" gorm:"not null;index"`
	ProjectID      string `json:"projectId" gorm:"not null;index"`
	VolumeID       string `json:"volumeId" gorm:"not null;index"`
	ChapterNo      int    `json:"chapterNo" gorm:"index"`
	Title          string `json:"title"`
	Content        string `json:"content" gorm:"type:text"`
	WordCount      int    `json:"wordCount"`
	CreatedAt      string `json:"createdAt"`
	UpdatedAt      string `json:"updatedAt"`
}

type DramaEpisode struct {
	ID                 string             `json:"id" gorm:"primaryKey"`
	OrganizationID     string             `json:"organizationId" gorm:"not null;index"`
	ProjectID          string             `json:"projectId" gorm:"not null;index"`
	VolumeID           string             `json:"volumeId" gorm:"index"`
	UserID             string             `json:"userId" gorm:"index"`
	EpisodeNo          int                `json:"episodeNo" gorm:"index"`
	Title              string             `json:"title"`
	SourceChapterRange string             `json:"sourceChapterRange"`
	HookNote           string             `json:"hookNote" gorm:"type:text"`
	Script             string             `json:"script" gorm:"type:text"`
	Summary            string             `json:"summary" gorm:"type:text"`
	Status             DramaEpisodeStatus `json:"status" gorm:"index"`
	QueueStatus        string             `json:"queueStatus" gorm:"index"`
	QueueOrder         int                `json:"queueOrder" gorm:"index"`
	PipelineStage      DramaPipelineStage `json:"pipelineStage"`
	PipelineMessage    string             `json:"pipelineMessage" gorm:"type:text"`
	PipelineError      string             `json:"pipelineError" gorm:"type:text"`
	PipelineRunID      string             `json:"pipelineRunId" gorm:"index"`
	PipelineMode       string             `json:"-"`
	PipelineLeaseToken string             `json:"-" gorm:"index"`
	PipelineLeaseAt    string             `json:"-" gorm:"index"`
	BGMStorageKey      string             `json:"bgmStorageKey"`
	BGMVolume          float64            `json:"bgmVolume"`
	Transition         string             `json:"transition"`
	ComposedStorageKey string             `json:"composedStorageKey"`
	ComposedDurationMS int                `json:"composedDurationMs"`
	ShotCount          int                `json:"shotCount" gorm:"-"`
	ReadyShotCount     int                `json:"readyShotCount" gorm:"-"`
	PassedShotCount    int                `json:"passedShotCount" gorm:"-"`
	CreatedAt          string             `json:"createdAt"`
	UpdatedAt          string             `json:"updatedAt"`
}

type DramaShot struct {
	ID                    string              `json:"id" gorm:"primaryKey"`
	OrganizationID        string              `json:"organizationId" gorm:"not null;index"`
	ProjectID             string              `json:"projectId" gorm:"not null;index"`
	EpisodeID             string              `json:"episodeId" gorm:"not null;index"`
	SortOrder             int                 `json:"sortOrder" gorm:"index"`
	Title                 string              `json:"title"`
	SceneAssetID          string              `json:"sceneAssetId" gorm:"index"`
	CharacterAssetIDsJSON string              `json:"-" gorm:"type:text"`
	CharacterAssetIDs     []string            `json:"characterAssetIds" gorm:"-"`
	PropAssetIDsJSON      string              `json:"-" gorm:"type:text"`
	PropAssetIDs          []string            `json:"propAssetIds" gorm:"-"`
	SpeakerAssetID        string              `json:"speakerAssetId"`
	DialogueMode          string              `json:"dialogueMode"` // onscreen | voiceover
	DialogueStartSec      float64             `json:"dialogueStartSec"`
	EndState              string              `json:"endState" gorm:"type:text"`
	ShotSize              string              `json:"shotSize"`
	CameraAngle           string              `json:"cameraAngle"`
	Staging               string              `json:"staging" gorm:"type:text"`
	Performance           string              `json:"performance" gorm:"type:text"`
	SoundDesign           string              `json:"soundDesign" gorm:"type:text"`
	BeatTag               string              `json:"beatTag"`
	ContinueFromPrev      bool                `json:"continueFromPrev"`
	DurationSec           int                 `json:"durationSec"`        // 成片剪辑目标时长（秒）；模型请求秒数另按档位向上吸附
	TrimAuto              bool                `json:"trimAuto"`           // 按成片时长自动出点，且遇实际台词语音自动保护不截断
	TailFrameSourceKey    string              `json:"tailFrameSourceKey"` // 首帧来源的前镜视频 key（避免前镜换版后沿用旧尾帧）
	CameraMove            string              `json:"cameraMove"`
	LightingNote          string              `json:"lightingNote"`
	KeyframePrompt        string              `json:"keyframePrompt" gorm:"type:text"`
	VisualPrompt          string              `json:"visualPrompt" gorm:"type:text"`
	Dialogue              string              `json:"dialogue" gorm:"type:text"`
	AudioMode             string              `json:"audioMode"`
	VideoModel            string              `json:"videoModel"`
	KeyframeStorageKey    string              `json:"keyframeStorageKey"`
	AudioStorageKey       string              `json:"audioStorageKey"`
	AudioDurationMS       int                 `json:"audioDurationMs"`
	SelectedTakeID        string              `json:"selectedTakeId"`
	VideoStorageKey       string              `json:"videoStorageKey"`
	VideoDurationMS       int                 `json:"videoDurationMs"`
	TrimStartSec          *float64            `json:"trimStartSec,omitempty"`
	TrimEndSec            *float64            `json:"trimEndSec,omitempty"`
	SubtitlesJSON         string              `json:"-" gorm:"type:text"`
	Subtitles             []DramaSubtitleLine `json:"subtitles" gorm:"-"`
	ManualSubtitles       bool                `json:"manualSubtitles"`
	InspectBasis          string              `json:"-"`
	InspectStatus         string              `json:"inspectStatus"`
	InspectVerdict        string              `json:"inspectVerdict"`
	InspectSummary        string              `json:"inspectSummary" gorm:"type:text"`
	CanvasProjectID       string              `json:"canvasProjectId"`
	Status                string              `json:"status" gorm:"index"`
	ActiveRequestID       string              `json:"-" gorm:"index"`
	ErrorMessage          string              `json:"errorMessage" gorm:"type:text"`
	Locked                bool                `json:"locked"`
	Takes                 []DramaShotTake     `json:"takes" gorm:"-"`
	CreatedAt             string              `json:"createdAt"`
	UpdatedAt             string              `json:"updatedAt"`
}

type DramaShotTake struct {
	ID               string `json:"id" gorm:"primaryKey"`
	OrganizationID   string `json:"organizationId" gorm:"not null;index"`
	ProjectID        string `json:"projectId" gorm:"not null;index"`
	EpisodeID        string `json:"episodeId" gorm:"not null;index"`
	ShotID           string `json:"shotId" gorm:"not null;index"`
	Kind             string `json:"kind" gorm:"index"`
	Model            string `json:"model"`
	CompiledPrompt   string `json:"compiledPrompt" gorm:"type:text"`
	StorageKey       string `json:"storageKey"`
	DurationMS       int    `json:"durationMs"`
	GenerationTaskID string `json:"generationTaskId" gorm:"index"`
	Status           string `json:"status" gorm:"index"`
	ErrorMessage     string `json:"errorMessage" gorm:"type:text"`
	InspectVerdict   string `json:"inspectVerdict"`
	InspectSummary   string `json:"inspectSummary" gorm:"type:text"`
	Source           string `json:"source"`
	CreatedAt        string `json:"createdAt"`
}

type DramaProjectDetail struct {
	Project  DramaProject   `json:"project"`
	Assets   []DramaAsset   `json:"assets"`
	Volumes  []DramaVolume  `json:"volumes"`
	Episodes []DramaEpisode `json:"episodes"`
}

type DramaEpisodeDetail struct {
	Project DramaProject `json:"project"`
	Episode DramaEpisode `json:"episode"`
	Assets  []DramaAsset `json:"assets"`
	Shots   []DramaShot  `json:"shots"`
}
