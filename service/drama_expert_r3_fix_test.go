package service

import (
	"fmt"
	"math"
	"slices"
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

func TestDramaR3FullRunDetEndToEnd(t *testing.T) {
	wildBoarScript := `【场景：青霜剑阁杂役院·黎明薄霜】
白衣剑修凌空挽花。猛切泥地，陆莽夹矛猛撞，老槐树剧颤！
[陆莽·旁白]：“我这杂役得靠跟猪学的这招，赢下秋试救叔父。”
霜叶落满肩头。陆莽拔出陷进树坑的钝矛。
[陆莽·旁白]：“进山三年，我连引气都费劲。”
[周齐]：“哟，野猪大侠又练上野猪突刺了？”

【场景：黑风岭绝壁下·昔年白昼大雪】
[陆莽·旁白]：“那年打猎，我亲眼见过一头独牙老野猪。”
群狼扑咬，老野猪背上挂着两头狼，四蹄刨开冻土，迎头撞飞狼王！松树应声折断。

【场景：杂役院老槐树·黎明薄霜】
周齐隔着篱笆，拿剑鞘敲醒陆莽。
[周齐]：“三天后秋试再输，你就得滚出山门！”
[周齐]：“领不到暖阳丹，你那瘸腿叔父拿啥过冬？”
陆莽盯住他腰间的剑。
[陆莽]：“能撞碎就行。”
陆莽沉肩起势，泥水一震。周齐吓退半步，笑声戛然而止。

【场景：演武场丙字台·三日后晴昼】
[执事]：“外门秋试，杂役陆莽对沈清河！”
[沈清河]：“现在认输，还能少挨几剑。”
[陆莽]：“这颗丹我得拿。打吧！”
流云剑绕身疾走，陆莽连挡三矛全落空，左臂、右肋接连洇红。
[孟苍]：“这杂役，十招之内必败。”
沈清河折身一剑直刺胸口！
[陆莽·旁白]：“不挡了！他肯贴近，我就撞得着！”
陆莽沉膝弓背，钝矛夹肋，人矛一线。
一脚蹬下，三寸青石轰然迸裂！陆莽迎着剑尖暴冲，沈清河瞳孔骤缩！
[沈清河]：“你不要命了？！”`

	edgeScript := `【场景：青竹山藏经阁外·暮春黄昏】
夕阳斜照，藏经阁前石碑斑驳，石碑上刻着“天演无敌”四个古篆大字，苔痕爬上碑脚。
[柳青禾]：“青禾乃外门弟子，一身书卷气，衣袂飘飘，今日只望守好这座藏经阁。”
柳青禾穿月白窄袖襦裙，腰系青玉禁步，站在回廊尽头看着窗外。
[赵德发]：“老朽姓赵，别看我年纪大了，笑起来笑声短促，说起话来却慢条斯理得很。”
山门外忽然传来急促的脚步声，落叶被踏得纷飞。

【场景：后山断崖古松下·雪夜】
风雪卷过山崖，断剑插在冻土中，剑柄红绸猎猎作响。
[裴玄]：“裴玄天性冷傲刻薄，实则最重同门情义，嘴上从不饶人，心里却把每个人看得比命还重。”
[裴玄（OS）]：“若今夜守不住这道剑诀，我便是死，也绝不能退后半步。”
裴玄抬手按住剑柄，指节发白，衣袍在寒风里翻卷，最终转身面向崖边走来的人影。

【场景：山门前广场·次日清晨】
晨钟撞响，雾气未散，青石板上霜花晶莹。
[铁擎苍]：“都听好了！今日演武不许藏私，谁再磨磨蹭蹭，立马给我滚下山去领罚！”
柳青禾快步走到石碑旁，拂去碑上积雪，露出清晰的天演无敌四字。`

	cases := []struct {
		name   string
		script string
		known  map[string]bool
	}{
		{
			name:   "wildBoar",
			script: wildBoarScript,
			known:  map[string]bool{"陆莽": true, "周齐": true, "沈清河": true, "孟苍": true, "执事": true, "独牙老野猪": true},
		},
		{
			name:   "edgeMultiScene",
			script: edgeScript,
			known:  map[string]bool{"柳青禾": true, "赵德发": true, "裴玄": true, "铁擎苍": true},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			isKnown := func(n string) bool { return tc.known[n] }
			// 模拟 LLM 首轮拆镜的典型退化：漏句、误把场外声标 onscreen、跨场串人、部分长句拆成带模板的分片
			p := &dramaScriptPlan{Shots: []dramaScriptShot{
				{SceneName: "青竹山藏经阁外", ShotSize: "全景", SpeakerName: "赵德发", Dialogue: "老朽姓赵，别看我年纪大了", DialogueMode: "onscreen", CharacterNames: []string{"赵德发", "柳青禾", "裴玄"}, DurationSec: 4, DialogueStartSec: 0.4, KeyframePrompt: "藏经阁外全景赵德发与裴玄", VisualPrompt: "赵德发开口说话裴玄站在旁边", EndState: "话音停"},
				{SceneName: "青竹山藏经阁外", ShotSize: "近景", SpeakerName: "赵德发", Dialogue: "笑起来笑声短促，说起话来却慢条斯理得很。", DialogueMode: "onscreen", CharacterNames: []string{"赵德发"}, DurationSec: 4, DialogueStartSec: 0.4, KeyframePrompt: "赵德发近景张口说话", VisualPrompt: "赵德发面向对话对象自然开口说话。", EndState: "说完"},
			}}
			if tc.name == "wildBoar" {
				p.Shots = []dramaScriptShot{
					{SceneName: "演武场丙字台", ShotSize: "中景", SpeakerName: "执事", Dialogue: "外门秋试，杂役陆莽对沈清河！", DialogueMode: "onscreen", CharacterNames: []string{"执事", "陆莽", "沈清河"}, DurationSec: 4, DialogueStartSec: 0.4, KeyframePrompt: "竖幅石台全貌，陆莽站在左侧，沈清河站在右侧", VisualPrompt: "场外执事的唱名声传遍擂台，两名对手始终闭口对视。", EndState: "两人对峙"},
				}
			}

			paceStyle := "fast"
			// 完全复刻 drama.go runDet 的确定性流水线顺序
			runDet := func(plan *dramaScriptPlan) {
				autoRepairDramaPlan(plan, paceStyle, false)
				normalizeDramaPlanDurations(plan, paceStyle)
				fillMissingDramaScriptLines(plan, tc.script, isKnown, paceStyle)
				autoRepairDramaPlan(plan, paceStyle, false)
				normalizeDramaPlanDurations(plan, paceStyle)
				fillMissingDramaScriptLines(plan, tc.script, isKnown, paceStyle)
				normalizeDramaPlanDurations(plan, paceStyle)
				for i := range plan.Shots {
					if i == 0 || !dramaSceneKeyCompatible(plan.Shots[i-1].SceneName, plan.Shots[i].SceneName) {
						plan.Shots[i].ContinueFromPrev = false
					}
				}
			}
			runDet(p)
			if err := validateDramaPlanWithScript(*p, tc.script, isKnown); err != nil {
				t.Fatalf("validateDramaPlanWithScript failed after runDet: %v", err)
			}
			if notes := computeDramaMissingScriptNotes(tc.script, p, 20); len(notes) != 0 {
				t.Fatalf("missing script notes after runDet: %v", notes)
			}
			snapshot := func() []string {
				out := make([]string, 0, len(p.Shots))
				for _, s := range p.Shots {
					out = append(out, fmt.Sprintf("%s|%s|%s|%s|%s|%s|%v", s.Dialogue, s.SpeakerName, s.DialogueMode, s.ShotSize, s.KeyframePrompt, s.VisualPrompt, s.CharacterNames))
				}
				return out
			}
			runDet(p)
			if err := validateDramaPlanWithScript(*p, tc.script, isKnown); err != nil {
				t.Fatalf("validateDramaPlanWithScript failed after runDet: %v", err)
			}
			if notes := computeDramaMissingScriptNotes(tc.script, p, 20); len(notes) != 0 {
				t.Fatalf("missing script notes after runDet: %v", notes)
			}
			snap1 := snapshot()
			runDet(p)
			snap2 := snapshot()
			if !slices.Equal(snap1, snap2) {
				t.Fatalf("runDet must be idempotent on already-aligned split plan:\n  run1=%v\n  run2=%v", snap1, snap2)
			}
			for i, s := range p.Shots {
				t.Logf("  #%d [%s|%s|%v|%ds@%.2f] spk=%s chars=%v dlg=%q vp=%s", i+1, s.ShotSize, s.DialogueMode, s.ContinueFromPrev, s.DurationSec, s.DialogueStartSec, s.SpeakerName, s.CharacterNames, s.Dialogue, s.VisualPrompt)
				if i > 0 && strings.TrimSpace(s.VisualPrompt) == strings.TrimSpace(p.Shots[i-1].VisualPrompt) {
					t.Fatalf("adjacent shots #%d and #%d share identical VisualPrompt: %s", i, i+1, s.VisualPrompt)
				}
				if strings.Contains(s.Dialogue, "外门秋试") {
					if s.DialogueMode != "voiceover" || dramaCharacterListContains(s.CharacterNames, "执事") || strings.Contains(s.KeyframePrompt, "执事") {
						t.Fatalf("announcer line must be offscreen VO without announcer in frame or KF: %+v", s)
					}
				}
				if strings.Contains(s.Dialogue, "不挡了") {
					if s.DialogueMode != "voiceover" || !dramaCharacterListContains(s.CharacterNames, "陆莽") || !strings.Contains(s.VisualPrompt, "双唇紧闭") {
						t.Fatalf("Lu Mang inner monologue should show Lu Mang closed-lip inner acting, got: %+v", s)
					}
				}
			}
			if tc.name == "edgeMultiScene" {
				foundZhaoOnscreen := false
				for _, s := range p.Shots {
					if strings.Contains(s.Dialogue, "老朽姓赵") && s.DialogueMode == "onscreen" && s.SpeakerName == "赵德发" && dramaCharacterListContains(s.CharacterNames, "赵德发") {
						foundZhaoOnscreen = true
					}
					if strings.Contains(s.Dialogue, "暖阳丹") && strings.Contains(s.VisualPrompt, "眼眶微润") {
						t.Fatalf("villain mockery line misclassified as pleading tearful acting: %+v", s)
					}
				}
				if !foundZhaoOnscreen {
					t.Fatalf("Zhao Defa spoken line lost its onscreen speaker shot across runDet passes")
				}
			}
		})
	}
}

func TestDramaR4OffscreenVoicePromptAndSpeakerCleaned(t *testing.T) {
	hanOf := func(v string) string {
		return strings.Map(func(r rune) rune {
			if isHanRune(r) {
				return r
			}
			return -1
		}, v)
	}
	script := "【场景：演武场·晴昼】\n[执事]：“十号一号，陆莽对韩厉！”\n[沈清河]：“小心他的剑。”\n[韩厉]：“念名字你也敢站上来？”"
	isKnown := func(n string) bool { return n == "执事" || n == "沈清河" || n == "韩厉" || n == "陆莽" }
	p := dramaScriptPlan{
		Shots: []dramaScriptShot{
			{
				Title: "唱名", SceneName: "演武场", CharacterNames: []string{"执事", "陆莽", "韩厉"},
				SpeakerName: "执事", DialogueMode: "onscreen", Dialogue: "十号一号，陆莽对韩厉！",
				DialogueStartSec: 0.4, DurationSec: 4, ShotSize: "全景",
				// 故意把背景高台上的执事写进 kf（inKP=true），看 vp 明写「场外唱名声+全场闭口」时能否仍判为画外 VO
				KeyframePrompt: "擂台石台全景，高台边站着执事，擂台中央陆莽与韩厉相对而立",
				VisualPrompt:   "场外执事的唱名声传遍擂台，两名对手始终闭口对视，陆莽双脚稳稳踩住地面，韩厉长剑斜指。",
			},
			{
				Title: "提醒", SceneName: "演武场", CharacterNames: []string{"沈清河"},
				SpeakerName: "沈清河", DialogueMode: "onscreen", Dialogue: "小心他的剑。",
				DialogueStartSec: 0.4, DurationSec: 3, ShotSize: "近景",
				KeyframePrompt: "沈清河侧脸居画面主体，眉头微蹙",
				VisualPrompt:   "沈清河压低声音开口提醒，眼神看向擂台左侧，唇形贴合台词。",
			},
			{
				Title: "嘲讽", SceneName: "演武场", CharacterNames: []string{"韩厉", "陆莽"},
				SpeakerName: "韩厉", DialogueMode: "voiceover", Dialogue: "念名字你也敢站上来？",
				DialogueStartSec: 0.4, DurationSec: 4, ShotSize: "中近景",
				// 普通开口台词被 LLM 标成 voiceover，且韩厉只出现在 CharacterNames（kf/vp 实际只拍陆莽反应）→ 韩厉不应硬塞进画面出镜
				KeyframePrompt: "陆莽站在擂台中央，面色沉静，肩部以上特写",
				VisualPrompt:   "陆莽眼皮微抬看向对面，表情冷定，嘴唇紧闭不出声，山风拂动衣角。",
			},
		},
	}
	alignDramaVerbatimScriptLines(&p, script, isKnown, "fast")
	if len(p.Shots) < 3 {
		t.Fatalf("expected >=3 shots, got %d", len(p.Shots))
	}
	// 1. 执事唱名：必须画外 VO，CharacterNames / kf / vp 都不得含执事或唱名声文字，但 SpeakerName 与 Dialogue 保留
	foundAnnouncer := false
	foundHanReactionVO := false
	for _, s := range p.Shots {
		if strings.Contains(s.Dialogue, "十号一号") {
			if strings.HasPrefix(hanOf(s.Dialogue), "十号一号") {
				foundAnnouncer = true
				if s.DialogueMode != "voiceover" {
					t.Fatalf("offscreen announcer with kf mention should be voiceover, got %s: %+v", s.DialogueMode, s)
				}
				if slices.Contains(s.CharacterNames, "执事") {
					t.Fatalf("offscreen announcer 执事 must not be in CharacterNames: %v", s.CharacterNames)
				}
				if strings.Contains(s.KeyframePrompt, "执事") || strings.Contains(s.VisualPrompt, "执事") || strings.Contains(s.VisualPrompt, "唱名声") {
					t.Fatalf("sound-only announcer or offscreen speaker leaked into visual prompts: kf=%q vp=%q", s.KeyframePrompt, s.VisualPrompt)
				}
				if s.SpeakerName != "执事" || !strings.Contains(s.VisualPrompt, "唇") && !strings.Contains(s.VisualPrompt, "闭口") {
					t.Fatalf("announcer voice speaker or closed-lip guard missing: %+v", s)
				}
			}
		}
		if strings.Contains(s.Dialogue, "念名字你也敢站上来") {
			if s.DialogueMode == "voiceover" && slices.Contains(s.CharacterNames, "韩厉") {
				t.Fatalf("spoken VO shot without visual depiction of 韩厉 must not claim 韩厉 on frame: %+v", s)
			}
			if s.DialogueMode == "voiceover" {
				foundHanReactionVO = true
				if !slices.Contains(s.CharacterNames, "陆莽") {
					t.Fatalf("visible reactor 陆莽 should stay in CharacterNames for reaction VO: %v", s.CharacterNames)
				}
			}
		}
	}
	if !foundAnnouncer {
		t.Fatalf("announcer line missing after alignment: %+v", p.Shots)
	}
	_ = foundHanReactionVO
	// 第二句沈清河正常开口，不能被误伤成 voiceover
	for _, s := range p.Shots {
		if strings.Contains(s.Dialogue, "小心他的剑") && strings.Contains(s.Dialogue, "剑") && hanOf(s.Dialogue) == "小心他的剑" {
			if s.DialogueMode != "onscreen" {
				t.Fatalf("normal spoken line must remain onscreen, got %s", s.DialogueMode)
			}
		}
	}
}

func TestDramaR4SameFamilySpeedSpacing(t *testing.T) {
	assets := []model.DramaAsset{
		{ID: "c1", Kind: model.DramaAssetKindCharacter, Name: "沈清河", Description: "清冷青年男子剑修", Locked: true, VoiceID: "alloy", VoiceInstructions: "[speed=1.06] 青年男子声线清冷"},
		{ID: "c2", Kind: model.DramaAssetKindCharacter, Name: "执事", Description: "威严中年男子执事", Locked: true, VoiceID: "alloy", VoiceInstructions: "[speed=0.98] 中年男子声线庄重"},
	}
	out := applyDramaVoiceCastToSlice(assets, "alloy")
	s1, ok1 := dramaParseSpeedTag(out[0].VoiceInstructions)
	s2, ok2 := dramaParseSpeedTag(out[1].VoiceInstructions)
	if !ok1 || !ok2 {
		t.Fatalf("missing speed tags: %+v", out)
	}
	if math.Abs(s1-s2) < 0.095 {
		t.Fatalf("same-family locked speeds too close: s1=%.2f s2=%.2f (tags: %q / %q)", s1, s2, out[0].VoiceInstructions, out[1].VoiceInstructions)
	}
	if out[0].VoiceID != "alloy" || out[1].VoiceID != "alloy" {
		t.Fatalf("locked VoiceID must be preserved: %q %q", out[0].VoiceID, out[1].VoiceID)
	}
}
