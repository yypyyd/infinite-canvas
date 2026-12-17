package muse

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAccountExpiryAndOneTapThresholds(t *testing.T) {
	now := time.Unix(1_900_000_000, 0).UTC()

	// AccountExpiry reflects the true cliff when hatch_sess expires sooner than hatch_vml.
	cliffExp := map[string]int64{
		VMLCookie:     now.Add(48 * time.Hour).Unix(),
		SessionCookie: now.Add(4 * time.Hour).Unix(),
	}
	if got := AccountExpiry(cliffExp, time.Time{}); got.Unix() != now.Add(4*time.Hour).Unix() {
		t.Fatalf("expected 4h cliff, got %v", got)
	}

	cookie := SessionCookie + "=s1; " + OneTapCookie + "=ot1; " + DeviceCookie + "=dev1"
	freshExp := map[string]int64{
		VMLCookie:     now.Add(48 * time.Hour).Unix(),
		SessionCookie: now.Add(28 * 24 * time.Hour).Unix(),
		DeviceCookie:  now.Add(28 * 24 * time.Hour).Unix(),
		OneTapCookie:  now.Add(80 * 24 * time.Hour).Unix(),
	}
	if NeedsOneTapRenewal(cookie, freshExp, now, now) {
		t.Fatal("fresh cookies should not need one-tap renewal")
	}

	// < 15d hatch_sess -> due
	sessAging := cloneExpMap(freshExp)
	sessAging[SessionCookie] = now.Add(14 * 24 * time.Hour).Unix()
	if !NeedsOneTapRenewal(cookie, sessAging, now, now) {
		t.Fatal("hatch_sess < 15d should trigger one-tap renewal")
	}

	// < 15d device -> due
	devAging := cloneExpMap(freshExp)
	devAging[DeviceCookie] = now.Add(8 * time.Hour).Unix()
	if !NeedsOneTapRenewal(cookie, devAging, now, now) {
		t.Fatal("device < 15d should trigger one-tap renewal")
	}

	// < 30d one-tap -> due
	otAging := cloneExpMap(freshExp)
	otAging[OneTapCookie] = now.Add(7 * time.Hour).Unix()
	if !NeedsOneTapRenewal(cookie, otAging, now, now) {
		t.Fatal("one-tap < 30d should trigger one-tap renewal")
	}

	// expired one-tap -> cannot redeem
	otExpired := cloneExpMap(freshExp)
	otExpired[OneTapCookie] = now.Add(-10 * time.Second).Unix()
	if NeedsOneTapRenewal(cookie, otExpired, now, now) {
		t.Fatal("expired one-tap token must not trigger renewal")
	}

	// raw Cookie import without hatch_sess expiry -> due after 15d from anchor
	if NeedsOneTapRenewal(cookie, nil, now.Add(-10*24*time.Hour), now) {
		t.Fatal("unknown hatch_sess expiry should wait until 15d from anchor")
	}
	if !NeedsOneTapRenewal(cookie, nil, now.Add(-16*24*time.Hour), now) {
		t.Fatal("unknown hatch_sess expiry should trigger after 15d from anchor")
	}
}

func TestRenewSessionProactiveAndReactiveOneTap(t *testing.T) {
	now := time.Unix(1_900_000_000, 0).UTC()
	var calls []string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		cookieHdr := r.Header.Get("Cookie")
		switch r.URL.Path {
		case "/api/auth/native/restart":
			if strings.Contains(cookieHdr, SessionCookie+"=") {
				t.Errorf("/restart must strip %s, got %q", SessionCookie, cookieHdr)
			}
			if !strings.Contains(cookieHdr, OneTapCookie+"=ot-old") {
				t.Errorf("/restart missing %s, got %q", OneTapCookie, cookieHdr)
			}
			w.Header().Add("Set-Cookie", "hatch_native_auth_csrf=; Max-Age=0; Path=/; Domain=.muse.ai; HttpOnly; Secure")
			w.Header().Add("Set-Cookie", "hatch_native_auth_csrf=csrf-cookie; Max-Age=600; Path=/; SameSite=Strict; HttpOnly; Secure")
			w.Header().Add("Set-Cookie", DeviceCookie+"=dev-new; Max-Age=2592000; Path=/; SameSite=Strict; HttpOnly; Secure")
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"csrf_token": "csrf-123",
				"flow_state": "started",
				"saved_accounts": []map[string]any{
					{"saved_account_id": "pfbid-abc", "display_label": "u***@gmail.com", "one_tap_available": true},
				},
			})
		case "/api/auth/native/one-tap-login":
			if r.Header.Get("X-Hatch-CSRF-Token") != "csrf-123" {
				t.Errorf("expected CSRF token csrf-123, got %q", r.Header.Get("X-Hatch-CSRF-Token"))
			}
			if !strings.Contains(cookieHdr, "hatch_native_auth_csrf=csrf-cookie") {
				t.Errorf("/one-tap-login missing csrf cookie, got %q", cookieHdr)
			}
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["saved_account_id"] != "pfbid-abc" {
				t.Errorf("unexpected saved_account_id %v", body["saved_account_id"])
			}
			w.Header().Add("Set-Cookie", SessionCookie+"=; Max-Age=0; Path=/; Domain=.muse.ai; HttpOnly; Secure")
			w.Header().Add("Set-Cookie", SessionCookie+"=sess-renewed-30d; Max-Age=2592000; Path=/; HttpOnly; Secure")
			w.Header().Add("Set-Cookie", OneTapCookie+"=ot-renewed-90d; Max-Age=7776000; Path=/; SameSite=Strict; HttpOnly; Secure")
			w.Header().Add("Set-Cookie", "hatch_native_auth_csrf=; Max-Age=0; Path=/; HttpOnly; Secure")
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"redirect_to": "/"})
		case "/api/session":
			if strings.Contains(cookieHdr, SessionCookie+"=sess-expired") {
				w.WriteHeader(http.StatusUnauthorized)
				_ = json.NewEncoder(w).Encode(map[string]any{"error": "unauthorized"})
				return
			}
			if !strings.Contains(cookieHdr, SessionCookie+"=sess-renewed-30d") {
				t.Errorf("/api/session expected renewed hatch_sess, got %q", cookieHdr)
			}
			if strings.Contains(cookieHdr, "hatch_native_auth_csrf") {
				t.Errorf("/api/session must not carry ephemeral csrf cookie, got %q", cookieHdr)
			}
			w.Header().Add("Set-Cookie", VMLCookie+"=vml-fresh-48h; Max-Age=172800; Path=/; HttpOnly; Secure")
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "assigned", "vm_id": "vm-1", "vm_state": "RUNNING"})
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	client := NewClient("")
	client.baseURL = srv.URL
	client.nowFn = func() time.Time { return now }

	// 1. Reactive 401 self-healing when hatch_sess expired unexpectedly
	res, err := client.RenewSession(context.Background(),
		SessionCookie+"=sess-expired; "+OneTapCookie+"=ot-old; datr=d1",
		RenewOptions{
			AccountID: "MU_TEST_1",
			CookiesExp: map[string]int64{
				SessionCookie: now.Add(25 * 24 * time.Hour).Unix(),
				OneTapCookie:  now.Add(60 * 24 * time.Hour).Unix(),
			},
			AllowOneTap: true,
		},
	)
	if err != nil {
		t.Fatalf("reactive renewal failed: %v", err)
	}
	if !res.OK || !res.OneTapRenewed || !res.CookiesChanged {
		t.Fatalf("unexpected result flags: %+v", res)
	}
	parsed := ParseCookies(res.Cookie)
	if parsed[SessionCookie] != "sess-renewed-30d" || parsed[OneTapCookie] != "ot-renewed-90d" ||
		parsed[DeviceCookie] != "dev-new" || parsed[VMLCookie] != "vml-fresh-48h" || parsed["datr"] != "d1" {
		t.Fatalf("unexpected renewed cookies: %+v", parsed)
	}
	if _, hasCSRF := parsed["hatch_native_auth_csrf"]; hasCSRF {
		t.Fatal("ephemeral csrf cookie leaked into persisted cookie")
	}
	if res.CookiesExp[SessionCookie] < now.Add(29*24*time.Hour).Unix() ||
		res.CookiesExp[OneTapCookie] < now.Add(89*24*time.Hour).Unix() {
		t.Fatalf("unexpected renewed expiries: %+v", res.CookiesExp)
	}

	// 2. Proactive renewal before /api/session when hatch_sess < 15d
	calls = nil
	res2, err := client.RenewSession(context.Background(),
		SessionCookie+"=sess-aging; "+OneTapCookie+"=ot-old",
		RenewOptions{
			AccountID: "MU_TEST_2",
			CookiesExp: map[string]int64{
				SessionCookie: now.Add(10 * 24 * time.Hour).Unix(),
				OneTapCookie:  now.Add(60 * 24 * time.Hour).Unix(),
			},
			AllowOneTap: true,
		},
	)
	if err != nil {
		t.Fatalf("proactive renewal failed: %v", err)
	}
	if !res2.OneTapRenewed {
		t.Fatalf("expected OneTapRenewed=true, got %+v", res2)
	}
	if len(calls) == 0 || calls[0] != "POST /api/auth/native/restart" {
		t.Fatalf("proactive renewal should start with /restart, got %v", calls)
	}
}

func TestRenewSessionPreservesRotatedCookiesWhenUnavailable(t *testing.T) {
	now := time.Unix(1_900_000_000, 0).UTC()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Set-Cookie", SessionCookie+"=sess-rotated; Max-Age=2592000; Path=/; HttpOnly; Secure")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "unavailable"})
	}))
	defer srv.Close()

	client := NewClient("")
	client.baseURL = srv.URL
	client.nowFn = func() time.Time { return now }

	res, err := client.RenewSession(context.Background(), SessionCookie+"=sess-old; datr=d1", RenewOptions{AllowOneTap: true})
	var unavail *SessionUnavailableError
	if !errors.As(err, &unavail) {
		t.Fatalf("expected SessionUnavailableError, got %v", err)
	}
	if !errors.Is(err, ErrTemporaryUpstream) {
		t.Fatalf("SessionUnavailableError must wrap ErrTemporaryUpstream")
	}
	if res == nil || !res.CookiesChanged || ParseCookies(res.Cookie)[SessionCookie] != "sess-rotated" {
		t.Fatalf("rotated cookie was not preserved: %+v", res)
	}
}

func TestRenewSessionPrunesDeadOneTapAndKeepsLiveSession(t *testing.T) {
	now := time.Unix(1_900_000_000, 0).UTC()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/auth/native/restart":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"csrf_token": "csrf-1", "saved_accounts": []any{}})
		case "/api/auth/native/saved-accounts":
			_ = json.NewEncoder(w).Encode(map[string]any{"saved_accounts": []any{}})
		case "/api/session":
			w.Header().Add("Set-Cookie", VMLCookie+"=vml-ok; Max-Age=172800; Path=/; HttpOnly; Secure")
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "assigned", "vm_id": "vm-2", "vm_state": "RUNNING"})
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	client := NewClient("")
	client.baseURL = srv.URL
	client.nowFn = func() time.Time { return now }

	res, err := client.RenewSession(context.Background(),
		SessionCookie+"=sess-still-good; "+OneTapCookie+"=ot-revoked",
		RenewOptions{
			CookiesExp: map[string]int64{
				SessionCookie: now.Add(5 * 24 * time.Hour).Unix(),
			},
			AllowOneTap: true,
		},
	)
	if err != nil {
		t.Fatalf("expected fallback to live hatch_sess, got %v", err)
	}
	if !res.OK || !res.OneTapPruned || res.OneTapRenewed {
		t.Fatalf("expected OneTapPruned=true and OK=true, got %+v", res)
	}
	if HasOneTapCookie(res.Cookie) {
		t.Fatalf("dead one-tap cookie should be pruned: %s", res.Cookie)
	}
}
