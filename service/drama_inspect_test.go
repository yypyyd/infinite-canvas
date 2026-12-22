package service

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/yypyyd/infinite-canvas/model"
)

func TestDramaSpeechRuntime(t *testing.T) {
	dir := os.Getenv("DRAMA_ASR_MODEL_DIR")
	if dir == "" {
		t.Skip("需提供含测试录音的中文模型目录")
	}
	t.Chdir("..")
	track := filepath.Join(t.TempDir(), "speech.wav")
	raw, err := exec.Command("ffmpeg", "-v", "error", "-i", filepath.Join(dir, "test_wavs", "1.wav"), "-af", "adelay=2300:all=1", track).CombinedOutput()
	if err != nil {
		t.Fatalf("制作声音样本失败: %v %s", err, raw)
	}
	shot := model.DramaShot{DialogueMode: "voiceover", DialogueStartSec: 2.3, Dialogue: "重点呢想谈三个问题。首先呢就是这一轮全球金融动荡的表现。"}
	res := inspectDramaSpeech(t.Context(), model.DramaProject{}, &shot, track, true, 7.5)
	if res.Status != "" || len(shot.Subtitles) != 2 || shot.Subtitles[0].StartSec < 1.95 || shot.Subtitles[0].StartSec > 2.55 || shot.Subtitles[0].EndSec > shot.Subtitles[1].StartSec {
		t.Fatalf("真实语音对时失败: %+v %+v", res, shot.Subtitles)
	}
	shot.DialogueStartSec = 0
	res = inspectDramaSpeech(t.Context(), model.DramaProject{}, &shot, track, true, 7.5)
	if res.Verdict != "review_audio" || res.RevisedPrompt == "" {
		t.Fatalf("漏检延迟旁白: %+v", res)
	}
}

func TestDramaInspectionIDAndFailure(t *testing.T) {
	for _, invalid := range []string{
		`{"status":"passed","verdict":"regenerate","summary":"重拍"}`,
		`{"status":"passed","verdict":"trim","summary":"裁切","trimStartSec":7,"trimEndSec":2}`,
		`{"status":"passed","verdict":"keep","summary":"可用","issues":["人物重复"]}`,
	} {
		if _, ok := parseAgentMediaInspection(invalid, true, 8); ok {
			t.Fatal("矛盾的审核结果必须复核")
		}
	}
	id := dramaInspectionID("drs-sample")
	if agentGenerationRunID(id) != "" || len(id) > 191 || id == dramaInspectionID("drs-sample") {
		t.Fatal("漫剧检查必须使用独立的任务编号")
	}
	if agentGenerationRunID("agent-inspect:agent-run-real:call") != "agent-run-real" {
		t.Fatal("真实助手仍需校验运行预算")
	}
	original := AgentAIRequester
	t.Cleanup(func() { AgentAIRequester = original })
	AgentAIRequester = func(_ context.Context, _ model.AuthUser, path, _, requestID string, body []byte) []byte {
		var req struct {
			Model string `json:"model"`
		}
		if path != "/chat/completions" || requestID != id || json.Unmarshal(body, &req) != nil || req.Model != "vision" {
			t.Error("检查请求路由错误")
		}
		return []byte(`{"code":1,"msg":"质检任务创建失败"}`)
	}
	got := requestVisualInspection(t.Context(), model.AuthUser{}, "vision", id, "检查动作", "抽帧", true, 8, nil)
	if got.Status != "unavailable" || !strings.Contains(got.Summary, "任务创建失败") {
		t.Fatalf("业务失败不可被当成通过或格式错误: %+v", got)
	}
}

func TestDramaDeliveryRequiresCurrentTakes(t *testing.T) {
	project := model.DramaProject{VoiceMode: "native"}
	shots := []model.DramaShot{
		{ID: "a", VideoStorageKey: "v1", SceneAssetID: "yard", Status: "ready"},
		{ID: "b", VideoStorageKey: "v2", SceneAssetID: "yard", Status: "ready"},
	}
	ep := model.DramaEpisode{Status: model.DramaEpisodeStatusCompleted}
	for _, status := range []string{"unavailable", "needs_revision", ""} {
		for i := range shots {
			shots[i].InspectStatus = status
			shots[i].InspectBasis = dramaInspectionBasis(project, shots[i], dramaNeighbor(shots, i))
		}
		summarizeDramaShots(project, &ep, shots)
		if ep.Status != model.DramaEpisodeStatusReview || ep.PassedShotCount != 0 || ep.ReadyShotCount != 2 {
			t.Fatalf("未检或失败的分集误报通过: %+v", ep)
		}
	}
	for i := range shots {
		shots[i].InspectStatus = "passed"
	}
	summarizeDramaShots(project, &ep, shots)
	if ep.Status != model.DramaEpisodeStatusCompleted || ep.PassedShotCount != 2 {
		t.Fatalf("有效分镜不能交付: %+v", ep)
	}
	shots[0].VideoStorageKey = "replacement"
	summarizeDramaShots(project, &ep, shots)
	if ep.Status != model.DramaEpisodeStatusReview || ep.PassedShotCount != 0 {
		t.Fatal("换版必须重检当前镜头和同场的下一镜")
	}
	shots[0].VideoStorageKey = ""
	shots[0].Locked = true
	summarizeDramaShots(project, &ep, shots)
	if ep.ReadyShotCount != 1 || ep.Status == model.DramaEpisodeStatusCompleted {
		t.Fatal("缺镜不能交付")
	}
}

func TestDramaVoiceoverAndReferenceBudget(t *testing.T) {
	assets := map[string]model.DramaAsset{}
	for _, id := range []string{"lead", "other", "crowd", "yard", "prop"} {
		assets[id] = model.DramaAsset{ID: id, Name: id, ImageStorageKey: id, LockPrompt: "旧铜手柄"}
	}
	s := model.DramaShot{DialogueMode: "voiceover", SpeakerAssetID: "lead", CharacterAssetIDs: []string{"lead", "other", "crowd"}, SceneAssetID: "yard", PropAssetIDs: []string{"prop"}, KeyframeStorageKey: "frame", Dialogue: "来不及了", DialogueStartSec: 0.3, EndState: "放下书包"}
	refs := collectDramaShotImageRefs(s, assets, true, 4)
	if len(refs) != 4 || refs[3].StorageKey != "yard" {
		t.Fatal("旁观人物挤掉了场景参考")
	}
	prompt := compileDramaVideoPrompt(model.DramaProject{}, s, "muse-video", assets, refs, nil, 8, true)
	for _, want := range []string{"本人在画面中", "旧铜手柄", "0.3 秒", "放下书包", s.Dialogue} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("丢失约束 %q: %s", want, prompt)
		}
	}
	s.AudioMode = "tts"
	s.CharacterAssetIDs = []string{"other"}
	prompt = compileDramaVideoPrompt(model.DramaProject{}, s, "muse-video", assets, nil, nil, 8, true)
	if strings.Contains(prompt, s.Dialogue) || !strings.Contains(prompt, "保持画外") || !strings.Contains(prompt, "环境声") {
		t.Fatalf("独立配音的原片不应重复生成旁白: %s", prompt)
	}
}

func TestDramaDialogueSurvivesPromptLimit(t *testing.T) {
	shot := model.DramaShot{Dialogue: "重要的话要完整说完。", DialogueMode: "voiceover", VisualPrompt: strings.Repeat("人物抬手", 210)}
	got := compileDramaVideoPrompt(model.DramaProject{}, shot, "seedance", nil, nil, nil, 8, true)
	if !strings.Contains(got, shot.Dialogue) {
		t.Fatal("动作过长时不能截掉台词")
	}
}

func TestDramaSubtitlePreservation(t *testing.T) {
	if got := dramaDialogueLines("首先呢就是这一轮全球金融动荡的表现。胜负作废，丹药没收！"); !slices.Equal(got, []string{"首先呢就是这一轮全球金融动荡的表现", "胜负作废", "丹药没收"}) {
		t.Fatalf("错误断句: %v", got)
	}
	s := model.DramaShot{Dialogue: "别走", AudioStorageKey: "voice", InspectStatus: "passed"}
	cues := []model.DramaSubtitleLine{{Text: "别走", StartSec: 0.4, EndSec: 1.2}}
	applyDramaShotPatch(&s, SaveDramaShotInput{Subtitles: &cues})
	if !s.ManualSubtitles || s.InspectStatus != "" {
		t.Fatal("编辑后应保留手动字幕并使旧质检失效")
	}
	text := "别走，等一等"
	applyDramaShotPatch(&s, SaveDramaShotInput{Dialogue: &text})
	if s.AudioStorageKey != "" || !slices.Equal(s.Subtitles, cues) {
		t.Fatal("台词改变后应移除旧配音并保留手动字幕")
	}
	clearDramaInspection(&s, true)
	if !slices.Equal(s.Subtitles, cues) {
		t.Fatal("复检覆盖手动字幕")
	}
}

func TestDramaFlashCutAndPreflight(t *testing.T) {
	const pixels = 48 * 48
	gray := make([]byte, 18*pixels)
	for i := 4 * pixels; i < len(gray); i++ {
		gray[i] = 50
	}
	if dramaFlashEnd(gray) != 4.0/60 {
		t.Fatal("漏检开场孤帧")
	}
	for i := 8 * pixels; i < len(gray); i++ {
		gray[i] = 100
	}
	if dramaFlashEnd(gray) != 0 {
		t.Fatal("连续动作不能自动删除")
	}
	plan, err := decodeDramaScriptPlan(`{"shots":[{"keyframePrompt":"站在门口","visualPrompt":"抬手","endState":"手握门把","durationSec":6,"dialogue":"我要出发了","dialogueMode":"onscreen","speakerName":"甲","characterNames":["甲"],"dialogueStartSec":0.3}]}`)
	if err != nil || validateDramaPlan(plan) != nil {
		t.Fatal("正确的分镜应通过检查")
	}
	plan.Shots[0].DialogueStartSec = 5.9
	if validateDramaPlan(plan) == nil {
		t.Fatal("台词没有足够时间")
	}
	plan.Shots[0].DialogueStartSec = 0.1
	plan.Shots[0].CharacterNames = nil
	if validateDramaPlan(plan) == nil {
		t.Fatal("出镜对白者不在场")
	}
	// 无台词镜头不应因 dialogueStartSec 失败；括号别名与大小写应被规范化识别。
	silent, err := decodeDramaScriptPlan(`{"shots":[{"keyframePrompt":"空院","visualPrompt":"风吹落叶","endState":"落叶满地","durationSec":5,"dialogue":"","dialogueStartSec":-1},{"keyframePrompt":"台前","visualPrompt":"举剑","endState":"剑指前方","durationSec":8,"dialogue":"十招之内必败","dialogueMode":"Onscreen","speakerName":"孟苍","characterNames":["孟苍（白须长老）"],"dialogueStartSec":0.4}]}`)
	if err != nil || validateDramaPlan(silent) != nil {
		t.Fatalf("无台词镜或括号别名应通过预检: %v %v", err, validateDramaPlan(silent))
	}
	if got := dramaSnapDurationForShot(model.ModelDefinition{Durations: []int{5, 10}}, 7, "我这杂役得靠跟野猪学的这招，拼了命也要赢下秋试救叔父。", 0.5); got != 10 {
		t.Fatalf("台词时长应向上匹配档位，实际 %d", got)
	}
	if dramaVisionModelScore("byok:utp_test:gpt-6.3-astra") != 2 {
		t.Fatal("gpt-6 视觉模型应归为高优先级")
	}
	patched, err := applyDramaPlanReview(silent, "复核结果如下：\n```json\n{\"approved\":false,\"shotPatches\":[{\"shotNo\":\"2\",\"durationSec\":\"10\",\"characterNames\":\"孟苍（白须长老）\",\"endState\":\"剑尖指向擂台\"}],\"newAssets\":[{\"kind\":\"character\",\"name\":\"周齐\",\"voiceId\":\"echo\",\"voiceInstructions\":\"轻薄男声\"}]}\n```\n注：{仅修改第2镜}")
	if err != nil || patched.Shots[1].DurationSec != 10 || patched.Shots[1].EndState != "剑尖指向擂台" || patched.Shots[0].EndState != "落叶满地" || len(patched.NewAssets) != 1 {
		t.Fatalf("场记局部补丁应用失败: %v %+v", err, patched)
	}
	if _, err := applyDramaPlanReview(silent, `{"approved":false,"correctedPlan":null}`); err == nil {
		t.Fatal("无效复核结论不应通过")
	}
}
