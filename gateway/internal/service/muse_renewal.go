package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"strings"
	"sync"
	"time"

	"github.com/yypyyd/infinite-canvas/gateway/internal/model"
	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/muse"
	"gorm.io/datatypes"
)

const (
	museCookiesExpMetaKey       = "muse_cookies_exp"
	museExpiryAnchorMetaKey     = "muse_expiry_anchor"
	museSessionExpiresAtMetaKey = "muse_session_expires_at"
	museVMLExpiresAtMetaKey     = "muse_vml_expires_at"
	museSessExpiresAtMetaKey    = "muse_sess_expires_at"
	museOneTapExpiresAtMetaKey  = "muse_onetap_expires_at"
	museOneTapReadyMetaKey      = "muse_one_tap_ready"
	museLastKeepaliveAtMetaKey  = "muse_last_keepalive_at"
	museLastOneTapAtMetaKey     = "muse_last_one_tap_at"
	museRenewCheckedAtMetaKey   = "muse_renew_checked_at"
	museRenewFailuresMetaKey    = "muse_renew_failures"
	museRenewNextRetryAtMetaKey = "muse_renew_next_retry_at"
	museRenewErrorMetaKey       = "muse_renew_error"
	museRenewNoteMetaKey        = "muse_renew_note"
	museVMStateMetaKey          = "muse_vm_state"

	museKeepaliveMinGap     = 6 * time.Hour
	museRecentRenewDedup    = 10 * time.Minute
	museRenewPerAccountWait = 45 * time.Second
	museRenewBatchSpacing   = 500 * time.Millisecond
	museRenewBaseBackoff    = 5 * time.Minute
	museRenewMaxBackoff     = time.Hour
)

func jsonMapInt64(m datatypes.JSONMap, key string) int64 {
	if m == nil {
		return 0
	}
	v, ok := m[key]
	if !ok || v == nil {
		return 0
	}
	return int64(floatValue(v))
}

func museCookiesExpFromMeta(meta datatypes.JSONMap) map[string]int64 {
	out := make(map[string]int64)
	if meta == nil {
		return out
	}
	raw, ok := meta[museCookiesExpMetaKey]
	if !ok || raw == nil {
		return out
	}
	switch typed := raw.(type) {
	case map[string]any:
		for k, v := range typed {
			if ts := int64(floatValue(v)); k != "" && ts > 0 {
				out[k] = ts
			}
		}
	case map[string]int64:
		for k, v := range typed {
			if k != "" && v > 0 {
				out[k] = v
			}
		}
	}
	return out
}

func museAnchorFromAccount(account model.TokenAccount) time.Time {
	if ts := jsonMapInt64(account.Meta, museExpiryAnchorMetaKey); ts > 0 {
		return time.Unix(ts, 0).UTC()
	}
	if account.AddedAt != nil && !account.AddedAt.IsZero() {
		return account.AddedAt.UTC()
	}
	if !account.CreatedAt.IsZero() {
		return account.CreatedAt.UTC()
	}
	return time.Time{}
}

func formatUnixRFC3339(ts int64) string {
	if ts <= 0 {
		return ""
	}
	return time.Unix(ts, 0).UTC().Format(time.RFC3339)
}

func museExpiryMetaPatch(cookie string, exp map[string]int64, prevAnchor time.Time, resetAnchor bool, now time.Time) map[string]any {
	cleanCK, cleanExp := muse.CleanCookies(muse.ParseCookies(cookie), exp)
	var anchor time.Time
	switch {
	case cleanExp[muse.VMLCookie] > 0:
		// Real hatch_vml expiry observed from Set-Cookie; clear fallback anchor.
		anchor = time.Time{}
	case resetAnchor:
		anchor = now.UTC()
	case !prevAnchor.IsZero():
		anchor = prevAnchor.UTC()
	default:
		anchor = now.UTC()
	}
	var anchorUnix int64
	if !anchor.IsZero() {
		anchorUnix = anchor.Unix()
	}
	expAt := muse.AccountExpiry(cleanExp, anchor)
	sessionExpiresAt := ""
	if !expAt.IsZero() {
		sessionExpiresAt = expAt.Format(time.RFC3339)
	}
	return map[string]any{
		museCookiesExpMetaKey:       cleanExp,
		museExpiryAnchorMetaKey:     anchorUnix,
		museSessionExpiresAtMetaKey: sessionExpiresAt,
		museVMLExpiresAtMetaKey:     formatUnixRFC3339(cleanExp[muse.VMLCookie]),
		museSessExpiresAtMetaKey:    formatUnixRFC3339(cleanExp[muse.SessionCookie]),
		museOneTapExpiresAtMetaKey:  formatUnixRFC3339(cleanExp[muse.OneTapCookie]),
		museOneTapReadyMetaKey:      muse.OneTapReady(muse.SerializeCookies(cleanCK), cleanExp, now),
	}
}

func museRenewalDue(account model.TokenAccount, now time.Time) bool {
	if account.Pool != "muse" || account.Status != "active" || account.Dead || strings.TrimSpace(account.Value) == "" {
		return false
	}
	nowUnix := now.Unix()
	if nextRetry := jsonMapInt64(account.Meta, museRenewNextRetryAtMetaKey); nextRetry > nowUnix {
		return false
	}
	lastKA := jsonMapInt64(account.Meta, museLastKeepaliveAtMetaKey)
	if lastKA <= 0 {
		return true
	}
	exp := museCookiesExpFromMeta(account.Meta)
	anchor := museAnchorFromAccount(account)
	if muse.NeedsOneTapRenewal(account.Value, exp, anchor, now) {
		return true
	}
	if nowUnix-lastKA >= int64(museKeepaliveMinGap.Seconds()) {
		expAt := muse.AccountExpiry(exp, anchor)
		if expAt.IsZero() || expAt.Sub(now) < muse.VMLRenewThreshold || strings.TrimSpace(stringValue(account.Meta[museRenewErrorMetaKey])) != "" {
			return true
		}
	}
	return false
}

func (s *TokenService) museLock(accountID string) *sync.Mutex {
	lockValue, _ := s.museRenewLocks.LoadOrStore(accountID, &sync.Mutex{})
	return lockValue.(*sync.Mutex)
}

// PersistMuseCookieUpdate merges rotated cookies observed during normal
// generation or asset reads without advancing the confirmed keepalive timestamp.
func (s *TokenService) PersistMuseCookieUpdate(ctx context.Context, accountID string, update muse.CookieUpdate) {
	if s == nil || s.tokens == nil {
		return
	}
	accountID = strings.TrimSpace(accountID)
	if accountID == "" || (strings.TrimSpace(update.Cookie) == "" && len(update.CookiesExp) == 0) {
		return
	}
	lock := s.museLock(accountID)
	lock.Lock()
	defer lock.Unlock()

	bookCtx := context.WithoutCancel(ctx)
	current, err := s.tokens.Get(bookCtx, "muse", accountID)
	if err != nil || current == nil {
		return
	}
	curCookies, curExp := muse.CleanCookies(muse.ParseCookies(current.Value), museCookiesExpFromMeta(current.Meta))
	beforeCookie := muse.SerializeCookies(curCookies)
	beforeExp := make(map[string]int64, len(curExp))
	maps.Copy(beforeExp, curExp)

	for k, v := range muse.ParseCookies(update.Cookie) {
		curCookies[k] = v
	}
	for k, v := range update.CookiesExp {
		if v > 0 {
			curExp[k] = v
		}
	}
	mergedCookies, mergedExp := muse.CleanCookies(curCookies, curExp)
	afterCookie := muse.SerializeCookies(mergedCookies)
	if afterCookie == beforeCookie && maps.Equal(beforeExp, mergedExp) {
		return
	}
	metaPatch := museExpiryMetaPatch(afterCookie, mergedExp, museAnchorFromAccount(*current), false, time.Now())
	patch := map[string]any{}
	if afterCookie != "" && afterCookie != current.Value {
		patch["value"] = afterCookie
	}
	recordBookkeepingError("persist rotated muse cookie", s.tokens.UpdateMergingMeta(bookCtx, "muse", current.ID, metaPatch, patch))
}

// RenewMuseAccount runs dual-layer renewal (proactive/reactive One-Tap + 48h
// /api/session lease refresh) for one Muse account and persists the result.
func (s *TokenService) RenewMuseAccount(ctx context.Context, accountID string, force, wakeVM bool) (*model.TokenAccount, *muse.RenewResult, error) {
	return s.renewMuseAccount(ctx, accountID, "", force, wakeVM)
}

// RenewMuseAccountOnAuth runs reactive renewal after an upstream 401 on
// failedCookie. If a sibling request already rotated the cookie while waiting
// for the per-account lock, it returns that fresh account without double-spending
// the One-Tap nonce.
func (s *TokenService) RenewMuseAccountOnAuth(ctx context.Context, accountID, failedCookie string) (*model.TokenAccount, error) {
	account, _, err := s.renewMuseAccount(ctx, accountID, failedCookie, true, false)
	return account, err
}

func (s *TokenService) renewMuseAccount(ctx context.Context, accountID, failedCookie string, force, wakeVM bool) (*model.TokenAccount, *muse.RenewResult, error) {
	if s == nil || s.tokens == nil || s.muse == nil {
		return nil, nil, errors.New("muse client not configured")
	}
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return nil, nil, errors.New("account id required")
	}

	lock := s.museLock(accountID)
	lock.Lock()
	defer lock.Unlock()

	current, err := s.tokens.Get(ctx, "muse", accountID)
	if err != nil {
		return nil, nil, err
	}
	if strings.TrimSpace(current.Value) == "" {
		return nil, nil, muse.ErrAuth
	}
	if failedCookie != "" && !current.Dead && current.Status == "active" &&
		muse.CleanCookieHeader(current.Value) != muse.CleanCookieHeader(failedCookie) {
		return current, nil, nil
	}

	now := time.Now()
	exp := museCookiesExpFromMeta(current.Meta)
	anchor := museAnchorFromAccount(*current)
	if !force {
		lastKA := jsonMapInt64(current.Meta, museLastKeepaliveAtMetaKey)
		if lastKA > 0 && now.Unix()-lastKA < int64(museRecentRenewDedup.Seconds()) &&
			!muse.NeedsOneTapRenewal(current.Value, exp, anchor, now) {
			return current, nil, nil
		}
		if !museRenewalDue(*current, now) {
			return current, nil, nil
		}
	}

	s.applyProxy(ctx)
	res, renewErr := s.muse.RenewSession(ctx, current.Value, muse.RenewOptions{
		AccountID:   current.ID,
		CookiesExp:  exp,
		Anchor:      anchor,
		WakeVM:      wakeVM,
		AllowOneTap: true,
	})
	bookCtx := context.WithoutCancel(ctx)
	checkedAt := time.Now()

	if renewErr != nil {
		var unavail *muse.SessionUnavailableError
		if errors.As(renewErr, &unavail) {
			failures, nextRetry := museRenewBackoff(current.Meta, checkedAt)
			metaPatch := map[string]any{
				museRenewCheckedAtMetaKey:   checkedAt.Unix(),
				museRenewFailuresMetaKey:    failures,
				museRenewNextRetryAtMetaKey: nextRetry.Unix(),
				museRenewErrorMetaKey:       fmt.Sprintf("工作区暂未分配 (%s)", unavail.Status),
				museRenewNoteMetaKey:        "保活未确认（工作区暂未分配，保留账号状态）",
			}
			patch := map[string]any{}
			if unavail.Result != nil && unavail.Result.CookiesChanged {
				for k, v := range museExpiryMetaPatch(unavail.Result.Cookie, unavail.Result.CookiesExp, anchor, false, checkedAt) {
					metaPatch[k] = v
				}
				if unavail.Result.Cookie != "" && unavail.Result.Cookie != current.Value {
					patch["value"] = unavail.Result.Cookie
				}
			}
			recordBookkeepingError("record muse session unavailable", s.tokens.UpdateMergingMeta(bookCtx, "muse", current.ID, metaPatch, patch))
			return current, unavail.Result, renewErr
		}

		if errors.Is(renewErr, muse.ErrVMDisabled) {
			metaPatch := map[string]any{
				museVMStateMetaKey:          "DISABLED",
				museRenewCheckedAtMetaKey:   checkedAt.Unix(),
				museRenewFailuresMetaKey:    0,
				museRenewNextRetryAtMetaKey: int64(0),
				museRenewErrorMetaKey:       "云端工作区已被上游停用 (VM DISABLED)",
				museRenewNoteMetaKey:        "上游 VM 已停用，已自动停用该账号",
			}
			patch := map[string]any{
				"status": "disabled",
				"dead":   true,
			}
			recordBookkeepingError("mark muse vm disabled dead", s.tokens.UpdateMergingMeta(bookCtx, "muse", current.ID, metaPatch, patch))
			return nil, res, renewErr
		}

		if errors.Is(renewErr, muse.ErrNotActivated) {
			metaPatch := map[string]any{
				museRenewCheckedAtMetaKey:   checkedAt.Unix(),
				museRenewFailuresMetaKey:    0,
				museRenewNextRetryAtMetaKey: int64(0),
				museRenewErrorMetaKey:       "账号未激活或工作区准入已失效，请更换有效账号",
				museRenewNoteMetaKey:        "上游返回未激活/准入失效，已自动停用该账号",
			}
			patch := map[string]any{
				"status": "disabled",
				"dead":   true,
			}
			recordBookkeepingError("mark muse unactivated dead", s.tokens.UpdateMergingMeta(bookCtx, "muse", current.ID, metaPatch, patch))
			return nil, res, renewErr
		}

		if errors.Is(renewErr, muse.ErrAuth) {
			cookieToSave := current.Value
			expToSave := exp
			if res != nil && res.OneTapPruned && res.Cookie != "" {
				cookieToSave = res.Cookie
				expToSave = res.CookiesExp
			}
			metaPatch := museExpiryMetaPatch(cookieToSave, expToSave, anchor, false, checkedAt)
			metaPatch[museOneTapReadyMetaKey] = false
			metaPatch[museRenewCheckedAtMetaKey] = checkedAt.Unix()
			metaPatch[museRenewFailuresMetaKey] = 0
			metaPatch[museRenewNextRetryAtMetaKey] = int64(0)
			metaPatch[museRenewErrorMetaKey] = "会话已失效，请重新导入 Cookie"
			metaPatch[museRenewNoteMetaKey] = "保活认证失败，请在官网重新登录并导入 Cookie"
			patch := map[string]any{
				"status": "disabled",
				"dead":   true,
			}
			if cookieToSave != current.Value {
				patch["value"] = cookieToSave
			}
			recordBookkeepingError("mark muse auth dead", s.tokens.UpdateMergingMeta(bookCtx, "muse", current.ID, metaPatch, patch))
			return nil, res, renewErr
		}

		failures, nextRetry := museRenewBackoff(current.Meta, checkedAt)
		metaPatch := map[string]any{
			museRenewCheckedAtMetaKey:   checkedAt.Unix(),
			museRenewFailuresMetaKey:    failures,
			museRenewNextRetryAtMetaKey: nextRetry.Unix(),
			museRenewErrorMetaKey:       PublicGenerationMessage(renewErr),
			museRenewNoteMetaKey:        "保活临时失败（保留账号状态，稍后重试）",
		}
		recordBookkeepingError("record muse temporary renew failure", s.tokens.UpdateMergingMeta(bookCtx, "muse", current.ID, metaPatch, nil))
		return current, res, renewErr
	}

	nextCookie := res.Cookie
	if nextCookie == "" {
		nextCookie = current.Value
	}
	metaPatch := museExpiryMetaPatch(nextCookie, res.CookiesExp, anchor, false, checkedAt)
	metaPatch[museLastKeepaliveAtMetaKey] = checkedAt.Unix()
	metaPatch[museRenewCheckedAtMetaKey] = checkedAt.Unix()
	metaPatch[museRenewFailuresMetaKey] = 0
	metaPatch[museRenewNextRetryAtMetaKey] = int64(0)
	metaPatch[museRenewErrorMetaKey] = ""
	if res.VMState != "" {
		metaPatch[museVMStateMetaKey] = res.VMState
	}
	if res.OneTapRenewed {
		metaPatch[museLastOneTapAtMetaKey] = checkedAt.Unix()
		metaPatch[museRenewNoteMetaKey] = "会话有效 · 免密续签 30 天"
	} else {
		metaPatch[museRenewNoteMetaKey] = "会话有效 · 自动保活"
	}

	patch := map[string]any{}
	if nextCookie != current.Value {
		patch["value"] = nextCookie
	}
	// Revive previously dead accounts when an operator manually triggers renewal
	// and One-Tap/session succeeds; preserve manual disablement on healthy rows.
	if current.Dead {
		patch["status"] = "active"
		patch["dead"] = false
		patch["fails"] = 0
	}
	if strings.TrimSpace(current.AccountDisplayName) == "" && strings.TrimSpace(res.DisplayLabel) != "" {
		patch["account_display_name"] = strings.TrimSpace(res.DisplayLabel)
	}
	if err := s.tokens.UpdateMergingMeta(bookCtx, "muse", current.ID, metaPatch, patch); err != nil {
		return nil, res, err
	}
	log.Printf("muse renewal: account=%s one_tap=%v rotated=%v vm=%s", current.ID, res.OneTapRenewed, res.CookiesChanged, res.VMState)

	updated, err := s.tokens.Get(bookCtx, "muse", current.ID)
	if err != nil {
		return current, res, nil
	}
	return updated, res, nil
}

func museRenewBackoff(meta datatypes.JSONMap, now time.Time) (int, time.Time) {
	failures, _ := jsonMapInt(meta, museRenewFailuresMetaKey)
	failures++
	delay := time.Duration(failures) * museRenewBaseBackoff
	if delay > museRenewMaxBackoff {
		delay = museRenewMaxBackoff
	}
	return failures, now.Add(delay)
}

// RenewDueMuseAccounts sweeps enabled Muse accounts whose keepalive or One-Tap
// renewal window has arrived. Individual failures are recorded with backoff and
// never abort the sweep.
func (s *TokenService) RenewDueMuseAccounts(ctx context.Context) (int, error) {
	if s == nil || s.tokens == nil || s.muse == nil {
		return 0, nil
	}
	accounts, err := s.tokens.ListByPool(ctx, "muse")
	if err != nil {
		return 0, err
	}
	now := time.Now()
	due := make([]model.TokenAccount, 0)
	for _, account := range accounts {
		if museRenewalDue(account, now) {
			due = append(due, account)
		}
	}
	renewed := 0
	for i, account := range due {
		if i > 0 {
			timer := time.NewTimer(museRenewBatchSpacing)
			select {
			case <-ctx.Done():
				timer.Stop()
				return renewed, ctx.Err()
			case <-timer.C:
			}
		}
		accCtx, cancel := context.WithTimeout(ctx, museRenewPerAccountWait)
		_, res, renewErr := s.RenewMuseAccount(accCtx, account.ID, false, true)
		cancel()
		if renewErr == nil && res != nil && res.OK {
			renewed++
		}
	}
	return renewed, nil
}

// museSessionStatus summarizes Muse session expiry and One-Tap readiness for
// the admin accounts table without leaking cookie values. ListAccounts omits
// the credential column, so empty account.Value falls back to persisted meta.
func museSessionStatus(account model.TokenAccount, now time.Time) (expiresAt, state, detail string, info map[string]any) {
	if account.Pool != "muse" {
		return "", "", "", nil
	}
	exp := museCookiesExpFromMeta(account.Meta)
	hasMeta := account.Meta != nil && (account.Meta[museOneTapReadyMetaKey] != nil || jsonMapInt64(account.Meta, museLastKeepaliveAtMetaKey) > 0)
	var anchor time.Time
	if hasMeta {
		anchor = museAnchorFromAccount(account)
	}
	expAt := muse.AccountExpiry(exp, anchor)

	var oneTapReady, oneTapDue bool
	if strings.TrimSpace(account.Value) != "" {
		oneTapReady = muse.OneTapReady(account.Value, exp, now)
		oneTapDue = muse.NeedsOneTapRenewal(account.Value, exp, anchor, now)
	} else {
		oneTapReady = boolValueWithDefault(account.Meta[museOneTapReadyMetaKey], false)
		if otExp := exp[muse.OneTapCookie]; otExp > 0 && otExp <= now.Unix() {
			oneTapReady = false
		}
		if oneTapReady {
			nowUnix := now.Unix()
			sessExp := exp[muse.SessionCookie]
			devExp := exp[muse.DeviceCookie]
			otExp := exp[muse.OneTapCookie]
			oneTapDue = (sessExp > 0 && sessExp-nowUnix < int64(muse.SessionRenewThreshold.Seconds())) ||
				(sessExp == 0 && !anchor.IsZero() && now.Sub(anchor) >= muse.SessionRenewThreshold) ||
				(devExp > 0 && devExp-nowUnix < int64(muse.DeviceRenewThreshold.Seconds())) ||
				(otExp > 0 && otExp-nowUnix < int64(muse.OneTapRenewThreshold.Seconds()))
		}
	}

	state = "unknown"
	if !expAt.IsZero() {
		expiresAt = expAt.Format(time.RFC3339)
		switch {
		case !expAt.After(now):
			state = "expired"
		case !expAt.After(now.Add(6 * time.Hour)):
			state = "expiring"
		default:
			state = "valid"
		}
	}

	renewNote := strings.TrimSpace(stringValue(account.Meta[museRenewNoteMetaKey]))
	renewErr := strings.TrimSpace(stringValue(account.Meta[museRenewErrorMetaKey]))
	var parts []string
	if oneTapReady {
		parts = append(parts, "免密自动续期已就绪")
	} else if hasMeta || strings.TrimSpace(account.Value) != "" {
		parts = append(parts, "缺少 __Host-hatch_one_tap（仅 48h 保活）")
	} else {
		parts = append(parts, "待首次保活检测")
	}
	if renewNote != "" {
		parts = append(parts, renewNote)
	}
	if renewErr != "" {
		parts = append(parts, "最近错误："+renewErr)
	}
	detail = strings.Join(parts, " · ")

	info = map[string]any{
		"one_tap_ready":     oneTapReady,
		"one_tap_due":       oneTapDue,
		"vml_expires_at":    formatUnixRFC3339(exp[muse.VMLCookie]),
		"sess_expires_at":   formatUnixRFC3339(exp[muse.SessionCookie]),
		"onetap_expires_at": formatUnixRFC3339(exp[muse.OneTapCookie]),
		"last_keepalive_at": formatUnixRFC3339(jsonMapInt64(account.Meta, museLastKeepaliveAtMetaKey)),
		"last_one_tap_at":   formatUnixRFC3339(jsonMapInt64(account.Meta, museLastOneTapAtMetaKey)),
		"renew_note":        renewNote,
		"renew_error":       renewErr,
		"vm_state":          strings.TrimSpace(stringValue(account.Meta[museVMStateMetaKey])),
	}
	return expiresAt, state, detail, info
}

func isMuseCookieDomain(domain string) bool {
	host := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(domain)), ".")
	return host == "muse.ai" || strings.HasSuffix(host, ".muse.ai")
}

// museCookieArrayParts extracts cookies from a browser-exported cookies[] array.
// When entries carry domain metadata and at least one belongs to muse.ai, third-party
// ad/tracker cookies (Twitter/LinkedIn/Facebook) are filtered out so foreign datr /
// __cf_bm entries never clobber muse.ai cookies.
func museCookieArrayParts(items []any) (string, map[string]int64) {
	hasMuseDomain := false
	for _, entry := range items {
		if m, ok := entry.(map[string]any); ok && isMuseCookieDomain(stringValue(m["domain"])) {
			hasMuseDomain = true
			break
		}
	}
	parts := make([]string, 0, len(items))
	exps := make(map[string]int64)
	for _, entry := range items {
		m, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		if hasMuseDomain && !isMuseCookieDomain(stringValue(m["domain"])) {
			continue
		}
		name := strings.TrimSpace(stringValue(m["name"]))
		val := strings.TrimSpace(stringValue(m["value"]))
		if name == "" || val == "" {
			continue
		}
		parts = append(parts, name+"="+val)
		for _, field := range []string{"expirationDate", "expires", "expiry"} {
			if ts := int64(floatValue(m[field])); ts > 0 {
				exps[name] = ts
				break
			}
		}
	}
	return muse.CleanCookieHeader(strings.Join(parts, "; ")), exps
}

func museCredentialSecret(raw any, values map[string]any, fallback string) string {
	if values != nil {
		if arr, ok := values["cookies"].([]any); ok {
			if filtered, _ := museCookieArrayParts(arr); muse.IsMuseCookie(filtered) {
				return filtered
			}
		}
	}
	if arr, ok := raw.([]any); ok {
		if filtered, _ := museCookieArrayParts(arr); muse.IsMuseCookie(filtered) {
			return filtered
		}
	}
	return fallback
}

// museCookiesExpFromCredential extracts optional cookie expiry timestamps from
// JSON exports (muse2api's cookies_exp/expires maps or browser cookies[] arrays).
func museCookiesExpFromCredential(raw any, values map[string]any) map[string]int64 {
	out := make(map[string]int64)
	parseExpMap := func(m map[string]any) {
		for k, v := range m {
			if ts := int64(floatValue(v)); k != "" && ts > 0 {
				out[strings.TrimSpace(k)] = ts
			}
		}
	}
	if values != nil {
		if expMap, ok := values["cookies_exp"].(map[string]any); ok {
			parseExpMap(expMap)
		} else if expMap, ok := values["expires"].(map[string]any); ok {
			parseExpMap(expMap)
		}
		if arr, ok := values["cookies"].([]any); ok {
			_, exps := museCookieArrayParts(arr)
			for k, v := range exps {
				out[k] = v
			}
		}
	}
	if len(out) == 0 {
		if arr, ok := raw.([]any); ok {
			_, exps := museCookieArrayParts(arr)
			for k, v := range exps {
				out[k] = v
			}
		} else if text, ok := raw.(string); ok && strings.HasPrefix(strings.TrimSpace(text), "[") {
			var parsed []any
			if json.Unmarshal([]byte(text), &parsed) == nil {
				_, exps := museCookieArrayParts(parsed)
				for k, v := range exps {
					out[k] = v
				}
			}
		}
	}
	return out
}
