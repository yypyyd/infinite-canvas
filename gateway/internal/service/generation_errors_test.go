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
			name:     "muse widget tag stripped without damaging Chinese message",
			err:      &muse.TaskError{Cause: muse.ErrTaskFailed, Kind: "video", Stage: "no_artifact", Reason: "这条简报里引用了11张图片，但没有附带图片。你选哪种？[[hatch_widget:widget-cb666430f3c1e]]"},
			contains: "未生成视频：这条简报里引用了11张图片，但没有附带图片。你选哪种？",
			forbids:  "hatch_widget",
		},
		{
			name:     "muse content policy with reason",
			err:      &muse.TaskError{Cause: muse.ErrContentPolicy, Kind: "video", Stage: "no_artifact", Reason: "无法生成该视频，触发内容安全限制"},
			contains: "内容安全审核未通过：无法生成该视频，触发内容安全限制",
		},
		{
			name:     "muse safety check reply strips ffmpeg leak and conversational followup",
			err:      &muse.TaskError{Cause: muse.ErrContentPolicy, Kind: "video", Stage: "no_artifact", Reason: "这次没能生成出视频——内置视频生成工具的安全检查拦截了请求，所以没有可播放的 MP4 文件，我也没有用 ffmpeg 裁剪或拼接替代。如果你愿意，我可以保留 4:3、15 秒、红白撞色棚拍、踩点推拉和 House 音乐，只把服装与身体表现改成更偏时尚秀场的版本再重新生成；或者你直接给我一份修改后的 brief，我按新版再试。"},
			contains: "内容安全审核未通过：这次没能生成出视频——内置视频生成工具的安全检查拦截了请求，所以没有可播放的 MP4 文件（请修改提示词或参考素材后重试）",
			forbids:  "ffmpeg",
		},
		{
			name:     "muse english refusal strips ffmpeg clause and followup offer",
			err:      &muse.TaskError{Cause: muse.ErrContentPolicy, Kind: "video", Stage: "no_artifact", Reason: "I cannot generate this video because the safety check blocked the request, and I did not use ffmpeg to stitch a substitute. If you'd like, I can revise the prompt and try again."},
			contains: "内容安全审核未通过：I cannot generate this video because the safety check blocked the request（请修改提示词或参考素材后重试）",
			forbids:  "If you'd like",
		},
		{
			name:     "muse content policy with only followup offer falls back to ErrContentRejected",
			err:      &muse.TaskError{Cause: muse.ErrContentPolicy, Kind: "video", Stage: "no_artifact", Reason: "如果你愿意，我可以调整提示词再试。"},
			contains: "内容安全审核未通过，请修改提示词或参考素材后重试",
			forbids:  "如果你愿意",
		},
		{
			name:     "muse policy reply that already advises modifying does not duplicate hint",
			err:      &muse.TaskError{Cause: muse.ErrContentPolicy, Kind: "video", Stage: "no_artifact", Reason: "安全检查拦截了请求，请修改提示词后重试"},
			contains: "内容安全审核未通过：安全检查拦截了请求，请修改提示词后重试",
			forbids:  "（请修改提示词或参考素材后重试）",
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

	musePolicyErr := &muse.TaskError{
		Cause:  muse.ErrContentPolicy,
		Kind:   "video",
		Stage:  "no_artifact",
		Reason: "这次没能生成出视频——内置视频生成工具的安全检查拦截了请求，所以没有可播放的 MP4 文件，我也没有用 ffmpeg 裁剪或拼接替代。如果你愿意，我可以保留 4:3、15 秒再重新生成；或者你直接给我一份修改后的 brief，我按新版再试。",
	}
	if got := PublicGenerationMessage(musePolicyErr); strings.Contains(got, "如果你愿意") || strings.Contains(got, "brief") || strings.Contains(got, "ffmpeg") {
		t.Fatalf("muse policy reply leaked internal/chat text: %q", got)
	}
	var failure *errtext.Failure
	if !errors.As(publicGenerationError(musePolicyErr), &failure) || failure.Status != 400 {
		t.Fatalf("muse policy public error = %v, want HTTP 400 *errtext.Failure", publicGenerationError(musePolicyErr))
	}
	if state, class := dispatchFailureClass(musePolicyErr); state != "failed" || class != "content" {
		t.Fatalf("dispatchFailureClass(musePolicyErr) = (%q,%q), want (failed,content)", state, class)
	}
	if !noRouteFailover(musePolicyErr) || routeFailoverSafe(musePolicyErr) {
		t.Fatalf("muse policy must not failover: noRoute=%t safe=%t", noRouteFailover(musePolicyErr), routeFailoverSafe(musePolicyErr))
	}
	pAuth, pQuota, pTemp, pDead := museErrClass(musePolicyErr)
	if pAuth || pQuota || pTemp || pDead {
		t.Fatalf("museErrClass(musePolicyErr) = (%t,%t,%t,%t), want all false", pAuth, pQuota, pTemp, pDead)
	}
}

func TestMuseStageErrorsFailoverAndDisplay(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantSubstr string
		wantTemp   bool
		wantSig    string
	}{
		{
			name:       "session unassigned",
			err:        &muse.StageError{Cause: muse.ErrTemporaryUpstream, Stage: "session_unassigned", Detail: "unassigned"},
			wantSubstr: "工作区暂未分配",
			wantTemp:   true,
			wantSig:    "muse.session_unassigned",
		},
		{
			name:       "tunnel 502",
			err:        &muse.StageError{Cause: muse.ErrTemporaryUpstream, Stage: "tunnel_dial", StatusCode: 502},
			wantSubstr: "工作区网关连接失败 HTTP 502",
			wantTemp:   true,
			wantSig:    "muse.tunnel_dial.502",
		},
		{
			name:       "egress 403",
			err:        &muse.StageError{Cause: muse.ErrTemporaryUpstream, Stage: "egress", StatusCode: 403},
			wantSubstr: "上游出口受限 HTTP 403",
			wantTemp:   true,
			wantSig:    "muse.egress.403",
		},
		{
			name:       "submission unknown",
			err:        &muse.StageError{Cause: muse.ErrTaskSubmissionUnknown, Stage: "submission_unknown", Detail: "stream_ended"},
			wantSubstr: "提交后连接中断，结果未知",
			wantTemp:   true,
			wantSig:    "muse.submission_unknown",
		},
		{
			name:       "vm disabled",
			err:        muse.ErrVMDisabled,
			wantSubstr: "工作区已被上游停用",
			wantTemp:   false,
		},
		{
			name:       "confidential VM",
			err:        muse.ErrConfidentialVM,
			wantSubstr: "加密模式暂不支持",
			wantTemp:   false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pub := publicGenerationError(tc.err)
			if tc.wantTemp && !errors.Is(pub, ErrProviderTemporary) {
				t.Fatalf("publicGenerationError(%v) lost ErrProviderTemporary: %v", tc.err, pub)
			}
			msg := PublicGenerationMessage(tc.err)
			if !strings.Contains(msg, tc.wantSubstr) {
				t.Fatalf("PublicGenerationMessage = %q, want %q", msg, tc.wantSubstr)
			}
			stored := storedGenerationError(tc.err)
			if got := safeStoredGenerationError(stored); got != msg {
				t.Fatalf("safeStoredGenerationError(%q) = %q, want %q", stored, got, msg)
			}
			if tc.wantSig != "" {
				if sig := tempFailureSignature(tc.err); sig != tc.wantSig {
					t.Fatalf("tempFailureSignature = %q, want %q", sig, tc.wantSig)
				}
			}
		})
	}

	for _, deadErr := range []error{muse.ErrNotActivated, muse.ErrVMDisabled, muse.ErrConfidentialVM} {
		isAuth, isQuota, isTemp, isDead := museErrClass(deadErr)
		if isAuth || isQuota || isTemp || !isDead {
			t.Fatalf("museErrClass(%v) = (%t,%t,%t,%t), want dead", deadErr, isAuth, isQuota, isTemp, isDead)
		}
		if !routeFailoverSafe(deadErr) {
			t.Fatalf("%v must allow failover to another account", deadErr)
		}
	}

	var state tempFailoverState
	if state.note(&muse.StageError{Cause: muse.ErrTemporaryUpstream, Stage: "session_unassigned"}) {
		t.Fatal("first failure must not stop failover")
	}
	if state.note(&muse.StageError{Cause: muse.ErrTemporaryUpstream, Stage: "tunnel_dial", StatusCode: 502}) {
		t.Fatal("mixed stage second failure must not stop failover")
	}
	if state.note(&muse.StageError{Cause: muse.ErrTemporaryUpstream, Stage: "egress", StatusCode: 403}) {
		t.Fatal("mixed stage third failure must not trip correlated stop")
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

func TestNormalizeProxyURLAndSocksShareLink(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		want    string
		wantErr bool
	}{
		{
			name: "socks share link with unpadded base64 credentials and fragment",
			raw:  "socks://ZGVtby11c2VyOmRlbW8tcGFzcw@198.51.100.10:1080#my-vps-SOCKS5",
			want: "socks5://demo-user:demo-pass@198.51.100.10:1080",
		},
		{
			name: "socks share link with padded base64 credentials",
			raw:  "socks://ZGVtby11c2VyOmRlbW8tcGFzcw==@198.51.100.10:1080#node",
			want: "socks5://demo-user:demo-pass@198.51.100.10:1080",
		},
		{
			name: "plain socks user:pass with fragment",
			raw:  "socks://alice:secret@198.51.100.10:1080#tag",
			want: "socks5://alice:secret@198.51.100.10:1080",
		},
		{
			name: "standard socks5 stays normalized",
			raw:  "SOCKS5://alice:secret@198.51.100.10:1080",
			want: "socks5://alice:secret@198.51.100.10:1080",
		},
		{
			name:    "socks share link still rejects query",
			raw:     "socks://ZGVtby11c2VyOmRlbW8tcGFzcw@198.51.100.10:1080?x=1#tag",
			wantErr: true,
		},
		{
			name:    "http proxy still rejects fragment",
			raw:     "http://198.51.100.10:8080#tag",
			wantErr: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := normalizeProxyURL(tc.raw, "provider_asset_proxies.chatgpt")
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q, got %q", tc.raw, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for %q: %v", tc.raw, err)
			}
			if got != tc.want {
				t.Fatalf("normalizeProxyURL(%q) = %q, want %q", tc.raw, got, tc.want)
			}
		})
	}
}
