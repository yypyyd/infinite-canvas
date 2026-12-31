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
	"sort"
	"strings"
	"time"
)

const (
	SessionCookie = "hatch_sess"
	VMLCookie     = "hatch_vml"
	OneTapCookie  = "__Host-hatch_one_tap"
	DeviceCookie  = "hatch_native_auth_device"

	// Renewal thresholds matching muse.ai cookie lifetimes:
	//   - hatch_sess: 30d TTL -> renew proactively when < 15d remaining
	//   - hatch_native_auth_device: 30d TTL -> renew proactively when < 15d remaining
	//   - __Host-hatch_one_tap: 90d TTL -> renew proactively when < 30d remaining
	//   - hatch_vml: 48h TTL -> renewed by GET /api/session when < 36h remaining
	SessionRenewThreshold = 15 * 24 * time.Hour
	DeviceRenewThreshold  = 15 * 24 * time.Hour
	OneTapRenewThreshold  = 30 * 24 * time.Hour
	VMLTTL                = 48 * time.Hour
	VMLRenewThreshold     = 36 * time.Hour

	nativeAuthTimeout = 15 * time.Second
	oneTapTimeout     = 20 * time.Second
	sessionTimeout    = 15 * time.Second
	wakeTimeout       = 10 * time.Second
)

// ephemeralAuthCookies are short-lived handshake cookies used only within one
// /api/auth/native/* exchange and must never be persisted or sent to /api/session.
var ephemeralAuthCookies = map[string]struct{}{
	"hatch_native_auth_csrf":                {},
	"hatch_native_auth_state":               {},
	"hatch_native_auth_temp":                {},
	"hatch_native_auth_save_login":          {},
	"hatch_native_auth_provider_sso":        {},
	"hatch_native_auth_provider_disclosure": {},
	"hatch_native_auth_provider_completion": {},
	"oauth_csrf_token":                      {},
	"hatch_post_login_oauth_url":            {},
}

func isEphemeralAuthCookie(name string) bool {
	_, ok := ephemeralAuthCookies[name]
	return ok
}

// CookieUpdate carries rotated cookie values and parsed expiry timestamps (unix
// seconds) harvested from upstream Set-Cookie headers.
type CookieUpdate struct {
	Cookie     string
	CookiesExp map[string]int64
}

type accountContextKey struct{}

type accountContext struct {
	accountID  string
	cookiesExp map[string]int64
	onUpdate   func(CookieUpdate)
}

// WithAccountContext binds a stable egress key, known cookie expiries, and an
// optional rotation sink to ctx so normal generation and asset reads keep one
// sticky proxy session and persist rotated cookies immediately.
func WithAccountContext(ctx context.Context, accountID string, cookiesExp map[string]int64, onUpdate func(CookieUpdate)) context.Context {
	return context.WithValue(ctx, accountContextKey{}, accountContext{
		accountID:  strings.TrimSpace(accountID),
		cookiesExp: cloneExpMap(cookiesExp),
		onUpdate:   onUpdate,
	})
}

func accountContextFrom(ctx context.Context) (accountContext, bool) {
	if ctx == nil {
		return accountContext{}, false
	}
	value, ok := ctx.Value(accountContextKey{}).(accountContext)
	return value, ok
}

func accountKeyFromContext(ctx context.Context, fallback string) string {
	if ac, ok := accountContextFrom(ctx); ok && ac.accountID != "" {
		return ac.accountID
	}
	return fallback
}

// RenewOptions configures a dual-layer Muse session renewal.
type RenewOptions struct {
	AccountID   string
	CookiesExp  map[string]int64
	Anchor      time.Time
	WakeVM      bool
	AllowOneTap bool
}

// RenewResult reports the cleaned, merged cookies and session state observed
// during renewal.
type RenewResult struct {
	OK             bool
	Cookie         string
	CookiesExp     map[string]int64
	CookiesChanged bool
	OneTapRenewed  bool
	OneTapPruned   bool
	VMID           string
	VMState        string
	DisplayLabel   string
}

// SessionUnavailableError reports a 200 /api/session reply whose workspace is
// not currently assigned. Result still carries any cookies rotated by that
// response so callers can persist them before retrying later.
type SessionUnavailableError struct {
	Status string
	Result *RenewResult
}

func (e *SessionUnavailableError) Error() string {
	return fmt.Sprintf("%s: session status %q", ErrTemporaryUpstream, e.Status)
}

func (e *SessionUnavailableError) Unwrap() error {
	return &StageError{Cause: ErrTemporaryUpstream, Stage: "session_unassigned", Detail: e.Status}
}

// ParseCookies parses a normalized Cookie header into a map while preserving
// exact cookie names (case-sensitive for __Host- prefixes).
func ParseCookies(raw string) map[string]string {
	cleaned := normalizeCookie(raw)
	out := make(map[string]string)
	if cleaned == "" {
		return out
	}
	for _, part := range strings.Split(cleaned, ";") {
		key, val, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		if key == "" || val == "" {
			continue
		}
		if _, exists := out[key]; !exists {
			out[key] = val
		}
	}
	return out
}

// CleanCookies drops empty values, non-positive expiries, and ephemeral native
// auth handshake cookies.
func CleanCookies(cookies map[string]string, exp map[string]int64) (map[string]string, map[string]int64) {
	cleanCK := make(map[string]string, len(cookies))
	for k, v := range cookies {
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if k == "" || v == "" || isEphemeralAuthCookie(k) {
			continue
		}
		cleanCK[k] = v
	}
	cleanExp := make(map[string]int64, len(exp))
	for k, v := range exp {
		k = strings.TrimSpace(k)
		if k == "" || v <= 0 || isEphemeralAuthCookie(k) {
			continue
		}
		cleanExp[k] = v
	}
	return cleanCK, cleanExp
}

// SerializeCookies formats a cookie map into a deterministic Cookie header,
// omitting ephemeral handshake cookies.
func SerializeCookies(cookies map[string]string) string {
	return serializeCookieMap(cookies, true)
}

// CleanCookieHeader normalizes a Cookie header and removes ephemeral handshake
// cookies.
func CleanCookieHeader(raw string) string {
	ck, _ := CleanCookies(ParseCookies(raw), nil)
	return SerializeCookies(ck)
}

func serializeCookieMap(cookies map[string]string, dropEphemeral bool) string {
	if len(cookies) == 0 {
		return ""
	}
	keys := make([]string, 0, len(cookies))
	for k, v := range cookies {
		if k == "" || v == "" {
			continue
		}
		if dropEphemeral && isEphemeralAuthCookie(k) {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+cookies[k])
	}
	return strings.Join(parts, "; ")
}

func cloneExpMap(src map[string]int64) map[string]int64 {
	if len(src) == 0 {
		return map[string]int64{}
	}
	out := make(map[string]int64, len(src))
	for k, v := range src {
		if k != "" && v > 0 {
			out[k] = v
		}
	}
	return out
}

// HasOneTapCookie reports whether cookie contains a non-empty __Host-hatch_one_tap.
func HasOneTapCookie(cookie string) bool {
	return ParseCookies(cookie)[OneTapCookie] != ""
}

// OneTapReady reports whether the account holds a non-expired One-Tap token.
func OneTapReady(cookie string, exp map[string]int64, now time.Time) bool {
	cookies, cleanExp := CleanCookies(ParseCookies(cookie), exp)
	if cookies[OneTapCookie] == "" {
		return false
	}
	if otExp := cleanExp[OneTapCookie]; otExp > 0 && otExp <= now.Unix() {
		return false
	}
	return true
}

// NeedsOneTapRenewal reports whether the account has a redeemable One-Tap token
// and any long-lived session/device/one-tap cookie has entered its renewal window.
func NeedsOneTapRenewal(cookie string, exp map[string]int64, anchor time.Time, now time.Time) bool {
	cookies, cleanExp := CleanCookies(ParseCookies(cookie), exp)
	return needsOneTapRenewal(cookies, cleanExp, anchor, now)
}

func needsOneTapRenewal(cookies map[string]string, exp map[string]int64, anchor time.Time, now time.Time) bool {
	if cookies[OneTapCookie] == "" {
		return false
	}
	nowUnix := now.Unix()
	otExp := exp[OneTapCookie]
	if otExp > 0 && otExp <= nowUnix {
		return false
	}
	if cookies[SessionCookie] == "" {
		return true
	}
	if sessExp := exp[SessionCookie]; sessExp > 0 {
		if sessExp-nowUnix < int64(SessionRenewThreshold.Seconds()) {
			return true
		}
	} else if !anchor.IsZero() && now.Sub(anchor) >= SessionRenewThreshold {
		return true
	}
	if cookies[DeviceCookie] != "" {
		if devExp := exp[DeviceCookie]; devExp > 0 && devExp-nowUnix < int64(DeviceRenewThreshold.Seconds()) {
			return true
		}
	}
	if otExp > 0 && otExp-nowUnix < int64(OneTapRenewThreshold.Seconds()) {
		return true
	}
	return false
}

// AccountExpiry computes the effective session expiry: min(hatch_vml or anchor+48h, hatch_sess).
// This avoids reporting 48h remaining when hatch_sess is actually about to expire.
func AccountExpiry(exp map[string]int64, anchor time.Time) time.Time {
	var ts int64
	if vml := exp[VMLCookie]; vml > 0 {
		ts = vml
	} else if !anchor.IsZero() {
		ts = anchor.Add(VMLTTL).Unix()
	} else if sess := exp[SessionCookie]; sess > 0 {
		ts = sess
	} else {
		for _, v := range exp {
			if v > 0 && (ts == 0 || v < ts) {
				ts = v
			}
		}
	}
	if sess := exp[SessionCookie]; sess > 0 && (ts == 0 || sess < ts) {
		ts = sess
	}
	if ts <= 0 {
		return time.Time{}
	}
	return time.Unix(ts, 0).UTC()
}

// harvestResponseCookies walks Set-Cookie headers in wire order so a
// Max-Age=0 domain-clearing header followed by a replacement value resolves to
// the replacement value and its expiry.
func harvestResponseCookies(resp *http.Response, curCookies map[string]string, curExp map[string]int64, now time.Time, ignoreDeletions bool) bool {
	if resp == nil {
		return false
	}
	rotated := false
	nowUnix := now.Unix()
	for _, cookie := range resp.Cookies() {
		name := strings.TrimSpace(cookie.Name)
		if name == "" {
			continue
		}
		isDelete := cookie.Value == "" || cookie.MaxAge < 0 || (!cookie.Expires.IsZero() && !cookie.Expires.After(now))
		if isDelete {
			if !ignoreDeletions {
				delete(curCookies, name)
				delete(curExp, name)
			}
			continue
		}
		if curCookies[name] != cookie.Value && !isEphemeralAuthCookie(name) {
			rotated = true
		}
		curCookies[name] = cookie.Value
		if cookie.MaxAge > 0 {
			curExp[name] = nowUnix + int64(cookie.MaxAge)
		} else if !cookie.Expires.IsZero() && cookie.Expires.After(now) {
			curExp[name] = cookie.Expires.Unix()
		}
	}
	return rotated
}

type nativeSavedAccount struct {
	SavedAccountID  string `json:"saved_account_id"`
	DisplayLabel    string `json:"display_label"`
	OneTapAvailable *bool  `json:"one_tap_available"`
}

// RenewOneTap executes muse.ai's native One-Tap login exchange to silently mint
// a fresh 30d hatch_sess, 90d __Host-hatch_one_tap, and 30d device cookie.
func (c *Client) RenewOneTap(ctx context.Context, accountKey, cookie string, exp map[string]int64) (*RenewResult, error) {
	now := c.now()
	baseCookies, baseExp := CleanCookies(ParseCookies(cookie), exp)
	initialSerialized := SerializeCookies(baseCookies)
	initialExp := cloneExpMap(baseExp)
	if strings.TrimSpace(accountKey) == "" {
		accountKey = initialSerialized
	}
	mergedCookies, mergedExp, displayLabel, err := c.renewOneTap(ctx, accountKey, baseCookies, baseExp, now)
	if err != nil {
		return nil, err
	}
	serialized := SerializeCookies(mergedCookies)
	return &RenewResult{
		OK:             true,
		Cookie:         serialized,
		CookiesExp:     mergedExp,
		CookiesChanged: serialized != initialSerialized || !maps.Equal(initialExp, mergedExp),
		OneTapRenewed:  true,
		DisplayLabel:   displayLabel,
	}, nil
}

func (c *Client) renewOneTap(ctx context.Context, accountKey string, baseCookies map[string]string, baseExp map[string]int64, now time.Time) (map[string]string, map[string]int64, string, error) {
	if baseCookies[OneTapCookie] == "" {
		return nil, nil, "", fmt.Errorf("%w: missing %s credential", ErrAuth, OneTapCookie)
	}
	// Handshake starts in unauthenticated state: strip hatch_sess / hatch_vml
	// while retaining __Host-hatch_one_tap, hatch_native_auth_device, datr, etc.
	flowJar := make(map[string]string, len(baseCookies))
	flowExp := make(map[string]int64, len(baseExp))
	for k, v := range baseCookies {
		if k == SessionCookie || k == VMLCookie {
			continue
		}
		flowJar[k] = v
		if expVal := baseExp[k]; expVal > 0 {
			flowExp[k] = expVal
		}
	}

	postNative := func(endpoint string, payload any, csrfToken string, timeout time.Duration) (int, []byte, error) {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return 0, nil, fmt.Errorf("%w: encode native auth request: %v", ErrInvalidParams, err)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseOrigin()+"/api/auth/native/"+endpoint, bytes.NewReader(encoded))
		if err != nil {
			return 0, nil, fmt.Errorf("%w: create native auth request: %v", ErrTemporaryUpstream, err)
		}
		req.Header.Set("User-Agent", userAgent)
		req.Header.Set("Accept", "*/*")
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", origin)
		req.Header.Set("Referer", origin+"/login")
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		req.Header.Set("Sec-Fetch-Mode", "cors")
		req.Header.Set("Sec-Fetch-Dest", "empty")
		if csrfToken != "" {
			req.Header.Set("X-Hatch-CSRF-Token", csrfToken)
		}
		req.Header.Set("Cookie", serializeCookieMap(flowJar, false))

		client, err := c.newHTTPClient(timeout, accountKey)
		if err != nil {
			return 0, nil, err
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, fmt.Errorf("%w: one-tap /%s: %v", ErrTemporaryUpstream, endpoint, err)
		}
		defer resp.Body.Close()
		raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAPIResponseBytes))
		if err != nil {
			return 0, nil, fmt.Errorf("%w: read one-tap /%s: %v", ErrTemporaryUpstream, endpoint, err)
		}
		harvestResponseCookies(resp, flowJar, flowExp, now, false)
		if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusProxyAuthRequired {
			return resp.StatusCode, raw, fmt.Errorf("%w: upstream refused one-tap /%s egress (HTTP %d)", ErrTemporaryUpstream, endpoint, resp.StatusCode)
		}
		return resp.StatusCode, raw, nil
	}

	status, raw, err := postNative("restart", map[string]any{}, "", nativeAuthTimeout)
	if err != nil {
		return nil, nil, "", err
	}
	if status != http.StatusOK && status != http.StatusCreated {
		return nil, nil, "", fmt.Errorf("%w: one-tap /restart HTTP %d", ErrTemporaryUpstream, status)
	}
	var restartReply struct {
		CSRFToken     string               `json:"csrf_token"`
		SavedAccounts []nativeSavedAccount `json:"saved_accounts"`
	}
	if err := json.Unmarshal(raw, &restartReply); err != nil {
		return nil, nil, "", fmt.Errorf("%w: decode one-tap /restart: %v", ErrTemporaryUpstream, err)
	}
	csrf := strings.TrimSpace(restartReply.CSRFToken)
	if csrf == "" {
		return nil, nil, "", fmt.Errorf("%w: one-tap /restart missing csrf_token", ErrTemporaryUpstream)
	}

	savedAccounts := restartReply.SavedAccounts
	if len(savedAccounts) == 0 {
		status, raw, err = postNative("saved-accounts", map[string]any{}, csrf, nativeAuthTimeout)
		if err != nil {
			return nil, nil, "", err
		}
		if status != http.StatusOK {
			return nil, nil, "", fmt.Errorf("%w: one-tap /saved-accounts HTTP %d", ErrTemporaryUpstream, status)
		}
		var savedReply struct {
			SavedAccounts []nativeSavedAccount `json:"saved_accounts"`
		}
		if err := json.Unmarshal(raw, &savedReply); err != nil {
			return nil, nil, "", fmt.Errorf("%w: decode one-tap /saved-accounts: %v", ErrTemporaryUpstream, err)
		}
		savedAccounts = savedReply.SavedAccounts
	}

	var candidate *nativeSavedAccount
	for i := range savedAccounts {
		item := &savedAccounts[i]
		if strings.TrimSpace(item.SavedAccountID) == "" {
			continue
		}
		if item.OneTapAvailable != nil && !*item.OneTapAvailable {
			continue
		}
		candidate = item
		break
	}
	if candidate == nil {
		return nil, nil, "", fmt.Errorf("%w: one-tap saved account unavailable", ErrAuth)
	}

	status, raw, err = postNative("one-tap-login", map[string]any{
		"saved_account_id":             candidate.SavedAccountID,
		"security_key_related_origins": false,
	}, csrf, oneTapTimeout)
	if err != nil {
		return nil, nil, "", err
	}
	if status == http.StatusTooManyRequests || status >= 500 {
		return nil, nil, "", fmt.Errorf("%w: one-tap login HTTP %d", ErrTemporaryUpstream, status)
	}
	if status != http.StatusOK && status != http.StatusCreated && status != http.StatusFound && status != http.StatusSeeOther {
		return nil, nil, "", fmt.Errorf("%w: one-tap login rejected (HTTP %d)", ErrAuth, status)
	}
	if status == http.StatusOK || status == http.StatusCreated {
		var loginReply struct {
			OneTap               string `json:"one_tap"`
			Reason               string `json:"reason"`
			RegistrationState    string `json:"registration_state"`
			ReactivationRequired bool   `json:"reactivation_required"`
		}
		if json.Unmarshal(raw, &loginReply) == nil {
			if loginReply.OneTap == "unavailable" {
				return nil, nil, "", fmt.Errorf("%w: one-tap unavailable (%s)", ErrAuth, strings.TrimSpace(loginReply.Reason))
			}
			if loginReply.RegistrationState == "two_factor_required" {
				return nil, nil, "", fmt.Errorf("%w: one-tap requires 2FA", ErrAuth)
			}
			if loginReply.ReactivationRequired {
				return nil, nil, "", fmt.Errorf("%w: account requires reactivation", ErrAuth)
			}
		}
	}
	if strings.TrimSpace(flowJar[SessionCookie]) == "" {
		return nil, nil, "", fmt.Errorf("%w: one-tap login did not issue %s", ErrAuth, SessionCookie)
	}

	mergedCookies := make(map[string]string, len(baseCookies)+len(flowJar))
	for k, v := range baseCookies {
		mergedCookies[k] = v
	}
	for k, v := range flowJar {
		if v != "" {
			mergedCookies[k] = v
		}
	}
	mergedExp := make(map[string]int64, len(baseExp)+len(flowExp))
	for k, v := range baseExp {
		mergedExp[k] = v
	}
	for k, v := range flowExp {
		if v > 0 {
			mergedExp[k] = v
		}
	}
	cleanCK, cleanExp := CleanCookies(mergedCookies, mergedExp)
	return cleanCK, cleanExp, strings.TrimSpace(candidate.DisplayLabel), nil
}

// RenewSession performs dual-layer silent session renewal:
//  1. Proactive One-Tap renewal when hatch_sess (<15d), device (<15d), or
//     __Host-hatch_one_tap (<30d) enters its renewal window;
//  2. GET /api/session to renew 48h hatch_vml and harvest rotated cookies, with
//     reactive One-Tap self-healing on HTTP 401;
//  3. Optional best-effort /api/hatch/vm/wake when the VM is not RUNNING.
func (c *Client) RenewSession(ctx context.Context, cookie string, opts RenewOptions) (*RenewResult, error) {
	now := c.now()
	curCookies, curExp := CleanCookies(ParseCookies(cookie), opts.CookiesExp)
	initialSerialized := SerializeCookies(curCookies)
	initialExp := cloneExpMap(curExp)
	accountKey := strings.TrimSpace(opts.AccountID)
	if accountKey == "" {
		accountKey = initialSerialized
	}
	if curCookies[SessionCookie] == "" && (!opts.AllowOneTap || curCookies[OneTapCookie] == "") {
		return nil, ErrAuth
	}

	var (
		oneTapRenewed   bool
		oneTapPruned    bool
		oneTapAttempted bool
		displayLabel    string
	)
	buildResult := func(ok bool, vmID, vmState string) *RenewResult {
		cleanCK, cleanExp := CleanCookies(curCookies, curExp)
		serialized := SerializeCookies(cleanCK)
		return &RenewResult{
			OK:             ok,
			Cookie:         serialized,
			CookiesExp:     cleanExp,
			CookiesChanged: serialized != initialSerialized || !maps.Equal(initialExp, cleanExp),
			OneTapRenewed:  oneTapRenewed,
			OneTapPruned:   oneTapPruned,
			VMID:           vmID,
			VMState:        vmState,
			DisplayLabel:   displayLabel,
		}
	}

	// Layer 1: proactive One-Tap renewal before hatch_sess/device/one_tap expires.
	if opts.AllowOneTap && needsOneTapRenewal(curCookies, curExp, opts.Anchor, now) {
		oneTapAttempted = true
		renewedCookies, renewedExp, label, otErr := c.renewOneTap(ctx, accountKey, curCookies, curExp, now)
		switch {
		case otErr == nil:
			curCookies, curExp = renewedCookies, renewedExp
			oneTapRenewed = true
			displayLabel = label
		case errors.Is(otErr, ErrAuth):
			// Prune dead One-Tap token so periodic maintenance does not keep
			// re-attempting it; continue checking existing hatch_sess if present.
			delete(curCookies, OneTapCookie)
			delete(curExp, OneTapCookie)
			oneTapPruned = true
			if curCookies[SessionCookie] == "" {
				return buildResult(false, "", ""), otErr
			}
		default:
			if curCookies[SessionCookie] == "" {
				return nil, otErr
			}
		}
	}

	doSessionGet := func() (*http.Response, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseOrigin()+"/api/session", nil)
		if err != nil {
			return nil, nil, fmt.Errorf("%w: create /api/session request: %v", ErrTemporaryUpstream, err)
		}
		req.Header.Set("User-Agent", userAgent)
		req.Header.Set("Accept", "*/*")
		req.Header.Set("Origin", origin)
		req.Header.Set("Referer", origin+"/thread/new")
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		req.Header.Set("Sec-Fetch-Mode", "cors")
		req.Header.Set("Sec-Fetch-Dest", "empty")
		req.Header.Set("Cookie", SerializeCookies(curCookies))

		client, err := c.newHTTPClient(sessionTimeout, accountKey)
		if err != nil {
			return nil, nil, err
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, nil, fmt.Errorf("%w: /api/session: %v", ErrTemporaryUpstream, err)
		}
		defer resp.Body.Close()
		raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAPIResponseBytes))
		if err != nil {
			return nil, nil, fmt.Errorf("%w: read /api/session: %v", ErrTemporaryUpstream, err)
		}
		return resp, raw, nil
	}

	resp, raw, err := doSessionGet()
	if err != nil {
		return nil, err
	}

	// Reactive 401 self-healing: hatch_sess expired unexpectedly; redeem One-Tap once.
	if resp.StatusCode == http.StatusUnauthorized && opts.AllowOneTap && !oneTapAttempted && curCookies[OneTapCookie] != "" {
		oneTapAttempted = true
		renewedCookies, renewedExp, label, otErr := c.renewOneTap(ctx, accountKey, curCookies, curExp, now)
		if otErr != nil {
			if errors.Is(otErr, ErrAuth) {
				delete(curCookies, OneTapCookie)
				delete(curExp, OneTapCookie)
				oneTapPruned = true
				return buildResult(false, "", ""), otErr
			}
			// Preserve temporary errors so a transient One-Tap failure does not
			// permanently mark a recoverable account dead.
			return nil, otErr
		}
		curCookies, curExp = renewedCookies, renewedExp
		oneTapRenewed = true
		displayLabel = label
		resp, raw, err = doSessionGet()
		if err != nil {
			return nil, err
		}
	}

	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return buildResult(false, "", ""), ErrAuth
	case resp.StatusCode == http.StatusForbidden, resp.StatusCode == http.StatusProxyAuthRequired:
		if resp.StatusCode == http.StatusForbidden {
			if reason, ok := isAdmissionInvalidated(raw); ok {
				return buildResult(false, "", ""), fmt.Errorf("%w: %s", ErrNotActivated, reason)
			}
		}
		return nil, &StageError{Cause: ErrTemporaryUpstream, Stage: "egress", StatusCode: resp.StatusCode}
	case resp.StatusCode != http.StatusOK:
		return nil, &StageError{Cause: ErrTemporaryUpstream, Stage: "session", StatusCode: resp.StatusCode}
	}

	var session vmSession
	if err := json.Unmarshal(raw, &session); err != nil {
		return nil, fmt.Errorf("%w: decode /api/session response: %v", ErrTemporaryUpstream, err)
	}

	// Harvest rotated cookies even when workspace assignment is temporarily
	// unavailable so a rotated hatch_sess is never discarded.
	harvestResponseCookies(resp, curCookies, curExp, now, true)
	curCookies, curExp = CleanCookies(curCookies, curExp)

	if session.Status != "assigned" || strings.TrimSpace(session.VMID) == "" {
		res := buildResult(false, strings.TrimSpace(session.VMID), strings.TrimSpace(session.VMState))
		return res, &SessionUnavailableError{Status: session.Status, Result: res}
	}
	if strings.EqualFold(strings.TrimSpace(session.VMState), "DISABLED") {
		res := buildResult(false, strings.TrimSpace(session.VMID), strings.TrimSpace(session.VMState))
		return res, ErrVMDisabled
	}

	if opts.WakeVM && !strings.EqualFold(session.VMState, "DISABLED") && !strings.EqualFold(session.VMState, "RUNNING") {
		payload, _ := json.Marshal(map[string]any{
			"vm_id":              session.VMID,
			"retry_count":        0,
			"connect_attempt_id": newRequestID(),
		})
		if wakeReq, reqErr := http.NewRequestWithContext(ctx, http.MethodPost, c.baseOrigin()+"/api/hatch/vm/wake", bytes.NewReader(payload)); reqErr == nil {
			wakeReq.Header.Set("User-Agent", userAgent)
			wakeReq.Header.Set("Accept", "*/*")
			wakeReq.Header.Set("Content-Type", "application/json")
			wakeReq.Header.Set("Origin", origin)
			wakeReq.Header.Set("Referer", origin+"/thread/new")
			wakeReq.Header.Set("Sec-Fetch-Site", "same-origin")
			wakeReq.Header.Set("Sec-Fetch-Mode", "cors")
			wakeReq.Header.Set("Sec-Fetch-Dest", "empty")
			wakeReq.Header.Set("Cookie", SerializeCookies(curCookies))
			if client, clientErr := c.newHTTPClient(wakeTimeout, accountKey); clientErr == nil {
				if wakeResp, wakeErr := client.Do(wakeReq); wakeErr == nil {
					_, _ = io.Copy(io.Discard, io.LimitReader(wakeResp.Body, maxAPIResponseBytes))
					_ = wakeResp.Body.Close()
					harvestResponseCookies(wakeResp, curCookies, curExp, now, true)
					curCookies, curExp = CleanCookies(curCookies, curExp)
				}
			}
		}
	}

	return buildResult(true, strings.TrimSpace(session.VMID), strings.TrimSpace(session.VMState)), nil
}
