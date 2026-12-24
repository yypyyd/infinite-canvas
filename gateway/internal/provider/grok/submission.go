package grok

import (
	"encoding/json"
	"errors"
	"strings"
)

// ErrTaskAccepted means Grok may already be rendering the video. Callers must
// resume the durable asset handle and must never submit the prompt again.
var ErrTaskAccepted = errors.New("grok: video submitted; do not resubmit")

// ErrVideoRejected is a definitive response from an already accepted stream.
// It is intentionally distinct from transport errors so recovery bookkeeping
// can close the task instead of polling an asset that will never be created.
var ErrVideoRejected = errors.New("grok: video generation rejected")

// ErrInvalidTaskHandle means durable state is malformed and cannot be polled.
// Authentication and network failures are not terminal: the same handle may be
// retried later after the account or upstream recovers.
var ErrInvalidTaskHandle = errors.New("grok: invalid video recovery handle")

// RejectionError carries any explicit upstream rejection message parsed from a
// fatal stream event while still unwrapping to ErrVideoRejected.
type RejectionError struct {
	Reason          string
	IsContentPolicy bool
}

func (e *RejectionError) Error() string {
	if e != nil && strings.TrimSpace(e.Reason) != "" {
		return ErrVideoRejected.Error() + ": " + strings.TrimSpace(e.Reason)
	}
	return ErrVideoRejected.Error()
}

func (e *RejectionError) Unwrap() error { return ErrVideoRejected }

func extractFatalStreamReason(body string) (string, bool) {
	lowerBody := strings.ToLower(body)
	isPolicy := strings.Contains(lowerBody, "moderat") ||
		strings.Contains(lowerBody, "content_policy") ||
		strings.Contains(lowerBody, "content policy") ||
		strings.Contains(lowerBody, "safety") ||
		strings.Contains(lowerBody, "nsfw") ||
		strings.Contains(lowerBody, "violation")
	var reason string
	for _, line := range strings.Split(body, "\n") {
		if !strings.Contains(line, "STREAM_ERROR_SEVERITY_FATAL") {
			continue
		}
		var obj any
		if json.Unmarshal([]byte(strings.TrimSpace(line)), &obj) != nil {
			continue
		}
		if extracted := extractGrokStreamMessage(obj); extracted != "" {
			reason = extracted
			break
		}
	}
	return reason, isPolicy
}

func extractGrokStreamMessage(value any) string {
	switch v := value.(type) {
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" || strings.HasPrefix(trimmed, "STREAM_ERROR_") {
			return ""
		}
		return trimmed
	case map[string]any:
		for _, key := range []string{"errorMessage", "message", "detail", "reason", "error"} {
			if msg := extractGrokStreamMessage(v[key]); msg != "" {
				return msg
			}
		}
		for _, key := range []string{"result", "response", "streamError", "data"} {
			if msg := extractGrokStreamMessage(v[key]); msg != "" {
				return msg
			}
		}
	case []any:
		for _, item := range v {
			if msg := extractGrokStreamMessage(item); msg != "" {
				return msg
			}
		}
	}
	return ""
}

type VideoSubmissionError struct {
	TaskURL string
	Cause   error
}

func (e *VideoSubmissionError) Error() string {
	return ErrTaskAccepted.Error()
}

func (e *VideoSubmissionError) Unwrap() error { return ErrTaskAccepted }

func AcceptedFailure(taskURL string, cause error) error {
	return &VideoSubmissionError{TaskURL: strings.TrimSpace(taskURL), Cause: cause}
}

func AcceptedTaskURL(err error) string {
	var submitted *VideoSubmissionError
	if errors.As(err, &submitted) {
		return strings.TrimSpace(submitted.TaskURL)
	}
	return ""
}
