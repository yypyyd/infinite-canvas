package handler

import (
	"encoding/json"
	"net/http"

	"github.com/yypyyd/infinite-canvas/model"
	"github.com/yypyyd/infinite-canvas/service"
)

type replaceUserPricingDiscountsRequest struct {
	Items []model.UserPricingDiscount `json:"items"`
}

type pricingItemResponse struct {
	Model          string  `json:"model"`
	Modality       string  `json:"modality"`
	Operation      string  `json:"operation"`
	Unit           string  `json:"unit"`
	ResolutionTier string  `json:"resolutionTier"`
	BaseRatio      float64 `json:"baseRatio"`
	EffectiveRatio float64 `json:"effectiveRatio"`
	Source         string  `json:"source"`
}

type pricingResponse struct {
	Channel           string                `json:"channel"`
	Group             string                `json:"group"`
	GroupRatio        float64               `json:"groupRatio"`
	ChannelRatio      float64               `json:"channelRatio"`
	VideoChannelRatio float64               `json:"videoChannelRatio"`
	Items             []pricingItemResponse `json:"items"`
}

func AdminUserPricingDiscounts(w http.ResponseWriter, _ *http.Request, userID string) {
	items, err := service.ListUserPricingDiscounts(userID)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, items)
}

func AdminReplaceUserPricingDiscounts(w http.ResponseWriter, r *http.Request, userID string) {
	var request replaceUserPricingDiscountsRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.Items == nil {
		Fail(w, "请求参数无效")
		return
	}
	items, err := service.ReplaceUserPricingDiscounts(userID, request.Items)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, items)
}

func Pricing(w http.ResponseWriter, r *http.Request) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		Fail(w, "未登录或权限不足")
		return
	}
	channel := service.PricingChannelWeb
	if service.APIKeyIDFromContext(r.Context()) != "" || r.URL.Query().Get("channel") == string(service.PricingChannelAPIKey) {
		channel = service.PricingChannelAPIKey
	}
	resolver, err := service.NewPricingResolverForChannel(user.ID, user.Group, channel)
	if err != nil {
		FailError(w, err)
		return
	}
	results, err := resolver.ResolveAll()
	if err != nil {
		FailError(w, err)
		return
	}
	items := make([]pricingItemResponse, 0, len(results))
	for _, result := range results {
		baseRatio := result.Snapshot.GroupRatio
		if result.Snapshot.UserSpecRatio != nil {
			baseRatio = *result.Snapshot.UserSpecRatio
		}
		items = append(items, pricingItemResponse{
			Model: result.Snapshot.Model, Modality: result.Snapshot.Modality,
			Operation: result.Snapshot.Operation, Unit: result.Snapshot.Unit,
			ResolutionTier: result.Snapshot.ResolutionTier,
			BaseRatio:      baseRatio,
			EffectiveRatio: result.EffectiveRatio, Source: string(result.Source),
		})
	}
	OK(w, pricingResponse{
		Channel:           string(resolver.Channel()),
		Group:             resolver.Group(),
		GroupRatio:        resolver.BaseGroupRatio(),
		ChannelRatio:      resolver.ChannelRatio(),
		VideoChannelRatio: resolver.VideoChannelRatio(),
		Items:             items,
	})
}
