package model

type AgentSessionStatus string
type AgentMessageRole string
type AgentRunStatus string
type AgentStepType string
type AgentStepStatus string
type AgentEventType string
type AgentMemoryKind string
type AgentMemoryStatus string
type AgentPlanStepStatus string
type AgentFeedbackSignal string

const (
	AgentSessionStatusActive   AgentSessionStatus = "active"
	AgentSessionStatusArchived AgentSessionStatus = "archived"

	AgentMessageRoleUser      AgentMessageRole = "user"
	AgentMessageRoleAssistant AgentMessageRole = "assistant"

	AgentRunStatusRunning             AgentRunStatus = "running"
	AgentRunStatusWaitingConfirmation AgentRunStatus = "waiting_confirmation"
	AgentRunStatusWaitingTool         AgentRunStatus = "waiting_tool"
	AgentRunStatusCompleted           AgentRunStatus = "completed"
	AgentRunStatusFailed              AgentRunStatus = "failed"
	AgentRunStatusCancelled           AgentRunStatus = "cancelled"

	AgentStepTypeCompletion AgentStepType = "completion"
	AgentStepTypeTool       AgentStepType = "tool"

	AgentStepStatusRunning   AgentStepStatus = "running"
	AgentStepStatusCompleted AgentStepStatus = "completed"
	AgentStepStatusFailed    AgentStepStatus = "failed"
	AgentStepStatusCancelled AgentStepStatus = "cancelled"

	AgentPresentationPending = "pending"
	AgentPresentationDone    = "done"

	AgentEventRunStarted               AgentEventType = "run.started"
	AgentEventPlanUpdated              AgentEventType = "plan.updated"
	AgentEventMessageDelta             AgentEventType = "message.delta"
	AgentEventMessageStream            AgentEventType = "message.stream"
	AgentEventMessageCommentary        AgentEventType = "message.commentary"
	AgentEventReasoningStream          AgentEventType = "reasoning.stream"
	AgentEventToolPreview              AgentEventType = "tool.preview"
	AgentEventToolConfirmationRequired AgentEventType = "tool.confirmation_required"
	AgentEventToolCall                 AgentEventType = "tool.call"
	AgentEventToolCompleted            AgentEventType = "tool.completed"
	AgentEventToolReverted             AgentEventType = "tool.reverted"
	AgentEventRunCompleted             AgentEventType = "run.completed"
	AgentEventRunFailed                AgentEventType = "run.failed"
	AgentEventRunCancelled             AgentEventType = "run.cancelled"

	AgentMemoryKindPreference AgentMemoryKind = "preference"
	AgentMemoryKindFact       AgentMemoryKind = "fact"
	AgentMemoryKindConstraint AgentMemoryKind = "constraint"
	AgentMemoryKindExperience AgentMemoryKind = "experience"

	AgentMemoryStatusActive    AgentMemoryStatus = "active"
	AgentMemoryStatusForgotten AgentMemoryStatus = "forgotten"

	AgentPlanStepStatusPending   AgentPlanStepStatus = "pending"
	AgentPlanStepStatusRunning   AgentPlanStepStatus = "running"
	AgentPlanStepStatusCompleted AgentPlanStepStatus = "completed"
	AgentPlanStepStatusFailed    AgentPlanStepStatus = "failed"
	AgentPlanStepStatusSkipped   AgentPlanStepStatus = "skipped"

	AgentFeedbackSignalAccepted  AgentFeedbackSignal = "accepted"
	AgentFeedbackSignalHelpful   AgentFeedbackSignal = "helpful"
	AgentFeedbackSignalUnhelpful AgentFeedbackSignal = "unhelpful"
	AgentFeedbackSignalDeleted   AgentFeedbackSignal = "deleted"
	AgentFeedbackSignalCorrected AgentFeedbackSignal = "corrected"
)

type AgentSession struct {
	ID             string             `json:"id" gorm:"primaryKey"`
	OrganizationID string             `json:"organizationId" gorm:"index:idx_agent_session_owner,priority:1"`
	UserID         string             `json:"userId" gorm:"index:idx_agent_session_owner,priority:2"`
	ProjectID      string             `json:"projectId" gorm:"index"`
	Profile        string             `json:"profile" gorm:"type:text"`
	Title          string             `json:"title"`
	Status         AgentSessionStatus `json:"status" gorm:"index"`
	CreatedAt      string             `json:"createdAt" gorm:"index"`
	UpdatedAt      string             `json:"updatedAt"`
}

type AgentMessage struct {
	ID             string           `json:"id" gorm:"primaryKey"`
	OrganizationID string           `json:"organizationId" gorm:"index:idx_agent_message_owner,priority:1"`
	UserID         string           `json:"userId" gorm:"index:idx_agent_message_owner,priority:2"`
	SessionID      string           `json:"sessionId" gorm:"uniqueIndex:idx_agent_message_sequence,priority:1;index"`
	Role           AgentMessageRole `json:"role" gorm:"index"`
	Content        string           `json:"content" gorm:"type:text"`
	Sequence       int64            `json:"sequence" gorm:"uniqueIndex:idx_agent_message_sequence,priority:2"`
	CreatedAt      string           `json:"createdAt" gorm:"index"`
}

type AgentRun struct {
	ID                 string         `json:"id" gorm:"primaryKey"`
	OrganizationID     string         `json:"organizationId" gorm:"index:idx_agent_run_owner,priority:1"`
	UserID             string         `json:"userId" gorm:"index:idx_agent_run_owner,priority:2"`
	SessionID          string         `json:"sessionId" gorm:"index"`
	MessageID          string         `json:"-" gorm:"index"`
	Model              string         `json:"model" gorm:"index"`
	Context            string         `json:"-" gorm:"type:text"`
	MaxToolCalls       int            `json:"maxToolCalls" gorm:"not null;default:8"`
	MaxMediaCalls      int            `json:"maxMediaCalls" gorm:"not null;default:3"`
	MaxDurationSec     int            `json:"maxDurationSec" gorm:"not null;default:900"`
	MaxCredits         int            `json:"maxCredits" gorm:"not null;default:100"`
	BudgetReason       string         `json:"budgetReason,omitempty"`
	StreamReconnects   int            `json:"streamReconnects" gorm:"not null;default:0"`
	ToolLeaseTakeovers int            `json:"toolLeaseTakeovers" gorm:"not null;default:0"`
	Status             AgentRunStatus `json:"status" gorm:"index"`
	Error              string         `json:"error,omitempty" gorm:"type:text"`
	StartedAt          string         `json:"startedAt" gorm:"index"`
	CompletedAt        string         `json:"completedAt,omitempty"`
	CreatedAt          string         `json:"createdAt" gorm:"index"`
	UpdatedAt          string         `json:"updatedAt"`
}

// AgentRunSnapshot stores the exact pre-run canvas state for cross-device rollback.
// Payload is server-only and returned only to the owning user during a full-run revert.
type AgentRunSnapshot struct {
	ID             string `json:"id" gorm:"primaryKey"`
	OrganizationID string `json:"organizationId" gorm:"uniqueIndex:idx_agent_run_snapshot_owner,priority:1"`
	UserID         string `json:"userId" gorm:"uniqueIndex:idx_agent_run_snapshot_owner,priority:2"`
	RunID          string `json:"runId" gorm:"uniqueIndex:idx_agent_run_snapshot_owner,priority:3;index"`
	ProjectID      string `json:"projectId" gorm:"index"`
	Payload        string `json:"-"`
	Checksum       string `json:"checksum"`
	CreatedAt      string `json:"createdAt" gorm:"index"`
	RestoredAt     string `json:"restoredAt,omitempty"`
}

// AgentPlanStep is the agent's working plan. Every canvas.plan call writes a new
// revision with the statuses the model reported; unfinished steps of the previous
// revision are marked skipped instead of mutating history.
type AgentPlanStep struct {
	ID             string              `json:"id" gorm:"primaryKey"`
	OrganizationID string              `json:"organizationId" gorm:"index:idx_agent_plan_owner,priority:1"`
	UserID         string              `json:"userId" gorm:"index:idx_agent_plan_owner,priority:2"`
	RunID          string              `json:"runId" gorm:"uniqueIndex:idx_agent_plan_position,priority:1;index"`
	Revision       int                 `json:"revision" gorm:"uniqueIndex:idx_agent_plan_position,priority:2"`
	PlanCallID     string              `json:"planCallId" gorm:"index"`
	Position       int                 `json:"position" gorm:"uniqueIndex:idx_agent_plan_position,priority:3"`
	Title          string              `json:"title"`
	Status         AgentPlanStepStatus `json:"status" gorm:"index"`
	Reason         string              `json:"reason,omitempty"`
	StartedAt      string              `json:"startedAt,omitempty"`
	CompletedAt    string              `json:"completedAt,omitempty"`
	CreatedAt      string              `json:"createdAt"`
	UpdatedAt      string              `json:"updatedAt"`
}

// AgentFeedback keeps the latest user outcome signal for a Run. Replacing a
// signal applies only its delta to experience-memory confidence.
type AgentFeedback struct {
	ID             string              `json:"id" gorm:"primaryKey"`
	OrganizationID string              `json:"organizationId" gorm:"uniqueIndex:idx_agent_feedback_run,priority:1"`
	UserID         string              `json:"userId" gorm:"uniqueIndex:idx_agent_feedback_run,priority:2"`
	RunID          string              `json:"runId" gorm:"uniqueIndex:idx_agent_feedback_run,priority:3;index"`
	Signal         AgentFeedbackSignal `json:"signal" gorm:"index"`
	Note           string              `json:"note,omitempty" gorm:"type:text"`
	CreatedAt      string              `json:"createdAt" gorm:"index"`
	UpdatedAt      string              `json:"updatedAt"`
}

type AgentStep struct {
	ID             string          `json:"id" gorm:"primaryKey"`
	OrganizationID string          `json:"organizationId" gorm:"index:idx_agent_step_owner,priority:1"`
	UserID         string          `json:"userId" gorm:"index:idx_agent_step_owner,priority:2"`
	RunID          string          `json:"runId" gorm:"index;index:idx_agent_step_tool_call,priority:1"`
	Type           AgentStepType   `json:"type" gorm:"index"`
	Status         AgentStepStatus `json:"status" gorm:"index"`
	ToolCallID     string          `json:"toolCallId" gorm:"index:idx_agent_step_tool_call,priority:2"`
	ToolName       string          `json:"toolName" gorm:"index"`
	Confirmation   string          `json:"confirmation,omitempty" gorm:"index"`
	ExecutionToken string          `json:"-" gorm:"index"`
	ExecutionAt    string          `json:"-" gorm:"index"`
	// ClaimedAt 是工具首次被认领执行的时间；下发后等页面上线的这段时间不计入运行时间预算。
	ClaimedAt string `json:"-"`
	// PresentToken / PresentAt 是服务端生成结果落到画布的租约：pending 等待页面认领，页面令牌表示正在落地，done 表示已落地。
	PresentToken string `json:"-"`
	PresentAt    string `json:"-"`
	Input        string `json:"-" gorm:"type:text"`
	Output       string `json:"-" gorm:"type:text"`
	Reasoning    string `json:"-" gorm:"type:text"`
	Error        string `json:"error,omitempty" gorm:"type:text"`
	StartedAt    string `json:"startedAt"`
	CompletedAt  string `json:"completedAt,omitempty"`
	CreatedAt    string `json:"createdAt"`
	UpdatedAt    string `json:"updatedAt"`
}

type AgentEvent struct {
	ID             string         `json:"id" gorm:"primaryKey"`
	OrganizationID string         `json:"organizationId" gorm:"index:idx_agent_event_owner,priority:1"`
	UserID         string         `json:"userId" gorm:"index:idx_agent_event_owner,priority:2"`
	RunID          string         `json:"runId" gorm:"uniqueIndex:idx_agent_event_sequence,priority:1;index"`
	Sequence       int64          `json:"sequence" gorm:"uniqueIndex:idx_agent_event_sequence,priority:2"`
	Type           AgentEventType `json:"type" gorm:"index"`
	Payload        string         `json:"-" gorm:"type:text"`
	CreatedAt      string         `json:"createdAt" gorm:"index"`
}

// AgentMemory is a user-controlled, server-side fact that can be reused by later Runs.
// Content is intentionally plain text and never contains model credentials or canvas media.
type AgentMemory struct {
	ID              string            `json:"id" gorm:"primaryKey"`
	OrganizationID  string            `json:"organizationId" gorm:"index:idx_agent_memory_scope,priority:1;uniqueIndex:idx_agent_memory_identity,priority:1"`
	UserID          string            `json:"userId" gorm:"index:idx_agent_memory_scope,priority:2;uniqueIndex:idx_agent_memory_identity,priority:2"`
	ProjectID       string            `json:"projectId" gorm:"index:idx_agent_memory_scope,priority:3;uniqueIndex:idx_agent_memory_identity,priority:3"`
	Kind            AgentMemoryKind   `json:"kind" gorm:"index"`
	Key             string            `json:"key" gorm:"index:idx_agent_memory_key,priority:1;uniqueIndex:idx_agent_memory_identity,priority:4"`
	Content         string            `json:"content" gorm:"type:text"`
	SourceRunID     string            `json:"sourceRunId,omitempty" gorm:"index"`
	SourceMessageID string            `json:"sourceMessageId,omitempty" gorm:"index"`
	Confidence      float64           `json:"confidence"`
	Status          AgentMemoryStatus `json:"status" gorm:"index"`
	ExpiresAt       string            `json:"expiresAt,omitempty" gorm:"index"`
	ForgottenAt     string            `json:"forgottenAt,omitempty"`
	CreatedAt       string            `json:"createdAt" gorm:"index"`
	UpdatedAt       string            `json:"updatedAt"`
}

func (run AgentRun) Terminal() bool {
	return run.Status == AgentRunStatusCompleted || run.Status == AgentRunStatusFailed || run.Status == AgentRunStatusCancelled
}
