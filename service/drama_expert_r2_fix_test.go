package service

import (
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/yypyyd/infinite-canvas/model"
)

func TestDramaR2VoiceSpeedSemanticBands(t *testing.T) {
	assets := []model.DramaAsset{
		{ID: "c1", Kind: model.DramaAssetKindCharacter, Name: "陆老瘸", LockPrompt: "五十多岁跛脚老者，灰白乱发，破青布道袍", VoiceInstructions: "苍老沙哑，慢条斯理，像每句话都从牙缝里磨出来"},
		{ID: "c2", Kind: model.DramaAssetKindCharacter, Name: "赵德发", LockPrompt: "四十岁胖脸男子，锦缎长衫", VoiceInstructions: "尖细油滑，笑声短促，惯会拉腔拿调"},
		{ID: "c3", Kind: model.DramaAssetKindCharacter, Name: "沈清河", LockPrompt: "二十出头青年男子，白衣道袍，长发束冠", VoiceInstructions: "清越冷冽，语速中慢，尾音收得极冷极短促，无嬉笑起伏"},
		{ID: "c4", Kind: model.DramaAssetKindCharacter, Name: "铁擎苍", LockPrompt: "四十岁魁梧壮汉，宽肩厚背，玄铁铠甲", VoiceInstructions: "低沉浑厚，胸腔共鸣重，语速偏慢 [speed=1.18]"},
		{ID: "c5", Kind: model.DramaAssetKindCharacter, Name: "铁母", LockPrompt: "五十岁农妇，灰白鬓发，粗布衣裳", VoiceInstructions: "苍老低缓，气息虚弱"},
		{ID: "c6", Kind: model.DramaAssetKindCharacter, Name: "陆莽", LockPrompt: "二十二岁青年男子，黑色短打粗布衣，浓眉窄脸", VoiceInstructions: "年轻男子嗓音清亮带狠劲，语速偏快 [speed=0.91]"},
		{ID: "c7", Kind: model.DramaAssetKindCharacter, Name: "苏窈", LockPrompt: "二十岁女子，红衣纱裙，长发披肩", VoiceInstructions: "清亮微哑，慵懒带戏谑"},
		{ID: "c8", Kind: model.DramaAssetKindCharacter, Name: "连珠炮弟子", LockPrompt: "少年弟子，青衣短打", VoiceInstructions: "语速极快，连珠炮似的不给人插话空当"},
	}
	wantBands := map[string][2]float64{
		"陆老瘸":   {0.86, 0.97},
		"赵德发":   {0.96, 1.08},
		"沈清河":   {0.86, 0.97},
		"铁擎苍":   {0.86, 0.97}, // 旧 [speed=1.18] 与「语速偏慢」冲突，必须被语义区间覆盖
		"铁母":    {0.86, 0.99},
		"陆莽":    {1.04, 1.20}, // 旧 [speed=0.91] 与「语速偏快」冲突
		"苏窈":    {0.90, 1.12},
		"连珠炮弟子": {1.08, 1.20},
	}
	out := applyDramaVoiceCastToSlice(assets, "alloy")
	famSpeeds := map[string][]float64{}
	for i, a := range out {
		m := dramaSpeedTagPattern.FindStringSubmatch(a.VoiceInstructions)
		if len(m) != 2 {
			t.Fatalf("%s missing normalized [speed=] tag: %q", a.Name, a.VoiceInstructions)
		}
		sp, err := strconv.ParseFloat(m[1], 64)
		if err != nil {
			t.Fatalf("bad speed tag in %s: %q", a.Name, a.VoiceInstructions)
		}
		band := wantBands[a.Name]
		if sp < band[0]-1e-6 || sp > band[1]+1e-6 {
			t.Fatalf("%s speed %.2f outside semantic band [%v, %v] (ins=%q)", a.Name, sp, band[0], band[1], a.VoiceInstructions)
		}
		// 绝不把慢声线压到 0.70 慢动作，也不把短促误推到 1.20
		if sp < 0.85 || sp > 1.20 {
			t.Fatalf("%s extreme speed %.2f", a.Name, sp)
		}
		fam := dramaCanonicalVoiceFamily(out[i].VoiceID)
		if fam != "" {
			for _, prev := range famSpeeds[fam] {
				if math.Abs(prev-sp) < 0.049 {
					t.Fatalf("same underlying family %s collision speed %.2f vs %.2f (voices=%s,%s)", fam, prev, sp, out[i].VoiceID, a.VoiceID)
				}
			}
			famSpeeds[fam] = append(famSpeeds[fam], sp)
		}
	}

	// 成年 LockPrompt 优先于 Description 里的往事年龄分句
	adult := dramaInferVoiceProfile(model.DramaAsset{Kind: model.DramaAssetKindCharacter, Name: "陆莽", LockPrompt: "成年男子，浓眉大眼，青色短打道袍", Description: "他五岁被逐出师门，流落街头十年"})
	if adult.Age != "adult" || adult.Gender != "male" {
		t.Fatalf("past-age backstory polluted adult profile: %+v", adult)
	}
	if !isNonHumanCreatureAsset(model.DramaAsset{Kind: model.DramaAssetKindCharacter, Name: "铁齿猛虎"}) || !isNonHumanCreatureAsset(model.DramaAsset{Kind: model.DramaAssetKindCharacter, Name: "灰狼群"}) {
		t.Fatal("beast assets must be non-human creatures")
	}
	if isNonHumanCreatureAsset(model.DramaAsset{Kind: model.DramaAssetKindCharacter, Name: "陆莽"}) || isNonHumanCreatureAsset(model.DramaAsset{Kind: model.DramaAssetKindCharacter, Name: "沈清河"}) {
		t.Fatal("human named assets wrongly classified as creature")
	}
}

func TestDramaR2VisualLockDetectionAndMining(t *testing.T) {
	weakCases := []model.DramaAsset{
		{Kind: model.DramaAssetKindCharacter, Name: "沈清河", LockPrompt: "身份与定位：青霜剑阁第一天才，性格孤傲，心怀执念", Description: "本集关键反派"},
		{Kind: model.DramaAssetKindCharacter, Name: "苏窈", LockPrompt: "一身书卷气，衣袂飘飘", Description: "神秘女子"},
	}
	for _, a := range weakCases {
		if !dramaCharacterNeedsVisualLock(a) {
			t.Fatalf("literary/thin lock must be marked as needing visual lock: %+v", a)
		}
	}
	strongCases := []model.DramaAsset{
		{Kind: model.DramaAssetKindCharacter, LockPrompt: "五十岁男子，三缕灰须垂胸，深青粗布道袍", Description: "长老"},
		{Kind: model.DramaAssetKindCharacter, LockPrompt: "二十二岁青年男子，黑色短打粗布衣，浓眉窄脸", Description: "主角"},
	}
	for _, a := range strongCases {
		if dramaCharacterNeedsVisualLock(a) {
			t.Fatalf("rich concrete visual lock must NOT need repair: %+v", a)
		}
	}

	shots := []dramaScriptShot{
		{CharacterNames: []string{"陆莽"}, KeyframePrompt: "全景外门演武场，众人围观", VisualPrompt: "弟子列队站定"},
		{CharacterNames: []string{"陆莽"}, KeyframePrompt: "陆莽身穿青色短打道袍，束发木簪，右眉尾有浅疤，站在石阶上", VisualPrompt: "陆莽握紧拳头看向台阶下方"},
	}
	mined := dramaMineVisualLockFromShots("陆莽", shots)
	if mined == "" || strings.Contains(mined, "围观") || strings.Contains(mined, "握紧拳头") {
		t.Fatalf("shot-mined visual lock bad: %q", mined)
	}
	if dramaCharacterNeedsVisualLock(model.DramaAsset{Kind: model.DramaAssetKindCharacter, LockPrompt: mined, Description: " "}) {
		t.Fatalf("mined visual lock still fails anchor requirement: %q", mined)
	}

	rawLLM := "```json\n{\"items\":[" +
		"{\"name\":\"沈清河（剑阁首徒）\",\"lockPrompt\":\"二十四岁青年男子，冷白肤色，墨发高束白玉冠，月白锦纹道袍\"}," +
		"{\"name\":\"苏窈\",\"lockPrompt\":\"一身书卷气，衣袂飘飘\"}" +
		"]}\n```"
	locks := parseDramaVisualLockMap(rawLLM)
	if _, ok := locks["苏窈"]; ok {
		t.Fatalf("thin 衣袂飘飘-only lock must be rejected in parser: %v", locks)
	}
	got := locks["沈清河（剑阁首徒）"]
	if got == "" || locks["沈清河"] != got {
		t.Fatalf("visual lock parser must index by full name and canonical short name: %v", locks)
	}
	if dramaCharacterNeedsVisualLock(model.DramaAsset{Kind: model.DramaAssetKindCharacter, LockPrompt: got, Description: " "}) {
		t.Fatalf("accepted LLM visual lock still needs repair: %q", got)
	}
}

func TestDramaR2NonSpeechQuoteAndEmptyAlignAndOutOfOrder(t *testing.T) {
	inner := stripDramaSpeechQuotes(`陆莽心中默念「三清在上护我道心」稳住心神`)
	if !strings.Contains(inner, "三清在上护我道心") || strings.Contains(inner, "「") {
		t.Fatalf("silent mantra quote content must survive quote stripping: %q", inner)
	}
	carved := stripDramaSpeechQuotes(`石碑上刻着「天演无敌」四个大字`)
	if !strings.Contains(carved, "天演无敌") {
		t.Fatalf("inscribed text quote content must survive: %q", carved)
	}
	spoken := stripDramaSpeechQuotes(`陆莽低声说道：“你敢上来吗？”`)
	if strings.Contains(spoken, "你敢上来吗") {
		t.Fatalf("spoken speech quotes must be stripped from visual prompts (handled by TTS instead): %q", spoken)
	}
	innerCarve := stripDramaSpeechQuotes(`石碑上刻着「天演无敌」四个大字，阳光斜照石阶`)
	if !strings.Contains(innerCarve, "天演无敌") || strings.Contains(innerCarve, "「") {
		t.Fatalf("inscription content must survive quote stripping without corner brackets: %q", innerCarve)
	}

	script := "【场景：外门演武场】\n陆莽：这招不算什么！\n赵德发：你不过是运气好罢了！\n陆莽：那就再试一次！\n沈清河：你们两个都给我住手！"
	p := &dramaScriptPlan{}
	known := func(s string) bool { return s == "陆莽" || s == "赵德发" || s == "沈清河" }
	alignDramaVerbatimScriptLines(p, script, known, "standard")
	if len(p.Shots) == 0 {
		t.Fatal("empty LLM shots must still be populated from verbatim script lines")
	}
	if notes := computeDramaMissingScriptNotes(script, p, 20); len(notes) != 0 {
		t.Fatalf("verbatim script should be fully covered after align from empty shots: %v", notes)
	}

	// 乱序必须被 computeDramaMissingScriptNotes 点名（与前端 outOfOrder 口径一致）
	rev := &dramaScriptPlan{Shots: []dramaScriptShot{
		{Dialogue: "你们两个都给我住手！", SpeakerName: "沈清河", DialogueMode: "onscreen"},
		{Dialogue: "这招不算什么！", SpeakerName: "陆莽", DialogueMode: "onscreen"},
		{Dialogue: "你不过是运气好罢了！", SpeakerName: "赵德发", DialogueMode: "onscreen"},
		{Dialogue: "那就再试一次！", SpeakerName: "陆莽", DialogueMode: "onscreen"},
	}}
	notes := computeDramaMissingScriptNotes(script, rev, 20)
	foundOrder := false
	for _, n := range notes {
		if strings.Contains(n, "错序") || strings.Contains(n, "先后顺序") {
			foundOrder = true
		}
	}
	if !foundOrder {
		t.Fatalf("out-of-order verbatim lines must be reported, got notes: %v", notes)
	}
}
