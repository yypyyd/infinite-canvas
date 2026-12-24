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
}
