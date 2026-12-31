package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/gif"
	"image/png"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yypyyd/infinite-canvas/gateway/internal/config"
	"github.com/yypyyd/infinite-canvas/gateway/internal/model"
	"github.com/yypyyd/infinite-canvas/gateway/internal/netguard"
	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/adobe"
	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/byteplus"
	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/chatgpt"
	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/grok"
	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/muse"
	"github.com/yypyyd/infinite-canvas/gateway/internal/repo"
	"github.com/yypyyd/infinite-canvas/gateway/internal/storage"
	"github.com/yypyyd/infinite-canvas/internal/errtext"

	"gorm.io/gorm"
)

var (
	ErrMissingAPIKey     = errors.New("missing api key")
	ErrInvalidAPIKey     = errors.New("invalid api key")
	ErrUnknownModel      = errors.New("unknown model")
	ErrUnsupportedParams = errors.New("unsupported or unpriced parameters for this model")
	ErrBannedPrompt      = errors.New("prompt contains banned content")
	ErrInsufficientFunds = errors.New("insufficient credits")
	ErrGenerationPending = errors.New("generation executor not implemented yet")
	// ErrGenerationAccepted means a synchronous image request has durable state
	// and must be continued through its poll URL. HTTP handlers map the attached
	// task payload to 202 instead of holding the connection past proxy timeouts.
	ErrGenerationAccepted = errors.New("image generation accepted; poll the task URL")
	ErrProviderAuth       = errors.New("provider token invalid or expired")
	ErrNoProviderAccount  = errors.New("no provider account available, please ask an admin to configure one")
	// ErrProviderDisabled means every provider capable of serving the request
	// has been switched off by an administrator. It is distinct from
	// ErrUnsupportedParams: the parameters are valid, the pools are just closed.
	ErrProviderDisabled       = errors.New("all providers for this model are disabled by the administrator")
	ErrProviderQuota          = errors.New("provider quota exhausted")
	ErrProviderTemporary      = errors.New("provider temporary unavailable")
	ErrProviderExecution      = errors.New("provider request failed")
	ErrProviderUnsupported    = errors.New("provider not implemented")
	ErrReferenceTooLarge      = errors.New("reference image too large")
	ErrReferenceVideoTooLarge = errors.New("reference video too large")
	ErrReferenceAudioTooLarge = errors.New("reference audio too large")
	// Alias the provider sentinel so HTTP handlers can classify a request-level
	// moderation refusal without importing Adobe internals.
	ErrContentRejected = adobe.ErrContentRejected
	// ErrConcurrencyFull — every eligible account remained at its configured
	// concurrency limit after the bounded provider queue wait.
	ErrConcurrencyFull = errors.New("all accounts are at their concurrency limit, please try again shortly")
	// ErrUserConcurrencyFull — the caller already has their concurrency-group's max
	// generations in flight (画图台 + API key combined). 0 = unlimited.
	ErrUserConcurrencyFull = errors.New("too many generations in progress, please wait for one to finish")
	// ErrVideoJobNotFound / ErrVideoNotReady — /v1/videos async job lookups.
	ErrVideoJobNotFound    = errors.New("video job not found")
	ErrVideoNotReady       = errors.New("video is not ready yet")
	ErrImageTaskNotFound   = errors.New("image task not found")
	ErrIdempotencyConflict = errors.New("idempotency key was already used with a different request")
	// A provider account can be unable to fund one expensive request while still
	// remaining valid for cheaper work. It participates in quota failover but
	// must not be moved to the pool-wide quota state.
	errAccountTaskQuota = errors.New("provider account balance below current task cost")
	// Private scheduler markers: the provider's exact terminal beta verdict may
	// switch accounts only after live probes verify that it consumed no points,
	// and the bounded distinct-account retry chain must never fan out to another
	// route.
	errBytePlusRetryVerified        = errors.New("byteplus beta failure verified uncharged")
	errBytePlusRetryBudgetExhausted = errors.New("byteplus beta account retry budget exhausted")
)

// maxReferenceImageBytes bounds a single decoded reference image. 20 MB
// comfortably covers real photos/screenshots; anything larger is almost
// certainly abuse or a mistake. Mirrors Python core/refs.py.
const (
	maxReferenceImageBytes = 20 * 1024 * 1024
	maxReferenceVideoBytes = 200 * 1024 * 1024
	maxReferenceAudioBytes = 50 * 1024 * 1024
	videoGenerationTimeout = 35 * time.Minute
)

type V1Service struct {
	cfg      *config.Config
	models   *repo.ModelRepository
	events   *repo.EventRepository
	tokens   *repo.TokenRepository
	settings *repo.SiteSettingRepository
	adobe    *adobe.Client
	byteplus *byteplus.Client
	chatgpt  *chatgpt.Client

	grok *grok.Client
	muse *muse.Client

	store   *storage.Client
	proxyMu sync.RWMutex
	proxies providerProxySnapshot
	// refresh re-mints an Adobe access token from its cookie when a request hits a
	// 401 mid-flight (set via SetRefresh — wired after construction to avoid an
	// init cycle). nil for deployments without cookie refresh.
	refresh *RefreshProfileService
	// banned is the admin-managed prompt blocklist (set via SetBannedWords).
	// nil disables the check.
	banned *repo.BannedWordRepository

	// tokenCursors holds one strict round-robin cursor per pool (key: pool name,
	// value: *uint64). Each pick advances the pool's cursor by one so accounts
	// are used in a fixed, even rotation (acct1→acct2→acct3→acct1…) independent
	// of fails/last_used. The cursor distributes equivalent candidates, while
	// the atomic Redis gate remains the final authority for admission. This
	// counter is the fallback for missing/unreachable Redis — see nextCursor.
	tokenCursors sync.Map
	// acctCooldowns holds "pool:accountID" → time.Time until which an account that
	// just failed upstream is demoted to the back of its pool's rotation, so the
	// next request prefers a different account instead of immediately retrying the
	// one that just failed. Nothing is ever removed from the rotation.
	acctCooldowns sync.Map

	// grokBuildLocks serializes SSO->Build conversion/refresh per account. OAuth
	// refresh tokens may rotate, so concurrent first-use requests must not persist
	// different generations of the same credential.
	grokBuildLocks sync.Map
	// imageJobs coalesces opt-in async image requests by (user, idempotency key).
	// A short retention window lets polling observe validation/provider failures
	// that happened before an event row could be created.
	imageJobs sync.Map
	// imageRecoveries coalesces post-restart/post-timeout polling of one durable
	// BytePlus task. The recovery path only resumes an accepted task id; it never
	// replays create_task.
	imageRecoveries sync.Map
	// videoRecoveries provides the same single-flight guarantee for accepted
	// video tasks. Recovery only polls a durable upstream handle; it never
	// resubmits the generation prompt.
	videoRecoveries sync.Map

	// inflight maps an in-progress event ID → the cancel func of its generation
	// work context, so the maintenance sweep can stop a stuck generation the
	// moment it abandons the row (instead of letting an orphaned goroutine run on
	// for minutes and surface a late "success" on an already-abandoned event).
	inflight *InflightRegistry

	// conc is the Redis-backed concurrency limiter for BOTH the per-account
	// upstream gate (1+ jobs per account) and the per-user gate (画图台 + API key,
	// capped by the user's concurrency group). Bounded gates fail closed.
	conc *ConcurrencyService
}

// acctAcquire takes one per-account upstream slot (capped at max; 0/1 = single),
// tagged with the generation's eventID (unique per job; a generation only ever
// holds one slot on a given account at a time, so failover reuses it cleanly).
func (s *V1Service) acctAcquire(ctx context.Context, accountID, eventID string, max int) (bool, error) {
	if max < 1 {
		max = 1
	}
	return s.conc.Acquire(ctx, "conc:a:"+accountID, max, eventID)
}

func (s *V1Service) acctRelease(ctx context.Context, accountID, eventID string) {
	s.conc.Release(ctx, "conc:a:"+accountID, eventID)
}

// credentialAcquire takes one per-key generation slot. A zero limit is
// intentionally unlimited.
func (s *V1Service) credentialAcquire(ctx context.Context, principal *APIPrincipal, token string) (bool, error) {
	if principal == nil || principal.Credential == nil {
		return true, nil
	}
	return s.conc.Acquire(ctx, "conc:k:"+principal.Credential.ID, principal.Credential.ConcurrencyLimit, token)
}

func (s *V1Service) credentialRelease(ctx context.Context, credentialID, token string) {
	s.conc.Release(ctx, "conc:k:"+credentialID, token)
}

// InflightRegistry tracks the cancel func of every in-progress generation by
// event ID. The generation registers on start and removes on finish; the
// maintenance sweep calls Cancel when it gives up on (abandons) an event.
type InflightRegistry struct {
	m sync.Map // eventID -> context.CancelFunc
}

func (r *InflightRegistry) Add(eventID string, cancel context.CancelFunc) {
	if eventID != "" {
		r.m.Store(eventID, cancel)
	}
}

// Done deregisters an event (called on normal completion).
func (r *InflightRegistry) Done(eventID string) { r.m.Delete(eventID) }

// Cancel stops an in-flight generation by event ID. Returns true if one was
// running and got cancelled. No-op (false) if it already finished.
func (r *InflightRegistry) Cancel(eventID string) bool {
	if v, ok := r.m.LoadAndDelete(eventID); ok {
		v.(context.CancelFunc)()
		return true
	}
	return false
}

// Active reports whether a generation is still registered (running) for the
// event, without cancelling it. Lets the maintenance sweep tell a live long
// render apart from a process-restart orphan.
func (r *InflightRegistry) Active(eventID string) bool {
	_, ok := r.m.Load(eventID)
	return ok
}

type APIPrincipal struct {
	Credential *model.APICredential
	TokenType  string
}

func (p *APIPrincipal) ID() string {
	if p == nil || p.Credential == nil {
		return ""
	}
	return p.Credential.ID
}

type V1ImageRequest struct {
	Model     string
	Prompt    string
	RequestID string
	Size      string
	// Quality is OpenAI's image quality (low|medium|high|auto). Providers that
	// expose it independently from image dimensions receive it unchanged.
	Quality string
	// Background ("transparent") and OutputFormat ("gif") are only served by
	// routes that declare them; any other explicit value is rejected instead of
	// being silently ignored.
	Background   string
	OutputFormat string
	// ResponseFormat controls the OpenAI-compatible API response. Empty defaults
	// to url for low-copy relay; b64_json is available when explicitly requested.
	ResponseFormat  string
	AspectRatio     string
	Resolution      string
	N               int
	ReferenceImages []string
	// ReferenceGrid is the legacy request flag for local face swapping. Adobe
	// references are processed automatically; the flag enables it for other
	// providers too.
	ReferenceGrid bool
	// DeAI applies 去AI特征 post-processing (crop / noise / tone jitter +
	// re-encode) to the output and charges the per-tier surcharge on top of
	// the model price. Playground-only; the /v1 OpenAI path never sets it.
	DeAI bool
	// BaseURL is the scheme+host of the inbound request (e.g. "https://host"),
	// used to build absolute, directly-downloadable output URLs. Empty falls
	// back to a relative "/images/..." path.
	BaseURL string
	// AccountID pins the generation to one specific provider account (admin
	// account-test). Empty keeps the normal pool selection with failover.
	AccountID string
}

const asyncImageJobRetention = 10 * time.Minute

type asyncImageJob struct {
	done        chan struct{}
	fingerprint string
	response    map[string]any
	err         error
}

func newAsyncImageJob(fingerprint string) *asyncImageJob {
	return &asyncImageJob{done: make(chan struct{}), fingerprint: fingerprint}
}

func (j *asyncImageJob) complete(response map[string]any, err error) {
	j.response = response
	j.err = err
	close(j.done)
}

// V1ChatResponse is a validated upstream chat-completions response. Body is
// intentionally streamed; closing it finalizes accounting and releases both
// the user and provider-account concurrency slots.
type V1ChatResponse struct {
	Header http.Header
	Body   io.ReadCloser
	Stream bool
}

type chatAccountingBody struct {
	inner     io.ReadCloser
	stream    bool
	tail      string
	sawDone   bool
	completed bool
	once      sync.Once
	finish    func(success bool, reason string, upstreamFailure bool)
}

func (b *chatAccountingBody) Read(p []byte) (int, error) {
	n, err := b.inner.Read(p)
	if n > 0 && b.stream {
		b.tail += string(p[:n])
		if strings.Contains(b.tail, "data: [DONE]") || strings.Contains(b.tail, "data:[DONE]") {
			b.sawDone = true
		}
		if len(b.tail) > 128 {
			b.tail = b.tail[len(b.tail)-128:]
		}
	}
	if errors.Is(err, io.EOF) {
		b.completed = true
		if !b.stream || b.sawDone {
			b.once.Do(func() { b.finish(true, "", false) })
		} else {
			b.once.Do(func() { b.finish(false, "upstream stream ended without [DONE]", true) })
		}
	} else if err != nil {
		b.once.Do(func() { b.finish(false, "upstream stream read failed", true) })
	}
	return n, err
}

func (b *chatAccountingBody) Close() error {
	err := b.inner.Close()
	if !b.completed {
		b.once.Do(func() { b.finish(false, "client disconnected before completion", false) })
	}
	return err
}

func normalizeImageResponseFormat(value string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "url":
		return "url", nil
	case "b64_json":
		return "b64_json", nil
	default:
		return "", invalidParameter("response_format", "response_format must be b64_json or url.", "b64_json", "url")
	}
}

type V1VideoRequest struct {
	Model           string
	Prompt          string
	RequestID       string
	Duration        string
	AspectRatio     string
	Resolution      string
	ReferenceImages []string
	ReferenceMode   string
	Keyframes       []string
	ReferenceGrid   bool
	ReferenceVideos []MediaReference
	ReferenceAudios []MediaReference
	GenerateAudio   bool
	// BaseURL — see V1ImageRequest.BaseURL.
	BaseURL string
	// AccountID — see V1ImageRequest.AccountID.
	AccountID string
}

// MediaReference owns the uploaded bytes so asynchronous /v1/videos jobs do not
// retain multipart file handles after the HTTP request has returned.
type MediaReference struct {
	Data        []byte
	ContentType string
	Filename    string
}

func NewV1Service(cfg *config.Config, models *repo.ModelRepository, events *repo.EventRepository, tokens *repo.TokenRepository, settings *repo.SiteSettingRepository, conc *ConcurrencyService, adobeClient *adobe.Client, bytePlusClient *byteplus.Client, chatGPTClient *chatgpt.Client, grokClient *grok.Client, museClient *muse.Client, store *storage.Client) *V1Service {
	service := &V1Service{
		cfg:      cfg,
		models:   models,
		events:   events,
		tokens:   tokens,
		settings: settings,
		conc:     conc,
		adobe:    adobeClient,
		byteplus: bytePlusClient,
		chatgpt:  chatGPTClient,

		grok: grokClient,
		muse: museClient,

		store:    store,
		inflight: &InflightRegistry{},
	}
	if settings != nil {
		if snap, err := loadProviderProxies(context.Background(), settings); err == nil {
			service.proxies = snap
			service.applyProviderProxySnapshot(snap)
		}
	}
	return service
}

// Inflight exposes the registry so the maintenance sweep can cancel a stuck
// generation when it abandons that event.
func (s *V1Service) Inflight() *InflightRegistry { return s.inflight }

// SetRefresh wires the Adobe cookie-refresh service in after construction
// (RefreshProfileService is built later in bootstrap, so it can't be a ctor arg
// without reordering). Enables refresh-then-retry on a mid-request 401.
func (s *V1Service) SetRefresh(r *RefreshProfileService) { s.refresh = r }

// SetBannedWords wires the prompt blocklist in after construction.
func (s *V1Service) SetBannedWords(r *repo.BannedWordRepository) { s.banned = r }

// applyGlobalProxy snapshots each channel's residential route onto its client.
// Extract APIs, when set, batch-lease dedicated exits per account. ChatGPT /
// Grok / Oreate still fall back to proxy.url when extract fails or is
// empty. Adobe and BytePlus stay direct unless their own extract API or URL is set.
func (s *V1Service) applyGlobalProxy(ctx context.Context) string {
	snap, err := loadProviderProxies(ctx, s.settings)
	if err != nil {
		s.proxyMu.RLock()
		snap = s.proxies
		s.proxyMu.RUnlock()
		s.applyProviderProxySnapshot(snap)
		return snap.Default
	}
	s.proxyMu.Lock()
	s.proxies = snap
	s.proxyMu.Unlock()
	s.applyProviderProxySnapshot(snap)
	return snap.Default
}

func (s *V1Service) applyProviderProxySnapshot(snap providerProxySnapshot) {
	assignProviderProxies(snap, s.chatgpt, s.grok, s.adobe, s.byteplus, s.muse)
}

func globalProxyHTTPClient(proxyRaw string, timeout time.Duration) (*http.Client, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	// Explicitly disable ProxyFromEnvironment. Only the persisted administrator
	// setting controls account egress; empty means local direct.
	transport.Proxy = nil
	proxyRaw = strings.TrimSpace(proxyRaw)
	if proxyRaw != "" {
		proxyURL, err := url.Parse(proxyRaw)
		if err != nil || proxyURL.Host == "" {
			return nil, errors.New("invalid global proxy configuration")
		}
		switch strings.ToLower(proxyURL.Scheme) {
		case "http", "https", "socks5", "socks5h":
		default:
			return nil, errors.New("unsupported global proxy scheme")
		}
		transport.Proxy = http.ProxyURL(proxyURL)
	}
	return &http.Client{Transport: transport, Timeout: timeout}, nil
}

// checkBannedPrompt rejects the request when the prompt contains any banned
// word (case-insensitive substring). A hit bumps the word's counter and the
// user's 违禁词触发次数 before rejecting.
func (s *V1Service) checkBannedPrompt(ctx context.Context, principal *APIPrincipal, prompt string) error {
	if s.banned == nil || strings.TrimSpace(prompt) == "" {
		return nil
	}
	words, err := s.banned.List(ctx)
	if err != nil || len(words) == 0 {
		return nil
	}
	lower := strings.ToLower(prompt)
	for _, w := range words {
		term := strings.ToLower(strings.TrimSpace(w.Word))
		if term == "" || !strings.Contains(lower, term) {
			continue
		}
		userID, userName := "", ""
		if principal != nil && principal.Credential != nil {
			userID = principal.Credential.ID
			userName = principal.Credential.Name
		}
		s.banned.RecordHit(ctx, w.ID, w.Word, userID, userName, prompt)
		return fmt.Errorf("%w: banned word \"%s\"", ErrBannedPrompt, w.Word)
	}
	return nil
}

// logRejectedEvent records a request rejected BEFORE the pending event exists
// (banned word, concurrency full, unknown model, insufficient credits…) as a
// failed event, so every attempt shows up in the logs.
func (s *V1Service) logRejectedEvent(ctx context.Context, kind, modelID string, principal *APIPrincipal, prompt, source string, reason error) {
	event := &model.EventLog{
		ID:        "evt-" + randomUpper(12),
		TS:        time.Now(),
		Kind:      kind,
		Status:    "failed",
		Phase:     "validation",
		Model:     strings.TrimSpace(modelID),
		Prompt:    prompt,
		Source:    source,
		Error:     PublicGenerationMessage(reason),
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	var parameter *ParameterError
	if errors.As(reason, &parameter) {
		event.Error = (errtext.Failure{Status: http.StatusBadRequest, Detail: parameter.Message}).Stored()
		event.ErrorParam = parameter.Param
	}
	if m, err := s.models.Get(ctx, event.Model); err == nil {
		event.Model = m.ID
	}
	if principal != nil && principal.Credential != nil {
		event.APICredentialID = principal.Credential.ID
	}
	_ = s.events.Create(ctx, event)
}

// refreshAdobeToken re-mints an Adobe account's access token from its cookie
// (RefreshNow) and returns the updated row. Used to retry a 401 with a fresh
// token instead of replaying the stale one. Returns false if refresh is
// unavailable or the cookie can no longer mint a token (genuinely dead).
func (s *V1Service) refreshAdobeToken(ctx context.Context, tokenID string) (model.TokenAccount, bool) {
	if s.refresh == nil {
		return model.TokenAccount{}, false
	}
	if err := s.refresh.RefreshNow(ctx, tokenID); err != nil {
		return model.TokenAccount{}, false
	}
	t, err := s.tokens.Get(ctx, "adobe", tokenID)
	if err != nil || t == nil {
		return model.TokenAccount{}, false
	}
	return *t, true
}

// refreshMuseToken silently renews a Muse account via One-Tap / /api/session
// after a mid-flight 401 and returns the updated row so the caller can retry
// once with the fresh cookie.
func (s *V1Service) refreshMuseToken(ctx context.Context, tokenID, failedCookie string) (model.TokenAccount, bool) {
	if s.refresh == nil {
		return model.TokenAccount{}, false
	}
	account, err := s.refresh.RenewMuseAccount(ctx, tokenID, failedCookie)
	if err != nil || account == nil || strings.TrimSpace(account.Value) == "" {
		return model.TokenAccount{}, false
	}
	return *account, true
}

func (s *V1Service) museRequestContext(ctx context.Context, token model.TokenAccount) context.Context {
	var onUpdate func(muse.CookieUpdate)
	if s.refresh != nil {
		accountID := token.ID
		onUpdate = func(update muse.CookieUpdate) {
			s.refresh.PersistMuseCookieUpdate(ctx, accountID, update)
		}
	}
	return muse.WithAccountContext(ctx, token.ID, museCookiesExpFromMeta(token.Meta), onUpdate)
}

func (s *V1Service) ListModels(ctx context.Context, extended bool) ([]map[string]any, error) {
	items, err := s.models.Routes().ListLogical(ctx, true)
	if err != nil {
		return nil, err
	}
	now := time.Now().Unix()
	routesByModel, err := s.models.Routes().ListRoutesByLogical(ctx, logicalModelIDs(items), true)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		routes, usableErr := s.usableCatalogRoutes(ctx, item, routesByModel[item.ID])
		if usableErr != nil {
			return nil, usableErr
		}
		if len(routes) == 0 {
			continue
		}
		created := now
		if !item.CreatedAt.IsZero() {
			created = item.CreatedAt.Unix()
		}
		out = append(out, v1LogicalModelEntry(item, routes, created, extended))
	}
	return out, nil
}

// RouteSummary is one usable provider route of a logical model, for internal
// (main-site) views only. It is deliberately not part of the public /v1/models
// output so API clients never see which providers serve a model.
type RouteSummary struct {
	ID            string
	Provider      string
	Operations    []string
	Resolutions   []string
	Backgrounds   []string
	OutputFormats []string
}

// ModelRouteSummaries returns the usable routes of every enabled model.
func (s *V1Service) ModelRouteSummaries(ctx context.Context) (map[string][]RouteSummary, error) {
	items, err := s.models.Routes().ListLogical(ctx, true)
	if err != nil {
		return nil, err
	}
	routesByModel, err := s.models.Routes().ListRoutesByLogical(ctx, logicalModelIDs(items), true)
	if err != nil {
		return nil, err
	}
	out := make(map[string][]RouteSummary, len(items))
	for _, item := range items {
		routes, usableErr := s.usableCatalogRoutes(ctx, item, routesByModel[item.ID])
		if usableErr != nil {
			return nil, usableErr
		}
		for _, route := range routes {
			summary := RouteSummary{ID: route.ID, Provider: route.Provider}
			for _, profile := range model.DecodeCapabilityProfiles(route.Capabilities) {
				summary.Operations = unionStrings(summary.Operations, profile.Operations)
				summary.Resolutions = unionStrings(summary.Resolutions, profile.Resolutions)
				summary.Backgrounds = unionStrings(summary.Backgrounds, profile.Backgrounds)
				summary.OutputFormats = unionStrings(summary.OutputFormats, profile.OutputFormats)
			}
			out[item.ID] = append(out[item.ID], summary)
		}
	}
	return out, nil
}

func v1LogicalModelEntry(item model.LogicalModel, routes []model.ModelRoute, created int64, extended bool) map[string]any {
	entry := map[string]any{"id": item.ID, "object": "model", "created": created, "owned_by": "nexa", "shutdown_date": nil}
	if !extended {
		return entry
	}
	entry["kind"], entry["type"], entry["modality"], entry["name"] = item.Kind, item.Kind, item.Kind, item.Name
	var ratios, resolutions, durations, operations []string
	profiles := make([]map[string]any, 0)
	seenProfiles := map[string]bool{}
	maxImages, maxVideos, maxAudios, maxMedia, audioOutput := 0, 0, 0, 0, false
	referenceMode := ""
	// max_images_per_request is the loosest cap across routes: 0 (no cap) on any
	// route wins, otherwise the largest cap.
	perRequest, uncapped := 0, false
	for _, route := range routes {
		for _, profile := range model.DecodeCapabilityProfiles(route.Capabilities) {
			if referenceMode == "" {
				referenceMode = profile.ReferenceMode
			} else if profile.ReferenceMode != "" && referenceMode != profile.ReferenceMode {
				referenceMode = "mixed"
			}
			ratios = unionStrings(ratios, profile.Ratios)
			resolutions = unionStrings(resolutions, profile.Resolutions)
			durations = unionStrings(durations, profile.Durations)
			operations = unionStrings(operations, profile.Operations)
			maxImages, maxVideos = max(maxImages, profile.MaxReferenceImages), max(maxVideos, profile.MaxReferenceVideos)
			maxAudios, maxMedia = max(maxAudios, profile.MaxReferenceAudios), max(maxMedia, profile.MaxReferenceMedia)
			audioOutput = audioOutput || profile.SupportsAudioOutput
			if profile.MaxImagesPerRequest <= 0 {
				uncapped = true
			} else {
				perRequest = max(perRequest, profile.MaxImagesPerRequest)
			}
			raw, _ := json.Marshal(profile)
			if !seenProfiles[string(raw)] {
				seenProfiles[string(raw)] = true
				var anonymous map[string]any
				_ = json.Unmarshal(raw, &anonymous)
				profiles = append(profiles, anonymous)
			}
		}
	}
	sort.Strings(ratios)
	sort.Strings(resolutions)
	sort.Slice(durations, func(i, j int) bool {
		di, dj := parseDurationSeconds(durations[i]), parseDurationSeconds(durations[j])
		if di != dj {
			return di < dj
		}
		return durations[i] < durations[j]
	})
	sort.Strings(operations)
	entry["supported_ratios"], entry["ratios"], entry["aspectRatios"] = ratios, ratios, ratios
	entry["supported_resolutions"], entry["resolutions"], entry["resolutionTiers"] = resolutions, resolutions, resolutions
	entry["supported_durations"], entry["durations"], entry["supportedDurations"], entry["durationTiers"] = durations, durations, durations, durations
	entry["operations"], entry["capability_profiles"] = operations, profiles
	entry["max_reference_images"], entry["max_reference_videos"] = maxImages, maxVideos
	entry["max_reference_audios"], entry["max_reference_media"] = maxAudios, maxMedia
	entry["supports_audio_output"] = audioOutput
	entry["reference_mode"], entry["referenceMode"] = defaultString(referenceMode, "none"), defaultString(referenceMode, "none")
	entry["maxReferenceImages"], entry["maxReferenceVideos"] = maxImages, maxVideos
	entry["maxReferenceAudios"], entry["maxReferenceMedia"] = maxAudios, maxMedia
	entry["supportsAudioOutput"] = audioOutput
	if uncapped {
		perRequest = 0
	}
	entry["max_images_per_request"], entry["maxImagesPerRequest"] = perRequest, perRequest
	return entry
}

func unionStrings(dst, src []string) []string {
	for _, candidate := range src {
		found := false
		for _, existing := range dst {
			if strings.EqualFold(existing, candidate) {
				found = true
				break
			}
		}
		if !found {
			dst = append(dst, candidate)
		}
	}
	return dst
}

// PrepareChatCompletion validates and bills an OpenAI-compatible chat request,
// chooses an eligible native provider account, and returns JSON/SSE.
// Billing is owned by the caller (幻图); the pool does not meter requests. A response is successful only after a valid non-stream
// completion reaches EOF or an SSE stream reaches data: [DONE].
func (s *V1Service) PrepareChatCompletion(ctx context.Context, principal *APIPrincipal, payload []byte) (*V1ChatResponse, error) {
	return s.prepareChatCompletion(ctx, principal, payload, "", "v1")
}

// PrepareAdminChatTest runs one non-streaming text request on a specifically
// selected provider account. It uses the normal routing/error/accounting path
// but does not debit the administrator's user balance.
func (s *V1Service) PrepareAdminChatTest(ctx context.Context, modelName, prompt, accountID string) (string, error) {
	payload, _ := json.Marshal(map[string]any{
		"model":    modelName,
		"messages": []map[string]any{{"role": "user", "content": prompt}},
		"stream":   false,
	})
	response, err := s.prepareChatCompletion(ctx, nil, payload, accountID, "admin")
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 4<<20+1))
	if err != nil || len(body) > 4<<20 {
		return "", fmt.Errorf("%w: invalid chat test response", ErrProviderTemporary)
	}
	var result struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if json.Unmarshal(body, &result) != nil || len(result.Choices) == 0 || strings.TrimSpace(result.Choices[0].Message.Content) == "" {
		return "", fmt.Errorf("%w: empty chat test response", ErrProviderTemporary)
	}
	return result.Choices[0].Message.Content, nil
}

// AdminTestRequest is the administrator-only account capability probe. The
// account id is mandatory: a test must never silently fall back to another
// account in the provider pool.
type AdminTestRequest struct {
	Quality     string
	Model       string
	Prompt      string
	AspectRatio string
	Resolution  string
	Duration    string
	AccountID   string
}

// PrepareAdminTest runs a canonical text, image, or video model through one
// explicitly selected provider account without charging a downstream API key.
func (s *V1Service) PrepareAdminTest(ctx context.Context, in AdminTestRequest) (map[string]any, error) {
	in.Model = strings.TrimSpace(in.Model)
	in.Prompt = strings.TrimSpace(in.Prompt)
	in.AccountID = strings.TrimSpace(in.AccountID)
	if in.Model == "" || in.Prompt == "" || in.AccountID == "" {
		return nil, fmt.Errorf("%w: model, prompt and account_id are required", ErrUnsupportedParams)
	}
	ctx, err := s.withPinnedAccountProvider(ctx, in.AccountID)
	if err != nil {
		return nil, err
	}
	modelItem, err := s.models.Get(ctx, in.Model)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUnknownModel
		}
		return nil, err
	}
	if !modelItem.Enabled {
		return nil, ErrUnknownModel
	}
	startedAt := time.Now()
	switch modelItem.Type {
	case "text":
		content, err := s.PrepareAdminChatTest(ctx, in.Model, in.Prompt, in.AccountID)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"kind": "text", "content": content,
			"elapsed_ms": time.Since(startedAt).Milliseconds(),
		}, nil
	case "image":
		result, err := s.prepareImageExecution(ctx, nil, V1ImageRequest{
			Model: in.Model, Prompt: in.Prompt, AspectRatio: in.AspectRatio,
			Resolution: in.Resolution, Quality: in.Quality, AccountID: in.AccountID,
		}, "admin")
		if err != nil {
			return nil, err
		}
		if eventID, _ := result["event_id"].(string); eventID != "" {
			result["url"] = config.AdminPathPrefix + "/test/artifacts/" + eventID
		}
		return result, nil
	case "video":
		return s.prepareAdminVideoTest(ctx, V1VideoRequest{
			Model: in.Model, Prompt: in.Prompt, AspectRatio: in.AspectRatio,
			Resolution: in.Resolution, Duration: in.Duration, AccountID: in.AccountID,
		})
	default:
		return nil, ErrUnknownModel
	}
}

func (s *V1Service) prepareChatCompletion(ctx context.Context, principal *APIPrincipal, payload []byte, accountID, source string) (*V1ChatResponse, error) {
	s.applyGlobalProxy(ctx)
	ctx = withSchedulingCache(ctx)
	if source == "" {
		source = "v1"
	}
	var request map[string]any
	dec := json.NewDecoder(strings.NewReader(string(payload)))
	dec.UseNumber()
	if err := dec.Decode(&request); err != nil {
		return nil, fmt.Errorf("%w: invalid request body", ErrUnsupportedParams)
	}
	modelName := strings.TrimSpace(stringValue(request["model"]))
	messages, ok := request["messages"].([]any)
	if modelName == "" || !ok || len(messages) == 0 {
		return nil, fmt.Errorf("%w: model and messages are required", ErrUnsupportedParams)
	}
	stream, _ := request["stream"].(bool)
	tools := chatRequestTools(request)
	prompt := chatPromptWithTools(messages, tools)
	if hint := chatToolChoiceForceHint(request); hint != "" && len(tools) > 0 {
		prompt = strings.TrimSpace(prompt) + hint
	}

	logicalItem, err := s.models.Get(ctx, modelName)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUnknownModel
		}
		return nil, err
	}
	if !logicalItem.Enabled || logicalItem.Type != "text" {
		return nil, ErrUnknownModel
	}
	requirements := model.RouteRequirements{Operation: "completion"}
	routes, err := s.matchingRoutes(ctx, logicalItem.ID, requirements)
	if err != nil {
		return nil, err
	}
	if len(routes) == 0 {
		return nil, ErrUnsupportedParams
	}
	if err := s.checkBannedPrompt(ctx, principal, prompt); err != nil {
		s.logRejectedEvent(context.WithoutCancel(ctx), "text", modelName, principal, prompt, source, err)
		return nil, err
	}

	bookCtx := context.WithoutCancel(ctx)
	userSlot := randomUpper(12)
	if principal != nil && principal.Credential != nil {
		admitted, gateErr := s.credentialAcquire(bookCtx, principal, userSlot)
		if gateErr != nil {
			return nil, gateErr
		}
		if !admitted {
			s.logRejectedEvent(bookCtx, "text", modelName, principal, prompt, source, ErrUserConcurrencyFull)
			return nil, ErrUserConcurrencyFull
		}
	}
	userHeld := principal != nil && principal.Credential != nil
	releaseUser := func() {
		if userHeld {
			s.credentialRelease(bookCtx, principal.Credential.ID, userSlot)
			userHeld = false
		}
	}
	handedOff := false
	defer func() {
		if !handedOff {
			releaseUser()
		}
	}()

	eventID, err := s.logPendingEvent(bookCtx, "text", logicalItem, principal, prompt, "", "", "", 0, "", source, nil, false, "", "")
	if err != nil {
		releaseUser()
		return nil, err
	}
	startedAt := time.Now()
	response, routeErr := runTextRouteFailover(routes, func(route model.ModelRoute) (*V1ChatResponse, error) {
		modelItem, configErr := s.models.Routes().RouteConfig(ctx, route)
		if configErr != nil {
			return nil, configErr
		}
		pool := route.Provider
		var active []model.TokenAccount
		switch pool {

		case "chatgpt", "grok":
			active, configErr = s.loadActivePool(ctx, pool, "text", route.LogicalModelID, accountID)
		default:
			return nil, ErrProviderUnsupported
		}
		if configErr != nil {
			return nil, configErr
		}
		routeCtx := withDispatchRoute(ctx, route, defaultRouteCost(route, requirements))
		active, configErr = s.routeAccounts(routeCtx, route, active)
		if configErr != nil {
			return nil, configErr
		}
		active = pinTestAccount(active, active, accountID)
		if len(active) == 0 || pool == "chatgpt" && s.chatgpt == nil || pool == "grok" && s.grok == nil {
			return nil, ErrNoProviderAccount
		}
		recordBookkeepingError("set chat provider", s.events.SetProvider(bookCtx, eventID, pool))

		upstreamModel := strings.TrimSpace(modelItem.UpstreamModel)
		if upstreamModel == "" {
			upstreamModel = modelItem.ID
		}
		var lastErr error
		busy := 0
		for _, token := range active {
			slots := poolAccountConcurrency(pool, token)
			admitted, gateErr := s.acctAcquire(bookCtx, token.ID, eventID, slots)
			if gateErr != nil {
				return nil, gateErr
			}
			if !admitted {
				busy++
				continue
			}
			var attemptResp *V1ChatResponse
			var attemptErr error
			continuePool := false
			func() {
				acctHandedOff := false
				defer func() {
					if !acctHandedOff {
						s.acctRelease(bookCtx, token.ID, eventID)
					}
				}()
				current, admissionErr := s.revalidateDispatchAccount(routeCtx, pool, token.ID, "text", false)
				if admissionErr != nil {
					if errors.Is(admissionErr, ErrNoProviderAccount) || routeFailoverSafe(admissionErr) {
						lastErr = admissionErr
						continuePool = true
						return
					}
					attemptErr = admissionErr
					return
				}
				token = current
				recordBookkeepingError("set chat account", s.events.SetAccount(bookCtx, eventID, token.ID, token.AccountEmail))
				recordBookkeepingError("touch chat account", s.tokens.TouchLastUsed(bookCtx, token.ID))
				dispatch, dispatchErr := s.models.Dispatch().Start(bookCtx, eventID, route.ID, token.ID)
				if dispatchErr != nil {
					attemptErr = dispatchErr
					return
				}
				var responseHeader http.Header
				var responseBody io.ReadCloser
				responseStream := stream
				var callErr error
				switch pool {

				case "grok":
					var text string
					if grok.IsBuildTextModel(upstreamModel) {
						var accessToken string
						accessToken, callErr = s.ensureGrokBuildCredential(ctx, token)
						if callErr == nil {
							text, callErr = s.grok.GenerateBuildText(ctx, accessToken, prompt, upstreamModel)
						}
					} else {
						text, callErr = s.grok.GenerateText(ctx, token.Value, prompt, grok.ChatModeForModel(upstreamModel))
					}
					if callErr == nil && len(tools) > 0 && !generateTextHasToolCalls(text, tools) {
						retryPrompt := forcedToolRetryPrompt(prompt, text, tools)
						var retryText string
						var retryErr error
						if grok.IsBuildTextModel(upstreamModel) {
							var accessToken string
							accessToken, retryErr = s.ensureGrokBuildCredential(ctx, token)
							if retryErr == nil {
								retryText, retryErr = s.grok.GenerateBuildText(ctx, accessToken, retryPrompt, upstreamModel)
							}
						} else {
							retryText, retryErr = s.grok.GenerateText(ctx, token.Value, retryPrompt, grok.ChatModeForModel(upstreamModel))
						}
						if retryErr == nil {
							text = retryText
						}
					}
					if callErr == nil {
						responseHeader, responseBody = reshapeGenerateTextWithTools(modelItem.EffectiveName(), text, tools, stream)
					}
				case "chatgpt":
					var text string
					text, callErr = s.chatgpt.GenerateText(ctx, token.Value, prompt, upstreamModel)
					if callErr == nil && len(tools) > 0 && !generateTextHasToolCalls(text, tools) {
						retryPrompt := forcedToolRetryPrompt(prompt, text, tools)
						if retryText, retryErr := s.chatgpt.GenerateText(ctx, token.Value, retryPrompt, upstreamModel); retryErr == nil {
							text = retryText
						}
					}
					if callErr == nil {
						responseHeader, responseBody = reshapeGenerateTextWithTools(modelItem.EffectiveName(), text, tools, stream)
					}
				}
				if callErr == nil && responseBody == nil {
					callErr = ErrProviderExecution
				}
				// Every real text attempt participates in the same quota refresh
				// contract. Text-only balances remain independent from media quota.
				_ = s.refreshDispatchQuota(routeCtx, pool, token, "text")
				if callErr != nil {
					lastErr = callErr
					state, failureClass := dispatchFailureClass(callErr)
					recordBookkeepingError("finish failed chat dispatch", s.models.Dispatch().Finish(bookCtx, dispatch.ID, state, failureClass, "", publicGenerationError(callErr)))
					recordBookkeepingError("record failed chat route", s.models.Routes().RecordAccountRouteResult(bookCtx, token.ID, route.ID, failureClass, false))
					switch {
					case errors.Is(callErr, grok.ErrChallenge):
						// Statsig is process-wide and account-independent. Rotating a
						// route would repeat the rejected signature.
						attemptErr = callErr
						return
					case errors.Is(callErr, chatgpt.ErrAuth), errors.Is(callErr, grok.ErrAuth):
						s.markTokenFailure(bookCtx, pool, token, "text", true, false)
						s.coolDownAccountWithToken(pool, token)
						continuePool = true
						return
					case errors.Is(callErr, grok.ErrQuotaExhausted):
						// Grok chat throttling is separate from its media credits.
						s.markTokenFailure(bookCtx, pool, token, "text", false, false)
						s.coolDownAccountWithToken(pool, token)
						continuePool = true
						return
					case errors.Is(callErr, chatgpt.ErrQuotaExhausted):
						s.markTokenFailure(bookCtx, pool, token, "text", false, true)
						s.coolDownAccountWithToken(pool, token)
						continuePool = true
						return
					case errors.Is(callErr, chatgpt.ErrTemporaryUpstream), errors.Is(callErr, grok.ErrTemporaryUpstream):
						s.markTokenFailure(bookCtx, pool, token, "text", false, false)
						s.coolDownAccountWithToken(pool, token)
						continuePool = true
						return
					default:
						attemptErr = callErr
						return
					}
				}

				body := &chatAccountingBody{inner: responseBody, stream: responseStream}
				body.finish = func(success bool, reason string, upstreamFailure bool) {
					defer s.acctRelease(bookCtx, token.ID, eventID)
					defer releaseUser()
					elapsed := int(time.Since(startedAt).Milliseconds())
					if success {
						_, updateErr := s.tokens.Update(bookCtx, pool, token.ID, map[string]any{
							"last_used_at": time.Now(), "success_total": gorm.Expr("success_total + 1"), "fails": 0,
						})
						recordBookkeepingError("record chat account success", updateErr)
						recordBookkeepingError("complete chat event", s.events.UpdateStatus(bookCtx, eventID, "success", "", elapsed))
						recordBookkeepingError("complete chat dispatch", s.models.Dispatch().Finish(bookCtx, dispatch.ID, "succeeded", "", "", nil))
						recordBookkeepingError("record chat route success", s.models.Routes().RecordAccountRouteResult(bookCtx, token.ID, route.ID, "", true))
						recordBookkeepingError("increment chat generation", s.models.IncrementGenerationCount(bookCtx, logicalItem.ID))
						return
					}
					failureClass := "request"
					if upstreamFailure {
						s.markTokenFailure(bookCtx, pool, token, "text", false, false)
						failureClass = "temporary"
					}
					recordBookkeepingError("fail chat event", s.events.UpdateStatus(bookCtx, eventID, "failed", safeStoredGenerationError(reason), elapsed))
					recordBookkeepingError("fail chat dispatch", s.models.Dispatch().Finish(bookCtx, dispatch.ID, "failed", failureClass, "", errors.New(reason)))
					recordBookkeepingError("record failed chat stream route", s.models.Routes().RecordAccountRouteResult(bookCtx, token.ID, route.ID, failureClass, false))
				}
				acctHandedOff = true
				handedOff = true
				attemptResp = &V1ChatResponse{Header: responseHeader, Body: body, Stream: responseStream}
			}()
			if continuePool {
				continue
			}
			if attemptErr != nil || attemptResp != nil {
				return attemptResp, attemptErr
			}
		}
		if lastErr != nil {
			return nil, lastErr
		}
		if busy > 0 {
			return nil, ErrConcurrencyFull
		}
		return nil, ErrNoProviderAccount
	})
	if routeErr != nil {
		return nil, s.failChatCompletion(bookCtx, principal, eventID, releaseUser, routeErr)
	}
	return response, nil
}

func (s *V1Service) failChatCompletion(ctx context.Context, principal *APIPrincipal, eventID string, releaseUser func(), cause error) error {
	releaseUser()
	publicErr := publicGenerationError(cause)
	recordBookkeepingError("update failed chat event", s.events.UpdateStatus(ctx, eventID, "failed", PublicGenerationMessage(cause), 0))
	return publicErr
}

func openAITextResponse(modelName, content string, stream bool) (http.Header, io.ReadCloser) {
	id := "chatcmpl-" + randomUpper(16)
	created := time.Now().Unix()
	contentType := "application/json"
	var raw []byte
	if !stream {
		raw, _ = json.Marshal(map[string]any{
			"id": id, "object": "chat.completion", "created": created, "model": modelName,
			"choices": []map[string]any{{
				"index": 0, "message": map[string]any{"role": "assistant", "content": content},
				"logprobs": nil, "finish_reason": "stop",
			}},
			"usage": map[string]any{"prompt_tokens": 0, "completion_tokens": 0, "total_tokens": 0},
		})
	} else {
		contentType = "text/event-stream"
		first, _ := json.Marshal(map[string]any{
			"id": id, "object": "chat.completion.chunk", "created": created, "model": modelName,
			"choices": []map[string]any{{"index": 0, "delta": map[string]any{"role": "assistant", "content": content}, "finish_reason": nil}},
		})
		last, _ := json.Marshal(map[string]any{
			"id": id, "object": "chat.completion.chunk", "created": created, "model": modelName,
			"choices": []map[string]any{{"index": 0, "delta": map[string]any{}, "finish_reason": "stop"}},
		})
		raw = []byte("data: " + string(first) + "\n\ndata: " + string(last) + "\n\ndata: [DONE]\n\n")
	}
	return http.Header{"Content-Type": []string{contentType}}, io.NopCloser(bytes.NewReader(raw))
}

func chatPrompt(messages []any) string {
	parts := make([]string, 0, len(messages))
	var collect func(any, *[]string)
	collect = func(v any, out *[]string) {
		switch x := v.(type) {
		case string:
			if strings.TrimSpace(x) != "" {
				*out = append(*out, x)
			}
		case []any:
			for _, item := range x {
				collect(item, out)
			}
		case map[string]any:
			if text, ok := x["text"]; ok {
				collect(text, out)
			} else if content, ok := x["content"]; ok {
				collect(content, out)
			}
		}
	}
	for _, raw := range messages {
		if message, ok := raw.(map[string]any); ok {
			var content []string
			collect(message["content"], &content)
			if len(content) > 0 {
				role := strings.ToUpper(strings.TrimSpace(stringValue(message["role"])))
				if role == "" {
					role = "USER"
				}
				parts = append(parts, role+": "+strings.Join(content, "\n"))
			}
		}
	}
	return strings.Join(parts, "\n")
}

func (s *V1Service) PrepareImageRequest(ctx context.Context, principal *APIPrincipal, in V1ImageRequest) (map[string]any, error) {
	in.RequestID = strings.TrimSpace(in.RequestID)
	if in.RequestID == "" {
		return s.prepareImageExecution(ctx, principal, in, "v1")
	}
	if principal == nil || principal.Credential == nil {
		return nil, ErrInvalidAPIKey
	}
	if len(in.RequestID) > 191 {
		return nil, fmt.Errorf("%w: idempotency key is too long", ErrUnsupportedParams)
	}
	canonical, fingerprint, err := canonicalImageIdempotencyInput(in)
	if err != nil {
		return nil, err
	}
	in = canonical
	if existing, err := s.imageTaskFromEvent(ctx, principal, in.RequestID, fingerprint); err == nil {
		return s.waitForImageResult(ctx, principal, in.RequestID, fingerprint, existing)
	} else if !errors.Is(err, ErrImageTaskNotFound) {
		return nil, err
	}

	key := imageJobKey(principal.Credential.ID, in.RequestID)
	candidate := newAsyncImageJob(fingerprint)
	actual, loaded := s.imageJobs.LoadOrStore(key, candidate)
	job := actual.(*asyncImageJob)
	if loaded {
		if job.fingerprint != fingerprint {
			return nil, ErrIdempotencyConflict
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("%w: waiting for idempotent image request: %v", ErrProviderTemporary, ctx.Err())
		case <-job.done:
			if imageJobStillPending(job.err) {
				if existing, lookupErr := s.imageTaskFromEvent(ctx, principal, in.RequestID, fingerprint); lookupErr == nil {
					return s.waitForImageResult(ctx, principal, in.RequestID, fingerprint, existing)
				}
			}
			return job.response, job.err
		}
	}

	lockKey := "idem:image:" + key
	lockToken := randomUpper(24)
	lockAcquired, lockErr := s.conc.Acquire(ctx, lockKey, 1, lockToken)
	if lockErr != nil {
		candidate.complete(nil, lockErr)
		s.imageJobs.CompareAndDelete(key, candidate)
		return nil, lockErr
	}
	if !lockAcquired {
		candidate.complete(nil, ErrProviderTemporary)
		s.imageJobs.CompareAndDelete(key, candidate)
		return s.waitForImageResult(ctx, principal, in.RequestID, fingerprint, nil)
	}
	var response map[string]any
	var execErr error
	completed := false
	defer func() {
		if !completed {
			candidate.complete(nil, ErrProviderExecution)
		}
		s.conc.Release(context.Background(), lockKey, lockToken)
		time.AfterFunc(asyncImageJobRetention, func() { s.imageJobs.CompareAndDelete(key, candidate) })
	}()
	response, execErr = s.prepareImageExecution(ctx, principal, in, "v1", fingerprint)
	if execErr != nil {
		if existing, lookupErr := s.imageTaskFromEvent(ctx, principal, in.RequestID, fingerprint); lookupErr == nil {
			response, execErr = s.waitForImageResult(ctx, principal, in.RequestID, fingerprint, existing)
		}
	}
	candidate.complete(response, execErr)
	completed = true
	return response, execErr
}

// StartImageRequest starts an opt-in asynchronous OpenAI image request. The
// caller receives a task object immediately and polls ImageTask. Requests with
// the same user + idempotency key share one execution, preventing retry storms
// from charging or rendering the same image more than once.
func (s *V1Service) StartImageRequest(ctx context.Context, principal *APIPrincipal, in V1ImageRequest) (map[string]any, bool, error) {
	in.RequestID = strings.TrimSpace(in.RequestID)
	if principal == nil || principal.Credential == nil {
		return nil, false, ErrInvalidAPIKey
	}
	if in.RequestID == "" {
		return nil, false, fmt.Errorf("%w: idempotency key is required for async image requests", ErrUnsupportedParams)
	}
	if len(in.RequestID) > 191 {
		return nil, false, fmt.Errorf("%w: idempotency key is too long", ErrUnsupportedParams)
	}
	canonical, fingerprint, err := canonicalImageIdempotencyInput(in)
	if err != nil {
		return nil, false, err
	}
	in = canonical

	if existing, err := s.imageTaskFromEvent(ctx, principal, in.RequestID, fingerprint); err == nil {
		return existing, false, nil
	} else if !errors.Is(err, ErrImageTaskNotFound) {
		return nil, false, err
	}

	key := imageJobKey(principal.Credential.ID, in.RequestID)
	candidate := newAsyncImageJob(fingerprint)
	actual, loaded := s.imageJobs.LoadOrStore(key, candidate)
	job := actual.(*asyncImageJob)
	if loaded {
		if job.fingerprint != fingerprint {
			return nil, false, ErrIdempotencyConflict
		}
		response, pending := asyncImageJobResponse(job, in.RequestID, s.imageTaskURL(in.RequestID, in.BaseURL))
		return response, pending, nil
	}

	lockKey := "idem:image:" + key
	lockToken := randomUpper(24)
	lockAcquired, lockErr := s.conc.Acquire(ctx, lockKey, 1, lockToken)
	if lockErr != nil {
		candidate.complete(nil, lockErr)
		s.imageJobs.CompareAndDelete(key, candidate)
		return nil, false, lockErr
	}
	if !lockAcquired {
		candidate.complete(nil, ErrProviderTemporary)
		s.imageJobs.CompareAndDelete(key, candidate)
		if existing, err := s.imageTaskFromEvent(ctx, principal, in.RequestID, fingerprint); err == nil {
			return existing, false, nil
		} else if !errors.Is(err, ErrImageTaskNotFound) {
			return nil, false, err
		}
		return asyncImagePendingResponse(in.RequestID, s.imageTaskURL(in.RequestID, in.BaseURL)), true, nil
	}

	executionCtx := context.WithoutCancel(ctx)
	go func() {
		var response map[string]any
		var err error
		defer func() {
			if recovered := recover(); recovered != nil {
				log.Printf("account pool: async image worker panicked (request_id=%s): %v", in.RequestID, recovered)
				response, err = nil, ErrProviderExecution
			}
			candidate.complete(response, err)
			s.conc.Release(context.Background(), lockKey, lockToken)
			time.AfterFunc(asyncImageJobRetention, func() {
				s.imageJobs.CompareAndDelete(key, candidate)
			})
		}()
		response, err = s.prepareImageExecution(executionCtx, principal, in, "v1", fingerprint)
	}()

	return asyncImagePendingResponse(in.RequestID, s.imageTaskURL(in.RequestID, in.BaseURL)), true, nil
}

func (s *V1Service) waitForImageResult(ctx context.Context, principal *APIPrincipal, requestID, fingerprint string, first map[string]any) (map[string]any, error) {
	deadline := time.NewTimer(12 * time.Minute)
	defer deadline.Stop()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	current := first
	for {
		if current == nil {
			result, err := s.imageTaskFromEvent(ctx, principal, requestID, fingerprint)
			if err != nil && !errors.Is(err, ErrImageTaskNotFound) {
				return nil, err
			}
			current = result
		}
		if current != nil {
			switch current["status"] {
			case "completed":
				return map[string]any{
					"created": current["created"], "data": current["data"], "model": current["model"], "kind": "image",
				}, nil
			case "failed":
				if current["error"] == ErrGenerationOutcomeUnknown.Error() {
					return nil, ErrGenerationOutcomeUnknown
				}
				if message := stringValue(current["error"]); message != "" {
					status, _ := current["error_status"].(int)
					if status < 400 || status > 599 {
						status = http.StatusBadGateway
					}
					return nil, &errtext.Failure{Status: status, Detail: message}
				}
				return nil, ErrProviderExecution
			case "queued", "in_progress":
				// The event row is durable and already carries request_id/poll_url.
				// Do not add another 12-minute synchronous wait after BytePlus has
				// reported accepted/unknown; reverse proxies commonly time out first
				// and hide the recovery headers from the caller.
				return current, ErrGenerationAccepted
			}
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("%w: waiting for idempotent image request: %v", ErrProviderTemporary, ctx.Err())
		case <-deadline.C:
			return nil, fmt.Errorf("%w: waiting for idempotent image request timed out", ErrProviderTemporary)
		case <-ticker.C:
			current = nil
		}
	}
}

func imageRequestFingerprint(in V1ImageRequest) string {
	referenceHashes := make([]string, 0, len(in.ReferenceImages))
	for _, reference := range in.ReferenceImages {
		sum := sha256.Sum256([]byte(reference))
		referenceHashes = append(referenceHashes, hex.EncodeToString(sum[:]))
	}
	payload := struct {
		Model, Prompt, Size, Quality, ResponseFormat, Background, OutputFormat, AspectRatio, Resolution string
		N                                                                                               int
		References                                                                                      []string
		ReferenceGrid, DeAI                                                                             bool
	}{strings.TrimSpace(in.Model), in.Prompt, strings.TrimSpace(in.Size), strings.TrimSpace(in.Quality),
		strings.TrimSpace(in.ResponseFormat), strings.TrimSpace(in.Background), strings.TrimSpace(in.OutputFormat), strings.TrimSpace(in.AspectRatio), strings.TrimSpace(in.Resolution), in.N, referenceHashes,
		in.ReferenceGrid, in.DeAI}
	raw, _ := json.Marshal(payload)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// canonicalImageIdempotencyInput normalizes only request fields whose omitted
// and explicit forms execute identically. It intentionally hashes references
// before reference-grid transformation, then the same fingerprint is carried
// all the way to the event row. Recomputing after mutation makes an exact retry
// look like a conflicting request.
func canonicalImageIdempotencyInput(in V1ImageRequest) (V1ImageRequest, string, error) {
	in.RequestID = strings.TrimSpace(in.RequestID)
	if in.N == 0 {
		in.N = 1
	}
	responseFormat, err := normalizeImageResponseFormat(in.ResponseFormat)
	if err != nil {
		return in, "", err
	}
	in.ResponseFormat = responseFormat
	return in, imageRequestFingerprint(in), nil
}

func imageJobKey(credentialID, requestID string) string {
	return strings.TrimSpace(credentialID) + ":" + strings.TrimSpace(requestID)
}

func (s *V1Service) imageTaskURL(requestID, requestBaseURL string) string {
	path := "/v1/images/tasks?request_id=" + url.QueryEscape(strings.TrimSpace(requestID))
	if base := s.outputBaseURL(requestBaseURL); base != "" {
		return base + path
	}
	return path
}

func asyncImagePendingResponse(requestID, pollURL string) map[string]any {
	return map[string]any{
		"id":          requestID,
		"object":      "image.generation.task",
		"status":      "queued",
		"request_id":  requestID,
		"poll_url":    pollURL,
		"retry_after": 3,
		"data":        []any{},
	}
}

// imageJobStillPending reports whether a finished local execution only
// handed off to durable recovery. Synchronous requests whose provider accepted
// the task return ErrGenerationAccepted; that is not a failure, so pollers must
// keep reading the event row until recovery stores the result.
func imageJobStillPending(err error) bool {
	return noRouteFailover(err) || errors.Is(err, ErrGenerationAccepted)
}

func asyncImageJobResponse(job *asyncImageJob, requestID, pollURL string) (map[string]any, bool) {
	select {
	case <-job.done:
		if job.err != nil {
			if imageJobStillPending(job.err) {
				return asyncImagePendingResponse(requestID, pollURL), true
			}
			response := map[string]any{
				"id":         requestID,
				"object":     "image.generation.task",
				"reroutable": imageRerouteSafe(job.err),
				"status":     "failed",
				"request_id": requestID,
				"poll_url":   pollURL,
				"error":      PublicGenerationMessage(job.err),
				"data":       []any{},
			}
			var detail *errtext.Failure
			if errors.As(job.err, &detail) {
				response["error_status"] = detail.Status
			}
			return response, false
		}
		response := make(map[string]any, len(job.response)+5)
		for key, value := range job.response {
			response[key] = value
		}
		response["id"] = requestID
		response["object"] = "image.generation.task"
		response["status"] = "completed"
		response["request_id"] = requestID
		response["poll_url"] = pollURL
		return response, false
	default:
		return asyncImagePendingResponse(requestID, pollURL), true
	}
}

func (s *V1Service) prepareImageExecution(ctx context.Context, principal *APIPrincipal, in V1ImageRequest, source string, canonicalFingerprint ...string) (map[string]any, error) {
	s.applyGlobalProxy(ctx)
	// Detach the whole execution from the request lifecycle. The frontend tracks
	// progress by polling /jobs/mine, so a client disconnect — or an nginx/CDN
	// gateway timeout on the slow synchronous response — must NOT cancel an
	// in-flight generation. Binding to the request ctx meant a cancelled request
	// (a) spun uselessly in the upstream poll until its 180s timeout and
	// (b) silently dropped the refund + final status write, leaving the row stuck
	// pending until the maintenance sweep mislabeled it "abandoned".
	//
	// `ctx` (WithoutCancel) is durable and used for ALL bookkeeping (status /
	// refund / cleanup) so those always land. `genCtx` is the cancellable WORK
	// context: an 8-min backstop, AND registered in s.inflight so the maintenance
	// sweep can cancel it the instant it abandons the row — stopping a stuck
	// generation from running on for minutes and surfacing a late "success" on an
	// already-abandoned event.
	ctx = context.WithoutCancel(ctx)
	ctx = withSchedulingCache(ctx)
	eventFingerprint := ""
	if len(canonicalFingerprint) > 0 {
		eventFingerprint = strings.TrimSpace(canonicalFingerprint[0])
	}
	// Internal callers normally have no idempotency key. If one does, compute
	// the canonical fingerprint before any reference-grid mutation as a safe
	// fallback; public API entry points pass the already-computed value.
	if strings.TrimSpace(in.RequestID) != "" && eventFingerprint == "" {
		canonical, fingerprint, err := canonicalImageIdempotencyInput(in)
		if err != nil {
			return nil, err
		}
		in, eventFingerprint = canonical, fingerprint
	}
	if len(in.ReferenceImages) > 0 && s.shouldApplyReferenceGrid(ctx, in.Model, in.ReferenceGrid) {
		gridded, err := applyReferenceFaceSwap(in.ReferenceImages)
		if err != nil {
			return nil, err
		}
		in.ReferenceImages = gridded
	}
	in.RequestID = strings.TrimSpace(in.RequestID)
	if len(in.RequestID) > 191 {
		return nil, fmt.Errorf("%w: idempotency key is too long", ErrUnsupportedParams)
	}
	background, outputFormat, outputErr := normalizeImageOutput(in.Background, in.OutputFormat)
	if outputErr != nil {
		return nil, outputErr
	}
	in.Background, in.OutputFormat = background, outputFormat
	if source == "v1" {
		responseFormat, err := normalizeImageResponseFormat(in.ResponseFormat)
		if err != nil {
			return nil, err
		}
		in.ResponseFormat = responseFormat
		in.BaseURL = s.outputBaseURL(in.BaseURL)
	}
	if source != "admin" {
		if err := s.checkBannedPrompt(ctx, principal, in.Prompt); err != nil {
			s.logRejectedEvent(ctx, "image", in.Model, principal, in.Prompt, source, err)
			return nil, err
		}
	}
	// 去AI特征 is gated by a system-settings switch (default off) — drop the
	// flag when disabled so no surcharge is charged and no processing runs.
	if in.DeAI && !s.deaiEnabled(ctx) {
		in.DeAI = false
	}
	genCtx, cancel := context.WithTimeout(ctx, 8*time.Minute)
	defer cancel()

	// Each service credential can define an independent concurrency cap. Admin
	// model tests are exempt; zero means unlimited.
	if source != "admin" && principal != nil && principal.Credential != nil {
		slot := randomUpper(12)
		admitted, gateErr := s.credentialAcquire(ctx, principal, slot)
		if gateErr != nil {
			return nil, gateErr
		}
		if !admitted {
			s.logRejectedEvent(ctx, "image", in.Model, principal, in.Prompt, source, ErrUserConcurrencyFull)
			return nil, ErrUserConcurrencyFull
		}
		defer s.credentialRelease(ctx, principal.Credential.ID, slot)
	}

	modelItem, resolution, aspectRatio, err := s.prepareImage(ctx, principal, in)
	if err != nil {
		s.logRejectedEvent(ctx, "image", in.Model, principal, in.Prompt, source, err)
		return nil, err
	}
	refCount := len(in.ReferenceImages)
	// API-key requests carrying an idempotency key persist their output so a
	// gateway-timed-out synchronous response can be recovered by task lookup.
	// Other API calls keep the original no-store behavior.
	apiRequest := source == "v1"
	storeOutput := !apiRequest || in.RequestID != ""
	// URL is the default API response so the gateway can avoid downloading and
	// base64-encoding upstream media. Explicit b64_json and idempotent recovery
	// requests still need the generated bytes.
	urlOnly := apiRequest && !storeOutput && in.ResponseFormat == "url"
	var fileURL, relativePath string
	if storeOutput {
		fileURL, relativePath = s.allocateOutput(principal, "png", in.BaseURL)
	}
	// upstreamURL is the provider's original artifact URL. API clients always
	// receive a gateway URL; the gateway hides provider CORS and auth differences.
	var upstreamURL string
	eventID, err := s.logPendingEvent(ctx, "image", modelItem, principal, in.Prompt, aspectRatio, resolution, "", refCount, relativePath, source, nil, in.DeAI, in.RequestID, in.ResponseFormat, eventFingerprint)
	if err != nil {
		return nil, err
	}
	if in.Background != "" || in.OutputFormat != "" {
		// Kept on the event so a task finished later by recovery gets the same output.
		recordBookkeepingError("record image output", s.events.SetOutput(ctx, eventID, in.Background, in.OutputFormat))
	}
	if apiRequest && storeOutput {
		// API clients receive an opaque bearer URL rather than the internal
		// owner/timestamp object key. The event resolves the private RustFS key.
		fileURL = publicImageContentURL(in.BaseURL, eventID)
	}
	// Register so the maintenance sweep can cancel this generation if it abandons
	// the row; deregister on return (or before handing off to background recovery).
	s.inflight.Add(eventID, cancel)
	inflightReleased := false
	releaseInflight := func() {
		if !inflightReleased {
			inflightReleased = true
			s.inflight.Done(eventID)
		}
	}
	defer releaseInflight()
	startedAt := time.Now()

	imageBytes, upstreamURL, execErr := s.dispatchImageRoutes(genCtx, eventID, modelItem, in, aspectRatio, resolution, urlOnly)
	if execErr != nil {
		if noRouteFailover(execErr) {
			if errors.Is(execErr, chatgpt.ErrContentPolicy) || errors.Is(execErr, chatgpt.ErrNoImageOutput) ||
				errors.Is(execErr, muse.ErrContentPolicy) || errors.Is(execErr, muse.ErrTaskSubmissionUnknown) || errors.Is(execErr, muse.ErrTaskFailed) ||
				errors.Is(execErr, grok.ErrVideoRejected) {
				publicErr := publicGenerationError(execErr)
				recordBookkeepingError("finish image without output", s.events.UpdateStatus(ctx, eventID, "failed", storedGenerationError(execErr), int(time.Since(startedAt).Milliseconds())))
				return nil, publicErr
			}
			// create_task is non-idempotent. Accepted and submission-unknown
			// outcomes stay pending so task lookup can resume a known task id or
			// conservatively await maintenance without ever resubmitting.
			if errors.Is(execErr, byteplus.ErrRetryableTaskFailed) || errors.Is(execErr, errBytePlusRetryBudgetExhausted) {
				// The beta-instability exception has exhausted its bounded distinct-account
				// chain (or no alternate existed). Every accepted parent represented by
				// this error is terminal, so close the event instead of starting recovery.
				recordBookkeepingError("update failed beta image event", s.events.UpdateStatus(ctx, eventID, "failed", PublicGenerationMessage(execErr), 0))
				return nil, publicGenerationError(execErr)
			}
			if errors.Is(execErr, byteplus.ErrTaskAccepted) || errors.Is(execErr, chatgpt.ErrTaskAccepted) {
				if errors.Is(execErr, chatgpt.ErrTaskAccepted) {
					log.Printf("account pool: image event %s accepted upstream, continuing in recovery (%s)", eventID, chatgpt.FailureSummary(execErr))
				}
				releaseInflight()
				if event, lookupErr := s.events.GetByID(ctx, eventID); lookupErr == nil {
					s.startAcceptedImageRecovery(ctx, event)
				} else {
					recordBookkeepingError("load accepted image event", lookupErr)
				}
				return nil, errors.Join(ErrProviderTemporary, execErr)
			}
			return nil, errors.Join(ErrProviderTemporary, execErr)
		}
		publicErr := publicGenerationError(execErr)
		message := storedGenerationError(execErr)
		if detail := chatgpt.HTTPFailure(execErr); detail != nil {
			message = detail.Stored()
			publicErr = errors.Join(publicErr, detail)
		}
		recordBookkeepingError("update failed image event", s.events.UpdateStatus(ctx, eventID, "failed", message, 0))
		return nil, publicErr
	}
	if apiRequest && in.ResponseFormat == "b64_json" && len(imageBytes) == 0 {
		recordBookkeepingError("update empty image event", s.events.UpdateStatus(ctx, eventID, "failed", ErrProviderExecution.Error(), 0))
		return nil, ErrProviderExecution
	}
	// 去AI特征: post-process before storing/returning. Best-effort — a decode
	// failure keeps the original bytes rather than failing a paid generation.
	if in.DeAI {
		if processed, derr := applyDeAI(imageBytes); derr == nil {
			imageBytes = processed
		}
	}
	imageMimeType := ""
	imageExtension := ""
	if len(imageBytes) > 0 {
		imageMimeType, imageExtension, err = detectImageArtifact(imageBytes)
		if err != nil {
			recordBookkeepingError("update invalid image artifact", s.events.UpdateStatus(ctx, eventID, "failed", ErrProviderExecution.Error(), 0))
			return nil, ErrProviderExecution
		}
	}
	if storeOutput {
		// The object key and metadata follow payload magic, never a provider URL
		// suffix or stale Content-Type. This matters for BytePlus, whose resource
		// endpoint can label JPEG/WebP/AVIF results as PNG.
		recordBookkeepingError("mark image storage phase", s.events.SetPhase(ctx, eventID, "storage"))
		relativePath = replaceMediaExtension(relativePath, imageExtension)
		if !apiRequest {
			fileURL = replaceMediaExtension(fileURL, imageExtension)
		}
		if err := s.events.SetArtifact(ctx, eventID, relativePath, imageMimeType); err != nil {
			recordBookkeepingError("update image artifact metadata", err)
			recordBookkeepingError("update image metadata failure", s.events.UpdateStatus(ctx, eventID, "failed", ErrProviderExecution.Error(), 0))
			return nil, ErrProviderExecution
		}
		// Upload to RustFS. On failure the generation fails and credits are
		// refunded — we never fall back to local disk.
		if err := s.store.Put(genCtx, relativePath, imageBytes, imageMimeType); err != nil {
			recordBookkeepingError("update image storage failure", s.events.UpdateStatus(ctx, eventID, "failed", ErrProviderExecution.Error(), 0))
			return nil, ErrProviderExecution
		}
		// Best-effort thumbnail for list views; the image serving route falls
		// back to the original when the thumb object is missing. Build it
		// asynchronously so thumbnail encoding never blocks image delivery.
		thumbKey := ThumbKey(relativePath)
		thumbBytes := imageBytes
		store := s.store
		if shouldStoreImageThumbnail(principal) {
			go func() {
				if thumb, terr := makeThumbnail(thumbBytes); terr == nil {
					thumbCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
					defer cancel()
					_ = store.Put(thumbCtx, thumbKey, thumb, "image/jpeg")
				}
			}()
		}
	}
	elapsedMS := int(time.Since(startedAt).Milliseconds())
	if err := s.events.UpdateStatus(ctx, eventID, "success", "", elapsedMS); err != nil {
		return nil, err
	}
	_ = s.models.IncrementGenerationCount(ctx, modelItem.ID)
	if apiRequest {
		if in.ResponseFormat == "b64_json" {
			b64 := base64.StdEncoding.EncodeToString(imageBytes)
			return map[string]any{
				"created":    time.Now().Unix(),
				"data":       imageDataItem(map[string]any{"b64_json": b64}, in.OutputFormat, imageMimeType),
				"model":      modelItem.EffectiveName(),
				"kind":       "image",
				"b64_json":   b64,
				"elapsed_ms": elapsedMS,
				"credits":    principalCredits(principal),
			}, nil
		}
		if storeOutput {
			// Persisted results use our RustFS-backed public image proxy.
			return map[string]any{
				"created":    time.Now().Unix(),
				"data":       imageDataItem(map[string]any{"url": fileURL}, in.OutputFormat, imageMimeType),
				"model":      modelItem.EffectiveName(),
				"kind":       "image",
				"url":        fileURL,
				"elapsed_ms": elapsedMS,
				"credits":    principalCredits(principal),
			}, nil
		}
		if strings.TrimSpace(upstreamURL) != "" {
			// No-store results still use our public proxy. The original URL is kept
			// on the event so OpenImageContent can fetch it with provider credentials
			// when necessary.
			_ = s.events.SetFile(ctx, eventID, upstreamURL)
			outURL := publicImageContentURL(in.BaseURL, eventID)
			return map[string]any{
				"created":    time.Now().Unix(),
				"data":       imageDataItem(map[string]any{"url": outURL}, in.OutputFormat, imageMimeType),
				"model":      modelItem.EffectiveName(),
				"kind":       "image",
				"url":        outURL,
				"elapsed_ms": elapsedMS,
				"credits":    principalCredits(principal),
			}, nil
		}
		// A provider without an upstream URL falls back to base64 even when url
		// was requested, so a successful generation never returns an empty asset.
		b64 := base64.StdEncoding.EncodeToString(imageBytes)
		return map[string]any{
			"created":    time.Now().Unix(),
			"data":       imageDataItem(map[string]any{"b64_json": b64}, in.OutputFormat, imageMimeType),
			"model":      modelItem.EffectiveName(),
			"kind":       "image",
			"b64_json":   b64,
			"elapsed_ms": elapsedMS,
			"credits":    principalCredits(principal),
		}, nil
	}
	return map[string]any{
		"created":    time.Now().Unix(),
		"data":       imageDataItem(map[string]any{"url": fileURL, "b64_json": nil}, in.OutputFormat, imageMimeType),
		"model":      modelItem.EffectiveName(),
		"kind":       "image",
		"url":        fileURL,
		"event_id":   eventID,
		"elapsed_ms": elapsedMS,
		"credits":    principalCredits(principal),
	}, nil
}

// ImageJobDone returns the completion channel for an active in-process image job,
// or nil when no in-flight job is tracked for this request ID.
func (s *V1Service) ImageJobDone(principal *APIPrincipal, requestID string) <-chan struct{} {
	requestID = strings.TrimSpace(requestID)
	if principal == nil || principal.Credential == nil || requestID == "" {
		return nil
	}
	if value, ok := s.imageJobs.Load(imageJobKey(principal.Credential.ID, requestID)); ok {
		return value.(*asyncImageJob).done
	}
	return nil
}

// ImageTask recovers an API image request by its idempotency key. Results are
// scoped to the authenticated API-key owner and returned in OpenAI image shape.
func (s *V1Service) ImageTask(ctx context.Context, principal *APIPrincipal, requestID string) (map[string]any, error) {
	requestID = strings.TrimSpace(requestID)
	if principal == nil || principal.Credential == nil || requestID == "" {
		return nil, ErrImageTaskNotFound
	}
	if value, ok := s.imageJobs.Load(imageJobKey(principal.Credential.ID, requestID)); ok {
		job := value.(*asyncImageJob)
		response, pending := asyncImageJobResponse(job, requestID, s.imageTaskURL(requestID, ""))
		if !pending {
			return response, nil
		}
		select {
		case <-job.done:
			if job.err == nil || !imageJobStillPending(job.err) {
				return response, nil
			}
		default:
			return response, nil
		}
		// A completed local goroutine can still represent a durable accepted task.
		// Fall through to the event-backed recovery instead of pinning polling to
		// the local temporary error until imageJobs retention expires.
	}
	return s.imageTaskFromEvent(ctx, principal, requestID)
}

func (s *V1Service) imageTaskFromEvent(ctx context.Context, principal *APIPrincipal, requestID string, expectedFingerprint ...string) (map[string]any, error) {
	event, err := s.events.GetImageByRequestID(ctx, principal.Credential.ID, requestID)
	if err != nil {
		return nil, err
	}
	if event == nil {
		return nil, ErrImageTaskNotFound
	}
	if len(expectedFingerprint) > 0 && strings.TrimSpace(event.RequestFingerprint) != "" && event.RequestFingerprint != expectedFingerprint[0] {
		return nil, ErrIdempotencyConflict
	}
	result := map[string]any{
		"id":         requestID,
		"object":     "image.generation.task",
		"request_id": requestID,
		"poll_url":   s.imageTaskURL(requestID, ""),
		"event_id":   event.ID,
		"created":    event.TS.Unix(),
		"model":      event.Model,
		"phase":      event.Phase,
		"data":       []any{},
	}
	switch event.Status {
	case "success":
		if strings.TrimSpace(event.File) == "" {
			return nil, fmt.Errorf("%w: recovered image file is missing", ErrProviderTemporary)
		}
		result["status"] = "completed"
		if strings.TrimSpace(event.MimeType) != "" {
			result["mime_type"] = event.MimeType
		}
		if storedImageResponseFormat(event.ResponseFormat) == "url" {
			contentURL := publicImageContentURL(s.outputBaseURL(""), event.ID)
			result["data"] = imageDataItem(map[string]any{"url": contentURL}, event.OutputFormat, event.MimeType)
			result["url"] = contentURL
			break
		}
		response, err := s.store.Get(ctx, event.File, "")
		if err != nil {
			return nil, fmt.Errorf("%w: failed to load recovered image", ErrProviderTemporary)
		}
		defer response.Body.Close()
		if response.StatusCode >= http.StatusBadRequest {
			return nil, fmt.Errorf("%w: recovered image is unavailable", ErrProviderTemporary)
		}
		body, err := io.ReadAll(io.LimitReader(response.Body, netguard.MaxImageBytes+1))
		if err != nil || len(body) == 0 || int64(len(body)) > netguard.MaxImageBytes {
			return nil, fmt.Errorf("%w: recovered image is invalid", ErrProviderTemporary)
		}
		mimeType, _, detectErr := detectImageArtifact(body)
		if detectErr != nil {
			return nil, fmt.Errorf("%w: recovered image is invalid", ErrProviderTemporary)
		}
		if mimeType != event.MimeType {
			recordBookkeepingError("repair recovered image MIME", s.events.SetMimeType(ctx, event.ID, mimeType))
			result["mime_type"] = mimeType
		}
		encoded := base64.StdEncoding.EncodeToString(body)
		result["data"] = imageDataItem(map[string]any{"b64_json": encoded}, event.OutputFormat, mimeType)
		result["b64_json"] = encoded
	case "failed":
		result["status"] = "failed"
		result["error"] = safeStoredGenerationError(event.Error)
		if detail := errtext.FromStored(event.Error); detail != nil {
			result["error_status"] = detail.Status
		}
	default:
		result["status"] = "in_progress"
		s.startAcceptedImageRecovery(ctx, event)
	}
	return result, nil
}

func storedImageResponseFormat(value string) string {
	if strings.EqualFold(strings.TrimSpace(value), "b64_json") {
		return "b64_json"
	}
	// URL is the OpenAI-compatible default. It is also the safest fallback for
	// legacy rows created before response_format was persisted because it avoids
	// loading and base64-expanding a large object inside every task poll.
	return "url"
}

func dispatchFailureClassName(err error) string {
	_, class := dispatchFailureClass(err)
	return class
}

func mustDispatchRoute(ctx context.Context, models *repo.ModelRepository, routeID string) model.ModelRoute {
	route, err := models.Routes().GetRoute(ctx, routeID)
	if err != nil || route == nil {
		return model.ModelRoute{ID: routeID, QuotaBucketKey: "byteplus.computing_points"}
	}
	return *route
}

// prepareAdminVideoTest queues a video capability test through the selected
// account. Video renders can exceed reverse-proxy request deadlines, so the
// browser polls the durable event instead of holding one HTTP request open.
// The artifact stays behind the administrator session and the upstream URL is
// never returned to the browser.
func (s *V1Service) prepareAdminVideoTest(ctx context.Context, in V1VideoRequest) (map[string]any, error) {
	s.applyGlobalProxy(ctx)
	ctx = context.WithoutCancel(ctx)
	ctx = withSchedulingCache(ctx)
	modelItem, resolution, aspectRatio, duration, err := s.prepareVideo(ctx, nil, in)
	if err != nil {
		return nil, err
	}
	eventID, err := s.logPendingEvent(ctx, "video", modelItem, nil, in.Prompt, aspectRatio, resolution, duration,
		0, "", "admin", nil, false, "", "")
	if err != nil {
		return nil, err
	}
	go s.runAdminVideoTest(ctx, in, modelItem, eventID, aspectRatio, resolution, duration)
	return map[string]any{
		"kind": "video", "model": modelItem.EffectiveName(), "event_id": eventID,
		"status": "queued", "status_url": config.AdminPathPrefix + "/test/events/" + eventID,
	}, nil
}

func (s *V1Service) runAdminVideoTest(ctx context.Context, in V1VideoRequest, modelItem *model.ModelConfig, eventID, aspectRatio, resolution, duration string) {
	genCtx, cancel := context.WithTimeout(ctx, videoGenerationTimeout)
	defer cancel()
	s.inflight.Add(eventID, cancel)
	defer s.inflight.Done(eventID)
	startedAt := time.Now()

	_, videoURL, execErr := s.dispatchVideoRoutes(genCtx, eventID, modelItem, in, aspectRatio, resolution, duration, false)
	if execErr != nil {
		if acceptedVideoRecoveryPending(execErr) {
			recordBookkeepingError("queue accepted admin video recovery", s.events.SetPhase(ctx, eventID, "recovery"))
			return
		}
		recordBookkeepingError("update failed admin video test", s.events.UpdateStatus(ctx, eventID, "failed", storedGenerationError(execErr), 0))
		return
	}
	if strings.TrimSpace(videoURL) == "" {
		recordBookkeepingError("update empty admin video test", s.events.UpdateStatus(ctx, eventID, "failed", ErrProviderExecution.Error(), 0))
		return
	}
	elapsedMS := int(time.Since(startedAt).Milliseconds())
	if err := s.events.MarkVideoReady(ctx, eventID, videoURL, elapsedMS); err != nil {
		return
	}
	_ = s.models.IncrementGenerationCount(ctx, modelItem.ID)
}

// AdminTestStatus exposes only the durable state of an administrator-owned test
// event. The provider artifact URL remains private; successful media is served
// through the authenticated test artifact endpoint.
func (s *V1Service) AdminTestStatus(ctx context.Context, eventID string) (map[string]any, error) {
	event, err := s.events.GetByID(ctx, strings.TrimSpace(eventID))
	if err != nil {
		return nil, err
	}
	if event == nil || event.Source != "admin" {
		return nil, ErrNotFound
	}
	elapsedMS := event.ElapsedMS
	if event.Status == "pending" {
		elapsedMS = int(time.Since(event.TS).Milliseconds())
	}
	result := map[string]any{
		"event_id": event.ID, "kind": event.Kind, "model": event.Model,
		"status": event.Status, "phase": event.Phase, "elapsed_ms": elapsedMS,
	}
	switch event.Status {
	case "success":
		result["url"] = config.AdminPathPrefix + "/test/artifacts/" + event.ID
	case "failed":
		result["error"] = safeStoredGenerationError(event.Error)
	}
	return result, nil
}

// StartVideoJob validates+charges, creates the job event, kicks the render off in
// the background, and returns the OpenAI video object (status "queued").
func (s *V1Service) StartVideoJob(ctx context.Context, principal *APIPrincipal, in V1VideoRequest) (map[string]any, error) {
	if principal == nil || principal.Credential == nil {
		return nil, ErrInvalidAPIKey
	}
	in.RequestID = strings.TrimSpace(in.RequestID)
	if in.RequestID == "" {
		return nil, fmt.Errorf("%w: idempotency key is required for video requests", ErrUnsupportedParams)
	}
	if len(in.RequestID) > 191 {
		return nil, fmt.Errorf("%w: idempotency key is too long", ErrUnsupportedParams)
	}
	fingerprint := videoRequestFingerprint(in)
	if existing, lookupErr := s.events.GetByRequestID(ctx, principal.Credential.ID, "video", in.RequestID); lookupErr != nil {
		return nil, lookupErr
	} else if existing != nil {
		if strings.TrimSpace(existing.RequestFingerprint) != "" && existing.RequestFingerprint != fingerprint {
			return nil, ErrIdempotencyConflict
		}
		return s.videoJobFromEvent(existing), nil
	}
	ctx = context.WithoutCancel(ctx)
	ctx = withSchedulingCache(ctx)
	if err := s.checkBannedPrompt(ctx, principal, in.Prompt); err != nil {
		s.logRejectedEvent(ctx, "video", in.Model, principal, in.Prompt, "v1", err)
		return nil, err
	}
	modelItem, resolution, aspectRatio, duration, err := s.prepareVideo(ctx, principal, in)
	if err != nil {
		s.logRejectedEvent(ctx, "video", in.Model, principal, in.Prompt, "v1", err)
		return nil, err
	}
	// Source "v1": no output file is allocated — the result is the upstream URL,
	// stored on the event when the render completes.
	eventID, err := s.logPendingEvent(ctx, "video", modelItem, principal, in.Prompt, aspectRatio, resolution, duration, len(in.ReferenceImages)+len(in.Keyframes)+len(in.ReferenceVideos)+len(in.ReferenceAudios), "", "v1", nil, false, in.RequestID, "", fingerprint)
	if err != nil {
		// The database uniqueness boundary is authoritative across processes. A
		// concurrent winner may have inserted after our initial read; re-read and
		// return that job instead of surfacing a transient duplicate-key error.
		if existing, lookupErr := s.events.GetByRequestID(ctx, principal.Credential.ID, "video", in.RequestID); lookupErr == nil && existing != nil {
			if strings.TrimSpace(existing.RequestFingerprint) != "" && existing.RequestFingerprint != fingerprint {
				return nil, ErrIdempotencyConflict
			}
			return s.videoJobFromEvent(existing), nil
		}
		return nil, err
	}
	go s.runVideoJob(ctx, principal, in, modelItem, eventID, aspectRatio, resolution, duration)
	return videoJobObject(eventID, modelItem.EffectiveName(), "queued", 0, duration, sizeFromRatioRes(aspectRatio, resolution), time.Now().Unix(), 0, ""), nil
}

func videoRequestFingerprint(in V1VideoRequest) string {
	hashImages := func(images []string) []string {
		out := make([]string, 0, len(images))
		for _, reference := range images {
			sum := sha256.Sum256([]byte(reference))
			out = append(out, hex.EncodeToString(sum[:]))
		}
		return out
	}
	hashMedia := func(items []MediaReference) []string {
		out := make([]string, 0, len(items))
		for _, item := range items {
			sum := sha256.Sum256(item.Data)
			out = append(out, strings.ToLower(strings.TrimSpace(item.ContentType))+":"+hex.EncodeToString(sum[:]))
		}
		return out
	}
	payload := struct {
		Model, Prompt, Duration, AspectRatio, Resolution, ReferenceMode string
		ReferenceImages                                                 []string
		Keyframes                                                       []string
		ReferenceVideos                                                 []string
		ReferenceAudios                                                 []string
		GenerateAudio, ReferenceGrid                                    bool
	}{
		strings.TrimSpace(in.Model), in.Prompt, strings.TrimSpace(in.Duration), strings.TrimSpace(in.AspectRatio), strings.TrimSpace(in.Resolution), in.ReferenceMode,
		hashImages(in.ReferenceImages), hashImages(in.Keyframes), hashMedia(in.ReferenceVideos), hashMedia(in.ReferenceAudios), in.GenerateAudio, in.ReferenceGrid,
	}
	raw, _ := json.Marshal(payload)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func (s *V1Service) videoJobFromEvent(ev *model.EventLog) map[string]any {
	status, progress := videoJobStatus(ev)
	completedAt := int64(0)
	if ev.Status == "success" || ev.Status == "failed" {
		completedAt = ev.UpdatedAt.Unix()
	}
	errMsg := ""
	if ev.Status == "failed" {
		errMsg = safeStoredGenerationError(ev.Error)
	}
	return videoJobObject(ev.ID, ev.Model, status, progress, ev.Duration, sizeFromRatioRes(ev.Ratio, ev.Resolution), ev.TS.Unix(), completedAt, errMsg)
}

// runVideoJob renders the clip in the background, capturing the upstream URL
// (downloadResult=false → no bytes, no RustFS) and storing it on the event.
func (s *V1Service) runVideoJob(ctx context.Context, principal *APIPrincipal, in V1VideoRequest, modelItem *model.ModelConfig, eventID, aspectRatio, resolution, duration string) {
	s.applyGlobalProxy(ctx)
	ctx = withSchedulingCache(ctx)
	if principal != nil && principal.Credential != nil {
		slot := "video:" + eventID
		admitted, gateErr := s.credentialAcquire(ctx, principal, slot)
		if gateErr != nil {
			recordBookkeepingError("update video concurrency failure", s.events.UpdateStatus(ctx, eventID, "failed", PublicGenerationMessage(gateErr), 0))
			return
		}
		if !admitted {
			_ = s.events.UpdateStatus(ctx, eventID, "failed", ErrUserConcurrencyFull.Error(), 0)
			return
		}
		defer s.credentialRelease(context.WithoutCancel(ctx), principal.Credential.ID, slot)
	}
	genCtx, cancel := context.WithTimeout(ctx, videoGenerationTimeout)
	defer cancel()
	s.inflight.Add(eventID, cancel)
	defer s.inflight.Done(eventID)
	startedAt := time.Now()

	// Face-grid preprocessing decodes/re-encodes the reference images and can take
	// tens of seconds — run it here so POST /v1/videos returns the job id at once.
	if len(in.ReferenceImages) > 0 && s.shouldApplyReferenceGrid(ctx, in.Model, in.ReferenceGrid) {
		gridded, gridErr := applyReferenceFaceSwap(in.ReferenceImages)
		if gridErr != nil {
			recordBookkeepingError("update video reference failure", s.events.UpdateStatus(ctx, eventID, "failed", ErrUnsupportedParams.Error(), 0))
			return
		}
		in.ReferenceImages = gridded
	}

	// No-store: capture only the UPSTREAM video URL. /content streams it on demand
	// (grok URLs are auth-gated → fetched with the generating account's token).
	_, videoURL, execErr := s.dispatchVideoRoutes(genCtx, eventID, modelItem, in, aspectRatio, resolution, duration, false)
	if execErr != nil {
		if acceptedVideoRecoveryPending(execErr) {
			recordBookkeepingError("queue accepted async video recovery", s.events.SetPhase(ctx, eventID, "recovery"))
			return
		}
		recordBookkeepingError("update async video failure", s.events.UpdateStatus(ctx, eventID, "failed", storedGenerationError(execErr), 0))
		return
	}
	if strings.TrimSpace(videoURL) == "" {
		recordBookkeepingError("update empty video event", s.events.UpdateStatus(ctx, eventID, "failed", ErrProviderExecution.Error(), 0))
		return
	}
	// Store the upstream URL as the event's "file"; /content fetches it on demand.
	if err := s.events.MarkVideoReady(ctx, eventID, videoURL, int(time.Since(startedAt).Milliseconds())); err != nil {
		return
	}
	_ = s.models.IncrementGenerationCount(ctx, modelItem.ID)
}

// VideoJob returns the OpenAI video object for a job, scoped to the caller.
func (s *V1Service) VideoJob(ctx context.Context, principal *APIPrincipal, id string) (map[string]any, error) {
	ev, err := s.videoEventForUser(ctx, principal, id)
	if err != nil {
		return nil, err
	}
	status, progress := videoJobStatus(ev)
	completedAt := int64(0)
	if ev.Status == "success" || ev.Status == "failed" {
		completedAt = ev.UpdatedAt.Unix()
	}
	errMsg := ""
	if ev.Status == "failed" {
		errMsg = safeStoredGenerationError(ev.Error)
	}
	modelName := ev.Model
	if nameByID, nerr := s.models.NameMap(ctx); nerr == nil {
		if name, ok := nameByID[ev.Model]; ok && strings.TrimSpace(name) != "" {
			modelName = name
		}
	}
	return videoJobObject(ev.ID, modelName, status, progress, ev.Duration, sizeFromRatioRes(ev.Ratio, ev.Resolution), ev.TS.Unix(), completedAt, errMsg), nil
}

// VideoContent carries the upstream response metadata required by HTML5 video
// players. In particular, a browser Range request must remain a 206 with its
// Content-Range intact; turning it into a chunked 200 prevents reliable seeking
// and can stop MP4 files whose metadata is near the end from starting at all.
type VideoContent struct {
	Body          io.ReadCloser
	ContentType   string
	StatusCode    int
	ContentLength int64
	ContentRange  string
	AcceptRanges  string
}

// OpenVideoContentRange streams a completed video's requested byte range.
func (s *V1Service) OpenVideoContentRange(ctx context.Context, principal *APIPrincipal, id, rawRange string) (*VideoContent, error) {
	_ = s.applyGlobalProxy(ctx)
	ev, err := s.videoEventForUser(ctx, principal, id)
	if err != nil {
		return nil, err
	}
	if ev.Status != "success" || strings.TrimSpace(ev.File) == "" {
		return nil, ErrVideoNotReady
	}
	rangeHeader, err := normalizeVideoRange(rawRange)
	if err != nil {
		return nil, err
	}
	file := strings.TrimSpace(ev.File)
	if !strings.Contains(file, "://") {
		if s.store == nil || !s.store.Configured() {
			return nil, fmt.Errorf("%w: video storage unavailable", ErrProviderTemporary)
		}
		resp, getErr := s.store.Get(ctx, file, rangeHeader)
		if getErr != nil {
			return nil, fmt.Errorf("%w: fetch stored video failed", ErrProviderTemporary)
		}
		return videoContentFromResponse(resp, rangeHeader)
	}
	// grok asset URLs (assets.grok.com) are auth-gated — a plain GET 403s. Stream
	// them through the SAME account that generated the clip, using its token. If
	// that account is gone (grok pools churn often), the clip is unrecoverable.
	// Grok's provider client currently exposes a guarded full stream rather than
	// raw response metadata, so it safely falls back to a normal 200 response.
	if ev.Provider == "grok" && s.grok != nil {
		acct, _ := s.tokens.Get(ctx, "grok", ev.AccountID)
		if acct == nil || strings.TrimSpace(acct.Value) == "" {
			return nil, fmt.Errorf("%w: grok account no longer available for this video", ErrProviderTemporary)
		}
		body, contentType, openErr := s.grok.OpenAsset(ctx, acct.Value, file)
		if openErr != nil {
			return nil, openErr
		}
		return &VideoContent{Body: body, ContentType: contentType, StatusCode: http.StatusOK, ContentLength: -1}, nil
	}
	if ev.Provider == "muse" && s.muse != nil {
		cacheKey := "cache/vid/" + strings.TrimSpace(ev.ID)
		if s.store != nil && s.store.Configured() {
			if resp, getErr := s.store.Get(ctx, cacheKey, rangeHeader); getErr == nil && resp != nil {
				if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusPartialContent {
					return videoContentFromResponse(resp, rangeHeader)
				}
				_ = resp.Body.Close()
			}
		}
		acct, _ := s.tokens.Get(ctx, "muse", ev.AccountID)
		if acct == nil || strings.TrimSpace(acct.Value) == "" {
			return nil, fmt.Errorf("%w: muse account no longer available for this video", ErrProviderTemporary)
		}
		data, ct, openErr := s.muse.OpenAsset(s.museRequestContext(ctx, *acct), acct.Value, file)
		if errors.Is(openErr, muse.ErrAuth) {
			if refreshed, ok := s.refreshMuseToken(ctx, acct.ID, acct.Value); ok {
				data, ct, openErr = s.muse.OpenAsset(s.museRequestContext(ctx, refreshed), refreshed.Value, file)
			}
		}
		if openErr != nil {
			return nil, openErr
		}
		guarded, guardedType, guardErr := guardMediaStream(io.NopCloser(bytes.NewReader(data)), ct, netguard.MediaVideo, netguard.MaxVideoBytes)
		if guardErr != nil {
			return nil, fmt.Errorf("%w: invalid upstream video", ErrProviderTemporary)
		}
		verified, readErr := io.ReadAll(guarded)
		_ = guarded.Close()
		if readErr != nil {
			return nil, fmt.Errorf("%w: read upstream video failed", ErrProviderTemporary)
		}
		if s.store != nil && s.store.Configured() && len(verified) > 0 {
			if putErr := s.store.Put(ctx, cacheKey, verified, guardedType); putErr == nil && rangeHeader != "" {
				if resp, getErr := s.store.Get(ctx, cacheKey, rangeHeader); getErr == nil && resp != nil {
					if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusPartialContent {
						return videoContentFromResponse(resp, rangeHeader)
					}
					_ = resp.Body.Close()
				}
			}
		}
		return &VideoContent{Body: io.NopCloser(bytes.NewReader(verified)), ContentType: guardedType, StatusCode: http.StatusOK, ContentLength: int64(len(verified))}, nil
	}
	// Other providers return publicly-fetchable URLs. Validate the initial URL and
	// every redirect before direct local egress so an upstream-provided URL cannot
	// turn this API into an internal-network proxy.
	allowedHosts, err := s.assetAllowedHosts(ctx, ev)
	if err != nil {
		return nil, err
	}
	return openPublicVideoContent(ctx, file, allowedHosts, rangeHeader, "")
}

func normalizeVideoRange(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if len(raw) > 128 {
		return "", fmt.Errorf("%w: invalid video range", ErrUnsupportedParams)
	}
	unit, spec, ok := strings.Cut(raw, "=")
	if !ok || !strings.EqualFold(strings.TrimSpace(unit), "bytes") || strings.Contains(spec, ",") {
		return "", fmt.Errorf("%w: invalid video range", ErrUnsupportedParams)
	}
	first, last, ok := strings.Cut(strings.TrimSpace(spec), "-")
	if !ok || strings.Contains(last, "-") || first == "" && last == "" {
		return "", fmt.Errorf("%w: invalid video range", ErrUnsupportedParams)
	}
	var firstByte, lastByte uint64
	var parseErr error
	if first != "" {
		firstByte, parseErr = strconv.ParseUint(first, 10, 63)
		if parseErr != nil {
			return "", fmt.Errorf("%w: invalid video range", ErrUnsupportedParams)
		}
	}
	if last != "" {
		lastByte, parseErr = strconv.ParseUint(last, 10, 63)
		if parseErr != nil || first == "" && lastByte == 0 || first != "" && lastByte < firstByte {
			return "", fmt.Errorf("%w: invalid video range", ErrUnsupportedParams)
		}
	}
	return "bytes=" + first + "-" + last, nil
}

func openPublicVideoContent(ctx context.Context, rawURL string, allowedHosts []string, rangeHeader, proxyRaw string) (*VideoContent, error) {
	assetURL, err := netguard.ValidateAssetURL(ctx, rawURL, allowedHosts)
	if err != nil {
		return nil, fmt.Errorf("%w: rejected upstream video URL", ErrProviderTemporary)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, assetURL.String(), nil)
	if err != nil {
		return nil, err
	}
	if rangeHeader != "" {
		req.Header.Set("Range", rangeHeader)
	}
	client, err := globalProxyHTTPClient(proxyRaw, 5*time.Minute)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(proxyRaw) == "" {
		if err := netguard.HardenHTTPClient(client, allowedHosts); err != nil {
			return nil, err
		}
	} else {
		client.CheckRedirect = netguard.CheckRedirect(allowedHosts)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: fetch upstream video failed", ErrProviderTemporary)
	}
	return videoContentFromResponse(resp, rangeHeader)
}

func videoContentFromResponse(resp *http.Response, requestedRange string) (*VideoContent, error) {
	if resp == nil || resp.Body == nil {
		return nil, fmt.Errorf("%w: empty upstream video response", ErrProviderTemporary)
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		resp.Body.Close()
		return nil, fmt.Errorf("%w: upstream video status %d", ErrProviderTemporary, resp.StatusCode)
	}
	if resp.StatusCode == http.StatusPartialContent && requestedRange == "" {
		resp.Body.Close()
		return nil, fmt.Errorf("%w: unsolicited partial upstream video", ErrProviderTemporary)
	}
	contentRange := strings.TrimSpace(resp.Header.Get("Content-Range"))
	acceptRanges := strings.TrimSpace(resp.Header.Get("Accept-Ranges"))
	contentLength := resp.ContentLength
	var body io.ReadCloser
	var contentType string
	var guardErr error
	if resp.StatusCode == http.StatusPartialContent {
		body, contentType, guardErr = netguard.GuardPartialResponse(resp, netguard.MediaVideo, netguard.MaxVideoBytes)
	} else {
		body, contentType, guardErr = netguard.GuardResponse(resp, netguard.MediaVideo, netguard.MaxVideoBytes)
	}
	if guardErr != nil {
		return nil, fmt.Errorf("%w: invalid upstream video", ErrProviderTemporary)
	}
	if resp.StatusCode == http.StatusPartialContent && acceptRanges == "" {
		acceptRanges = "bytes"
	}
	return &VideoContent{
		Body: body, ContentType: contentType, StatusCode: resp.StatusCode,
		ContentLength: contentLength, ContentRange: contentRange, AcceptRanges: acceptRanges,
	}, nil
}

// OpenAdminArtifactRange preserves video range metadata for the administrator
// gallery while continuing to return ordinary 200 streams for images.
func (s *V1Service) OpenAdminArtifactRange(ctx context.Context, id, rangeHeader string) (*VideoContent, error) {
	event, err := s.events.GetByID(ctx, strings.TrimSpace(id))
	if err != nil || event == nil || event.Status != "success" || strings.TrimSpace(event.File) == "" {
		if err != nil {
			return nil, err
		}
		return nil, ErrNotFound
	}
	principal := adminArtifactPrincipal(event)
	switch event.Kind {
	case "image":
		body, contentType, openErr := s.OpenImageContent(ctx, principal, event.ID)
		if openErr != nil {
			return nil, openErr
		}
		return &VideoContent{Body: body, ContentType: contentType, StatusCode: http.StatusOK, ContentLength: -1}, nil
	case "video":
		return s.OpenVideoContentRange(ctx, principal, event.ID, rangeHeader)
	default:
		return nil, ErrNotFound
	}
}

func adminArtifactPrincipal(event *model.EventLog) *APIPrincipal {
	if event != nil && strings.TrimSpace(event.APICredentialID) != "" {
		// Ownership checks need only the immutable credential id. Never load or
		// propagate its secret while serving the administrator preview.
		return &APIPrincipal{Credential: &model.APICredential{ID: event.APICredentialID}}
	}
	return &APIPrincipal{TokenType: "admin"}
}

// OpenImageContent streams a no-store image by proxying the stored upstream URL.
// chatgpt URLs are auth-gated (files.oaiusercontent.com — a plain GET 403s), so
// they're fetched through the generating account's token; other providers'
// URLs are public and proxied directly. Access is always scoped to the bearer
// credential that created the event; the opaque event id is not authorization.
func (s *V1Service) OpenImageContent(ctx context.Context, principal *APIPrincipal, id string) (io.ReadCloser, string, error) {
	_ = s.applyGlobalProxy(ctx)
	ev, err := s.events.GetByID(ctx, strings.TrimSpace(id))
	if err != nil {
		return nil, "", err
	}
	if !eventOwnedByPrincipal(ev, principal, "image") {
		// Deliberately collapse ownership mismatches into not-found so event ids
		// cannot be used to enumerate another API credential's artifacts.
		return nil, "", ErrImageTaskNotFound
	}
	file := strings.TrimSpace(ev.File)
	if ev.Status != "success" || file == "" {
		return nil, "", ErrVideoNotReady
	}
	// Persisted API results keep a private RustFS object key on the event. The
	// public event URL reveals neither that key nor its user-owned directory.
	if !strings.Contains(file, "://") {
		resp, getErr := s.store.Get(ctx, file, "")
		if getErr != nil {
			return nil, "", fmt.Errorf("%w: fetch stored image: %v", ErrProviderTemporary, getErr)
		}
		if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
			resp.Body.Close()
			return nil, "", fmt.Errorf("%w: stored image status %d", ErrProviderTemporary, resp.StatusCode)
		}
		contentType := strings.TrimSpace(resp.Header.Get("Content-Type"))
		if contentType == "" {
			contentType = strings.TrimSpace(ev.MimeType)
		}
		if contentType == "" {
			contentType = contentTypeForExt(filepath.Ext(file))
		}
		body, guardedType, guardErr := guardMediaStream(resp.Body, contentType, netguard.MediaImage, netguard.MaxImageBytes)
		if guardErr != nil {
			return nil, "", fmt.Errorf("%w: invalid stored image", ErrProviderTemporary)
		}
		return body, guardedType, nil
	}
	if ev.Provider == "chatgpt" && s.chatgpt != nil {
		// Lazy cache: the first /content hit downloads through the residential
		// proxy and stores a copy under a deterministic key; later hits serve the
		// copy and stop re-spending metered proxy traffic on the same image. This
		// also fixes ChatGPT's estuary download URL going stale (signed/expiring)
		// and permanently 404ing after the signature lapses.
		cacheKey := imageCacheKey(ev.ID)
		if cached, ct, ok := s.openCachedImage(ctx, cacheKey); ok {
			return cached, ct, nil
		}
		acct, _ := s.tokens.Get(ctx, "chatgpt", ev.AccountID)
		if acct == nil || strings.TrimSpace(acct.Value) == "" {
			return nil, "", fmt.Errorf("%w: chatgpt account no longer available for this image", ErrProviderTemporary)
		}
		body, ct, err := s.chatgpt.OpenAsset(ctx, acct.Value, ev.File)
		if err != nil {
			return nil, "", err
		}
		return s.cacheImageStream(ctx, cacheKey, body, ct)
	}
	// grok asset URLs (assets.grok.com) are auth-gated too — stream them with the
	// token of the account that generated the image.
	if ev.Provider == "grok" && s.grok != nil {
		acct, _ := s.tokens.Get(ctx, "grok", ev.AccountID)
		if acct == nil || strings.TrimSpace(acct.Value) == "" {
			return nil, "", fmt.Errorf("%w: grok account no longer available for this image", ErrProviderTemporary)
		}
		body, ct, openErr := s.grok.OpenAsset(ctx, acct.Value, ev.File)
		if openErr != nil {
			return nil, "", openErr
		}
		return guardMediaStream(body, ct, netguard.MediaImage, netguard.MaxImageBytes)
	}
	// Lumina resource-utils URLs are session-bound and short-lived. Fetch them
	// with the exact Cookie account that created the task, then expose the bytes
	// only through this opaque event URL.
	if ev.Provider == "byteplus" && s.byteplus != nil {
		cacheKey := imageCacheKey(ev.ID)
		if cached, ct, ok := s.openCachedImage(ctx, cacheKey); ok {
			return cached, ct, nil
		}
		acct, _ := s.tokens.Get(ctx, "byteplus", ev.AccountID)
		if acct == nil || strings.TrimSpace(acct.Value) == "" {
			return nil, "", fmt.Errorf("%w: byteplus account no longer available for this image", ErrProviderTemporary)
		}
		data, ct, openErr := s.byteplus.OpenAsset(ctx, acct.Value, ev.File)
		if openErr != nil {
			return nil, "", openErr
		}
		if ct != ev.MimeType {
			recordBookkeepingError("persist BytePlus image MIME", s.events.SetMimeType(ctx, ev.ID, ct))
		}
		return s.cacheImageStream(ctx, cacheKey, io.NopCloser(bytes.NewReader(data)), ct)
	}
	// Muse proxies VM workspace files through muse.ai, which needs the browser
	// session of the account that produced the image.
	if ev.Provider == "muse" && s.muse != nil {
		cacheKey := imageCacheKey(ev.ID)
		if cached, ct, ok := s.openCachedImage(ctx, cacheKey); ok {
			return cached, ct, nil
		}
		acct, _ := s.tokens.Get(ctx, "muse", ev.AccountID)
		if acct == nil || strings.TrimSpace(acct.Value) == "" {
			return nil, "", fmt.Errorf("%w: muse account no longer available for this image", ErrProviderTemporary)
		}
		data, ct, openErr := s.muse.OpenAsset(s.museRequestContext(ctx, *acct), acct.Value, ev.File)
		if errors.Is(openErr, muse.ErrAuth) {
			if refreshed, ok := s.refreshMuseToken(ctx, acct.ID, acct.Value); ok {
				data, ct, openErr = s.muse.OpenAsset(s.museRequestContext(ctx, refreshed), refreshed.Value, ev.File)
			}
		}
		if openErr != nil {
			return nil, "", openErr
		}
		return s.cacheImageStream(ctx, cacheKey, io.NopCloser(bytes.NewReader(data)), ct)
	}
	allowedHosts, err := s.assetAllowedHosts(ctx, ev)
	if err != nil {
		return nil, "", err
	}
	assetURL, err := netguard.ValidateAssetURL(ctx, ev.File, allowedHosts)
	if err != nil {
		return nil, "", fmt.Errorf("%w: rejected upstream image URL", ErrProviderTemporary)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, assetURL.String(), nil)
	if err != nil {
		return nil, "", err
	}
	client, err := globalProxyHTTPClient("", 5*time.Minute)
	if err != nil {
		return nil, "", err
	}
	if err := netguard.HardenHTTPClient(client, allowedHosts); err != nil {
		return nil, "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("%w: fetch upstream image failed", ErrProviderTemporary)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, "", fmt.Errorf("%w: upstream image status %d", ErrProviderTemporary, resp.StatusCode)
	}
	body, ct, guardErr := netguard.GuardResponse(resp, netguard.MediaImage, netguard.MaxImageBytes)
	if guardErr != nil {
		return nil, "", fmt.Errorf("%w: invalid upstream image", ErrProviderTemporary)
	}
	return body, ct, nil
}

func (s *V1Service) assetAllowedHosts(ctx context.Context, ev *model.EventLog) ([]string, error) {
	if ev == nil {
		return nil, ErrProviderTemporary
	}
	switch strings.ToLower(strings.TrimSpace(ev.Provider)) {
	case "adobe":
		return staticAssetHosts("adobe"), nil

	default:
		return nil, fmt.Errorf("%w: provider has no artifact host policy", ErrProviderTemporary)
	}
}

func staticAssetHosts(provider string) []string {
	switch provider {
	case "adobe":
		return []string{"adobe.com", "adobe.io", "amazonaws.com", "cloudfront.net"}

	default:
		return nil
	}
}

func downloadPublicArtifact(ctx context.Context, rawURL string, allowedHosts []string, bearer string, kind netguard.MediaKind, maxBytes int64) ([]byte, string, error) {
	return downloadPublicArtifactWithProxy(ctx, rawURL, allowedHosts, bearer, kind, maxBytes, "")
}

func downloadPublicArtifactWithProxy(ctx context.Context, rawURL string, allowedHosts []string, bearer string, kind netguard.MediaKind, maxBytes int64, proxyRaw string) ([]byte, string, error) {
	assetURL, err := netguard.ValidateAssetURL(ctx, rawURL, allowedHosts)
	if err != nil {
		return nil, "", err
	}
	client, err := globalProxyHTTPClient(proxyRaw, 5*time.Minute)
	if err != nil {
		return nil, "", err
	}
	if strings.TrimSpace(proxyRaw) == "" {
		if err := netguard.HardenHTTPClient(client, allowedHosts); err != nil {
			return nil, "", err
		}
	} else {
		// Forward proxies resolve the destination themselves, so IP pinning cannot
		// be applied locally. Keep the public-URL preflight above and validate every
		// redirect before allowing the proxy to follow it.
		client.CheckRedirect = netguard.CheckRedirect(allowedHosts)
	}
	originalHost := strings.ToLower(assetURL.Hostname())
	baseRedirectCheck := client.CheckRedirect
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if err := baseRedirectCheck(req, via); err != nil {
			return err
		}
		req.Header.Del("Authorization")
		if bearer != "" && strings.EqualFold(req.URL.Hostname(), originalHost) {
			req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(bearer))
		}
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, assetURL.String(), nil)
	if err != nil {
		return nil, "", err
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(bearer))
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		resp.Body.Close()
		return nil, "", fmt.Errorf("artifact status %d", resp.StatusCode)
	}
	body, contentType, err := netguard.GuardResponse(resp, kind, maxBytes)
	if err != nil {
		return nil, "", err
	}
	data, err := io.ReadAll(body)
	_ = body.Close()
	if err != nil {
		return nil, "", err
	}
	return data, contentType, nil
}

func readProviderArtifact(body io.ReadCloser, contentType string, kind netguard.MediaKind, maxBytes int64) ([]byte, error) {
	guarded, _, err := guardMediaStream(body, contentType, kind, maxBytes)
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(guarded)
	_ = guarded.Close()
	return data, err
}

// imageCacheKey maps an event ID to the RustFS object key holding a cached copy
// of its no-store generated image. Caching is lazy: the first /content hit
// downloads through the residential proxy and stores a copy, subsequent hits
// serve the copy and stop consuming metered proxy traffic.
func imageCacheKey(eventID string) string {
	return "cache/img/" + strings.TrimSpace(eventID)
}

// openCachedImage returns a cached image stream when one exists. A store read
// error or a miss must never fail the request, so it reports ok=false on both.
func (s *V1Service) openCachedImage(ctx context.Context, key string) (io.ReadCloser, string, bool) {
	if s.store == nil || !s.store.Configured() {
		return nil, "", false
	}
	resp, err := s.store.Get(ctx, key, "")
	if err != nil || resp == nil {
		return nil, "", false
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, "", false
	}
	ct := strings.TrimSpace(resp.Header.Get("Content-Type"))
	if ct == "" {
		ct = "image/png"
	}
	body, guardedType, guardErr := guardMediaStream(resp.Body, ct, netguard.MediaImage, netguard.MaxImageBytes)
	if guardErr != nil {
		return nil, "", false
	}
	return body, guardedType, true
}

// cacheImageStream reads a freshly downloaded image fully, stores a best-effort
// copy under key, and returns the same bytes as a stream so the caller's
// streaming contract is unchanged. A cache write failure never fails the fetch.
func (s *V1Service) cacheImageStream(ctx context.Context, key string, body io.ReadCloser, ct string) (io.ReadCloser, string, error) {
	guarded, guardedType, err := guardMediaStream(body, ct, netguard.MediaImage, netguard.MaxImageBytes)
	if err != nil {
		return nil, "", err
	}
	data, err := io.ReadAll(guarded)
	_ = guarded.Close()
	if err != nil {
		return nil, "", err
	}
	if s.store != nil && s.store.Configured() && len(data) > 0 {
		_ = s.store.Put(ctx, key, data, guardedType)
	}
	return io.NopCloser(bytes.NewReader(data)), guardedType, nil
}

func guardMediaStream(body io.ReadCloser, contentType string, kind netguard.MediaKind, maxBytes int64) (io.ReadCloser, string, error) {
	return netguard.GuardStream(body, contentType, -1, kind, maxBytes)
}

func publicImageContentURL(baseURL, eventID string) string {
	path := "/v1/images/" + strings.TrimSpace(eventID) + "/content"
	if base := strings.TrimRight(strings.TrimSpace(baseURL), "/"); base != "" {
		return base + path
	}
	return path
}

func (s *V1Service) outputBaseURL(requestBaseURL string) string {
	// The only caller is 幻图 in-process, so generated URLs must point back
	// at the in-process host it dialled (http://nexa.internal).
	return strings.TrimRight(strings.TrimSpace(requestBaseURL), "/")
}

func (s *V1Service) videoEventForUser(ctx context.Context, principal *APIPrincipal, id string) (*model.EventLog, error) {
	ev, err := s.events.GetByID(ctx, strings.TrimSpace(id))
	if err != nil {
		return nil, err
	}
	if !eventOwnedByPrincipal(ev, principal, "video") {
		return nil, ErrVideoJobNotFound
	}
	return ev, nil
}

func eventOwnedByPrincipal(ev *model.EventLog, principal *APIPrincipal, kind string) bool {
	if ev == nil || ev.Kind != kind || principal == nil {
		return false
	}
	if principal.TokenType == "admin" {
		return ev.Source == "admin" && strings.TrimSpace(ev.APICredentialID) == ""
	}
	return principal.Credential != nil && strings.TrimSpace(ev.APICredentialID) != "" && ev.APICredentialID == principal.Credential.ID
}

// videoJobStatus maps our event status → OpenAI's (queued|in_progress|completed|
// failed) plus a coarse progress.
func videoJobStatus(ev *model.EventLog) (string, int) {
	switch ev.Status {
	case "success":
		return "completed", 100
	case "failed":
		return "failed", 0
	default:
		if strings.TrimSpace(ev.AccountID) != "" {
			return "in_progress", 50
		}
		return "queued", 0
	}
}

func videoJobObject(id, modelID, status string, progress int, seconds, size string, createdAt, completedAt int64, errMsg string) map[string]any {
	obj := map[string]any{
		"id":         id,
		"object":     "video",
		"model":      modelID,
		"status":     status,
		"progress":   progress,
		"created_at": createdAt,
		"size":       size,
		"seconds":    strings.TrimSuffix(strings.TrimSpace(seconds), "s"),
	}
	if completedAt > 0 {
		obj["completed_at"] = completedAt
	} else {
		obj["completed_at"] = nil
	}
	if errMsg != "" {
		obj["error"] = map[string]any{"message": errMsg}
	} else {
		obj["error"] = nil
	}
	return obj
}

// sizeFromRatioRes reconstructs an OpenAI-style "WxH" label from our stored ratio
// + resolution tier (best-effort; only for display in the job object).
func sizeFromRatioRes(ratio, resolution string) string {
	long := 720
	res := strings.ToUpper(resolution)
	switch {
	case strings.Contains(res, "1080") || strings.Contains(res, "2K"):
		long = 1080
	case strings.Contains(res, "4K") || strings.Contains(res, "2160"):
		long = 2160
	}
	w, h := long, long
	switch strings.TrimSpace(ratio) {
	case "21:9":
		w, h = long, long*9/21
	case "16:9":
		w, h = long, long*9/16
	case "9:16":
		w, h = long*9/16, long
	case "4:3":
		w, h = long, long*3/4
	case "3:4":
		w, h = long*3/4, long
	case "1:1":
		w, h = long, long
	default:
		w, h = long, long*9/16
	}
	return fmt.Sprintf("%dx%d", w, h)
}

func (s *V1Service) prepareImage(ctx context.Context, principal *APIPrincipal, in V1ImageRequest) (*model.ModelConfig, string, string, error) {
	modelID := strings.TrimSpace(in.Model)
	prompt := strings.TrimSpace(in.Prompt)
	if modelID == "" || prompt == "" {
		return nil, "", "", fmt.Errorf("%w: model and prompt are required", ErrUnsupportedParams)
	}
	n := in.N
	if n == 0 {
		n = 1
	}
	if n != 1 {
		return nil, "", "", invalidParameter("n", "n must be 1.", "1")
	}
	modelItem, err := s.models.Get(ctx, modelID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, "", "", ErrUnknownModel
		}
		return nil, "", "", err
	}
	if !modelItem.Enabled || modelItem.Type != "image" {
		return nil, "", "", ErrUnknownModel
	}
	// Reject oversized reference images before any provider/account is selected.
	if err := ensureReferenceSizes(in.ReferenceImages); err != nil {
		return nil, "", "", err
	}
	aspectRatio, resolution := resolveImageSize(modelItem, in)
	operation := "generation"
	if len(in.ReferenceImages) > 0 {
		operation = "edit"
	}
	preflightResolution := resolution
	if imageResolutionDefaulted(in) {
		// Any route may serve the request at its own default resolution.
		preflightResolution = ""
	}
	if _, err := s.firstAvailableRoute(ctx, modelItem.ID, "image", model.RouteRequirements{Operation: operation,
		Ratio: aspectRatio, Resolution: preflightResolution, Quality: in.Quality, ReferenceImages: len(in.ReferenceImages),
		Background: in.Background, OutputFormat: in.OutputFormat}); err != nil {
		if errors.Is(err, ErrUnsupportedParams) {
			// Rejected events predate route selection and omit these fields. Keep
			// bounded parameter diagnostics without prompts, references, or keys.
			log.Printf("image preflight rejected: request_id=%.191q model=%.64q size=%.64q quality=%.16q aspect_ratio=%.32q resolution=%.16q resolved_ratio=%.32q resolved_resolution=%.16q n=%d references=%d",
				in.RequestID, modelItem.ID, in.Size, in.Quality, in.AspectRatio, in.Resolution, aspectRatio, resolution, n, len(in.ReferenceImages))
		}
		return nil, "", "", err
	}
	return modelItem, resolution, aspectRatio, nil
}

// normalizeImageOutput keeps the two non-default outputs a route can declare.
// Empty means the default opaque PNG; any other explicit value is rejected.
func normalizeImageOutput(background, outputFormat string) (string, string, error) {
	background, outputFormat = strings.ToLower(strings.TrimSpace(background)), strings.ToLower(strings.TrimSpace(outputFormat))
	if background != "" && background != "transparent" {
		return "", "", invalidParameter("background", "background supports only transparent; omit it for the default.", "transparent")
	}
	if outputFormat != "" && outputFormat != "gif" {
		return "", "", invalidParameter("output_format", "output_format supports only gif; omit it for the default.", "gif")
	}
	if background != "" && outputFormat != "" {
		return "", "", invalidParameter("background", "transparent background is not available for gif output.")
	}
	return background, outputFormat, nil
}

// checkImageOutput fails a finished ChatGPT image that is not the requested output,
// so the generation is refunded instead of delivering the wrong artifact. A GIF
// request must come back as an animation or as the frame sheet the caller cuts into
// one; a transparent request must really carry an alpha channel, a drawn
// checkerboard does not.
func checkImageOutput(data []byte, background, outputFormat string) error {
	if outputFormat == "gif" {
		if animation, err := gif.DecodeAll(bytes.NewReader(data)); err == nil && len(animation.Image) > 1 {
			return nil
		}
		if checkFrameSheet(data) != nil {
			return invalidParameter("output_format", "这次没有生成可以合成动图的画面，已按失败处理，请重试。")
		}
	}
	if background == "transparent" {
		decoded, _, err := image.Decode(bytes.NewReader(data))
		if opaque, ok := decoded.(interface{ Opaque() bool }); err != nil || !ok || opaque.Opaque() {
			return invalidParameter("background", "这次没有生成透明背景，已按失败处理，请重试。")
		}
	}
	return nil
}

func (s *V1Service) prepareVideo(ctx context.Context, principal *APIPrincipal, in V1VideoRequest) (*model.ModelConfig, string, string, string, error) {
	if in.ReferenceMode != "" && in.ReferenceMode != "asset" && in.ReferenceMode != "frame" {
		return nil, "", "", "", invalidParameter("reference_mode", "reference_mode must be asset or frame.", "asset", "frame")
	}
	if len(in.Keyframes) > 0 {
		if in.Model != "kling-4.0" {
			return nil, "", "", "", invalidParameter("keyframes", "This model does not support separate keyframes.")
		}
		if in.ReferenceMode == "frame" {
			return nil, "", "", "", invalidParameter("reference_mode", "Use keyframes for frames and input_reference for reference images; omit reference_mode.")
		}
		if err := ensureReferenceSizes(in.Keyframes); err != nil {
			return nil, "", "", "", err
		}
	}
	modelID := strings.TrimSpace(in.Model)
	prompt := strings.TrimSpace(in.Prompt)
	duration := strings.TrimSpace(in.Duration)
	if modelID == "" || prompt == "" {
		return nil, "", "", "", fmt.Errorf("%w: model and prompt are required", ErrUnsupportedParams)
	}
	if duration == "" {
		return nil, "", "", "", invalidParameter("duration", "duration is required.")
	}
	modelItem, err := s.models.Get(ctx, modelID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, "", "", "", ErrUnknownModel
		}
		return nil, "", "", "", err
	}
	if !modelItem.Enabled || modelItem.Type != "video" {
		return nil, "", "", "", ErrUnknownModel
	}
	// Validate bytes before account selection; route-specific count constraints
	// are matched as one capability profile below.
	if err := ensureReferenceSizes(in.ReferenceImages); err != nil {
		return nil, "", "", "", err
	}
	if err := validateMediaReferences(in.ReferenceVideos, "video"); err != nil {
		return nil, "", "", "", err
	}
	if err := validateMediaReferences(in.ReferenceAudios, "audio"); err != nil {
		return nil, "", "", "", err
	}
	if len(in.ReferenceVideos) > 0 && (modelItem.ID == "kling-3" || modelItem.ID == "kling-o3" || modelItem.ID == "kling-4.0") && parseDurationSeconds(duration) > 10 {
		return nil, "", "", "", fmt.Errorf("%w: Kling video modification supports 3s to 10s", ErrUnsupportedParams)
	}
	aspectRatio := strings.TrimSpace(strings.ReplaceAll(in.AspectRatio, "x", ":"))
	if aspectRatio == "" {
		aspectRatio = "16:9"
	}
	if modelItem.ID == "kling-4.0" && strings.EqualFold(aspectRatio, "auto") {
		aspectRatio = "16:9"
	}
	resolution := strings.TrimSpace(in.Resolution)
	if resolution == "" {
		resolution = "720p"
	}
	if _, err := s.firstAvailableRoute(ctx, modelItem.ID, "video", model.RouteRequirements{Operation: "generation",
		Ratio: aspectRatio, Resolution: resolution, Duration: duration, ReferenceImages: len(in.ReferenceImages) + len(in.Keyframes), ReferenceMode: in.videoReferenceMode(),
		ReferenceVideos: len(in.ReferenceVideos), ReferenceAudios: len(in.ReferenceAudios), GenerateAudio: in.GenerateAudio}); err != nil {
		return nil, "", "", "", err
	}
	return modelItem, resolution, aspectRatio, duration, nil
}

func (in V1VideoRequest) videoReferenceMode() string {
	if len(in.Keyframes) > 0 {
		if len(in.ReferenceImages) > 0 {
			return "mixed"
		}
		return "frame"
	}
	return in.ReferenceMode
}

func (s *V1Service) userDir(principal *APIPrincipal) string {
	if principal == nil || principal.Credential == nil {
		return "anon"
	}
	return "api-" + sanitizeOwnerName(principal.Credential.ID)
}

// contentTypeForExt maps a file extension to a MIME type for storage uploads.
func contentTypeForExt(ext string) string {
	switch strings.ToLower(strings.TrimPrefix(ext, ".")) {
	case "png":
		return "image/png"
	case "jpg", "jpeg":
		return "image/jpeg"
	case "webp":
		return "image/webp"
	case "avif":
		return "image/avif"
	case "heic", "heif":
		return "image/heic"
	case "gif":
		return "image/gif"
	case "mp4":
		return "video/mp4"
	case "webm":
		return "video/webm"
	case "mov":
		return "video/quicktime"
	default:
		return "application/octet-stream"
	}
}

func detectImageArtifact(raw []byte) (string, string, error) {
	contentType := netguard.DetectMediaType(raw)
	if !strings.HasPrefix(contentType, "image/") || contentType == "image/svg+xml" {
		return "", "", netguard.ErrInvalidMedia
	}
	extension, ok := netguard.MediaExtension(contentType)
	if !ok {
		return "", "", netguard.ErrInvalidMedia
	}
	return contentType, extension, nil
}

func replaceMediaExtension(value, extension string) string {
	value = strings.TrimSpace(value)
	extension = strings.TrimSpace(extension)
	if value == "" || extension == "" {
		return value
	}
	if !strings.HasPrefix(extension, ".") {
		extension = "." + extension
	}
	oldExtension := filepath.Ext(value)
	if oldExtension == "" {
		return value + extension
	}
	return strings.TrimSuffix(value, oldExtension) + extension
}

// allocateOutput builds the object key (= relative path, user-scoped) and the
// directly-downloadable URL pointing at this site's /images proxy. Nothing is
// written here — the bytes are uploaded to RustFS by the caller.
func (s *V1Service) allocateOutput(principal *APIPrincipal, ext, baseURL string) (string, string) {
	userDir := s.userDir(principal)
	filename := time.Now().Format("20060102-150405") + "-" + randomUpper(8) + "." + strings.TrimPrefix(ext, ".")
	relativePath := filepath.ToSlash(filepath.Join(userDir, filename))
	// OpenAI-style clients need a directly-downloadable absolute URL. When the
	// inbound request's base URL is known, build "{scheme}://{host}/images/...";
	// otherwise fall back to the relative path for backward compatibility.
	if base := strings.TrimRight(strings.TrimSpace(baseURL), "/"); base != "" {
		return base + "/images/" + relativePath, relativePath
	}
	return "/images/" + relativePath, relativePath
}

func (s *V1Service) logPendingEvent(ctx context.Context, kind string, modelItem *model.ModelConfig, principal *APIPrincipal, prompt, ratio, resolution, duration string, refs int, file, source string, refFiles []string, deai bool, requestID, responseFormat string, requestFingerprint ...string) (string, error) {
	event := &model.EventLog{
		ID:             "evt-" + randomUpper(24),
		RequestID:      requestID,
		ResponseFormat: strings.ToLower(strings.TrimSpace(responseFormat)),
		TS:             time.Now(),
		Kind:           kind,
		Status:         "pending",
		Phase:          "dispatch",
		Model:          modelItem.EffectiveName(),
		Prompt:         prompt,
		Ratio:          ratio,
		Resolution:     resolution,
		Duration:       duration,
		Refs:           refs,
		DeAI:           deai,
		Source:         source,
		File:           file,
		CreatedAt:      time.Now(),
		UpdatedAt:      time.Now(),
	}
	if len(requestFingerprint) > 0 {
		event.RequestFingerprint = requestFingerprint[0]
	}
	if len(refFiles) > 0 {
		event.RefFiles = jsonArray(refFiles)
	}
	if principal != nil && principal.Credential != nil {
		event.APICredentialID = principal.Credential.ID
	}
	if err := s.events.Create(ctx, event); err != nil {
		return "", err
	}
	return event.ID, nil
}

func adobeErrClass(e error) (bool, bool, bool, bool) {
	return errors.Is(e, adobe.ErrAuth), errors.Is(e, adobe.ErrQuotaExhausted), errors.Is(e, adobe.ErrTemporaryUpstream), errors.Is(e, adobe.ErrDeadUpstream)
}

// noStore url-only mode: adobe returns a presigned image URL (meta["image_url"]);
// skip the download and return it directly.
func (s *V1Service) generateAdobeImage(ctx context.Context, eventID string, modelItem *model.ModelConfig, in V1ImageRequest, aspectRatio, resolution string, noStore bool) ([]byte, string, error) {
	urlOnly := noStore
	if s.adobe == nil {
		return nil, "", errors.New("adobe client not configured")
	}
	s.applyGlobalProxy(ctx)

	active, err := s.loadActivePool(ctx, "adobe", "image", modelItem.ID, in.AccountID)
	if err != nil {
		return nil, "", err
	}
	resolution, err = adobeFreeImageResolution(resolution, in.Quality)
	if err != nil {
		return nil, "", err
	}
	if len(active) == 0 {
		return nil, "", ErrNoProviderAccount
	}

	refs, err := decodeReferenceImages(in.ReferenceImages, max(1, modelItem.MaxReferenceImages))
	if err != nil {
		return nil, "", err
	}

	// Temporary upstream errors fail over to unused accounts; identical
	// signatures stop the wave. Auth/quota also fail over (see runPoolWithFailover).
	var imageURL string
	data, err := s.runPoolWithFailoverPolicy(ctx, eventID, "adobe", active, "image", func(token model.TokenAccount) ([]byte, error) {
		token = s.ensureAdobeIMSMatchesEgress(ctx, token)
		var blobIDs []string
		for _, ref := range refs {
			id, upErr := s.adobe.UploadImage(ctx, token.ID, token.Value, ref, "image/png", "")
			if upErr != nil {
				return nil, upErr
			}
			blobIDs = append(blobIDs, id)
		}
		// GPT Image 2 obtains a fresh generation session inside the provider.
		// Other models retain their existing submission behavior.
		submitARP := token.ARPSessionToken
		if modelItem.ID != "firefly-gpt-image-2" && modelItem.ID != "firefly-gpt-image" {
			submitARP = adobe.SubmissionARPSessionToken(submitARP)
		}
		d, meta, genErr := s.adobe.GenerateImage(ctx, token.ID, token.Value, submitARP, modelItem.ID, in.Prompt, aspectRatio, resolution, in.Quality, blobIDs, false)
		if genErr == nil {
			imageURL = strings.TrimSpace(stringValue(meta["image_url"]))

		}
		return d, genErr
	}, adobeErrClass, func(id string) (model.TokenAccount, bool) {
		return s.refreshAdobeToken(ctx, id)
	}, true, strings.TrimSpace(in.AccountID) == "")
	if err == nil && !urlOnly {
		// Generation and quota settlement have already completed. Keep the URL
		// for diagnostics/recovery and retry only this download, never submission.
		recordBookkeepingError("retain generated image URL", s.events.SetFile(context.WithoutCancel(ctx), eventID, imageURL))
		data, err = downloadGeneratedArtifact(ctx, imageURL, func(ctx context.Context, url string) ([]byte, error) {
			data, _, err := downloadPublicArtifact(ctx, url, staticAssetHosts("adobe"), "", netguard.MediaImage, netguard.MaxImageBytes)
			return data, err
		})
	}
	return data, imageURL, err
}

func (s *V1Service) generateAdobeVideo(ctx context.Context, eventID string, modelItem *model.ModelConfig, in V1VideoRequest, aspectRatio, resolution string, durationSeconds int, downloadResult bool) ([]byte, string, error) {
	if s.adobe == nil {
		return nil, "", errors.New("adobe client not configured")
	}
	s.applyGlobalProxy(ctx)

	active, err := s.loadActivePool(ctx, "adobe", "video", modelItem.ID, in.AccountID)
	if err != nil {
		return nil, "", err
	}
	if len(active) == 0 {
		return nil, "", ErrNoProviderAccount
	}

	refs, err := decodeReferenceImages(in.ReferenceImages, max(1, modelItem.MaxReferenceImages))
	if err != nil {
		return nil, "", err
	}

	engine, upstreamModel := resolveAdobeVideoEngine(modelItem.ID)
	referenceMode := defaultString(in.ReferenceMode, "asset")
	frames, err := decodeReferenceImages(in.Keyframes, max(1, modelItem.MaxReferenceImages))
	if err != nil {
		return nil, "", err
	}

	var videoURL string
	data, err := s.runPoolWithFailoverPolicy(ctx, eventID, "adobe", active, "video", func(token model.TokenAccount) ([]byte, error) {
		token = s.ensureAdobeIMSMatchesEgress(ctx, token)
		inputs := adobe.VideoInputs{GenerateAudio: in.GenerateAudio}
		for _, ref := range refs {
			id, upErr := s.adobe.UploadImage(ctx, token.ID, token.Value, ref, http.DetectContentType(ref), engine)
			if upErr != nil {
				return nil, upErr
			}
			inputs.ImageBlobIDs = append(inputs.ImageBlobIDs, id)
		}
		for _, frame := range frames {
			id, upErr := s.adobe.UploadImage(ctx, token.ID, token.Value, frame, http.DetectContentType(frame), engine)
			if upErr != nil {
				return nil, upErr
			}
			inputs.KeyframeBlobIDs = append(inputs.KeyframeBlobIDs, id)
		}
		for _, ref := range in.ReferenceVideos {
			id, upErr := s.adobe.UploadMedia(ctx, token.ID, token.Value, ref.Data, ref.ContentType, engine, "video")
			if upErr != nil {
				return nil, upErr
			}
			inputs.VideoBlobIDs = append(inputs.VideoBlobIDs, id)
		}
		for _, ref := range in.ReferenceAudios {
			id, upErr := s.adobe.UploadMedia(ctx, token.ID, token.Value, ref.Data, ref.ContentType, engine, "audio")
			if upErr != nil {
				return nil, upErr
			}
			inputs.AudioBlobIDs = append(inputs.AudioBlobIDs, id)
		}
		// Kling/video obtains a fresh Arkose generation session inside the
		// provider (same as GPT Image 2). Do not replace with a local sid-only
		// SubmissionARPSessionToken - that is what Adobe masks as system under load.
		submitARP := token.ARPSessionToken
		bytes, meta, genErr := s.adobe.GenerateVideo(ctx, token.ID, token.Value, submitARP, engine, in.Prompt, aspectRatio, durationSeconds, resolution, referenceMode, upstreamModel, inputs, false)
		if genErr == nil {
			videoURL = strings.TrimSpace(stringValue(meta["video_url"]))
		}
		return bytes, genErr
	}, adobeErrClass, func(id string) (model.TokenAccount, bool) {
		return s.refreshAdobeToken(ctx, id)
	}, true, strings.TrimSpace(in.AccountID) == "")
	if err == nil && downloadResult {
		// Generation already succeeded; keep the URL and retry only download, never resubmit.
		recordBookkeepingError("retain generated video URL", s.events.SetFile(context.WithoutCancel(ctx), eventID, videoURL))
		data, err = downloadGeneratedArtifact(ctx, videoURL, func(ctx context.Context, url string) ([]byte, error) {
			data, _, err := downloadPublicArtifact(ctx, url, staticAssetHosts("adobe"), "", netguard.MediaVideo, netguard.MaxVideoBytes)
			return data, err
		})
	}
	return data, videoURL, err
}

func resolveAdobeVideoEngine(modelID string) (string, string) {
	switch strings.ToLower(strings.TrimSpace(modelID)) {
	case "firefly-kling-4", "kling-4.0", "kling-4", "kling4.0":
		return "kling-v4", ""
	default:
		return "kling-v4", ""
	}
}

func upstreamImageQuality(quality, _ string) string {
	switch normalized := strings.ToLower(strings.TrimSpace(quality)); normalized {
	case "low", "medium", "high":
		return normalized
	default:
		return "low"
	}
}

func upstreamQualityForModel(modelID, quality, resolution string) string {
	if !supportsQualityResolutionModel(modelID) {
		return ""
	}
	return upstreamImageQuality(quality, resolution)
}

// generateGrokVideo runs grok's imagine video pipeline across the grok pool.
// Skip accounts known to be out of credits
// (cached remaining <= 0), and treat an out-of-credits / auth failure as a dead
// account (the grok sso can't be renewed — 失效就失效). Reference images are
// decoded and uploaded by the provider client, so both text-to-video and
// image-to-video requests preserve the caller's media inputs.
func (s *V1Service) generateGrokVideo(ctx context.Context, eventID string, modelItem *model.ModelConfig, in V1VideoRequest, aspectRatio, resolution string, durationSeconds int, downloadResult bool) ([]byte, string, error) {
	if s.grok == nil {
		return nil, "", errors.New("grok client not configured")
	}

	// Optional reference frames (image-to-video), up to the model's max.
	frames, err := decodeReferenceImages(in.ReferenceImages, max(1, modelItem.MaxReferenceImages))
	if err != nil {
		return nil, "", err
	}

	active, err := s.loadActivePool(ctx, "grok", "video", modelItem.ID, in.AccountID)
	if err != nil {
		return nil, "", err
	}
	if len(active) == 0 {
		return nil, "", ErrNoProviderAccount
	}

	res := strings.TrimSpace(resolution)
	if res == "" {
		res = "720p"
	}
	var videoURL string
	data, err := s.runPoolWithFailover(ctx, eventID, "grok", active, "video", func(token model.TokenAccount) ([]byte, error) {
		blob, meta, genErr := s.grok.GenerateVideo(ctx, token.Value, in.Prompt, aspectRatio, res, durationSeconds, frames, false, func(taskURL string) error {
			bookCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			if err := s.models.Dispatch().AcceptLatest(bookCtx, eventID, token.ID, dispatchRouteFromContext(ctx), taskURL); err != nil {
				return err
			}
			recordBookkeepingError("mark Grok video rendering phase", s.events.SetPhase(bookCtx, eventID, "rendering"))
			return nil
		})
		if genErr == nil {
			videoURL = strings.TrimSpace(stringValue(meta["video_url"]))
			if downloadResult {
				body, contentType, openErr := s.grok.OpenAsset(ctx, token.Value, videoURL)
				if openErr != nil {
					return nil, grok.AcceptedFailure(videoURL, openErr)
				}
				blob, genErr = readProviderArtifact(body, contentType, netguard.MediaVideo, netguard.MaxVideoBytes)
				if genErr != nil {
					genErr = grok.AcceptedFailure(videoURL, fmt.Errorf("%w: invalid video artifact", grok.ErrTemporaryUpstream))
				}
			}
		}
		return blob, genErr
	}, grokErrClass, nil, true)
	return data, videoURL, err
}

func grokErrClass(err error) (isAuth, isQuota, isTemporary, isDead bool) {
	if errors.Is(err, grok.ErrTaskAccepted) {
		return false, false, false, false
	}
	return errors.Is(err, grok.ErrAuth), errors.Is(err, grok.ErrQuotaExhausted), errors.Is(err, grok.ErrTemporaryUpstream), false
}

// generateGrokImage runs grok's Lite (fast mode) text-to-image pipeline across
// the grok pool. Same policy as generateGrokVideo: no pre-deduct, skip accounts
// whose cached credits are gone, and treat an out-of-credits / auth failure as a
// dead account (the grok sso can't be renewed). Lite is text-to-image only.
// noStore url-only mode: skip the download and return the grok asset URL, which
// is auth-gated and therefore served through the /content proxy.
func (s *V1Service) generateGrokImage(ctx context.Context, eventID string, modelItem *model.ModelConfig, in V1ImageRequest, aspectRatio string, noStore bool) ([]byte, string, error) {
	urlOnly := noStore
	if s.grok == nil {
		return nil, "", errors.New("grok client not configured")
	}

	active, err := s.loadActivePool(ctx, "grok", "image", modelItem.ID, in.AccountID)
	if err != nil {
		return nil, "", err
	}
	if len(active) == 0 {
		return nil, "", ErrNoProviderAccount
	}

	var imageURL string
	var winnerToken string
	data, err := s.runPoolWithFailover(ctx, eventID, "grok", active, "image", func(token model.TokenAccount) ([]byte, error) {
		blob, meta, genErr := s.grok.GenerateImage(ctx, token.Value, in.Prompt, aspectRatio, false)
		if genErr == nil {
			imageURL = strings.TrimSpace(stringValue(meta["image_url"]))
			winnerToken = token.Value
		}
		return blob, genErr
	}, grokErrClass, nil, true)
	if err == nil && !urlOnly {
		// Generation already completed on Grok; download outside failover so an
		// asset fetch blip never submits a second paid image on another account.
		recordBookkeepingError("retain generated image URL", s.events.SetFile(context.WithoutCancel(ctx), eventID, imageURL))
		data, err = downloadGeneratedArtifact(ctx, imageURL, func(ctx context.Context, url string) ([]byte, error) {
			body, contentType, openErr := s.grok.OpenAsset(ctx, winnerToken, url)
			if openErr != nil {
				return nil, openErr
			}
			return readProviderArtifact(body, contentType, netguard.MediaImage, netguard.MaxImageBytes)
		})
	}
	return data, imageURL, err
}

// chatgpt image URLs are auth-gated (files.oaiusercontent.com — a plain GET
// 403s), so url-only mode returns the URL for the caller to proxy via
// OpenImageContent using the generating account's token.
func (s *V1Service) generateChatGPTImage(ctx context.Context, eventID string, modelItem *model.ModelConfig, in V1ImageRequest, aspectRatio, resolution string, noStore bool) ([]byte, string, error) {
	urlOnly := noStore
	if s.chatgpt == nil {
		return nil, "", errors.New("chatgpt client not configured")
	}

	active, err := s.loadActivePool(ctx, "chatgpt", "image", modelItem.ID, in.AccountID)
	if err != nil {
		return nil, "", err
	}
	if len(active) == 0 {
		return nil, "", ErrNoProviderAccount
	}

	refLimit := modelItem.MaxReferenceImages
	if refLimit <= 0 {
		refLimit = 1
	}
	refs, err := decodeReferenceImages(in.ReferenceImages, refLimit)
	if err != nil {
		return nil, "", err
	}

	// Only failures before submission may fail over. After acknowledgement,
	// retrieval failures keep the same conversation and account for recovery.
	var imageURL string
	data, err := s.runPoolWithFailover(ctx, eventID, "chatgpt", active, "image", func(token model.TokenAccount) ([]byte, error) {
		generationCtx := ctx
		if token.QuotaReserved {
			generationCtx = chatgpt.WithReservedImageQuota(ctx)
		}
		d, meta, genErr := s.chatgpt.GenerateImage(generationCtx, token.Value, in.Prompt, modelItem.ID, aspectRatio, resolution, in.Background, in.OutputFormat, refs, false, func(id string) error {
			bookCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			if err := s.models.Dispatch().AcceptLatest(bookCtx, eventID, token.ID, dispatchRouteFromContext(ctx), id); err != nil {
				return err
			}
			recordBookkeepingError("mark image retrieval phase", s.events.SetPhase(bookCtx, eventID, "retrieving"))
			return nil
		})
		if genErr == nil {
			imageURL = strings.TrimSpace(stringValue(meta["image_url"]))
			if !urlOnly {
				body, contentType, openErr := s.chatgpt.OpenAsset(ctx, token.Value, imageURL)
				if openErr != nil {
					return nil, chatgpt.AcceptedFailure(stringValue(meta["conversation_id"]), openErr)
				}
				d, genErr = readProviderArtifact(body, contentType, netguard.MediaImage, netguard.MaxImageBytes)
				if genErr != nil {
					genErr = chatgpt.AcceptedFailure(stringValue(meta["conversation_id"]), genErr)
				} else if outErr := checkImageOutput(d, in.Background, in.OutputFormat); outErr != nil {
					genErr = chatgpt.AcceptedFailure(stringValue(meta["conversation_id"]), outErr)
				}
			}
		}
		return d, genErr
	}, func(e error) (bool, bool, bool, bool) {
		return errors.Is(e, chatgpt.ErrAuth), errors.Is(e, chatgpt.ErrQuotaExhausted), errors.Is(e, chatgpt.ErrTemporaryUpstream), false
	}, nil, true) // chatgpt token IS the credential — no cookie to refresh; switch accounts on transient errors
	return data, imageURL, err
}

// generateMuseImage runs one Muse image turn through the normal account-pool
// scheduler. Muse generates inside the account's cloud VM, so a turn that was
// accepted but never observed must never be resubmitted.
func (s *V1Service) generateMuseImage(ctx context.Context, eventID string, modelItem *model.ModelConfig, in V1ImageRequest, aspectRatio, resolution string, noStore bool) ([]byte, string, error) {
	if s.muse == nil {
		return nil, "", errors.New("muse client not configured")
	}
	active, err := s.loadActivePool(ctx, "muse", "image", modelItem.ID, in.AccountID)
	if err != nil {
		return nil, "", err
	}
	if len(active) == 0 {
		return nil, "", ErrNoProviderAccount
	}
	refLimit := modelItem.MaxReferenceImages
	if refLimit <= 0 {
		refLimit = 1
	}
	refs, err := decodeReferenceImages(in.ReferenceImages, refLimit)
	if err != nil {
		return nil, "", err
	}
	request := muse.ImageRequest{
		Model:          modelItem.ID,
		Prompt:         in.Prompt,
		Size:           resolution,
		Resolution:     resolution,
		AspectRatio:    aspectRatio,
		Quality:        in.Quality,
		References:     refs,
		DownloadResult: !noStore,
	}
	var imageURL string
	var failedCookie string
	data, err := s.runPoolWithFailover(ctx, eventID, "muse", active, "image", func(token model.TokenAccount) ([]byte, error) {
		failedCookie = token.Value
		result, meta, genErr := s.muse.GenerateImage(s.museRequestContext(ctx, token), token.Value, request)
		if genErr != nil {
			log.Printf("account pool: muse image event=%s account=%s failed (%s)", eventID, token.ID, muse.FailureSummary(genErr))
		} else {
			imageURL = strings.TrimSpace(stringValue(meta["image_url"]))
		}
		return result, genErr
	}, museErrClass, func(id string) (model.TokenAccount, bool) {
		return s.refreshMuseToken(ctx, id, failedCookie)
	}, true)
	return data, imageURL, err
}

// generateMuseVideo runs one Muse video turn through the normal account-pool
// scheduler. Muse generates 4s–30s 720p MP4 with synthesized audio inside the
// account's cloud VM and accepts up to 20 reference images, 5 reference videos,
// and 5 reference audios (30 total).
func (s *V1Service) generateMuseVideo(ctx context.Context, eventID string, modelItem *model.ModelConfig, in V1VideoRequest, aspectRatio, resolution string, durationSeconds int, downloadResult bool) ([]byte, string, error) {
	if s.muse == nil {
		return nil, "", errors.New("muse client not configured")
	}
	active, err := s.loadActivePool(ctx, "muse", "video", modelItem.ID, in.AccountID)
	if err != nil {
		return nil, "", err
	}
	if len(active) == 0 {
		return nil, "", ErrNoProviderAccount
	}
	refLimit := modelItem.MaxReferenceImages
	if refLimit <= 0 {
		refLimit = 20
	}
	rawRefs := make([]string, 0, len(in.ReferenceImages)+len(in.Keyframes))
	rawRefs = append(rawRefs, in.ReferenceImages...)
	rawRefs = append(rawRefs, in.Keyframes...)
	refs, err := decodeReferenceImages(rawRefs, refLimit)
	if err != nil {
		return nil, "", err
	}
	videoRefs := make([]muse.MediaReference, 0, len(in.ReferenceVideos))
	for _, ref := range in.ReferenceVideos {
		videoRefs = append(videoRefs, muse.MediaReference{Data: ref.Data, ContentType: ref.ContentType, Filename: ref.Filename})
	}
	audioRefs := make([]muse.MediaReference, 0, len(in.ReferenceAudios))
	for _, ref := range in.ReferenceAudios {
		audioRefs = append(audioRefs, muse.MediaReference{Data: ref.Data, ContentType: ref.ContentType, Filename: ref.Filename})
	}
	request := muse.VideoRequest{
		Model:           modelItem.ID,
		Prompt:          in.Prompt,
		AspectRatio:     aspectRatio,
		Resolution:      resolution,
		DurationSeconds: durationSeconds,
		GenerateAudio:   in.GenerateAudio,
		References:      refs,
		VideoReferences: videoRefs,
		AudioReferences: audioRefs,
		DownloadResult:  downloadResult,
	}
	var videoURL string
	var failedCookie string
	data, err := s.runPoolWithFailover(ctx, eventID, "muse", active, "video", func(token model.TokenAccount) ([]byte, error) {
		failedCookie = token.Value
		result, meta, genErr := s.muse.GenerateVideo(s.museRequestContext(ctx, token), token.Value, request)
		if genErr != nil {
			log.Printf("account pool: muse video event=%s account=%s failed (%s)", eventID, token.ID, muse.FailureSummary(genErr))
		} else {
			videoURL = strings.TrimSpace(stringValue(meta["video_url"]))
		}
		return result, genErr
	}, museErrClass, func(id string) (model.TokenAccount, bool) {
		return s.refreshMuseToken(ctx, id, failedCookie)
	}, true)
	return data, videoURL, err
}

func museErrClass(err error) (isAuth, isQuota, isTemporary, isDead bool) {
	if errors.Is(err, muse.ErrTaskSubmissionUnknown) || errors.Is(err, muse.ErrTaskFailed) || errors.Is(err, muse.ErrContentPolicy) {
		return false, false, false, false
	}
	if errors.Is(err, muse.ErrNotActivated) || errors.Is(err, muse.ErrVMDisabled) || errors.Is(err, muse.ErrConfidentialVM) {
		return false, false, false, true
	}
	return errors.Is(err, muse.ErrAuth), errors.Is(err, muse.ErrQuotaExhausted), errors.Is(err, muse.ErrTemporaryUpstream), false
}

// generateBytePlusImage runs one of the five Lumina image models through the
// normal account-pool scheduler. The provider client owns the closed model
// mapping, request-specific defaults, ImageX reference uploads, polling and
// authenticated artifact download.
func (s *V1Service) generateBytePlusImage(ctx context.Context, eventID string, modelItem *model.ModelConfig, in V1ImageRequest, aspectRatio, resolution string, noStore bool) ([]byte, string, error) {
	if s.byteplus == nil {
		return nil, "", errors.New("byteplus client not configured")
	}
	refLimit := modelItem.MaxReferenceImages
	if refLimit <= 0 {
		refLimit = 14
	}
	refs, err := decodeReferenceImages(in.ReferenceImages, refLimit)
	if err != nil {
		return nil, "", err
	}

	modelKey := strings.TrimSpace(modelItem.ID)
	if strings.TrimSpace(modelItem.UpstreamModel) != "" {
		modelKey = strings.TrimSpace(modelItem.UpstreamModel)
	}
	request := byteplus.ImageRequest{
		Model:       modelKey,
		Prompt:      in.Prompt,
		Size:        resolution,
		AspectRatio: aspectRatio,
		Quality:     upstreamQualityForModel(modelItem.ID, in.Quality, resolution),
		References:  refs,
	}
	requiredCredits, err := byteplus.RequiredCredits(request)
	if err != nil {
		return nil, "", fmt.Errorf("%w: %v", ErrUnsupportedParams, err)
	}
	ctx = withDispatchCost(ctx, requiredCredits)
	active, err := s.loadActivePool(ctx, "byteplus", "image", modelItem.ID, in.AccountID)
	if err != nil {
		return nil, "", err
	}
	active, knownInsufficient := filterBytePlusAccountsByCredits(active, requiredCredits)
	if len(active) == 0 {
		if knownInsufficient {
			return nil, "", byteplus.ErrQuotaExhausted
		}
		return nil, "", ErrNoProviderAccount
	}
	s.prioritizeBytePlusAccounts(active)
	providerModel, providerModelOK := byteplus.LookupModel(request.Model)
	verifyBetaNoCharge := providerModelOK && providerModel.Key == byteplus.ModelGPTImage2

	var imageURL string
	data, err := s.runPoolWithFailover(ctx, eventID, "byteplus", active, "image", func(token model.TokenAccount) ([]byte, error) {
		beforeBalance, beforeBalanceKnown := 0.0, false
		if verifyBetaNoCharge {
			beforeBalance, beforeBalanceKnown = s.probeBytePlusRemaining(ctx, token)
		}
		request.DownloadResult = !noStore
		result, meta, genErr := s.byteplus.GenerateImage(ctx, token.Value, request)
		if genErr == nil {
			imageURL = strings.TrimSpace(stringValue(meta["image_url"]))
			return result, nil
		}
		if errors.Is(genErr, byteplus.ErrRetryableTaskFailed) && beforeBalanceKnown &&
			s.bytePlusBetaFailureUncharged(ctx, token, beforeBalance) {
			genErr = verifiedBytePlusRetry(genErr, beforeBalance)
		}

		// Accepted or submission-ambiguous requests remain non-replayable unless the
		// exact GPT Image 2 beta verdict also carries the private no-charge proof.
		if byteplusNoResubmit(genErr) {
			return nil, genErr
		}
		return result, genErr
	}, byteplusErrClass, nil, true)
	return data, imageURL, err
}

const bytePlusBillingConfirmationDelay = 2 * time.Second

func (s *V1Service) probeBytePlusRemaining(parent context.Context, token model.TokenAccount) (float64, bool) {
	if s.byteplus == nil || strings.TrimSpace(token.Value) == "" || parent.Err() != nil {
		return 0, false
	}
	probeCtx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()
	data, err := runQuotaRefresh(probeCtx, s.models.Quotas(), "byteplus", token.ID, repo.QuotaProbeVerification, nil, func(ctx context.Context) (map[string]any, error) {
		return s.byteplus.FetchCreditsBalance(ctx, token.Value)
	})
	if err != nil || data == nil || boolValueWithDefault(data["unknown"], false) || boolValueWithDefault(data["auth_failed"], false) {
		return 0, false
	}
	remaining, ok := anyFloat(data["remaining"])
	return remaining, ok && remaining >= 0
}

// bytePlusBetaFailureUncharged requires two fresh post-failure snapshots. A
// delayed or unknown billing result fails closed and keeps ErrTaskAccepted's
// no-resubmit behavior.
func (s *V1Service) bytePlusBetaFailureUncharged(ctx context.Context, token model.TokenAccount, before float64) bool {
	after, ok := s.probeBytePlusRemaining(ctx, token)
	if !ok || math.Abs(after-before) > 1e-9 {
		return false
	}
	timer := time.NewTimer(bytePlusBillingConfirmationDelay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
	}
	confirmed, ok := s.probeBytePlusRemaining(ctx, token)
	return ok && math.Abs(confirmed-before) <= 1e-9
}

// filterBytePlusAccountsByCredits keeps legacy accounts with an unknown balance
// eligible, but never submits a request to an account whose known available
// balance is below this model/size/reference combination's exact upstream cost.
func filterBytePlusAccountsByCredits(items []model.TokenAccount, required float64) ([]model.TokenAccount, bool) {
	eligible := make([]model.TokenAccount, 0, len(items))
	knownInsufficient := false
	for _, item := range items {
		if remaining, ok := jsonMapFloat(item.Meta, "cached_quota_remaining"); ok && remaining+0.000001 < required {
			knownInsufficient = true
			continue
		}
		eligible = append(eligible, item)
	}
	return eligible, knownInsufficient
}

// prioritizeBytePlusAccounts uses best-fit balance ordering within the existing
// cooling/weight groups. Cheap models drain smaller balances first, preserving
// high-credit accounts for GPT Image 2's 96/230-point requests; unknown balances
// remain a compatibility fallback behind known-sufficient accounts.
func (s *V1Service) prioritizeBytePlusAccounts(items []model.TokenAccount) {
	if len(items) < 2 {
		return
	}
	cooling := make(map[string]bool, len(items))
	for _, item := range items {
		cooling[item.ID] = s.accountCooling("byteplus", item.ID)
	}
	sort.SliceStable(items, func(i, j int) bool {
		if cooling[items[i].ID] != cooling[items[j].ID] {
			return !cooling[items[i].ID]
		}
		if items[i].Weight != items[j].Weight {
			return items[i].Weight > items[j].Weight
		}
		left, leftKnown := jsonMapFloat(items[i].Meta, "cached_quota_remaining")
		right, rightKnown := jsonMapFloat(items[j].Meta, "cached_quota_remaining")
		if leftKnown != rightKnown {
			return leftKnown
		}
		return leftKnown && left < right
	})
}

func byteplusErrClass(err error) (isAuth, isQuota, isTemporary, isDead bool) {
	// The provider still exposes ErrTaskAccepted for audit and conservative
	// callers. This one exact terminal failure is the account-level exception.
	if bytePlusBetaRetryVerified(err) {
		return false, false, true, false
	}
	// An accepted task or an ambiguous create response may both already represent
	// a paid task. Neither may move to another account or replay create_task.
	if byteplusNoResubmit(err) {
		return false, false, false, false
	}
	return errors.Is(err, byteplus.ErrAuth), errors.Is(err, byteplus.ErrQuotaExhausted), errors.Is(err, byteplus.ErrTemporaryUpstream), false
}

func bytePlusBetaRetryVerified(err error) bool {
	return errors.Is(err, byteplus.ErrRetryableTaskFailed) && errors.Is(err, errBytePlusRetryVerified)
}

func byteplusNoResubmit(err error) bool {
	return errors.Is(err, byteplus.ErrTaskAccepted) || errors.Is(err, byteplus.ErrTaskSubmissionUnknown)
}

// ensureReferenceSizes rejects any reference image over the byte cap BEFORE
// charging, so an oversized image fails fast (no charge, no pending-log churn)
// across every entry path — session /generate, API-key /v1, and admin /test.
// decodeReferenceImages re-checks at decode time as a backstop; this mirrors its
// base64 length pre-check (decoded ≈ len(b64)*3/4).
func ensureReferenceSizes(inputs []string) error {
	for _, raw := range inputs {
		v := strings.TrimSpace(raw)
		if v == "" {
			continue
		}
		if (len(v)*3)/4 > maxReferenceImageBytes {
			return ErrReferenceTooLarge
		}
	}
	return nil
}

func validateMediaReferences(inputs []MediaReference, kind string) error {
	for _, ref := range inputs {
		if len(ref.Data) == 0 {
			return fmt.Errorf("empty reference %s", kind)
		}
		contentType := strings.ToLower(strings.TrimSpace(strings.Split(ref.ContentType, ";")[0]))
		switch kind {
		case "video":
			if len(ref.Data) > maxReferenceVideoBytes {
				return ErrReferenceVideoTooLarge
			}
			if contentType != "video/mp4" && contentType != "video/quicktime" && contentType != "video/mov" && contentType != "video/webm" {
				return fmt.Errorf("%w: reference video must be MP4, MOV, or WebM", ErrUnsupportedParams)
			}
		case "audio":
			if len(ref.Data) > maxReferenceAudioBytes {
				return ErrReferenceAudioTooLarge
			}
			switch contentType {
			case "audio/mpeg", "audio/mp3", "audio/wav", "audio/x-wav", "audio/mp4", "audio/aac", "audio/x-m4a", "audio/ogg", "audio/flac":
			default:
				return fmt.Errorf("%w: unsupported reference audio format", ErrUnsupportedParams)
			}
		}
	}
	return nil
}

func decodeReferenceImages(inputs []string, limit int) ([][]byte, error) {
	if limit <= 0 {
		limit = 1
	}
	if len(inputs) > limit {
		return nil, errors.New("too many reference images")
	}
	out := make([][]byte, 0, len(inputs))
	for _, raw := range inputs {
		v := strings.TrimSpace(raw)
		if v == "" {
			continue
		}
		// JSON requests may use either raw base64 or a data URL. The data URL's
		// declared MIME is intentionally ignored; payload magic and a real decoder
		// are authoritative.
		if strings.HasPrefix(strings.ToLower(v), "data:") {
			comma := strings.IndexByte(v, ',')
			if comma <= 5 || !strings.Contains(strings.ToLower(v[:comma]), ";base64") {
				return nil, fmt.Errorf("%w: invalid reference image encoding", ErrUnsupportedParams)
			}
			v = strings.TrimSpace(v[comma+1:])
		}
		// decoded size ≈ len(b64) * 3 / 4 — reject oversized payloads up front,
		// before allocating the decoded buffer.
		if (len(v)*3)/4 > maxReferenceImageBytes {
			return nil, ErrReferenceTooLarge
		}
		data, err := base64.StdEncoding.DecodeString(v)
		if err != nil {
			data, err = base64.RawStdEncoding.DecodeString(v)
			if err != nil {
				return nil, fmt.Errorf("%w: invalid reference image encoding", ErrUnsupportedParams)
			}
		}
		if len(data) == 0 {
			return nil, fmt.Errorf("%w: empty reference image", ErrUnsupportedParams)
		}
		if len(data) > maxReferenceImageBytes {
			return nil, ErrReferenceTooLarge
		}
		actualType := netguard.DetectMediaType(data)
		switch actualType {
		case "image/png", "image/jpeg", "image/gif", "image/webp":
			// These formats are registered with image.Decode by the service package.
			// Normalize every provider input to PNG so Adobe/Runway/Custom and other
			// fixed image/png upload paths never lie about JPEG/GIF/WebP bytes.
		default:
			return nil, fmt.Errorf("%w: unsupported reference image format", ErrUnsupportedParams)
		}
		config, _, configErr := image.DecodeConfig(bytes.NewReader(data))
		if configErr != nil || config.Width <= 0 || config.Height <= 0 {
			return nil, fmt.Errorf("%w: reference image dimensions are invalid", ErrUnsupportedParams)
		}
		if int64(config.Width)*int64(config.Height) > maxReferencePixels {
			return nil, ErrReferenceTooLarge
		}
		decoded, _, decodeErr := image.Decode(bytes.NewReader(data))
		if decodeErr != nil {
			return nil, fmt.Errorf("%w: reference image is not decodable", ErrUnsupportedParams)
		}
		var encoded bytes.Buffer
		if encodeErr := png.Encode(&encoded, decoded); encodeErr != nil {
			return nil, fmt.Errorf("%w: reference image normalization failed", ErrUnsupportedParams)
		}
		if encoded.Len() > maxReferenceImageBytes {
			return nil, ErrReferenceTooLarge
		}
		out = append(out, encoded.Bytes())
	}
	return out, nil
}

func parseImageSize(size, aspectRatio, resolution string) (string, string) {
	ar := strings.TrimSpace(strings.ReplaceAll(aspectRatio, "x", ":"))
	rs := strings.TrimSpace(resolution)
	if size != "" && strings.Contains(strings.ToLower(size), "x") {
		var w, h int
		_, _ = fmt.Sscanf(strings.ToLower(size), "%dx%d", &w, &h)
		if w > 0 && h > 0 {
			if ar == "" {
				ar = guessRatio(w, h)
			}
			if rs == "" {
				maxEdge := w
				if h > maxEdge {
					maxEdge = h
				}
				switch {
				case maxEdge >= 3500:
					rs = "4K"
				case maxEdge >= 1800:
					rs = "2K"
				default:
					rs = "1K"
				}
			}
		}
	}
	if ar == "" {
		ar = "1:1"
	}
	if rs == "" {
		rs = "2K"
	}
	return ar, rs
}

func resolveImageSize(item *model.ModelConfig, in V1ImageRequest) (string, string) {
	return parseImageSize(in.Size, in.AspectRatio, in.Resolution)
}

// Pixel resolution and free-taste quality are independent dimensions.
func adobeFreeImageResolution(resolution, quality string) (string, error) {
	r := strings.ToUpper(strings.TrimSpace(resolution))
	switch strings.ToLower(strings.TrimSpace(quality)) {
	case "", "auto", "low", "medium":
	default:
		return "", fmt.Errorf("%w: adobe free GPT Image 2 supports low/medium quality only", ErrUnsupportedParams)
	}
	if r == "" {
		r = "1K"
	}
	if r != "1K" && r != "2K" {
		return "", fmt.Errorf("%w: adobe GPT Image 2 supports 1K/2K resolution only", ErrUnsupportedParams)
	}
	return r, nil
}

// imageResolutionDefaulted reports whether the client left the resolution to
// the server (no resolution and no pixel size, or size "auto"). Each route then
// uses its own default (see routeImageResolution) instead of one model-wide
// value, so a 1K-only route and a 2K/4K route can serve the same request.
func imageResolutionDefaulted(in V1ImageRequest) bool {
	if strings.TrimSpace(in.Resolution) != "" {
		return false
	}
	size := strings.TrimSpace(in.Size)
	return size == "" || strings.EqualFold(size, "auto")
}

// routeImageResolution picks the resolution sent to one route. An explicit
// resolution is kept. A defaulted one keeps the generic default when the route
// supports it and otherwise falls back to the route's first listed resolution
// (e.g. 1K for the ChatGPT route), driven purely by route capabilities.
func routeImageResolution(route model.ModelRoute, req model.RouteRequirements, generic string, defaulted bool) string {
	if !defaulted {
		return generic
	}
	if route.Provider == "adobe" && route.LogicalModelID == "gpt-image-2" {
		generic = "1K"
	}
	fallback := ""
	for _, profile := range model.DecodeCapabilityProfiles(route.Capabilities) {
		probe := req
		probe.Resolution = generic
		if routeProfileSupports(profile, probe) {
			return generic
		}
		probe.Resolution = ""
		if fallback == "" && routeProfileSupports(profile, probe) && len(profile.Resolutions) > 0 {
			fallback = profile.Resolutions[0]
		}
	}
	if fallback == "" {
		return generic
	}
	return fallback
}

func routeProfileSupports(profile model.CapabilityProfile, req model.RouteRequirements) bool {
	return profile.Supports(req)
}

func supportsQualityResolutionModel(modelID string) bool {
	switch strings.ToLower(strings.TrimSpace(modelID)) {
	case "gpt-image-2", "firefly-gpt-image-2", "lumina-gpt-image-2":
		return true
	default:
		return false
	}
}

func guessRatio(w, h int) string {
	type candidate struct {
		W int
		H int
	}
	// The 17 ratios actually used across our models. Must stay in sync with the
	// supported aspect ratios and the documentation, so a
	// /v1 `size` maps to exactly one of them. 9:21 is intentionally absent —
	// no image provider accepts it (Runway 400s on it). snapRatio then clamps
	// the guess to the target model's own supported list.
	candidates := []candidate{
		{1, 1},
		{5, 4}, {4, 3}, {3, 2}, {16, 9}, {2, 1}, {21, 9}, {3, 1}, {4, 1}, {8, 1}, // 横
		{4, 5}, {3, 4}, {2, 3}, {9, 16}, {1, 3}, {1, 4}, {1, 8}, // 竖
	}
	best := candidates[0]
	bestDelta := absFloat(float64(w)/float64(h) - float64(best.W)/float64(best.H))
	for _, item := range candidates[1:] {
		delta := absFloat(float64(w)/float64(h) - float64(item.W)/float64(item.H))
		if delta < bestDelta {
			best = item
			bestDelta = delta
		}
	}
	return fmt.Sprintf("%d:%d", best.W, best.H)
}

// deaiEnabled reports whether the 去AI特征 feature is switched on in system
// settings (default off). When off, an incoming deai flag is ignored entirely.
func (s *V1Service) deaiEnabled(ctx context.Context) bool {
	if s.settings == nil {
		return false
	}
	raw, err := s.settings.GetValue(ctx, "deai.enabled")
	if err != nil {
		return false
	}
	return parseBoolSetting(raw, false)
}

func jsonMapFloat(m map[string]any, key string) (float64, bool) {
	if m == nil {
		return 0, false
	}
	v, ok := m[key]
	if !ok || v == nil {
		return 0, false
	}
	return anyFloat(v)
}

func anyFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case json.Number:
		// datatypes.JSONMap.Scan decodes with UseNumber(), so values loaded from
		// the DB arrive as json.Number — NOT float64. Without this case every
		// price read back from Postgres looked "unpriced".
		if f, err := x.Float64(); err == nil {
			return f, true
		}
	case string:
		var out float64
		if _, err := fmt.Sscanf(strings.TrimSpace(x), "%f", &out); err == nil {
			return out, true
		}
	}
	return 0, false
}

func canonicalQuotaNumber(value float64) any {
	if value == float64(int(value)) {
		return int(value)
	}
	return value
}

func sanitizeOwnerName(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range v {
		switch {
		case r >= 'a' && r <= 'z':
			b.WriteRune(r)
		case r >= 'A' && r <= 'Z':
			b.WriteRune(r)
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		}
	}
	return b.String()
}

func parseDurationSeconds(raw string) int {
	raw = strings.ToLower(strings.TrimSpace(raw))
	raw = strings.TrimSuffix(raw, "s")
	var n int
	if _, err := fmt.Sscanf(raw, "%d", &n); err != nil || n <= 0 {
		return 5
	}
	return n
}

func absFloat(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

func principalCredits(principal *APIPrincipal) float64 {
	return 0
}

// rotateRoundRobin orders the active accounts by a stable key (ID) and rotates
// the slice in place so iteration begins at the pool's current cursor position,
// then advances the cursor. This is strict round-robin: account selection
// cycles in fixed order regardless of fails or last_used, except that accounts
// inside their post-failure cooldown are moved to the back. The fall-through
// retry chain is preserved — on failure the caller's loop simply continues to
// the next account in rotation order.
// pinTestAccount narrows account selection to the single account requested by
// an admin 账号生图测试. The pinned account is taken from the pool's full list
// (bypassing active/dead/limited filters) so a limited or disabled account can
// still be probed. Returns nil when the account isn't in this pool.
// withPinnedAccountProvider scopes admin capability tests to the selected
// account's provider pool. That surfaces providers_enabled=false as
// ErrProviderDisabled instead of a misleading pin/account mismatch after other
// pools remain schedulable for the same logical model.
func (s *V1Service) withPinnedAccountProvider(ctx context.Context, accountID string) (context.Context, error) {
	accountID = strings.TrimSpace(accountID)
	if accountID == "" || s.tokens == nil {
		return ctx, nil
	}
	identities, err := s.tokens.ListIdentityByIDs(ctx, []string{accountID})
	if err != nil {
		return ctx, err
	}
	if len(identities) == 0 {
		return ctx, ErrNoProviderAccount
	}
	pool := normalizePool(identities[0].Pool)
	if pool == "" || isDeferredAccountProvider(pool) {
		return ctx, ErrNoProviderAccount
	}
	if s.settings != nil {
		enabled, enableErr := providerEnabled(ctx, s.settings, pool)
		if enableErr != nil {
			return ctx, enableErr
		}
		if !enabled {
			return ctx, ErrProviderDisabled
		}
	}
	return WithPreferredProvider(ctx, pool), nil
}

func pinTestAccount(items, active []model.TokenAccount, accountID string) []model.TokenAccount {
	id := strings.TrimSpace(accountID)
	if id == "" {
		return active
	}
	for _, item := range items {
		if item.ID == id && (item.SchedulingStub || strings.TrimSpace(item.Value) != "") {
			return []model.TokenAccount{item}
		}
	}
	return nil
}

// Ordinary (free / ~10-credit) Adobe accounts run GPT Image 2 (1K/2K) and
// Kling 4.0 (720p / 4–8s). Paid points accounts are scheduled separately for
// images; for video they share the same closed Kling 4.0 route. Admin-pinned
// tests bypass the normal active filters but still call this helper only while
// constructing the non-pinned scheduler pool.
func adobeAccountSupportsModel(item model.TokenAccount, modelID, kind string) bool {
	_ = item
	id := strings.ToLower(strings.TrimSpace(modelID))
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "image":
		switch id {
		case "firefly-gpt-image-2", "firefly-gpt-image", "gpt-image-2":
			return true
		default:
			return false
		}
	case "video":
		switch id {
		case "firefly-kling-4", "kling-4.0", "kling-4", "kling4.0":
			return true
		default:
			// Points accounts previously unlocked extra partner video runtimes;
			// keep that gate for any future adobe video route that re-enters the catalog.
			return adobePointsAccount(item)
		}
	default:
		return false
	}
}

func adobePointsAccount(item model.TokenAccount) bool {
	total, ok := jsonMapInt(item.Meta, "cached_quota_total")
	return ok && total >= 10000
}
