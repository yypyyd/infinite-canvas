package service

import (
	"testing"
	"time"

	"github.com/yypyyd/infinite-canvas/gateway/internal/model"
	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/muse"
	"gorm.io/datatypes"
)

func TestMuseRenewalDueCadence(t *testing.T) {
	now := time.Unix(1_900_000_000, 0).UTC()
	fullCookie := muse.SessionCookie + "=s1; " + muse.OneTapCookie + "=ot1; " + muse.DeviceCookie + "=d1"

	// Never checked -> due immediately
	neverChecked := model.TokenAccount{
		ID: "MU1", Pool: "muse", Status: "active", Value: fullCookie,
		Meta: datatypes.JSONMap{},
	}
	if !museRenewalDue(neverChecked, now) {
		t.Fatal("account with no last keepalive must be due")
	}

	// Fresh 47h VML, 28d sess, 80d one-tap, checked 10m ago -> not due
	fresh := model.TokenAccount{
		ID: "MU2", Pool: "muse", Status: "active", Value: fullCookie,
		Meta: datatypes.JSONMap{
			museLastKeepaliveAtMetaKey: now.Add(-10 * time.Minute).Unix(),
			museCookiesExpMetaKey: map[string]any{
				muse.VMLCookie:     float64(now.Add(47 * time.Hour).Unix()),
				muse.SessionCookie: float64(now.Add(28 * 24 * time.Hour).Unix()),
				muse.DeviceCookie:  float64(now.Add(28 * 24 * time.Hour).Unix()),
				muse.OneTapCookie:  float64(now.Add(80 * 24 * time.Hour).Unix()),
			},
		},
	}
	if museRenewalDue(fresh, now) {
		t.Fatal("fresh recently checked account must not be due")
	}

	// One-Tap due (hatch_sess < 15d) -> due even if VML > 36h and checked 10m ago
	oneTapDue := model.TokenAccount{
		ID: "MU3", Pool: "muse", Status: "active", Value: fullCookie,
		Meta: datatypes.JSONMap{
			museLastKeepaliveAtMetaKey: now.Add(-10 * time.Minute).Unix(),
			museCookiesExpMetaKey: map[string]any{
				muse.VMLCookie:     float64(now.Add(47 * time.Hour).Unix()),
				muse.SessionCookie: float64(now.Add(10 * 24 * time.Hour).Unix()),
				muse.OneTapCookie:  float64(now.Add(80 * 24 * time.Hour).Unix()),
			},
		},
	}
	if !museRenewalDue(oneTapDue, now) {
		t.Fatal("account with one_tap_due must run even when VML is fresh")
	}

	// VML < 36h and checked 7h ago -> due
	vmlDue := model.TokenAccount{
		ID: "MU4", Pool: "muse", Status: "active", Value: muse.SessionCookie + "=s1",
		Meta: datatypes.JSONMap{
			museLastKeepaliveAtMetaKey: now.Add(-7 * time.Hour).Unix(),
			museCookiesExpMetaKey: map[string]any{
				muse.VMLCookie: float64(now.Add(24 * time.Hour).Unix()),
			},
		},
	}
	if !museRenewalDue(vmlDue, now) {
		t.Fatal("account with <36h VML and >6h since keepalive must be due")
	}

	// Backoff window active -> skip until next_retry_at passes
	backingOff := model.TokenAccount{
		ID: "MU5", Pool: "muse", Status: "active", Value: fullCookie,
		Meta: datatypes.JSONMap{
			museRenewNextRetryAtMetaKey: now.Add(10 * time.Minute).Unix(),
		},
	}
	if museRenewalDue(backingOff, now) {
		t.Fatal("account in retry backoff must wait")
	}

	// Disabled or dead -> never auto-swept
	disabled := model.TokenAccount{ID: "MU6", Pool: "muse", Status: "disabled", Value: fullCookie}
	if museRenewalDue(disabled, now) {
		t.Fatal("disabled account must not be auto-renewed")
	}
}

func TestMuseCookiesExpFromCredential(t *testing.T) {
	fromMap := museCookiesExpFromCredential(nil, map[string]any{
		"cookies_exp": map[string]any{
			muse.SessionCookie: float64(1900001000),
			muse.OneTapCookie:  float64(1900009000),
		},
	})
	if fromMap[muse.SessionCookie] != 1900001000 || fromMap[muse.OneTapCookie] != 1900009000 {
		t.Fatalf("unexpected cookies_exp map parse: %+v", fromMap)
	}

	fromArray := museCookiesExpFromCredential(nil, map[string]any{
		"cookies": []any{
			map[string]any{"domain": ".muse.ai", "name": "datr", "value": "muse-datr", "expirationDate": float64(1900001500)},
			map[string]any{"domain": ".facebook.com", "name": "datr", "value": "fb-datr", "expirationDate": float64(1999999999)},
			map[string]any{"domain": ".twitter.com", "name": "__cf_bm", "value": "tw-cf", "expirationDate": float64(1900003000)},
			map[string]any{"domain": ".muse.ai", "name": muse.SessionCookie, "value": "s", "expirationDate": float64(1900002000.9)},
			map[string]any{"domain": "muse.ai", "name": muse.OneTapCookie, "value": "ot", "expires": float64(1900008000)},
		},
	})
	if fromArray[muse.SessionCookie] != 1900002000 || fromArray[muse.OneTapCookie] != 1900008000 || fromArray["datr"] != 1900001500 {
		t.Fatalf("unexpected cookies[] expiry parse: %+v", fromArray)
	}
	if _, leaked := fromArray["__cf_bm"]; leaked {
		t.Fatalf("third-party cookie expiry should be filtered out: %+v", fromArray)
	}

	filtered := museCredentialSecret(nil, map[string]any{
		"cookie_header": "datr=fb-datr; __cf_bm=tw-cf; hatch_sess=s",
		"cookies": []any{
			map[string]any{"domain": ".muse.ai", "name": "datr", "value": "muse-datr"},
			map[string]any{"domain": ".facebook.com", "name": "datr", "value": "fb-datr"},
			map[string]any{"domain": ".twitter.com", "name": "__cf_bm", "value": "tw-cf"},
			map[string]any{"domain": ".muse.ai", "name": muse.SessionCookie, "value": "s"},
			map[string]any{"domain": "muse.ai", "name": muse.OneTapCookie, "value": "ot"},
		},
	}, "fallback")
	parsed := muse.ParseCookies(filtered)
	if parsed["datr"] != "muse-datr" || parsed[muse.SessionCookie] != "s" || parsed[muse.OneTapCookie] != "ot" || parsed["__cf_bm"] != "" {
		t.Fatalf("expected only muse.ai domain cookies, got %q", filtered)
	}
}
