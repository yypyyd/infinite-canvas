package handler

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

type apiErrorRecorder struct{ *httptest.ResponseRecorder }

func (apiErrorRecorder) OpenAICompatible() bool { return true }

func TestGenerationFailureResponse(t *testing.T) {
	for _, tc := range []struct {
		name, body, want    string
		upstream, apiStatus int
	}{
		{"reason", `{"error":{"code":"quota_exceeded","message":"Daily Limit Reached"}}`, "Daily Limit Reached", 429, 429},
		{"string error", `{"error":"Reference image is too large"}`, "Reference image is too large", 400, 400},
		{"no reason", `<html>edge failure</html>`, "HTTP 403 Forbidden", 403, 502},
		{"credential", `{"error":{"message":"invalid secret-fixture"}}`, "HTTP 401 Unauthorized", 401, 502},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest("POST", "/v1/images/edits", nil)
			req.Header.Set("Authorization", "Bearer secret-fixture")
			for _, api := range []bool{false, true} {
				recorder := httptest.NewRecorder()
				var w http.ResponseWriter = recorder
				if api {
					w = apiErrorRecorder{recorder}
					writeAIKeepAlive(w)
				}
				response := &http.Response{StatusCode: tc.upstream, Body: io.NopCloser(strings.NewReader(tc.body))}
				var saved string
				writeAIResponse(w, req, response, []byte(tc.body), nil, func(message string) { saved = message })
				var result struct {
					Msg   string
					Error struct{ Message string }
				}
				if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
					t.Fatal(err)
				}
				message, status := result.Msg, 200
				if api {
					message, status = result.Error.Message, tc.apiStatus
				}
				if message != tc.want || saved != message || recorder.Code != status {
					t.Fatalf("api=%t status=%d message=%q saved=%q", api, recorder.Code, message, saved)
				}
			}
		})
	}
}

func TestImageRecoveryForwardsFailure(t *testing.T) {
	for _, tc := range []struct {
		body       string
		httpStatus int
		want       string
	}{
		{`{"detail":"Access Denied for Image"}`, 403, "Access Denied for Image"},
		{`{"status":"failed","error":{"code":"rejected","message":"图片超过大小限制"}}`, 200, "图片超过大小限制"},
		{`{"status":"failed","error":"HTTP 401 Unauthorized","error_status":401}`, 200, "HTTP 401 Unauthorized"},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(tc.httpStatus); io.WriteString(w, tc.body) }))
		defer server.Close()
		req := httptest.NewRequest("POST", server.URL+"/images/generations", nil)
		req.Header.Set("Idempotency-Key", "test")
		_, failure, disposition := recoverImageTask(httptest.NewRecorder(), req, true)
		if disposition != imageTaskRecoveryHandled || failure.message != tc.want {
			t.Fatalf("got %v %q", disposition, failure.message)
		}
	}
}

// 96b21bd: exactly one representation is delivered. The client can always
// decode the original bytes when there is no usable archive URL.
func TestPropertyArchivedImageDelivery(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		data := rapid.SliceOfN(rapid.Byte(), 1, 256).Draw(t, "image")
		url := rapid.SampledFrom([]string{"", "/media/result"}).Draw(t, "url")
		format := rapid.SampledFrom([]string{"url", "", " B64_JSON "}).Draw(t, "format")
		item := map[string]any{"url": "upstream"}
		if rapid.Bool().Draw(t, "inline") {
			item["b64_json"] = base64.StdEncoding.EncodeToString(data)
		}
		setArchivedImageDelivery(item, data, format, url)
		if len(item) != 1 {
			t.Fatal("ambiguous delivery")
		}
		if url != "" && format != " B64_JSON " {
			if item["url"] != url {
				t.Fatal("wrong URL")
			}
		} else if item["b64_json"] != base64.StdEncoding.EncodeToString(data) {
			t.Fatal("wrong image bytes")
		}
	})
}

// 01d8a04, f0e09d8: do not replay accepted or recoverable work.
func TestPropertyImageFailover(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		path := rapid.SampledFrom([]string{"/images/generations", "/images/edits", "/videos"}).Draw(t, "path")
		status := rapid.SampledFrom([]int{200, 202, 400, 403, 408, 429, 500, 502, 503, 504, 520, 521, 522, 523, 524, 525}).Draw(t, "status")
		unsupported := rapid.Bool().Draw(t, "unsupported")
		policy := rapid.Bool().Draw(t, "policy")
		body := []byte("temporarily unavailable")
		if policy {
			body = []byte("CONTENT_POLICY")
		}
		timeout := status == 408 || status == 504 || status >= 520
		want := path != "/videos" && !policy && (status == 500 || status == 502 || status == 503 || timeout && unsupported)
		if shouldFailoverAIImageRequest(path, &http.Response{StatusCode: status}, body, nil, unsupported) != want {
			t.Fatalf("unexpected failover for %s %d", path, status)
		}
	})
}

func TestPropertyAIResponsePreservesPayloadAndPrivateHeaders(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		payload := rapid.SliceOfN(rapid.Byte(), 0, 2048).Draw(t, "payload")
		status := rapid.SampledFrom([]int{200, 201, 202, 206}).Draw(t, "status")
		header := http.Header{"Content-Type": {"image/png"}, "Cache-Control": {"public"}, "Vary": {"Origin"}, "Content-Length": {"9999"}}
		w := httptest.NewRecorder()
		writeAIResponse(w, httptest.NewRequest("GET", "/", nil), &http.Response{StatusCode: status, Header: header, Body: http.NoBody}, payload, nil, nil)
		if !bytes.Equal(w.Body.Bytes(), payload) || w.Code != status || w.Header().Get("Content-Type") != "image/png" || w.Header().Get("Content-Length") != "" {
			t.Fatal("response payload or metadata changed")
		}
		if w.Header().Get("Cache-Control") != "private, no-store" || strings.Join(w.Header().Values("Vary"), ",") != "Cookie,Authorization,X-Organization-ID" {
			t.Fatal("unexpected cache policy")
		}
	})
}
