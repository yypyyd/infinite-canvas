package repository

import (
	"fmt"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/yypyyd/infinite-canvas/model"
	"gorm.io/gorm"
	"pgregory.net/rapid"
)

func openPaymentPBTDB(t *testing.T) *gorm.DB {
	t.Helper()
	conn, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if sqlDB, err := conn.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	if err := conn.AutoMigrate(&model.User{}, &model.PaymentOrder{}, &model.BalanceLog{}, &model.ReferralCommission{}, &model.CreditLog{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	prev := db
	db = conn
	t.Cleanup(func() {
		db = prev
		if sqlDB, err := conn.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return conn
}

func TestPropertyPaymentSettlementAndReferralCommissionAtMostOnce(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		conn := openPaymentPBTDB(t)
		inviterActive := rapid.Bool().Draw(rt, "inviterActive")
		inviterStatus := model.UserStatusActive
		if !inviterActive {
			inviterStatus = model.UserStatusBan
		}
		initInviterBal := int64(rapid.IntRange(0, 5000).Draw(rt, "initInviterBal"))
		ts := "2026-06-01T10:00:00Z"
		inviterEmail := "inviter@example.com"
		inviteeEmail := "invitee@example.com"
		inviter := model.User{
			ID: "u-inviter", Username: "inviter", Email: inviterEmail, EmailKey: &inviterEmail,
			OrganizationID: "org-1", Role: model.UserRoleUser, Status: inviterStatus,
			BalanceCents: initInviterBal, AffCode: "INV1", CreatedAt: ts, UpdatedAt: ts,
		}
		invitee := model.User{
			ID: "u-invitee", Username: "invitee", Email: inviteeEmail, EmailKey: &inviteeEmail,
			OrganizationID: "org-1", Role: model.UserRoleUser, Status: model.UserStatusActive,
			BalanceCents: 0, Credits: 0, InviterID: inviter.ID, AffCode: "INV2", CreatedAt: ts, UpdatedAt: ts,
		}
		if err := conn.Create(&inviter).Error; err != nil {
			rt.Fatal(err)
		}
		if err := conn.Create(&invitee).Error; err != nil {
			rt.Fatal(err)
		}

		orderCount := rapid.IntRange(2, 5).Draw(rt, "orderCount")
		orders := make([]model.PaymentOrder, orderCount)
		orderSettled := make(map[string]bool, orderCount)
		for i := 0; i < orderCount; i++ {
			bal := int64(rapid.IntRange(100, 10000).Draw(rt, fmt.Sprintf("orderBal_%d", i)))
			ord := model.PaymentOrder{
				ID: fmt.Sprintf("po-%d", i), OrderNo: fmt.Sprintf("ORD-%d", i),
				UserID: invitee.ID, OrganizationID: "org-1",
				PackageID: "pkg", PackageName: "Test", Provider: model.PaymentProviderZPay,
				Method: model.PaymentMethodAlipay, AmountCents: bal, BalanceCents: bal,
				Status: model.PaymentOrderStatusPending, CreatedAt: ts, UpdatedAt: ts,
			}
			if _, err := CreatePaymentOrder(ord); err != nil {
				rt.Fatalf("CreatePaymentOrder: %v", err)
			}
			orders[i] = ord
		}

		var expectedUserBal int64
		var expectedUserCredits int
		var expectedInviterBonus int64
		var firstOrderSettled bool

		steps := rapid.IntRange(8, 25).Draw(rt, "steps")
		for step := 0; step < steps; step++ {
			action := rapid.IntRange(0, 1).Draw(rt, fmt.Sprintf("action_%d", step))
			switch action {
			case 0: // Settle (or re-settle duplicate webhook) a payment order
				idx := rapid.IntRange(0, orderCount-1).Draw(rt, fmt.Sprintf("orderIdx_%d", step))
				ord := orders[idx]
				commCents := ord.BalanceCents / 10
				_, settled, err := SettlePaymentOrder(
					ord.OrderNo,
					fmt.Sprintf("TRD-%d-%d", idx, step),
					ts,
					model.BalanceLog{ID: fmt.Sprintf("blog-%d", step), Type: model.BalanceLogTypePaymentRecharge, Remark: "充值"},
					model.ReferralCommission{
						ID:              fmt.Sprintf("ref-%d", step),
						InviterID:       inviter.ID,
						InviteeID:       invitee.ID,
						BaseAmountCents: ord.BalanceCents,
						RatePercent:     10,
						CommissionCents: commCents,
					},
				)
				if err != nil {
					rt.Fatalf("SettlePaymentOrder failed: %v", err)
				}
				if orderSettled[ord.OrderNo] {
					if settled {
						rt.Fatalf("order %s settled more than once!", ord.OrderNo)
					}
				} else {
					if !settled {
						rt.Fatalf("pending order %s failed to settle", ord.OrderNo)
					}
					orderSettled[ord.OrderNo] = true
					expectedUserBal += ord.BalanceCents
					if !firstOrderSettled {
						firstOrderSettled = true
						if inviterActive {
							expectedInviterBonus = commCents
						}
					}
				}
			case 1: // Attempt balance-to-credits exchange (valid or overdraft)
				spend := int64(rapid.IntRange(1, 12000).Draw(rt, fmt.Sprintf("spend_%d", step)))
				credits := int(spend / 10)
				if credits < 1 {
					credits = 1
				}
				_, err := ExchangeUserBalanceForCredits(
					invitee.ID, spend, credits, ts,
					model.BalanceLog{ID: fmt.Sprintf("eblog-%d", step), Type: model.BalanceLogTypeCreditsExchange, Remark: "兑换"},
					model.CreditLog{ID: fmt.Sprintf("eclog-%d", step), Type: model.CreditLogTypeBalanceExchange, Remark: "兑换"},
				)
				if spend > expectedUserBal {
					if err == nil {
						rt.Fatalf("overdraft exchange succeeded: spend=%d balance=%d", spend, expectedUserBal)
					}
				} else {
					if err != nil {
						rt.Fatalf("valid exchange failed: spend=%d balance=%d err=%v", spend, expectedUserBal, err)
					}
					expectedUserBal -= spend
					expectedUserCredits += credits
				}
			}

			// Verify ledger conservation after every single step.
			var curInvitee, curInviter model.User
			if err := conn.First(&curInvitee, "id = ?", invitee.ID).Error; err != nil {
				rt.Fatal(err)
			}
			if err := conn.First(&curInviter, "id = ?", inviter.ID).Error; err != nil {
				rt.Fatal(err)
			}
			if curInvitee.BalanceCents != expectedUserBal || curInvitee.BalanceCents < 0 {
				rt.Fatalf("invitee balance mismatch: got=%d want=%d", curInvitee.BalanceCents, expectedUserBal)
			}
			if curInvitee.Credits != expectedUserCredits || curInvitee.Credits < 0 {
				rt.Fatalf("invitee credits mismatch: got=%d want=%d", curInvitee.Credits, expectedUserCredits)
			}
			if curInviter.BalanceCents != initInviterBal+expectedInviterBonus {
				rt.Fatalf("inviter balance mismatch: got=%d want=%d", curInviter.BalanceCents, initInviterBal+expectedInviterBonus)
			}
			var refCount int64
			conn.Model(&model.ReferralCommission{}).Where("invitee_id = ?", invitee.ID).Count(&refCount)
			wantRef := int64(0)
			if firstOrderSettled && inviterActive {
				wantRef = 1
			}
			if refCount != wantRef {
				rt.Fatalf("referral commission count=%d, want=%d", refCount, wantRef)
			}
		}
	})
}
