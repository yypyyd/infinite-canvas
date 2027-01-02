package muse

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/yypyyd/infinite-canvas/gateway/internal/netguard"
)

const (
	uploadChunkBytes       = 512 << 10
	maxReferenceBytes      = 25 << 20
	maxReferenceVideoBytes = 200 << 20
	maxReferenceAudioBytes = 50 << 20
	maxAssetBytes          = 128 << 20
	defaultTurnTimeout     = 10 * time.Minute
	assetDownloadWait      = 3 * time.Minute
)

// ImageRequest mirrors the provider-neutral image request used by the other
// native providers. muse has no structured generation parameters: aspect ratio
// is appended to the prompt as a natural-language requirement and the remaining
// fields are ignored.
type ImageRequest struct {
	Model          string
	Prompt         string
	Size           string
	Resolution     string
	AspectRatio    string
	Quality        string
	Seed           int64
	References     [][]byte
	DownloadResult bool
}

// chatEvent is the subscription envelope. The event name lives on the envelope,
// not inside the payload.
type chatEvent struct {
	Event   string          `json:"event"`
	Payload json.RawMessage `json:"payload"`
}

type eventPayload struct {
	MessageID string         `json:"message_id"`
	SessionID string         `json:"session_id"`
	TaskID    string         `json:"task_id"`
	Status    string         `json:"status"`
	Kind      string         `json:"kind"`
	ImagePath string         `json:"image_path"`
	Text      string         `json:"text"`
	Delta     string         `json:"delta"`
	Content   string         `json:"content"`
	Resources []turnResource `json:"resources"`
	Data      struct {
		Images []mediaImage `json:"images"`
		Videos []mediaImage `json:"videos"`
	} `json:"data"`
}

type turnResource struct {
	Kind     string `json:"kind"`
	URI      string `json:"uri"`
	MimeType string `json:"mime_type"`
	Metadata string `json:"metadata"`
}

type mediaImage struct {
	Path     string            `json:"path"`
	Mime     string            `json:"mime"`
	ByteLen  int64             `json:"byte_len"`
	Width    int               `json:"width"`
	Height   int               `json:"height"`
	Missing  bool              `json:"missing"`
	Variants map[string]string `json:"variants"`
}

// turnAck is the single record chat.stream answers with: it identifies the user
// message the VM accepted, which is what correlates the later events.
type turnAck struct {
	MessageID string `json:"message_id"`
	SessionID string `json:"session_id"`
}

// GenerateImage sends one chat turn to the account's VM agent and waits for the
// artifact it produces. Because the agent runs the generation, a lost tunnel
// after the turn was accepted leaves the outcome unknown and must not be
// retried by resubmitting the prompt.
func (c *Client) GenerateImage(ctx context.Context, cookie string, request ImageRequest) ([]byte, map[string]any, error) {
	prompt := strings.TrimSpace(request.Prompt)
	if prompt == "" {
		return nil, nil, fmt.Errorf("%w: prompt is required", ErrInvalidParams)
	}
	return c.runMediaTurn(ctx, cookie, buildPrompt(prompt, request), request.References, nil, nil, defaultTurnTimeout, "image", request.DownloadResult)
}

func (c *Client) runMediaTurn(ctx context.Context, cookie, promptText string, references [][]byte, videoReferences, audioReferences []MediaReference, timeout time.Duration, wantKind string, downloadResult bool) ([]byte, map[string]any, error) {
	cookie = normalizeCookie(cookie)
	if !IsMuseCookie(cookie) {
		return nil, nil, ErrAuth
	}
	for index, raw := range references {
		if len(raw) == 0 {
			return nil, nil, fmt.Errorf("%w: reference image %d is empty", ErrInvalidParams, index+1)
		}
		if len(raw) > maxReferenceBytes {
			return nil, nil, fmt.Errorf("%w: reference image %d exceeds %d MiB", ErrInvalidParams, index+1, maxReferenceBytes>>20)
		}
	}
	for index, ref := range videoReferences {
		if len(ref.Data) == 0 {
			return nil, nil, fmt.Errorf("%w: reference video %d is empty", ErrInvalidParams, index+1)
		}
		if len(ref.Data) > maxReferenceVideoBytes {
			return nil, nil, fmt.Errorf("%w: reference video %d exceeds %d MiB", ErrInvalidParams, index+1, maxReferenceVideoBytes>>20)
		}
	}
	for index, ref := range audioReferences {
		if len(ref.Data) == 0 {
			return nil, nil, fmt.Errorf("%w: reference audio %d is empty", ErrInvalidParams, index+1)
		}
		if len(ref.Data) > maxReferenceAudioBytes {
			return nil, nil, fmt.Errorf("%w: reference audio %d exceeds %d MiB", ErrInvalidParams, index+1, maxReferenceAudioBytes>>20)
		}
	}

	latestCookie := cookie
	if ac, ok := accountContextFrom(ctx); ok {
		parentUpdate := ac.onUpdate
		ctx = WithAccountContext(ctx, ac.accountID, ac.cookiesExp, func(update CookieUpdate) {
			if update.Cookie != "" {
				latestCookie = update.Cookie
			}
			if parentUpdate != nil {
				parentUpdate(update)
			}
		})
	} else {
		ctx = WithAccountContext(ctx, "", nil, func(update CookieUpdate) {
			if update.Cookie != "" {
				latestCookie = update.Cookie
			}
		})
	}

	t, err := c.openTunnel(ctx, latestCookie)
	if err != nil {
		return nil, nil, err
	}
	defer t.close()

	items := []map[string]any{{"type": "text", "text": promptText}}
	appendUpload := func(kind string, index int, data []byte, contentType, filename string) error {
		refPath, mimeType, err := t.uploadFile(ctx, kind, index, data, contentType, filename)
		if err != nil {
			var stageErr *StageError
			if errors.As(err, &stageErr) {
				return err
			}
			return &StageError{Cause: ErrTemporaryUpstream, Stage: "upload_ref", Detail: "transport"}
		}
		items = append(items, map[string]any{
			"type":      "file_ref",
			"mime_type": mimeType,
			"path":      refPath,
			"filename":  path.Base(refPath),
		})
		return nil
	}
	for index, raw := range references {
		if err := appendUpload("image", index+1, raw, "", ""); err != nil {
			return nil, nil, err
		}
	}
	for index, ref := range videoReferences {
		if err := appendUpload("video", index+1, ref.Data, ref.ContentType, ref.Filename); err != nil {
			return nil, nil, err
		}
	}
	for index, ref := range audioReferences {
		if err := appendUpload("audio", index+1, ref.Data, ref.ContentType, ref.Filename); err != nil {
			return nil, nil, err
		}
	}

	turnCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	events := make(chan chatEvent, 64)
	collect := func(s *stream) {
		defer close(events)
		_ = s.lines(turnCtx, func(line []byte) error {
			var event chatEvent
			if json.Unmarshal(line, &event) != nil || event.Event == "" {
				return nil
			}
			select {
			case events <- event:
			case <-turnCtx.Done():
				return turnCtx.Err()
			}
			return nil
		})
	}

	// The turn's events are pushed on the long-lived channel subscription; the
	// chat.stream response itself only carries the acknowledgement.
	subscription, err := t.request(turnCtx, "POST", "/chat/subscribe", turnHeaders(), encodeJSON(map[string]any{
		"kind":           "main",
		"stream_seq":     0,
		"chat_event_seq": 0,
	}))
	if err != nil {
		return nil, nil, &StageError{Cause: ErrTemporaryUpstream, Stage: "chat_subscribe", Detail: "transport"}
	}
	if head, err := subscription.waitHead(turnCtx); err != nil {
		return nil, nil, &StageError{Cause: ErrTemporaryUpstream, Stage: "chat_subscribe", Detail: "head"}
	} else if head.status < 200 || head.status > 299 {
		return nil, nil, &StageError{Cause: ErrTemporaryUpstream, Stage: "chat_subscribe", StatusCode: head.status}
	}
	go collect(subscription)

	turnBody := map[string]any{"node_id": c.deviceID}
	if len(items) == 1 {
		turnBody["message"] = items[0]["text"]
	} else {
		turnBody["items"] = items
	}
	turn, err := t.request(turnCtx, "POST", "/chat/stream", turnHeaders(), encodeJSON(turnBody))
	if err != nil {
		return nil, nil, err
	}
	head, err := turn.waitHead(turnCtx)
	if err != nil {
		return nil, nil, &StageError{Cause: ErrTaskSubmissionUnknown, Stage: "submission_unknown", Detail: "stream_head"}
	}
	if head.status < 200 || head.status > 299 {
		// The VM refused the turn, so nothing was generated and the caller may
		// fail over to another route.
		return nil, nil, &StageError{Cause: ErrTemporaryUpstream, Stage: "chat_stream", StatusCode: head.status}
	}

	// chat.stream stays open as a subscription, so drain it while capturing the
	// acknowledgement that identifies our user message.
	ackCh := make(chan turnAck, 1)
	go func() {
		defer close(ackCh)
		acked := false
		_ = turn.lines(turnCtx, func(line []byte) error {
			if !acked {
				var ack turnAck
				if json.Unmarshal(line, &ack) == nil && ack.MessageID != "" {
					acked = true
					select {
					case ackCh <- ack:
					default:
					}
				}
			}
			return nil
		})
	}()

	var ack turnAck
	select {
	case ack = <-ackCh:
		if ack.MessageID == "" {
			return nil, nil, &StageError{Cause: ErrTaskSubmissionUnknown, Stage: "submission_unknown", Detail: "no_ack"}
		}
	case <-turnCtx.Done():
		return nil, nil, &StageError{Cause: ErrTaskSubmissionUnknown, Stage: "submission_unknown", Detail: "ack_timeout"}
	}

	artifact, status, err := waitMediaTurn(turnCtx, events, ack, wantKind)
	if err != nil {
		return nil, nil, err
	}
	raw := firstNonEmpty(artifact.Path, artifact.Variants["original"])
	assetURL, err := mediaURL(raw)
	if err != nil {
		return nil, nil, &TaskError{Cause: ErrTaskFailed, Kind: wantKind, Stage: "download"}
	}
	urlKey := "image_url"
	if wantKind == "video" {
		urlKey = "video_url"
	}
	meta := map[string]any{
		"provider":     "muse",
		"status":       status,
		urlKey:         assetURL,
		"content_type": artifact.Mime,
		"width":        artifact.Width,
		"height":       artifact.Height,
	}
	if !downloadResult {
		return nil, meta, nil
	}
	// The artifact is read on a dedicated tunnel: a connection that still
	// carries chat subscriptions is dropped by the gateway when it streams
	// binary. The read gets its own short budget because muse turns can run for
	// many minutes, and starving a cheap artifact read behind them would
	// discard a finished generation. Reading is idempotent, so one retry
	// absorbs a gateway-side drop without ever re-submitting the turn.
	cancel()
	t.close()

	readCtx, cancelRead := context.WithTimeout(context.WithoutCancel(ctx), assetDownloadWait)
	defer cancelRead()

	var asset []byte
	var detected string
	for attempt := 0; attempt < 2; attempt++ {
		if workspacePath, ok := workspacePathOf(raw); ok {
			asset, detected, err = c.readWorkspaceFile(readCtx, latestCookie, workspacePath)
		} else {
			asset, detected, err = c.OpenAsset(readCtx, latestCookie, assetURL)
		}
		if err == nil {
			break
		}
	}
	if err != nil {
		return nil, nil, &TaskError{Cause: ErrTaskFailed, Kind: wantKind, Stage: "download"}
	}
	if detected != "" {
		meta["content_type"] = detected
	}
	return asset, meta, nil
}

// Muse can finish a progress message while a video task is still running.
// Only events after this turn's user message belong to the requested output.
func waitMediaTurn(ctx context.Context, events <-chan chatEvent, ack turnAck, wantKind string) (*mediaImage, string, error) {
	var artifact *mediaImage
	started, progress := false, false
	active := make(map[string]bool)
	var grace <-chan time.Time
	var curText strings.Builder
	var lastText, taskErrText, eventErrText, failedTaskStatus string
	for {
		var event chatEvent
		select {
		case next, ok := <-events:
			if !ok {
				return nil, "", &StageError{Cause: ErrTaskSubmissionUnknown, Stage: "submission_unknown", Detail: "stream_ended"}
			}
			event = next
		case <-ctx.Done():
			return nil, "", &StageError{Cause: ErrTaskSubmissionUnknown, Stage: "submission_unknown", Detail: "timeout"}
		case <-grace:
			reason := firstNonEmpty(taskErrText, eventErrText, curText.String(), lastText)
			return nil, "", newMuseTaskError(wantKind, museTaskStage("", failedTaskStatus), reason)
		}
		if !started && event.Event != "message.user" {
			continue
		}
		var payload eventPayload
		if json.Unmarshal(event.Payload, &payload) != nil {
			continue
		}
		if event.Event == "message.user" && payload.MessageID == ack.MessageID {
			started = true
			ack.SessionID = firstNonEmpty(payload.SessionID, ack.SessionID)
			continue
		}
		if !started || (ack.SessionID != "" && payload.SessionID != "" && payload.SessionID != ack.SessionID) {
			continue
		}
		switch event.Event {
		case "message.user":
			return nil, "", &StageError{Cause: ErrTaskSubmissionUnknown, Stage: "submission_unknown", Detail: "another_turn"}
		case "delta.text_append":
			appendBoundedText(&curText, firstNonEmpty(payload.Text, payload.Delta, payload.Content), 1200)
		case "error", "delta.error", "task.error":
			if detail := extractMuseEventDetail(event.Payload); detail != "" {
				eventErrText = detail
			}
		case "task.status":
			if wantKind != "video" || payload.TaskID == "" {
				continue
			}
			switch payload.Status {
			case "pending_init", "running":
				active[payload.TaskID] = true
				grace = nil
			case "completed", "failed", "cancelled", "canceled", "error":
				delete(active, payload.TaskID)
				if payload.Status != "completed" {
					failedTaskStatus = payload.Status
					if detail := extractMuseEventDetail(event.Payload); detail != "" {
						taskErrText = detail
					}
				}
				// Task completion may precede the final presentation.
				if progress && len(active) == 0 && artifact == nil && grace == nil {
					grace = time.After(15 * time.Second)
				}
			}
		case "delta.presentation":
			if artifact != nil || !strings.EqualFold(payload.Kind, wantKind) {
				continue
			}
			list := payload.Data.Images
			if wantKind == "video" {
				list = payload.Data.Videos
			}
			for _, candidate := range list {
				if wantKind == "image" {
					candidate.Path = firstNonEmpty(payload.ImagePath, candidate.Path)
				}
				if !candidate.Missing && firstNonEmpty(candidate.Path, candidate.Variants["original"]) != "" {
					artifact = &candidate
					grace = nil
					break
				}
			}
		case "delta.message_done":
			if artifact == nil {
				artifact = resourceMedia(payload.Resources, wantKind)
			}
			if artifact != nil {
				return artifact, payload.Status, nil
			}
			if payload.Status != "completed" || len(active) == 0 {
				doneErr := extractMuseEventDetail(event.Payload)
				reply := firstNonEmpty(curText.String(), payload.Text, payload.Content, lastText)
				reason := firstNonEmpty(doneErr, taskErrText, eventErrText, reply)
				return nil, "", newMuseTaskError(wantKind, museTaskStage(payload.Status, failedTaskStatus), reason)
			}
			if prev := strings.TrimSpace(curText.String()); prev != "" {
				lastText = prev
			}
			curText.Reset()
			progress = true
		default:
			if strings.HasSuffix(event.Event, ".error") {
				if detail := extractMuseEventDetail(event.Payload); detail != "" {
					eventErrText = detail
				}
			}
		}
	}
}

func appendBoundedText(b *strings.Builder, chunk string, maxRunes int) {
	if chunk == "" {
		return
	}
	existing := len([]rune(b.String()))
	if existing >= maxRunes {
		return
	}
	runes := []rune(chunk)
	if remain := maxRunes - existing; len(runes) > remain {
		runes = runes[:remain]
	}
	b.WriteString(string(runes))
}

func museTaskStage(messageStatus, failedTaskStatus string) string {
	switch strings.ToLower(strings.TrimSpace(messageStatus)) {
	case "cancelled", "canceled":
		return "task_cancelled"
	case "", "completed":
	default:
		return "message_failed"
	}
	switch strings.ToLower(strings.TrimSpace(failedTaskStatus)) {
	case "failed", "error":
		return "task_failed"
	case "cancelled", "canceled":
		return "task_cancelled"
	default:
		return "no_artifact"
	}
}

func newMuseTaskError(kind, stage, reason string) error {
	reason = strings.TrimSpace(reason)
	cause := ErrTaskFailed
	switch {
	case detectMuseQuotaExhausted(reason):
		cause = ErrQuotaExhausted
	case detectMuseContentPolicy(reason):
		cause = ErrContentPolicy
	}
	return &TaskError{Cause: cause, Kind: kind, Stage: stage, Reason: reason}
}

var museQuotaMarkers = []string{
	"视频额度已达上限",
	"图片额度已达上限",
	"额度已达上限",
	"额度已用完",
	"额度用完",
	"额度不足",
	"额度恢复后",
	"近 7 天的视频额度",
	"近7天的视频额度",
	"7 天视频额度",
	"7天视频额度",
	"近 7 天的图片额度",
	"近7天的图片额度",
	"配额已达上限",
	"配额已满",
	"配额已用完",
	"配额不足",
	"次数已达上限",
	"次数已用完",
	"视频生成次数已达",
	"每日上限",
	"每周上限",
	"quota exceeded",
	"quota reached",
	"quota limit",
	"video quota",
	"image quota",
	"weekly limit",
	"7-day limit",
	"7 day limit",
	"daily limit",
	"usage limit",
	"generation limit",
	"rate limit",
	"limit reached",
	"limit exceeded",
	"reached your limit",
	"reached the limit",
	"exceeded your limit",
	"out of quota",
	"out of credits",
	"credits exhausted",
	"too many videos",
	"too many generations",
}

func detectMuseQuotaExhausted(text string) bool {
	if strings.TrimSpace(text) == "" {
		return false
	}
	lower := strings.ToLower(text)
	for _, marker := range museQuotaMarkers {
		if strings.Contains(text, marker) || strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func extractMuseEventDetail(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var payload map[string]any
	if json.Unmarshal(raw, &payload) != nil || payload == nil {
		return ""
	}
	return extractPayloadReason(payload)
}

func extractPayloadReason(value any) string {
	switch v := value.(type) {
	case string:
		return strings.TrimSpace(v)
	case map[string]any:
		for _, key := range []string{"error", "error_message", "failure_reason", "reason", "detail", "message", "msg"} {
			if text := extractPayloadReason(v[key]); text != "" {
				return text
			}
		}
		if data, ok := v["data"].(map[string]any); ok {
			if text := extractPayloadReason(data); text != "" {
				return text
			}
		}
	}
	return ""
}

var museContentPolicyMarkers = []string{
	"content policy",
	"safety policy",
	"safety guidelines",
	"safety filter",
	"safety system",
	"safety review",
	"safety block",
	"content filter",
	"usage policy",
	"community standards",
	"community guidelines",
	"policy violation",
	"violate our polic",
	"violates our polic",
	"violate safety",
	"inappropriate content",
	"harmful content",
	"explicit content",
	"nsfw",
	"moderation",
	"cannot generate this video",
	"can't generate this video",
	"can\u2019t generate this video",
	"unable to generate this video",
	"cannot generate this image",
	"can't generate this image",
	"can\u2019t generate this image",
	"unable to generate this image",
	"内容安全",
	"安全审核",
	"安全过滤",
	"安全风控",
	"内容政策",
	"安全政策",
	"安全限制",
	"合规限制",
	"合规审核",
	"合规检查",
	"审核拦截",
	"审核未通过",
	"风控拦截",
	"社区准则",
	"敏感内容",
	"不当内容",
	"违规内容",
	"违反了政策",
	"违反内容政策",
	"不符合安全",
}

var museSafetyCheckRefusalActions = []string{
	"拦截", "拦下", "拒绝", "阻止", "未通过", "没通过", "没有通过", "未能通过", "不通过", "无法通过", "触发", "限制",
	"block", "reject", "flag", "prevent", "fail", "trigger", "denied",
}

func detectMuseContentPolicy(text string) bool {
	if strings.TrimSpace(text) == "" {
		return false
	}
	lower := strings.ToLower(text)
	for _, marker := range museContentPolicyMarkers {
		if strings.Contains(text, marker) || strings.Contains(lower, marker) {
			return true
		}
	}
	if strings.Contains(text, "安全检查") || strings.Contains(lower, "safety check") {
		for _, action := range museSafetyCheckRefusalActions {
			if strings.Contains(text, action) || strings.Contains(lower, action) {
				return true
			}
		}
	}
	return false
}

func resourceMedia(resources []turnResource, wantKind string) *mediaImage {
	for _, res := range resources {
		if !strings.EqualFold(res.Kind, wantKind) || strings.TrimSpace(res.URI) == "" {
			continue
		}
		item := &mediaImage{Path: res.URI, Mime: res.MimeType}
		if strings.TrimSpace(res.Metadata) != "" {
			var parsed struct {
				Path     string            `json:"path"`
				MimeType string            `json:"mime_type"`
				Width    int               `json:"width"`
				Height   int               `json:"height"`
				Variants map[string]string `json:"variants"`
			}
			if json.Unmarshal([]byte(res.Metadata), &parsed) == nil {
				item.Path = firstNonEmpty(item.Path, parsed.Path)
				item.Mime = firstNonEmpty(item.Mime, parsed.MimeType)
				item.Width = parsed.Width
				item.Height = parsed.Height
				item.Variants = parsed.Variants
			}
		}
		return item
	}
	return nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// ResumeImageTask exists for symmetry with the other native providers. muse
// exposes no task identifier, so an interrupted turn cannot be resumed.
func (c *Client) ResumeImageTask(ctx context.Context, cookie, taskID string, downloadResult bool) ([]byte, map[string]any, error) {
	return nil, nil, fmt.Errorf("%w: muse turns are not resumable", ErrInvalidParams)
}

// AcceptedTaskID always returns an empty id because muse never reports one.
func AcceptedTaskID(err error) string { return "" }

// OpenAsset downloads a generated artifact. VM workspace files are only
// reachable through the account's Noise tunnel, so the muse.ai proxy URL is
// translated back into a /fs/raw read; public CDN variants are fetched directly.
func (c *Client) OpenAsset(ctx context.Context, cookie, rawURL string) ([]byte, string, error) {
	parsed, err := netguard.ValidateAssetURL(ctx, rawURL, assetHosts())
	if err != nil {
		return nil, "", fmt.Errorf("%w: %v", ErrInvalidParams, err)
	}
	if workspacePath, ok := fileserverPath(parsed); ok {
		var data []byte
		var ct string
		var readErr error
		for attempt := 0; attempt < 2; attempt++ {
			data, ct, readErr = c.readWorkspaceFile(ctx, cookie, workspacePath)
			if readErr == nil {
				return data, ct, nil
			}
		}
		return nil, "", readErr
	}
	client, err := c.newHTTPClient(assetDownloadWait, cookie)
	if err != nil {
		return nil, "", err
	}
	client.CheckRedirect = netguard.CheckRedirect(assetHosts())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, "", fmt.Errorf("%w: create request: %v", ErrTemporaryUpstream, err)
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Referer", origin+"/")
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("%w: %v", ErrTemporaryUpstream, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, "", fmt.Errorf("%w: artifact HTTP %d", ErrTemporaryUpstream, resp.StatusCode)
	}
	asset, err := io.ReadAll(io.LimitReader(resp.Body, maxAssetBytes))
	if err != nil {
		return nil, "", fmt.Errorf("%w: read artifact: %v", ErrTemporaryUpstream, err)
	}
	if len(asset) == 0 {
		return nil, "", fmt.Errorf("%w: empty artifact", ErrTemporaryUpstream)
	}
	return asset, resp.Header.Get("Content-Type"), nil
}

// fileserverPath recovers the VM workspace path from the muse.ai proxy URL this
// provider stores as the artifact location.
func fileserverPath(parsed *url.URL) (string, bool) {
	if !strings.EqualFold(parsed.Hostname(), "muse.ai") || parsed.Path != "/api/session/fileserver-read" {
		return "", false
	}
	value := strings.TrimSpace(parsed.Query().Get("path"))
	if value == "" {
		return "", false
	}
	value = strings.TrimPrefix(value, "/")
	if !strings.HasPrefix(value, "workspace/") {
		value = "workspace/" + value
	}
	return value, true
}

func (c *Client) readWorkspaceFile(ctx context.Context, cookie, workspacePath string) ([]byte, string, error) {
	t, err := c.openTunnel(ctx, cookie)
	if err != nil {
		return nil, "", err
	}
	defer t.close()
	return t.readFile(ctx, workspacePath, maxAssetBytes)
}

// readFile streams one VM workspace file over the tunnel.
func (t *tunnel) readFile(ctx context.Context, workspacePath string, limit int64) ([]byte, string, error) {
	headers := []header{
		{key: "x-app-id", value: appID},
		{key: "x-request-id", value: newRequestID()},
		{key: "accept-language", value: "en-US"},
		{key: "accept", value: "*/*"},
	}
	s, err := t.request(ctx, "GET", "/fs/raw/"+workspacePath, headers, nil)
	if err != nil {
		return nil, "", err
	}
	defer t.finish(s.id, nil)
	head, err := s.waitHead(ctx)
	if err != nil {
		return nil, "", fmt.Errorf("%w: %v", ErrTemporaryUpstream, err)
	}
	if head.status < 200 || head.status > 299 {
		return nil, "", fmt.Errorf("%w: workspace file HTTP %d", ErrTemporaryUpstream, head.status)
	}
	data, err := s.readAll(ctx, limit)
	if err != nil {
		return nil, "", fmt.Errorf("%w: read workspace file: %v", ErrTemporaryUpstream, err)
	}
	if len(data) == 0 {
		return nil, "", fmt.Errorf("%w: empty artifact", ErrTemporaryUpstream)
	}
	return data, headerValue(head.headers, "content-type"), nil
}

func headerValue(headers []header, name string) string {
	for _, item := range headers {
		if strings.EqualFold(item.key, name) {
			return item.value
		}
	}
	return ""
}

func assetHosts() []string {
	return []string{"muse.ai", "metaaiusercontent.com"}
}

// buildPrompt appends the only generation parameter muse actually honours.
func buildPrompt(prompt string, request ImageRequest) string {
	if ratio := strings.TrimSpace(request.AspectRatio); ratio != "" {
		return prompt + "\n\n画面比例：" + ratio
	}
	return prompt
}

func turnHeaders() []header {
	return []header{
		{key: "x-app-id", value: appID},
		{key: "x-request-id", value: newRequestID()},
		{key: "accept-language", value: "en-US"},
		{key: "accept", value: "application/x-ndjson"},
		{key: "content-type", value: "application/json"},
	}
}

func encodeJSON(payload any) []byte {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil
	}
	return encoded
}

// uploadFile writes one reference image, video, or audio into the VM workspace
// and returns its workspace path and resolved MIME type.
func (t *tunnel) uploadFile(ctx context.Context, kind string, index int, data []byte, contentType, filename string) (string, string, error) {
	mimeType := detectAttachmentMIME(kind, data, contentType, filename)
	target := fmt.Sprintf("workspace/user/files/reference_%s_%d_%s%s", kind, index, randomSuffix(), extensionForKind(kind, mimeType, filename))
	chunks := (len(data) + uploadChunkBytes - 1) / uploadChunkBytes
	if chunks == 0 {
		chunks = 1
	}
	staged := chunks > 1
	writePath := target
	if staged {
		writePath = fmt.Sprintf("workspace/user/files/.upload-%s.part", newRequestID())
	}
	for i := 0; i < chunks; i++ {
		start := i * uploadChunkBytes
		end := min(start+uploadChunkBytes, len(data))
		payload := map[string]any{
			"path":          writePath,
			"data_base64":   base64.StdEncoding.EncodeToString(data[start:end]),
			"overwrite":     i == 0,
			"append":        i != 0,
			"create_parent": i == 0,
		}
		if _, err := t.callJSON(ctx, "POST", "/fs/write", encodeJSON(payload)); err != nil {
			return "", "", err
		}
	}
	if staged {
		if _, err := t.callJSON(ctx, "POST", "/fs/rename", encodeJSON(map[string]any{
			"source":        writePath,
			"destination":   target,
			"create_parent": true,
			"overwrite":     true,
		})); err != nil {
			return "", "", err
		}
	}
	return target, mimeType, nil
}

// mediaURL turns the URI reported by a chat event into a URL this provider can
// re-open later with the account session.
func mediaURL(raw string) (string, error) {
	if workspacePath, ok := workspacePathOf(raw); ok {
		return fileserverURL(workspacePath), nil
	}
	if strings.HasPrefix(raw, "https://") {
		return raw, nil
	}
	return "", errors.New("unsupported media URI " + raw)
}

// workspacePathOf maps the URI shapes muse reports for a VM file onto its
// workspace path.
func workspacePathOf(raw string) (string, bool) {
	switch {
	case strings.HasPrefix(raw, "sandbox://"):
		raw = strings.TrimPrefix(raw, "sandbox://")
	case strings.Contains(raw, "/fs/raw/"):
		raw = raw[strings.Index(raw, "/fs/raw/")+len("/fs/raw/"):]
	case strings.Contains(raw, "/media/raw/"):
		raw = raw[strings.Index(raw, "/media/raw/")+len("/media/raw/"):]
	case strings.HasPrefix(raw, "workspace/"):
	default:
		return "", false
	}
	if idx := strings.IndexAny(raw, "?#"); idx >= 0 {
		raw = raw[:idx]
	}
	raw = strings.TrimPrefix(strings.TrimSpace(raw), "/")
	if !strings.HasPrefix(raw, "workspace/") {
		raw = "workspace/" + raw
	}
	return raw, true
}

func fileserverURL(workspacePath string) string {
	workspacePath = strings.TrimPrefix(strings.TrimSpace(workspacePath), "/")
	if !strings.HasPrefix(workspacePath, "workspace/") {
		workspacePath = "workspace/" + workspacePath
	}
	return origin + "/api/session/fileserver-read?path=" + url.QueryEscape(workspacePath)
}

func detectAttachmentMIME(kind string, data []byte, contentType, filename string) string {
	ct := strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	if ct == "video/mov" {
		ct = "video/quicktime"
	} else if ct == "audio/mp3" {
		ct = "audio/mpeg"
	}
	switch kind {
	case "video":
		if strings.HasPrefix(ct, "video/") {
			return ct
		}
		ext := strings.ToLower(path.Ext(strings.TrimSpace(filename)))
		switch ext {
		case ".mov":
			return "video/quicktime"
		case ".webm":
			return "video/webm"
		case ".mp4", ".m4v":
			return "video/mp4"
		}
		if detected := http.DetectContentType(data); strings.HasPrefix(detected, "video/") {
			return detected
		}
		return "video/mp4"
	case "audio":
		if strings.HasPrefix(ct, "audio/") {
			return ct
		}
		ext := strings.ToLower(path.Ext(strings.TrimSpace(filename)))
		switch ext {
		case ".wav":
			return "audio/wav"
		case ".m4a":
			return "audio/mp4"
		case ".aac":
			return "audio/aac"
		case ".ogg":
			return "audio/ogg"
		case ".flac":
			return "audio/flac"
		case ".mp3":
			return "audio/mpeg"
		}
		if detected := http.DetectContentType(data); strings.HasPrefix(detected, "audio/") {
			return detected
		}
		return "audio/mpeg"
	default:
		if detected := http.DetectContentType(data); strings.HasPrefix(detected, "image/") {
			return detected
		}
		if strings.HasPrefix(ct, "image/") {
			return ct
		}
		return "image/png"
	}
}

func extensionForKind(kind, mimeType, filename string) string {
	mt := strings.ToLower(mimeType)
	switch kind {
	case "video":
		switch {
		case strings.Contains(mt, "quicktime"), strings.Contains(mt, "mov"):
			return ".mov"
		case strings.Contains(mt, "webm"):
			return ".webm"
		default:
			if ext := strings.ToLower(path.Ext(strings.TrimSpace(filename))); ext == ".mov" || ext == ".webm" || ext == ".mp4" {
				return ext
			}
			return ".mp4"
		}
	case "audio":
		switch {
		case strings.Contains(mt, "wav"):
			return ".wav"
		case strings.Contains(mt, "m4a"), strings.Contains(mt, "mp4"):
			return ".m4a"
		case strings.Contains(mt, "aac"):
			return ".aac"
		case strings.Contains(mt, "ogg"):
			return ".ogg"
		case strings.Contains(mt, "flac"):
			return ".flac"
		default:
			if ext := strings.ToLower(path.Ext(strings.TrimSpace(filename))); ext == ".wav" || ext == ".m4a" || ext == ".aac" || ext == ".ogg" || ext == ".flac" || ext == ".mp3" {
				return ext
			}
			return ".mp3"
		}
	default:
		return extensionFor(mt)
	}
}

func extensionFor(mimeType string) string {
	switch {
	case strings.Contains(mimeType, "jpeg"):
		return ".jpg"
	case strings.Contains(mimeType, "webp"):
		return ".webp"
	case strings.Contains(mimeType, "gif"):
		return ".gif"
	default:
		return ".png"
	}
}

func randomSuffix() string {
	const alphabet = "abcdefghijklmnopqrstuvwxyz0123456789"
	out := make([]byte, 6)
	for i := range out {
		out[i] = alphabet[rand.Intn(len(alphabet))]
	}
	return string(out)
}

func truncate(value string, limit int) string {
	value = strings.TrimSpace(value)
	if limit <= 0 {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit]) + "…"
}
