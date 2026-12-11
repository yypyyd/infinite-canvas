package repository

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/yypyyd/infinite-canvas/model"
	"gorm.io/gorm"
	"pgregory.net/rapid"
)

func setupLedgerTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	testDB, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite memory db: %v", err)
	}
	sqlDB, err := testDB.DB()
	if err != nil {
		t.Fatalf("raw sql db: %v", err)
	}
	sqlDB.SetMaxOpenConns(1)
	if err := testDB.AutoMigrate(
		&model.User{},
		&model.UserNumberSequence{},
		&model.Organization{},
		&model.OrganizationMember{},
		&model.OrganizationAuditLog{},
		&model.CreditLog{},
		&model.BalanceLog{},
		&model.PaymentOrder{},
		&model.ReferralCommission{},
		&model.GenerationTask{},
		&model.BatchProductionJob{},
		&model.BatchProductionItem{},
		&model.UserFile{},
		&model.UserFileReference{},
	); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	prevDB, prevErr := db, dbErr
	dbOnce.Do(func() {})
	db, dbErr = testDB, nil
	t.Cleanup(func() {
		db, dbErr = prevDB, prevErr
		_ = sqlDB.Close()
	})
	return testDB
}

var ledgerTestMu sync.Mutex

func TestPropertyLedgerInvariantsStateMachine(t *testing.T) {
	ledgerTestMu.Lock()
	defer ledgerTestMu.Unlock()

	rapid.Check(t, func(rt *rapid.T) {
		testDB := setupLedgerTestDB(t)
		ts := "2026-01-31T23:59:00Z"
		emailKey := "alice@example.com"
		user := model.User{
			ID:             "user-1",
			Username:       "alice",
			Email:          "alice@example.com",
			EmailKey:       &emailKey,
			OrganizationID: "org-1",
			Role:           model.UserRoleUser,
			Status:         model.UserStatusActive,
			BalanceCents:   5000,
			Credits:        200,
			TokenVersion:   1,
			CreatedAt:      ts,
			UpdatedAt:      ts,
		}
		org := model.Organization{
			ID:                  "org-1",
			Name:                "Org 1",
			Status:              "active",
			CreditMode:          model.OrganizationCreditModePersonal,
			Credits:             100,
			MonthlyCreditBudget: 500,
			CreditBudgetMonth:   "2026-01",
			CreatedAt:           ts,
			UpdatedAt:           ts,
		}
		member := model.OrganizationMember{
			ID:             "mem-1",
			OrganizationID: org.ID,
			UserID:         user.ID,
			Role:           model.OrganizationRoleOwner,
			CreatedAt:      ts,
			UpdatedAt:      ts,
		}
		if err := testDB.Create(&user).Error; err != nil {
			rt.Fatal(err)
		}
		if err := testDB.Create(&org).Error; err != nil {
			rt.Fatal(err)
		}
		if err := testDB.Create(&member).Error; err != nil {
			rt.Fatal(err)
		}

		var seq int
		var runningTasks []model.GenerationTask
		var failedTasks []model.GenerationTask
		var activeBatchJobs []model.BatchProductionJob

		checkInvariants := func() {
			var u model.User
			if err := testDB.First(&u, "id = ?", user.ID).Error; err != nil {
				rt.Fatal(err)
			}
			var o model.Organization
			if err := testDB.First(&o, "id = ?", org.ID).Error; err != nil {
				rt.Fatal(err)
			}
			if u.BalanceCents < 0 {
				rt.Fatalf("user balance went negative: %d", u.BalanceCents)
			}
			if u.ReservedCredits < 0 || u.Credits < u.ReservedCredits {
				rt.Fatalf("user hold invariant broken: credits=%d reserved=%d", u.Credits, u.ReservedCredits)
			}
			if o.ReservedCredits < 0 || o.Credits < o.ReservedCredits {
				rt.Fatalf("org hold invariant broken: credits=%d reserved=%d", o.Credits, o.ReservedCredits)
			}
			if u.OrganizationID != org.ID {
				rt.Fatalf("user organization_id was wiped/corrupted: got %q want %q", u.OrganizationID, org.ID)
			}
			// Every task may be refunded at most once.
			var dupRefunds int64
			if err := testDB.Raw(`SELECT COUNT(*) FROM (SELECT related_id FROM credit_logs WHERE type = ? GROUP BY related_id HAVING COUNT(*) > 1)`, model.CreditLogTypeAIRefund).Scan(&dupRefunds).Error; err != nil {
				rt.Fatal(err)
			}
			if dupRefunds > 0 {
				rt.Fatalf("duplicate refund credit logs detected: %d", dupRefunds)
			}
		}

		steps := rapid.IntRange(8, 25).Draw(rt, "steps")
		for step := 0; step < steps; step++ {
			seq++
			action := rapid.IntRange(0, 7).Draw(rt, "action")
			switch action {
			case 0: // Create personal generation task
				cost := rapid.IntRange(1, 40).Draw(rt, "cost")
				task := model.GenerationTask{
					ID: fmt.Sprintf("task-%d", seq), OrganizationID: org.ID, UserID: user.ID,
					RequestID: fmt.Sprintf("req-%d", seq), Model: "gpt-image-2", Modality: "image",
					ChannelName: "builtin-pool", Credits: cost, CreditSource: model.CreditSourcePersonal,
					Status: model.GenerationTaskStatusRunning, CreatedAt: ts, UpdatedAt: ts,
				}
				logRow := &model.CreditLog{ID: fmt.Sprintf("clog-%d", seq), UserID: user.ID, Type: model.CreditLogTypeAIConsume, Amount: -cost, CreatedAt: ts}
				created, err := CreateGenerationTaskWithCharge(task, logRow)
				if err == nil {
					runningTasks = append(runningTasks, created)
				}
			case 1: // Fail & refund a running task, then try double-refund AND racing CompleteGenerationTask
				if len(runningTasks) == 0 {
					continue
				}
				idx := rapid.IntRange(0, len(runningTasks)-1).Draw(rt, "failIdx")
				target := runningTasks[idx]
				runningTasks = append(runningTasks[:idx], runningTasks[idx+1:]...)
				target.UpdatedAt = ts
				refundLog := &model.CreditLog{ID: fmt.Sprintf("rlog-%d", seq), UserID: user.ID, Type: model.CreditLogTypeAIRefund, Amount: target.Credits, CreatedAt: ts}
				refunded, err := FailGenerationTaskAndRefund(target, refundLog)
				if err != nil {
					rt.Fatalf("first FailGenerationTaskAndRefund failed: %v", err)
				}
				if target.Credits > 0 && !refunded {
					rt.Fatalf("expected first refund to succeed")
				}
				// Repeat refund must be idempotent no-op.
				refundLog2 := &model.CreditLog{ID: fmt.Sprintf("rlog2-%d", seq), UserID: user.ID, Type: model.CreditLogTypeAIRefund, Amount: target.Credits, CreatedAt: ts}
				refunded2, err := FailGenerationTaskAndRefund(target, refundLog2)
				if err != nil || refunded2 {
					rt.Fatalf("duplicate refund violated idempotency: refunded2=%v err=%v", refunded2, err)
				}
				// Racing CompleteGenerationTask must NEVER succeed on an already-failed task.
				if err := CompleteGenerationTask(target); !errors.Is(err, ErrGenerationTaskNotRunning) {
					rt.Fatalf("CompleteGenerationTask on failed task returned %v, want ErrGenerationTaskNotRunning", err)
				}
				failedTasks = append(failedTasks, target)
			case 2: // Hold personal credits via BatchProductionJob & attempt transfer exceeding free credits
				holdAmt := rapid.IntRange(10, 60).Draw(rt, "holdAmt")
				job := model.BatchProductionJob{
					ID: fmt.Sprintf("bjob-%d", seq), OrganizationID: org.ID, RequestID: fmt.Sprintf("bjob-req-%d", seq), CreatedBy: user.ID,
					Status: model.BatchProductionStatusRunning, ReservedCredits: holdAmt,
					CreditSource: model.CreditSourcePersonal, CreatedAt: ts, UpdatedAt: ts,
				}
				item := model.BatchProductionItem{
					ID: fmt.Sprintf("bitem-%d", seq), OrganizationID: org.ID, JobID: job.ID,
					Status: model.BatchProductionStatusRunning, EstimatedCredits: holdAmt,
					CreatedAt: ts, UpdatedAt: ts,
				}
				err := testDB.Transaction(func(tx *gorm.DB) error {
					oCopy := org
					if _, err := HoldCredits(tx, &oCopy, user.ID, holdAmt, ts); err != nil {
						return err
					}
					if err := tx.Create(&job).Error; err != nil {
						return err
					}
					return tx.Create(&item).Error
				})
				if err == nil {
					activeBatchJobs = append(activeBatchJobs, job)
				}
			case 3: // TransferCreditsToOrganization must respect reserved_credits
				amt := rapid.IntRange(1, 250).Draw(rt, "transferAmt")
				_, _, _ = TransferCreditsToOrganization(
					org.ID, user.ID, amt, ts,
					model.CreditLog{ID: fmt.Sprintf("tlogp-%d", seq), UserID: user.ID, Type: model.CreditLogTypeOrganizationTransferOut, Amount: -amt, CreatedAt: ts},
					model.CreditLog{ID: fmt.Sprintf("tlogo-%d", seq), UserID: user.ID, Type: model.CreditLogTypeOrganizationTransferIn, Amount: amt, CreatedAt: ts},
				)
			case 4: // Charge a batch item then cancel the batch job: running GenerationTask must be refunded!
				if len(activeBatchJobs) == 0 {
					continue
				}
				idx := rapid.IntRange(0, len(activeBatchJobs)-1).Draw(rt, "jobIdx")
				job := activeBatchJobs[idx]
				activeBatchJobs = append(activeBatchJobs[:idx], activeBatchJobs[idx+1:]...)
				var item model.BatchProductionItem
				if err := testDB.First(&item, "job_id = ?", job.ID).Error; err != nil {
					rt.Fatal(err)
				}
				btask := model.GenerationTask{
					ID: fmt.Sprintf("btask-%d", seq), OrganizationID: org.ID, UserID: user.ID,
					RequestID: fmt.Sprintf("batch:%s:1", item.ID), BatchJobID: job.ID, BatchItemID: item.ID,
					Model: "gpt-image-2", Modality: "image", ChannelName: "builtin-pool",
					Credits: item.EstimatedCredits, CreditSource: job.CreditSource,
					Status: model.GenerationTaskStatusRunning, CreatedAt: ts, UpdatedAt: ts,
				}
				blog := &model.CreditLog{ID: fmt.Sprintf("blog-%d", seq), UserID: user.ID, Type: model.CreditLogTypeAIConsume, Amount: -item.EstimatedCredits, CreatedAt: ts}
				created, err := CreateBatchGenerationTaskWithCharge(btask, blog)
				if err != nil {
					rt.Fatalf("CreateBatchGenerationTaskWithCharge failed: %v", err)
				}
				if err := CancelBatchProductionJob(org.ID, job.ID, ts); err != nil {
					rt.Fatalf("CancelBatchProductionJob failed: %v", err)
				}
				var after model.GenerationTask
				if err := testDB.First(&after, "id = ?", created.ID).Error; err != nil {
					rt.Fatal(err)
				}
				if after.Status != model.GenerationTaskStatusFailed {
					rt.Fatalf("cancelled batch job left generation task %s in status %q", after.ID, after.Status)
				}
				// Late delivery sweeper must NEVER select batch tasks.
				cands, err := ListLateDeliveryCandidatesForChannels([]string{"builtin-pool"}, "image", "2020-01-01T00:00:00Z", "2027-01-01T00:00:00Z", 50)
				if err != nil {
					rt.Fatal(err)
				}
				for _, c := range cands {
					if c.BatchJobID != "" || c.BatchItemID != "" {
						rt.Fatalf("ListLateDeliveryCandidatesForChannels returned batch task %s", c.ID)
					}
				}
			case 5: // Admin SaveUser with stale financial fields must NOT clobber balance/credits/reserved/org
				var before model.User
				if err := testDB.First(&before, "id = ?", user.ID).Error; err != nil {
					rt.Fatal(err)
				}
				staleEdit := model.User{
					ID:              user.ID,
					Username:        user.Username,
					Email:           user.Email,
					EmailKey:        &emailKey,
					DisplayName:     fmt.Sprintf("Alice %d", seq),
					Role:            before.Role,
					Group:           before.Group,
					Status:          before.Status,
					TokenVersion:    before.TokenVersion,
					BalanceCents:    0,   // stale
					Credits:         999, // stale
					ReservedCredits: 0,   // stale
					OrganizationID:  "",  // omitted by admin handler
					UpdatedAt:       ts,
				}
				if _, err := SaveUser(staleEdit); err != nil {
					rt.Fatalf("SaveUser failed: %v", err)
				}
				var after model.User
				if err := testDB.First(&after, "id = ?", user.ID).Error; err != nil {
					rt.Fatal(err)
				}
				if after.BalanceCents != before.BalanceCents || after.Credits != before.Credits || after.ReservedCredits != before.ReservedCredits || after.OrganizationID != before.OrganizationID {
					rt.Fatalf("SaveUser clobbered financial/org fields: before=(%d,%d,%d,%q) after=(%d,%d,%d,%q)",
						before.BalanceCents, before.Credits, before.ReservedCredits, before.OrganizationID,
						after.BalanceCents, after.Credits, after.ReservedCredits, after.OrganizationID)
				}
			case 6: // AdjustUserCredits must reject setting below ReservedCredits
				var before model.User
				if err := testDB.First(&before, "id = ?", user.ID).Error; err != nil {
					rt.Fatal(err)
				}
				targetCredits := rapid.IntRange(-10, 300).Draw(rt, "adjustTarget")
				_, err := AdjustUserCredits(user.ID, targetCredits, ts, model.CreditLog{
					ID: fmt.Sprintf("adj-%d", seq), Type: model.CreditLogTypeAdminAdjust, Remark: "test",
				})
				if targetCredits < 0 || targetCredits < before.ReservedCredits {
					if err == nil {
						rt.Fatalf("AdjustUserCredits allowed target=%d below reserved=%d", targetCredits, before.ReservedCredits)
					}
				} else if err != nil {
					rt.Fatalf("AdjustUserCredits unexpectedly failed for valid target=%d (reserved=%d): %v", targetCredits, before.ReservedCredits, err)
				}
			case 7: // Org cross-month SettleHeldCredits rotates credit_budget_month
				err := testDB.Transaction(func(tx *gorm.DB) error {
					var o model.Organization
					if err := tx.First(&o, "id = ?", org.ID).Error; err != nil {
						return err
					}
					o.CreditMode = model.OrganizationCreditModeShared
					if _, err := HoldCredits(tx, &o, user.ID, 5, "2026-01-31T23:59:59Z"); err != nil {
						return err
					}
					return SettleHeldCredits(tx, model.CreditSourceOrganization, org.ID, user.ID, 5, 0, "2026-02-01T00:00:01Z")
				})
				if err == nil {
					var o model.Organization
					if err := testDB.First(&o, "id = ?", org.ID).Error; err != nil {
						rt.Fatal(err)
					}
					if o.CreditBudgetMonth != "2026-02" {
						rt.Fatalf("cross-month SettleHeldCredits failed to rotate credit_budget_month: got %q", o.CreditBudgetMonth)
					}
				}
			}
			checkInvariants()
		}
		_ = failedTasks
	})
}
