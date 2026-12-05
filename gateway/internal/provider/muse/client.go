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
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/proxypool"
	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/proxysession"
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
	vmWakeAttempts      = 6
	vmWakeInterval      = 5 * time.Second
)

var (
	ErrAuth              = errors.New("muse auth failed")
	ErrQuotaExhausted    = errors.New("muse quota exhausted")
	ErrInvalidParams     = errors.New("muse invalid parameters")
	ErrTemporaryUpstream = errors.New("muse upstream temporary error")
	// ErrTaskFailed means the turn finished without a usable artifact.
	ErrTaskFailed = fmt.Errorf("%w: turn produced no artifact", ErrTemporaryUpstream)
	// ErrTaskSubmissionUnknown marks a turn that the VM accepted but whose
	// outcome we never observed. Re-sending the prompt would ask the agent for
	// a second generation, so callers must not resubmit.
	ErrTaskSubmissionUnknown = fmt.Errorf("%w: turn submission outcome unknown; do not resubmit", ErrTemporaryUpstream)
)

type Client struct {
	proxyMu  sync.RWMutex
	proxy    string
	assigner proxypool.Assigner

	deviceID string
}

func NewClient(proxy string) *Client {
	return &Client{proxy: strings.TrimSpace(proxy), deviceID: uuid.NewString()}
}

func (c *Client) SetProxy(proxy string) {
	if c == nil {
		return
	}
	c.proxyMu.Lock()
	c.proxy = strings.TrimSpace(proxy)
	c.proxyMu.Unlock()
}

func (c *Client) SetAssigner(assigner proxypool.Assigner) {
	if c == nil {
		return
	}
	c.proxyMu.Lock()
	c.assigner = assigner
	c.proxyMu.Unlock()
}

func (c *Client) RotateProxySession(cookie string) {
	if c == nil {
		return
	}
	if assigner := c.assignerValue(); assigner != nil {
		assigner.Rotate(proxyAccountID(cookie))
	}
}

func (c *Client) proxyValue() string {
	if c == nil {
		return ""
	}
	c.proxyMu.RLock()
	defer c.proxyMu.RUnlock()
	return c.proxy
}

func (c *Client) assignerValue() proxypool.Assigner {
	if c == nil {
		return nil
	}
	c.proxyMu.RLock()
	defer c.proxyMu.RUnlock()
	return c.assigner
}

func proxyAccountID(material string) string {
	if key := proxysession.Key(material); key != "" {
		return key
	}
	return "shared"
}

func (c *Client) egressProxy(account string) string {
	if c == nil {
		return ""
	}
	if assigner := c.assignerValue(); assigner != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if raw, ok := assigner.Assign(ctx, proxyAccountID(account), ""); ok {
			return raw
		}
	}
	return c.proxyValue()
}

func (c *Client) newHTTPClient(timeout time.Duration, account string) (*http.Client, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	if raw := c.egressProxy(account); raw != "" {
		proxyURL, err := url.Parse(raw)
		if err != nil || proxyURL.Scheme == "" || proxyURL.Host == "" {
			return nil, fmt.Errorf("%w: invalid proxy URL", ErrInvalidParams)
		}
		transport.Proxy = http.ProxyURL(proxyURL)
	}
	return &http.Client{
		Transport: transport,
		Timeout:   timeout,
		// The Cookie header is a durable browser session. Never let a redirect
		// replay it against another origin.
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}, nil
}

// IsMuseCookie identifies a muse.ai credential: a browser Cookie header that
// carries the hatch_sess session cookie.
func IsMuseCookie(value string) bool {
	return cookieValue(normalizeCookie(value), "hatch_sess") != ""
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

func cookieValue(cookie, name string) string {
	for _, part := range strings.Split(cookie, ";") {
		key, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if ok && strings.EqualFold(strings.TrimSpace(key), name) {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func newRequestID() string { return uuid.NewString() }

// apiJSON calls a muse.ai endpoint with the browser session and decodes the
// JSON reply into out.
func (c *Client) apiJSON(ctx context.Context, method, path, cookie string, payload any, out any) error {
	cookie = normalizeCookie(cookie)
	if cookie == "" {
		return ErrAuth
	}
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return fmt.Errorf("%w: encode request: %v", ErrInvalidParams, err)
		}
		body = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, origin+path, body)
	if err != nil {
		return fmt.Errorf("%w: create request: %v", ErrTemporaryUpstream, err)
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Origin", origin)
	req.Header.Set("Referer", origin+"/thread/new")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.Header.Set("Sec-Fetch-Mode", "cors")
	req.Header.Set("Sec-Fetch-Dest", "empty")
	req.Header.Set("Cookie", cookie)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client, err := c.newHTTPClient(apiTimeout, cookie)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrTemporaryUpstream, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAPIResponseBytes))
	if err != nil {
		return fmt.Errorf("%w: read response: %v", ErrTemporaryUpstream, err)
	}
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return ErrAuth
	case resp.StatusCode == http.StatusForbidden, resp.StatusCode == http.StatusProxyAuthRequired:
		// muse answers 403 for egress and region problems, not for an expired
		// session, so it must never mark the account dead.
		return fmt.Errorf("%w: upstream refused the egress (HTTP %d)", ErrTemporaryUpstream, resp.StatusCode)
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		return fmt.Errorf("%w: HTTP %d", ErrTemporaryUpstream, resp.StatusCode)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("%w: decode response: %v", ErrTemporaryUpstream, err)
	}
	return nil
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
	if err := c.apiJSON(ctx, http.MethodGet, "/api/auth/check", cookie, nil, &reply); err != nil {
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
		return nil, fmt.Errorf("%w: session status %q", ErrTemporaryUpstream, session.Status)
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

// readySession returns a session whose VM is running, waking it when needed.
func (c *Client) readySession(ctx context.Context, cookie string) (*vmSession, error) {
	session, err := c.fetchSession(ctx, cookie)
	if err != nil {
		return nil, err
	}
	if strings.EqualFold(session.VMState, "RUNNING") {
		return session, nil
	}
	if err := c.wakeVM(ctx, cookie, session.VMID); err != nil {
		return nil, err
	}
	for attempt := 0; attempt < vmWakeAttempts; attempt++ {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(vmWakeInterval):
		}
		session, err = c.fetchSession(ctx, cookie)
		if err != nil {
			return nil, err
		}
		if strings.EqualFold(session.VMState, "RUNNING") {
			return session, nil
		}
	}
	return nil, fmt.Errorf("%w: VM %s did not reach RUNNING (state %q)", ErrTemporaryUpstream, session.VMID, session.VMState)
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
		return "", "", fmt.Errorf("%w: gateway token missing from response", ErrTemporaryUpstream)
	}
	notary := reply.NotaryToken
	if notary == "" {
		notary = reply.NotaryCamel
	}
	return reply.Token, notary, nil
}

// openTunnel resolves the account's VM, mints a gateway token, and completes
// the Noise handshake.
func (c *Client) openTunnel(ctx context.Context, cookie string) (*tunnel, error) {
	cookie = normalizeCookie(cookie)
	if cookie == "" {
		return nil, ErrAuth
	}
	session, err := c.readySession(ctx, cookie)
	if err != nil {
		return nil, err
	}
	token, notary, err := c.gatewayTokens(ctx, cookie, session.VMID)
	if err != nil {
		return nil, err
	}
	query := url.Values{}
	query.Set("vm_id", session.VMID)
	query.Set("auth_token", token)
	if notary != "" {
		query.Set("notary_token", notary)
	}
	query.Set("app_id", appID)
	query.Set("app_version", appVersion)
	query.Set("request_id", newRequestID())
	wsURL := "wss://" + gatewayHost + noisePath + "?" + query.Encode()
	return dialTunnel(ctx, wsURL, c.egressProxy(cookie))
}
