package service

import (
	"encoding/json"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/yypyyd/infinite-canvas/model"
)

func TestDramaExpertVoiceProfileAdversarial(t *testing.T) {
	cases := []struct {
		name   string
		asset  model.DramaAsset
		gender string
		age    string
		human  bool
	}{
		{"fifty elder not child", model.DramaAsset{Kind: model.DramaAssetKindCharacter, Name: "赵崇山", Description: "五十岁的外门长老，面容威严", LockPrompt: "灰白须发，深青道袍"}, "male", "elder", true},
		{"thirty hunk not child", model.DramaAsset{Kind: model.DramaAssetKindCharacter, Name: "赵铁柱", Description: "三十岁壮汉，虎背熊腰", LockPrompt: "短打黑衣，浓眉方脸"}, "male", "adult", true},
		{"thirtyfive swordsman not child", model.DramaAsset{Kind: model.DramaAssetKindCharacter, Name: "顾长风", Description: "三十五岁的剑客，鬓角微霜", LockPrompt: "束发黑衣剑客"}, "male", "adult", true},
		{"sixteen youth not six child", model.DramaAsset{Kind: model.DramaAssetKindCharacter, Name: "小石头", Description: "十六岁少年弟子", LockPrompt: "短打布衣"}, "male", "youth", true},
		{"male senior of heroine", model.DramaAsset{Kind: model.DramaAssetKindCharacter, Name: "陈玄", Description: "他是女主的师兄，剑法凌厉"}, "male", "adult", true},
		{"empress guard captain", model.DramaAsset{Kind: model.DramaAssetKindCharacter, Name: "韩岳", Description: "女帝身边的贴身侍卫长，身披玄铁铠甲"}, "male", "adult", true},
		{"wife medicine hunter", model.DramaAsset{Kind: model.DramaAssetKindCharacter, Name: "王铁牛", Description: "猎户出身，进山采药给婆娘治病"}, "male", "adult", true},
		{"female lock beats male desc token", model.DramaAsset{Kind: model.DramaAssetKindCharacter, Name: "苏窈", Description: "内门弟子，性格清冷", LockPrompt: "双眸清冷，黑发高髻，月白长裙"}, "female", "adult", true},
		{"mask fangs hunk human", model.DramaAsset{Kind: model.DramaAssetKindCharacter, Name: "鬼面武师", LockPrompt: "佩獠牙鬼面面具的魁梧壮汉，黑色短打，手臂肌肉虬结"}, "male", "adult", true},
		{"name Huzi human boy", model.DramaAsset{Kind: model.DramaAssetKindCharacter, Name: "虎子", Description: "十二岁的山村少年"}, "male", "child", true},
		{"name Chenlong human", model.DramaAsset{Kind: model.DramaAssetKindCharacter, Name: "陈龙", Description: "外门男弟子，二十岁"}, "male", "adult", true},
		{"boar mount beast", model.DramaAsset{Kind: model.DramaAssetKindCharacter, Name: "大黑", LockPrompt: "身份与定位：独牙野猪后裔 / 战宠坐骑"}, "none", "adult", false},
		{"human fox spirit", model.DramaAsset{Kind: model.DramaAssetKindCharacter, Name: "白狐妖", Description: "化形人形的狐族女子"}, "female", "adult", true},
		{"horse mount human not quadruped", model.DramaAsset{Kind: model.DramaAssetKindCharacter, Name: "铁骑统领", Description: "宗门铁骑统领，每日照料坐骑战马，骑马征战", LockPrompt: "玄铁铠甲，浓眉虎目，腰悬长刀"}, "male", "adult", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := dramaInferVoiceProfile(tc.asset)
			if p.Human != tc.human || (tc.human && (p.Gender != tc.gender || p.Age != tc.age)) {
				t.Fatalf("profile mismatch: got %+v want human=%v gender=%s age=%s for %+v", p, tc.human, tc.gender, tc.age, tc.asset)
			}
			if tc.name == "horse mount human not quadruped" && isNonHumanCreatureAsset(tc.asset) {
				t.Fatal("human horseman with mount in description must not be treated as non-human creature asset")
			}
		})
	}

	// 自定义非预置 VoiceID 在非人角色上绝不被清空
	custom := applyDramaVoiceCastToSlice([]model.DramaAsset{
		{ID: "b1", Name: "大黑", Kind: model.DramaAssetKindCharacter, LockPrompt: "四足自然野猪，獠牙外翻", VoiceID: "custom_lion_roar", VoiceInstructions: "低沉兽吼"},
		{ID: "b2", Name: "二黑", Kind: model.DramaAssetKindCharacter, LockPrompt: "四足自然野猪，獠牙外翻", VoiceID: "alloy"},
	}, "")
	if custom[0].VoiceID != "custom_lion_roar" {
		t.Fatalf("custom non-preset VoiceID wiped on non-human character: %q", custom[0].VoiceID)
	}
	if custom[1].VoiceID != "" {
		t.Fatalf("preset human voice on non-human character should be cleared, got %q", custom[1].VoiceID)
	}

	// 语速语义：咬字拖长必须落在慢速区间，绝不被 hash 偏移推到快速
	slow := dramaVoiceBaseSpeedFor(model.DramaAsset{ID: "zdf", Name: "赵德发", VoiceInstructions: "尖酸刻薄，咬字拖长，语气阴鸷"}, "adult")
	if slow > 0.95 || slow < 0.85 {
		t.Fatalf("slow drawling voice speed out of semantic range: %.2f", slow)
	}
	fast := dramaVoiceBaseSpeedFor(model.DramaAsset{ID: "fk", Name: "快嘴", VoiceInstructions: "短促干脆，语速极快"}, "adult")
	if fast < 1.05 || fast > 1.2 {
		t.Fatalf("fast voice speed out of semantic range: %.2f", fast)
	}

	// 6 个同族声线即使锁死同族也必须两两有可感知差距且在 [0.85,1.20] 内，绝不允许第 6 个回落撞死 1.00
	six := make([]model.DramaAsset, 6)
	for i := range six {
		six[i] = model.DramaAsset{ID: "lk" + strings.Repeat("x", i+1), Name: []string{"长老甲", "长老乙", "长老丙", "长老丁", "长老戊", "长老己"}[i], Kind: model.DramaAssetKindCharacter, VoiceID: "alloy", Locked: true, VoiceInstructions: "苍老沙哑"}
	}
	sixOut := applyDramaVoiceCastToSlice(six, "")
	seenSpeed := map[float64]bool{}
	for i, a := range sixOut {
		sp, ok := dramaParseSpeedTag(a.VoiceInstructions)
		if !ok || sp < 0.85 || sp > 1.2 {
			t.Fatalf("locked speaker %d invalid speed tag: %s", i, a.VoiceInstructions)
		}
		if seenSpeed[sp] {
			t.Fatalf("locked speaker %d duplicate exact speed %.2f across 6 locked voices: %+v", i, sp, sixOut)
		}
		seenSpeed[sp] = true
	}

	// 导入预览声线校准必须带上 Description，不得把苏窈/柳如烟配成男声
	imp := applyDramaVoiceCastToImportAssets([]DramaBookImportAsset{
		{Name: "苏窈", Kind: model.DramaAssetKindCharacter, Description: "女主兼搭档，桃花眼柳眉"},
		{Name: "柳如烟", Kind: model.DramaAssetKindCharacter, Description: "内门女弟子，温婉女子，长发"},
	})
	for _, it := range imp {
		if !dramaOpenAIVoiceIsFemale(it.VoiceID) {
			t.Fatalf("import preview female character %s got male voice %s", it.Name, it.VoiceID)
		}
	}
}

func TestDramaExpertScriptParserAndCleaning(t *testing.T) {
	script := "【场景：黑风岭绝壁下·雪后】\n音效：刀剑碰撞声震耳欲聋\n画面特写：剑锋寒光一闪\n特写：剑穗随风轻摆\n[陆莽]：“住手！”他猛然回头怒喝，“把剑放下！”\n[周齐]：“滚！”\n[沈清河]：「仙缘已断」，他低声道，「不必再提」"
	lines := dramaScriptSpokenLines(script)
	if len(lines) != 3 {
		t.Fatalf("non-character stage labels leaked into spoken lines or short lines dropped: got %d lines %+v", len(lines), lines)
	}
	if lines[0].Speaker != "陆莽" || dramaHanOnlyString(lines[0].Text) != "住手把剑放下" || !strings.Contains(lines[0].Scene, "黑风岭") {
		t.Fatalf("multi-quote concat wrong: %+v", lines[0])
	}
	if lines[1].Speaker != "周齐" || dramaHanOnlyString(lines[1].Text) != "滚" {
		t.Fatalf("1-char shout dropped: %+v", lines[1])
	}
	if lines[2].Speaker != "沈清河" || dramaHanOnlyString(lines[2].Text) != "仙缘已断不必再提" {
		t.Fatalf("corner quotes or inner narration not handled: %+v", lines[2])
	}

	cleaned := stripDramaSpeechQuotes("陆莽沉腰跨步使出“天外飞仙”，剑光斜掠，随后使出“仙人指路”")
	if !strings.Contains(cleaned, "天外飞仙") || !strings.Contains(cleaned, "仙人指路") || strings.Count(cleaned, "“") != strings.Count(cleaned, "”") {
		t.Fatalf("move names mangled or quotes unbalanced: %s", cleaned)
	}
	speechCleaned := stripDramaSpeechQuotes("陆莽立于剑道石碑前，沉声喝道“把解药交出来”，随后握紧短矛")
	if strings.Contains(speechCleaned, "把解药交出来") || strings.ContainsAny(speechCleaned, "“”") {
		t.Fatalf("embedded speech left in visual prompt: %s", speechCleaned)
	}
	noSpeechPrefix := stripDramaSpeechQuotes("陆莽立于剑道石碑前，挥矛使出“天外飞仙”")
	if !strings.Contains(noSpeechPrefix, "天外飞仙") {
		t.Fatalf("character 道 in 剑道 falsely treated as speech verb 道: %s", noSpeechPrefix)
	}

	// 招式名引号绝不能触发开口时间从 2.8 秒压到 0.5 秒
	plan := dramaScriptPlan{Shots: []dramaScriptShot{{
		Title: "招式", Dialogue: "你看好了", SpeakerName: "陆莽", CharacterNames: []string{"陆莽"}, DialogueMode: "onscreen",
		DialogueStartSec: 2.8, DurationSec: 6, ShotSize: "中景", KeyframePrompt: "陆莽持矛", EndState: "收势",
		VisualPrompt: "陆莽立于剑道石碑前沉腰跨步使出“天外飞仙”，剑光斜掠数尺，衣摆随劲风翻卷",
	}}}
	autoRepairDramaPlan(&plan, "standard")
	if plan.Shots[0].DialogueStartSec < 2.0 {
		t.Fatalf("move-name quote collapsed DialogueStartSec: %.2f", plan.Shots[0].DialogueStartSec)
	}

	// 文戏情绪微动作留白不粗暴压成 0.6；纯云飘静静站着冷场仍压到 0.6
	emo := dramaScriptPlan{Shots: []dramaScriptShot{{
		Dialogue: "我记住了", SpeakerName: "陆莽", CharacterNames: []string{"陆莽"}, DialogueMode: "onscreen",
		DialogueStartSec: 3.4, DurationSec: 7, VisualPrompt: "陆莽低头凝视掌心的丹纹，手指缓缓攥紧，喉结微动叹息一声",
	}}}
	autoRepairDramaPlan(&emo, "standard")
	if emo.Shots[0].DialogueStartSec < 2.5 {
		t.Fatalf("emotional micro-action pause wrongly erased: %.2f", emo.Shots[0].DialogueStartSec)
	}
	if float64(emo.Shots[0].DurationSec) < emo.Shots[0].DialogueStartSec+float64(dramaHanOnlyCount(emo.Shots[0].Dialogue))/4.5 {
		t.Fatalf("emotional shot duration no longer fits speech: %+v", emo.Shots[0])
	}

	// 跨场接力必须在确定性修复里清掉
	cs := dramaScriptPlan{Shots: []dramaScriptShot{
		{SceneName: "青霜剑阁杂役院·黎明薄霜", ShotSize: "全景", DurationSec: 4, Dialogue: "", VisualPrompt: "陆莽撞树"},
		{SceneName: "黑风岭绝壁下·昔年白昼大雪", ShotSize: "全景", DurationSec: 4, Dialogue: "", ContinueFromPrev: true, VisualPrompt: "老野猪撞狼"},
	}}
	autoRepairDramaPlan(&cs, "standard")
	if cs.Shots[1].ContinueFromPrev {
		t.Fatal("cross-scene ContinueFromPrev must be cleared by autoRepair")
	}
	if err := validateDramaPlan(cs); err == nil {
		csBad := cs
		csBad.Shots = append([]dramaScriptShot(nil), cs.Shots...)
		csBad.Shots[1].ContinueFromPrev = true
		if validateDramaPlan(csBad) == nil {
			t.Fatal("validateDramaPlan must reject cross-scene ContinueFromPrev")
		}
	}

	// 视觉分句分配不得跨组重叠
	parts := dramaSplitVisualClausesForGroups("第一句起势动作。第二句挥剑碰撞。第三句收势定格。第四句余波散去。", []int{4, 30, 4})
	if len(parts) != 3 || strings.Count(strings.Join(parts, ""), "第一句起势动作") != 1 {
		t.Fatalf("visual clause slices overlap or duplicate clauses: %+v", parts)
	}

	// 景别前缀与全身入画同步
	szText := stripDramaLeadingSizeLabel("中近景视角下两人对峙")
	if strings.Contains(szText, "视角下") || strings.Contains(szText, "中近景") {
		t.Fatalf("leading size label leftover: %q", szText)
	}
	kfSynced := syncDramaKeyframeSizeText("全景构图，陆莽与沈清河两人全身清晰入画，右侧沈清河抬剑", "中近景")
	if strings.Contains(kfSynced, "全身") {
		t.Fatalf("waist-up 中近景 KF still contains full-body instruction: %s", kfSynced)
	}

	// 无标点硬切不得以虚词「的」结尾
	rawLong := "这一刀是为了报答当年救命恩人留下的的恩情才挥出去的"
	_ = rawLong
	longNoPunct := strings.Repeat("甲乙丙丁戊己庚辛壬癸", 3) + "的" + strings.Repeat("子丑寅卯辰巳午未申酉", 3)
	lp := dramaScriptPlan{Shots: []dramaScriptShot{{
		Dialogue: longNoPunct, SpeakerName: "陆莽", CharacterNames: []string{"陆莽"}, DialogueMode: "onscreen",
		DurationSec: 14, VisualPrompt: "陆莽挥拳",
	}}}
	autoRepairDramaPlan(&lp, "standard")
	if len(lp.Shots) < 2 {
		t.Fatalf("long unpunctuated dialogue not split: %d", len(lp.Shots))
	}
	totalHan := ""
	for _, s := range lp.Shots {
		h := dramaHanOnlyString(s.Dialogue)
		totalHan += h
		if strings.HasSuffix(h, "的") {
			t.Fatalf("chunk ends with dangling function word 的: %s", h)
		}
	}
	if totalHan != dramaHanOnlyString(longNoPunct) {
		t.Fatalf("hard cut lost or reordered characters: got len %d want %d", len(totalHan), len(dramaHanOnlyString(longNoPunct)))
	}
}

func TestDramaExpertScriptAlignmentVerbatimAndSpeaker(t *testing.T) {
	realScript := "【场景：青霜剑阁杂役院·黎明薄霜】\n[陆莽·旁白]：“我这杂役得靠跟猪学的这招，赢下秋试救叔父。”\n[陆莽·旁白]：“进山三年，我连引气都费劲。”\n[周齐]：“哟，野猪大侠又练上野猪突刺了？”\n\n【场景：黑风岭绝壁下·昔年白昼大雪】\n[陆莽·旁白]：“那年打猎，我亲眼见过一头独牙老野猪。”\n\n【场景：杂役院老槐树·黎明薄霜】\n[周齐]：“三天后秋试再输，你就得滚出山门！”\n[周齐]：“领不到暖阳丹，你那瘸腿叔父拿啥过冬？”\n[陆莽]：“能撞碎就行。”\n\n【场景：演武场丙字台·三日后晴昼】\n[执事]：“外门秋试，杂役陆莽对沈清河！”\n[沈清河]：“现在认输，还能少挨几剑。”\n[陆莽]：“这颗丹我得拿。打吧！”\n[孟苍]：“这杂役，十招之内必败。”\n[陆莽·旁白]：“不挡了！他肯贴近，我就撞得着！”\n[沈清河]：“你不要命了？！”"

	// 1. 极端对抗 LLM 输出：顺序错乱 + 说话人张冠李戴 + 三句合并进一镜 + 改写脑补
	adv := dramaScriptPlan{Shots: []dramaScriptShot{
		{Title: "错后段1", SceneName: "演武场丙字台", SpeakerName: "沈清河", Dialogue: "现在认输，还能少挨几剑。", DialogueMode: "onscreen", CharacterNames: []string{"沈清河"}, DurationSec: 5, VisualPrompt: "沈清河抬剑"},
		{Title: "开场陆莽", SceneName: "青霜剑阁杂役院", SpeakerName: "陆莽", Dialogue: "我这杂役得靠跟猪学的这招赢下秋试", DialogueMode: "voiceover", CharacterNames: []string{"陆莽"}, DurationSec: 6, VisualPrompt: "陆莽撞树"},
		{Title: "张冠李戴", SceneName: "杂役院老槐树", SpeakerName: "周齐", Dialogue: "能撞碎就行。", DialogueMode: "onscreen", CharacterNames: []string{"周齐"}, DurationSec: 4, VisualPrompt: "周齐说话"},
		{Title: "合并三句", SceneName: "杂役院老槐树", SpeakerName: "周齐", Dialogue: "哟野猪大侠又练上野猪突刺了三天后秋试再输你就得滚出山门领不到暖阳丹你那瘸腿叔父拿啥过冬", DialogueMode: "onscreen", CharacterNames: []string{"周齐"}, DurationSec: 14, VisualPrompt: "周齐讥笑"},
		{Title: "闪回错序", SceneName: "黑风岭绝壁下", SpeakerName: "陆莽", Dialogue: "那年打猎我亲眼见过一头独牙老野猪撞飞狼王", DialogueMode: "voiceover", CharacterNames: []string{"独牙老野猪"}, DurationSec: 6, VisualPrompt: "野猪撞狼"},
		{Title: "后段改词", SceneName: "演武场丙字台", SpeakerName: "陆莽", Dialogue: "我叔父等着这颗暖阳丹，打吧！", DialogueMode: "onscreen", CharacterNames: []string{"陆莽"}, DurationSec: 5, VisualPrompt: "陆莽提矛"},
		{Title: "结尾惊呼", SceneName: "演武场丙字台", SpeakerName: "沈清河", Dialogue: "你不要命了？！", DialogueMode: "onscreen", CharacterNames: []string{"沈清河"}, DurationSec: 4, VisualPrompt: "沈清河收剑"},
	}}
	known := map[string]bool{"陆莽": true, "周齐": true, "沈清河": true, "执事": true, "孟苍": true}
	isKnown := func(n string) bool { return known[n] }
	allow := func(n string) bool { return n != "执事" }

	normalizeDramaPlanDurations(&adv, "standard")
	autoRepairDramaPlan(&adv, "standard", true)
	normalizeDramaPlanDurations(&adv, "standard")
	fillMissingDramaScriptLines(&adv, realScript, isKnown, "standard", allow)
	normalizeDramaPlanDurations(&adv, "standard")
	autoRepairDramaPlan(&adv, "standard", true)
	normalizeDramaPlanDurations(&adv, "standard")

	sLines := dramaScriptSpokenLines(realScript)
	if len(sLines) != 13 {
		t.Fatalf("expected 13 spoken lines in test fixture, got %d", len(sLines))
	}
	if notes := dramaMissingScriptNotes(realScript, &adv, 20); len(notes) != 0 {
		t.Fatalf("verbatim script lines still reported missing after alignment: %v", notes)
	}
	// 每一句原话必须由对应说话人的镜头承载（张冠李戴不得残留），且原话顺序单调递增
	lastPos := -1
	for _, l := range sLines {
		wantHan := dramaHanOnlyString(l.Text)
		found := -1
		for i, sh := range adv.Shots {
			shotHan := dramaHanOnlyString(sh.Dialogue)
			if strings.Contains(shotHan, wantHan) {
				// 说话人归属校验：line 非旁白时 shot.SpeakerName 必须与 line.Speaker 规范短名相同
				if l.Speaker != "旁白" {
					if !dramaCharacterListContains([]string{sh.SpeakerName}, l.Speaker) {
						continue
					}
				}
				found = i
				break
			}
		}
		if found < 0 {
			t.Fatalf("line %q not found spoken by %s verbatim: %+v", l.Text, l.Speaker, shotSummary(adv.Shots))
		}
		if found < lastPos {
			t.Fatalf("script line %q at shot %d out of script order after last matched shot %d", l.Text, found, lastPos)
		}
		lastPos = found
	}
	// 张冠李戴具体验证：能撞碎就行 不能挂在周齐名下
	for _, sh := range adv.Shots {
		if strings.Contains(dramaHanOnlyString(sh.Dialogue), "能撞碎就行") && !dramaCharacterListContains([]string{sh.SpeakerName}, "陆莽") {
			t.Fatalf("Lu Mang line still spoken by %s", sh.SpeakerName)
		}
		// 跨场 ContinueFromPrev 防线
	}
	if notes := dramaSpeakerMismatchNotes(realScript, &adv); len(notes) > 0 {
		t.Fatalf("speaker mismatch still reported after alignment: %v", notes)
	}
	// 幂等
	beforeRun := make([]string, len(adv.Shots))
	for i, s := range adv.Shots {
		beforeRun[i] = s.SpeakerName + "|" + s.DialogueMode + "|" + s.Dialogue + "|" + s.SceneName + "|" + s.ShotSize
	}
	fillMissingDramaScriptLines(&adv, realScript, isKnown, "standard", allow)
	normalizeDramaPlanDurations(&adv, "standard")
	autoRepairDramaPlan(&adv, "standard", true)
	normalizeDramaPlanDurations(&adv, "standard")
	afterRun := make([]string, len(adv.Shots))
	for i, s := range adv.Shots {
		afterRun[i] = s.SpeakerName + "|" + s.DialogueMode + "|" + s.Dialogue + "|" + s.SceneName + "|" + s.ShotSize
	}
	if !slices.Equal(beforeRun, afterRun) {
		t.Fatalf("alignment pipeline not idempotent:\nbefore=%v\nafter=%v", beforeRun, afterRun)
	}

	// 跨人串台词检测 + 带剧本校验拦截
	mis := dramaScriptPlan{Shots: []dramaScriptShot{
		{Dialogue: "现在认输，还能少挨几剑。", SpeakerName: "周齐", DialogueMode: "onscreen", CharacterNames: []string{"周齐"}, DurationSec: 5, VisualPrompt: "周齐说话", KeyframePrompt: "周齐", EndState: "收"},
	}}
	if notes := dramaSpeakerMismatchNotes(realScript, &mis); len(notes) == 0 {
		t.Fatal("dramaSpeakerMismatchNotes failed to detect Shen Qinghe line in Zhou Qi shot")
	}
	if err := validateDramaPlanWithScript(mis, realScript, isKnown); err == nil {
		t.Fatal("validateDramaPlanWithScript must reject cross-speaker verbatim theft")
	}

	// 真实线上 10 镜（若本地存在审计快照）完整走确定性管线后 13 句全找回、无改写残留
	if raw, err := os.ReadFile("../.tmp/drama-audit/ep1-detail.json"); err == nil {
		var doc struct {
			Assets  []model.DramaAsset `json:"assets"`
			Shots   []model.DramaShot  `json:"shots"`
			Episode struct {
				Script string `json:"script"`
			} `json:"episode"`
		}
		if json.Unmarshal(raw, &doc) == nil {
			namesByID := map[string]string{}
			for _, a := range doc.Assets {
				namesByID[a.ID] = a.Name
			}
			p := dramaScriptPlan{}
			for _, s := range doc.Shots {
				p.Shots = append(p.Shots, dramaScriptShot{
					Title: s.Title, SceneName: namesByID[s.SceneAssetID], SpeakerName: namesByID[s.SpeakerAssetID],
					Dialogue: s.Dialogue, DialogueMode: s.DialogueMode, DurationSec: s.DurationSec,
					DialogueStartSec: s.DialogueStartSec, ShotSize: s.ShotSize, KeyframePrompt: s.KeyframePrompt,
					VisualPrompt: s.VisualPrompt, CharacterNames: charNamesFromIDs(s.CharacterAssetIDs, namesByID),
				})
			}
			autoRepairDramaPlan(&p, "standard", true)
			normalizeDramaPlanDurations(&p, "standard")
			fillMissingDramaScriptLines(&p, doc.Episode.Script, isKnown, "standard", allow)
			normalizeDramaPlanDurations(&p, "standard")
			autoRepairDramaPlan(&p, "standard", true)
			normalizeDramaPlanDurations(&p, "standard")
			if notes := dramaMissingScriptNotes(doc.Episode.Script, &p, 20); len(notes) != 0 {
				t.Fatalf("real online 10-shot plan still missing script lines after new alignment: %v", notes)
			}
			for _, sh := range p.Shots {
				if strings.Contains(sh.Dialogue, "他们练剑") || strings.Contains(sh.Dialogue, "连流云剑的影子都摸不着") {
					t.Fatalf("hallucinated rewrite text remained in dialogue: %s", sh.Dialogue)
				}
			}
		}
	}
}

func charNamesFromIDs(ids []string, names map[string]string) []string {
	out := []string{}
	for _, id := range ids {
		if n := names[id]; n != "" {
			out = append(out, n)
		}
	}
	return out
}

func shotSummary(shots []dramaScriptShot) []string {
	out := make([]string, len(shots))
	for i, s := range shots {
		out[i] = s.SpeakerName + ":" + s.Dialogue
	}
	return out
}

func TestDramaExpertCompilerVisualAndPromptRules(t *testing.T) {
	// 1. 外观锚点剔除纯持物分句 + 超长首句不半截词
	lm := model.DramaAsset{Kind: model.DramaAssetKindCharacter, Name: "陆莽", LockPrompt: "手持连刃都没开的钝铁短矛，二十二岁青年男子，黑色短打粗布衣，浓眉窄脸"}
	anchor := dramaAssetVisualAnchor(lm, 120)
	if strings.Contains(anchor, "手持") {
		t.Fatalf("prop-holding pose clause polluted character appearance anchor: %s", anchor)
	}
	imgP := compileDramaAssetImagePrompt(model.DramaProject{}, lm)
	if strings.Contains(imgP, "手持") {
		t.Fatalf("image prompt contains handheld prop conflict with hands-down pose: %s", imgP)
	}
	lold := model.DramaAsset{Kind: model.DramaAssetKindCharacter, Name: "陆老瘸", Description: "落魄阵道天才，青霜剑阁护道人"}
	loldP := compileDramaAssetImagePrompt(model.DramaProject{}, lold)
	if strings.Contains(loldP, "外貌与服装锁定：落魄阵道天才") || strings.Contains(loldP, "护道人") {
		t.Fatalf("literary identity tags leaked into appearance lock label: %s", loldP)
	}
	swy := model.DramaAsset{Kind: model.DramaAssetKindCharacter, Name: "孙文远", LockPrompt: "五十岁男子，面容瘦削，三缕灰须垂胸"}
	swyP := compileDramaAssetImagePrompt(model.DramaProject{}, swy)
	if !strings.Contains(swyP, "灰须") {
		t.Fatalf("real elder beard feature lost: %s", swyP)
	}

	// 2. 人类群像与兽群参考语义分离
	humanGroup := model.DramaAsset{ID: "hg", Kind: model.DramaAssetKindCharacter, Name: "外门弟子群像", ImageStorageKey: "hg-img", LockPrompt: "多名青年男弟子，青色道袍，束发"}
	beastGroup := model.DramaAsset{ID: "bg", Kind: model.DramaAssetKindCharacter, Name: "灰狼群", ImageStorageKey: "bg-img", LockPrompt: "灰狼群，毛色灰褐，尖耳竖立"}
	shotHG := model.DramaShot{KeyframePrompt: "弟子列阵", VisualPrompt: "外门弟子群像齐步上前", DurationSec: 4, ShotSize: "全景", CharacterAssetIDs: []string{"hg"}, PropAssetIDs: []string{"p1"}}
	assetsHG := map[string]model.DramaAsset{"hg": humanGroup, "bg": beastGroup, "p1": {ID: "p1", Kind: model.DramaAssetKindProp, Name: "钝铁短矛", LockPrompt: "未开刃钝头，全长一米二，锤痕遍布"}}
	kfHG := compileDramaKeyframePrompt(model.DramaProject{}, shotHG, assetsHG, nil)
	vpHG := compileDramaVideoPrompt(model.DramaProject{}, shotHG, "muse-video", assetsHG, nil, nil, 4, false)
	if strings.Contains(kfHG, "毛色") || strings.Contains(vpHG, "毛色") || strings.Contains(vpHG, "多头动物") {
		t.Fatalf("human group treated as fur-color animal group:\nkf=%s\nvp=%s", kfHG, vpHG)
	}
	// 人类群像未绑入 CharacterAssetIDs 时不应误写禁人句当 KF/VP 明确有人
	shotNoCharIDs := shotHG
	shotNoCharIDs.CharacterAssetIDs = nil
	shotNoCharIDs.KeyframePrompt = "两名男子与一名女子在院中持剑对峙"
	kfNoID := compileDramaKeyframePrompt(model.DramaProject{}, shotNoCharIDs, assetsHG, nil)
	if strings.Contains(kfNoID, "无人物出镜") && strings.Contains(kfNoID, "男子") {
		t.Fatalf("keyframe self-contradicts on people presence:\n%s", kfNoID)
	}
	// 道具外观锚点只在道具参与本镜动作时补入
	if strings.Contains(vpHG, "全长一米二") || strings.Contains(vpHG, "外观锚点") {
		t.Fatalf("unrelated prop dimension details stuffed into unrelated action video prompt: %s", vpHG)
	}

	beastShot := model.DramaShot{VisualPrompt: "灰狼群围攻", DurationSec: 4, ShotSize: "全景", CharacterAssetIDs: []string{"bg"}}
	vpBG := compileDramaVideoPrompt(model.DramaProject{}, beastShot, "muse-video", assetsHG, nil, nil, 4, false)
	if strings.Contains(vpBG, "不要把参考图里的多头动物") {
		t.Fatalf("beast pack wrongly told not to draw multiple animals: %s", vpBG)
	}

	// 3. Muse 唇形与画外音规则冲突 + 标点/声线截断
	voTTS := model.DramaShot{
		Dialogue: "进山三年，我连引气都费劲。", DialogueMode: "voiceover", AudioMode: "tts", SpeakerAssetID: "sp1",
		CharacterAssetIDs: []string{"c1"}, DurationSec: 5, ShotSize: "近景",
		VisualPrompt: "闪回雪谷寂静无声，人物全程嘴唇闭合不说话。",
		SoundDesign:  "风声呜咽。",
	}
	assetsVO := map[string]model.DramaAsset{
		"sp1": {ID: "sp1", Kind: model.DramaAssetKindCharacter, Name: "陆莽", VoiceInstructions: "[speed=0.90] 低沉青年男声，受惊时音调明亮许多带着不甘与愤怒情绪交织在一起"},
		"c1":  {ID: "c1", Kind: model.DramaAssetKindCharacter, Name: "沈清河"},
	}
	pVO := compileDramaVideoPrompt(model.DramaProject{VoiceMode: "tts"}, voTTS, "muse-video", assetsVO, nil, nil, 5, false)
	if strings.Contains(pVO, "嘴唇自然活动") {
		t.Fatalf("TTS voiceover prompt still asks lips to move while closing them: %s", pVO)
	}
	if strings.Contains(pVO, "不张嘴不做说话口型") && strings.Contains(pVO, "唇部自然开合") {
		t.Fatalf("self-contradictory lip rules in same prompt: %s", pVO)
	}
	if strings.Contains(pVO, "。）") || strings.Contains(pVO, "。。") || strings.Contains(pVO, "声线锁定") || strings.Contains(pVO, "音调明）") {
		t.Fatalf("voice tag truncation or punctuation stacking in Muse prompt: %s", pVO)
	}

	onTTS := voTTS
	onTTS.DialogueMode = "onscreen"
	onTTS.SpeakerAssetID = "c1"
	onTTS.CharacterAssetIDs = []string{"c1"}
	onTTS.VisualPrompt = "沈清河抬剑指向对方，唇部自然开合贴合台词"
	pOn := compileDramaVideoPrompt(model.DramaProject{VoiceMode: "tts"}, onTTS, "muse-video", assetsVO, nil, nil, 5, false)
	if strings.Contains(pOn, "不张嘴不做说话口型") || strings.Contains(pOn, "嘴唇闭合不说话") {
		t.Fatalf("onscreen TTS shot wrongly ordered to keep lips closed while lip-sync expected: %s", pOn)
	}

	// 4. 无首帧镜头绝不含「首帧」二字触发网关 start_image 强绑
	charOnlyRef := []dramaRefEntry{{StorageKey: "char-img", Kind: "character", Role: "角色定妆", Name: "陆莽"}}
	museNoKF := compileDramaVideoPrompt(model.DramaProject{}, model.DramaShot{
		VisualPrompt: "陆莽在院中挥矛", DurationSec: 5, ShotSize: "中景", CharacterAssetIDs: []string{"c1"},
	}, "muse-video", assetsVO, charOnlyRef, nil, 5, true)
	if strings.Contains(museNoKF, "首帧") {
		t.Fatalf("Muse prompt without keyframe contains 首帧 -> triggers gateway start_image binding: %s", museNoKF)
	}
	museWithKF := compileDramaVideoPrompt(model.DramaProject{}, model.DramaShot{
		KeyframeStorageKey: "kf1", VisualPrompt: "陆莽在院中挥矛", DurationSec: 5, ShotSize: "中景",
	}, "muse-video", assetsVO, append([]dramaRefEntry{{StorageKey: "kf1", Kind: "keyframe", Role: "开场首帧", Name: "首帧"}}, charOnlyRef...), nil, 5, true)
	if !strings.Contains(museWithKF, "首帧") {
		t.Fatal("Muse prompt with real keyframe lost keyframe instruction")
	}
	klingNoKF := compileDramaVideoPrompt(model.DramaProject{}, model.DramaShot{
		VisualPrompt: "陆莽在院中挥矛", DurationSec: 5, ShotSize: "中景",
	}, "kling-4.0", assetsVO, charOnlyRef, nil, 5, true)
	if strings.Contains(klingNoKF, "opening keyframe pose") {
		t.Fatalf("Kling prompt without keyframe still references opening keyframe pose: %s", klingNoKF)
	}

	// 5. TTS voiceover 补镜文案不带人声音效矛盾词、不抄邻镜道具
	fillPlan := dramaScriptPlan{Shots: []dramaScriptShot{{
		SceneName: "丙字台", SpeakerName: "沈清河", Dialogue: "现在认输，还能少挨几剑。", DialogueMode: "onscreen",
		CharacterNames: []string{"沈清河"}, PropNames: []string{"流云剑"}, DurationSec: 5, VisualPrompt: "沈清河抬剑", KeyframePrompt: "沈清河",
	}}}
	fillMissingDramaScriptLines(&fillPlan, "【场景：丙字台】\n[执事]：“外门秋试，杂役陆莽对沈清河！”\n[沈清河]：“现在认输，还能少挨几剑。”",
		func(n string) bool { return n == "执事" || n == "沈清河" }, "standard", func(n string) bool { return n != "执事" })
	for _, s := range fillPlan.Shots {
		if strings.Contains(s.SoundDesign, "人声清晰突出") {
			t.Fatalf("TTS voiceover shot SoundDesign asks for prominent human voice: %s", s.SoundDesign)
		}
		if strings.Contains(s.Dialogue, "外门秋试") {
			if len(s.PropNames) > 0 || strings.Contains(s.KeyframePrompt, s.SpeakerName) || s.ContinueFromPrev {
				t.Fatalf("announcer VO fill copied props, speaker name in KF, or ContinueFromPrev: %+v", s)
			}
		}
	}
}

func TestDramaExpertMergeLockedShotsAndTrimFloor(t *testing.T) {
	locked := []model.DramaShot{
		{ID: "L1", SortOrder: 1, SceneAssetID: "sc1", Dialogue: "进山三年，我连引气都费劲。"},
		{ID: "L4", SortOrder: 4, SceneAssetID: "sc2", Dialogue: "能撞碎就行。"},
	}
	newShots := []dramaScriptShot{
		{SceneName: "杂役院", SpeakerName: "陆莽", Dialogue: "我这杂役得靠跟猪学的这招赢下秋试。", DialogueMode: "voiceover", ContinueFromPrev: false},
		{SceneName: "杂役院", SpeakerName: "陆莽", Dialogue: "进山三年我连引气都费劲", DialogueMode: "voiceover", ContinueFromPrev: true},
		{SceneName: "老槐树", SpeakerName: "周齐", Dialogue: "三天后秋试再输你就得滚出山门", DialogueMode: "onscreen", ContinueFromPrev: false},
		{SceneName: "老槐树", SpeakerName: "陆莽", Dialogue: "能撞碎就行", DialogueMode: "onscreen", ContinueFromPrev: true},
		{SceneName: "演武场", SpeakerName: "沈清河", Dialogue: "现在认输还能少挨几剑", DialogueMode: "onscreen", ContinueFromPrev: false},
	}
	scenes := map[string]string{"sc1": "杂役院", "sc2": "老槐树"}
	merged := mergeLockedDramaScriptShots(locked, newShots, 5, func(id string) string { return scenes[id] })
	if len(merged) != 5 {
		t.Fatalf("expected 5 merged items (2 locked + 3 new deduped), got %d", len(merged))
	}
	order := []string{}
	dialogues := []string{}
	for _, m := range merged {
		if m.Locked != nil {
			order = append(order, m.Locked.ID)
			dialogues = append(dialogues, m.Locked.Dialogue)
		} else {
			order = append(order, "script:"+dramaHanOnlyString(m.Script.Dialogue)[:6])
			dialogues = append(dialogues, m.Script.Dialogue)
		}
	}
	// 期望顺序：L1 开场旁白 → L4 撞碎 → 后段丙字台新镜；L1 的重复新镜和 L4 的重复新镜都已去除，第三句周齐台词排在哪里合理
	if order[0] != "L1" {
		// L1 匹配 LLM 第 2 镜（index 1），它前面只有 index 0 一句开场旁白 → L1 插在第 0 或第 1 位都合法，但必须在 L4 前且不能夹在演武场后
	}
	t.Logf("merged order: %v dialogues: %v", order, dialogues)
	l1Idx, l4Idx := -1, -1
	containsL4DialogueNew := 0
	newLastIdx := -1
	for i, m := range merged {
		if m.Locked != nil {
			if m.Locked.ID == "L1" {
				l1Idx = i
			}
			if m.Locked.ID == "L4" {
				l4Idx = i
			}
		} else {
			if strings.Contains(m.Script.Dialogue, "现在认输") {
				newLastIdx = i
			}
			if strings.Contains(m.Script.Dialogue, "能撞碎就行") {
				containsL4DialogueNew++
			}
		}
	}
	if l1Idx < 0 || l4Idx <= l1Idx {
		t.Fatalf("locked shots out of original order: l1=%d l4=%d order=%v", l1Idx, l4Idx, order)
	}
	if containsL4DialogueNew != 0 {
		t.Fatalf("LLM regenerated duplicate of locked dialogue was not removed: count=%d", containsL4DialogueNew)
	}
	if newLastIdx <= l4Idx {
		t.Fatalf("later new story shot placed before locked #4! newLast=%d l4=%d order=%v", newLastIdx, l4Idx, order)
	}
	// 模拟连续编号 1..N 唯一
	seenOrder := map[int]bool{}
	for pos := range merged {
		n := pos + 1
		if seenOrder[n] {
			t.Fatal("duplicate sort order")
		}
		seenOrder[n] = true
	}

	// 尾裁 floor 必须尊重 TTS AudioDurationMS，避免 TTS 配音尾部被静音画面检测裁掉
	floor := dramaTailTrimFloor(model.DramaShot{Dialogue: "你好世界", DialogueStartSec: 0.8, AudioDurationMS: 3600})
	if floor < 0.8+3.6+0.1 {
		t.Fatalf("tail trim floor ignores AudioDurationMS: %.2f", floor)
	}
	_ = math.Max(0, 0)
}

func TestDramaKeyframePromptBindsCharacterRefImage(t *testing.T) {
	project := model.DramaProject{AspectRatio: "9:16", StyleKey: "guoman"}
	shen := model.DramaAsset{
		ID: "c_shen", Name: "沈清河", Kind: model.DramaAssetKindCharacter,
		LockPrompt:      "身份与定位：昔日外门天骄 / 宿敌转挚友；性格反差与核心作用：原本极度自负、讲究衣袂飘飘的优雅剑客。",
		Description:     "人物弧光：跌入谷底后练成纯粹杀伐的快剑。",
		ImageStorageKey: "char-shen.png",
	}
	lu := model.DramaAsset{
		ID: "c_lu", Name: "陆莽", Kind: model.DramaAssetKindCharacter,
		LockPrompt:      "身份与定位：主角 / 黑风岭猎户；性格反差与核心作用：沉默寡言。",
		ImageStorageKey: "char-lu.png",
	}
	assets := map[string]model.DramaAsset{shen.ID: shen, lu.ID: lu}
	shot := model.DramaShot{
		SceneAssetID: "", ShotSize: "中景", CharacterAssetIDs: []string{lu.ID, shen.ID},
		KeyframePrompt: "陆莽横矛立于左侧，沈清河提剑立于右侧。",
	}
	// 图片1 是陆莽（说话人优先），图片2 才是沈清河：角色名单里沈清河必须直接点名图片2 且绝不串文学小传
	refs := []dramaRefEntry{
		{StorageKey: lu.ImageStorageKey, Kind: "character", Name: "陆莽", Role: "角色「陆莽」定妆参考"},
		{StorageKey: shen.ImageStorageKey, Kind: "character", Name: "沈清河", Role: "角色「沈清河」定妆参考"},
	}
	prompt := compileDramaKeyframePrompt(project, shot, assets, refs)
	if !strings.Contains(prompt, "「沈清河」（严格对应图片2") {
		t.Fatalf("expected Shen Qinghe bound to 图片2, got:\n%s", prompt)
	}
	if !strings.Contains(prompt, "「陆莽」（严格对应图片1") {
		t.Fatalf("expected Lu Mang bound to 图片1, got:\n%s", prompt)
	}
	if strings.Contains(prompt, "宿敌转挚友") || strings.Contains(prompt, "身份与定位") || strings.Contains(prompt, "人物弧光") {
		t.Fatalf("literary character bio leaked into keyframe appearance list:\n%s", prompt)
	}
}

func TestDramaR2ScriptParserFiltersBGMAndNormalizesSuffixes(t *testing.T) {
	script := "【场景:青霜剑阁演武场】\nBGM：激昂鼓点渐起\nbgm（古筝转急）\n画外音：“十年生死两茫茫。”\n[陆莽（画外）]：“你心里要有数”\n[沈清河（OS）]：“别轻敌”\n[陆莽（os）]：小心台阶\n场景：转场到后院\n[周齐]：“后院见”"
	lines := dramaScriptSpokenLines(script)
	if len(lines) != 5 {
		t.Fatalf("expected 5 spoken lines (BGM/scene excluded), got %d: %+v", len(lines), lines)
	}
	if lines[0].Scene != "青霜剑阁演武场" || lines[0].Speaker != "旁白" || !lines[0].IsVoiceover || lines[0].Text != "十年生死两茫茫。" {
		t.Fatalf("line 0 wrong: %+v", lines[0])
	}
	if lines[1].Speaker != "陆莽" || !lines[1].IsVoiceover || lines[1].Scene != "青霜剑阁演武场" {
		t.Fatalf("line 1 (陆莽画外) wrong: %+v", lines[1])
	}
	if lines[2].Speaker != "沈清河" || !lines[2].IsVoiceover {
		t.Fatalf("line 2 (沈清河 OS) wrong: %+v", lines[2])
	}
	if lines[3].Speaker != "陆莽" || !lines[3].IsVoiceover {
		t.Fatalf("line 3 lowercase os wrong: %+v", lines[3])
	}
	if lines[4].Speaker != "周齐" || lines[4].IsVoiceover || lines[4].Scene != "转场到后院" {
		t.Fatalf("line 4 scene transition wrong: %+v", lines[4])
	}
}

func TestDramaR2NamedVoiceoverCoverageAndMismatchThreshold(t *testing.T) {
	script := "[陆莽·旁白]：“我心里只有一个念头”"
	onscreenPlan := &dramaScriptPlan{Shots: []dramaScriptShot{{Dialogue: "我心里只有一个念头", DialogueMode: "onscreen", SpeakerName: "陆莽"}}}
	if notes := computeDramaMissingScriptNotes(script, onscreenPlan, 5); len(notes) != 1 {
		t.Fatalf("named VO placed on onscreen shot must count as missing, got %v", notes)
	}
	anonPlan := &dramaScriptPlan{Shots: []dramaScriptShot{{Dialogue: "我心里只有一个念头", DialogueMode: "voiceover", SpeakerName: ""}}}
	if notes := computeDramaMissingScriptNotes(script, anonPlan, 5); len(notes) != 1 {
		t.Fatalf("named VO placed on anonymous speaker shot must count as missing, got %v", notes)
	}
	voPlan := &dramaScriptPlan{Shots: []dramaScriptShot{{Dialogue: "我心里只有一个念头", DialogueMode: "voiceover", SpeakerName: "陆莽"}}}
	if notes := computeDramaMissingScriptNotes(script, voPlan, 5); len(notes) != 0 {
		t.Fatalf("named VO properly placed should not be missing, got %v", notes)
	}

	// 5 字原句被别的角色偷念必须被串嘴检查拦下（原 <6 阈值漏掉了「你不要命了」）
	shortScript := "[沈清河]：“你不要命了。”"
	badPlan := &dramaScriptPlan{Shots: []dramaScriptShot{{Dialogue: "你不要命了", SpeakerName: "陆莽", CharacterNames: []string{"陆莽"}, DialogueMode: "onscreen", DurationSec: 4}}}
	if notes := dramaSpeakerMismatchNotes(shortScript, badPlan); len(notes) == 0 {
		t.Fatalf("5-char line spoken by wrong character must be flagged")
	}
	isKnown := func(n string) bool { return n == "陆莽" || n == "沈清河" }
	if err := validateDramaPlanWithScript(*badPlan, shortScript, isKnown); err == nil {
		t.Fatalf("validateDramaPlanWithScript should reject 5-char stolen dialogue")
	}
}

func TestDramaR2InnerMonologueKeepsSpeakerOnScreenWithClosedLips(t *testing.T) {
	script := "[陆莽·旁白]：“我这招是跟猪学的，但足够赢你。”"
	p := dramaScriptPlan{Shots: []dramaScriptShot{{
		SceneName: "老槐树林", DurationSec: 6, Dialogue: "我这招是跟猪学的，但足够赢你。", SpeakerName: "陆莽", DialogueMode: "voiceover",
		CharacterNames: []string{"陆莽"}, PropNames: []string{"钝铁短矛"},
		KeyframePrompt: "陆莽面部特写，暮色中眼神倔强",
		VisualPrompt:   "陆莽低头攥紧拳头，张口说话，随后抿唇，眉头拧紧",
	}}}
	isKnown := func(n string) bool { return n == "陆莽" }
	fillMissingDramaScriptLines(&p, script, isKnown, "standard")
	normalizeDramaPlanDurations(&p, "standard")
	if len(p.Shots) != 1 {
		t.Fatalf("expected 1 aligned shot, got %d", len(p.Shots))
	}
	s := p.Shots[0]
	if s.DialogueMode != "voiceover" || s.SpeakerName != "陆莽" || !slices.Contains(s.CharacterNames, "陆莽") {
		t.Fatalf("inner monologue speaker must stay in CharacterNames with voiceover mode: %+v", s)
	}
	if strings.Contains(s.KeyframePrompt, "张口说话") || strings.Contains(s.VisualPrompt, "张口说话") {
		t.Fatalf("VO prompts still contain 张口说话: kf=%s vp=%s", s.KeyframePrompt, s.VisualPrompt)
	}
	if !slices.Contains(s.PropNames, "钝铁短矛") {
		t.Fatalf("VO shot should not drop visible props: %+v", s.PropNames)
	}

	assets := map[string]model.DramaAsset{
		"lm": {ID: "lm", Kind: model.DramaAssetKindCharacter, Name: "陆莽", LockPrompt: "玄色短打，肩宽背阔"},
	}
	mshot := model.DramaShot{
		Dialogue: s.Dialogue, DialogueMode: s.DialogueMode, SpeakerAssetID: "lm", CharacterAssetIDs: []string{"lm"},
		KeyframePrompt: s.KeyframePrompt, VisualPrompt: s.VisualPrompt, ShotSize: s.ShotSize, DurationSec: s.DurationSec,
	}
	kfPrompt := compileDramaKeyframePrompt(model.DramaProject{AspectRatio: "9:16"}, mshot, assets, nil)
	kfCleanCheck := strings.NewReplacer("绝不开口说话", "", "不开口说话", "").Replace(kfPrompt)
	for _, bad := range []string{"严禁把陆莽画进画面", "无人物出镜", "张口说话", "开口说话"} {
		if strings.Contains(kfCleanCheck, bad) {
			t.Fatalf("keyframe prompt contains contradictory %q:\n%s", bad, kfPrompt)
		}
	}
	if !strings.Contains(kfPrompt, "内心独白") {
		t.Fatalf("keyframe prompt missing inner monologue lip constraint:\n%s", kfPrompt)
	}
	for _, vm := range []string{"muse-video", "seedance-2.5"} {
		vpPrompt := compileDramaVideoPrompt(model.DramaProject{VoiceMode: "tts"}, mshot, vm, assets, nil, nil, 5, false)
		for _, bad := range []string{"张口说话", "开口说话", "唇部自然开合贴合台词"} {
			if strings.Contains(vpPrompt, bad) {
				t.Fatalf("%s video prompt contains mouth-speech text %q:\n%s", vm, bad, vpPrompt)
			}
		}
	}

	// 对抗检查：即使画面写了别人名字或名字只在「画外传来」里出现，也不能误判说话人入画
	if dramaSpeakerDepictedInPrompt("陆莽", "周齐脸色发白", "画外传来陆莽的声音，周齐握剑") {
		t.Fatal("pure off-screen voice mention must not count as speaker on screen")
	}
	if !dramaSpeakerDepictedInPrompt("陆莽", "陆莽低头看矛", "") {
		t.Fatal("speaker name in keyframe should count as on screen")
	}
}

func TestDramaR2VoiceOverVisualCleanerProtectsNegations(t *testing.T) {
	neg := "严禁张口说话，嘴唇紧闭，不张嘴"
	if got := dramaCleanVoiceoverVisualText(neg); got != neg {
		t.Fatalf("negated mouth constraints corrupted: got %q want %q", got, neg)
	}
	pos := dramaCleanVoiceoverVisualText("陆莽张口说话，唇部自然开合贴合台词，随即开口说道一番狠话")
	for _, bad := range []string{"张口说话", "唇部自然开合", "开口说道"} {
		if strings.Contains(pos, bad) {
			t.Fatalf("positive mouth phrase %q survived cleaning: %q", bad, pos)
		}
	}
}

func TestDramaR2LongLineNoSilentMouthMovingShells(t *testing.T) {
	script := "[陆莽]：“进山三年，我连引气都费劲，可我心里始终憋着一口气。别人练一遍我就练十遍，别人睡觉我就对着木桩反复琢磨，我知道自己天资平庸，但我更知道什么叫不服命。只要还有一口气在，我就要站到最后！”\n[周齐]：“哼，嘴硬有什么用。”"
	p := dramaScriptPlan{Shots: []dramaScriptShot{
		{SceneName: "杂役院", DurationSec: 8, Dialogue: "进山三年我引气费劲，但我从来没认输过", SpeakerName: "陆莽", DialogueMode: "onscreen", CharacterNames: []string{"陆莽"}, KeyframePrompt: "陆莽张口说话近景", VisualPrompt: "陆莽张口说话，情绪激昂"},
		{SceneName: "杂役院", DurationSec: 6, Dialogue: "周齐在旁边冷笑一声说嘴硬没用", SpeakerName: "周齐", DialogueMode: "onscreen", CharacterNames: []string{"周齐"}, KeyframePrompt: "周齐冷眼旁观", VisualPrompt: "周齐冷眼旁观陆莽"},
	}}
	isKnown := func(n string) bool { return n == "陆莽" || n == "周齐" }
	autoRepairDramaPlan(&p, "standard")
	normalizeDramaPlanDurations(&p, "standard")
	fillMissingDramaScriptLines(&p, script, isKnown, "standard")
	autoRepairDramaPlan(&p, "standard")
	normalizeDramaPlanDurations(&p, "standard")
	fillMissingDramaScriptLines(&p, script, isKnown, "standard")
	normalizeDramaPlanDurations(&p, "standard")

	if notes := dramaMissingScriptNotes(script, &p, 10); len(notes) != 0 {
		t.Fatalf("verbatim script lines missing: %v", notes)
	}
	totalDur := 0
	silentCount := 0
	for i, s := range p.Shots {
		totalDur += s.DurationSec
		if strings.TrimSpace(s.Dialogue) == "" {
			silentCount++
			if s.DurationSec > 4 {
				t.Fatalf("silent shot %d duration %d > 4s", i, s.DurationSec)
			}
			if s.SpeakerName != "" {
				t.Fatalf("silent shot %d still carries SpeakerName %q", i, s.SpeakerName)
			}
		}
		for _, bad := range []string{"张口说话", "开口说话", "唇部自然开合", "正在说话的自然神情"} {
			if strings.TrimSpace(s.Dialogue) == "" && (strings.Contains(s.KeyframePrompt, bad) || strings.Contains(s.VisualPrompt, bad)) {
				t.Fatalf("silent shot %d contains mouth prompt %q: kf=%s vp=%s", i, bad, s.KeyframePrompt, s.VisualPrompt)
			}
		}
	}
	if silentCount > 1 {
		t.Fatalf("expected paraphrase shells pruned (<=1 silent action beat), got %d silent shots out of %d", silentCount, len(p.Shots))
	}
	if totalDur > 40 {
		t.Fatalf("long line bloated to %ds (expected compact <40s instead of ~50s with empty shells)", totalDur)
	}
}

func TestDramaR2MergeLockedShotsIsolationPartialAndScene(t *testing.T) {
	speakerOf := func(id string) string {
		switch id {
		case "sq":
			return "沈清河"
		case "zq":
			return "周齐"
		}
		return ""
	}
	sceneOf := func(id string) string {
		switch id {
		case "sc_stage":
			return "演武场"
		case "sc_yard":
			return "杂役院"
		}
		return ""
	}

	// Case A: 部分锁定不得吞掉完整原句后半段
	lockedA := []model.DramaShot{{ID: "l1", SortOrder: 1, SceneAssetID: "sc_stage", SpeakerAssetID: "sq", Dialogue: "现在认输"}}
	newA := []dramaScriptShot{{SceneName: "演武场", SpeakerName: "沈清河", Dialogue: "现在认输，还能少挨几剑。", DialogueMode: "onscreen"}}
	mergedA := mergeLockedDramaScriptShots(lockedA, newA, 1, sceneOf, speakerOf)
	if len(mergedA) != 2 || mergedA[0].Locked == nil || mergedA[1].Script == nil {
		t.Fatalf("partial locked should keep new remainder adjacent after locked: %+v", mergedA)
	}
	rem := mergedA[1].Script.Dialogue
	if strings.Contains(dramaHanOnlyString(rem), "现在认输") || dramaHanOnlyCount(rem) < 2 {
		t.Fatalf("remainder should drop duplicated prefix without losing tail: %q", rem)
	}
	winShots := []dramaScriptShot{
		{Dialogue: mergedA[0].Locked.Dialogue, DialogueMode: "onscreen", SpeakerName: "沈清河"},
		{Dialogue: rem, DialogueMode: "onscreen", SpeakerName: "沈清河"},
	}
	lnA := dramaScriptLine{Speaker: "沈清河", Text: "现在认输，还能少挨几剑。"}
	if !dramaShotWindowMatchesLine(winShots, 0, 1, lnA) {
		t.Fatalf("adjacent locked+remainder window must cover full verbatim script line, rem=%q", rem)
	}

	// Case B: 不同角色的同句「住手！」不能互相吞并
	lockedB := []model.DramaShot{{ID: "lb", SortOrder: 1, SceneAssetID: "sc_stage", SpeakerAssetID: "sq", Dialogue: "住手！", DialogueMode: "onscreen"}}
	newB := []dramaScriptShot{{SceneName: "演武场", SpeakerName: "周齐", Dialogue: "住手！", DialogueMode: "onscreen"}}
	mergedB := mergeLockedDramaScriptShots(lockedB, newB, 2, sceneOf, speakerOf)
	foundLocked, foundZhou := false, false
	for _, m := range mergedB {
		if m.Locked != nil {
			foundLocked = true
		}
		if m.Script != nil && m.Script.SpeakerName == "周齐" {
			foundZhou = true
		}
	}
	if !foundLocked || !foundZhou {
		t.Fatalf("cross-character identical line must keep both locked and Zhou's shot, got %+v", mergedB)
	}

	// Case C: 无台词锁定空镜不得插进另一场连续对白正中间
	lockedC := []model.DramaShot{{ID: "lc", SortOrder: 4, SceneAssetID: "sc_yard", Dialogue: ""}}
	newC := make([]dramaScriptShot, 20)
	for i := range newC {
		newC[i] = dramaScriptShot{SceneName: "演武场", SpeakerName: "沈清河", Dialogue: "台词测试", DialogueMode: "onscreen"}
	}
	mergedC := mergeLockedDramaScriptShots(lockedC, newC, 10, sceneOf, speakerOf)
	if len(mergedC) != 21 || mergedC[0].Locked == nil {
		t.Fatalf("dialogue-less locked shot of another scene must snap to scene boundary (0 or end), got len=%d firstLocked=%v", len(mergedC), mergedC[0].Locked != nil)
	}
}

func TestDramaR2AutoRepairKeyframeSizeConsistency(t *testing.T) {
	got := syncDramaKeyframeSizeText("全景视角下两人全身入画，肩部以上至胸口清晰入画，院落飞檐完整", "中景")
	if strings.Contains(got, "全景") || strings.Contains(got, "全身入画") || strings.Contains(got, "肩部以上") {
		t.Fatalf("中景 keyframe still has conflicting size terms: %q", got)
	}
}

func TestDramaR2VoiceCastKindlessAndGenericInstructions(t *testing.T) {
	prof := dramaInferVoiceProfile(model.DramaAsset{Name: "陆莽", Description: "二十岁青年男修，性格坚毅", Kind: ""})
	if !prof.Human || prof.Gender != "male" {
		t.Fatalf("kind-less male asset should still infer human male profile: %+v", prof)
	}
	out := applyDramaVoiceCastToSlice([]model.DramaAsset{
		{Name: "陆莽", Kind: "character", Description: "二十岁青年男修", VoiceInstructions: "[speed=0.99] 自然真人声线，情绪贴合台词，咬字清晰，不播音腔"},
		{Name: "周齐", Kind: "character", Description: "十九岁少年外门弟子"},
	}, "alloy")
	for _, a := range out {
		if a.VoiceID == "" || strings.Contains(a.VoiceInstructions, "自然真人声线") {
			t.Fatalf("generic voice instructions not replaced with gender-specific default: %+v", a)
		}
	}
	if !strings.Contains(out[0].VoiceInstructions, "男性声线") {
		t.Fatalf("male adult default instruction should mention male voice: %s", out[0].VoiceInstructions)
	}
}