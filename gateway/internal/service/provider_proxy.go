package service

import (
	"context"
	"strings"

	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/adobe"
	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/byteplus"
	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/chatgpt"
	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/grok"
	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/muse"
	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/proxypool"
)

const (
	settingProxyURL        = "proxy.url"
	settingExtractAPI      = "proxy.extract_api"
	settingProviderProxyNS = "proxy."
)

// extractManager is the process-wide residential lease table. Configure is
// idempotent: unchanged extract APIs keep in-memory assignments.
var extractManager = proxypool.NewManager()

// providerProxySnapshot is one read of the administrator residential routes.
type providerProxySnapshot struct {
	Default           string
	ByProvider        map[string]string
	Stored            map[string]string
	DefaultExtract    string
	ExtractByProvider map[string]string
	ExtractStored     map[string]string
	AssetByProvider   map[string]string
}

func providerProxySettingKey(pool string) string {
	return settingProviderProxyNS + strings.ToLower(strings.TrimSpace(pool)) + ".url"
}

func providerExtractSettingKey(pool string) string {
	return settingProviderProxyNS + strings.ToLower(strings.TrimSpace(pool)) + ".extract_api"
}

func providerAssetProxySettingKey(pool string) string {
	return settingProviderProxyNS + strings.ToLower(strings.TrimSpace(pool)) + ".asset_url"
}

func proxyAwareProviders() []string {
	return []string{"chatgpt", "grok", "adobe", "byteplus", "muse"}
}

// inheritDefaultProxy reports whether an empty per-channel URL should fall back
// to proxy.url. Adobe and BytePlus stay direct unless their own URL is set.
func inheritDefaultProxy(pool string) bool {
	switch strings.ToLower(strings.TrimSpace(pool)) {
	case "chatgpt", "grok":
		return true
	default:
		return false
	}
}

func inheritDefaultExtract(pool string) bool {
	return inheritDefaultProxy(pool)
}

func resolveProviderProxy(pool, stored, fallback string) string {
	stored = strings.TrimSpace(stored)
	if stored != "" {
		return stored
	}
	if inheritDefaultProxy(pool) {
		return strings.TrimSpace(fallback)
	}
	return ""
}

func resolveProviderExtract(pool, stored, fallback string) string {
	stored = strings.TrimSpace(stored)
	if stored != "" {
		return stored
	}
	if inheritDefaultExtract(pool) {
		return strings.TrimSpace(fallback)
	}
	return ""
}

func loadProviderProxies(ctx context.Context, settings settingValueReader) (providerProxySnapshot, error) {
	snap := providerProxySnapshot{
		ByProvider:        map[string]string{},
		Stored:            map[string]string{},
		ExtractByProvider: map[string]string{},
		ExtractStored:     map[string]string{},
		AssetByProvider:   map[string]string{},
	}
	if settings == nil {
		return snap, nil
	}
	providers := proxyAwareProviders()
	keys := make([]string, 0, 2+len(providers)*3)
	keys = append(keys, settingProxyURL, settingExtractAPI)
	for _, pool := range providers {
		keys = append(keys, providerProxySettingKey(pool), providerExtractSettingKey(pool), providerAssetProxySettingKey(pool))
	}
	var values map[string]string
	if batch, ok := settings.(interface {
		GetValues(context.Context, []string) (map[string]string, error)
	}); ok {
		var err error
		values, err = batch.GetValues(ctx, keys)
		if err != nil {
			return snap, err
		}
	} else {
		values = make(map[string]string, len(keys))
		for _, key := range keys {
			v, err := settings.GetValue(ctx, key)
			if err != nil {
				return snap, err
			}
			values[key] = v
		}
	}
	snap.Default = strings.TrimSpace(values[settingProxyURL])
	snap.DefaultExtract = strings.TrimSpace(values[settingExtractAPI])
	for _, pool := range providers {
		raw := strings.TrimSpace(values[providerProxySettingKey(pool)])
		snap.Stored[pool] = raw
		snap.ByProvider[pool] = resolveProviderProxy(pool, raw, snap.Default)
		extract := strings.TrimSpace(values[providerExtractSettingKey(pool)])
		snap.ExtractStored[pool] = extract
		snap.ExtractByProvider[pool] = resolveProviderExtract(pool, extract, snap.DefaultExtract)
		snap.AssetByProvider[pool] = strings.TrimSpace(values[providerAssetProxySettingKey(pool)])
	}
	return snap, nil
}

func assignProviderProxies(snap providerProxySnapshot, chatgptClient *chatgpt.Client, grokClient *grok.Client, adobeClient *adobe.Client, byteplusClient *byteplus.Client, museClient *muse.Client) {
	for _, pool := range proxyAwareProviders() {
		extractManager.Configure(pool, snap.ExtractByProvider[pool])
	}
	if chatgptClient != nil {
		chatgptClient.SetProxy(snap.ByProvider["chatgpt"])
		chatgptClient.SetAssetProxy(snap.AssetByProvider["chatgpt"])
		chatgptClient.SetAssigner(extractManager.Bind("chatgpt"))
	}
	if grokClient != nil {
		grokClient.SetProxy(snap.ByProvider["grok"])
		grokClient.SetAssigner(extractManager.Bind("grok"))
	}

	if adobeClient != nil {
		adobeClient.SetProxy(snap.ByProvider["adobe"])
		adobeClient.SetAssigner(extractManager.Bind("adobe"))
	}
	if byteplusClient != nil {
		byteplusClient.SetProxy(snap.ByProvider["byteplus"])
		byteplusClient.SetAssigner(extractManager.Bind("byteplus"))
	}
	if museClient != nil {
		museClient.SetProxy(snap.ByProvider["muse"])
		museClient.SetAssigner(extractManager.Bind("muse"))
	}
}
