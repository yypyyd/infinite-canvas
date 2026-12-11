package adobe

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"

	http "github.com/bogdanfinn/fhttp"
	tlsclient "github.com/bogdanfinn/tls-client"
	"pgregory.net/rapid"
)

type countingAssigner struct {
	calls atomic.Int64
}

func (a *countingAssigner) Assign(ctx context.Context, accountID, region string) (string, bool) {
	a.calls.Add(1)
	return "http://127.0.0.1:8888", true
}

func (a *countingAssigner) Rotate(accountID string) {}

type stubTLSClient struct {
	tlsclient.HttpClient
	fn func(req *http.Request) (*http.Response, error)
}

func (s *stubTLSClient) Do(req *http.Request) (*http.Response, error) {
	return s.fn(req)
}

func TestPropertyGPTImage2DimensionsCap2048AndAlign16(t *testing.T) {
	ratios := []string{"21:9", "16:9", "5:4", "4:3", "3:2", "1:1", "4:5", "3:4", "2:3", "9:16", "unknown", ""}
	qualities := []string{"", "low", "medium", "high"}
	rapid.Check(t, func(rt *rapid.T) {
		ratio := rapid.SampledFrom(ratios).Draw(rt, "ratio")
		quality := rapid.SampledFrom(qualities).Draw(rt, "quality")
		spec := ResolveModelSpec("firefly-gpt-image-2")
		payloads := buildGPTImagePayloads(spec, "test prompt", ratio, "2K", quality, nil)
		if len(payloads) == 0 {
			rt.Fatalf("empty payloads")
		}
		sizeMap := payloads[0]["size"].(map[string]any)
		w := sizeMap["width"].(int)
		h := sizeMap["height"].(int)
		if max(w, h) != 2048 {
			rt.Fatalf("2K ratio=%q long edge=%d want=2048 (w=%d h=%d)", ratio, max(w, h), w, h)
		}
		if w%16 != 0 || h%16 != 0 || min(w, h) <= 0 {
			rt.Fatalf("2K ratio=%q dimensions not 16-aligned positive: w=%d h=%d", ratio, w, h)
		}
	})
}

func TestPropertyDirectTLSClientNeverExtractsResidentialProxy(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		assigner := &countingAssigner{}
		client := NewClient("", "")
		client.SetAssigner(assigner)
		account := rapid.StringMatching(`[a-z0-9-]{1,16}`).Draw(rt, "account")
		_, err := client.newTLSSession(currentAdobeFingerprint(), false, account)
		if err != nil {
			rt.Fatalf("newTLSSession(useProxy=false) failed: %v", err)
		}
		if got := assigner.calls.Load(); got != 0 {
			rt.Fatalf("direct TLS client invoked proxy assigner %d times (want 0)", got)
		}
	})
}

func TestPollImageDetectsTasteExhaustedAndRetriesTransient5xx(t *testing.T) {
	t.Run("taste_exhausted", func(t *testing.T) {
		client := NewClient("", "")
		sess := &tlsSession{
			fp: currentAdobeFingerprint(),
			client: &stubTLSClient{fn: func(req *http.Request) (*http.Response, error) {
				h := make(http.Header)
				h.Set("x-access-error", "taste_exhausted")
				return &http.Response{
					StatusCode: 403,
					Header:     h,
					Body:       io.NopCloser(strings.NewReader(`{"error":"taste_exhausted"}`)),
				}, nil
			}},
		}
		_, _, err := client.pollImage(context.Background(), sess, sess, "tok", "https://firefly-3p.ff.adobe.io/v2/status/1", false)
		if !errors.Is(err, ErrTrialExhausted) {
			t.Fatalf("pollImage taste_exhausted returned %v, want ErrTrialExhausted", err)
		}
	})

	t.Run("transient_502_retries_then_succeeds", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			client := NewClient("", "")
			var calls int
			sess := &tlsSession{
				fp: currentAdobeFingerprint(),
				client: &stubTLSClient{fn: func(req *http.Request) (*http.Response, error) {
					calls++
					if calls <= 2 {
						return &http.Response{
							StatusCode: 502,
							Header:     make(http.Header),
							Body:       io.NopCloser(strings.NewReader("bad gateway")),
						}, nil
					}
					return &http.Response{
						StatusCode: 200,
						Header:     make(http.Header),
						Body:       io.NopCloser(strings.NewReader(`{"status":"succeeded","outputs":[{"image":{"presignedUrl":"https://cdn.adobe.io/out.png"}}]}`)),
					}, nil
				}},
			}
			meta, _, err := client.pollImage(context.Background(), sess, sess, "tok", "https://firefly-3p.ff.adobe.io/v2/status/2", false)
			if err != nil {
				t.Fatalf("pollImage failed after transient 502: %v", err)
			}
			if meta["image_url"] != "https://cdn.adobe.io/out.png" || calls != 3 {
				t.Fatalf("unexpected poll result: calls=%d meta=%+v", calls, meta)
			}
		})
	})

	t.Run("exhausted_poll_502_never_wraps_temporary_failover", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			client := NewClient("", "")
			sess := &tlsSession{
				fp: currentAdobeFingerprint(),
				client: &stubTLSClient{fn: func(req *http.Request) (*http.Response, error) {
					return &http.Response{
						StatusCode: 502,
						Header:     make(http.Header),
						Body:       io.NopCloser(strings.NewReader("bad gateway")),
					}, nil
				}},
			}
			_, _, err := client.pollImage(context.Background(), sess, sess, "tok", "https://firefly-3p.ff.adobe.io/v2/status/3", false)
			if err == nil {
				t.Fatalf("expected error after exhausting transient poll retries")
			}
			if errors.Is(err, ErrTemporaryUpstream) || errors.Is(err, ErrDeadUpstream) {
				t.Fatalf("post-acceptance poll failure must not wrap failover errors: got %v", err)
			}
		})
	})
}

func TestArkosePersistentNodeWorkerHandlesLargeOutputAndWarmReuse(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node binary not installed")
	}
	// Minimal synthetic SDK matching arkose_encrypt.cjs marker and call regex
	// that returns a >16 KB payload to verify pipe-buffer completeness (>8 KB)
	// and proves the warm worker reuses the compiled VM without re-sending source.
	syntheticSDK := `
	(function(){
		var le = { K: function(v){ return "h:" + String(v).length; } };
		var O = { jt: "build-test-1", i8: "3.0.0" };
		var compiles = (globalThis.__compiles = (globalThis.__compiles || 0) + 1);
		function Rn(profile, host, pk) {
			return Promise.resolve({
				data: "X".repeat(18000) + ":c" + compiles + ":ua=" + navigator.userAgent,
				timestamp: 1700000000
			});
		}
		if (false) { switch (0) { case 0: ,Rn(a,b,c.publicKey);case 1:if(x.data,x.timestamp,true){} } }
		var a = 1,Pn=n(4166),In=n(2389);
	})();
	`
	// Ensure valid JS around the regex match while still matching arkose_encrypt.cjs regex.
	syntheticSDK = `
	(function(){
		var le = { K: function(v){ return "h:" + String(v).length; } };
		var O = { jt: "build-test-1", i8: "3.0.0" };
		var compiles = (globalThis.__compiles = (globalThis.__compiles || 0) + 1);
		function Rn(profile, host, pk) {
			return Promise.resolve({
				data: "X".repeat(18000) + ":c" + compiles + ":ua=" + navigator.userAgent,
				timestamp: 1700000000
			});
		}
		function dummy(x, a, b, c) { switch (0) { case 0: x=0,Rn(a,b,c.publicKey);case 1:if(x.data,x.timestamp,true){} } }
		var a = 1,Pn=n(4166),In=n(2389);
	})();
	`
	w, err := startArkoseNodeWorker()
	if err != nil {
		t.Fatalf("startArkoseNodeWorker failed: %v", err)
	}
	defer w.close()

	for i, ua := range []string{"UA-One", "UA-Two", "UA-Three"} {
		// On i > 0, w.sourceKey already matches so Go omits the source completely!
		res, transportErr, err := runArkoseWorkerRequest(context.Background(), w, syntheticSDK, "key-v1", ua)
		if err != nil || transportErr {
			t.Fatalf("call %d failed: transportErr=%v err=%v", i, transportErr, err)
		}
		if len(res.Data) < 18000 {
			t.Fatalf("call %d truncated output: len=%d", i, len(res.Data))
		}
		if !strings.HasSuffix(res.Data, ":c1:ua="+ua) {
			t.Fatalf("call %d expected warm VM reuse (compiles=1) and updated UA %q, got tail=%q", i, ua, res.Data[len(res.Data)-40:])
		}
	}
}
