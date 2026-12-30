package service

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/yypyyd/infinite-canvas/config"
	"github.com/yypyyd/infinite-canvas/model"
	"github.com/yypyyd/infinite-canvas/repository"
	"golang.org/x/crypto/bcrypt"
)

type TokenClaims struct {
	UserID       string         `json:"userId"`
	Username     string         `json:"username"`
	Role         model.UserRole `json:"role"`
	TokenVersion int64          `json:"tokenVersion"`
	Admin        bool           `json:"admin"`
	jwt.RegisteredClaims
}

func EnsureDefaultAdmin() error {
	hasAdmin, err := repository.HasAdmin()
	if err != nil || hasAdmin {
		return err
	}
	username, password := strings.TrimSpace(config.Cfg.AdminUsername), strings.TrimSpace(config.Cfg.AdminPassword)
	if username == "" || utf8.RuneCountInString(password) < 12 || password == "infinite-canvas" {
		return errors.New("ADMIN_USERNAME and an ADMIN_PASSWORD of at least 12 characters are required on first startup")
	}
	hash, err := hashPassword(password)
	if err != nil {
		return err
	}
	_, err = repository.SaveUser(model.User{
		ID:        newID("user"),
		Username:  username,
		Password:  hash,
		Role:      model.UserRoleAdmin,
		Group:     "default",
		AffCode:   newAffCode(),
		Status:    model.UserStatusActive,
		CreatedAt: now(),
		UpdatedAt: now(),
	})
	return err
}

func Register(username string, email string, code string, password string, referralCodes ...string) (model.AuthSession, error) {
	settings, err := repository.GetSettings()
	if err != nil {
		return model.AuthSession{}, err
	}
	normalizedSettings := normalizeSettings(settings)
	if normalizedSettings.Public.Auth.AllowRegister != nil && !*normalizedSettings.Public.Auth.AllowRegister {
		return model.AuthSession{}, safeMessageError{message: "当前未开放注册"}
	}
	username = strings.TrimSpace(username)
	if strings.ContainsAny(username, " \t\r\n") {
		return model.AuthSession{}, safeMessageError{message: "用户名不能包含空格"}
	}
	if username == "" || password == "" {
		return model.AuthSession{}, safeMessageError{message: "用户名和密码不能为空"}
	}
	email, err = normalizeEmailAddress(email)
	if err != nil {
		return model.AuthSession{}, safeMessageError{message: "请输入有效的电子邮箱"}
	}
	if err := validateRegistrationEmail(email, normalizedSettings.Public.Auth); err != nil {
		return model.AuthSession{}, err
	}
	code = strings.TrimSpace(code)
	if len(code) != 6 {
		return model.AuthSession{}, safeMessageError{message: "请输入 6 位邮箱验证码"}
	}
	verificationID := emailVerificationID(email)
	verification, ok, err := repository.GetEmailVerification(verificationID)
	if err != nil {
		return model.AuthSession{}, err
	}
	codeHash := emailCodeHash(email, code)
	if !ok || verification.UsedAt != "" || verification.Attempts >= emailMaxAttempts {
		return model.AuthSession{}, safeMessageError{message: "邮箱验证码无效或已过期"}
	}
	expiresAt, parseErr := time.Parse(time.RFC3339, verification.ExpiresAt)
	if parseErr != nil || !expiresAt.After(time.Now()) || !verifyEmailCodeHash(verification.CodeHash, codeHash) {
		_ = repository.IncrementEmailVerificationAttempts(verificationID, verification.CodeHash)
		return model.AuthSession{}, safeMessageError{message: "邮箱验证码无效或已过期"}
	}
	if _, ok, err := repository.GetUserByUsername(username); err != nil || ok {
		if err != nil {
			return model.AuthSession{}, err
		}
		return model.AuthSession{}, safeMessageError{message: "用户名已存在"}
	}
	if _, ok, err := repository.GetUserByEmail(email); err != nil || ok {
		if err != nil {
			return model.AuthSession{}, err
		}
		return model.AuthSession{}, safeMessageError{message: "该邮箱已注册"}
	}
	hash, err := hashPassword(password)
	if err != nil {
		return model.AuthSession{}, err
	}
	createdAt := now()
	emailKey := email
	referralCode := ""
	if len(referralCodes) > 0 {
		referralCode = strings.ToUpper(strings.TrimSpace(referralCodes[0]))
	}
	inviterID := ""
	if referralCode != "" {
		inviter, inviterOK, inviterErr := repository.GetUserByAffCode(referralCode)
		if inviterErr != nil {
			return model.AuthSession{}, inviterErr
		}
		if !inviterOK {
			return model.AuthSession{}, safeMessageError{message: "邀请码无效"}
		}
		inviterID = inviter.ID
	}
	user, err := createRegisteredUser(model.User{
		ID:        newID("user"),
		Username:  username,
		Password:  hash,
		Email:     email,
		EmailKey:  &emailKey,
		Role:      model.UserRoleUser,
		Group:     "default",
		AffCode:   newAffCode(),
		Status:    model.UserStatusActive,
		InviterID: inviterID,
		CreatedAt: createdAt,
		UpdatedAt: createdAt,
	}, normalizedSettings, verificationID, codeHash, inviterID)
	if err != nil {
		if errors.Is(err, repository.ErrEmailVerificationUnavailable) {
			return model.AuthSession{}, safeMessageError{message: "邮箱验证码无效或已过期"}
		}
		return model.AuthSession{}, err
	}
	return newSession(user)
}

func createRegisteredUser(user model.User, settings model.Settings, verificationID string, codeHash string, inviterIDs ...string) (model.User, error) {
	reward := 0
	if settings.Public.Auth.NewUserReward {
		reward = settings.Public.Auth.NewUserRewardCredits
	}
	user.Credits = reward
	organizationID := newID("org")
	memberID := newID("member")
	organizationName := strings.TrimSpace(user.DisplayName)
	if organizationName == "" {
		organizationName = user.Username
	}
	user.OrganizationID = organizationID
	organization := model.Organization{ID: organizationID, Name: organizationName + "的企业", Slug: organizationID, Status: "active", Version: 1, CreatedBy: user.ID, CreatedAt: user.CreatedAt, UpdatedAt: user.UpdatedAt}
	membership := model.OrganizationMember{ID: memberID, OrganizationID: organizationID, UserID: user.ID, Role: model.OrganizationRoleOwner, Version: 1, CreatedAt: user.CreatedAt, UpdatedAt: user.UpdatedAt}
	audit := newAuditLog(user.ID, organizationID, "organization.create", "organization", organizationID, organization.Name, user.CreatedAt)
	var newUserLog *model.CreditLog
	if reward > 0 {
		newUserLog = &model.CreditLog{
			ID:             newID("credit"),
			UserID:         user.ID,
			OrganizationID: organizationID,
			CreditSource:   model.CreditSourcePersonal,
			Type:           model.CreditLogTypeNewUser,
			Amount:         reward,
			Remark:         "新用户注册奖励",
			CreatedAt:      user.CreatedAt,
		}
	}
	var inviterRewardLog *model.CreditLog
	if len(inviterIDs) > 0 && inviterIDs[0] != "" {
		if inviterReward := referralRegisterRewardCredits(settings.Private.Referral); inviterReward > 0 {
			inviterRewardLog = &model.CreditLog{
				ID:        newID("credit"),
				UserID:    inviterIDs[0],
				Type:      model.CreditLogTypeReferralReward,
				Amount:    inviterReward,
				RelatedID: user.ID,
				Remark:    "邀请用户 " + user.Username + " 注册奖励",
				CreatedAt: user.CreatedAt,
			}
		}
	}
	return repository.CreateVerifiedUserWithCreditLog(user, organization, membership, audit, newUserLog, inviterRewardLog, verificationID, codeHash, now(), emailMaxAttempts, inviterIDs...)
}

type LoginInput struct {
	Username, Password, Challenge, IP, RequestID string
}

func Login(ctx context.Context, input LoginInput) (session model.AuthSession, err error) {
	identifier := strings.TrimSpace(input.Username)
	defer func() {
		recordLogin(identifier, input.IP, input.RequestID, session.User.Role == model.UserRoleAdmin, err)
	}()
	finishIP, err := beginLoginAttemptTracked(loginLimitKey("ip", input.IP))
	if err != nil {
		return session, err
	}
	success := false
	defer func() { finishIP(success, !success && !isServerAuthError(err)) }()
	if len(identifier) > 254 || len(input.Password) > 72 {
		return session, authError{401, "账号或密码错误", 0}
	}
	user, ok, err := repository.GetUserByUsername(identifier)
	if err == nil && !ok {
		if email, normalizeErr := normalizeEmailAddress(identifier); normalizeErr == nil {
			user, ok, err = repository.GetUserByEmail(email)
		}
	}
	if err != nil {
		return session, err
	}
	account := strings.ToLower(identifier)
	if ok {
		account = user.ID
	}
	finishAccount, err := beginLoginAttemptTracked(loginLimitKey("account", account))
	if err != nil {
		return session, err
	}
	defer func() { finishAccount(success, !success && !isServerAuthError(err)) }()
	challengeConfigured := LoginChallengeSiteKey() != ""
	if challengeConfigured {
		if err := verifyLoginChallenge(ctx, input.Challenge, input.IP); err != nil {
			return session, err
		}
	}
	// Match the real bcrypt cost even when the account is absent.
	hash := user.Password
	if !ok {
		hash = dummyPasswordHash
	}
	passwordErr := bcrypt.CompareHashAndPassword([]byte(hash), []byte(input.Password))
	if !ok || passwordErr != nil || user.Status == model.UserStatusBan {
		return session, authError{401, "账号或密码错误", 0}
	}
	if user.Role == model.UserRoleAdmin && !challengeConfigured {
		return session, authError{503, "后台登录验证尚未配置，请联系管理员", 0}
	}
	normalizeUserDefaults(&user)
	user.LastLoginAt = now()
	if err := repository.UpdateUserLogin(user.ID, user.LastLoginAt); err != nil {
		return session, err
	}
	session, err = newSession(user)
	success = err == nil
	return session, err
}

var dummyPasswordHash = func() string {
	hash, err := bcrypt.GenerateFromPassword([]byte(uuid.NewString()), bcrypt.DefaultCost)
	if err != nil {
		panic(err)
	}
	return string(hash)
}()

func ParseToken(tokenText string) (TokenClaims, error) {
	claims := TokenClaims{}
	token, err := jwt.ParseWithClaims(tokenText, &claims, func(token *jwt.Token) (any, error) {
		return []byte(config.Cfg.JWTSecret), nil
	}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired())
	if err != nil || !token.Valid {
		return TokenClaims{}, errors.New("登录状态无效")
	}
	return claims, nil
}

var errSessionLookupUnavailable = authError{status: http.StatusServiceUnavailable, message: "暂时无法读取登录状态，请稍后重试", retryAfter: 1}

func sessionUser(claims TokenClaims) (model.User, bool, error) {
	user, ok, err := repository.GetUserByID(claims.UserID)
	if err != nil {
		return model.User{}, false, errSessionLookupUnavailable
	}
	if !ok || user.Status == model.UserStatusBan || claims.TokenVersion != user.TokenVersion || claims.TokenVersion < 1 {
		return model.User{}, false, nil
	}
	return user, true, nil
}

func RenewAdminSession(tokenText string) (string, error) {
	claims, err := ParseToken(tokenText)
	if err != nil || !claims.Admin || claims.Role != model.UserRoleAdmin {
		return "", authError{http.StatusUnauthorized, "请先登录后台", 0}
	}
	user, ok, err := sessionUser(claims)
	if err != nil {
		return "", err
	}
	if !ok || user.Role != model.UserRoleAdmin || user.Status != model.UserStatusActive {
		return "", authError{http.StatusUnauthorized, "登录状态无效", 0}
	}
	return newToken(user)
}

func CurrentAuthUser(tokenText string) (model.AuthUser, bool, error) {
	claims, err := ParseToken(tokenText)
	if err != nil {
		return model.AuthUser{}, false, nil
	}
	user, ok, err := sessionUser(claims)
	if err != nil || !ok {
		return model.AuthUser{}, false, err
	}
	normalizeUserDefaults(&user)
	authUser := model.PublicUser(user)
	organization, _, ensureErr := EnsureSessionOrganization(authUser)
	if ensureErr != nil {
		return model.AuthUser{}, false, errSessionLookupUnavailable
	}
	authUser = applyOrganizationCredits(authUser, organization)
	return authUser, true, nil
}

func ApplyEffectiveCredits(user model.AuthUser) (model.AuthUser, error) {
	organization, ok, err := repository.GetOrganization(user.OrganizationID)
	if err != nil {
		return user, err
	}
	if !ok {
		return user, safeMessageError{message: "企业不存在或已停用"}
	}
	return applyOrganizationCredits(user, organization), nil
}

func applyOrganizationCredits(user model.AuthUser, organization model.Organization) model.AuthUser {
	user.OrganizationID = organization.ID
	user.EffectiveCredits = user.Credits
	user.CreditMode = model.OrganizationCreditModePersonal
	if organization.CreditMode == model.OrganizationCreditModeShared {
		user.EffectiveCredits = organization.Credits
		user.CreditMode = model.OrganizationCreditModeShared
	}
	return user
}

func ListUsers(q model.Query) (model.UserList, error) {
	users, total, err := repository.ListUsers(q)
	if err != nil {
		return model.UserList{}, err
	}
	for i := range users {
		users[i].Password = ""
		normalizeUserDefaults(&users[i])
	}
	return model.UserList{Items: users, Total: int(total)}, nil
}

func SaveUser(user model.User, password string) (model.User, error) {
	requestGroup := strings.TrimSpace(user.Group)
	user.Username = strings.TrimSpace(user.Username)
	if strings.ContainsAny(user.Username, " \t\r\n") {
		return user, safeMessageError{message: "用户名不能包含空格"}
	}
	if user.Username == "" {
		return user, safeMessageError{message: "用户名不能为空"}
	}
	if strings.TrimSpace(user.Email) != "" {
		email, err := normalizeEmailAddress(user.Email)
		if err != nil {
			return user, safeMessageError{message: "请输入有效的电子邮箱"}
		}
		user.Email = email
		user.EmailKey = &user.Email
		if saved, ok, err := repository.GetUserByEmail(email); err != nil {
			return user, err
		} else if ok && saved.ID != user.ID {
			return user, safeMessageError{message: "该邮箱已被使用"}
		}
	} else {
		user.Email = ""
		user.EmailKey = nil
	}
	if user.Role == "" || user.Role == model.UserRoleGuest {
		user.Role = model.UserRoleUser
	}
	if user.Status == "" {
		user.Status = model.UserStatusActive
	}
	if saved, ok, err := repository.GetUserByUsername(user.Username); err != nil {
		return user, err
	} else if ok && saved.ID != user.ID {
		return user, safeMessageError{message: "用户名已存在"}
	}
	isCreate := user.ID == ""
	if isCreate {
		user.ID = newID("user")
		user.AffCode = newAffCode()
		user.CreatedAt = now()
	} else if saved, ok, err := repository.GetUserByID(user.ID); err != nil {
		return user, err
	} else if ok {
		user.CreatedAt = saved.CreatedAt
		user.Password = saved.Password
		user.TokenVersion = saved.TokenVersion
		if strings.TrimSpace(user.Email) == "" {
			user.Email = saved.Email
			user.EmailKey = saved.EmailKey
		}
		user.AvatarURL = saved.AvatarURL
		user.BalanceCents = saved.BalanceCents
		user.Credits = saved.Credits
		user.ReservedCredits = saved.ReservedCredits
		user.Extra = saved.Extra
		if requestGroup == "" {
			user.Group = saved.Group
		}
		if user.AffCode == "" {
			user.AffCode = saved.AffCode
		}
		if user.AffCode == "" {
			user.AffCode = newAffCode()
		}
		user.AffCount = saved.AffCount
		user.InviterID = saved.InviterID
		if user.LinuxDoID == "" {
			user.LinuxDoID = saved.LinuxDoID
		}
		user.LastLoginAt = saved.LastLoginAt
	}
	if password != "" {
		hash, err := hashPassword(password)
		if err != nil {
			return user, err
		}
		user.Password = hash
	}
	if isCreate && user.Password == "" {
		return user, safeMessageError{message: "密码不能为空"}
	}
	if err := validateUserChannelOverrides(&user); err != nil {
		return user, err
	}
	user.UpdatedAt = now()
	user.Group = normalizeUserGroup(user.Group)
	user, err := repository.SaveUser(user)
	user.Password = ""
	return user, err
}

func validateUserChannelOverrides(user *model.User) error {
	if user.WebBillingRatio != nil {
		val, err := validateChannelBillingRatio(*user.WebBillingRatio, "网页端计费倍率")
		if err != nil {
			return err
		}
		user.WebBillingRatio = &val
	}
	if user.APIKeyBillingRatio != nil {
		val, err := validateChannelBillingRatio(*user.APIKeyBillingRatio, "API Key 计费倍率")
		if err != nil {
			return err
		}
		user.APIKeyBillingRatio = &val
	}
	if user.WebConcurrency != nil && (*user.WebConcurrency < 0 || *user.WebConcurrency > maxUserConcurrency) {
		return safeMessageError{message: "网页端并发上限必须在 0 到 1000 之间（0 表示不限制）"}
	}
	if user.APIKeyConcurrency != nil && (*user.APIKeyConcurrency < 0 || *user.APIKeyConcurrency > maxUserConcurrency) {
		return safeMessageError{message: "API Key 并发上限必须在 0 到 1000 之间（0 表示不限制）"}
	}
	return nil
}

func AdjustUserCredits(id string, credits int) (model.User, error) {
	if credits < 0 {
		return model.User{}, safeMessageError{message: "算力不能为负数"}
	}
	user, err := repository.AdjustUserCredits(id, credits, now(), model.CreditLog{
		ID:     newID("credit"),
		Type:   model.CreditLogTypeAdminAdjust,
		Remark: "后台手动调整",
	})
	if errors.Is(err, repository.ErrUserNotFound) {
		return model.User{}, safeMessageError{message: "用户不存在"}
	}
	if errors.Is(err, repository.ErrInsufficientUserCredits) {
		return model.User{}, safeMessageError{message: "调整后的算力不能低于已预占算力"}
	}
	user.Password = ""
	return user, err
}

func UpdateProfile(userID string, displayName string, avatarURL string) (model.AuthUser, error) {
	user, ok, err := repository.GetUserByID(userID)
	if err != nil || !ok {
		if err != nil {
			return model.AuthUser{}, err
		}
		return model.AuthUser{}, safeMessageError{message: "用户不存在"}
	}
	displayName = strings.TrimSpace(displayName)
	if utf8.RuneCountInString(displayName) > 32 {
		return model.AuthUser{}, safeMessageError{message: "昵称不能超过 32 个字符"}
	}
	avatarURL = strings.TrimSpace(avatarURL)
	if len(avatarURL) > 1000 {
		return model.AuthUser{}, safeMessageError{message: "头像地址过长"}
	}
	if avatarURL != "" {
		parsed, parseErr := url.ParseRequestURI(avatarURL)
		if parseErr != nil {
			return model.AuthUser{}, safeMessageError{message: "头像地址必须是有效的 HTTP 或 HTTPS 地址"}
		}
		scheme := strings.ToLower(parsed.Scheme)
		if (scheme != "http" && scheme != "https") || parsed.Host == "" {
			return model.AuthUser{}, safeMessageError{message: "头像地址必须是有效的 HTTP 或 HTTPS 地址"}
		}
	}
	user.DisplayName = displayName
	user.AvatarURL = avatarURL
	user.UpdatedAt = now()
	if err := repository.UpdateUserProfile(user.ID, user.DisplayName, user.AvatarURL, user.UpdatedAt); err != nil {
		return model.AuthUser{}, err
	}
	return model.PublicUser(user), nil
}

func ChangePassword(userID string, currentPassword string, newPassword string) error {
	if currentPassword == "" || newPassword == "" {
		return safeMessageError{message: "当前密码和新密码不能为空"}
	}
	user, ok, err := repository.GetUserByID(userID)
	if err != nil || !ok {
		if err != nil {
			return err
		}
		return safeMessageError{message: "用户不存在"}
	}
	if bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(currentPassword)) != nil {
		return safeMessageError{message: "当前密码错误"}
	}
	hash, err := hashPassword(newPassword)
	if err != nil {
		return err
	}
	updated, err := repository.UpdateUserPassword(user.ID, user.Password, hash, now())
	if err != nil {
		return err
	}
	if !updated {
		return safeMessageError{message: "账号状态已变化，请重新登录"}
	}
	return nil
}

type ResetPasswordInput struct {
	Email, Code, NewPassword, IP, RequestID string
}

func ResetPassword(input ResetPasswordInput) (err error) {
	defer func() {
		recordPasswordReset(input.Email, input.IP, input.RequestID, "confirm", err)
	}()
	email, err := normalizeEmailAddress(input.Email)
	if err != nil {
		return safeMessageError{message: "请输入有效的电子邮箱"}
	}
	code := strings.TrimSpace(input.Code)
	if len(code) != 6 {
		return safeMessageError{message: "请输入 6 位邮箱验证码"}
	}
	if err := validatePasswordStrength(input.NewPassword); err != nil {
		return err
	}

	finishIP, err := beginLoginAttemptTracked(loginLimitKey("reset_ip", input.IP))
	if err != nil {
		return err
	}
	success := false
	defer func() { finishIP(success, !success && !isServerAuthError(err)) }()

	finishAccount, err := beginLoginAttemptTracked(loginLimitKey("reset_account", email))
	if err != nil {
		return err
	}
	defer func() { finishAccount(success, !success && !isServerAuthError(err)) }()

	verificationID := passwordResetVerificationID(email)
	verification, ok, err := repository.GetEmailVerification(verificationID)
	if err != nil {
		return err
	}
	codeHash := passwordResetCodeHash(email, code)
	if !ok || verification.UsedAt != "" || verification.Attempts >= emailMaxAttempts {
		return authError{http.StatusBadRequest, "邮箱验证码无效或已过期", 0}
	}
	expiresAt, parseErr := time.Parse(time.RFC3339, verification.ExpiresAt)
	if parseErr != nil || !expiresAt.After(time.Now()) || !verifyEmailCodeHash(verification.CodeHash, codeHash) {
		_ = repository.IncrementEmailVerificationAttempts(verificationID, verification.CodeHash)
		return authError{http.StatusBadRequest, "邮箱验证码无效或已过期", 0}
	}

	user, userOK, err := repository.GetUserByEmail(email)
	if err != nil {
		return err
	}
	if !userOK || user.Status == model.UserStatusBan || user.Role == model.UserRoleAdmin {
		return authError{http.StatusBadRequest, "邮箱验证码无效或已过期", 0}
	}

	hash, err := hashPassword(input.NewPassword)
	if err != nil {
		return err
	}
	verificationNow := time.Now().UTC().Format(time.RFC3339)
	if err := repository.ResetUserPasswordWithEmailVerification(user.ID, hash, verificationID, codeHash, verificationNow, now(), emailMaxAttempts); err != nil {
		if errors.Is(err, repository.ErrEmailVerificationUnavailable) {
			return authError{http.StatusBadRequest, "邮箱验证码无效或已过期", 0}
		}
		return err
	}
	clearAccountLoginLimit(user.ID)
	success = true
	return nil
}

func ListCreditLogs(q model.Query) (model.CreditLogList, error) {
	logs, total, err := repository.ListCreditLogs(q)
	if err != nil {
		return model.CreditLogList{}, err
	}
	return model.CreditLogList{Items: logs, Total: int(total)}, nil
}

func ListUserCreditLogs(userID string, q model.Query) (model.CreditLogList, error) {
	logs, total, err := repository.ListUserCreditLogs(userID, q)
	if err != nil {
		return model.CreditLogList{}, err
	}
	return model.CreditLogList{Items: logs, Total: int(total)}, nil
}

func SaveCreditLog(log model.CreditLog) (model.CreditLog, error) {
	if log.ID == "" {
		log.ID = newID("credit")
		log.CreatedAt = now()
	}
	return repository.SaveCreditLog(log)
}

func DeleteCreditLog(id string) error {
	return repository.DeleteCreditLog(id)
}

func DeleteUser(id string) error {
	return repository.DeleteUser(id)
}

func GuestUser() model.AuthUser {
	return model.AuthUser{ID: "", Username: "guest", Role: model.UserRoleGuest, Group: "default"}
}

func newSession(user model.User) (model.AuthSession, error) {
	organization, _, err := EnsureSessionOrganization(model.PublicUser(user))
	if err != nil {
		return model.AuthSession{}, err
	}
	user.OrganizationID = organization.ID
	token, err := newToken(user)
	if err != nil {
		return model.AuthSession{}, err
	}
	return model.AuthSession{Token: token, User: applyOrganizationCredits(model.PublicUser(user), organization)}, nil
}

func newToken(user model.User) (string, error) {
	lifetime := time.Duration(config.Cfg.JWTExpireHours) * time.Hour
	if user.Role == model.UserRoleAdmin {
		lifetime = time.Duration(AdminSessionMaxAge()) * time.Second
	} else if lifetime <= 0 {
		lifetime = 7 * 24 * time.Hour
	}
	issued := time.Now()
	claims := TokenClaims{
		TokenVersion: user.TokenVersion,
		Admin:        user.Role == model.UserRoleAdmin,
		UserID:       user.ID,
		Username:     user.Username,
		Role:         user.Role,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(issued.Add(lifetime)),
			IssuedAt:  jwt.NewNumericDate(issued),
			Subject:   user.ID,
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(config.Cfg.JWTSecret))
}

func validatePasswordStrength(password string) error {
	if utf8.RuneCountInString(password) < 12 || len(password) > 72 {
		return safeMessageError{message: "密码至少 12 个字符，且不能超过 72 字节"}
	}
	normalized := strings.ToLower(strings.TrimSpace(password))
	for _, weak := range []string{"123456789012", "1234567890123456", "password1234", "password123456", "qwerty123456", "qwertyuiop123", "administrator", "infinite-canvas"} {
		if normalized == weak {
			return safeMessageError{message: "请勿使用常见弱密码"}
		}
	}
	if normalized == "" || strings.Trim(normalized, string([]rune(normalized)[0])) == "" {
		return safeMessageError{message: "请勿使用重复字符密码"}
	}
	return nil
}

func hashPassword(password string) (string, error) {
	if err := validatePasswordStrength(password); err != nil {
		return "", err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}

const timestampLayout = "2006-01-02T15:04:05.000000000Z"

func now() string { return time.Now().UTC().Format(timestampLayout) }

func newID(prefix string) string {
	return prefix + "-" + uuid.NewString()
}

func newAffCode() string {
	return strings.ToUpper(strings.ReplaceAll(uuid.NewString()[:8], "-", ""))
}

func normalizeUserDefaults(user *model.User) {
	if user.Status == "" {
		user.Status = model.UserStatusActive
	}
	user.Group = normalizeUserGroup(user.Group)
	if user.AffCode == "" {
		user.AffCode = newAffCode()
	}
}

func normalizeUserGroup(group string) string {
	group = strings.ToLower(strings.TrimSpace(group))
	if group == "" {
		return "default"
	}
	return group
}
