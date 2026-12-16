package router

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/yypyyd/infinite-canvas/config"
	"github.com/yypyyd/infinite-canvas/model"
	"github.com/yypyyd/infinite-canvas/repository"
	"github.com/yypyyd/infinite-canvas/service"
)

func TestAdminSessionRenewal(t *testing.T) {
	previous := config.Cfg
	t.Cleanup(func() { config.Cfg = previous })
	config.Cfg = config.Config{DatabaseDSN: ":memory:", JWTExpireHours: 168, JWTSecret: strings.Repeat("s", 32)}
	db, err := repository.DB()
	if err != nil {
		t.Fatal(err)
	}
	user := model.User{ID: "admin", Username: "admin", Role: model.UserRoleAdmin, Status: model.UserStatusActive, TokenVersion: 1}
	if err := db.Save(&user).Error; err != nil {
		t.Fatal(err)
	}
	router := New()
	const name = "infinite_canvas_admin_session"
	renew := func(cookieName, token string, status int) *http.Cookie {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "https://example.test/api/auth/renew-admin", nil)
		req.AddCookie(&http.Cookie{Name: cookieName, Value: token})
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		cookies := w.Result().Cookies()
		if w.Code != status || w.Header().Get("Cache-Control") != "no-store" || strings.Contains(w.Body.String(), "token") {
			t.Fatalf("unexpected renewal response, status=%d", w.Code)
		}
		if status != 200 {
			if len(cookies) != 0 {
				t.Fatal("invalid session received a cookie")
			}
			return nil
		}
		if len(cookies) != 1 {
			t.Fatal("expected one admin cookie")
		}
		return cookies[0]
	}
	sign := func(admin bool, until time.Time) string {
		claims := service.TokenClaims{UserID: user.ID, Role: user.Role, Admin: admin, TokenVersion: 1,
			RegisteredClaims: jwt.RegisteredClaims{IssuedAt: jwt.NewNumericDate(until.Add(-12 * time.Hour)), ExpiresAt: jwt.NewNumericDate(until)}}
		signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(config.Cfg.JWTSecret))
		if err != nil {
			t.Fatal(err)
		}
		return signed
	}
	until := time.Now().Add(time.Hour)
	old := sign(true, until)
	renew("infinite_canvas_session", old, 401)
	renew(name, sign(false, until), 401)
	renew(name, sign(true, time.Now().Add(-time.Minute)), 401)
	cookie := renew(name, old, 200)
	if cookie.Name != name || !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteStrictMode || cookie.Path != "/api" || cookie.MaxAge != 604800 {
		t.Fatal("unexpected cookie scope or lifetime")
	}
	claims, err := service.ParseToken(cookie.Value)
	if err != nil || !claims.Admin || claims.UserID != user.ID || claims.TokenVersion != 1 || !claims.ExpiresAt.After(until) || claims.ExpiresAt.Sub(claims.IssuedAt.Time) != 7*24*time.Hour {
		t.Fatal("unexpected renewed claims")
	}
	synctest.Test(t, func(t *testing.T) {
		const day = 24 * time.Hour
		initial := renew(name, sign(true, time.Now().Add(time.Hour)), 200)
		time.Sleep(6 * day)
		extended := renew(name, initial.Value, 200)
		time.Sleep(day)
		renew(name, initial.Value, 401)
		renew(name, extended.Value, 200)
		time.Sleep(6 * day)
		renew(name, extended.Value, 401)
	})
	for _, patch := range []map[string]any{{"role": model.UserRoleUser}, {"role": model.UserRoleAdmin, "status": model.UserStatusBan}} {
		if err := db.Model(&user).Updates(patch).Error; err != nil {
			t.Fatal(err)
		}
		renew(name, cookie.Value, 401)
	}
	if err := db.Model(&user).Update("status", model.UserStatusActive).Error; err != nil {
		t.Fatal(err)
	}
	if err := repository.RevokeUserSessions(user.ID); err != nil {
		t.Fatal(err)
	}
	renew(name, old, 401)
	renew(name, cookie.Value, 401)
}
