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
	"sync"
	"time"

	"github.com/yypyyd/infinite-canvas/gateway/internal/netguard"
)

const (
	uploadChunkBytes   = 512 << 10
	maxReferenceBytes  = 25 << 20
	maxAssetBytes      = 128 << 20
	defaultTurnTimeout = 10 * time.Minute
	assetDownloadWait  = 3 * time.Minute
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

type mediaRef struct {
	URI      string `json:"uri"`
	URL      string `json:"url"`
	MimeType string `json:"mime_type"`
}

type chatEvent struct {
	EventName string `json:"event_name"`
	MessageID string `json:"message_id"`
	Payload   struct {
		Text      string     `json:"text"`
		Status    string     `json:"status"`
		Resources []mediaRef `json:"resources"`
		Images    []mediaRef `json:"images"`
		Files     []mediaRef `json:"files"`
	} `json:"payload"`
	Resources []mediaRef `json:"resources"`
	Images    []mediaRef `json:"images"`
	Files     []mediaRef `json:"files"`
}

func (e chatEvent) media() []mediaRef {
	out := make([]mediaRef, 0, 8)
	out = append(out, e.Payload.Images...)
	out = append(out, e.Payload.Files...)
	out = append(out, e.Payload.Resources...)
	out = append(out, e.Images...)
	out = append(out, e.Files...)
	out = append(out, e.Resources...)
	return out
}

// GenerateImage sends one chat turn to the account's VM agent and waits for the
// artifact it produces. Because the agent runs the generation, a lost tunnel
// after the turn was accepted leaves the outcome unknown and must not be
// retried by resubmitting the prompt.
func (c *Client) GenerateImage(ctx context.Context, cookie string, request ImageRequest) ([]byte, map[string]any, error) {
	cookie = normalizeCookie(cookie)
	if !IsMuseCookie(cookie) {
		return nil, nil, ErrAuth
	}
	prompt := strings.TrimSpace(request.Prompt)
	if prompt == "" {
		return nil, nil, fmt.Errorf("%w: prompt is required", ErrInvalidParams)
	}
	for index, raw := range request.References {
		if len(raw) == 0 {
			return nil, nil, fmt.Errorf("%w: reference image %d is empty", ErrInvalidParams, index+1)
		}
		if len(raw) > maxReferenceBytes {
			return nil, nil, fmt.Errorf("%w: reference image %d exceeds %d MiB", ErrInvalidParams, index+1, maxReferenceBytes>>20)
		}
	}

	t, err := c.openTunnel(ctx, cookie)
	if err != nil {
		return nil, nil, err
	}
	defer t.close()

	items := []map[string]any{{"type": "text", "text": buildPrompt(prompt, request)}}
	for index, raw := range request.References {
		refPath, mimeType, err := t.uploadReference(ctx, index, raw)
		if err != nil {
			return nil, nil, err
		}
		items = append(items, map[string]any{
			"type":      "file_ref",
			"mime_type": mimeType,
			"path":      refPath,
			"filename":  path.Base(refPath),
		})
	}

	turnCtx, cancel := context.WithTimeout(ctx, defaultTurnTimeout)
	defer cancel()

	events := make(chan chatEvent, 64)
	var readers sync.WaitGroup
	collect := func(s *stream) {
		defer readers.Done()
		_ = s.lines(turnCtx, func(line []byte) error {
			var event chatEvent
			if json.Unmarshal(line, &event) != nil || event.EventName == "" {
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

	// The browser keeps a long-lived event subscription alongside the turn.
	// It is best effort: the turn stream alone already carries the events.
	if subscription, err := t.request(turnCtx, "POST", "/chat/subscribe", turnHeaders(), encodeJSON(map[string]any{
		"kind":           "main",
		"stream_seq":     0,
		"chat_event_seq": 0,
	})); err == nil {
		readers.Add(1)
		go collect(subscription)
	}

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
		return nil, nil, fmt.Errorf("%w: %v", ErrTaskSubmissionUnknown, err)
	}
	if head.status < 200 || head.status > 299 {
		// The VM refused the turn, so nothing was generated and the caller may
		// fail over to another route.
		return nil, nil, fmt.Errorf("%w: chat stream returned %d", ErrTemporaryUpstream, head.status)
	}
	readers.Add(1)
	go collect(turn)
	go func() {
		readers.Wait()
		close(events)
	}()

	var text strings.Builder
	var done *chatEvent
	for event := range events {
		switch event.EventName {
		case "delta.text_append":
			text.WriteString(event.Payload.Text)
		case "delta.message_done":
			if done == nil {
				captured := event
				done = &captured
			}
		}
		if done != nil {
			break
		}
	}
	if done == nil {
		if err := turnCtx.Err(); err != nil {
			return nil, nil, fmt.Errorf("%w: %v", ErrTaskSubmissionUnknown, err)
		}
		return nil, nil, fmt.Errorf("%w: no message completion event", ErrTaskSubmissionUnknown)
	}

	raw, mimeType := firstMedia(done.media())
	if raw == "" {
		return nil, nil, fmt.Errorf("%w: assistant replied %q", ErrTaskFailed, truncate(text.String(), 200))
	}
	assetURL, err := mediaURL(raw)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %v", ErrTaskFailed, err)
	}
	meta := map[string]any{
		"provider":     "muse",
		"status":       done.Payload.Status,
		"image_url":    assetURL,
		"content_type": mimeType,
	}
	if !request.DownloadResult {
		return nil, meta, nil
	}
	asset, detected, err := c.OpenAsset(ctx, cookie, assetURL)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: download result: %v", ErrTaskFailed, err)
	}
	if detected != "" {
		meta["content_type"] = detected
	}
	return asset, meta, nil
}

// ResumeImageTask exists for symmetry with the other native providers. muse
// exposes no task identifier, so an interrupted turn cannot be resumed.
func (c *Client) ResumeImageTask(ctx context.Context, cookie, taskID string, downloadResult bool) ([]byte, map[string]any, error) {
	return nil, nil, fmt.Errorf("%w: muse turns are not resumable", ErrInvalidParams)
}

// AcceptedTaskID always returns an empty id because muse never reports one.
func AcceptedTaskID(err error) string { return "" }

// OpenAsset downloads a generated artifact. muse.ai proxies VM workspace files
// through /api/session/fileserver-read, which needs the browser session; the
// public CDN variants do not.
func (c *Client) OpenAsset(ctx context.Context, cookie, rawURL string) ([]byte, string, error) {
	parsed, err := netguard.ValidateAssetURL(ctx, rawURL, assetHosts())
	if err != nil {
		return nil, "", fmt.Errorf("%w: %v", ErrInvalidParams, err)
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
	if strings.EqualFold(parsed.Hostname(), "muse.ai") {
		req.Header.Set("Cookie", normalizeCookie(cookie))
	}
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

// uploadReference writes one reference image into the VM workspace and returns
// its workspace path and detected MIME type.
func (t *tunnel) uploadReference(ctx context.Context, index int, data []byte) (string, string, error) {
	mimeType := http.DetectContentType(data)
	target := fmt.Sprintf("workspace/user/files/reference_%d_%s%s", index, randomSuffix(), extensionFor(mimeType))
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

func firstMedia(refs []mediaRef) (string, string) {
	for _, ref := range refs {
		if raw := strings.TrimSpace(ref.URI); raw != "" {
			return raw, ref.MimeType
		}
		if raw := strings.TrimSpace(ref.URL); raw != "" {
			return raw, ref.MimeType
		}
	}
	return "", ""
}

// mediaURL turns the URI reported by a chat event into a URL this provider can
// re-open later with the account session.
func mediaURL(raw string) (string, error) {
	switch {
	case strings.HasPrefix(raw, "sandbox://"):
		return fileserverURL(strings.TrimPrefix(raw, "sandbox://")), nil
	case strings.Contains(raw, "/fs/raw/"):
		return fileserverURL(raw[strings.Index(raw, "/fs/raw/")+len("/fs/raw/"):]), nil
	case strings.Contains(raw, "/media/raw/"):
		return fileserverURL(raw[strings.Index(raw, "/media/raw/")+len("/media/raw/"):]), nil
	case strings.HasPrefix(raw, "https://"):
		return raw, nil
	default:
		return "", errors.New("unsupported media URI " + raw)
	}
}

func fileserverURL(workspacePath string) string {
	workspacePath = strings.TrimPrefix(strings.TrimSpace(workspacePath), "/")
	if !strings.HasPrefix(workspacePath, "workspace/") {
		workspacePath = "workspace/" + workspacePath
	}
	return origin + "/api/session/fileserver-read?path=" + url.QueryEscape(workspacePath)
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
	if len(value) <= limit {
		return value
	}
	return value[:limit] + "…"
}
