package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/yypyyd/infinite-canvas/gateway/internal/model"
	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/googleflow"
	"github.com/yypyyd/infinite-canvas/gateway/internal/repo"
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
	pending := flowPending("job-email:studio@example.com")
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
	if !routeFailoverSafe(googleflow.ErrTemporary) || !routeFailoverSafe(googleflow.ErrAuth) {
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
		t.Fatalf("disabled route did not survive token rotation: %v", err)
	}
}
