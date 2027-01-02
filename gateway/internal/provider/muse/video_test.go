package muse

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"
)

var (
	videoAck    = turnAck{MessageID: "ours", SessionID: "s"}
	userMessage = chatEvent{"message.user", []byte(`{"message_id":"ours","session_id":"s"}`)}
	videoReady  = chatEvent{"delta.presentation", []byte(`{"kind":"video","session_id":"s","data":{"videos":[{"missing":true},{"path":"workspace/test.mp4"}]}}`)}
	messageDone = chatEvent{"delta.message_done", []byte(`{"session_id":"s","status":"completed"}`)}
)

func TestBuildVideoPromptDramaAnchorMarkers(t *testing.T) {
	refs := [][]byte{[]byte("img1"), []byte("img2")}

	// 1. 无首帧镜头即使返修备注里出现「首帧」二字，带 REF_ONLY 标记也绝不能强绑 start_image
	refOnly := buildVideoPrompt("DIRECTOR_REF_ONLY_V1开场画面搭建说明：按动作搭建开场。\n画面重点修正：首帧构图再往左一点。", VideoRequest{AspectRatio: "9:16", DurationSeconds: 5, References: refs})
	if strings.Contains(refOnly, "start_image") || strings.Contains(refOnly, "作为视频的首帧") {
		t.Fatalf("REF_ONLY marker prompt must not bind start_image: %s", refOnly)
	}
	if strings.Contains(refOnly, "DIRECTOR_") {
		t.Fatalf("internal DIRECTOR_ marker leaked into upstream prompt: %s", refOnly)
	}
	if !strings.Contains(refOnly, "请参考附带的 2 张图片") {
		t.Fatalf("REF_ONLY prompt should describe references normally: %s", refOnly)
	}

	// 2. 有首帧锚点镜头带 KF_ANCHOR 标记必须绑定第 1 张为 start_image
	withKF := buildVideoPrompt("DIRECTOR_KF_ANCHOR_V1首帧指令：从第 1 张图开始运动。", VideoRequest{AspectRatio: "9:16", DurationSeconds: 5, References: refs})
	if !strings.Contains(withKF, "start_image") || strings.Contains(withKF, "DIRECTOR_") {
		t.Fatalf("KF_ANCHOR prompt must bind start_image and strip marker: %s", withKF)
	}

	// 3. 普通画布不带标记、仅靠「首帧」字样的旧行为保持兼容
	legacy := buildVideoPrompt("首帧构图：陆莽抬矛指向镜头", VideoRequest{References: refs})
	if !strings.Contains(legacy, "start_image") {
		t.Fatalf("legacy unmarked prompt with 首帧 must keep start_image behavior: %s", legacy)
	}
}

func replayMedia(ctx context.Context, kind string, events ...chatEvent) (*mediaImage, error) {
	ch := make(chan chatEvent, len(events))
	for _, ev := range events {
		ch <- ev
	}
	close(ch)
	asset, _, err := waitMediaTurn(ctx, ch, videoAck, kind)
	return asset, err
}

func TestPropertyMuseVideoWaitsForArtifact(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		events := []chatEvent{videoReady, messageDone, userMessage}
		n := rapid.IntRange(1, 6).Draw(rt, "tasks")
		for i := 0; i < n; i++ {
			events = append(events, chatEvent{"task.status", []byte(fmt.Sprintf(`{"task_id":"%d","status":"running","session_id":"s"}`, i))})
		}
		for range rapid.IntRange(1, 6).Draw(rt, "progress") {
			events = append(events, messageDone, chatEvent{"delta.presentation", []byte(`{"kind":"video","session_id":"other","data":{"videos":[{"path":"workspace/other.mp4"}]}}`)})
		}
		for i := 0; i < n; i++ {
			events = append(events, chatEvent{"task.status", []byte(fmt.Sprintf(`{"task_id":"%d","status":"completed","session_id":"s"}`, i))})
		}
		if rapid.Bool().Draw(rt, "resources") {
			events = append(events, chatEvent{"delta.message_done", []byte(`{"status":"completed","resources":[{"kind":"video","uri":"workspace/test.mp4"}]}`)})
		} else {
			events = append(events, videoReady, messageDone)
		}
		asset, err := replayMedia(rt.Context(), "video", events...)
		if err != nil || asset == nil || asset.Path != "workspace/test.mp4" {
			rt.Fatalf("video=%v err=%v", asset, err)
		}
	})
}

func TestMuseTurnBoundaries(t *testing.T) {
	running := chatEvent{"task.status", []byte(`{"task_id":"one","status":"running"}`)}
	next := chatEvent{"message.user", []byte(`{"message_id":"next","session_id":"s"}`)}
	for _, tc := range []struct {
		kind   string
		events []chatEvent
		want   error
	}{
		{"video", []chatEvent{userMessage, messageDone}, ErrTaskFailed},
		{"video", []chatEvent{userMessage, running, messageDone}, ErrTaskSubmissionUnknown},
		{"video", []chatEvent{userMessage, running, messageDone, next, videoReady, messageDone}, ErrTaskSubmissionUnknown},
		{"video", []chatEvent{userMessage, running, {"delta.message_done", []byte(`{"status":"failed"}`)}}, ErrTaskFailed},
		{"image", []chatEvent{userMessage, running, messageDone}, ErrTaskFailed},
	} {
		if _, err := replayMedia(t.Context(), tc.kind, tc.events...); !errors.Is(err, tc.want) {
			t.Fatalf("want %v got %v", tc.want, err)
		}
	}
	image := chatEvent{"delta.presentation", []byte(`{"kind":"image","image_path":"workspace/a.png","data":{"images":[{"path":"workspace/thumb.png"}]}}`)}
	if got, err := replayMedia(t.Context(), "image", userMessage, image, messageDone); err != nil || got.Path != "workspace/a.png" {
		t.Fatalf("image=%v err=%v", got, err)
	}
}

func TestMuseProgressThenFinalWithoutArtifact(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ch := make(chan chatEvent, 4)
		ch <- userMessage
		ch <- chatEvent{"task.status", []byte(`{"task_id":"t","status":"running"}`)}
		ch <- messageDone
		ch <- chatEvent{"task.status", []byte(`{"task_id":"t","status":"completed"}`)}
		start := time.Now()
		_, _, err := waitMediaTurn(t.Context(), ch, videoAck, "video")
		if !errors.Is(err, ErrTaskFailed) || time.Since(start) != 15*time.Second {
			t.Fatalf("err=%v duration=%v", err, time.Since(start))
		}
	})
}

func TestMuseGatewayHandshakeRetry(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(502) }))
	defer server.Close()
	_, badGateway := dialTunnel(t.Context(), "ws"+strings.TrimPrefix(server.URL, "http"), "")
	if !errors.Is(badGateway, errGatewayUnavailable) {
		t.Fatalf("502: %v", badGateway)
	}
	synctest.Test(t, func(t *testing.T) {
		for _, tc := range []struct {
			failure error
			tries   int
		}{{badGateway, 3}, {ErrAuth, 1}, {ErrTaskSubmissionUnknown, 1}, {ErrTaskFailed, 1}, {ErrTemporaryUpstream, 1}} {
			n := 0
			_, err := retryGateway(t.Context(), func() (*tunnel, error) { n++; return nil, tc.failure })
			if n != tc.tries || !errors.Is(err, tc.failure) {
				t.Fatalf("attempts=%d err=%v", n, err)
			}
		}
		start := time.Now()
		attempts := 0
		connected, err := retryGateway(t.Context(), func() (*tunnel, error) {
			attempts++
			if attempts == 1 {
				return nil, badGateway
			}
			return &tunnel{}, nil
		})
		if err != nil || connected == nil || attempts != 2 || time.Since(start) != 3*time.Second {
			t.Fatalf("retry: attempts=%d, err=%v", attempts, err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		n := 0
		_, err = retryGateway(ctx, func() (*tunnel, error) { n++; cancel(); return nil, badGateway })
		if n != 1 || !errors.Is(err, context.Canceled) {
			t.Fatalf("cancel attempts=%d err=%v", n, err)
		}
	})
}

func TestMuseUpstreamFailureReasonCapture(t *testing.T) {
	t.Run("final reply replaces progress text", func(t *testing.T) {
		_, err := replayMedia(t.Context(), "video",
			userMessage,
			chatEvent{"task.status", []byte(`{"task_id":"t1","status":"running","session_id":"s"}`)},
			chatEvent{"delta.text_append", []byte(`{"session_id":"s","text":"正在生成视频，请稍候..."}`)},
			messageDone,
			chatEvent{"task.status", []byte(`{"task_id":"t1","status":"failed","session_id":"s"}`)},
			chatEvent{"delta.text_append", []byte(`{"session_id":"s","text":"I cannot generate this video because it violates our safety guidelines."}`)},
			messageDone,
		)
		if !errors.Is(err, ErrContentPolicy) {
			t.Fatalf("expected ErrContentPolicy, got %v", err)
		}
		var taskErr *TaskError
		if !errors.As(err, &taskErr) || taskErr.Stage != "task_failed" || !strings.Contains(taskErr.Reason, "safety guidelines") || strings.Contains(taskErr.Reason, "正在生成视频") {
			t.Fatalf("unexpected taskErr=%+v", taskErr)
		}
	})

	t.Run("task status error takes precedence", func(t *testing.T) {
		_, err := replayMedia(t.Context(), "video",
			userMessage,
			chatEvent{"task.status", []byte(`{"task_id":"t2","status":"running","session_id":"s"}`)},
			chatEvent{"task.status", []byte(`{"task_id":"t2","status":"failed","session_id":"s","error":"Video generation tool timed out"}`)},
			messageDone,
		)
		if !errors.Is(err, ErrTaskFailed) {
			t.Fatalf("expected ErrTaskFailed, got %v", err)
		}
		var taskErr *TaskError
		if !errors.As(err, &taskErr) || taskErr.Stage != "task_failed" || taskErr.Reason != "Video generation tool timed out" {
			t.Fatalf("unexpected taskErr=%+v", taskErr)
		}
	})

	t.Run("silent completion leaves reason empty", func(t *testing.T) {
		_, err := replayMedia(t.Context(), "video", userMessage, messageDone)
		var taskErr *TaskError
		if !errors.Is(err, ErrTaskFailed) || !errors.As(err, &taskErr) || taskErr.Stage != "no_artifact" || taskErr.Reason != "" {
			t.Fatalf("unexpected err=%v taskErr=%+v", err, taskErr)
		}
	})

	t.Run("rolling 7-day video quota reply classifies as ErrQuotaExhausted", func(t *testing.T) {
		_, err := replayMedia(t.Context(), "video",
			userMessage,
			chatEvent{"delta.text_append", []byte(`{"session_id":"s","text":"这一版暂时生成不了：视频工具又提示近 7 天的视频额度已达上限，额度恢复后你说一声。"}`)},
			messageDone,
		)
		if !errors.Is(err, ErrQuotaExhausted) || errors.Is(err, ErrTaskFailed) || errors.Is(err, ErrContentPolicy) {
			t.Fatalf("expected ErrQuotaExhausted only, got %v", err)
		}
	})

	t.Run("english quota text overrides generic cannot-generate phrase", func(t *testing.T) {
		_, err := replayMedia(t.Context(), "video",
			userMessage,
			chatEvent{"delta.text_append", []byte(`{"session_id":"s","text":"I cannot generate this video because you reached your 7-day video quota limit."}`)},
			messageDone,
		)
		if !errors.Is(err, ErrQuotaExhausted) || errors.Is(err, ErrContentPolicy) {
			t.Fatalf("expected ErrQuotaExhausted, got %v", err)
		}
	})

	t.Run("chinese safety check block classifies as ErrContentPolicy", func(t *testing.T) {
		_, err := replayMedia(t.Context(), "video",
			userMessage,
			chatEvent{"delta.text_append", []byte(`{"session_id":"s","text":"这次没能生成出视频——内置视频生成工具的安全检查拦截了请求，所以没有可播放的 MP4 文件，我也没有用 ffmpeg 裁剪或拼接替代。如果你愿意，我可以保留 4:3、15 秒、红白撞色棚拍、踩点推拉和 House 音乐，只把服装与身体表现改成更偏时尚秀场的版本再重新生成；或者你直接给我一份修改后的 brief，我按新版再试。"}`)},
			messageDone,
		)
		if !errors.Is(err, ErrContentPolicy) || errors.Is(err, ErrTaskFailed) {
			t.Fatalf("expected ErrContentPolicy only, got %v", err)
		}
	})

	t.Run("english safety check block classifies as ErrContentPolicy", func(t *testing.T) {
		_, err := replayMedia(t.Context(), "video",
			userMessage,
			chatEvent{"delta.text_append", []byte(`{"session_id":"s","text":"The built-in video tool's safety check blocked the request."}`)},
			messageDone,
		)
		if !errors.Is(err, ErrContentPolicy) || errors.Is(err, ErrTaskFailed) {
			t.Fatalf("expected ErrContentPolicy only, got %v", err)
		}
	})

	t.Run("non-refusal mention of safety check stays ErrTaskFailed", func(t *testing.T) {
		_, err := replayMedia(t.Context(), "video",
			userMessage,
			chatEvent{"delta.text_append", []byte(`{"session_id":"s","text":"这条关于机场安全检查的简报引用了 3 张图片，但没有附带图片。"}`)},
			messageDone,
		)
		if !errors.Is(err, ErrTaskFailed) || errors.Is(err, ErrContentPolicy) {
			t.Fatalf("expected ErrTaskFailed only, got %v", err)
		}
	})
}

func TestMuseStageErrorsAndFailureSummary(t *testing.T) {
	t.Run("session unassigned carries stage and preserves ErrTemporaryUpstream", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"unassigned","vm_id":""}`))
		}))
		defer srv.Close()
		c := NewClient("")
		c.baseURL = srv.URL
		_, err := c.fetchSession(t.Context(), "hatch_sess=secret-token-value")
		if !errors.Is(err, ErrTemporaryUpstream) || !IsSessionUnassigned(err) {
			t.Fatalf("expected unassigned StageError, got %v", err)
		}
		summary := FailureSummary(err)
		if summary != "session_unassigned detail=unassigned" {
			t.Fatalf("unexpected summary: %q", summary)
		}
		if strings.Contains(summary, "secret-token") || strings.Contains(summary, srv.URL) {
			t.Fatalf("summary leaked private data: %q", summary)
		}
	})

	t.Run("session vm_state DISABLED returns ErrVMDisabled immediately", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"assigned","vm_id":"vm-123","vm_state":"DISABLED"}`))
		}))
		defer srv.Close()
		c := NewClient("")
		c.baseURL = srv.URL
		if _, err := c.fetchSession(t.Context(), "hatch_sess=tok"); !errors.Is(err, ErrVMDisabled) {
			t.Fatalf("fetchSession expected ErrVMDisabled, got %v", err)
		}
		if _, err := c.RenewSession(t.Context(), "hatch_sess=tok", RenewOptions{AllowOneTap: false}); !errors.Is(err, ErrVMDisabled) {
			t.Fatalf("RenewSession expected ErrVMDisabled, got %v", err)
		}
		if got := FailureSummary(ErrVMDisabled); got != "vm_disabled" {
			t.Fatalf("FailureSummary = %q, want vm_disabled", got)
		}
	})

	t.Run("renew detects hatchAdmissionInvalidated as ErrNotActivated", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"type":"hatchAdmissionInvalidated","reason":"waitlist_revoked"}`))
		}))
		defer srv.Close()
		c := NewClient("")
		c.baseURL = srv.URL
		_, err := c.RenewSession(t.Context(), "hatch_sess=tok", RenewOptions{AllowOneTap: false})
		if !errors.Is(err, ErrNotActivated) {
			t.Fatalf("expected ErrNotActivated, got %v", err)
		}
		if got := FailureSummary(err); got != "not_activated" {
			t.Fatalf("FailureSummary = %q, want not_activated", got)
		}
	})

	t.Run("egress 403 and tunnel 502 expose exact stage and status", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`<html>Access Denied</html>`))
		}))
		defer srv.Close()
		c := NewClient("")
		c.baseURL = srv.URL
		_, err := c.fetchSession(t.Context(), "hatch_sess=tok")
		if !errors.Is(err, ErrTemporaryUpstream) || errors.Is(err, ErrNotActivated) {
			t.Fatalf("expected temporary egress error, got %v", err)
		}
		if got := FailureSummary(err); got != "egress http=403" {
			t.Fatalf("FailureSummary = %q, want egress http=403", got)
		}

		wsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) }))
		defer wsSrv.Close()
		_, wsErr := dialTunnel(t.Context(), "ws"+strings.TrimPrefix(wsSrv.URL, "http"), "")
		if !errors.Is(wsErr, errGatewayUnavailable) {
			t.Fatalf("expected errGatewayUnavailable, got %v", wsErr)
		}
		if got := FailureSummary(wsErr); got != "tunnel_dial http=502" {
			t.Fatalf("FailureSummary = %q, want tunnel_dial http=502", got)
		}
	})
}

func TestMuseMultimodalVideoPromptAndAttachmentMIME(t *testing.T) {
	prompt := buildVideoPrompt("按@视频1动作衔接，角色音色参考@音频1", VideoRequest{
		AspectRatio:     "21:9",
		DurationSeconds: 4,
		GenerateAudio:   true,
		References:      [][]byte{[]byte("img1"), []byte("img2")},
		VideoReferences: []MediaReference{{Data: []byte("vid1"), ContentType: "video/mp4", Filename: "clip.mp4"}},
		AudioReferences: []MediaReference{{Data: []byte("aud1"), ContentType: "audio/mpeg", Filename: "voice.mp3"}, {Data: []byte("aud2"), ContentType: "audio/wav", Filename: "sfx.wav"}},
	})
	for _, want := range []string{"画面比例：21:9", "原生单段输出 4 秒", "附带的 2 张图片", "附带 1 段参考视频", "附带 2 段参考音频"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q: %s", want, prompt)
		}
	}

	cases := []struct {
		kind, ct, name string
		data           []byte
		wantMIME       string
		wantExt        string
	}{
		{"video", "video/mp4", "a.mp4", []byte("mp4"), "video/mp4", ".mp4"},
		{"video", "video/mov", "a.mov", []byte("mov"), "video/quicktime", ".mov"},
		{"video", "application/octet-stream", "clip.webm", []byte("webm"), "video/webm", ".webm"},
		{"audio", "audio/mp3", "v.mp3", []byte("mp3"), "audio/mpeg", ".mp3"},
		{"audio", "audio/x-wav", "v.wav", []byte("wav"), "audio/x-wav", ".wav"},
		{"audio", "", "voice.m4a", []byte("m4a"), "audio/mp4", ".m4a"},
		{"audio", "", "bg.flac", []byte("flac"), "audio/flac", ".flac"},
		{"image", "image/jpeg", "p.jpg", []byte{0xff, 0xd8, 0xff, 0xe0}, "image/jpeg", ".jpg"},
	}
	for _, tc := range cases {
		gotMIME := detectAttachmentMIME(tc.kind, tc.data, tc.ct, tc.name)
		if gotMIME != tc.wantMIME {
			t.Fatalf("detectAttachmentMIME(%s,%q,%q) = %q, want %q", tc.kind, tc.ct, tc.name, gotMIME, tc.wantMIME)
		}
		gotExt := extensionForKind(tc.kind, gotMIME, tc.name)
		if gotExt != tc.wantExt {
			t.Fatalf("extensionForKind(%s,%q,%q) = %q, want %q", tc.kind, gotMIME, tc.name, gotExt, tc.wantExt)
		}
	}

	c := NewClient("")
	if _, _, err := c.runMediaTurn(t.Context(), "hatch_sess=tok", "test", nil, []MediaReference{{Data: nil}}, nil, time.Second, "video", false); !errors.Is(err, ErrInvalidParams) {
		t.Fatalf("empty video ref must return ErrInvalidParams, got %v", err)
	}
	if _, _, err := c.runMediaTurn(t.Context(), "hatch_sess=tok", "test", nil, nil, []MediaReference{{Data: nil}}, time.Second, "video", false); !errors.Is(err, ErrInvalidParams) {
		t.Fatalf("empty audio ref must return ErrInvalidParams, got %v", err)
	}
}
