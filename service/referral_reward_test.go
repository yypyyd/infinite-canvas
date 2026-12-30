package service

import (
	"testing"
	"time"

	"github.com/yypyyd/infinite-canvas/config"
	"github.com/yypyyd/infinite-canvas/model"
	"github.com/yypyyd/infinite-canvas/repository"
)

func TestReferralRegisterRewardCreditsDefaultAndZeroOverride(t *testing.T) {
	// Nil (existing settings rows before this field existed) defaults to 20.
	normalized := normalizeReferralSetting(model.ReferralSetting{Enabled: true, CommissionRate: 10})
	if normalized.RegisterRewardCredits == nil || *normalized.RegisterRewardCredits != 20 {
		t.Fatalf("expected default RegisterRewardCredits=20, got %v", normalized.RegisterRewardCredits)
	}
	// Explicit 0 disables registration credits without falling back to 20.
	zero := 0
	disabled := normalizeReferralSetting(model.ReferralSetting{Enabled: true, CommissionRate: 10, RegisterRewardCredits: &zero})
	if disabled.RegisterRewardCredits == nil || *disabled.RegisterRewardCredits != 0 {
		t.Fatalf("expected explicit 0 to be preserved, got %v", disabled.RegisterRewardCredits)
	}
	// Negative values clamp to 0.
	neg := -5
	clamped := normalizeReferralSetting(model.ReferralSetting{RegisterRewardCredits: &neg})
	if clamped.RegisterRewardCredits == nil || *clamped.RegisterRewardCredits != 0 {
		t.Fatalf("expected negative value to clamp to 0, got %v", clamped.RegisterRewardCredits)
	}
}

func TestRegisterWithReferralGrantsInviter20CreditsAtomically(t *testing.T) {
	previous := config.Cfg
	t.Cleanup(func() { config.Cfg = previous })
	config.Cfg = config.Config{
		StorageDriver:  "sqlite",
		DatabaseDSN:    "file:referral_reward_test?mode=memory&cache=shared",
		JWTSecret:      "test-secret-0123456789abcdef0123456789",
		JWTExpireHours: 24,
	}
	db, err := repository.DB()
	if err != nil {
		t.Fatalf("open db: %v", err)
	}

	nowText := time.Now().UTC().Format(time.RFC3339)
	inviterOrg := model.Organization{
		ID:        "org-inviter-1",
		Name:      "Inviter Org",
		Slug:      "org-inviter-1",
		Status:    "active",
		CreatedBy: "user-inviter-1",
		CreatedAt: nowText,
		UpdatedAt: nowText,
	}
	if err := db.Save(&inviterOrg).Error; err != nil {
		t.Fatalf("save inviter org: %v", err)
	}
	inviter := model.User{
		ID:             "user-inviter-1",
		Username:       "inviter_user",
		Role:           model.UserRoleUser,
		Status:         model.UserStatusActive,
		OrganizationID: inviterOrg.ID,
		AffCode:        "REF20TEST",
		Credits:        10,
		CreatedAt:      nowText,
		UpdatedAt:      nowText,
	}
	if err := db.Save(&inviter).Error; err != nil {
		t.Fatalf("save inviter: %v", err)
	}

	allowRegister := true
	settings := model.Settings{
		Public: model.PublicSetting{
			Auth: model.PublicAuthSetting{
				AllowRegister:        &allowRegister,
				NewUserReward:        true,
				NewUserRewardCredits: 5,
			},
		},
		Private: model.PrivateSetting{
			// Leave RegisterRewardCredits nil to verify the 20-credit default applies automatically.
			Referral: model.ReferralSetting{Enabled: true, CommissionRate: 10},
		},
	}
	if _, err := repository.SaveSettings(settings, nowText); err != nil {
		t.Fatalf("save settings: %v", err)
	}

	seedVerification := func(email, code string) {
		t.Helper()
		item := model.EmailVerification{
			ID:        emailVerificationID(email),
			Email:     email,
			CodeHash:  emailCodeHash(email, code),
			ExpiresAt: time.Now().UTC().Add(10 * time.Minute).Format(time.RFC3339),
			SentAt:    nowText,
			CreatedAt: nowText,
			UpdatedAt: nowText,
		}
		if err := repository.SaveEmailVerification(item); err != nil {
			t.Fatalf("save email verification: %v", err)
		}
	}

	// 1) Valid referral registration grants inviter +20 credits and +1 affCount.
	seedVerification("invitee1@example.com", "123456")
	session, err := Register("invitee_one", "invitee1@example.com", "123456", "StrongPass1234!", "ref20test")
	if err != nil {
		t.Fatalf("register with referral failed: %v", err)
	}

	updatedInviter, ok, err := repository.GetUserByID(inviter.ID)
	if err != nil || !ok {
		t.Fatalf("reload inviter: ok=%v err=%v", ok, err)
	}
	if updatedInviter.Credits != 30 {
		t.Fatalf("expected inviter credits 10+20=30, got %d", updatedInviter.Credits)
	}
	if updatedInviter.AffCount != 1 {
		t.Fatalf("expected inviter affCount=1, got %d", updatedInviter.AffCount)
	}

	var logs []model.CreditLog
	if err := db.Where("user_id = ? AND type = ?", inviter.ID, model.CreditLogTypeReferralReward).Find(&logs).Error; err != nil {
		t.Fatalf("query inviter credit logs: %v", err)
	}
	if len(logs) != 1 || logs[0].Amount != 20 || logs[0].Balance != 30 || logs[0].RelatedID != session.User.ID {
		t.Fatalf("unexpected inviter referral credit log: %+v", logs)
	}

	dashboard, err := GetReferralDashboard(model.PublicUser(updatedInviter), model.Query{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("get referral dashboard: %v", err)
	}
	if dashboard.InvitedCount != 1 || dashboard.RegisterRewardCredits != 20 || dashboard.TotalRewardCredits != 20 {
		t.Fatalf("unexpected referral dashboard: %+v", dashboard)
	}

	// 2) Failed registration (wrong verification code) must not reward inviter.
	seedVerification("invitee2@example.com", "654321")
	if _, err := Register("invitee_two", "invitee2@example.com", "000000", "StrongPass1234!", "REF20TEST"); err == nil {
		t.Fatal("expected registration with wrong code to fail")
	}
	afterFail, _, _ := repository.GetUserByID(inviter.ID)
	if afterFail.Credits != 30 || afterFail.AffCount != 1 {
		t.Fatalf("failed registration mutated inviter: credits=%d affCount=%d", afterFail.Credits, afterFail.AffCount)
	}

	// 3) Explicit 0 reward disables inviter registration credits while still counting invitee.
	zero := 0
	settings.Private.Referral.RegisterRewardCredits = &zero
	if _, err := repository.SaveSettings(settings, nowText); err != nil {
		t.Fatalf("save zero reward settings: %v", err)
	}
	seedVerification("invitee3@example.com", "222333")
	if _, err := Register("invitee_three", "invitee3@example.com", "222333", "StrongPass1234!", "REF20TEST"); err != nil {
		t.Fatalf("register with zero referral reward failed: %v", err)
	}
	afterZero, _, _ := repository.GetUserByID(inviter.ID)
	if afterZero.Credits != 30 || afterZero.AffCount != 2 {
		t.Fatalf("expected credits=30 affCount=2 with 0 reward, got credits=%d affCount=%d", afterZero.Credits, afterZero.AffCount)
	}
}
