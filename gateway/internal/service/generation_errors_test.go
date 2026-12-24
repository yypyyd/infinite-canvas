package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/grok"
	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/muse"
	"github.com/yypyyd/infinite-canvas/internal/errtext"
	"pgregory.net/rapid"
)

// 9ff793a: the status and safe user-facing reason survive persistence and replay.
func TestPropertyImageFailureReplay(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		status := rapid.SampledFrom([]int{401, 403, 429}).Draw(t, "status")
		checkImageFailureReplay(t, &errtext.Failure{Status: status, Detail: rapid.StringMatching(`[a-zA-Z一-龥 ]{0,40}`).Draw(t, "detail")})
	})
}

func TestImageFailureSurvivesRecoveryAndReplay(t *testing.T) {
	for _, detail := range []*errtext.Failure{{Status: 403, Detail: "Access Denied for Image"}, {Status: 401}, {Status: 429, Detail: "Rate Limit Reached"}} {
		checkImageFailureReplay(t, detail)
	}
}

func TestMuseAndGrokUpstreamErrorsSurviveStorage(t *testing.T) {
	cases := []struct {
		name     string
		err      error
		contains string
		forbids  string
	}{
		{
			name:     "muse upstream reply sanitized",
			err:      &muse.TaskError{Cause: muse.ErrTaskFailed, Kind: "video", Stage: "task_failed", Reason: "Meta Muse failed on workspace/imagine_media/a.mp4: Duration exceeds limit https://muse.ai/help"},
			contains: "视频生成任务失败：",
			forbids:  "muse.ai",
		},
		{
			name:     "muse content policy with reason",
			err:      &muse.TaskError{Cause: muse.ErrContentPolicy, Kind: "video", Stage: "no_artifact", Reason: "无法生成该视频，触发内容安全限制"},
			contains: "内容安全审核未通过：无法生成该视频，触发内容安全限制",
		},
		{
			name:     "muse silent failure does not fabricate",
			err:      &muse.TaskError{Cause: muse.ErrTaskFailed, Kind: "video", Stage: "task_failed", Reason: ""},
			contains: "上游视频任务执行失败（未返回具体说明）",
		},
		{
			name:     "muse quota exhaustion maps to provider quota",
			err:      &muse.TaskError{Cause: muse.ErrQuotaExhausted, Kind: "video", Stage: "no_artifact", Reason: "视频工具又提示近 7 天的视频额度已达上限"},
			contains: "生成额度已用完",
		},
		{
			name:     "grok rejection preserves upstream message",
			err:      grok.AcceptedFailure("https://grok.com/v/1", &grok.RejectionError{Reason: "Prompt moderated by safety filter", IsContentPolicy: true}),
			contains: "内容安全审核未通过：Prompt moderated by safety filter",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stored := storedGenerationError(tc.err)
			got := safeStoredGenerationError(stored)
			if !strings.Contains(got, tc.contains) {
				t.Fatalf("got %q, want substring %q (stored=%q)", got, tc.contains, stored)
			}
			if tc.forbids != "" && strings.Contains(strings.ToLower(got), strings.ToLower(tc.forbids)) {
				t.Fatalf("got %q contains forbidden %q", got, tc.forbids)
			}
		})
	}
	museQuotaErr := &muse.TaskError{Cause: muse.ErrQuotaExhausted, Kind: "video", Stage: "no_artifact", Reason: "近 7 天的视频额度已达上限"}
	isAuth, isQuota, isTemp, isDead := museErrClass(museQuotaErr)
	if isAuth || !isQuota || isTemp || isDead {
		t.Fatalf("museErrClass(%v) = (%t,%t,%t,%t), want quota failover", museQuotaErr, isAuth, isQuota, isTemp, isDead)
	}
	if noRouteFailover(museQuotaErr) || !routeFailoverSafe(museQuotaErr) {
		t.Fatalf("muse quota must allow failover: noRoute=%t safe=%t", noRouteFailover(museQuotaErr), routeFailoverSafe(museQuotaErr))
	}
}

func checkImageFailureReplay(t rapid.TB, detail *errtext.Failure) {
	stored := detail.Stored()
	message := safeStoredGenerationError(stored)
	if message != detail.Error() {
		t.Fatal(message)
	}
	_, err := new(V1Service).waitForImageResult(context.Background(), nil, "id", "", map[string]any{"status": "failed", "error": message, "error_status": detail.Status})
	var reported *errtext.Failure
	if !errors.As(err, &reported) || reported.Status != detail.Status || reported.Error() != message {
		t.Fatalf("replay error=%v", err)
	}
	job := newAsyncImageJob("fixture")
	job.complete(nil, err)
	result, pending := asyncImageJobResponse(job, "id", "/tasks")
	if pending || result["error"] != message || result["error_status"] != detail.Status {
		t.Fatal(result)
	}
}
