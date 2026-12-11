package handler

import (
	"bytes"
	"encoding/json"
	"math"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/yypyyd/infinite-canvas/service"
	"pgregory.net/rapid"
)

func TestPropertyAIRequestBoundsRejectOverflowAndInvalidValues(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		parseAndValidate := func(path string, body []byte, contentType string) (aiRequestMeta, error) {
			req := httptest.NewRequest(http.MethodPost, "/api/v1"+path, bytes.NewReader(body))
			req.Header.Set("Content-Type", contentType)
			_, _, meta, err := readAIRequest(req)
			if err != nil {
				return meta, err
			}
			return meta, validateAIRequestBounds(path, meta)
		}

		// Huge image count: both numeric JSON (float64 > MaxInt32) and string JSON must be rejected through readAIRequest.
		hugeCount := rapid.Int64Range(maxAIImageCount+1, math.MaxInt64).Draw(t, "hugeCount")
		for _, payload := range []map[string]any{
			{"model": "gpt-image-2.6", "prompt": "test", "n": hugeCount},
			{"model": "gpt-image-2.6", "prompt": "test", "n": strconv.FormatInt(hugeCount, 10)},
		} {
			body, _ := json.Marshal(payload)
			if meta, err := parseAndValidate("/images/generations", body, "application/json"); err == nil {
				t.Fatalf("expected out-of-range image count %d (parsed %d) to be rejected via readAIRequest", hugeCount, meta.Count)
			}
			if meta, err := parseAndValidate("/images/edits", body, "application/json"); err == nil {
				t.Fatalf("expected out-of-range edit count %d (parsed %d) to be rejected via readAIRequest", hugeCount, meta.Count)
			}
		}

		// Non-positive image count (0 or negative) must NOT be clamped back to 1 by readAIRequest.
		negCount := rapid.IntRange(-10000, 0).Draw(t, "negCount")
		negBody, _ := json.Marshal(map[string]any{"model": "gpt-image-2.6", "prompt": "test", "n": negCount})
		if meta, err := parseAndValidate("/images/generations", negBody, "application/json"); err == nil {
			t.Fatalf("expected non-positive image count %d (parsed %d) to be rejected via readAIRequest", negCount, meta.Count)
		}

		// Omitted n / duration must still default cleanly to 1.
		omittedImg, _ := json.Marshal(map[string]any{"model": "gpt-image-2.6", "prompt": "test"})
		if meta, err := parseAndValidate("/images/generations", omittedImg, "application/json"); err != nil || meta.Count != 1 {
			t.Fatalf("expected omitted n to default to 1, got count=%d err=%v", meta.Count, err)
		}
		omittedVid, _ := json.Marshal(map[string]any{"model": "muse-video", "prompt": "test"})
		if meta, err := parseAndValidate("/videos", omittedVid, "application/json"); err != nil || meta.Duration != 1 {
			t.Fatalf("expected omitted duration to default to 1, got duration=%d err=%v", meta.Duration, err)
		}

		// Huge or non-positive video duration (JSON number, JSON string, and multipart form) must be rejected through readAIRequest.
		hugeDuration := rapid.Int64Range(maxAIVideoDuration+1, math.MaxInt64).Draw(t, "hugeDuration")
		for _, payload := range []map[string]any{
			{"model": "muse-video", "prompt": "test", "duration": hugeDuration},
			{"model": "muse-video", "prompt": "test", "seconds": strconv.FormatInt(hugeDuration, 10)},
		} {
			vidBody, _ := json.Marshal(payload)
			if meta, err := parseAndValidate("/videos", vidBody, "application/json"); err == nil {
				t.Fatalf("expected out-of-range duration %d (parsed %d) to be rejected via readAIRequest", hugeDuration, meta.Duration)
			}
		}
		negDuration := rapid.IntRange(-10000, 0).Draw(t, "negDuration")
		var mp bytes.Buffer
		w := multipart.NewWriter(&mp)
		_ = w.WriteField("model", "muse-video")
		_ = w.WriteField("prompt", "test")
		_ = w.WriteField("seconds", strconv.Itoa(negDuration))
		_ = w.Close()
		if meta, err := parseAndValidate("/videos", mp.Bytes(), w.FormDataContentType()); err == nil {
			t.Fatalf("expected non-positive multipart duration %d (parsed %d) to be rejected via readAIRequest", negDuration, meta.Duration)
		}
	})
}

func TestPropertyVideoDurationBillingMatchesUpstreamPriority(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		seconds := rapid.IntRange(1, 30).Draw(t, "seconds")
		duration := rapid.IntRange(1, 30).Draw(t, "duration")
		videoSeconds := rapid.IntRange(1, 30).Draw(t, "videoSeconds")
		includeSeconds := rapid.Bool().Draw(t, "includeSeconds")
		includeDuration := rapid.Bool().Draw(t, "includeDuration")
		includeVideoSeconds := rapid.Bool().Draw(t, "includeVideoSeconds")

		payload := map[string]any{
			"model":  "kling-4",
			"prompt": "test",
		}
		if includeSeconds {
			payload["seconds"] = strconv.Itoa(seconds)
		}
		if includeDuration {
			payload["duration"] = strconv.Itoa(duration)
		}
		if includeVideoSeconds {
			payload["videoSeconds"] = strconv.Itoa(videoSeconds)
		}
		raw, _ := json.Marshal(payload)
		meta := readJSONAIRequest(raw)
		adapted, _ := adaptVividAIVideoRequestBody(raw, "application/json")
		var forwarded map[string]any
		if err := json.Unmarshal(adapted, &forwarded); err != nil {
			t.Fatalf("unmarshal adapted video payload: %v", err)
		}
		if includeSeconds || includeDuration || includeVideoSeconds {
			gotForwarded := readIntField(forwarded, 0, "seconds", "duration")
			if gotForwarded > 0 && gotForwarded != meta.Duration {
				t.Fatalf("billing duration %d != upstream forwarded duration %d (payload=%s)", meta.Duration, gotForwarded, string(raw))
			}
		}
	})
}

func TestPropertyResolutionTierCannotBeDowngradedByClient(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		imgTier := rapid.SampledFrom([]string{"", "1k", "2k", "4k", "low", "medium"}).Draw(t, "imgTier")
		imgReq := service.NormalizePricingRequest(service.PricingRequest{
			Model:          "gpt-image-2",
			Modality:       "image",
			Operation:      "generation",
			Unit:           "image",
			Size:           "4096x4096",
			Resolution:     "4k",
			ResolutionTier: imgTier,
			Quantity:       1,
		})
		if imgReq.ResolutionTier != "4k" {
			t.Fatalf("client resolutionTier=%q downgraded 4096x4096 image to %q", imgTier, imgReq.ResolutionTier)
		}

		vidTier := rapid.SampledFrom([]string{"", "480p", "720p", "low", "1k", "2k"}).Draw(t, "vidTier")
		vidReq := service.NormalizePricingRequest(service.PricingRequest{
			Model:          "kling-4",
			Modality:       "video",
			Operation:      "generation",
			Unit:           "second",
			Resolution:     "1080p",
			ResolutionTier: vidTier,
			Quantity:       5,
		})
		if vidReq.ResolutionTier != "1080p" {
			t.Fatalf("client resolutionTier=%q downgraded 1080p video to %q", vidTier, vidReq.ResolutionTier)
		}
	})
}

func TestPropertyUpstreamVideoIDRejectsTraversalAndInjection(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		bad := rapid.SampledFrom([]string{"/", `\`, "..", "?", "#", "%", "\x00", "\n", " "}).Draw(t, "bad")
		prefix := rapid.StringMatching(`[a-zA-Z0-9_-]{0,16}`).Draw(t, "prefix")
		suffix := rapid.StringMatching(`[a-zA-Z0-9_-]{0,16}`).Draw(t, "suffix")
		candidate := prefix + bad + suffix
		if validUpstreamVideoID(candidate) {
			t.Fatalf("validUpstreamVideoID accepted unsafe id %q", candidate)
		}

		good := rapid.StringMatching(`[a-zA-Z0-9._-]{1,64}`).Filter(func(s string) bool {
			return !strings.Contains(s, "..")
		}).Draw(t, "good")
		if !validUpstreamVideoID(good) {
			t.Fatalf("validUpstreamVideoID rejected safe id %q", good)
		}
	})
}

func TestProxyAIGetRequestRejectsUnauthenticatedOrTraversalID(t *testing.T) {
	for _, path := range []string{"/videos/../models", "/videos/..%2Fmodels", "/videos/task-other-tenant/content"} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1"+path+"?model=grok-video-3", nil)
		rec := httptest.NewRecorder()
		proxyAIGetRequest(rec, req, path)
		var resp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("path %q expected JSON error, got %q", path, rec.Body.String())
		}
		if code, _ := resp["code"].(float64); code == 0 {
			t.Fatalf("path %q unexpectedly succeeded: %s", path, rec.Body.String())
		}
	}
}

func FuzzValidUpstreamVideoID(f *testing.F) {
	for _, seed := range []string{"", "..", "../models", `a\b`, "vid_123", "vid-123.abc", "a?b=1", "a#frag", "a%2fb"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, id string) {
		if validUpstreamVideoID(id) {
			if strings.Contains(id, "..") || strings.ContainsAny(id, `/\?#%`) {
				t.Fatalf("unsafe video id accepted: %q", id)
			}
		}
	})
}
