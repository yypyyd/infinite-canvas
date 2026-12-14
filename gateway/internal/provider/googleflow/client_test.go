package googleflow

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
)

type testTransport func(*http.Request) (*http.Response, error)

func (f testTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func mockAPI(t *testing.T, handle func(*http.Request) (int, string)) Account {
	t.Helper()
	old := api.Transport
	t.Cleanup(func() { api.Transport = old })
	api.Transport = testTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Scheme != "https" || r.URL.Host != "api.useapi.net" || r.Header.Get("Authorization") != "Bearer test-token" {
			t.Fatal("unexpected destination or authorization")
		}
		status, body := handle(r)
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	return Account{Email: "studio@example.com", Token: "test-token"}
}

func TestFlowBalance(t *testing.T) {
	for _, tc := range []struct {
		body    string
		wantErr error
		known   bool
	}{
		{`{"health":"OK","credits":{"credits":0}}`, nil, true},
		{`{"health":"OK"}`, nil, false},
		{`{"health":"disconnected","credits":{"credits":50}}`, ErrAccount, false},
	} {
		a := mockAPI(t, func(r *http.Request) (int, string) {
			if r.Method != "GET" || r.URL.Path != "/v1/google-flow/accounts/studio@example.com" {
				t.Fatal("probe did not use the specified account")
			}
			return 200, tc.body
		})
		b, err := a.Balance(t.Context())
		if !errors.Is(err, tc.wantErr) || (b.Credits != nil) != tc.known || tc.known && *b.Credits != 0 {
			t.Fatalf("balance %+v, error %v", b, err)
		}
	}
}

func TestFlowReferenceAndVideoPoll(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var posts, polls int
		a := mockAPI(t, func(r *http.Request) (int, string) {
			switch r.Method + " " + r.URL.Path {
			case "POST /v1/google-flow/assets/studio@example.com":
				if r.Header.Get("Content-Type") != "image/png" {
					t.Fatal("expected PNG upload")
				}
				return 200, `{"mediaGenerationId":{"mediaGenerationId":"ref-1"}}`
			case "POST /v1/google-flow/videos":
				posts++
				var body map[string]any
				if json.NewDecoder(r.Body).Decode(&body) != nil || body["email"] != "studio@example.com" ||
					body["model"] != "veo-3.1-lite" || body["referenceImage_1"] != "ref-1" ||
					body["aspectRatio"] != "portrait" || body["duration"] != float64(8) || body["async"] != true {
					t.Fatal("incorrect video request")
				}
				return 201, `{"jobid":"job:1","status":"created"}`
			case "GET /v1/google-flow/jobs/job:1":
				polls++
				if polls == 1 {
					return 503, "busy"
				}
				return 200, `{"jobid":"job:1","status":"completed","response":{"media":[{"mediaGenerationId":"v-1"}]}}`
			}
			t.Fatal("unexpected call")
			return 500, ""
		})
		job, err := a.Submit(t.Context(), Request{Model: "veo-3.1-lite", Prompt: "clouds", AspectRatio: "9:16", Duration: 8, References: [][]byte{[]byte("\x89PNG\r\n\x1a\n")}})
		if err != nil {
			t.Fatal(err)
		}
		result, err := a.Wait(t.Context(), job)
		if err != nil || result.MediaGenerationID != "v-1" || posts != 1 || polls != 2 {
			t.Fatalf("result %q, posts %d, polls %d, error %v", result.MediaGenerationID, posts, polls, err)
		}
	})
}

func TestFlowImageAndSubmissionErrors(t *testing.T) {
	for status, expected := range map[int]error{200: nil, 400: ErrInvalidParams, 401: ErrAuth, 402: ErrSubscription, 429: ErrTemporary, 500: ErrSubmissionUnknown} {
		a := mockAPI(t, func(r *http.Request) (int, string) {
			var body map[string]any
			if r.URL.Path != "/v1/google-flow/images" || json.NewDecoder(r.Body).Decode(&body) != nil ||
				body["resolution"] != "2k" || body["email"] != "studio@example.com" || body["count"] != float64(1) {
				t.Fatal("incorrect image request")
			}
			if status != 200 {
				return status, "test-token"
			}
			return 200, `{"jobId":"image-1","media":[{"image":{"generatedImage":{"fifeUrl":"https://example.com/picture"}}}]}`
		})
		job, err := a.Submit(t.Context(), Request{Model: "nano-banana-3", Resolution: "2K", AspectRatio: "1:1", Prompt: "flower"})
		if err != expected {
			t.Fatalf("status %d, error %v", status, err)
		}
		if err == nil {
			media, err := a.Wait(t.Context(), job)
			if err != nil || media.Image.GeneratedImage.FifeURL != "https://example.com/picture" {
				t.Fatal("image result missing")
			}
		}
	}
}
