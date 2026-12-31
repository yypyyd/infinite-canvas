// Package muse implements the muse.ai (Meta Muse) web protocol as a native
// HTTP provider. Generation is not a dedicated upstream API: the account's
// cloud VM runs an agent that fulfils a natural-language turn, so every call
// opens a Noise XX tunnel to that VM, sends one chat turn, and reads the
// resulting chat events.
package muse

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/proxypool"
)

const (
	origin      = "https://muse.ai"
	gatewayHost = "hatch.metaaivm.com"
	noisePath   = "/v1/noise"
	appID       = "hatch-web"
	appVersion  = "2"
	userAgent   = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/133.0.0.0 Safari/537.36"

	maxAPIResponseBytes = 8 << 20
	apiTimeout          = 60 * time.Second
)

var (
	ErrAuth               = errors.New("muse auth failed")
	ErrNotActivated       = errors.New("muse account not activated")
	ErrVMDisabled         = errors.New("muse VM disabled")
	ErrConfidentialVM     = errors.New("muse confidential VM unsupported")
	ErrQuotaExhausted     = errors.New("muse quota exhausted")
	ErrInvalidParams      = errors.New("muse invalid parameters")
	ErrTemporaryUpstream  = errors.New("muse upstream temporary error")
	errGatewayUnavailable = fmt.Errorf("%w: gateway unavailable", ErrTemporaryUpstream)
	// ErrTaskFailed means the turn was accepted and finished without a usable
	// artifact; it does not wrap ErrTemporaryUpstream so callers never resubmit.
	ErrTaskFailed = errors.New("muse turn produced no artifact")
	// ErrContentPolicy marks a turn explicitly refused by Muse's content safety
	// or policy checks. It is terminal and never triggers account failover.
	ErrContentPolicy = errors.New("muse content policy rejection")
	// ErrTaskSubmissionUnknown marks a turn that the VM accepted but whose
	// outcome we never observed. Re-sending the prompt would ask the agent for
	// a second generation, so callers must not resubmit.
	ErrTaskSubmissionUnknown = fmt.Errorf("%w: turn submission outcome unknown; do not resubmit", ErrTemporaryUpstream)
)

// StageError records a credential-free Muse connection or submission failure
// stage (plus HTTP status when applicable) while preserving sentinel errors
// through Unwrap so retry, failover, and logging logic share one source of truth.
type StageError struct {
	Cause      error
	Stage      string
	StatusCode int
	Detail     string
}

func (e *StageError) Error() string {
	base := ErrTemporaryUpstream
	if e != nil && e.Cause != nil {
		base = e.Cause
	}
	if e == nil {
		return base.Error()
	}
	parts := []string{base.Error()}
	if e.Stage != "" {
		parts = append(parts, e.Stage)
	}
	if e.StatusCode > 0 {
		parts = append(parts, fmt.Sprintf("HTTP %d", e.StatusCode))
	}
	if d := sanitizeStageDetail(e.Detail); d != "" {
		parts = append(parts, d)
	}
	return strings.Join(parts, ": ")
}

func (e *StageError) Unwrap() error {
	if e == nil || e.Cause == nil {
		return ErrTemporaryUpstream
	}
	return e.Cause
}

// IsSessionUnassigned reports whether the Muse account currently has no
// assigned VM workspace (e.g., /api/session returned a non-"assigned" status).
func IsSessionUnassigned(err error) bool {
	var stage *StageError
	return errors.As(err, &stage) && stage.Stage == "session_unassigned"
}

// FailureSummary returns a credential-free operator summary describing why a
// Muse turn failed. It emits only error classes, fixed stage identifiers, HTTP
// status codes, and short enum tokens — never raw bodies, URLs, or cookies.
func FailureSummary(err error) string {
	if err == nil {
		return ""
	}
	var stage *StageError
	if errors.As(err, &stage) {
		var parts []string
		if stage.Stage != "" {
			parts = append(parts, stage.Stage)
		} else {
			parts = append(parts, "temporary")
		}
		if stage.StatusCode > 0 {
			parts = append(parts, fmt.Sprintf("http=%d", stage.StatusCode))
		}
		if d := sanitizeStageDetail(stage.Detail); d != "" {
			parts = append(parts, "detail="+d)
		}
		return strings.Join(parts, " ")
	}
	var task *TaskError
	if errors.As(err, &task) {
		if task.Stage != "" {
			return fmt.Sprintf("task:%s(%s)", task.Stage, task.Cause)
		}
		return fmt.Sprintf("task(%s)", task.Cause)
	}
	switch {
	case errors.Is(err, ErrNotActivated):
		return "not_activated"
	case errors.Is(err, ErrVMDisabled):
		return "vm_disabled"
	case errors.Is(err, ErrConfidentialVM):
		return "confidential_vm"
	case errors.Is(err, ErrAuth):
		return "auth"
	case errors.Is(err, ErrQuotaExhausted):
		return "quota"
	case errors.Is(err, ErrContentPolicy):
		return "content_policy"
	case errors.Is(err, ErrTaskSubmissionUnknown):
		return "submission_unknown"
	case errors.Is(err, ErrTaskFailed):
		return "task_failed"
	case errors.Is(err, ErrTemporaryUpstream):
		return "temporary"
	case errors.Is(err, context.DeadlineExceeded):
		return "deadline"
	case errors.Is(err, context.Canceled):
		return "canceled"
	default:
		return "error"
	}
}

func stageForAPIPath(apiPath string) string {
	switch apiPath {
	case "/api/session":
		return "session"
	case "/api/hatch/vm/wake":
		return "vm_wake"
	case "/api/hatch/token":
		return "gateway_token"
	case "/api/auth/check":
		return "auth_check"
	default:
		return "api"
	}
}

func isAdmissionInvalidated(raw []byte) (string, bool) {
	var denied struct {
		Type   string `json:"type"`
		Reason string `json:"reason"`
	}
	if json.Unmarshal(raw, &denied) == nil && strings.EqualFold(strings.TrimSpace(denied.Type), "hatchAdmissionInvalidated") {
		return strings.TrimSpace(denied.Reason), true
	}
	return "", false
}

func sanitizeStageDetail(raw string) string {
	raw = strings.TrimSpace(strings.ToLower(raw))
	if raw == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range raw {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
			if b.Len() >= 32 {
				break
			}
		}
	}
	return b.String()
}

// TaskError preserves the objective failure stage and any explanation actually
// returned by the upstream VM agent (assistant reply text or task/event error).
type TaskError struct {
	Cause  error
	Kind   string
	Stage  string
	Reason string
}

func (e *TaskError) Error() string {
	base := ErrTaskFailed
	if e != nil && e.Cause != nil {
		base = e.Cause
	}
	if e == nil {
		return base.Error()
	}
	parts := []string{base.Error()}
	if e.Kind != "" {
		parts = append(parts, e.Kind)
	}
	if e.Stage != "" {
		parts = append(parts, e.Stage)
	}
	if reason := strings.TrimSpace(e.Reason); reason != "" {
		parts = append(parts, truncate(reason, 200))
	}
	return strings.Join(parts, ": ")
}

func (e *TaskError) Unwrap() error {
	if e == nil || e.Cause == nil {
		return ErrTaskFailed
	}
	return e.Cause
}

type Client struct {
	proxypool.EgressConfig

	deviceID string
	baseURL  string
	nowFn    func() time.Time
}

func NewClient(proxy string) *Client {
	c := &Client{EgressConfig: proxypool.NewEgressConfig(proxy), deviceID: uuid.NewString()}
	c.EgressConfig.SetTrafficProvider("muse")
	return c
}

func (c *Client) baseOrigin() string {
	if c != nil && strings.TrimSpace(c.baseURL) != "" {
		return strings.TrimRight(strings.TrimSpace(c.baseURL), "/")
	}
	return origin
}

func (c *Client) now() time.Time {
	if c != nil && c.nowFn != nil {
		return c.nowFn()
	}
	return time.Now()
}

func (c *Client) egressProxy(account string) string {
	return c.EgressConfig.EgressProxy(account)
}

func (c *Client) newHTTPClient(timeout time.Duration, account string) (*http.Client, error) {
	client, err := c.EgressConfig.NewHTTPClient(timeout, account)
	if errors.Is(err, proxypool.ErrInvalidProxyURL) {
		return nil, fmt.Errorf("%w: invalid proxy URL", ErrInvalidParams)
	}
	return client, err
}

// IsMuseCookie identifies a muse.ai credential: a browser Cookie header that
// carries the hatch_sess session cookie or __Host-hatch_one_tap renewal token.
func IsMuseCookie(value string) bool {
	cookies := ParseCookies(value)
	return cookies[SessionCookie] != "" || cookies[OneTapCookie] != ""
}

func normalizeCookie(value string) string {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(strings.ToLower(value), "cookie:") {
		value = strings.TrimSpace(value[len("cookie:"):])
	}
	if strings.HasPrefix(value, "{") {
		var wrapped map[string]any
		if json.Unmarshal([]byte(value), &wrapped) == nil {
			if inner, ok := wrapped["cookie"].(string); ok {
				value = strings.TrimSpace(inner)
			}
		}
	}
	return value
}

func newRequestID() string { return uuid.NewString() }

// apiJSON calls a muse.ai endpoint with the browser session and decodes the
// JSON reply into out.
func (c *Client) apiJSON(ctx context.Context, method, path, cookie string, payload any, out any) error {
	_, err := c.apiJSONWithJar(ctx, method, path, cookie, nil, nil, payload, out)
	return err
}

func (c *Client) apiJSONWithJar(ctx context.Context, method, path, cookie string, jar map[string]string, exp map[string]int64, payload any, out any) (bool, error) {
	cookieHeader := ""
	if jar != nil {
		cookieHeader = SerializeCookies(jar)
	} else {
		cookieHeader = normalizeCookie(cookie)
	}
	if cookieHeader == "" {
		return false, ErrAuth
	}
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return false, fmt.Errorf("%w: encode request: %v", ErrInvalidParams, err)
		}
		body = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseOrigin()+path, body)
	if err != nil {
		return false, fmt.Errorf("%w: create request: %v", ErrTemporaryUpstream, err)
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Origin", origin)
	req.Header.Set("Referer", origin+"/thread/new")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.Header.Set("Sec-Fetch-Mode", "cors")
	req.Header.Set("Sec-Fetch-Dest", "empty")
	req.Header.Set("Cookie", cookieHeader)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	egressKey := accountKeyFromContext(ctx, cookieHeader)
	client, err := c.newHTTPClient(apiTimeout, egressKey)
	if err != nil {
		return false, err
	}
	stage := stageForAPIPath(path)
	resp, err := client.Do(req)
	if err != nil {
		return false, &StageError{Cause: ErrTemporaryUpstream, Stage: stage, Detail: "transport"}
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAPIResponseBytes))
	if err != nil {
		return false, &StageError{Cause: ErrTemporaryUpstream, Stage: stage, Detail: "read"}
	}
	rotated := false
	if jar != nil && resp.StatusCode >= 200 && resp.StatusCode <= 299 {
		rotated = harvestResponseCookies(resp, jar, exp, c.now(), true)
	}
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return rotated, ErrAuth
	case resp.StatusCode == http.StatusForbidden, resp.StatusCode == http.StatusProxyAuthRequired:
		if resp.StatusCode == http.StatusForbidden {
			if reason, ok := isAdmissionInvalidated(raw); ok {
				return rotated, fmt.Errorf("%w: %s", ErrNotActivated, reason)
			}
		}
		// muse answers 403 for egress and region problems, not for an expired
		// session, so it must never mark the account dead.
		return rotated, &StageError{Cause: ErrTemporaryUpstream, Stage: "egress", StatusCode: resp.StatusCode}
	case resp.StatusCode >= 500 && resp.StatusCode < 600:
		return rotated, &StageError{Cause: errGatewayUnavailable, Stage: stage, StatusCode: resp.StatusCode}
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		return rotated, &StageError{Cause: ErrTemporaryUpstream, Stage: stage, StatusCode: resp.StatusCode}
	}
	if out == nil {
		return rotated, nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return rotated, &StageError{Cause: ErrTemporaryUpstream, Stage: stage, Detail: "decode"}
	}
	return rotated, nil
}

// FetchProfile validates the session against /api/auth/check. The upstream
// access token in that reply is deliberately dropped.
func (c *Client) FetchProfile(ctx context.Context, cookie string) (map[string]any, error) {
	var reply struct {
		OK         bool   `json:"ok"`
		Outcome    string `json:"outcome"`
		ViewerID   string `json:"viewer_id"`
		SessionID  string `json:"session_binding_id"`
		AccessTok  string `json:"access_token"`
		CheckError string `json:"error"`
	}
	if err := c.apiJSON(ctx, http.MethodPost, "/api/auth/check", cookie, nil, &reply); err != nil {
		return nil, err
	}
	if !reply.OK || strings.TrimSpace(reply.ViewerID) == "" {
		return nil, ErrAuth
	}
	return map[string]any{
		"user_id":            reply.ViewerID,
		"session_binding_id": reply.SessionID,
		"outcome":            reply.Outcome,
	}, nil
}

// FetchCreditsBalance reports an unknown balance. muse.ai only shows the
// remaining allowance as page text, so there is no authoritative probe.
func (c *Client) FetchCreditsBalance(ctx context.Context, cookie string) (map[string]any, error) {
	if !IsMuseCookie(cookie) {
		return nil, ErrAuth
	}
	if _, err := c.FetchProfile(ctx, cookie); err != nil {
		return nil, err
	}
	return map[string]any{
		"remaining": nil,
		"used":      nil,
		"total":     nil,
		"unknown":   true,
		"error":     nil,
	}, nil
}

type vmSession struct {
	Status   string `json:"status"`
	VMID     string `json:"vm_id"`
	VMName   string `json:"vm_name"`
	VMState  string `json:"vm_state"`
	VMType   string `json:"vm_type"`
	Endpoint string `json:"endpoint_url"`
}

func (c *Client) fetchSession(ctx context.Context, cookie string) (*vmSession, error) {
	var session vmSession
	if err := c.apiJSON(ctx, http.MethodGet, "/api/session", cookie, nil, &session); err != nil {
		return nil, err
	}
	if session.Status != "assigned" || strings.TrimSpace(session.VMID) == "" {
		return nil, &StageError{Cause: ErrTemporaryUpstream, Stage: "session_unassigned", Detail: session.Status}
	}
	if strings.EqualFold(strings.TrimSpace(session.VMState), "DISABLED") {
		return nil, ErrVMDisabled
	}
	return &session, nil
}

func (c *Client) wakeVM(ctx context.Context, cookie, vmID string) error {
	payload := map[string]any{
		"vm_id":              vmID,
		"retry_count":        0,
		"connect_attempt_id": newRequestID(),
	}
	return c.apiJSON(ctx, http.MethodPost, "/api/hatch/vm/wake", cookie, payload, nil)
}

// readySession resolves the account's VM and nudges it awake. The gateway keeps
// reporting vm_state UNKNOWN while the VM is already usable, and the browser
// opens the tunnel without waiting for RUNNING, so this must not block on it.
func (c *Client) readySession(ctx context.Context, cookie string) (*vmSession, error) {
	session, err := c.fetchSession(ctx, cookie)
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(session.VMState, "RUNNING") {
		if err := c.wakeVM(ctx, cookie, session.VMID); err != nil {
			return nil, err
		}
	}
	return session, nil
}

func (c *Client) gatewayTokens(ctx context.Context, cookie, vmID string) (string, string, error) {
	payload := map[string]any{
		"vmAddress":     "wss://" + vmID + ".metaaivm.com/",
		"vmName":        vmID,
		"force_refresh": true,
	}
	var reply struct {
		Token       string `json:"token"`
		NotaryToken string `json:"notary_token"`
		NotaryCamel string `json:"notaryToken"`
	}
	if err := c.apiJSON(ctx, http.MethodPost, "/api/hatch/token", cookie, payload, &reply); err != nil {
		return "", "", err
	}
	if strings.TrimSpace(reply.Token) == "" {
		return "", "", &StageError{Cause: ErrTemporaryUpstream, Stage: "gateway_token", Detail: "empty_token"}
	}
	notary := reply.NotaryToken
	if notary == "" {
		notary = reply.NotaryCamel
	}
	return reply.Token, notary, nil
}

// openTunnel resolves the account's VM, mints a gateway token, and completes
// the Noise handshake. Any Set-Cookie rotation returned by /api/session,
// /api/hatch/vm/wake, or /api/hatch/token is carried into subsequent steps and
// flushed to the account context sink before returning.
func (c *Client) openTunnel(ctx context.Context, cookie string) (*tunnel, error) {
	ac, _ := accountContextFrom(ctx)
	jar, exp := CleanCookies(ParseCookies(cookie), ac.cookiesExp)
	initialCookie := SerializeCookies(jar)
	if initialCookie == "" {
		return nil, ErrAuth
	}
	initialExp := cloneExpMap(exp)
	flushCookies := func() {
		if ac.onUpdate == nil {
			return
		}
		cleanCK, cleanExp := CleanCookies(jar, exp)
		nextCookie := SerializeCookies(cleanCK)
		if nextCookie != initialCookie || !maps.Equal(initialExp, cleanExp) {
			ac.onUpdate(CookieUpdate{Cookie: nextCookie, CookiesExp: cleanExp})
			initialCookie = nextCookie
			initialExp = cloneExpMap(cleanExp)
		}
	}
	defer flushCookies()

	var session *vmSession
	return retryGateway(ctx, func() (*tunnel, error) {
		if session == nil {
			var resolved vmSession
			if _, err := c.apiJSONWithJar(ctx, http.MethodGet, "/api/session", "", jar, exp, nil, &resolved); err != nil {
				return nil, err
			}
			if resolved.Status != "assigned" || strings.TrimSpace(resolved.VMID) == "" {
				return nil, &StageError{Cause: ErrTemporaryUpstream, Stage: "session_unassigned", Detail: resolved.Status}
			}
			if strings.EqualFold(strings.TrimSpace(resolved.VMState), "DISABLED") {
				return nil, ErrVMDisabled
			}
			if !strings.EqualFold(resolved.VMState, "RUNNING") {
				payload := map[string]any{
					"vm_id":              resolved.VMID,
					"retry_count":        0,
					"connect_attempt_id": newRequestID(),
				}
				if _, err := c.apiJSONWithJar(ctx, http.MethodPost, "/api/hatch/vm/wake", "", jar, exp, payload, nil); err != nil {
					return nil, err
				}
			}
			session = &resolved
		}
		tokenPayload := map[string]any{
			"vmAddress":     "wss://" + session.VMID + ".metaaivm.com/",
			"vmName":        session.VMID,
			"force_refresh": true,
		}
		var tokenReply struct {
			Token       string `json:"token"`
			NotaryToken string `json:"notary_token"`
			NotaryCamel string `json:"notaryToken"`
		}
		if _, err := c.apiJSONWithJar(ctx, http.MethodPost, "/api/hatch/token", "", jar, exp, tokenPayload, &tokenReply); err != nil {
			return nil, err
		}
		if strings.TrimSpace(tokenReply.Token) == "" {
			return nil, &StageError{Cause: ErrTemporaryUpstream, Stage: "gateway_token", Detail: "empty_token"}
		}
		notary := tokenReply.NotaryToken
		if notary == "" {
			notary = tokenReply.NotaryCamel
		}
		flushCookies()

		query := url.Values{}
		query.Set("vm_id", session.VMID)
		query.Set("auth_token", tokenReply.Token)
		if notary != "" {
			query.Set("notary_token", notary)
		}
		query.Set("app_id", appID)
		query.Set("app_version", appVersion)
		query.Set("request_id", newRequestID())
		wsURL := "wss://" + gatewayHost + noisePath + "?" + query.Encode()
		return dialTunnel(ctx, wsURL, c.egressProxy(accountKeyFromContext(ctx, initialCookie)))
	})
}

// A freshly woken VM can still return HTTP 502. Retry only the connection,
// never a chat turn or an upload. Each dial uses a fresh gateway token.
func retryGateway(ctx context.Context, connect func() (*tunnel, error)) (*tunnel, error) {
	for attempt := 0; ; attempt++ {
		t, err := connect()
		if !errors.Is(err, errGatewayUnavailable) || attempt >= 2 {
			return t, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Duration(attempt+1) * 3 * time.Second):
		}
	}
}
