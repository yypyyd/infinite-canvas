package chatgpt

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	http "github.com/bogdanfinn/fhttp"
	tlsclient "github.com/bogdanfinn/tls-client"
)

type conversationReply struct {
	status int
	body   string
}

func TestRecoveryDistinguishesFinalTextFromPendingImage(t *testing.T) {
	t.Setenv("CHATGPT_DEBUG_DUMP", "")
	const final = `{"current_node":"answer","mapping":{"history":{"message":{"author":{"role":"assistant"},"content":{"content_type":"code"}}},"answer":{"message":{"author":{"role":"assistant"},"content":{"content_type":"text","parts":["Example response"]},"recipient":"all","status":"finished_successfully","end_turn":true}}}}`
	const image = `{"mapping":{"output":{"message":{"author":{"role":"tool"},"content":"file-service://result"}}}}`
	for _, tc := range []struct {
		name       string
		snapshots  []string
		foreground bool
		want       string
	}{
		{"confirmed text", []string{final}, false, "text"},
		{"submission still settling", []string{final}, true, "pending"},
		{"image arrives during confirmation", []string{final, image}, false, "result"},
		{"image queued", []string{strings.Replace(final, `"recipient":"all"`, `"metadata":{"image_gen_async":true}`, 1)}, false, "pending"},
		{"tool started", []string{strings.Replace(final, `"role":"assistant"`, `"role":"tool"`, 1)}, false, "pending"},
		{"tool requested", []string{strings.Replace(final, `"history":{"message":{`, `"history":{"message":{"recipient":"image_tool",`, 1)}, false, "pending"},
		{"turn in progress", []string{strings.Replace(final, "finished_successfully", "in_progress", 1)}, false, "pending"},
		{"empty final placeholder", []string{strings.Replace(final, "Example response", " ", 1)}, false, "pending"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				reader := &conversationReader{}
				for _, snapshot := range tc.snapshots {
					reader.replies = append(reader.replies, conversationReply{200, snapshot})
				}
				var refs map[string]bool
				if tc.foreground {
					refs = map[string]bool{}
				}
				start := time.Now()
				const budget = 2 * time.Minute
				files, _, err := new(Client).pollForImage(t.Context(), reader, "fixture", "test-conversation", nil, nil, refs, budget)
				switch tc.want {
				case "text":
					wrapped := AcceptedFailure("test-conversation", err)
					if !errors.Is(wrapped, ErrNoImageOutput) || errors.Is(wrapped, ErrContentPolicy) || !errors.Is(wrapped, ErrTaskAccepted) || time.Since(start) < 30*time.Second || time.Since(start) >= budget {
						t.Fatalf("err=%v elapsed=%s", err, time.Since(start))
					}
				case "pending":
					if err == nil || errors.Is(err, ErrNoImageOutput) || time.Since(start) < budget {
						t.Fatalf("err=%v elapsed=%s", err, time.Since(start))
					}
				case "result":
					if err != nil || len(files) != 1 || files[0] != tc.want {
						t.Fatalf("files=%v err=%v", files, err)
					}
				}
			})
		})
	}
}

type conversationReader struct {
	tlsclient.HttpClient
	replies     []conversationReply
	reads       int
	availableAt time.Time
	retryAfter  string
	readTimes   []time.Time
}

func (reader *conversationReader) Do(request *http.Request) (*http.Response, error) {
	if request.Method != "GET" || request.URL.Path != "/backend-api/conversation/test-conversation" {
		return nil, fmt.Errorf("unexpected request: %s %s", request.Method, request.URL.Path)
	}
	index := min(reader.reads, len(reader.replies)-1)
	if !reader.availableAt.IsZero() && time.Now().Before(reader.availableAt) {
		index = 0
	}
	reply := reader.replies[index]
	reader.readTimes = append(reader.readTimes, time.Now())
	reader.reads++
	return &http.Response{StatusCode: reply.status, Header: http.Header{"Retry-After": {reader.retryAfter}}, Body: io.NopCloser(strings.NewReader(reply.body))}, nil
}

func TestAcceptedImageReadOutcomes(t *testing.T) {
	t.Setenv("CHATGPT_DEBUG_DUMP", "")
	denied := conversationReply{403, "private upstream response"}
	pending := conversationReply{200, `{"mapping":{}}`}
	echo := conversationReply{200, `{"mapping":{"u":{"message":{"author":{"role":"user"},"content":"file-service://input"}},"t":{"message":{"author":{"role":"tool"},"content":"file-service://input"}}}}`}
	image := conversationReply{200, `{"mapping":{"t":{"message":{"author":{"role":"tool"},"content":"file-service://output"}}}}`}
	for _, tc := range []struct {
		name   string
		reads  []conversationReply
		result string
	}{
		{"persistent forbidden", []conversationReply{denied}, "denied"},
		{"persistent unauthorized", []conversationReply{{401, ""}}, "denied"},
		{"readable conversation resets denials", []conversationReply{denied, denied, pending, echo, denied, denied, image}, "image"},
		{"temporary server error and throttling", []conversationReply{denied, denied, {503, ""}, denied, denied, {429, ""}, image}, "image"},
		{"still rendering", []conversationReply{pending}, "pending"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				reader := &conversationReader{replies: tc.reads}
				start := time.Now()
				const budget = 6 * time.Minute
				files, _, err := new(Client).pollForImage(t.Context(), reader, "fixture", "test-conversation", nil, nil, nil, budget)
				if tc.result == "image" {
					if err != nil || len(files) != 1 || files[0] != "output" {
						t.Fatalf("files=%v error=%v", files, err)
					}
					return
				}
				failure := AcceptedFailure("test-conversation", err)
				if err == nil || (ImageResultAccessError(failure) != nil) != (tc.result == "denied") {
					t.Fatalf("unexpected recovery decision: %s", FailureSummary(failure))
				}
				if tc.result == "denied" {
					if reader.reads != 3 || time.Since(start) >= budget || strings.Contains(FailureSummary(failure), denied.body) {
						t.Fatalf("reads=%d elapsed=%v diagnostic=%s", reader.reads, time.Since(start), FailureSummary(failure))
					}
				} else if time.Since(start) < budget || !strings.Contains(FailureSummary(failure), "read_errors=0") {
					t.Fatalf("readable pending conversation: %v", err)
				}
			})
		})
	}
}

func TestLateReadableImageRemainsRecoverable(t *testing.T) {
	t.Setenv("CHATGPT_DEBUG_DUMP", "")
	synctest.Test(t, func(t *testing.T) {
		// One production request delivered after 36m20s. Replay that duration
		// with readable, pending responses followed by the generated asset.
		const delay = 36*time.Minute + 20*time.Second
		start := time.Now()
		reader := &conversationReader{availableAt: start.Add(delay), replies: []conversationReply{
			{200, `{"mapping":{}}`},
			{200, `{"mapping":{"t":{"message":{"author":{"role":"tool"},"content":"file-service://output"}}}}`},
		}}
		for time.Since(start) < 40*time.Minute {
			files, _, err := new(Client).pollForImage(t.Context(), reader, "fixture", "test-conversation", nil, nil, nil, 6*time.Minute)
			if err == nil {
				if len(files) != 1 || files[0] != "output" || time.Since(start) < delay {
					t.Fatalf("files=%v elapsed=%v", files, time.Since(start))
				}
				return
			}
			if ImageResultAccessError(AcceptedFailure("test-conversation", err)) != nil {
				t.Fatalf("stopped a readable task: %v", err)
			}
		}
		t.Fatal("missed late result")
	})
}

func TestDeniedImageReportsLastHTTPReason(t *testing.T) {
	t.Setenv("CHATGPT_DEBUG_DUMP", "")
	for _, tc := range []struct {
		status     int
		body, want string
	}{
		{403, `{"error":{"message":"Image Access Denied"}}`, "Image Access Denied"},
		{401, `<html>sign in</html>`, "HTTP 401 Unauthorized"},
		{403, `{"error":{"message":"credential fixture-token rejected"}}`, "HTTP 403 Forbidden"},
	} {
		synctest.Test(t, func(t *testing.T) {
			reader := &conversationReader{replies: []conversationReply{{tc.status, tc.body}}}
			_, _, err := new(Client).pollForImage(t.Context(), reader, "fixture-token", "test-conversation", nil, nil, nil, 6*time.Minute)
			accepted := AcceptedFailure("test-conversation", err)
			failure := ImageResultAccessError(accepted)
			if failure == nil || failure.Status != tc.status || failure.Error() != tc.want || HTTPFailure(accepted) != nil {
				t.Fatalf("result=%v", failure)
			}
		})
	}
}

// Production traces showed successful reads without an asset between 429s.
// A healthy pending read doesn't produce an image or end a throttling episode.
func TestThrottledResultDoesNotRestartRecovery(t *testing.T) {
	t.Setenv("CHATGPT_DEBUG_DUMP", "")
	synctest.Test(t, func(t *testing.T) {
		pending := conversationReply{200, `{"mapping":{}}`}
		limited := conversationReply{429, `{"error":{"message":"Result read rate limit exceeded"}}`}
		reader := &conversationReader{replies: []conversationReply{limited, pending, limited, limited}}
		start := time.Now()
		_, _, err := new(Client).pollForImage(t.Context(), reader, "fixture", "test-conversation", nil, nil, nil, 6*time.Minute)
		failure := ImageResultAccessError(AcceptedFailure("test-conversation", err))
		if failure == nil || failure.Status != 429 || failure.Error() != "Result read rate limit exceeded" || reader.reads != 4 {
			t.Fatalf("reads=%d elapsed=%s failure=%v diagnostic=%s", reader.reads, time.Since(start), failure, FailureSummary(AcceptedFailure("test-conversation", err)))
		}
		t.Logf("settled after %d reads in %s", reader.reads, time.Since(start))
	})
}

func TestImageReadCooldownAcrossTasks(t *testing.T) {
	t.Setenv("CHATGPT_DEBUG_DUMP", "")
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		client := new(Client)
		limited := &conversationReader{replies: []conversationReply{{429, `{}`}}, retryAfter: "90"}
		_, _, err := client.pollForImage(t.Context(), limited, "account-a", "test-conversation", nil, nil, nil, 30*time.Second)
		if err == nil || limited.reads != 1 || time.Since(start) != 30*time.Second {
			t.Fatalf("first read count=%d, elapsed=%s", limited.reads, time.Since(start))
		}
		image := conversationReply{200, `{"mapping":{"t":{"message":{"author":{"role":"tool"},"content":"file-service://output"}}}}`}
		other := &conversationReader{replies: []conversationReply{image}}
		if _, _, err := client.pollForImage(t.Context(), other, "account-b", "test-conversation", nil, nil, nil, time.Minute); err != nil || !other.readTimes[0].Equal(start.Add(30*time.Second)) {
			t.Fatal("unrelated account delayed", err)
		}
		resumed := &conversationReader{replies: []conversationReply{image}}
		if _, _, err := client.pollForImage(t.Context(), resumed, "account-a", "test-conversation", nil, nil, nil, 2*time.Minute); err != nil || !resumed.readTimes[0].Equal(start.Add(90*time.Second)) {
			t.Fatal("Retry-After not respected across calls", err, resumed.readTimes)
		}
	})
}

func TestImageThrottleEvidenceSurvivesPollDeadline(t *testing.T) {
	t.Setenv("CHATGPT_DEBUG_DUMP", "")
	synctest.Test(t, func(t *testing.T) {
		client := new(Client)
		reader := &conversationReader{replies: []conversationReply{{429, `{}`}}, retryAfter: "70"}
		var failureStatus int
		for round := 0; round < 3; round++ {
			_, _, err := client.pollForImage(t.Context(), reader, "fixture", "test-conversation", nil, nil, nil, time.Minute)
			failure := ImageResultAccessError(AcceptedFailure("test-conversation", err))
			if failure != nil {
				failureStatus = failure.Status
				break
			}
		}
		if reader.reads != 3 || failureStatus != 429 {
			t.Fatalf("reads=%d terminal status=%d", reader.reads, failureStatus)
		}
		for i := 1; i < len(reader.readTimes); i++ {
			if reader.readTimes[i].Sub(reader.readTimes[i-1]) < 70*time.Second {
				t.Fatal("read before Retry-After")
			}
		}
	})
}

func TestGIFScenePreservedAfterSheetInstruction(t *testing.T) {
	const scene = "好看的女孩跳舞"
	gif := imagePrompt(scene, "1:1", "1K", "", "gif")
	if !strings.HasPrefix(gif, "请绘制一张静态的九宫格分镜图，用连续九帧表现以下场景和动作。\n"+scene+"\n") || !strings.Contains(gif, "3 列 3 行") || strings.Count(gif, scene) != 1 || strings.Contains(gif, "GIF") || !strings.HasSuffix(gif, "1:1") {
		t.Fatal("GIF format, scene or layout lost")
	}
	if plain := imagePrompt(scene, "", "", "", ""); plain != scene {
		t.Fatal("unexpected change to static image prompt")
	}
}

func TestImageGenErrorAndLocalizedPolicyRefusalSettleFast(t *testing.T) {
	t.Setenv("CHATGPT_DEBUG_DUMP", "")
	// Matches the live gpt-6-t-mini commentary error tree emitted under the
	// image tool call when the post-generation safety filter or renderer fails.
	const zhGuardrailRefusal = `{"current_node":"err","mapping":{"call":{"children":["err"],"message":{"author":{"role":"assistant"},"recipient":"t2uay3k.sj1i4kz","channel":"commentary","status":"finished_successfully","end_turn":false,"content":{"content_type":"code"}}},"err":{"parent":"call","children":[],"message":{"author":{"role":"assistant"},"recipient":"all","channel":"commentary","status":"finished_successfully","end_turn":true,"content":{"content_type":"text","parts":["非常抱歉，生成的图片可能违反了关于裸露、色情或情色内容的防护限制。如果你认为此判断有误，请重试或修改提示语。"]},"metadata":{"is_error":true}}}}}`
	const zhPolicyRefusal = `{"current_node":"err","mapping":{"call":{"children":["err"],"message":{"author":{"role":"assistant"},"recipient":"t2uay3k.sj1i4kz","channel":"commentary","status":"finished_successfully","end_turn":false,"content":{"content_type":"code"}}},"err":{"parent":"call","children":[],"message":{"author":{"role":"assistant"},"recipient":"all","channel":"commentary","status":"finished_successfully","end_turn":true,"content":{"content_type":"text","parts":["非常抱歉，生成的图片可能违反了我们的内容政策。如果你认为此判断有误，请重试或修改提示语。"]},"metadata":{"is_error":true}}}}}`
	const structuralError = `{"current_node":"err","mapping":{"call":{"children":["err"],"message":{"author":{"role":"assistant"},"recipient":"t2uay3k.sj1i4kz","channel":"commentary","status":"finished_successfully","end_turn":false,"content":{"content_type":"code"}}},"err":{"parent":"call","children":[],"message":{"author":{"role":"assistant"},"recipient":"all","channel":"commentary","status":"finished_successfully","end_turn":true,"content":{"content_type":"text","parts":["生成图片时出现未知错误，请稍后重试。"]},"metadata":{"is_error":true}}}}}`
	const toolPromptEchoOnly = `{"current_node":"call","mapping":{"call":{"children":[],"message":{"author":{"role":"assistant"},"recipient":"t2uay3k.sj1i4kz","channel":"commentary","status":"finished_successfully","end_turn":false,"content":{"content_type":"code","text":"{\"prompt\":\"无法生成此图片\"}"}}}}}`

	for _, tc := range []struct {
		name       string
		snapshot   string
		foreground bool
		wantErr    error
		wantPend   bool
	}{
		{"zh guardrail refusal foreground", zhGuardrailRefusal, true, ErrContentPolicy, false},
		{"zh guardrail refusal recovery", zhGuardrailRefusal, false, ErrContentPolicy, false},
		{"zh content policy refusal foreground", zhPolicyRefusal, true, ErrContentPolicy, false},
		{"structural metadata is_error foreground", structuralError, true, ErrNoImageOutput, false},
		{"structural metadata is_error recovery", structuralError, false, ErrNoImageOutput, false},
		{"tool call prompt text does not false-positive", toolPromptEchoOnly, true, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				reader := &conversationReader{replies: []conversationReply{{200, tc.snapshot}}}
				var refs map[string]bool
				if tc.foreground {
					refs = map[string]bool{}
				}
				start := time.Now()
				const budget = 2 * time.Minute
				_, _, err := new(Client).pollForImage(t.Context(), reader, "fixture", "test-conversation", nil, nil, refs, budget)
				if tc.wantPend {
					if err == nil || errors.Is(err, ErrContentPolicy) || errors.Is(err, ErrNoImageOutput) || time.Since(start) < budget {
						t.Fatalf("expected pending until budget, got err=%v elapsed=%s", err, time.Since(start))
					}
					return
				}
				wrapped := AcceptedFailure("test-conversation", err)
				if !errors.Is(wrapped, tc.wantErr) || !errors.Is(wrapped, ErrTaskAccepted) || time.Since(start) >= budget {
					t.Fatalf("want=%v got err=%v elapsed=%s", tc.wantErr, err, time.Since(start))
				}
			})
		})
	}

	snap := imageSnapshotState(map[string]any{
		"current_node": "err",
		"mapping": map[string]any{
			"err": map[string]any{
				"message": map[string]any{
					"author":   map[string]any{"role": "assistant"},
					"content":  map[string]any{"content_type": "text"},
					"status":   "finished_successfully",
					"end_turn": true,
					"metadata": map[string]any{"is_error": true},
				},
			},
		},
	})
	if !strings.Contains(snap, "current_error=true") {
		t.Fatalf("expected current_error=true in snapshot, got %q", snap)
	}
}

type stubAssetHTTPClient struct {
	tlsclient.HttpClient
	calls int
	do    func(*http.Request) (*http.Response, error)
}

func (s *stubAssetHTTPClient) Do(req *http.Request) (*http.Response, error) {
	s.calls++
	return s.do(req)
}

func TestOpenValidatedAssetDirectSameHostAndFallback(t *testing.T) {
	pngBytes := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 13, 'I', 'H', 'D', 'R', 0, 0, 0, 1}
	estuaryURL, _ := url.Parse("https://chatgpt.com/backend-api/estuary/content?id=file_1&sig=ok")
	cdnURL, _ := url.Parse("https://files.oaiusercontent.com/file_1.png")
	allowedHosts := []string{"chatgpt.com", "openai.com", "oaiusercontent.com"}

	makePNGResp := func() *http.Response {
		return &http.Response{
			StatusCode:    200,
			ContentLength: int64(len(pngBytes)),
			Header:        http.Header{"Content-Type": {"image/png"}},
			Body:          io.NopCloser(bytes.NewReader(pngBytes)),
		}
	}

	c := NewClient("http://127.0.0.1:8080")
	key := proxyCacheKey("tok", 0, c.resolveProxy("tok", 0))
	directStub := &stubAssetHTTPClient{}
	proxyStub := &stubAssetHTTPClient{do: func(*http.Request) (*http.Response, error) { return makePNGResp(), nil }}
	c.cachedBaseProxy = c.proxy
	c.cachedAssetSessions = map[string]tlsclient.HttpClient{key: proxyStub}
	c.cachedDirectAssetClient = directStub

	// 1. Same-host chatgpt.com estuary succeeds directly without spending proxy traffic.
	directStub.do = func(req *http.Request) (*http.Response, error) {
		if auth := req.Header["authorization"]; len(auth) == 0 || auth[0] != "Bearer tok" {
			t.Fatalf("expected bearer header on same-host direct fetch, got %v", auth)
		}
		return makePNGResp(), nil
	}
	rc, ct, err := c.openValidatedAsset(t.Context(), "tok", estuaryURL, allowedHosts, 5)
	if err != nil {
		t.Fatalf("same-host direct failed: %v", err)
	}
	got, _ := io.ReadAll(rc)
	_ = rc.Close()
	if ct != "image/png" || !bytes.Equal(got, pngBytes) {
		t.Fatalf("unexpected image result ct=%q len=%d", ct, len(got))
	}
	if directStub.calls != 1 || proxyStub.calls != 0 {
		t.Fatalf("expected 1 direct / 0 proxy calls, got direct=%d proxy=%d", directStub.calls, proxyStub.calls)
	}

	// 2. Direct 403 and HTML-200 seamlessly fall back to proxy and arm same-host cooldown after 2 failures.
	directStub.do = func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 403, Header: http.Header{"Content-Type": {"text/html"}}, Body: io.NopCloser(strings.NewReader("<html>cf</html>"))}, nil
	}
	rc, _, err = c.openValidatedAsset(t.Context(), "tok", estuaryURL, allowedHosts, 5)
	if err != nil {
		t.Fatalf("403 fallback failed: %v", err)
	}
	_, _ = io.ReadAll(rc)
	_ = rc.Close()

	directStub.do = func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/html"}}, Body: io.NopCloser(strings.NewReader("<html>challenge</html>"))}, nil
	}
	rc, _, err = c.openValidatedAsset(t.Context(), "tok", estuaryURL, allowedHosts, 5)
	if err != nil {
		t.Fatalf("html-200 fallback failed: %v", err)
	}
	_, _ = io.ReadAll(rc)
	_ = rc.Close()
	if c.allowSameHostDirectAsset(time.Now()) {
		t.Fatal("expected same-host direct cooldown after 2 consecutive failures")
	}

	// 3. During cooldown, chatgpt.com skips direct and goes straight to proxy.
	directCallsBefore := directStub.calls
	proxyCallsBefore := proxyStub.calls
	rc, _, err = c.openValidatedAsset(t.Context(), "tok", estuaryURL, allowedHosts, 5)
	if err != nil {
		t.Fatalf("cooldown proxy fetch failed: %v", err)
	}
	_, _ = io.ReadAll(rc)
	_ = rc.Close()
	if directStub.calls != directCallsBefore || proxyStub.calls != proxyCallsBefore+1 {
		t.Fatalf("expected direct skipped during cooldown: direct=%d->%d proxy=%d->%d", directCallsBefore, directStub.calls, proxyCallsBefore, proxyStub.calls)
	}

	// 4. External CDN host still tries direct even while chatgpt.com same-host direct is cooling down.
	directStub.do = func(*http.Request) (*http.Response, error) { return makePNGResp(), nil }
	directCallsBefore = directStub.calls
	proxyCallsBefore = proxyStub.calls
	rc, _, err = c.openValidatedAsset(t.Context(), "tok", cdnURL, allowedHosts, 5)
	if err != nil {
		t.Fatalf("external CDN direct failed: %v", err)
	}
	_, _ = io.ReadAll(rc)
	_ = rc.Close()
	if directStub.calls != directCallsBefore+1 || proxyStub.calls != proxyCallsBefore {
		t.Fatalf("expected external CDN direct during chatgpt.com cooldown: direct=%d->%d proxy=%d->%d", directCallsBefore, directStub.calls, proxyCallsBefore, proxyStub.calls)
	}
}

func TestOpenValidatedAssetDedicatedAssetProxyAndFallback(t *testing.T) {
	pngBytes := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 13, 'I', 'H', 'D', 'R', 0, 0, 0, 1}
	estuaryURL, _ := url.Parse("https://chatgpt.com/backend-api/estuary/content?id=file_2&sig=ok")
	allowedHosts := []string{"chatgpt.com", "openai.com", "oaiusercontent.com"}

	makePNGResp := func() *http.Response {
		return &http.Response{
			StatusCode:    200,
			ContentLength: int64(len(pngBytes)),
			Header:        http.Header{"Content-Type": {"image/png"}},
			Body:          io.NopCloser(bytes.NewReader(pngBytes)),
		}
	}

	c := NewClient("http://127.0.0.1:8080")
	const dedicatedURL = "socks5://asset-user:asset-pass@127.0.0.1:1080"
	c.SetAssetProxy(dedicatedURL)
	key := proxyCacheKey("tok", 0, c.resolveProxy("tok", 0))
	directStub := &stubAssetHTTPClient{do: func(*http.Request) (*http.Response, error) {
		t.Fatal("direct session should not be probed on chatgpt.com when dedicated asset proxy is active")
		return nil, nil
	}}
	dedicatedStub := &stubAssetHTTPClient{}
	proxyStub := &stubAssetHTTPClient{do: func(*http.Request) (*http.Response, error) { return makePNGResp(), nil }}
	c.cachedBaseProxy = c.proxy
	c.cachedAssetSessions = map[string]tlsclient.HttpClient{key: proxyStub}
	c.cachedDirectAssetClient = directStub
	c.cachedDedicatedAssetProxy = dedicatedURL
	c.cachedDedicatedAssetClient = dedicatedStub

	// 1. Same-host estuary uses dedicated asset proxy directly without touching direct or main proxy.
	dedicatedStub.do = func(req *http.Request) (*http.Response, error) {
		if auth := req.Header["authorization"]; len(auth) == 0 || auth[0] != "Bearer tok" {
			t.Fatalf("expected bearer header on dedicated asset fetch, got %v", auth)
		}
		return makePNGResp(), nil
	}
	rc, ct, err := c.openValidatedAsset(t.Context(), "tok", estuaryURL, allowedHosts, 5)
	if err != nil {
		t.Fatalf("dedicated asset proxy fetch failed: %v", err)
	}
	got, _ := io.ReadAll(rc)
	_ = rc.Close()
	if ct != "image/png" || !bytes.Equal(got, pngBytes) {
		t.Fatalf("unexpected image result ct=%q len=%d", ct, len(got))
	}
	if directStub.calls != 0 || dedicatedStub.calls != 1 || proxyStub.calls != 0 {
		t.Fatalf("expected 0 direct / 1 dedicated / 0 main proxy calls, got direct=%d dedicated=%d proxy=%d", directStub.calls, dedicatedStub.calls, proxyStub.calls)
	}

	// 2. Two consecutive dedicated proxy failures fall back to main proxy and arm dedicated cooldown.
	dedicatedStub.do = func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 502, Header: http.Header{"Content-Type": {"text/plain"}}, Body: io.NopCloser(strings.NewReader("bad gateway"))}, nil
	}
	for i := 0; i < 2; i++ {
		rc, _, err = c.openValidatedAsset(t.Context(), "tok", estuaryURL, allowedHosts, 5)
		if err != nil {
			t.Fatalf("fallback %d failed: %v", i, err)
		}
		_, _ = io.ReadAll(rc)
		_ = rc.Close()
	}
	if c.allowDedicatedAssetProxy(time.Now()) {
		t.Fatal("expected dedicated asset proxy cooldown after 2 consecutive failures")
	}
	if proxyStub.calls != 2 {
		t.Fatalf("expected 2 main proxy fallback calls, got %d", proxyStub.calls)
	}

	// 3. Updating asset proxy URL clears cooldown and drops cached client.
	c.SetAssetProxy("socks5://asset-user:asset-pass@127.0.0.1:1081")
	if !c.allowDedicatedAssetProxy(time.Now()) {
		t.Fatal("expected SetAssetProxy change to reset cooldown")
	}
}
