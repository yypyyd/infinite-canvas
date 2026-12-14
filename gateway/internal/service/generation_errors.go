package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/adobe"
	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/byteplus"
	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/chatgpt"
	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/googleflow"
	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/grok"
	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/muse"
	"github.com/yypyyd/infinite-canvas/internal/errtext"
)

var ErrAdobeUpstreamBusy = fmt.Errorf("%w: Adobe 上游服务暂时繁忙，请稍后重试", ErrProviderTemporary)
var ErrAdobeTrialExhausted = fmt.Errorf("%w: Adobe 当前模型免费试用次数已用完", ErrProviderQuota)
var ErrAdobeGenerationSession = fmt.Errorf("%w: Adobe 生成会话初始化失败，请稍后重试；服务端日志包含具体失败阶段", ErrProviderTemporary)

// publicGenerationError collapses provider-specific failures into stable,
// credential-free API categories. Provider errors routinely contain reflected
// response bodies, URLs, paths, prompts, cookies, or bearer tokens and must not
// be persisted in EventLog or returned by asynchronous polling endpoints.
func publicGenerationError(cause error) error {
	if cause == nil {
		return nil
	}
	var completed *errtext.Failure
	if errors.As(cause, &completed) {
		return completed
	}
	var paramErr *ParameterError
	if errors.As(cause, &paramErr) {
		return paramErr
	}
	var grokSubmitted *grok.VideoSubmissionError
	if errors.As(cause, &grokSubmitted) {
		switch {
		case errors.Is(grokSubmitted.Cause, grok.ErrQuotaExhausted):
			return ErrProviderQuota
		case errors.Is(grokSubmitted.Cause, grok.ErrVideoRejected), errors.Is(grokSubmitted.Cause, grok.ErrInvalidTaskHandle):
			return ErrProviderExecution
		}
	}
	switch {
	case errors.Is(cause, ErrAdobeTrialExhausted), errors.Is(cause, adobe.ErrTrialExhausted):
		return ErrAdobeTrialExhausted
	case errors.Is(cause, ErrAdobeUpstreamBusy), errors.Is(cause, adobe.ErrSystemUnderLoad):
		return ErrAdobeUpstreamBusy
	case errors.Is(cause, ErrAdobeGenerationSession), errors.Is(cause, adobe.ErrGenerationSession):
		return ErrAdobeGenerationSession
	case errors.Is(cause, chatgpt.ErrNoImageOutput):
		return &errtext.Failure{Status: 502, Detail: chatgpt.ErrNoImageOutput.Error()}
	case errors.Is(cause, ErrGenerationOutcomeUnknown), errors.Is(cause, googleflow.ErrSubmissionUnknown):
		return ErrGenerationOutcomeUnknown
	case errors.Is(cause, ErrIdempotencyConflict):
		return ErrIdempotencyConflict
	case errors.Is(cause, ErrUnknownModel):
		return ErrUnknownModel
	case errors.Is(cause, ErrReferenceTooLarge):
		return ErrReferenceTooLarge
	case errors.Is(cause, ErrReferenceVideoTooLarge):
		return ErrReferenceVideoTooLarge
	case errors.Is(cause, ErrReferenceAudioTooLarge):
		return ErrReferenceAudioTooLarge
	case errors.Is(cause, ErrBannedPrompt):
		return ErrBannedPrompt
	case errors.Is(cause, ErrUnsupportedParams), errors.Is(cause, byteplus.ErrInvalidParams), errors.Is(cause, adobe.ErrInvalidParams),
		errors.Is(cause, muse.ErrInvalidParams), errors.Is(cause, googleflow.ErrInvalidParams):
		return ErrUnsupportedParams

	case errors.Is(cause, ErrContentRejected), errors.Is(cause, byteplus.ErrRiskControl),
		errors.Is(cause, chatgpt.ErrContentPolicy):
		return ErrContentRejected
	case errors.Is(cause, ErrNoProviderAccount):
		return ErrNoProviderAccount
	case errors.Is(cause, ErrProviderDisabled):
		return ErrProviderDisabled
	case errors.Is(cause, ErrConcurrencyBackendUnavailable):
		return ErrConcurrencyBackendUnavailable
	case errors.Is(cause, ErrUserConcurrencyFull):
		return ErrUserConcurrencyFull
	case errors.Is(cause, ErrConcurrencyFull):
		return ErrConcurrencyFull
	case errors.Is(cause, ErrProviderAuth), errors.Is(cause, adobe.ErrAuth), errors.Is(cause, adobe.ErrEntitlement),
		errors.Is(cause, googleflow.ErrAuth), errors.Is(cause, googleflow.ErrAccount),
		errors.Is(cause, byteplus.ErrAuth), errors.Is(cause, chatgpt.ErrAuth),
		errors.Is(cause, grok.ErrAuth), errors.Is(cause, muse.ErrAuth):
		return ErrProviderAuth
	case errors.Is(cause, ErrProviderQuota), errors.Is(cause, adobe.ErrQuotaExhausted),
		errors.Is(cause, byteplus.ErrQuotaExhausted), errors.Is(cause, chatgpt.ErrQuotaExhausted),
		errors.Is(cause, grok.ErrQuotaExhausted), errors.Is(cause, muse.ErrQuotaExhausted):
		return ErrProviderQuota
	case errors.Is(cause, ErrProviderTemporary), errors.Is(cause, context.Canceled), errors.Is(cause, context.DeadlineExceeded),
		flowTaskID(cause) != "", errors.Is(cause, googleflow.ErrTemporary), errors.Is(cause, googleflow.ErrSubscription),
		errors.Is(cause, chatgpt.ErrTaskAccepted), errors.Is(cause, chatgpt.ErrTaskSubmissionUnknown), errors.Is(cause, grok.ErrTaskAccepted),
		errors.Is(cause, adobe.ErrTemporaryUpstream), errors.Is(cause, byteplus.ErrTemporaryUpstream),
		errors.Is(cause, chatgpt.ErrTemporaryUpstream),
		errors.Is(cause, grok.ErrTemporaryUpstream), errors.Is(cause, muse.ErrTemporaryUpstream):
		return ErrProviderTemporary
	case errors.Is(cause, ErrProviderUnsupported):
		return ErrProviderUnsupported
	default:
		return ErrProviderExecution
	}
}

// PublicGenerationMessage keeps internal categories available for routing while
// presenting a reason that doesn't name the provider or its accounts.
func PublicGenerationMessage(cause error) string {
	return displayGenerationError(publicGenerationError(cause))
}

func displayGenerationError(safe error) string {
	switch safe {
	case nil:
		return ""
	case ErrProviderAuth:
		return "生成凭据无效或已过期"
	case ErrProviderQuota:
		return "生成额度已用完"
	case ErrNoProviderAccount:
		return "当前没有可用的生成账号"
	case ErrProviderDisabled:
		return "此模型未启用"
	case ErrProviderTemporary:
		return "生成服务暂时不可用"
	case ErrProviderExecution:
		return "生成失败"
	case ErrProviderUnsupported:
		return "不支持此操作"
	case ErrAdobeUpstreamBusy:
		return "生成服务繁忙，请稍后重试"
	case ErrAdobeGenerationSession:
		return "生成会话初始化失败"
	case ErrAdobeTrialExhausted:
		return "此模型的试用额度已用完"
	default:
		return safe.Error()
	}
}

// safeStoredGenerationError protects polling/admin reads of rows created by an
// older build that may have persisted raw provider text. Only exact messages
// emitted by this service and structured result-read failures are allowed through.
func safeStoredGenerationError(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if detail := errtext.FromStored(raw); detail != nil {
		return detail.Error()
	}
	for _, safe := range []error{
		ErrGenerationOutcomeUnknown, ErrGenerationAbandoned, chatgpt.ErrNoImageOutput,
		ErrUnknownModel, ErrIdempotencyConflict, ErrInsufficientFunds, ErrUnsupportedParams,
		ErrBannedPrompt, ErrContentRejected, ErrNoProviderAccount, ErrProviderDisabled,
		ErrProviderAuth, ErrProviderQuota, ErrProviderTemporary, ErrProviderExecution,
		ErrAdobeUpstreamBusy, ErrAdobeTrialExhausted, ErrAdobeGenerationSession,
		ErrProviderUnsupported,
		ErrConcurrencyBackendUnavailable, ErrConcurrencyFull, ErrUserConcurrencyFull,
		ErrReferenceTooLarge, ErrReferenceVideoTooLarge, ErrReferenceAudioTooLarge,
	} {
		if message := displayGenerationError(safe); raw == safe.Error() || raw == message {
			return message
		}
	}
	return PublicGenerationMessage(ErrProviderExecution)
}

func recordBookkeepingError(operation string, err error) {
	if err != nil {
		// Database/transport errors can embed DSNs, signed URLs, provider bodies,
		// or credentials. The operation label is a fixed call-site constant and is
		// sufficient for alerting; never log the raw error here.
		log.Printf("generation bookkeeping %s failed", operation)
	}
}

func safeQuotaProbeError(data map[string]any) any {
	if data == nil || strings.TrimSpace(stringValue(data["error"])) == "" {
		return nil
	}
	return "provider quota probe failed"
}
