package proxypool

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/proxysession"
)

// ErrInvalidProxyURL indicates a malformed proxy URL configured on a provider client.
var ErrInvalidProxyURL = errors.New("invalid proxy URL")

// EgressConfig provides thread-safe proxy URL, residential assigner, session
// rotation, and explicit-proxy HTTP client construction shared by providers.
type EgressConfig struct {
	mu       sync.RWMutex
	proxy    string
	assigner Assigner
}

func NewEgressConfig(proxy string) EgressConfig {
	return EgressConfig{proxy: strings.TrimSpace(proxy)}
}

func (e *EgressConfig) SetProxy(proxy string) {
	if e == nil {
		return
	}
	e.mu.Lock()
	e.proxy = strings.TrimSpace(proxy)
	e.mu.Unlock()
}

func (e *EgressConfig) SetAssigner(assigner Assigner) {
	if e == nil {
		return
	}
	e.mu.Lock()
	e.assigner = assigner
	e.mu.Unlock()
}

func (e *EgressConfig) RotateProxySession(material string) {
	if e == nil {
		return
	}
	if assigner := e.assignerValue(); assigner != nil {
		assigner.Rotate(egressAccountKey(material))
	}
}

func (e *EgressConfig) EgressProxy(account string) string {
	if e == nil {
		return ""
	}
	if assigner := e.assignerValue(); assigner != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if raw, ok := assigner.Assign(ctx, egressAccountKey(account), ""); ok {
			return raw
		}
	}
	return e.proxyValue()
}

func (e *EgressConfig) NewHTTPClient(timeout time.Duration, account string) (*http.Client, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	// Provider pools opt into a proxy explicitly; do not silently inherit
	// HTTP(S)_PROXY from the host process when configured direct.
	transport.Proxy = nil
	if raw := e.EgressProxy(account); raw != "" {
		proxyURL, err := url.Parse(raw)
		if err != nil || proxyURL.Scheme == "" || proxyURL.Host == "" {
			return nil, ErrInvalidProxyURL
		}
		transport.Proxy = http.ProxyURL(proxyURL)
	}
	return &http.Client{
		Transport: transport,
		Timeout:   timeout,
		// Authenticated provider requests carry durable browser Cookies; never
		// let an upstream redirect replay credentials to another destination.
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}, nil
}

func (e *EgressConfig) proxyValue() string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.proxy
}

func (e *EgressConfig) assignerValue() Assigner {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.assigner
}

func egressAccountKey(material string) string {
	if key := proxysession.Key(material); key != "" {
		return key
	}
	return "shared"
}
