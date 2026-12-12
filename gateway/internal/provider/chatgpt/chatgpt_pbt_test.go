package chatgpt

import (
	"math"
	"net/http"
	"strconv"
	"strings"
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

// a0146d1: preserve the scene verbatim between the sheet and layout instructions.
func TestPropertyFrameSheetPrompt(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		scene := rapid.String().Draw(t, "scene")
		ratio := rapid.SampledFrom([]string{"1:1", "16:9", "9:16"}).Draw(t, "ratio")
		got := imagePrompt(scene, ratio, "1K", "transparent", "gif")
		if !strings.HasPrefix(got, "请绘制一张静态的九宫格分镜图，用连续九帧表现以下场景和动作。\n"+scene+"\n\n分镜排成 3 列 3 行") || !strings.HasSuffix(got, ratio) {
			t.Fatal("scene, layout or ratio changed")
		}
		if imagePrompt(scene, "", "", "", "") != strings.TrimSpace(scene) {
			t.Fatal("sheet instructions leaked into a still image")
		}
	})
}

// 0fff905, 7792559: asynchronous progress anywhere in the history takes
// precedence over a text-only final answer, including in the diagnostic view.
func TestPropertyTextOnlyRequiresNoImageProgress(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		answer := map[string]any{"author": map[string]any{"role": "assistant"}, "status": "finished_successfully", "end_turn": true,
			"content": map[string]any{"content_type": "text", "parts": []any{"answer"}}}
		mapping := map[string]any{"final": map[string]any{"message": answer}}
		conv := map[string]any{"current_node": "final", "mapping": mapping}
		progress := false
		for i, flag := range rapid.SliceOfN(rapid.SampledFrom([]string{"", "image_gen_task_id", "image_gen_async", "trigger_async_ux"}), 0, 20).Draw(t, "history") {
			meta := map[string]any{}
			if flag != "" {
				progress = true
				meta[flag] = true
				if flag == "image_gen_task_id" {
					meta[flag] = "task"
				}
			}
			mapping[strconv.Itoa(i)] = map[string]any{"message": map[string]any{"metadata": meta}}
		}
		if (completedTextNode(conv) == "final") == progress || !strings.Contains(imageSnapshotState(conv), "final_text_only="+strconv.FormatBool(!progress)) {
			t.Fatal("final text and generation progress disagree")
		}
	})
}
