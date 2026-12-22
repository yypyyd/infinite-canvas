package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/yypyyd/infinite-canvas/internal/errtext"
	"github.com/yypyyd/infinite-canvas/model"
)

type dramaPlanKey struct{}
type dramaPlanBounds struct {
	chapters []model.DramaSourceChapter
	limit    int
}

func IsDramaWriterRequest(id string) bool {
	return strings.HasPrefix(id, "drama-beat:") ||
		strings.HasPrefix(id, "drama-bp:") ||
		strings.HasPrefix(id, "drama-epw:") ||
		strings.HasPrefix(id, "drama-parse:") ||
		strings.HasPrefix(id, "drama-review:") ||
		strings.HasPrefix(id, "drama-pub:") ||
		strings.HasPrefix(id, "drama-wb:") ||
		strings.HasPrefix(id, "drama-asset-vis:")
}

// 仅用于内部卷级编剧。服务端代理在记成功前校验，防止把 HTTP 200 的半截流当作可交付的剧本。
func DramaWriterReply(ctx context.Context, body []byte) (string, string) {
	raw := bytes.TrimSpace(body)
	var msg agentUpstreamMessage
	var err error
	if bytes.HasPrefix(raw, []byte("{")) {
		if reason := agentAIResponseError(raw); reason != "" {
			return "", firstPricingNonEmpty(errtext.Text(reason), "编剧模型请求失败")
		}
		msg, err = parseAgentCompletionJSON(raw)
	} else {
		msg, err = parseAgentCompletionStream(bytes.NewReader(raw), nil, nil, nil)
		if err == nil && !msg.StreamDone && msg.FinishReason == "" {
			return "", "编剧模型响应中断"
		}
	}
	if err != nil {
		return "", "编剧模型响应格式异常"
	}
	switch strings.ToLower(strings.TrimSpace(msg.FinishReason)) {
	case "", "stop", "end_turn":
	case "length", "max_tokens":
		return "", "编剧模型输出被截断"
	default:
		return "", "编剧模型未正常结束，请检查模型和原文"
	}
	content := strings.TrimSpace(msg.Content)
	if content == "" {
		return "", "编剧模型返回空内容"
	}
	if bounds, ok := ctx.Value(dramaPlanKey{}).(dramaPlanBounds); ok {
		bp, err := decodeVolumeAdaptBlueprint(content)
		if err == nil {
			err = checkDramaPlanScope(bp, bounds.chapters, bounds.limit)
		}
		if err != nil {
			return "", "规划校验失败，" + dramaErrMessage(err)
		}
	}
	return content, ""
}

func writerRetryable(reason string) bool {
	lower := strings.ToLower(reason)
	return isAgentTransportError(safeMessageError{message: lower}) || containsAny(lower,
		"连接中断", "超时", "响应中断", "响应格式异常", "返回空内容", "输出被截断", "timeout", "timed out", "bad gateway",
		"error code: 524", "http 524", "http 502", "http 503", "http 504", "暂不可用")
}

// 编剧只对短暂中断退避重试。每次仍通过原代理独立建单，保留用户选择的模型和权限、计费规则。
func callDramaWriter(ctx context.Context, user model.AuthUser, textModel, system, prompt, id string) (string, error) {
	if AgentAIRequester == nil {
		return "", safeMessageError{message: "编剧服务未初始化"}
	}
	cfg := UserTextModelSettings(user.ID)
	budget := 4096
	if strings.HasPrefix(id, "drama-bp:") || strings.HasPrefix(id, "drama-parse:") || strings.HasPrefix(id, "drama-review:") {
		budget = 8192
	}
	maxTokens := budget
	if cfg.MaxOutputTokens > 0 && cfg.MaxOutputTokens < maxTokens {
		maxTokens = cfg.MaxOutputTokens
	}
	messages := []map[string]string{{"role": "system", "content": system}, {"role": "user", "content": prompt}}
	payload := map[string]any{
		"model": textModel, "stream": true, "max_tokens": maxTokens,
		"messages": messages,
	}
	if cfg.ReasoningEffort != "" {
		payload["reasoning_effort"] = cfg.ReasoningEffort
		if cfg.ReasoningEffort == "high" || cfg.ReasoningEffort == "xhigh" {
			payload["reasoning_effort"] = "low"
		}
	}
	if cfg.Temperature != nil {
		payload["temperature"] = *cfg.Temperature
	}
	attemptTimeout := agentUpstreamAttemptTimeout
	if strings.HasPrefix(id, "drama-parse:") || strings.HasPrefix(id, "drama-review:") {
		attemptTimeout = 270 * time.Second
	}
	var reason string
	for attempt := 0; attempt < 3; attempt++ {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		reqID := id
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(agentUpstreamRetryDelay(attempt - 1)):
			}
			reqID = fmt.Sprintf("%s:r%d", id, attempt)
		}
		body, err := json.Marshal(payload)
		if err != nil {
			return "", err
		}
		attemptCtx, cancel := context.WithTimeout(ctx, attemptTimeout)
		var result string
		select {
		case <-attemptCtx.Done():
			reason = "编剧模型响应超时"
		case response := <-requestAgentAI(attemptCtx, user, "/chat/completions", "application/json", reqID, body):
			result, reason = DramaWriterReply(attemptCtx, response)
		}
		cancel()
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if reason == "" {
			return result, nil
		}
		if attempt == 0 && strings.HasPrefix(reason, "规划校验失败") {
			messages[1]["content"] += "\n请重新检查本批范围。仅输出符合结构的 JSON，chapterNos 必须是按顺序排列的原始数字章号，完整覆盖本批且不超出范围。"
		} else if attempt == 0 && containsAny(strings.ToLower(reason), "unsupported stream", "stream is not supported", "streaming is not supported", "不支持流式") {
			delete(payload, "stream")
		} else if !writerRetryable(reason) {
			break
		}
		if reason == "编剧模型输出被截断" {
			if cfg.MaxOutputTokens <= budget {
				break
			}
			budget = min(cfg.MaxOutputTokens, 2*budget)
			payload["max_tokens"] = budget
		}
		if attempt == 0 {
			delete(payload, "temperature")
		}
	}
	return "", safeMessageError{message: reason}
}
