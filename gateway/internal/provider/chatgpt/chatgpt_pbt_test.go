package chatgpt

import (
	"math"
	"net/http"
	"strconv"
	"testing"
	"time"

	"pgregory.net/rapid"
)

func TestPropertyConversationRejectedIgnoresChainOfThought(t *testing.T) {
	refusal := "无法生成此图片，生成的图片可能违反我们的内容政策。"
	rapid.Check(t, func(rt *rapid.T) {
		mode := rapid.IntRange(0, 2).Draw(rt, "mode")
		var msg map[string]any
		switch mode {
		case 0: // channel = analysis
			msg = map[string]any{
				"author":    map[string]any{"role": "assistant"},
				"recipient": "all",
				"channel":   "analysis",
				"content":   map[string]any{"content_type": "text", "parts": []any{refusal}},
			}
		case 1: // content_type = thoughts
			msg = map[string]any{
				"author":    map[string]any{"role": "assistant"},
				"recipient": "all",
				"content":   map[string]any{"content_type": "thoughts", "thoughts": []any{map[string]any{"content": refusal}}},
			}
		case 2: // real user-facing assistant refusal must STILL be caught
			msg = map[string]any{
				"author":    map[string]any{"role": "assistant"},
				"recipient": "all",
				"content":   map[string]any{"content_type": "text", "parts": []any{refusal}},
			}
		}
		conv := map[string]any{
			"mapping": map[string]any{
				"n1": map[string]any{"message": msg},
			},
		}
		got := conversationRejected(conv)
		want := mode == 2
		if got != want {
			rt.Fatalf("conversationRejected mode=%d got=%v want=%v", mode, got, want)
		}
	})
}

func TestPropertyImageReadRetryAfterIsStrictlyCapped(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		now := time.Now()
		fallback := now.Add(5 * time.Second)
		var header string
		if rapid.Bool().Draw(rt, "asSeconds") {
			secs := rapid.Uint64Range(0, math.MaxUint64).Draw(rt, "secs")
			header = strconv.FormatUint(secs, 10)
		} else {
			daysAhead := rapid.IntRange(-10, 3650).Draw(rt, "daysAhead")
			header = now.Add(time.Duration(daysAhead) * 24 * time.Hour).UTC().Format(http.TimeFormat)
		}

		got := imageReadRetryAt(fallback, header)
		if got.Before(fallback) {
			rt.Fatalf("imageReadRetryAt returned time before fallback: got=%v fallback=%v", got, fallback)
		}
		// Allow small 2s wall-clock slack around maxImageReadRetryAfter.
		if got.After(time.Now().Add(maxImageReadRetryAfter + 2*time.Second)) {
			rt.Fatalf("imageReadRetryAt exceeded cap for header=%q: got=%v (delta=%v)", header, got, time.Until(got))
		}
	})
}
