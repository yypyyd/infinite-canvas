package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strings"

	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/adobe"
	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/byteplus"
	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/chatgpt"
	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/grok"
	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/muse"
	"github.com/yypyyd/infinite-canvas/internal/errtext"
)

var (
	upstreamMarkdownLinkRE  = regexp.MustCompile(`\[([^\]]+)\]\(https?://[^)]+\)`)
	upstreamURLRE           = regexp.MustCompile(`https?://\S+`)
	upstreamWorkspacePathRE = regexp.MustCompile(`(?i)(?:sandbox://)?/?workspace/[^\s"'<>]+`)
	upstreamBrandRE         = regexp.MustCompile(`(?i)\b(?:muse\.ai|meta\s+muse|meta\s+ai|metaaivm|hatch[-_ ]?vm|grok|xai|chatgpt|openai|adobe\s+firefly|firefly|byteplus|lumina)\b`)
	upstreamWidgetTagRE     = regexp.MustCompile(`(?i)\[\[\s*hatch_[a-z0-9_]+:[^\]]+\]\]`)
	upstreamWhitespaceRE    = regexp.MustCompile(`\s+`)
	museFFmpegClauseRE      = regexp.MustCompile(`(?i)[,，;；、]?\s*[^。！？.!?\n,，;；:：—]*\bffmpeg\b[^。！？.!?\n,，;；:：—]*`)
	museFollowupOfferRE     = regexp.MustCompile(`(?i)(?:^|[。！？.!?；;，,]\s*)(?:如果你(?:愿意|想|希望|需要)|要是你(?:愿意|想)|需要的话|或者你(?:直接|可以)?(?:给我|发给我|提供)|你也可以(?:直接)?(?:给我|发给我|提供)|if you(?:'d|’d| would)? like|if you want|would you like|let me know if|feel free to|or (?:you can )?send me)[\s\S]*$`)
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
		var grokRej *grok.RejectionError
		if errors.As(grokSubmitted.Cause, &grokRej) {
			return grokRejectionPublicError(grokRej)
		}
		switch {
		case errors.Is(grokSubmitted.Cause, grok.ErrQuotaExhausted):
			return ErrProviderQuota
		case errors.Is(grokSubmitted.Cause, grok.ErrVideoRejected):
			return grokRejectionPublicError(&grok.RejectionError{})
		case errors.Is(grokSubmitted.Cause, grok.ErrInvalidTaskHandle):
			return ErrProviderExecution
		}
	}
	var grokRej *grok.RejectionError
	if errors.As(cause, &grokRej) {
		return grokRejectionPublicError(grokRej)
	}
	var museTaskErr *muse.TaskError
	if errors.As(cause, &museTaskErr) {
		return musePublicError(museTaskErr)
	}
	if errors.Is(cause, muse.ErrVMDisabled) {
		return &errtext.Failure{Status: http.StatusBadGateway, Detail: "生成账号工作区已被上游停用"}
	}
	if errors.Is(cause, muse.ErrConfidentialVM) {
		return &errtext.Failure{Status: http.StatusBadGateway, Detail: "生成账号工作区加密模式暂不支持"}
	}
	var museStageErr *muse.StageError
	if errors.As(cause, &museStageErr) {
		return museStagePublicError(museStageErr)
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
	case errors.Is(cause, muse.ErrTaskFailed):
		return &errtext.Failure{Status: http.StatusBadGateway, Detail: "回复已结束，未生成结果"}
	case errors.Is(cause, grok.ErrVideoRejected):
		return grokRejectionPublicError(&grok.RejectionError{})
	case errors.Is(cause, ErrGenerationOutcomeUnknown):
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
		errors.Is(cause, muse.ErrInvalidParams):
		return ErrUnsupportedParams

	case errors.Is(cause, ErrContentRejected), errors.Is(cause, byteplus.ErrRiskControl),
		errors.Is(cause, chatgpt.ErrContentPolicy), errors.Is(cause, muse.ErrContentPolicy):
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
		errors.Is(cause, byteplus.ErrAuth), errors.Is(cause, chatgpt.ErrAuth),
		errors.Is(cause, grok.ErrAuth), errors.Is(cause, muse.ErrAuth), errors.Is(cause, muse.ErrNotActivated):
		return ErrProviderAuth
	case errors.Is(cause, ErrProviderQuota), errors.Is(cause, adobe.ErrQuotaExhausted),
		errors.Is(cause, byteplus.ErrQuotaExhausted), errors.Is(cause, chatgpt.ErrQuotaExhausted),
		errors.Is(cause, grok.ErrQuotaExhausted), errors.Is(cause, muse.ErrQuotaExhausted):
		return ErrProviderQuota
	case errors.Is(cause, ErrProviderTemporary), errors.Is(cause, context.Canceled), errors.Is(cause, context.DeadlineExceeded),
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

func normalizeUpstreamReason(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	raw = upstreamMarkdownLinkRE.ReplaceAllString(raw, "$1")
	raw = upstreamURLRE.ReplaceAllString(raw, "")
	raw = upstreamWorkspacePathRE.ReplaceAllString(raw, "")
	raw = upstreamWidgetTagRE.ReplaceAllString(raw, "")
	raw = upstreamBrandRE.ReplaceAllString(raw, "模型")
	raw = strings.ReplaceAll(raw, "**", "")
	raw = strings.ReplaceAll(raw, "`", "")
	raw = upstreamWhitespaceRE.ReplaceAllString(raw, " ")
	return strings.Trim(raw, " \t\r\n:：-—")
}

func sanitizeUpstreamReason(raw string) string {
	raw = normalizeUpstreamReason(raw)
	if raw == "" {
		return ""
	}
	return errtext.Text(raw)
}

func sanitizeMuseReason(raw string) string {
	raw = normalizeUpstreamReason(raw)
	if raw == "" {
		return ""
	}
	raw = museFFmpegClauseRE.ReplaceAllString(raw, "")
	raw = museFollowupOfferRE.ReplaceAllString(raw, "")
	raw = upstreamWhitespaceRE.ReplaceAllString(raw, " ")
	raw = strings.Trim(raw, " \t\r\n:：-—，,;；。.")
	if raw == "" {
		return ""
	}
	return errtext.Text(raw)
}

func hasModifyRetryHint(reason string) bool {
	lower := strings.ToLower(reason)
	for _, token := range []string{"请修改", "请调整", "请更换", "修改提示词", "调整提示词", "更换参考", "revise", "modify the prompt", "adjust the prompt", "try a different"} {
		if strings.Contains(reason, token) || strings.Contains(lower, token) {
			return true
		}
	}
	return false
}

func musePublicError(err *muse.TaskError) error {
	if errors.Is(err, muse.ErrQuotaExhausted) {
		return ErrProviderQuota
	}
	mediaLabel := "内容"
	switch strings.ToLower(strings.TrimSpace(err.Kind)) {
	case "video":
		mediaLabel = "视频"
	case "image":
		mediaLabel = "图片"
	}
	reason := sanitizeMuseReason(err.Reason)
	if errors.Is(err, muse.ErrContentPolicy) {
		if reason != "" {
			detail := "内容安全审核未通过：" + reason
			if !hasModifyRetryHint(reason) {
				detail += "（请修改提示词或参考素材后重试）"
			}
			return &errtext.Failure{Status: http.StatusBadRequest, Detail: detail}
		}
		return ErrContentRejected
	}
	if err.Stage == "download" {
		return &errtext.Failure{Status: http.StatusBadGateway, Detail: mediaLabel + "结果读取失败，请重试"}
	}
	if reason != "" {
		switch err.Stage {
		case "task_failed":
			return &errtext.Failure{Status: http.StatusBadGateway, Detail: mediaLabel + "生成任务失败：" + reason}
		case "task_cancelled":
			return &errtext.Failure{Status: http.StatusBadGateway, Detail: mediaLabel + "生成任务已取消：" + reason}
		default:
			return &errtext.Failure{Status: http.StatusBadGateway, Detail: "未生成" + mediaLabel + "：" + reason}
		}
	}
	switch err.Stage {
	case "task_failed":
		return &errtext.Failure{Status: http.StatusBadGateway, Detail: "上游" + mediaLabel + "任务执行失败（未返回具体说明）"}
	case "task_cancelled":
		return &errtext.Failure{Status: http.StatusBadGateway, Detail: "上游" + mediaLabel + "任务已取消"}
	case "message_failed":
		return &errtext.Failure{Status: http.StatusBadGateway, Detail: "上游返回失败状态（未返回具体说明）"}
	default:
		return &errtext.Failure{Status: http.StatusBadGateway, Detail: "回复已结束，未生成" + mediaLabel}
	}
}

func museStagePublicError(err *muse.StageError) error {
	if err == nil {
		return ErrProviderTemporary
	}
	detail := ""
	switch err.Stage {
	case "session_unassigned":
		detail = "生成服务暂时不可用（工作区暂未分配）"
	case "vm_wake":
		if err.StatusCode > 0 {
			detail = fmt.Sprintf("生成服务暂时不可用（工作区唤醒失败 HTTP %d）", err.StatusCode)
		} else {
			detail = "生成服务暂时不可用（工作区唤醒失败）"
		}
	case "gateway_token":
		if err.StatusCode > 0 {
			detail = fmt.Sprintf("生成服务暂时不可用（工作区令牌获取失败 HTTP %d）", err.StatusCode)
		} else {
			detail = "生成服务暂时不可用（工作区令牌获取失败）"
		}
	case "tunnel_dial":
		if err.StatusCode > 0 {
			detail = fmt.Sprintf("生成服务暂时不可用（工作区网关连接失败 HTTP %d）", err.StatusCode)
		} else {
			detail = "生成服务暂时不可用（工作区网关连接失败）"
		}
	case "tunnel_handshake":
		detail = "生成服务暂时不可用（工作区隧道握手失败）"
	case "egress":
		if err.StatusCode > 0 {
			detail = fmt.Sprintf("生成服务暂时不可用（上游出口受限 HTTP %d）", err.StatusCode)
		} else {
			detail = "生成服务暂时不可用（上游出口受限）"
		}
	case "session":
		if err.StatusCode > 0 {
			detail = fmt.Sprintf("生成服务暂时不可用（会话检查失败 HTTP %d）", err.StatusCode)
		} else {
			detail = "生成服务暂时不可用（会话检查失败）"
		}
	case "upload_ref":
		if err.StatusCode > 0 {
			detail = fmt.Sprintf("生成服务暂时不可用（参考素材上传失败 HTTP %d）", err.StatusCode)
		} else {
			detail = "生成服务暂时不可用（参考素材上传失败）"
		}
	case "chat_subscribe", "chat_stream":
		if err.StatusCode > 0 {
			detail = fmt.Sprintf("生成服务暂时不可用（上游拒绝受理 HTTP %d）", err.StatusCode)
		} else {
			detail = "生成服务暂时不可用（上游会话流异常）"
		}
	case "submission_unknown":
		detail = "生成服务暂时不可用（提交后连接中断，结果未知）"
	default:
		if err.StatusCode > 0 {
			detail = fmt.Sprintf("生成服务暂时不可用（上游返回 HTTP %d）", err.StatusCode)
		}
	}
	if detail == "" {
		return ErrProviderTemporary
	}
	return errors.Join(ErrProviderTemporary, &errtext.Failure{Status: http.StatusServiceUnavailable, Detail: detail})
}

func grokRejectionPublicError(err *grok.RejectionError) error {
	reason := sanitizeUpstreamReason(err.Reason)
	if err.IsContentPolicy {
		if reason != "" {
			return &errtext.Failure{Status: http.StatusBadRequest, Detail: "内容安全审核未通过：" + reason}
		}
		return ErrContentRejected
	}
	if reason != "" {
		return &errtext.Failure{Status: http.StatusBadGateway, Detail: "上游拒绝生成：" + reason}
	}
	return &errtext.Failure{Status: http.StatusBadGateway, Detail: "上游拒绝了本次生成请求（未返回具体说明）"}
}

// PublicGenerationMessage keeps internal categories available for routing while
// presenting a reason that doesn't name the provider or its accounts.
func PublicGenerationMessage(cause error) string {
	return displayGenerationError(publicGenerationError(cause))
}

// storedGenerationError encodes structured *errtext.Failure details as JSON so
// async polling and admin reads preserve safe upstream explanations through
// safeStoredGenerationError instead of collapsing them to "生成失败".
func storedGenerationError(cause error) string {
	safe := publicGenerationError(cause)
	if safe == nil {
		return ""
	}
	var detail *errtext.Failure
	if errors.As(safe, &detail) {
		return detail.Stored()
	}
	return displayGenerationError(safe)
}

func displayGenerationError(safe error) string {
	var detail *errtext.Failure
	if errors.As(safe, &detail) {
		return detail.Error()
	}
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
