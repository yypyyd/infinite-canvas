package service

import (
	"testing"

	"github.com/yypyyd/infinite-canvas/gateway"
	"github.com/yypyyd/infinite-canvas/model"
)

func TestGoogleFlowOptInAndLimits(t *testing.T) {
	for _, private := range []model.PrivateSetting{{}, {BuiltinProviders: []model.BuiltinProviderSource{{Provider: "byteplus"}}}} {
		providers := migrateBuiltinProviders(private)
		source := builtinProviderSourceMap(providers)["googleflow"]
		if source.Enabled == nil || *source.Enabled {
			t.Fatal("Google Flow should start disabled")
		}
		on := true
		providers = patchOneBuiltinProvider(providers, ModelSourcePatch{Provider: "googleflow", Enabled: &on})
		if !*builtinProviderSourceMap(providers)["googleflow"].Enabled {
			t.Fatal("Google Flow should follow the administrator switch")
		}
	}

	item := gateway.PoolModel{
		ID: "nano-banana-2", Modality: "image", MaxReferenceImages: 14, ResolutionTiers: []string{"1K", "2K", "4K"},
		Routes: []gateway.PoolRoute{
			{Provider: "byteplus", MaxReferenceImages: 14, ResolutionTiers: []string{"1K", "2K", "4K"}},
			{Provider: "googleflow", MaxReferenceImages: 10, ResolutionTiers: []string{"1K"}},
		},
	}
	flow := poolModelToChannelModelForProvider(item, "googleflow")
	other := poolModelToChannelModelForProvider(item, "byteplus")
	if flow.MaxReferenceImages != 10 || len(flow.ResolutionTiers) != 1 || other.MaxReferenceImages != 14 || len(other.ResolutionTiers) != 3 {
		t.Fatal("provider-specific limits were merged")
	}
}
