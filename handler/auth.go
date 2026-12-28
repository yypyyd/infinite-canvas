package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/yypyyd/infinite-canvas/config"
	"github.com/yypyyd/infinite-canvas/model"
	"github.com/yypyyd/infinite-canvas/service"
)

type loginRequest struct {
	Username       string `json:"username"`
	Password       string `json:"password"`
	TurnstileToken string `json:"turnstileToken"`
}

type registerRequest struct {
	Username     string `json:"username"`
	Email        string `json:"email"`
	Code         string `json:"code"`
	Password     string `json:"password"`
	ReferralCode string `json:"referralCode"`
}

type sendEmailCodeRequest struct {
	Email string `json:"email"`
}

type sendPasswordResetEmailCodeRequest struct {
	Email          string `json:"email"`
	TurnstileToken string `json:"turnstileToken"`
}

type resetPasswordRequest struct {
	Email       string `json:"email"`
	Code        string `json:"code"`
	NewPassword string `json:"newPassword"`
}

type saveUserRequest struct {
	ID                 string           `json:"id"`
	Username           string           `json:"username"`
	Password           string           `json:"password"`
	Email              string           `json:"email"`
	DisplayName        string           `json:"displayName"`
	Role               model.UserRole   `json:"role"`
	Group              string           `json:"group"`
	Status             model.UserStatus `json:"status"`
	WebBillingRatio    *float64         `json:"webBillingRatio"`
	APIKeyBillingRatio *float64         `json:"apiKeyBillingRatio"`
	APIKeyEnabled      *bool            `json:"apiKeyEnabled"`
	WebConcurrency     *int             `json:"webConcurrency"`
	APIKeyConcurrency  *int             `json:"apiKeyConcurrency"`
}

type adjustUserCreditsRequest struct {
	Credits int `json:"credits"`
}

type updateProfileRequest struct {
	DisplayName string `json:"displayName"`
	AvatarURL   string `json:"avatarUrl"`
}

type changePasswordRequest struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
}

func Register(w http.ResponseWriter, r *http.Request) {
	var request registerRequest
	_ = json.NewDecoder(r.Body).Decode(&request)
	session, err := service.Register(request.Username, request.Email, request.Code, request.Password, request.ReferralCode)
	if err != nil {
		FailError(w, err)
		return
	}
	setUserSessionCookie(w, r, session.Token)
	OK(w, session)
}

func SendRegistrationEmailCode(w http.ResponseWriter, r *http.Request) {
	var request sendEmailCodeRequest
	_ = json.NewDecoder(r.Body).Decode(&request)
	if err := service.SendRegistrationEmailCode(request.Email, requestRemoteIP(r)); err != nil {
		FailError(w, err)
		return
	}
	OK(w, true)
}

func SendPasswordResetEmailCode(w http.ResponseWriter, r *http.Request) {
	var request sendPasswordResetEmailCodeRequest
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&request) != nil {
		FailStatus(w, http.StatusBadRequest, "请求参数无效")
		return
	}
	if err := service.SendPasswordResetEmailCode(r.Context(), request.Email, request.TurnstileToken, requestRemoteIP(r), r.Header.Get("X-Request-ID")); err != nil {
		FailError(w, err)
		return
	}
	OK(w, true)
}

func ResetPassword(w http.ResponseWriter, r *http.Request) {
	var request resetPasswordRequest
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&request) != nil {
		FailStatus(w, http.StatusBadRequest, "请求参数无效")
		return
	}
	if err := service.ResetPassword(service.ResetPasswordInput{
		Email:       request.Email,
		Code:        request.Code,
		NewPassword: request.NewPassword,
		IP:          requestRemoteIP(r),
		RequestID:   r.Header.Get("X-Request-ID"),
	}); err != nil {
		FailError(w, err)
		return
	}
	clearSessionCookies(w, r)
	OK(w, true)
}

func requestRemoteIP(r *http.Request) string { return service.RequestClientIP(r) }

func LoginChallenge(w http.ResponseWriter, _ *http.Request) {
	OK(w, map[string]string{"siteKey": service.LoginChallengeSiteKey()})
}

func Login(w http.ResponseWriter, r *http.Request) {
	var request loginRequest
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&request) != nil {
		FailStatus(w, http.StatusBadRequest, "登录参数无效")
		return
	}
	session, err := service.Login(r.Context(), service.LoginInput{Username: request.Username, Password: request.Password, Challenge: request.TurnstileToken, IP: service.RequestClientIP(r), RequestID: r.Header.Get("X-Request-ID")})
	if err != nil {
		FailError(w, err)
		return
	}
	if session.User.Role == model.UserRoleAdmin {
		setAdminSessionCookie(w, r, session.Token)
	} else {
		setUserSessionCookie(w, r, session.Token)
	}
	OK(w, session)
}

func RenewAdminSession(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie("infinite_canvas_admin_session")
	if err != nil {
		FailStatus(w, http.StatusUnauthorized, "请先登录后台")
		return
	}
	token, err := service.RenewAdminSession(cookie.Value)
	if err != nil {
		FailError(w, err)
		return
	}
	setAdminSessionCookie(w, r, token)
	OK(w, true)
}

func setAdminSessionCookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{Name: "infinite_canvas_admin_session", Value: token, Path: "/api", MaxAge: service.AdminSessionMaxAge(), HttpOnly: true, Secure: requestIsSecure(r), SameSite: http.SameSiteStrictMode})
}

func Logout(w http.ResponseWriter, r *http.Request) {
	if err := service.Logout(r); err != nil {
		FailError(w, err)
		return
	}
	clearSessionCookies(w, r)
	OK(w, true)
}

func clearSessionCookies(w http.ResponseWriter, r *http.Request) {
	for name, path := range map[string]string{"infinite_canvas_session": "/", "infinite_canvas_admin_session": "/api"} {
		http.SetCookie(w, &http.Cookie{Name: name, Value: "", Path: path, MaxAge: -1, HttpOnly: true, Secure: requestIsSecure(r), SameSite: http.SameSiteLaxMode})
	}
}

func setUserSessionCookie(w http.ResponseWriter, r *http.Request, token string) {
	maxAge := config.Cfg.JWTExpireHours * 3600
	if maxAge <= 0 {
		maxAge = 7 * 24 * 3600
	}
	http.SetCookie(w, &http.Cookie{Name: "infinite_canvas_session", Value: token, Path: "/", MaxAge: maxAge, HttpOnly: true, Secure: requestIsSecure(r), SameSite: http.SameSiteLaxMode})
}

func requestIsSecure(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https")
}

func CurrentUser(w http.ResponseWriter, r *http.Request) {
	if user, ok := service.UserFromContext(r.Context()); ok {
		OK(w, user)
		return
	}
	OK(w, service.GuestUser())
}

func UpdateProfile(w http.ResponseWriter, r *http.Request) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		Fail(w, "请先登录")
		return
	}
	var request updateProfileRequest
	_ = json.NewDecoder(r.Body).Decode(&request)
	updated, err := service.UpdateProfile(user.ID, request.DisplayName, request.AvatarURL)
	if err != nil {
		FailError(w, err)
		return
	}
	updated.OrganizationID = user.OrganizationID
	updated, err = service.ApplyEffectiveCredits(updated)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, updated)
}

func ChangePassword(w http.ResponseWriter, r *http.Request) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		Fail(w, "请先登录")
		return
	}
	var request changePasswordRequest
	_ = json.NewDecoder(r.Body).Decode(&request)
	if err := service.ChangePassword(user.ID, request.CurrentPassword, request.NewPassword); err != nil {
		FailError(w, err)
		return
	}
	clearSessionCookies(w, r)
	OK(w, true)
}

func UserCreditLogs(w http.ResponseWriter, r *http.Request) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		Fail(w, "请先登录")
		return
	}
	logs, err := service.ListUserCreditLogs(user.ID, parseQuery(r))
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, logs)
}

func AdminUsers(w http.ResponseWriter, r *http.Request) {
	users, err := service.ListUsers(parseQuery(r))
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, users)
}

func AdminSaveUser(w http.ResponseWriter, r *http.Request) {
	var request saveUserRequest
	_ = json.NewDecoder(r.Body).Decode(&request)
	user, err := service.SaveUser(model.User{
		ID:                 request.ID,
		Username:           request.Username,
		Email:              request.Email,
		DisplayName:        request.DisplayName,
		Role:               request.Role,
		Group:              request.Group,
		Status:             request.Status,
		WebBillingRatio:    request.WebBillingRatio,
		APIKeyBillingRatio: request.APIKeyBillingRatio,
		APIKeyEnabled:      request.APIKeyEnabled,
		WebConcurrency:     request.WebConcurrency,
		APIKeyConcurrency:  request.APIKeyConcurrency,
	}, request.Password)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, user)
}

func AdminAdjustUserCredits(w http.ResponseWriter, r *http.Request, id string) {
	var request adjustUserCreditsRequest
	_ = json.NewDecoder(r.Body).Decode(&request)
	user, err := service.AdjustUserCredits(id, request.Credits)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, user)
}

func AdminCreditLogs(w http.ResponseWriter, r *http.Request) {
	logs, err := service.ListCreditLogs(parseQuery(r))
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, logs)
}

func AdminSaveCreditLog(w http.ResponseWriter, r *http.Request) {
	var log model.CreditLog
	_ = json.NewDecoder(r.Body).Decode(&log)
	result, err := service.SaveCreditLog(log)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, result)
}

func AdminDeleteCreditLog(w http.ResponseWriter, r *http.Request, id string) {
	if err := service.DeleteCreditLog(id); err != nil {
		FailError(w, err)
		return
	}
	OK(w, true)
}

func AdminDeleteUser(w http.ResponseWriter, r *http.Request, id string) {
	if err := service.DeleteUser(id); err != nil {
		FailError(w, err)
		return
	}
	OK(w, true)
}
