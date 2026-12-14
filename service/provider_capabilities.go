package service

import (
	"sort"

	"github.com/yypyyd/infinite-canvas/gateway"
	"github.com/yypyyd/infinite-canvas/model"
)

// ProviderModelCapability is one logical model as declared by a single builtin
// provider route (not the accidental union across chatgpt/adobe/byteplus).
type ProviderModelCapability struct {
	Provider        string   `json:"provider"`
	Model           string   `json:"model"`
	Modality        string   `json:"modality"`
	Operations      []string `json:"operations,omitempty"`
	AspectRatios    []string `json:"aspectRatios,omitempty"`
	ResolutionTiers []string `json:"resolutionTiers,omitempty"`
	Durations       []int    `json:"durations,omitempty"`
	Priority        int      `json:"priority"`
}

// ListProviderModelCapabilities returns per-provider declarations for enabled
// builtin supplies. Callers that clamp UI or validate modality must prefer
// these over a flat union of every route serving the same logical model.
func ListProviderModelCapabilities(private model.PrivateSetting) []ProviderModelCapability {
	channels := builtinProviderChannels(private)
	out := make([]ProviderModelCapability, 0)
	for _, channel := range channels {
		provider := BuiltinProviderOf(channel)
		if provider == "" {
			continue
		}
		for _, cm := range channel.Models {
			out = append(out, ProviderModelCapability{
				Provider:        provider,
				Model:           cm.Model,
				Modality:        cm.Modality,
				Operations:      append([]string(nil), cm.Operations...),
				AspectRatios:    append([]string(nil), cm.AspectRatios...),
				ResolutionTiers: append([]string(nil), cm.ResolutionTiers...),
				Durations:       append([]int(nil), cm.Durations...),
				Priority:        channel.Priority,
			})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Priority != out[j].Priority {
			return out[i].Priority > out[j].Priority
		}
		if out[i].Model != out[j].Model {
			return out[i].Model < out[j].Model
		}
		return out[i].Provider < out[j].Provider
	})
	return out
}

// poolModelToChannelModelForProvider scopes a pool model to one provider's
// route capabilities. Empty Routes keeps the logical-model union (test stubs
// and legacy rows without route summaries).
func poolModelToChannelModelForProvider(item gateway.PoolModel, provider string) model.ChannelModel {
	cm := poolModelToChannelModel(item)
	provider = normalizeBuiltinProvider(provider)
	if provider == "adobe" && item.ID == "gpt-image-2" {
		cm.QualityLevels = []string{"low", "medium"}
	}
	if provider == "" || len(item.Routes) == 0 {
		return cm
	}
	var matched *gateway.PoolRoute
	for i := range item.Routes {
		if normalizeBuiltinProvider(item.Routes[i].Provider) == provider {
			matched = &item.Routes[i]
			break
		}
	}
	if matched == nil {
		return cm
	}
	if len(matched.Operations) > 0 {
		cm.Operations = append([]string(nil), matched.Operations...)
	}
	if len(matched.ResolutionTiers) > 0 {
		cm.ResolutionTiers = append([]string(nil), matched.ResolutionTiers...)
	}
	// Nano Banana 2 accepts fewer references on Flow than on BytePlus.
	if matched.MaxReferenceImages > 0 || provider == "googleflow" {
		cm.MaxReferenceImages = matched.MaxReferenceImages
	}
	cm.Backgrounds = append([]string(nil), matched.Backgrounds...)
	cm.OutputFormats = append([]string(nil), matched.OutputFormats...)
	return cm
}
