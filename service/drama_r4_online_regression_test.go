package service

import (
	"fmt"
	"strings"
	"testing"

	"github.com/yypyyd/infinite-canvas/model"
)

const dramaRealOnlineScript = `【场景：青霜剑阁杂役院·黎明薄霜】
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

func TestDramaR4RealOnlineScriptFailuresFixed(t *testing.T) {
	// 1. 资产描述「本集仅出声」必须识别为禁出镜
	if !dramaAssetAvoidsOnscreenText("", "负责外门秋试唱名的场外执事，本集仅出声") {
		t.Fatal("description 本集仅出声 should mark character avoid-onscreen")
	}
	avoidSet := map[string]bool{"执事": true}
	allow := func(n string) bool { return !avoidSet[strings.TrimSpace(n)] }
	isKnown := func(n string) bool {
		return n == "陆莽" || n == "周齐" || n == "执事" || n == "沈清河" || n == "孟苍" || n == "独牙老野猪" || n == "狼王" || n == "灰狼"
	}

	p := dramaScriptPlan{
		Shots: []dramaScriptShot{
			// #1-#3 scene1
			{Title: "开局", SceneName: "青霜剑阁杂役院", CharacterNames: []string{"陆莽"}, SpeakerName: "陆莽", DialogueMode: "voiceover", Dialogue: "我这杂役得靠跟猪学的这招，赢下秋试救叔父。", DurationSec: 5,
				KeyframePrompt: "陆莽居左屈膝弓背，双手握住夹在右肋的钝铁短矛撞向老槐树", VisualPrompt: "陆莽后脚猛蹬，泥水炸开，人矛一线直撞老槐树，粗壮树干剧颤，大片霜叶落向陆莽肩背。"},
			{Title: "拔矛", SceneName: "青霜剑阁杂役院", CharacterNames: []string{"陆莽"}, SpeakerName: "陆莽", DialogueMode: "voiceover", ContinueFromPrev: true, Dialogue: "进山三年，我连引气都费劲。", DurationSec: 4,
				KeyframePrompt: "陆莽双手握住铁矛向上拔", VisualPrompt: "陆莽双肘朝身后发力，将沉重的铁矛头从树坑一点点拔出，碎木屑跟着掉落。"},
			{Title: "嘲讽", SceneName: "青霜剑阁杂役院", CharacterNames: []string{"周齐", "陆莽"}, SpeakerName: "周齐", DialogueMode: "onscreen", Dialogue: "哟，野猪大侠又练上野猪突刺了？", DurationSec: 4,
				KeyframePrompt: "周齐站在篱笆旁，长剑斜背，居高临下看着陆莽", VisualPrompt: "周齐抱臂靠在篱笆边，眉毛轻挑，慢悠悠开口嘲讽，唇部自然开合，陆莽在旁边抿紧嘴唇。"},
			// #4 scene2 陆莽旁白 + #5 跨场错误镜头：周齐第3场台词被排在黑风岭画面里 dlg@3.4
			{Title: "回忆", SceneName: "黑风岭绝壁下", CharacterNames: []string{"独牙老野猪", "灰狼", "狼王"}, SpeakerName: "陆莽", DialogueMode: "voiceover", Dialogue: "那年打猎，我亲眼见过一头独牙老野猪。", DurationSec: 5,
				KeyframePrompt: "竖幅雪谷全貌，独牙老野猪四蹄撑地居左，数头灰狼从两侧扑向它肩背，狼王立在右侧青松前", VisualPrompt: "群狼从两侧扑咬，老野猪顶住背上两狼的重量压低头颅，四蹄连续刨开积雪与冻土，右侧独牙对准狼王。"},
			{Title: "威胁", SceneName: "黑风岭绝壁下", CharacterNames: []string{"周齐", "独牙老野猪", "狼王", "灰狼", "陆莽"}, SpeakerName: "周齐", DialogueMode: "onscreen", DialogueStartSec: 3.4, DurationSec: 7,
				Dialogue:       "三天后秋试再输，你就得滚出山门！",
				KeyframePrompt: "雪谷前景周齐提剑怒指前方，背景有陆莽与狼群", VisualPrompt: "周齐在雪地中下颌前送、牙关咬紧怒吼威胁，唇部开合说话，远处老野猪仍在撞狼王。"},
			// scene3 剩余 2 句
			{Title: "逼问", SceneName: "杂役院老槐树", CharacterNames: []string{"周齐", "陆莽"}, SpeakerName: "周齐", DialogueMode: "onscreen", Dialogue: "领不到暖阳丹，你那瘸腿叔父拿啥过冬？", DurationSec: 4,
				KeyframePrompt: "周齐隔篱笆用剑鞘指着陆莽", VisualPrompt: "周齐隔着篱笆拿剑鞘点点陆莽胸口，嘴角冷笑开口，唇部开合贴合台词。"},
			{Title: "应下", SceneName: "杂役院老槐树", CharacterNames: []string{"陆莽", "周齐"}, SpeakerName: "陆莽", DialogueMode: "onscreen", Dialogue: "能撞碎就行。", DurationSec: 3,
				KeyframePrompt: "陆莽抬眼直视周齐，握矛的手收紧", VisualPrompt: "陆莽缓缓抬眼直视对方，薄唇轻启沉声说话，眼神硬得像铁。"},
			// scene4 执事唱名（kf 含执事、但执事禁出镜）+ 沈清河 + 陆莽 + 孟苍 + 陆莽OS + 沈清河
			{Title: "唱名", SceneName: "演武场丙字台", CharacterNames: []string{"陆莽", "沈清河", "执事"}, SpeakerName: "执事", DialogueMode: "onscreen", Dialogue: "外门秋试，杂役陆莽对沈清河！", DurationSec: 4,
				KeyframePrompt: "竖幅石台全貌，陆莽在左侧横握钝矛，沈清河居右持流云剑，执事在后方石柱间肃立", VisualPrompt: "两名对手在石台上站定，微风拂过衣摆，气氛凝重。"},
			{Title: "劝降", SceneName: "演武场丙字台", CharacterNames: []string{"沈清河", "陆莽"}, SpeakerName: "沈清河", DialogueMode: "onscreen", Dialogue: "现在认输，还能少挨几剑。", DurationSec: 3,
				KeyframePrompt: "沈清河微抬下巴斜睨陆莽，流云剑斜指地面", VisualPrompt: "沈清河微抬下巴，薄唇轻启说完台词，眼神冷淡。"},
			{Title: "应战", SceneName: "演武场丙字台", CharacterNames: []string{"陆莽", "沈清河"}, SpeakerName: "陆莽", DialogueMode: "onscreen", Dialogue: "这颗丹我得拿。打吧！", DurationSec: 3,
				KeyframePrompt: "陆莽双手握矛沉肩盯着对手", VisualPrompt: "陆莽指节收紧，沉声开口接战，唇部开合贴合台词。"},
			{Title: "点评", SceneName: "演武场丙字台", CharacterNames: []string{"孟苍", "陆莽", "沈清河"}, SpeakerName: "孟苍", DialogueMode: "onscreen", Dialogue: "这杂役，十招之内必败。", DurationSec: 4,
				KeyframePrompt: "观席上的孟苍抱臂俯视擂台，长老神态", VisualPrompt: "孟苍眯眼审视台上，抱臂不动，缓缓开口点评，唇形清晰。"},
			{Title: "内心", SceneName: "演武场丙字台", CharacterNames: []string{"陆莽", "沈清河"}, SpeakerName: "陆莽", DialogueMode: "voiceover", ContinueFromPrev: true, Dialogue: "不挡了！他肯贴近，我就撞得着！", DurationSec: 4,
				KeyframePrompt: "陆莽居左闭唇盯住剑尖，沈清河居右挺剑直刺陆莽胸口", VisualPrompt: "沈清河折身挺剑直刺陆莽胸口，剑尖迅速逼近，陆莽闭紧嘴唇，内心旁白响起，目光锁定沈清河肩头。"},
			{Title: "惊呼", SceneName: "演武场丙字台", CharacterNames: []string{"沈清河", "陆莽"}, SpeakerName: "沈清河", DialogueMode: "onscreen", Dialogue: "你不要命了？！", DurationSec: 3,
				KeyframePrompt: "沈清河瞳孔骤缩，手腕急收", VisualPrompt: "沈清河瞳孔骤缩，失声惊呼，唇形快速开合，眼底惊急。"},
		},
	}

	nativeVoiceProtect := false
	runDet := func() {
		autoRepairDramaPlan(&p, "fast", nativeVoiceProtect)
		normalizeDramaPlanDurations(&p, "fast")
		fillMissingDramaScriptLines(&p, dramaRealOnlineScript, isKnown, "fast", allow)
		autoRepairDramaPlan(&p, "fast", nativeVoiceProtect)
		normalizeDramaPlanDurations(&p, "fast")
		fillMissingDramaScriptLines(&p, dramaRealOnlineScript, isKnown, "fast", allow)
		normalizeDramaPlanDurations(&p, "fast")
		dramaStripCrossSceneLeakedCharacters(&p, dramaRealOnlineScript, dramaScriptSpokenLines(dramaRealOnlineScript))
		for i := 0; i < len(p.Shots); i++ {
			if i == 0 || !dramaContinueShotTailCompatible(&p.Shots[i-1], &p.Shots[i]) {
				p.Shots[i].ContinueFromPrev = false
			}
		}
	}
	runDet()

	snapshot := func() []string {
		out := make([]string, len(p.Shots))
		for i, s := range p.Shots {
			out[i] = fmt.Sprintf("%s|%s|%s|%v|%s|%s|%s|%v", s.SceneName, s.DialogueMode, s.SpeakerName, s.CharacterNames, s.Dialogue, s.KeyframePrompt, s.VisualPrompt, s.ContinueFromPrev)
		}
		return out
	}
	snap1 := snapshot()
	// second pass idempotence
	runDet()
	snap2 := snapshot()
	if fmt.Sprint(snap1) != fmt.Sprint(snap2) {
		for i := range snap1 {
			if i >= len(snap2) || snap1[i] != snap2[i] {
				t.Logf("diff at %d:\n  p1=%s\n  p2=%s", i, snap1[i], snap2[i])
			}
		}
		t.Fatal("runDet not idempotent after R4 fixes")
	}

	// verbatim check
	lines := dramaScriptSpokenLines(dramaRealOnlineScript)
	if len(lines) != 13 {
		t.Fatalf("expected 13 spoken lines in fixture, got %d", len(lines))
	}
	joined := ""
	for _, s := range p.Shots {
		joined += strings.Map(func(r rune) rune {
			if isHanRune(r) {
				return r
			}
			return -1
		}, s.Dialogue)
	}
	wantHan := ""
	for _, l := range lines {
		wantHan += strings.Map(func(r rune) rune {
			if isHanRune(r) {
				return r
			}
			return -1
		}, l.Text)
	}
	if joined != wantHan {
		t.Fatalf("verbatim mismatch: got %q want %q", joined, wantHan)
	}

	foundCrossSceneThreat := false
	foundAnnouncer := false
	foundInnerOS := false
	for _, s := range p.Shots {
		if strings.Contains(s.Dialogue, "三天后秋试再输") {
			foundCrossSceneThreat = true
			if s.DialogueMode != "voiceover" {
				t.Fatalf("cross-scene J-cut threat must be voiceover, got %s", s.DialogueMode)
			}
			if !strings.Contains(s.SceneName, "黑风岭") {
				t.Fatalf("cross-scene J-cut picture scene should stay 黑风岭, got %q", s.SceneName)
			}
			for _, cn := range s.CharacterNames {
				if cn == "周齐" {
					t.Fatalf("周齐 must not be in CharacterNames of 黑风岭 J-cut shot: %v", s.CharacterNames)
				}
			}
			if strings.Contains(s.KeyframePrompt, "周齐") || strings.Contains(s.VisualPrompt, "周齐") {
				t.Fatalf("周齐 must not appear in kf/vp of offscreen J-cut shot: kf=%q vp=%q", s.KeyframePrompt, s.VisualPrompt)
			}
			if s.SpeakerName != "周齐" {
				t.Fatalf("offscreen voice still uses 周齐 voice, got SpeakerName=%q", s.SpeakerName)
			}
		}
		if strings.Contains(s.Dialogue, "外门秋试") {
			foundAnnouncer = true
			if s.DialogueMode != "voiceover" {
				t.Fatalf("voice-only 执事 must be voiceover even when kf mentions him, got %s", s.DialogueMode)
			}
			for _, cn := range s.CharacterNames {
				if cn == "执事" {
					t.Fatalf("voice-only 执事 must not be in CharacterNames: %v", s.CharacterNames)
				}
			}
			if strings.Contains(s.KeyframePrompt, "执事") || strings.Contains(s.VisualPrompt, "执事") {
				t.Fatalf("voice-only 执事 leaked into prompts: kf=%q vp=%q", s.KeyframePrompt, s.VisualPrompt)
			}
		}
		if strings.Contains(s.Dialogue, "不挡了") {
			foundInnerOS = true
			if s.ContinueFromPrev {
				t.Fatal("陆莽 inner OS after 孟苍 onscreen close-up must NOT relay tail frame")
			}
			if strings.Contains(s.VisualPrompt, "旁白") || strings.Contains(s.VisualPrompt, "内心旁白") {
				t.Fatalf("narration sound text must be stripped from vp, got %q", s.VisualPrompt)
			}
			if !strings.Contains(s.VisualPrompt, "唇") {
				t.Fatalf("closed-lip cue should exist in inner OS vp, got %q", s.VisualPrompt)
			}
		}
	}
	_ = model.DramaAssetKindCharacter
	if !foundCrossSceneThreat || !foundAnnouncer || !foundInnerOS {
		t.Fatalf("missing expected shots: cross=%v ann=%v os=%v", foundCrossSceneThreat, foundAnnouncer, foundInnerOS)
	}
}

func TestDramaR4OppositeSpeakerNoTailRelay(t *testing.T) {
	p := dramaScriptPlan{
		Shots: []dramaScriptShot{
			{SceneName: "演武场", SpeakerName: "甲", DialogueMode: "onscreen", Dialogue: "你过来。", ContinueFromPrev: false},
			{SceneName: "演武场", SpeakerName: "乙", DialogueMode: "onscreen", Dialogue: "我不过来。", ContinueFromPrev: true},
			{SceneName: "演武场", SpeakerName: "乙", DialogueMode: "onscreen", Dialogue: "有本事你再说一遍。", ContinueFromPrev: true},
		},
	}
	for i := 1; i < len(p.Shots); i++ {
		if !dramaContinueShotTailCompatible(&p.Shots[i-1], &p.Shots[i]) {
			p.Shots[i].ContinueFromPrev = false
		}
	}
	if p.Shots[1].ContinueFromPrev {
		t.Fatal("正反打切换说话人不应尾帧接力")
	}
	// 同一人连续说话允许接力
	if p.Shots[2].ContinueFromPrev != true {
		// 前镜 index=1 SpeakerName=乙, 本镜 index=2 SpeakerName=乙, 同一人同场 onscreen -> 允许
		t.Fatal("同一说话人连续动作允许尾帧接力")
	}
}
