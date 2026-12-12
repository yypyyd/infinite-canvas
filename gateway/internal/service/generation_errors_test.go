package service

import (
	"context"
	"errors"
	"testing"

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
