package service

import (
	"math"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/yypyyd/infinite-canvas/model"
	"github.com/yypyyd/infinite-canvas/repository"
)

const (
	MaxUserPricingDiscounts    = 500
	defaultChannelBillingRatio = 1.0
	maxChannelBillingRatio     = 10.0
)

type PricingSource string

const (
	PricingSourceUserSpec PricingSource = "user_spec"
	PricingSourceGroup    PricingSource = "group"
	PricingSourceDefault  PricingSource = "default"
)

type PricingChannel string

const (
	PricingChannelWeb    PricingChannel = "web"
	PricingChannelAPIKey PricingChannel = "api_key"
)

type PricingResult struct {
	Credits        int                   `json:"credits"`
	EffectiveRatio float64               `json:"effectiveRatio"`
	Source         PricingSource         `json:"source"`
	Snapshot       model.PricingSnapshot `json:"snapshot"`
}

// PricingResolver keeps the settings and user discounts used by one request together.
type PricingResolver struct {
	modelChannel      model.PublicModelChannelSetting
	userGroup         string
	channel           PricingChannel
	channelRatio      float64
	videoChannelRatio float64
	discounts         map[string]model.UserPricingDiscount
}

func NewPricingResolver(userID string, userGroup string) (*PricingResolver, error) {
	return NewPricingResolverForChannel(userID, userGroup, PricingChannelWeb)
}

func NewPricingResolverForChannel(userID string, userGroup string, channel PricingChannel) (*PricingResolver, error) {
	settings, err := repository.GetSettings()
	if err != nil {
		return nil, err
	}
	public := normalizePublicSetting(settings.Public)
	if channel != PricingChannelAPIKey {
		channel = PricingChannelWeb
	}
	var user *model.User
	if trimmedID := strings.TrimSpace(userID); trimmedID != "" {
		if saved, ok, getErr := repository.GetUserByID(trimmedID); getErr != nil {
			return nil, getErr
		} else if ok {
			user = &saved
		}
	}
	chRatio, videoChRatio := resolveChannelBillingRatios(public.API, user, channel)
	resolver := &PricingResolver{
		modelChannel:      public.ModelChannel,
		userGroup:         normalizePricingToken(userGroup),
		channel:           channel,
		channelRatio:      chRatio,
		videoChannelRatio: videoChRatio,
		discounts:         map[string]model.UserPricingDiscount{},
	}
	if resolver.userGroup == "" {
		resolver.userGroup = "default"
	}
	if strings.TrimSpace(userID) == "" {
		return resolver, nil
	}
	items, err := repository.ListUserPricingDiscounts(strings.TrimSpace(userID))
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		if validPricingRatio(item.Ratio) {
			resolver.discounts[pricingSpecKey(item.Model, item.Modality, item.Operation, item.Unit, item.ResolutionTier)] = item
		}
	}
	return resolver, nil
}

func (resolver *PricingResolver) Resolve(request PricingRequest) (PricingResult, error) {
	request = normalizePricingRequest(request)
	if request.Model == "" || request.Modality == "" || request.Operation == "" || request.Unit == "" {
		return PricingResult{}, safeMessageError{message: "模型计费参数不完整"}
	}
	rule, ok := selectPricingRule(resolver.modelChannel.PricingRules, request)
	if !ok {
		return PricingResult{}, safeMessageError{message: "该模型或当前规格未设置价格"}
	}
	groupRatio, source := resolver.groupRatio()
	baseRatio := groupRatio
	var userSpecRatio *float64
	key := pricingSpecKey(rule.Model, rule.Modality, rule.Operation, rule.Unit, rule.ResolutionTier)
	if discount, exists := resolver.discounts[key]; exists && validPricingRatio(discount.Ratio) {
		baseRatio, source = discount.Ratio, PricingSourceUserSpec
		val := discount.Ratio
		userSpecRatio = &val
	}
	chRatio := resolver.ChannelRatioForModality(rule.Modality)
	effectiveRatio := roundPricingRatio(baseRatio * chRatio)
	var credits int
	if effectiveRatio <= 0 {
		effectiveRatio = 0
		credits = 0
	} else {
		credits = calculateRuleCredits(rule, request.Quantity, effectiveRatio)
		if rule.MinCredits > credits {
			credits = rule.MinCredits
		}
	}
	chRatioCopy := chRatio
	snapshot := model.PricingSnapshot{
		Model:           rule.Model,
		Modality:        rule.Modality,
		Operation:       rule.Operation,
		Unit:            rule.Unit,
		ResolutionTier:  rule.ResolutionTier,
		Quantity:        request.Quantity,
		BillingMode:     rule.BillingMode,
		RuleCredits:     rule.Credits,
		MinCredits:      rule.MinCredits,
		ModelRatio:      rule.ModelRatio,
		CompletionRatio: rule.CompletionRatio,
		RuleEnabled:     rule.Enabled,
		UserGroup:       resolver.userGroup,
		GroupRatio:      groupRatio,
		UserSpecRatio:   userSpecRatio,
		Channel:         string(resolver.channel),
		ChannelRatio:    &chRatioCopy,
		EffectiveRatio:  effectiveRatio,
		Source:          string(source),
		Credits:         credits,
	}
	return PricingResult{Credits: credits, EffectiveRatio: effectiveRatio, Source: source, Snapshot: snapshot}, nil
}

func (resolver *PricingResolver) Group() string {
	return resolver.userGroup
}

func (resolver *PricingResolver) BaseGroupRatio() float64 {
	ratio, _ := resolver.groupRatio()
	return ratio
}

func (resolver *PricingResolver) Channel() PricingChannel {
	return resolver.channel
}

func (resolver *PricingResolver) ChannelRatio() float64 {
	return resolver.channelRatio
}

func (resolver *PricingResolver) VideoChannelRatio() float64 {
	return resolver.videoChannelRatio
}

func (resolver *PricingResolver) ChannelRatioForModality(modality string) float64 {
	if normalizePricingToken(modality) == "video" {
		return resolver.videoChannelRatio
	}
	return resolver.channelRatio
}

func resolveChannelBillingRatios(api model.PublicAPISetting, user *model.User, channel PricingChannel) (float64, float64) {
	if channel == PricingChannelAPIKey {
		ratio := defaultChannelBillingRatio
		if api.APIKeyBillingRatio != nil {
			ratio = clampChannelBillingRatio(*api.APIKeyBillingRatio)
		}
		if user != nil && user.APIKeyBillingRatio != nil {
			ratio = clampChannelBillingRatio(*user.APIKeyBillingRatio)
		}
		return ratio, ratio
	}
	webRatio := defaultChannelBillingRatio
	if api.WebBillingRatio != nil {
		webRatio = clampChannelBillingRatio(*api.WebBillingRatio)
	}
	videoRatio := webRatio
	if api.WebVideoBillingRatio != nil {
		videoRatio = clampChannelBillingRatio(*api.WebVideoBillingRatio)
	}
	if user != nil && user.WebBillingRatio != nil {
		webRatio = clampChannelBillingRatio(*user.WebBillingRatio)
		videoRatio = webRatio
	}
	return webRatio, videoRatio
}

func roundPricingRatio(ratio float64) float64 {
	if math.IsNaN(ratio) || math.IsInf(ratio, 0) || ratio <= 0 {
		return 0
	}
	return math.Round(ratio*10000) / 10000
}

func clampChannelBillingRatio(ratio float64) float64 {
	if math.IsNaN(ratio) || math.IsInf(ratio, 0) || ratio < 0 {
		return 0
	}
	if ratio > maxChannelBillingRatio {
		return maxChannelBillingRatio
	}
	return roundPricingRatio(ratio)
}

func validateChannelBillingRatio(ratio float64, label string) (float64, error) {
	if math.IsNaN(ratio) || math.IsInf(ratio, 0) || ratio < 0 || ratio > maxChannelBillingRatio {
		return 0, safeMessageError{message: label + "必须在 0 到 10 之间（0 表示免费）"}
	}
	return roundPricingRatio(ratio), nil
}

func normalizePublicAPISetting(setting model.PublicAPISetting) model.PublicAPISetting {
	setting.KeyConcurrency = apiKeyConcurrency(setting)
	webConc := webConcurrency(setting)
	setting.WebConcurrency = &webConc
	apiEnabled := true
	if setting.APIKeyEnabled != nil {
		apiEnabled = *setting.APIKeyEnabled
	}
	setting.APIKeyEnabled = &apiEnabled
	webRatio := defaultChannelBillingRatio
	if setting.WebBillingRatio != nil {
		webRatio = clampChannelBillingRatio(*setting.WebBillingRatio)
	}
	setting.WebBillingRatio = &webRatio
	if setting.WebVideoBillingRatio != nil {
		videoRatio := clampChannelBillingRatio(*setting.WebVideoBillingRatio)
		setting.WebVideoBillingRatio = &videoRatio
	}
	apiKeyRatio := defaultChannelBillingRatio
	if setting.APIKeyBillingRatio != nil {
		apiKeyRatio = clampChannelBillingRatio(*setting.APIKeyBillingRatio)
	}
	setting.APIKeyBillingRatio = &apiKeyRatio
	return setting
}

// ResolveAll returns one quantity-one result for every enabled exact pricing specification.
func (resolver *PricingResolver) ResolveAll() ([]PricingResult, error) {
	results := make([]PricingResult, 0, len(resolver.modelChannel.PricingRules))
	seen := map[string]bool{}
	for _, rule := range resolver.modelChannel.PricingRules {
		if !rule.Enabled {
			continue
		}
		key := pricingSpecKey(rule.Model, rule.Modality, rule.Operation, rule.Unit, rule.ResolutionTier)
		if seen[key] {
			continue
		}
		seen[key] = true
		result, err := resolver.Resolve(PricingRequest{
			Model: rule.Model, Modality: rule.Modality, Operation: rule.Operation,
			Unit: rule.Unit, ResolutionTier: rule.ResolutionTier, Quantity: 1,
		})
		if err != nil {
			return nil, err
		}
		results = append(results, result)
	}
	sort.Slice(results, func(i, j int) bool {
		left, right := results[i].Snapshot, results[j].Snapshot
		return pricingSpecKey(left.Model, left.Modality, left.Operation, left.Unit, left.ResolutionTier) < pricingSpecKey(right.Model, right.Modality, right.Operation, right.Unit, right.ResolutionTier)
	})
	return results, nil
}

func (resolver *PricingResolver) groupRatio() (float64, PricingSource) {
	if resolver.userGroup != "default" {
		if ratio := resolver.modelChannel.GroupRatios[resolver.userGroup]; ratio > 0 {
			return ratio, PricingSourceGroup
		}
	}
	if ratio := resolver.modelChannel.GroupRatios["default"]; ratio > 0 {
		return ratio, PricingSourceDefault
	}
	return 1, PricingSourceDefault
}

func ListUserPricingDiscounts(userID string) ([]model.UserPricingDiscount, error) {
	if _, ok, err := repository.GetUserByID(strings.TrimSpace(userID)); err != nil {
		return nil, err
	} else if !ok {
		return nil, safeMessageError{message: "用户不存在"}
	}
	items, err := repository.ListUserPricingDiscounts(strings.TrimSpace(userID))
	if items == nil {
		items = []model.UserPricingDiscount{}
	}
	return items, err
}

func ReplaceUserPricingDiscounts(userID string, items []model.UserPricingDiscount) ([]model.UserPricingDiscount, error) {
	userID = strings.TrimSpace(userID)
	if len(items) > MaxUserPricingDiscounts {
		return nil, safeMessageError{message: "单个用户最多配置 500 条专属优惠"}
	}
	if _, ok, err := repository.GetUserByID(userID); err != nil {
		return nil, err
	} else if !ok {
		return nil, safeMessageError{message: "用户不存在"}
	}
	settings, err := repository.GetSettings()
	if err != nil {
		return nil, err
	}
	existing, err := repository.ListUserPricingDiscounts(userID)
	if err != nil {
		return nil, err
	}
	existingBySpec := make(map[string]model.UserPricingDiscount, len(existing))
	for _, item := range existing {
		existingBySpec[pricingSpecKey(item.Model, item.Modality, item.Operation, item.Unit, item.ResolutionTier)] = item
	}
	rules := normalizePublicSetting(settings.Public).ModelChannel.PricingRules
	normalized := make([]model.UserPricingDiscount, 0, len(items))
	seen := make(map[string]bool, len(items))
	timestamp := now()
	for _, item := range items {
		item.ID = newID("pricing-discount")
		item.UserID = userID
		item.Model = strings.TrimSpace(item.Model)
		item.Modality = normalizePricingToken(item.Modality)
		item.Operation = normalizePricingToken(item.Operation)
		item.Unit = normalizePricingToken(item.Unit)
		item.ResolutionTier = normalizeResolutionTier(item.ResolutionTier)
		item.Remark = strings.TrimSpace(item.Remark)
		if !validPricingRatio(item.Ratio) {
			return nil, safeMessageError{message: "专属优惠倍率必须大于 0 且不超过 1"}
		}
		if utf8.RuneCountInString(item.Remark) > 255 {
			return nil, safeMessageError{message: "专属优惠备注不能超过 255 个字符"}
		}
		key := pricingSpecKey(item.Model, item.Modality, item.Operation, item.Unit, item.ResolutionTier)
		if seen[key] {
			return nil, safeMessageError{message: "专属优惠包含重复规格"}
		}
		if !hasExactEnabledPricingRule(rules, item) {
			previous, exists := existingBySpec[key]
			if !exists || previous.Ratio != item.Ratio || previous.Remark != item.Remark {
				return nil, safeMessageError{message: "失效的专属优惠只能原样保留或删除"}
			}
		}
		seen[key] = true
		item.CreatedAt, item.UpdatedAt = timestamp, timestamp
		normalized = append(normalized, item)
	}
	return repository.ReplaceUserPricingDiscounts(userID, normalized)
}

func hasExactEnabledPricingRule(rules []model.PricingRule, item model.UserPricingDiscount) bool {
	key := pricingSpecKey(item.Model, item.Modality, item.Operation, item.Unit, item.ResolutionTier)
	for _, rule := range rules {
		if rule.Enabled && pricingSpecKey(rule.Model, rule.Modality, rule.Operation, rule.Unit, rule.ResolutionTier) == key {
			return true
		}
	}
	return false
}

func pricingSpecKey(modelName string, modality string, operation string, unit string, resolutionTier string) string {
	return strings.TrimSpace(modelName) + "\x00" + normalizePricingToken(modality) + "\x00" + normalizePricingToken(operation) + "\x00" + normalizePricingToken(unit) + "\x00" + normalizeResolutionTier(resolutionTier)
}

func validPricingRatio(ratio float64) bool {
	return ratio > 0 && ratio <= 1 && !math.IsNaN(ratio) && !math.IsInf(ratio, 0) && math.Abs(ratio*10000-math.Round(ratio*10000)) < 1e-9
}
