package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/yypyyd/infinite-canvas/gateway/internal/model"
	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/googleflow"
	"github.com/yypyyd/infinite-canvas/gateway/internal/repo"
	"gorm.io/datatypes"
)

func TestGoogleFlowPool(t *testing.T) {
	ctx := t.Context()
	if enabled, err := providerEnabled(ctx, nil, "googleflow"); enabled || err != nil {
		t.Fatal("Google Flow must be opt-in")
	}
	var count int
	for _, def := range model.CanonicalRoutingCatalog() {
		for _, route := range def.Routes {
			if route.Provider != "googleflow" {
				continue
			}
			count++
			plan, _ := dispatchPlanFromContext(withDispatchRoute(ctx, route, 0))
			if quotaCanServe(0, true, plan) != (def.Model.Kind == "image") {
				t.Fatalf("wrong zero-credit eligibility for %s", route.ID)
			}
			if route.LogicalModelID == "nano-banana-2" && route.Supports(model.RouteRequirements{ReferenceImages: 11}) {
				t.Fatal("Flow inherited BytePlus reference limit")
			}
		}
	}
	if count != 5 {
		t.Fatalf("expected five Flow routes, got %d", count)
	}
}

func TestGoogleFlowDispatchBoundary(t *testing.T) {
	pending := flowPending("dsp_test")
	for _, err := range []error{pending, googleflow.ErrSubmissionUnknown, googleflow.ErrTaskFailed} {
		calls := 0
		_, _, got := runMediaRouteFailover(t.Context(), make([]model.ModelRoute, 2), "", func(context.Context, model.ModelRoute) ([]byte, string, error) {
			calls++
			return nil, "", err
		})
		if calls != 1 || !errors.Is(got, err) || strings.Contains(PublicGenerationMessage(got), "example.com") {
			t.Fatal("an accepted or uncertain submission must not be replayed or expose its handle")
		}
	}
	if !acceptedVideoRecoveryPending(pending) || dispatchUpstreamTaskID(pending) != string(pending) || acceptedVideoRecoveryPending(googleflow.ErrSubmissionUnknown) {
		t.Fatal("only accepted jobs with handles can be recovered")
	}
	if !routeFailoverSafe(googleflow.ErrTemporary) {
		t.Fatal("a pre-submission failure should allow another account")
	}
}

func TestGoogleFlowReimportPreservesDisabledRoute(t *testing.T) {
	ctx := t.Context()
	admin := &AdminConsoleService{models: repo.NewModelRepository(imageSchedulingDB(t))}
	account := model.TokenAccount{ID: "GF-test", Pool: "googleflow"}
	const route = "image.nano-banana-3.googleflow"
	if err := admin.bindAccountRoutes(ctx, account); err != nil {
		t.Fatal(err)
	}
	if err := admin.SetAccountRoute(ctx, account.ID, account.ID+":"+route, false); err != nil {
		t.Fatal(err)
	}
	if err := admin.bindAccountRoutes(ctx, account); err != nil {
		t.Fatal(err)
	}
	row, err := admin.models.Routes().AccountRoute(ctx, account.ID, route)
	if err != nil || row.Enabled {
		t.Fatalf("disabled route did not survive reimport: %v", err)
	}
}

func TestFlowRequiresLiveWorker(t *testing.T) {
	now := time.Now()
	account := model.TokenAccount{ID: "GF-1", Pool: "googleflow", Status: "active", Value: "worker", Meta: map[string]any{"flow_seen": now.Unix()}}
	can := func(kind string) bool { return accountDispatchable(account, account.Pool, kind, "", account.ID, now) }
	if !can("image") || can("video") {
		t.Fatal("image-only worker eligibility")
	}
	account.Meta["flow_video"] = true
	if !can("video") {
		t.Fatal("video worker unavailable")
	}
	now = now.Add(googleflow.WorkerTTL)
	if can("image") || can("video") {
		t.Fatal("offline worker eligible for pinned job")
	}
}

func TestFlowClaimIsExclusive(t *testing.T) {
	ctx := t.Context()
	db := imageSchedulingDB(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(db.AutoMigrate(&model.FlowJob{}, &model.LogicalModel{}, &model.ModelRoute{}))
	accounts := repo.NewTokenRepository(db)
	svc := &TokenService{tokens: accounts}
	user, err := svc.ImportGoogleFlow(ctx, "Admin@example.com")
	must(err)
	if user.Status != "pending" || user.Value != "" {
		t.Fatal("email alone authorized a worker")
	}
	again, err := svc.ImportGoogleFlow(ctx, "admin@example.com")
	must(err)
	if user.ID != again.ID {
		t.Fatal("duplicate account")
	}
	_, err = accounts.Update(ctx, "googleflow", user.ID, map[string]any{"status": "active", "value": "worker"})
	must(err)
	const route = "image.nano-banana-3.googleflow"
	must(db.Create(&model.LogicalModel{ID: "nano-banana-3", Kind: "image"}).Error)
	must(db.Create(&model.ModelRoute{ID: route, LogicalModelID: "nano-banana-3", Provider: "googleflow", Capabilities: datatypes.JSON("[]")}).Error)
	must(db.Create(&model.AccountModelRoute{ID: "binding", AccountID: user.ID, ModelRouteID: route}).Error)
	must(db.Create(&model.EventLog{ID: "event", Kind: "image", Provider: "googleflow", Status: "pending", TS: time.Now()}).Error)
	dispatch := repo.NewDispatchRepository(db)
	attempt, err := dispatch.Start(ctx, "event", route, user.ID)
	must(err)
	job := model.FlowJob{AccountID: user.ID, WorkerID: "worker", Kind: "image", Payload: datatypes.JSON(`{"prompt":"private"}`), ExpiresAt: time.Now().Add(time.Minute)}
	must(dispatch.QueueFlow(ctx, "event", route, &job))
	claim := func(worker string) *model.FlowJob {
		got, err := dispatch.ClaimFlow(ctx, user.ID, worker, time.Now())
		must(err)
		return got
	}
	if claim("other") != nil {
		t.Fatal("wrong worker")
	}
	claimed := claim("worker")
	if claimed == nil || claimed.ID != attempt.ID || !json.Valid(claimed.Payload) || claim("worker") != nil {
		t.Fatal("expected a single delivery")
	}
	var stored model.FlowJob
	must(db.First(&stored, "id = ?", job.ID).Error)
	if len(stored.Payload) > 0 && string(stored.Payload) != "null" {
		t.Fatal("claim retained input")
	}
	if dropped, err := dispatch.DropUnclaimedFlow(ctx, job.ID); err != nil || dropped {
		t.Fatal("claimed job allowed failover")
	}
	if dispatch.FinishFlow(ctx, job.ID, "other", "bad") == nil {
		t.Fatal("wrong worker closed job")
	}
	must(dispatch.FinishFlow(ctx, job.ID, "worker", "flow/result.jpg"))
	if dispatch.FinishFlow(ctx, job.ID, "worker", "failed") == nil {
		t.Fatal("terminal job overwritten")
	}
}
