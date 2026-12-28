package service

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/yypyyd/infinite-canvas/config"
	"github.com/yypyyd/infinite-canvas/repository"
)

type authError struct {
	status     int
	message    string
	retryAfter int
}

func (e authError) Error() string       { return e.message }
func (e authError) SafeMessage() string { return e.message }
func (e authError) HTTPStatus() int     { return e.status }
func (e authError) RetryAfter() int     { return e.retryAfter }

func AdminSessionMaxAge() int {
	hours := config.Cfg.JWTExpireHours
	if hours <= 0 || hours > 7*24 {
		hours = 7 * 24
	}
	return hours * 3600
}

func Logout(r *http.Request) error {
	tokens := []string{strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")}
	for _, name := range []string{"infinite_canvas_session", "infinite_canvas_admin_session"} {
		if cookie, err := r.Cookie(name); err == nil {
			tokens = append(tokens, cookie.Value)
		}
	}
	seen := map[string]bool{}
	for _, token := range tokens {
		user, ok, err := CurrentAuthUser(token)
		if err != nil {
			return err
		}
		if ok && !seen[user.ID] {
			if err := repository.RevokeUserSessions(user.ID); err != nil {
				return err
			}
			seen[user.ID] = true
		}
	}
	return nil
}

func RequestClientIP(r *http.Request) string {
	secret := config.Cfg.ReverseProxyToken
	if len(secret) >= 32 && subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Proxy-Token")), []byte(secret)) == 1 {
		if ip := net.ParseIP(strings.TrimSpace(r.Header.Get("X-Real-IP"))); ip != nil {
			return ip.String()
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.String()
	}
	return "unknown"
}

// Failures are shared by both login endpoints. In-flight reservations prevent parallel bypass.
type loginLimit struct {
	failures, inFlight, level int
	blockedUntil, expiresAt   time.Time
}

var loginLimits = struct {
	sync.Mutex
	items map[string]*loginLimit
}{items: make(map[string]*loginLimit)}

func loginLimitKey(kind, value string) string {
	sum := sha256.Sum256([]byte(value))
	return kind + ":" + hex.EncodeToString(sum[:])
}

func beginLoginAttempt(key string) (func(bool), error) {
	finish, err := beginLoginAttemptTracked(key)
	if err != nil {
		return nil, err
	}
	return func(success bool) { finish(success, !success) }, nil
}

func beginLoginAttemptTracked(key string) (func(success, countFailure bool), error) {
	loginLimits.Lock()
	defer loginLimits.Unlock()
	now := time.Now()
	for k, record := range loginLimits.items {
		if record.inFlight == 0 && !record.expiresAt.After(now) {
			delete(loginLimits.items, k)
		}
	}
	record := loginLimits.items[key]
	if record == nil {
		if len(loginLimits.items) >= 10000 {
			return nil, authError{429, "登录请求过于频繁，请稍后再试", 60}
		}
		record = &loginLimit{}
		loginLimits.items[key] = record
	}
	if record.blockedUntil.After(now) {
		return nil, authError{429, "登录尝试过于频繁，请稍后再试", int(time.Until(record.blockedUntil).Seconds()) + 1}
	}
	if !record.blockedUntil.IsZero() {
		record.failures = 0
		record.blockedUntil = time.Time{}
	}
	if record.failures+record.inFlight >= 5 {
		return nil, authError{429, "登录请求过于频繁，请稍后再试", 1}
	}
	record.inFlight++
	record.expiresAt = now.Add(24 * time.Hour)
	return func(success, countFailure bool) {
		loginLimits.Lock()
		defer loginLimits.Unlock()
		record.inFlight--
		if success {
			if strings.HasPrefix(key, "account:") || strings.HasPrefix(key, "reset_account:") {
				record.failures = 0
				record.level = 0
				record.blockedUntil = time.Time{}
			}
			return
		}
		if !countFailure {
			return
		}
		record.failures++
		if record.failures >= 5 && !record.blockedUntil.After(time.Now()) {
			record.blockedUntil = time.Now().Add(15 * time.Minute * time.Duration(1<<record.level))
			if record.level < 2 {
				record.level++
			}
		}
	}, nil
}

func isServerAuthError(err error) bool {
	if err == nil {
		return false
	}
	if failure, ok := err.(authError); ok {
		return failure.status >= 500
	}
	if _, ok := err.(safeMessageError); ok {
		return false
	}
	return true
}

func clearAccountLoginLimit(userID string) {
	if strings.TrimSpace(userID) == "" {
		return
	}
	key := loginLimitKey("account", userID)
	loginLimits.Lock()
	delete(loginLimits.items, key)
	loginLimits.Unlock()
}

func recordLogin(identifier, ip, requestID string, admin bool, err error) {
	result := "success"
	if err != nil {
		result = "failed"
	}
	status := 200
	if failure, ok := err.(authError); ok {
		status = failure.status
	} else if err != nil {
		status = 500
	}
	slog.Info("auth_login", "account_hash", loginLimitKey("account", strings.ToLower(identifier)), "client_ip", ip, "request_id", requestID, "admin", admin, "result", result, "status", status)
}

func recordPasswordReset(email, ip, requestID, stage string, err error) {
	result := "success"
	if err != nil {
		result = "failed"
	}
	status := 200
	if failure, ok := err.(authError); ok {
		status = failure.status
	} else if err != nil {
		status = 500
	}
	slog.Info("auth_password_reset", "stage", stage, "account_hash", loginLimitKey("account", strings.ToLower(strings.TrimSpace(email))), "client_ip", ip, "request_id", requestID, "result", result, "status", status)
}

func LoginChallengeSiteKey() string {
	if config.Cfg.TurnstileSiteKey == "" || config.Cfg.TurnstileSecretKey == "" || config.Cfg.TurnstileHostnames == "" {
		return ""
	}
	return config.Cfg.TurnstileSiteKey
}

func verifyLoginChallenge(ctx context.Context, token, ip string) error {
	return verifyTurnstileChallenge(ctx, token, ip, "login")
}

var turnstileClient = &http.Client{
	Transport: &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           turnstileDialContext,
		ForceAttemptHTTP2:     false,
		TLSNextProto:          make(map[string]func(string, *tls.Conn) http.RoundTripper),
		MaxIdleConns:          16,
		MaxIdleConnsPerHost:   8,
		IdleConnTimeout:       15 * time.Second,
		TLSHandshakeTimeout:   2500 * time.Millisecond,
		ResponseHeaderTimeout: 2500 * time.Millisecond,
		ExpectContinueTimeout: 1 * time.Second,
	},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// turnstileDialContext races short-timeout TCP dials across all resolved IPv4 addresses
// so packet loss, a blackholed Anycast IP, or a broken ECMP source-port hash cannot stall
// Turnstile verification until the outer request deadline.
func turnstileDialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return (&net.Dialer{Timeout: 2 * time.Second, KeepAlive: 30 * time.Second}).DialContext(ctx, network, address)
	}
	resolved, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil || len(resolved) == 0 {
		return (&net.Dialer{Timeout: 2 * time.Second, KeepAlive: 30 * time.Second}).DialContext(ctx, network, address)
	}
	var unique []string
	for _, item := range resolved {
		if item.IP.To4() != nil {
			unique = append(unique, net.JoinHostPort(item.IP.String(), port))
		}
	}
	if len(unique) == 0 {
		for _, item := range resolved {
			unique = append(unique, net.JoinHostPort(item.IP.String(), port))
		}
	}
	if len(unique) > 6 {
		unique = unique[:6]
	}
	targets := make([]string, 0, 6)
	for len(targets) < 6 {
		for _, addr := range unique {
			targets = append(targets, addr)
			if len(targets) >= 6 {
				break
			}
		}
	}

	var lastErr error
	for round := 0; round < 2; round++ {
		if ctx.Err() != nil {
			break
		}
		conn, dialErr := raceTCPDials(ctx, targets, 1200*time.Millisecond)
		if dialErr == nil {
			return conn, nil
		}
		lastErr = dialErr
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, ctx.Err()
}

func raceTCPDials(parent context.Context, targets []string, timeout time.Duration) (net.Conn, error) {
	roundCtx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()

	type dialResult struct {
		conn net.Conn
		err  error
	}
	results := make(chan dialResult, len(targets))
	dialer := &net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second}
	for _, target := range targets {
		go func(addr string) {
			conn, err := dialer.DialContext(roundCtx, "tcp", addr)
			results <- dialResult{conn: conn, err: err}
		}(target)
	}

	var winner net.Conn
	var lastErr error
	for range targets {
		res := <-results
		if res.err == nil {
			if winner == nil {
				winner = res.conn
				cancel()
			} else {
				_ = res.conn.Close()
			}
		} else {
			lastErr = res.err
		}
	}
	if winner != nil {
		return winner, nil
	}
	return nil, lastErr
}

func verifyTurnstileChallenge(ctx context.Context, token, ip, action string) error {
	if token == "" || len(token) > 2048 {
		return authError{401, "请先完成人机验证", 0}
	}
	outerCtx, outerCancel := context.WithTimeout(ctx, 12*time.Second)
	defer outerCancel()
	form := url.Values{"secret": {config.Cfg.TurnstileSecretKey}, "response": {token}}
	if parsed := net.ParseIP(ip); parsed != nil && !parsed.IsLoopback() && !parsed.IsPrivate() {
		form.Set("remoteip", ip)
	}
	payload := form.Encode()

	var response *http.Response
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if outerCtx.Err() != nil {
			break
		}
		attemptCtx, attemptCancel := context.WithTimeout(outerCtx, 4*time.Second)
		req, err := http.NewRequestWithContext(attemptCtx, http.MethodPost, "https://challenges.cloudflare.com/turnstile/v0/siteverify", strings.NewReader(payload))
		if err != nil {
			attemptCancel()
			return err
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response, lastErr = turnstileClient.Do(req)
		if lastErr == nil {
			defer attemptCancel()
			break
		}
		attemptCancel()
	}
	if lastErr != nil {
		slog.Warn("turnstile_verify_failed", "action", action, "error", lastErr.Error())
		return authError{503, "登录验证暂不可用，请稍后重试", 0}
	}
	defer response.Body.Close()
	var result struct {
		Success  bool   `json:"success"`
		Hostname string `json:"hostname"`
		Action   string `json:"action"`
	}
	if response.StatusCode != 200 || json.NewDecoder(io.LimitReader(response.Body, 16384)).Decode(&result) != nil {
		slog.Warn("turnstile_verify_bad_response", "action", action, "status", response.StatusCode)
		return authError{503, "登录验证暂不可用，请稍后重试", 0}
	}
	for _, hostname := range strings.Split(config.Cfg.TurnstileHostnames, ",") {
		if result.Success && result.Action == action && strings.EqualFold(result.Hostname, strings.TrimSpace(hostname)) {
			return nil
		}
	}
	return authError{401, "人机验证失败，请重新验证", 0}
}
