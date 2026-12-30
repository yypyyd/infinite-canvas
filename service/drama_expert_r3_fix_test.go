package service

import (
	"math"
	"strings"
	"testing"

	"github.com/yypyyd/infinite-canvas/model"
)

func TestDramaR3PunctuationAwareVerbatimChunking(t *testing.T) {
	cases := []struct {
		text  string
		limit int
	}{
		{"青禾乃外门弟子，一身书卷气，衣袂飘飘，今日只望守好这座藏经阁。", 22},
		{"老朽姓赵，别看我年纪大了，笑起来笑声短促，说起话来却慢条斯理得很。", 22},
		{"裴玄天性冷傲刻薄，实则最重同门情义，嘴上从不饶人，心里却把每个人看得比命还重。", 22},
		{"都听好了！今日演武不许藏私，谁再磨磨蹭蹭，立马给我滚下山去领罚！", 22},
		{"我亲眼见过一头独牙老野猪在风雪里把狼王撞飞出去连松树都撞断了好几十棵根本不带怕的", 22}, // 无逗号长句兜底
	}
	for _, tc := range cases {
		chunks := dramaChunkScriptDialogueVerbatim(tc.text, tc.limit)
		if len(chunks) < 2 {
			t.Fatalf("expected >=2 chunks for long line: %q got %v", tc.text, chunks)
		}
		if strings.Join(chunks, "") != strings.TrimSpace(tc.text) {
			t.Fatalf("verbatim concatenation mismatch: got %q want %q", strings.Join(chunks, ""), tc.text)
		}
		for _, ch := range chunks {
			if n := dramaHanOnlyCount(ch); n <= 0 || n > tc.limit {
				t.Fatalf("chunk han count %d out of bounds for %q in %v", n, ch, chunks)
			}
		}
		// 含中文逗号时切口须落在标点后；完全无标点的长句允许在 <=limit 处硬切（且避开常用双字词）
		if strings.Contains(tc.text, "，") {
			for i := 0; i < len(chunks)-1; i++ {
				r := []rune(chunks[i])
				last := r[len(r)-1]
				if !strings.ContainsRune("，,。！？!?；;、", last) {
					t.Fatalf("cut not at breath punctuation (got end %q): chunks=%v for %q", string(last), chunks, tc.text)
				}
			}
		}
	}
	// 具体不应再把「说起话来 / 却慢条斯理」拆开
	c2 := dramaChunkScriptDialogueVerbatim("老朽姓赵，别看我年纪大了，笑起来笑声短促，说起话来却慢条斯理得很。", 22)
	for _, ch := range c2 {
		if strings.HasSuffix(strings.TrimRight(ch, "。，"), "说起话来") {
			t.Fatalf("bad semantic break on 说起话来: %v", c2)
		}
	}
}

func TestDramaR3OffscreenVoiceModeAndCharacterExclusion(t *testing.T) {
	assets := map[string]model.DramaAsset{}
	_ = assets
	if dramaSpeakerDepictedInPrompt("执事", "竖幅石台全貌，陆莽站在左侧，右侧沈清河持剑", "场外执事的唱名声传遍擂台，两名对手始终闭口对视，陆莽站稳") {
		t.Fatal("offscreen announcer voice clause must not count 执事 as depicted on screen")
	}
	if !dramaSpeakerDepictedInPrompt("陆莽", "", "场外执事的唱名声传遍擂台，两名对手始终闭口对视，陆莽双脚站稳") {
		t.Fatal("陆莽 on-screen mention must still be detected after stripping sound clause")
	}
	if dramaSpeakerDepictedInPrompt("孟苍", "陆莽居左，沈清河居右", "孟苍的场外判断声响起，两名对手都不开口，沈清河绕步送剑") {
		t.Fatal("孟苍的判断声 must not count as 孟苍 depicted")
	}

	script := "【场景：演武场·晴昼】\n[执事]：“外门秋试，杂役陆莽对沈清河！”\n[陆莽]：“这颗丹我得拿。”"
	isKnown := func(n string) bool { return n == "执事" || n == "陆莽" || n == "沈清河" }
	p := dramaScriptPlan{
		Shots: []dramaScriptShot{
			{
				Title: "唱名", SceneName: "演武场", CharacterNames: []string{"执事", "陆莽", "沈清河"},
				SpeakerName: "执事", DialogueMode: "onscreen", Dialogue: "外门秋试，杂役陆莽对沈清河！",
				DialogueStartSec: 0.4, DurationSec: 4, ShotSize: "远景",
				KeyframePrompt: "竖幅石台全貌，陆莽站在左侧持矛；右侧沈清河持剑",
				VisualPrompt:   "场外执事的唱名声传遍擂台，两名对手始终闭口对视，陆莽双脚站稳。",
			},
			{
				Title: "应战", SceneName: "演武场", CharacterNames: []string{"陆莽"}, SpeakerName: "陆莽",
				DialogueMode: "onscreen", Dialogue: "这颗丹我得拿。", DialogueStartSec: 0.4, DurationSec: 3, ShotSize: "近景",
				KeyframePrompt: "陆莽肩部以上居画面主体，右手握矛", VisualPrompt: "陆莽抬眼看着对手，沉声开口说话。",
			},
		},
	}
	alignDramaVerbatimScriptLines(&p, script, isKnown, "fast")
	if len(p.Shots) < 2 {
		t.Fatalf("expected >=2 shots, got %d", len(p.Shots))
	}
	s1 := p.Shots[0]
	if s1.DialogueMode != "voiceover" {
		t.Fatalf("announcer shot should become voiceover, got %s (%+v)", s1.DialogueMode, s1)
	}
	for _, cn := range s1.CharacterNames {
		if cn == "执事" {
			t.Fatalf("offscreen announcer must not stay in CharacterNames: %+v", s1.CharacterNames)
		}
	}
	if !dramaCharacterListContains(s1.CharacterNames, "陆莽") || !dramaCharacterListContains(s1.CharacterNames, "沈清河") {
		t.Fatalf("on-stage characters 陆莽/沈清河 should remain in CharacterNames: %v", s1.CharacterNames)
	}
	if s1.SpeakerName != "执事" {
		t.Fatalf("SpeakerName should remain 执事 for voice casting, got %q", s1.SpeakerName)
	}
}

func TestDramaR3ContinuationShotsVariedAndVerbatim(t *testing.T) {
	script := "【场景：藏经阁外·黄昏】\n[柳青禾]：“青禾乃外门弟子，一身书卷气，衣袂飘飘，今日只望守好这座藏经阁。”\n[赵德发]：“老朽姓赵，别看我年纪大了，笑起来笑声短促，说起话来却慢条斯理得很。”"
	isKnown := func(n string) bool { return n == "柳青禾" || n == "赵德发" }
	p := dramaScriptPlan{
		Shots: []dramaScriptShot{
			{
				Title: "自述", SceneName: "藏经阁外", CharacterNames: []string{"柳青禾", "赵德发"}, SpeakerName: "柳青禾",
				DialogueMode: "onscreen", Dialogue: "青禾乃外门弟子", DialogueStartSec: 0.4, DurationSec: 5, ShotSize: "中近景",
				KeyframePrompt: "柳青禾立于格窗前，赵德发在左侧廊柱旁", VisualPrompt: "柳青禾扶着窗沿望着庭院石碑，轻声开口自述，赵德发在旁静静听着。",
				LightingNote: "黄昏暖橙斜阳",
			},
		},
	}
	alignDramaVerbatimScriptLines(&p, script, isKnown, "fast")

	bySpeaker := map[string][]string{}
	vpSet := map[string]int{}
	for i, s := range p.Shots {
		bySpeaker[s.SpeakerName] = append(bySpeaker[s.SpeakerName], s.Dialogue)
		vpSet[s.VisualPrompt]++
		if strings.TrimSpace(s.Dialogue) != "" && dramaHanOnlyCount(s.Dialogue) > 26 {
			t.Fatalf("shot %d dialogue exceeds VO limit: %d chars", i, dramaHanOnlyCount(s.Dialogue))
		}
		if s.DurationSec < 2 || s.DurationSec > 8 {
			t.Fatalf("shot %d duration %d outside [2,8] for dialogue %q", i, s.DurationSec, s.Dialogue)
		}
	}
	if got := strings.Join(bySpeaker["柳青禾"], ""); !strings.Contains(got, "青禾乃外门弟子，一身书卷气，衣袂飘飘，今日只望守好这座藏经阁。") {
		t.Fatalf("柳青禾 verbatim line lost: %q", got)
	}
	if got := strings.Join(bySpeaker["赵德发"], ""); got != "老朽姓赵，别看我年纪大了，笑起来笑声短促，说起话来却慢条斯理得很。" {
		t.Fatalf("赵德发 verbatim line mismatch: %q", got)
	}
	// 拆句产生的多个补句画面绝不能全部是同一个模板句
	tmplCount := 0
	for s := range vpSet {
		if strings.Contains(s, "面向对话对象自然开口说话，唇部开合清晰贴合台词，神态随语义自然变化") {
			tmplCount += vpSet[s]
		}
	}
	if tmplCount > 0 {
		t.Fatalf("found %d generic identical continuation templates: %v", tmplCount, vpSet)
	}
	// 确认 L-cut 听者镜不把说话人名字写进画面描述（防止 buildModelShot 又把说话人塞回 charIDs）
	for _, s := range p.Shots {
		if s.DialogueMode == "voiceover" && s.SpeakerName != "" && !dramaSpeakerDepictedInPrompt(s.SpeakerName, s.KeyframePrompt, s.VisualPrompt) {
			if dramaPromptMentionsName(s.KeyframePrompt, s.SpeakerName) || dramaPromptMentionsName(s.VisualPrompt, s.SpeakerName) {
				// 允许原本 VO 内心独白写角色名的情况；这里只针对 L-cut 标题标记检查
				if s.BeatTag == "对手反应" {
					t.Fatalf("L-cut listener shot mentions speaker name in visual prompt: %+v", s)
				}
			}
		}
	}
}

func TestDramaR3ReferenceOrderingPrefersOnFrameCharacters(t *testing.T) {
	assets := map[string]model.DramaAsset{
		"zhi":  {ID: "zhi", Kind: model.DramaAssetKindCharacter, Name: "执事", ImageStorageKey: "img-zhi"},
		"lu":   {ID: "lu", Kind: model.DramaAssetKindCharacter, Name: "陆莽", ImageStorageKey: "img-lu"},
		"shen": {ID: "shen", Kind: model.DramaAssetKindCharacter, Name: "沈清河", ImageStorageKey: "img-shen"},
	}
	shot := model.DramaShot{
		ShotSize: "近景", DialogueMode: "voiceover", SpeakerAssetID: "zhi",
		CharacterAssetIDs: []string{"zhi", "lu", "shen"},
		KeyframePrompt:    "陆莽站在左侧横矛，沈清河站在右侧持剑",
		VisualPrompt:      "场外执事的唱名声响起，陆莽与沈清河对视",
	}
	kfRefs := selectDramaKeyframeImageRefs(shot, assets, 3)
	charKeys := []string{}
	for _, r := range kfRefs {
		if r.Kind == "character" {
			charKeys = append(charKeys, r.StorageKey)
		}
	}
	if len(charKeys) < 2 || charKeys[0] != "img-lu" && charKeys[0] != "img-shen" {
		t.Fatalf("keyframe refs should lead with on-frame characters 陆莽/沈清河, got %v", charKeys)
	}
	for _, k := range charKeys[:min(2, len(charKeys))] {
		if k == "img-zhi" {
			t.Fatalf("off-frame announcer 执事 ref must not take top-2 slots, got %v", charKeys)
		}
	}
	vidRefs := collectDramaShotImageRefs(shot, assets, true, 4)
	firstChars := []string{}
	for _, r := range vidRefs {
		if r.Kind == "character" {
			firstChars = append(firstChars, r.StorageKey)
			if len(firstChars) == 2 {
				break
			}
		}
	}
	if len(firstChars) == 2 && (firstChars[0] == "img-zhi" || firstChars[1] == "img-zhi") {
		t.Fatalf("video material top-2 chars should not include off-frame 执事, got %v", firstChars)
	}
}

func TestDramaR3SameFamilyVoiceSpeedSpread(t *testing.T) {
	assets := []model.DramaAsset{
		{ID: "1", Kind: model.DramaAssetKindCharacter, Name: "甲", VoiceID: "alloy", VoiceInstructions: "[speed=1.06] 二十岁男声，中音域清亮"},
		{ID: "2", Kind: model.DramaAssetKindCharacter, Name: "乙", VoiceID: "echo", VoiceInstructions: "[speed=1.02] 二十五岁男声，中低音"},
		{ID: "3", Kind: model.DramaAssetKindCharacter, Name: "丙", VoiceID: "onyx", VoiceInstructions: "[speed=0.96] 四十岁男声，低沉"},
		{ID: "4", Kind: model.DramaAssetKindCharacter, Name: "丁", VoiceID: "fable", VoiceInstructions: "[speed=1.00] 三十岁男声，醇厚"},
		{ID: "5", Kind: model.DramaAssetKindCharacter, Name: "戊", VoiceID: "alloy", VoiceInstructions: "[speed=1.04] 三十五岁男声，明亮"},
	}
	out := applyDramaVoiceCastToSlice(assets, "alloy")
	byFam := map[string][]float64{}
	for _, a := range out {
		sp, ok := dramaParseSpeedTag(a.VoiceInstructions)
		if !ok {
			t.Fatalf("missing speed tag in %q", a.VoiceInstructions)
		}
		fam := dramaCanonicalVoiceFamily(a.VoiceID)
		for _, prev := range byFam[fam] {
			if d := math.Abs(prev - sp); d < 0.10 {
				t.Fatalf("same family %s speeds too close (%v vs %v, gap %.3f) across %v", fam, prev, sp, d, out)
			}
		}
		byFam[fam] = append(byFam[fam], sp)
	}
}

func TestDramaR3CrossSceneCharacterLeakRemoved(t *testing.T) {
	script := "【场景：青竹山藏经阁外·暮春黄昏】\n青竹山云雾缭绕，藏经阁前两株古松挺立。\n[柳青禾]：“师父只叫我守好藏经阁，没提过别的规矩。”\n[赵德发]：“守好你的本分！”\n【场景：后山断崖·雪夜】\n崖风猎猎，玄黑长袍身影立于崖边。\n[裴玄]：“内门剑崖不养闲人！”"
	p := &dramaScriptPlan{Shots: []dramaScriptShot{
		{
			SceneName: "青竹山藏经阁外", ShotSize: "全景", CharacterNames: []string{"柳青禾", "赵德发", "裴玄"},
			SpeakerName: "柳青禾", Dialogue: "师父只叫我守好藏经阁，没提过别的规矩。", DialogueMode: "onscreen", DurationSec: 5,
			KeyframePrompt: "青竹山藏经阁外竖幅全景，柳青禾立于左侧，裴玄玄黑长袍的身影占据右前景，赵德发在后方石阶。",
			VisualPrompt:   "柳青禾抬眼望向藏经阁，裴玄负手立于右侧冷眼旁观，赵德发缓缓点头。",
		},
		{
			SceneName: "青竹山藏经阁外", ShotSize: "近景", CharacterNames: []string{"赵德发", "裴玄"},
			SpeakerName: "赵德发", Dialogue: "守好你的本分！", DialogueMode: "onscreen", DurationSec: 3,
			KeyframePrompt: "青竹山藏经阁外近景，赵德发与裴玄相对而立",
			VisualPrompt:   "赵德发板着脸训话，裴玄站在旁边",
		},
		{
			SceneName: "后山断崖", ShotSize: "中景", CharacterNames: []string{"裴玄"},
			SpeakerName: "裴玄", Dialogue: "内门剑崖不养闲人！", DialogueMode: "onscreen", DurationSec: 3,
			KeyframePrompt: "后山断崖裴玄玄黑长袍立于崖边",
			VisualPrompt:   "裴玄抬眼冷视前方开口",
		},
	}}
	known := map[string]bool{"柳青禾": true, "赵德发": true, "裴玄": true}
	alignDramaVerbatimScriptLines(p, script, func(n string) bool { return known[n] }, "fast")
	for i, s := range p.Shots {
		if strings.Contains(s.SceneName, "藏经阁外") {
			for _, cn := range s.CharacterNames {
				if cn == "裴玄" {
					t.Fatalf("shot %d leaked cross-scene 裴玄 in CharacterNames: %+v", i, s.CharacterNames)
				}
			}
			if strings.Contains(s.KeyframePrompt+s.VisualPrompt, "裴玄") {
				t.Fatalf("shot %d still mentions 裴玄 in prompts: %s | %s", i, s.KeyframePrompt, s.VisualPrompt)
			}
		}
	}
	keptKP := ""
	for _, s := range p.Shots {
		if strings.Contains(s.SceneName, "藏经阁外") {
			keptKP += s.KeyframePrompt + "|"
		}
	}
	if !strings.Contains(keptKP, "柳青禾") || !strings.Contains(keptKP, "赵德发") {
		t.Fatalf("in-scene characters 柳青禾/赵德发 must be preserved in scene-1 keyframes: %s", keptKP)
	}
}
