package proxypool

import (
	"io"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type trafficStageCounter struct {
	proxyRequests  atomic.Int64
	proxyTxBytes   atomic.Int64
	proxyRxBytes   atomic.Int64
	directRequests atomic.Int64
	directBytes    atomic.Int64
}

var (
	trafficStartedAt = time.Now().UTC()
	trafficCounters  sync.Map // key: provider + "|" + stage -> *trafficStageCounter
)

func trafficCounterFor(provider, stage string) *trafficStageCounter {
	provider = strings.ToLower(strings.TrimSpace(provider))
	stage = strings.ToLower(strings.TrimSpace(stage))
	if provider == "" {
		provider = "unknown"
	}
	if stage == "" {
		stage = "other"
	}
	key := provider + "|" + stage
	if v, ok := trafficCounters.Load(key); ok {
		return v.(*trafficStageCounter)
	}
	created := &trafficStageCounter{}
	actual, _ := trafficCounters.LoadOrStore(key, created)
	return actual.(*trafficStageCounter)
}

// RecordProxyTraffic records one proxied request/response byte volume for a provider stage.
func RecordProxyTraffic(provider, stage string, txBytes, rxBytes int64) {
	c := trafficCounterFor(provider, stage)
	c.proxyRequests.Add(1)
	if txBytes > 0 {
		c.proxyTxBytes.Add(txBytes)
	}
	if rxBytes > 0 {
		c.proxyRxBytes.Add(rxBytes)
	}
}

// RecordDirectSaved records bytes served directly (or from cache) instead of spending metered proxy traffic.
func RecordDirectSaved(provider, stage string, bytes int64) {
	c := trafficCounterFor(provider, stage)
	c.directRequests.Add(1)
	if bytes > 0 {
		c.directBytes.Add(bytes)
	}
}

type countingReadCloser struct {
	io.ReadCloser
	counter *trafficStageCounter
	direct  bool
}

func (c *countingReadCloser) Read(p []byte) (int, error) {
	n, err := c.ReadCloser.Read(p)
	if n > 0 {
		if c.direct {
			c.counter.directBytes.Add(int64(n))
		} else {
			c.counter.proxyRxBytes.Add(int64(n))
		}
	}
	return n, err
}

// WrapProxyReader streams r while counting every byte received through a metered proxy.
func WrapProxyReader(provider, stage string, r io.ReadCloser) io.ReadCloser {
	if r == nil {
		return nil
	}
	c := trafficCounterFor(provider, stage)
	c.proxyRequests.Add(1)
	return &countingReadCloser{ReadCloser: r, counter: c, direct: false}
}

// WrapDirectSavedReader streams r while counting every byte downloaded directly instead of via proxy.
func WrapDirectSavedReader(provider, stage string, r io.ReadCloser) io.ReadCloser {
	if r == nil {
		return nil
	}
	c := trafficCounterFor(provider, stage)
	c.directRequests.Add(1)
	return &countingReadCloser{ReadCloser: r, counter: c, direct: true}
}

// TrafficSnapshot returns in-memory proxy vs direct-saved byte totals since process start.
func TrafficSnapshot() map[string]any {
	type stageSnap struct {
		ProxyRequests  int64 `json:"proxy_requests"`
		ProxyTxBytes   int64 `json:"proxy_tx_bytes"`
		ProxyRxBytes   int64 `json:"proxy_rx_bytes"`
		ProxyBytes     int64 `json:"proxy_bytes"`
		DirectRequests int64 `json:"direct_requests"`
		DirectBytes    int64 `json:"direct_bytes"`
	}
	type providerSnap struct {
		Provider       string               `json:"provider"`
		ProxyRequests  int64                `json:"proxy_requests"`
		ProxyTxBytes   int64                `json:"proxy_tx_bytes"`
		ProxyRxBytes   int64                `json:"proxy_rx_bytes"`
		ProxyBytes     int64                `json:"proxy_bytes"`
		DirectRequests int64                `json:"direct_requests"`
		DirectBytes    int64                `json:"direct_bytes"`
		Stages         map[string]stageSnap `json:"stages"`
	}

	byProvider := map[string]*providerSnap{}
	var totalProxy, totalTx, totalRx, totalProxyReqs, totalDirectBytes, totalDirectReqs int64

	trafficCounters.Range(func(k, v any) bool {
		key, _ := k.(string)
		counter, _ := v.(*trafficStageCounter)
		if counter == nil {
			return true
		}
		provider, stage, ok := strings.Cut(key, "|")
		if !ok {
			return true
		}
		pReqs := counter.proxyRequests.Load()
		pTx := counter.proxyTxBytes.Load()
		pRx := counter.proxyRxBytes.Load()
		dReqs := counter.directRequests.Load()
		dBytes := counter.directBytes.Load()
		pBytes := pTx + pRx

		ps := byProvider[provider]
		if ps == nil {
			ps = &providerSnap{Provider: provider, Stages: map[string]stageSnap{}}
			byProvider[provider] = ps
		}
		ps.ProxyRequests += pReqs
		ps.ProxyTxBytes += pTx
		ps.ProxyRxBytes += pRx
		ps.ProxyBytes += pBytes
		ps.DirectRequests += dReqs
		ps.DirectBytes += dBytes
		ps.Stages[stage] = stageSnap{
			ProxyRequests:  pReqs,
			ProxyTxBytes:   pTx,
			ProxyRxBytes:   pRx,
			ProxyBytes:     pBytes,
			DirectRequests: dReqs,
			DirectBytes:    dBytes,
		}

		totalProxyReqs += pReqs
		totalTx += pTx
		totalRx += pRx
		totalProxy += pBytes
		totalDirectReqs += dReqs
		totalDirectBytes += dBytes
		return true
	})

	providers := make([]*providerSnap, 0, len(byProvider))
	for _, ps := range byProvider {
		providers = append(providers, ps)
	}
	sort.Slice(providers, func(i, j int) bool {
		if providers[i].ProxyBytes != providers[j].ProxyBytes {
			return providers[i].ProxyBytes > providers[j].ProxyBytes
		}
		return providers[i].Provider < providers[j].Provider
	})

	return map[string]any{
		"started_at":         trafficStartedAt.Format(time.RFC3339),
		"proxy_requests":     totalProxyReqs,
		"proxy_tx_bytes":     totalTx,
		"proxy_rx_bytes":     totalRx,
		"proxy_bytes":        totalProxy,
		"direct_requests":    totalDirectReqs,
		"direct_saved_bytes": totalDirectBytes,
		"providers":          providers,
	}
}
