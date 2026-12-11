package service

import (
	"testing"

	"github.com/yypyyd/infinite-canvas/model"
	"pgregory.net/rapid"
)

func TestPropertyPublicModelsClampedToEnabledChannelsAndRepairedDefaults(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		catalog := []struct {
			id       string
			modality string
		}{
			{"gpt-image-2.6", "image"},
			{"muse-image", "image"},
			{"kling-4.0", "video"},
			{"muse-video", "video"},
			{"gpt-6", "text"},
			{"gpt-6-t-mini", "text"},
		}

		var channels []model.ModelChannel
		enabledSet := map[string]bool{}
		for i, item := range catalog {
			chEnabled := rapid.Bool().Draw(rt, "chEnabled_"+item.id)
			modelDisabled := rapid.Bool().Draw(rt, "modelDisabled_"+item.id)
			channels = append(channels, model.ModelChannel{
				ID:      "ch-" + item.id,
				Name:    "ch-" + item.id,
				BaseURL: "https://example.invalid/v1",
				APIKey:  "sk-test",
				Enabled: chEnabled,
				Weight:  i + 1,
				Models: []model.ChannelModel{{
					Model:         item.id,
					UpstreamModel: item.id,
					Modality:      item.modality,
					Disabled:      modelDisabled,
				}},
			})
			if chEnabled && !modelDisabled {
				enabledSet[item.id] = true
			}
		}
		if len(enabledSet) == 0 {
			// Ensure at least one enabled model so clamping applies.
			channels[0].Enabled = true
			channels[0].Models[0].Disabled = false
			enabledSet[catalog[0].id] = true
		}

		var defs []model.ModelDefinition
		managedEnabled := map[string]bool{}
		for _, item := range catalog {
			on := rapid.Bool().Draw(rt, "managed_"+item.id)
			defs = append(defs, model.ModelDefinition{
				ID:       item.id,
				Name:     item.id,
				Modality: item.modality,
				Enabled:  on,
			})
			if on {
				managedEnabled[item.id] = true
			}
		}

		public := model.PublicSetting{
			ModelChannel: model.PublicModelChannelSetting{
				Models:            defs,
				AvailableModels:   []string{"stale-disabled-model", "gpt-image-2.6"},
				DefaultImageModel: "stale-image-model",
				DefaultVideoModel: "stale-video-model",
				DefaultTextModel:  "stale-text-model",
				DefaultModel:      "stale-text-model",
			},
		}

		got := restrictPublicModelsToEnabledChannels(public, channels)
		for _, id := range got.ModelChannel.AvailableModels {
			if !enabledSet[id] {
				rt.Fatalf("disabled channel model %q leaked into AvailableModels: %v", id, got.ModelChannel.AvailableModels)
			}
			if len(managedEnabled) > 0 && !managedEnabled[id] {
				rt.Fatalf("disabled managed model %q leaked into AvailableModels: %v", id, got.ModelChannel.AvailableModels)
			}
		}

		// PublicAPIModels must only expose non-text models that are both enabled and available.
		apiModels := publicAPIModels(got.ModelChannel)
		availSet := map[string]bool{}
		for _, id := range got.ModelChannel.AvailableModels {
			availSet[id] = true
		}
		for _, apiModel := range apiModels {
			if apiModel.Modality == "text" {
				rt.Fatalf("text model %q leaked into PublicAPIModels", apiModel.ID)
			}
			if !availSet[apiModel.ID] || !enabledSet[apiModel.ID] {
				rt.Fatalf("unavailable model %q leaked into PublicAPIModels", apiModel.ID)
			}
		}
	})
}
