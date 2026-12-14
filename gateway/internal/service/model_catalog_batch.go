package service

import (
	"context"

	"github.com/yypyyd/infinite-canvas/gateway/internal/model"
)

func logicalModelIDs(items []model.LogicalModel) []string {
	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ID)
	}
	return ids
}

// usableCatalogRoutes keeps only routes the dispatcher could serve right now:
// the provider pool is enabled and at least one account is dispatchable for
// the route. /v1/models therefore lists only models that currently work; the
// admin console listing is intentionally unaffected.
func (s *V1Service) usableCatalogRoutes(ctx context.Context, item model.LogicalModel, routes []model.ModelRoute) ([]model.ModelRoute, error) {
	if len(routes) == 0 {
		return routes, nil
	}
	enabled, err := filterEnabledProviderRoutes(ctx, s.settings, routes)
	if err != nil {
		return nil, err
	}
	for i, route := range enabled {
		if route.Provider == "googleflow" && item.ID == "nano-banana-3" {
			ctx = withSchedulingCache(ctx)
			if err := s.flowImageSizes(ctx, &enabled[i]); err != nil {
				return nil, err
			}
		}
	}
	return filterRoutesWithAccounts(enabled, func(route model.ModelRoute) (bool, error) {
		routeCtx := withDispatchRoute(ctx, route, defaultRouteCost(route, model.RouteRequirements{}))
		return s.routeHasAccount(routeCtx, route, item.Kind)
	})
}

func filterRoutesWithAccounts(routes []model.ModelRoute, hasAccount func(model.ModelRoute) (bool, error)) ([]model.ModelRoute, error) {
	out := make([]model.ModelRoute, 0, len(routes))
	for _, route := range routes {
		ok, err := hasAccount(route)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, route)
		}
	}
	return out, nil
}
