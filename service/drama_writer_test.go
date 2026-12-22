package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/yypyyd/infinite-canvas/model"
)

func TestDramaWriterResponses(t *testing.T) {
	const chunk = `data: {"choices":[{"delta":{"content":"开场"}}]}`
	for _, tc := range []struct {
		raw, want string
		retry     bool
	}{
		{`{"choices":[{"message":{"content":"开场"}}]}`, "开场", false},
		{": ping\n" + chunk + "\n\ndata: [DONE]\n", "开场", false},
		{chunk + "\n" + `data: {"choices":[{"delta":{"content":"转场"},"finish_reason":"stop"}]}`, "开场转场", false},
		{chunk, "", true},
		{chunk + "\ndata: {\n", "", true},
		{`{"choices":[{"message":{"content":"片段"},"finish_reason":"length"}]}`, "", true},
		{`{"code":1,"msg":"连接中断，请稍后重试"}`, "", true},
		{`{"code":1,"msg":"error code: 524"}`, "", true},
		{`{"code":1,"msg":"个人算力余额不足"}`, "", false},
		{`{"code":1,"msg":"没有生成权限"}`, "", false},
		{`{"choices":[{"message":{"content":"拒绝"},"finish_reason":"content_filter"}]}`, "", false},
	} {
		text, why := DramaWriterReply(t.Context(), []byte(tc.raw))
		if text != tc.want || (why == "") != (tc.want != "") || writerRetryable(why) != tc.retry {
			t.Errorf("输入 %q 得到 %q %q", tc.raw, text, why)
		}
	}
}

func TestDramaWriterCancellationAndFallback(t *testing.T) {
	before := AgentAIRequester
	t.Cleanup(func() { AgentAIRequester = before })
	calls := 0
	AgentAIRequester = func(_ context.Context, _ model.AuthUser, _, _, _ string, body []byte) []byte {
		calls++
		var req struct {
			Stream bool
			Model  string
		}
		if json.Unmarshal(body, &req) != nil || req.Model != "chosen" {
			t.Error("重试改变了模型")
		}
		if calls == 1 && req.Stream {
			return []byte(`{"code":1,"msg":"streaming is not supported"}`)
		}
		if req.Stream {
			t.Error("声明不支持流式的上游需要改用普通响应")
		}
		return []byte(`{"choices":[{"message":{"content":"完成"}}]}`)
	}
	out, err := callDramaWriter(t.Context(), model.AuthUser{}, "chosen", "规则", "原文", "drama-epw:mock")
	if err != nil || out != "完成" || calls != 2 {
		t.Fatalf("普通响应回退出错：%d %q %v", calls, out, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = callDramaWriter(ctx, model.AuthUser{}, "chosen", "规则", "原文", "drama-bp:mock")
	if err == nil || calls != 2 {
		t.Fatal("已取消任务仍然发起请求")
	}
}

func TestDramaWriterScopeAndResume(t *testing.T) {
	chapters := []model.DramaSourceChapter{{ChapterNo: 7, Content: "前文"}, {ChapterNo: 8, Content: "尾声"}}
	bp := volumeAdaptBlueprint{Episodes: []volumeEpisodePlan{{ChapterNos: []int{7, 8}, BeatOutline: "主角抵达"}}}
	if err := checkDramaPlanScope(bp, chapters, 2); err != nil {
		t.Fatal(err)
	}
	for _, nums := range [][]int{{7}, {8, 7}, {7, 8, 9}, nil} {
		bp.Episodes[0].ChapterNos = nums
		if checkDramaPlanScope(bp, chapters, 2) == nil {
			t.Fatalf("未拦截无效章号 %v", nums)
		}
	}
	v := model.DramaVolume{Status: "adapting", UpdatedAt: time.Now().Add(-time.Hour).UTC().Format(time.RFC3339), AdaptCheckpoint: `{"ReplaceUnstarted":true,"Scripts":["未发布稿"]}`}
	describeDramaAdapt(&v)
	encoded, _ := json.Marshal(v)
	if !v.CanResume || v.Status != "failed" || strings.Contains(string(encoded), "未发布稿") {
		t.Fatal("中断状态错误或返回了未发布稿")
	}
	basis := dramaAdaptBasis("u", "text", model.DramaProject{}, v, chapters, 1, true)
	chapters[1].Content = "新结局"
	if basis == dramaAdaptBasis("u", "text", model.DramaProject{}, v, chapters, 1, true) {
		t.Fatal("替换原文后沿用了旧进度")
	}
	for _, id := range []string{"drama-beat:v:b0", "drama-bp:v:b0", "drama-epw:v:0", "drama-parse:e:p1", "drama-review:e:r1", "drama-pub:e:p1", "drama-wb:w1", "drama-asset-vis:a1"} {
		if !IsDramaWriterRequest(id) {
			t.Fatalf("漫剧文本请求 %s 未纳入流式校验", id)
		}
	}
	if IsDramaWriterRequest("drama-inspect:s:i1") {
		t.Fatal("视觉质检不应走编剧流式拦截")
	}
	if text, why := DramaWriterReply(t.Context(), []byte(`data: {"choices":[{"delta":{"content":"完"},"finish_reason":"STOP"}]}`)); text != "完" || why != "" {
		t.Fatalf("未兼容大写 finish_reason: %q %q", text, why)
	}
}
