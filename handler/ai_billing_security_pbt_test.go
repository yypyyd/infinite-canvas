package handler

import (
	"encoding/json"
	"math"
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
		hugeCount := rapid.Int64Range(maxAIImageCount+1, math.MaxInt64).Draw(t, "hugeCount")
		body, _ := json.Marshal(map[string]any{
			"model":  "gpt-image-2",
			"prompt": "test",
			"n":      strconv.FormatInt(hugeCount, 10),
		})
		meta := readJSONAIRequest(body)
		if err := validateAIRequestBounds("/images/generations", meta); err == nil {
			t.Fatalf("expected out-of-range image count %d (parsed %d) to be rejected", hugeCount, meta.Count)
		}
		if err := validateAIRequestBounds("/images/edits", meta); err == nil {
			t.Fatalf("expected out-of-range edit count %d (parsed %d) to be rejected", hugeCount, meta.Count)
		}

		negCount := rapid.IntRange(-10000, 0).Draw(t, "negCount")
		negBody, _ := json.Marshal(map[string]any{"model": "gpt-image-2", "n": negCount})
		if err := validateAIRequestBounds("/images/generations", readJSONAIRequest(negBody)); err == nil {
			t.Fatalf("expected non-positive image count %d to be rejected", negCount)
		}

		hugeDuration := rapid.Int64Range(maxAIVideoDuration+1, math.MaxInt64).Draw(t, "hugeDuration")
		vidBody, _ := json.Marshal(map[string]any{
			"model":   "grok-video-3",
			"prompt":  "test",
			"seconds": strconv.FormatInt(hugeDuration, 10),
		})
		if err := validateAIRequestBounds("/videos", readJSONAIRequest(vidBody)); err == nil {
			t.Fatalf("expected out-of-range duration %d to be rejected", hugeDuration)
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
