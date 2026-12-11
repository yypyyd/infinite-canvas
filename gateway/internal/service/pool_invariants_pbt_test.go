package service

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/yypyyd/infinite-canvas/gateway/internal/model"
	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/chatgpt"
	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/grok"
	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/muse"
	"github.com/yypyyd/infinite-canvas/gateway/internal/repo"
	"gorm.io/datatypes"
	"pgregory.net/rapid"
)

func TestPropertyLocalConcurrencySlotsInvariantsWithSynctest(t *testing.T) {
	type slotAction struct {
		op       int
		tok      string
		deltaSec int
	}
	rapid.Check(t, func(rt *rapid.T) {
		maxCap := rapid.IntRange(1, 4).Draw(rt, "maxCap")
		ttl := time.Duration(rapid.IntRange(2, 10).Draw(rt, "ttlSec")) * time.Second
		steps := rapid.IntRange(10, 40).Draw(rt, "steps")
		actions := make([]slotAction, steps)
		for i := range actions {
			actions[i] = slotAction{
				op:       rapid.IntRange(0, 3).Draw(rt, fmt.Sprintf("op_%d", i)),
				tok:      fmt.Sprintf("tok-%d", rapid.IntRange(0, 5).Draw(rt, fmt.Sprintf("tok_%d", i))),
				deltaSec: rapid.IntRange(1, 5).Draw(rt, fmt.Sprintf("delta_%d", i)),
			}
		}

		var failure string
		synctest.Test(t, func(_ *testing.T) {
			slots := newLocalSlots()
			key := "conc:a:acct-1"
			held := map[string]time.Time{}

			for _, act := range actions {
				switch act.op {
				case 0: // Acquire (including idempotent re-acquire)
					now := time.Now()
					for k, exp := range held {
						if !exp.After(now) {
							delete(held, k)
						}
					}
					_, already := held[act.tok]
					want := already || len(held) < maxCap
					got := slots.acquire(key, maxCap, ttl, act.tok)
					if got != want {
						failure = fmt.Sprintf("acquire mismatch: tok=%s already=%v len=%d max=%d got=%v want=%v",
							act.tok, already, len(held), maxCap, got, want)
						return
					}
					if got {
						held[act.tok] = now.Add(ttl)
					}
				case 1: // Release (including double-release idempotency)
					slots.release(key, act.tok)
					delete(held, act.tok)
				case 2: // Advance virtual clock
					time.Sleep(time.Duration(act.deltaSec) * time.Second)
				case 3: // Verify active count matches live leases and never exceeds max or goes negative
					now := time.Now()
					for k, exp := range held {
						if !exp.After(now) {
							delete(held, k)
						}
					}
					got := slots.counts([]string{key})[key]
					if got < 0 || got > int64(maxCap) || got != int64(len(held)) {
						failure = fmt.Sprintf("count invariant violated: got=%d expected=%d max=%d", got, len(held), maxCap)
						return
					}
				}
			}
		})
		if failure != "" {
			rt.Fatal(failure)
		}
	})
}

func TestPropertyAdobeFreeAccountClassification(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		pool := rapid.SampledFrom([]string{"adobe", "chatgpt", "grok"}).Draw(rt, "pool")
		probed := rapid.Bool().Draw(rt, "probed")
		quotaTotal := rapid.Float64Range(0, 50000).Draw(rt, "quotaTotal")
		trialExhausted := rapid.Bool().Draw(rt, "trialExhausted")

		meta := datatypes.JSONMap{}
		if probed {
			meta["cached_quota_total"] = quotaTotal
		}
		if trialExhausted {
			meta["adobe_image_trial_exhausted"] = true
		}
		acct := model.TokenAccount{Pool: pool, Meta: meta}
		got := acct.AdobeFreeAccount()

		if pool != "adobe" {
			if got {
				rt.Fatalf("non-adobe pool %q classified as AdobeFreeAccount", pool)
			}
			return
		}
		if !probed && !trialExhausted && got {
			rt.Fatalf("unprobed adobe account without exhaustion marker misclassified as free")
		}
		if probed && !trialExhausted {
			want := quotaTotal < 10000
			if got != want {
				rt.Fatalf("probed adobe total=%v got=%v want=%v", quotaTotal, got, want)
			}
		}
	})
}

func TestPropertyUnprobedChatGPTAccountNotStarvedByKnownAccount(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		db := imageSchedulingDB(t)
		route := model.ModelRoute{
			ID: "image.pbt.chatgpt", Provider: "chatgpt",
			QuotaBucketKey: "chatgpt.image",
			QuotaCosts:     []byte(`{"mode":"metered","calculator":"fixed","unit":"generations","value":1}`),
		}
		ctx := withDispatchRoute(context.Background(), route, 1)
		svc := &V1Service{models: repo.NewModelRepository(db), conc: NewConcurrencyService(nil)}

		knownRound := rapid.Int64Range(1, 20).Draw(rt, "knownRound")
		remaining := 50.0
		for _, id := range []string{"known-acct", "unprobed-acct"} {
			if err := db.Create(&model.TokenAccount{ID: id, Pool: "chatgpt", Status: "active"}).Error; err != nil {
				rt.Fatal(err)
			}
			round := int64(0)
			if id == "known-acct" {
				round = knownRound
			}
			if err := db.Create(&model.AccountModelRoute{ID: id, AccountID: id, ModelRouteID: route.ID, ImageDispatchRound: round}).Error; err != nil {
				rt.Fatal(err)
			}
		}
		if err := db.Create(&model.AccountQuotaBucket{ID: "b1", AccountID: "known-acct", BucketKey: route.QuotaBucketKey, Remaining: &remaining}).Error; err != nil {
			rt.Fatal(err)
		}

		active := []model.TokenAccount{
			{ID: "known-acct", Pool: "chatgpt"},
			{ID: "unprobed-acct", Pool: "chatgpt"},
		}
		ordered, err := svc.routeAccounts(ctx, route, active)
		if err != nil {
			rt.Fatal(err)
		}
		if len(ordered) != 2 || ordered[0].ID != "unprobed-acct" {
			rt.Fatalf("unprobed account at round 0 was starved behind known account at round %d: order=%v",
				knownRound, []string{ordered[0].ID, ordered[1].ID})
		}
	})
}

func TestPropertyPostAcceptanceErrorsNeverAuthorizeFailover(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		err := rapid.SampledFrom([]error{
			muse.ErrTaskFailed,
			muse.ErrTaskSubmissionUnknown,
			chatgpt.AcceptedFailure("conv-1", chatgpt.ErrTemporaryUpstream),
			grok.AcceptedFailure("https://grok.com/v/1", grok.ErrTemporaryUpstream),
			errGeneratedArtifactUnavailable,
		}).Draw(rt, "postAcceptErr")

		if !noRouteFailover(err) && routeFailoverSafe(err) {
			rt.Fatalf("post-acceptance error %v authorized route failover", err)
		}
		if errors.Is(err, muse.ErrTaskFailed) || errors.Is(err, muse.ErrTaskSubmissionUnknown) {
			_, _, isTemp, _ := museErrClass(err)
			if isTemp {
				rt.Fatalf("muse post-acceptance error %v classified as temporary failover", err)
			}
		}
	})
}

func TestPropertyAbandonedGrokVideosDoNotStarveRecoveryQueue(t *testing.T) {
	db := imageSchedulingDB(t)
	events := repo.NewEventRepository(db)
	models := repo.NewModelRepository(db)
	ctx := context.Background()

	// Seed 105 abandoned Grok videos followed by 1 healthy live pending video.
	now := time.Now()
	for i := 0; i < 105; i++ {
		evID := fmt.Sprintf("abandoned-%03d", i)
		if err := db.Create(&model.EventLog{
			ID: evID, Kind: "video", Provider: "grok", Status: "pending", TS: now.Add(-time.Hour + time.Duration(i)*time.Second),
		}).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&model.DispatchAttempt{
			ID: "disp-" + evID, EventID: evID, ModelRouteID: "video.grok-video-3.grok",
			AccountID: "acc-1", State: "accepted", UpstreamTaskID: "https://grok.com/v/" + evID,
			StartedAt: now.Add(-time.Hour + time.Duration(i)*time.Second),
		}).Error; err != nil {
			t.Fatal(err)
		}
		if _, err := events.FailPending(ctx, evID, ErrGenerationAbandoned.Error()); err != nil {
			t.Fatal(err)
		}
		if err := models.Dispatch().AbandonOpenAttempts(ctx, evID, ErrGenerationAbandoned.Error()); err != nil {
			t.Fatal(err)
		}
		// Abandoned event must stay failed even if a racing completion calls MarkVideoReady or UpdateStatus("success").
		_ = events.MarkVideoReady(ctx, evID, "https://grok.com/v/late.mp4", 1000)
		_ = events.UpdateStatus(ctx, evID, "success", "", 1000)
		ev, err := events.GetByID(ctx, evID)
		if err != nil || ev.Status != "failed" {
			t.Fatalf("abandoned event %s was resurrected to %q", evID, ev.Status)
		}
	}

	if err := db.Create(&model.EventLog{ID: "live-video", Kind: "video", Provider: "grok", Status: "pending", TS: now}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.DispatchAttempt{
		ID: "disp-live", EventID: "live-video", ModelRouteID: "video.grok-video-3.grok",
		AccountID: "acc-1", State: "accepted", UpstreamTaskID: "https://grok.com/v/live", StartedAt: now,
	}).Error; err != nil {
		t.Fatal(err)
	}

	got, err := models.Dispatch().ListAcceptedVideos(ctx, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].EventID != "live-video" {
		t.Fatalf("abandoned videos starved ListAcceptedVideos: got %d items (%+v)", len(got), got)
	}
}
