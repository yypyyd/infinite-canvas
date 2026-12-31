package service

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/yypyyd/infinite-canvas/model"
)

const dramaEdgeOnlineScript = `【场景：青竹山藏经阁外·暮春黄昏】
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

// 直接取自 5863ad2 线上边界拆镜实测中被污染的第 1 镜原貌：角色名单虽剔除裴玄，但文本各字段仍留裴玄与口型矛盾。
func dramaEdgeR3PollutedShot1() dramaScriptShot {
	return dramaScriptShot{
		Title:            "暮色碑前·守阁之愿",
		SceneName:        "青竹山藏经阁外",
		CharacterNames:   []string{"裴玄", "柳青禾"},
		SpeakerName:      "柳青禾",
		DialogueMode:     "onscreen",
		DialogueStartSec: 0.4,
		DurationSec:      5,
		ShotSize:         "中景",
		CameraAngle:      "平视",
		Staging:          "裴玄立在画面右前景阁前石阶上，身体朝向右侧山门；柳青禾位于左后景回廊尽头，扶窗朝右望向阁前。两人之间隔着斑驳石碑，碑面朝向镜头。",
		Performance:      "裴玄眉峰收紧，警觉地侧目望向山门，始终闭口；柳青禾神情坚定，照原台词开口说话。",
		EndState:         "裴玄仍立于右前景石阶，闭口警戒山门，右手微收；柳青禾在左后景扶窗朝右，左腰青玉禁步轻晃，碑面四字及碑脚苔痕清晰可见。",
		CameraMove:       "从裴玄侧脸缓缓拉开",
		LightingNote:     "暮春黄昏晴朗，右侧暖金夕照，廊下冷青反光",
		KeyframePrompt:   "裴玄站在右前景，暮春黄昏，玄黑厚缎长袍，银冠束起黑色高马尾，深灰蓝眼睛警觉地望向右侧山门，双唇紧闭。左后景柳青禾穿月白窄袖襦裙，站在回廊尽头扶窗望向阁前。碑面刻着天演无敌四字。",
		VisualPrompt:     "裴玄眉峰一压，侧目凝望远处，右手在身侧微微收紧，全程闭口，镜头拉开，斜阳扫亮斑驳碑面的四个古篆，回廊尽头的柳青禾迎风扶窗，唇部开合贴合本镜台词。",
		Dialogue:         "青禾乃外门弟子，一身书卷气，衣袂飘飘，今日只望守好这座藏经阁。",
	}
}

func TestDramaR5EdgeOnlineScriptFullPipelineCleanAndIdempotent(t *testing.T) {
	allow := func(n string) bool { return true }
	isKnown := func(n string) bool {
		switch strings.TrimSpace(n) {
		case "柳青禾", "赵德发", "裴玄", "铁擎苍":
			return true
		}
		return false
	}
	p := dramaScriptPlan{Shots: []dramaScriptShot{
		dramaEdgeR3PollutedShot1(),
		{Title: "赵老自述", SceneName: "青竹山藏经阁外", CharacterNames: []string{"赵德发", "柳青禾"}, SpeakerName: "赵德发", DialogueMode: "onscreen", DurationSec: 6,
			Dialogue:       "老朽姓赵，别看我年纪大了，笑起来笑声短促，说起话来却慢条斯理得很。",
			KeyframePrompt: "赵德发居右，灰白短须，土黄布腰带，柳青禾在左。",
			VisualPrompt:   "赵德发眼睫微垂轻轻摇头半分，唇部开合清晰贴合台词，语气里带一点沙砾感。"},
		{Title: "断崖独白", SceneName: "后山断崖古松下", CharacterNames: []string{"裴玄"}, SpeakerName: "裴玄", DialogueMode: "onscreen", DurationSec: 6,
			Dialogue:       "裴玄天性冷傲刻薄，实则最重同门情义，嘴上从不饶人，心里却把每个人看得比命还重。",
			KeyframePrompt: "后山断崖雪夜，裴玄穿玄黑厚缎长袍立在古松下。",
			VisualPrompt:   "裴玄冷冷俯视断剑，薄唇开合贴合台词，衣袍在寒风中翻卷。"},
		{Title: "剑诀死誓", SceneName: "后山断崖古松下", CharacterNames: []string{"裴玄"}, SpeakerName: "裴玄", DialogueMode: "voiceover", DurationSec: 6,
			Dialogue:       "若今夜守不住这道剑诀，我便是死，也绝不能退后半步。",
			KeyframePrompt: "裴玄低头俯视右下断剑，双唇闭合。",
			VisualPrompt:   "裴玄薄唇开合贴合台词，随即开口凝视断剑，指尖蜷紧。"},
		{Title: "训令", SceneName: "山门前广场", CharacterNames: []string{"铁擎苍"}, SpeakerName: "铁擎苍", DialogueMode: "onscreen", DurationSec: 6,
			Dialogue:       "都听好了！今日演武不许藏私，谁再磨磨蹭蹭，立马给我滚下山去领罚！",
			KeyframePrompt: "铁擎苍立于钟架旁，粗眉压低。",
			VisualPrompt:   "铁擎苍下颌前送、牙关咬紧，唇部开合清晰贴合台词。"},
		{Title: "拂雪", SceneName: "山门前广场", CharacterNames: []string{"柳青禾", "铁擎苍"}, SpeakerName: "", DialogueMode: "onscreen", DurationSec: 4,
			Dialogue:       "",
			KeyframePrompt: "柳青禾穿月白窄袖襦裙，接近石碑，张口准备说话。",
			VisualPrompt:   "柳青禾快步走到古碑旁拂去积雪，薄唇开合贴合后半句台词，露出天演无敌四字。"},
	}}

	runDet := func() {
		autoRepairDramaPlan(&p, "fast", false)
		normalizeDramaPlanDurations(&p, "fast")
		fillMissingDramaScriptLines(&p, dramaEdgeOnlineScript, isKnown, "fast", allow)
		autoRepairDramaPlan(&p, "fast", false)
		normalizeDramaPlanDurations(&p, "fast")
		fillMissingDramaScriptLines(&p, dramaEdgeOnlineScript, isKnown, "fast", allow)
		normalizeDramaPlanDurations(&p, "fast")
		dramaStripCrossSceneLeakedCharacters(&p, dramaEdgeOnlineScript, dramaScriptSpokenLines(dramaEdgeOnlineScript))
		for i := 0; i < len(p.Shots); i++ {
			if i == 0 || !dramaContinueShotTailCompatible(&p.Shots[i-1], &p.Shots[i]) {
				p.Shots[i].ContinueFromPrev = false
			}
		}
	}
	runDet()
	b1, _ := json.Marshal(p.Shots)
	runDet()
	b2, _ := json.Marshal(p.Shots)
	if !bytes.Equal(b1, b2) {
		t.Fatalf("R5 runDet not idempotent on edge script:\n1=%s\n2=%s", string(b1), string(b2))
	}

	if err := validateDramaPlanWithScript(p, dramaEdgeOnlineScript, isKnown); err != nil {
		t.Fatalf("verbatim plan validation failed: %v", err)
	}
	openVOphrases := []string{"唇部开合", "唇部自然开合", "嘴唇开合", "薄唇开合", "张口说话", "张嘴说话", "开口说话", "贴合台词", "贴合本镜台词", "照原台词"}
	for i, s := range p.Shots {
		if strings.Contains(s.Dialogue, "天演无敌") {
			t.Fatalf("non-dialogue quote 天演无敌 spoken as dialogue in shot %d: %s", i, s.Dialogue)
		}
		allFields := strings.Join([]string{strings.Join(s.CharacterNames, "/"), s.KeyframePrompt, s.VisualPrompt, s.Staging, s.Performance, s.EndState, s.CameraMove}, " ")
		switch {
		case strings.Contains(s.SceneName, "藏经阁") || strings.Contains(s.SceneName, "青竹山"):
			for _, bad := range []string{"裴玄", "铁擎苍", "玄黑厚缎", "银冠束起"} {
				if strings.Contains(allFields, bad) {
					t.Fatalf("scene1 cross leak %q in shot#%d (%s): %s", bad, i+1, s.SceneName, allFields)
				}
			}
		case strings.Contains(s.SceneName, "后山") || strings.Contains(s.SceneName, "断崖"):
			for _, bad := range []string{"柳青禾", "赵德发", "铁擎苍"} {
				if strings.Contains(allFields, bad) {
					t.Fatalf("scene2 cross leak %q in shot#%d: %s", bad, i+1, allFields)
				}
			}
		case strings.Contains(s.SceneName, "山门"):
			for _, bad := range []string{"裴玄", "赵德发"} {
				if strings.Contains(allFields, bad) {
					t.Fatalf("scene3 cross leak %q in shot#%d: %s", bad, i+1, allFields)
				}
			}
		}
		isSpeechOnscreen := s.DialogueMode != "voiceover" && strings.TrimSpace(s.Dialogue) != ""
		if isSpeechOnscreen {
			if dramaClosedMouthCueInText(s.VisualPrompt) || dramaClosedMouthCueInText(s.Performance) {
				t.Fatalf("onscreen shot#%d has closed-mouth contradiction:\nvp=%s\nperf=%s", i+1, s.VisualPrompt, s.Performance)
			}
			if !containsDramaAny(s.VisualPrompt, "唇部", "嘴唇", "唇形", "薄唇") {
				t.Fatalf("onscreen shot#%d vp missing open-lip cue: %s", i+1, s.VisualPrompt)
			}
		} else {
			visAll := strings.Join([]string{s.KeyframePrompt, s.VisualPrompt, s.Staging, s.Performance}, " ")
			for _, ph := range openVOphrases {
				if strings.Contains(visAll, ph) {
					t.Fatalf("VO/silent shot#%d contains open-mouth phrase %q: %s", i+1, ph, visAll)
				}
			}
			if !containsDramaAny(s.VisualPrompt, "紧闭", "闭合", "闭口", "抿") {
				t.Fatalf("VO/silent shot#%d vp missing closed-lip cue: %s", i+1, s.VisualPrompt)
			}
		}
	}
}

func TestDramaR5DropForeignCharClausesOrphanChain(t *testing.T) {
	in := "裴玄立在画面右前景阁前石阶上，银冠束起黑色高马尾，深灰蓝眼睛警觉地望向右侧山门，暮春黄昏的斜阳照亮斑驳石碑，碑面刻着天演无敌四字。"
	out, changed := dramaDropForeignCharClauses(in, map[string]bool{"裴玄": true}, []string{"柳青禾"})
	if !changed || strings.Contains(out, "裴玄") || strings.Contains(out, "银冠") || strings.Contains(out, "黑色高马尾") || strings.Contains(out, "深灰蓝眼睛") {
		t.Fatalf("orphan appearance chain not stripped: changed=%v out=%q", changed, out)
	}
	if !strings.Contains(out, "黄昏") || !strings.Contains(out, "石碑") || !strings.Contains(out, "碑面") {
		t.Fatalf("time/scenery anchors wrongly dropped: %q", out)
	}
	out2, _ := dramaDropForeignCharClauses(out, map[string]bool{"裴玄": true}, []string{"柳青禾"})
	if out2 != out {
		t.Fatalf("dramaDropForeignCharClauses not idempotent: %q vs %q", out, out2)
	}
	cleanLip := dramaEnsureOnscreenSpeechLips("沈清河牙关咬紧，下颌前送，紧咬嘴唇后双唇紧闭、全程闭口，目光如刀", false)
	if !strings.Contains(cleanLip, "牙关咬紧") || !strings.Contains(cleanLip, "下颌前送") || strings.Contains(cleanLip, "紧闭") || strings.Contains(cleanLip, "闭口") {
		t.Fatalf("lip cleaner wrongly touched bite words or kept closed-mouth: %q", cleanLip)
	}
}

func TestDramaR5CompilePromptFinalGateBlocksForeignCharsAndLipContradictions(t *testing.T) {
	assets := map[string]model.DramaAsset{
		"dra-liu": {ID: "dra-liu", Kind: model.DramaAssetKindCharacter, Name: "柳青禾", LockPrompt: "十九岁女子，月白窄袖襦裙，腰系青玉禁步"},
		"dra-pei": {ID: "dra-pei", Kind: model.DramaAssetKindCharacter, Name: "裴玄", LockPrompt: "二十四岁男子，玄黑厚缎交领长袍，银冠束发"},
	}
	p := dramaEdgeR3PollutedShot1()
	shot := model.DramaShot{
		SceneAssetID: "dra-sc1", CharacterAssetIDs: []string{"dra-liu"}, SpeakerAssetID: "dra-liu",
		DialogueMode: "onscreen", Dialogue: "青禾乃外门弟子，今日只望守好这座藏经阁。", AudioMode: "tts", DurationSec: 5, ShotSize: "中景",
		Staging: p.Staging, Performance: p.Performance, EndState: p.EndState,
		KeyframePrompt: p.KeyframePrompt, VisualPrompt: p.VisualPrompt,
	}
	kfPrompt := compileDramaKeyframePrompt(model.DramaProject{AspectRatio: "9:16", VoiceMode: "tts"}, shot, assets, nil)
	vidPrompt := compileDramaVideoPromptWithOptions(model.DramaProject{AspectRatio: "9:16", VoiceMode: "tts"}, shot, "muse-video", assets, nil, nil, 5, false, dramaVideoPromptOptions{})
	vidSeed := compileDramaVideoPromptWithOptions(model.DramaProject{AspectRatio: "9:16", VoiceMode: "tts"}, shot, "seedance-2.5", assets, nil, nil, 5, false, dramaVideoPromptOptions{})
	for label, out := range map[string]string{"kf": kfPrompt, "vid-muse": vidPrompt, "vid-seed": vidSeed} {
		if strings.Contains(out, "裴玄") || strings.Contains(out, "玄黑厚缎") || strings.Contains(out, "银冠") {
			t.Fatalf("%s compiled prompt leaked 裴玄 despite CharacterAssetIDs only [柳青禾]: %s", label, out)
		}
	}
	if strings.Contains(vidSeed, "全程闭口") || strings.Contains(vidSeed, "始终闭口") || strings.Contains(vidSeed, "双唇紧闭") || strings.Contains(vidSeed, "嘴唇紧闭") {
		t.Fatalf("onscreen video prompt still has closed-mouth order alongside lip movement: %s", vidSeed)
	}

	// VO 镜头：把混入口型与台词贴合词的 vp/staging 在编译最后一步收敛为闭唇
	voShot := model.DramaShot{
		SceneAssetID: "dra-sc1", CharacterAssetIDs: []string{"dra-liu"}, SpeakerAssetID: "dra-pei",
		DialogueMode: "voiceover", Dialogue: "裴玄默念剑诀。", AudioMode: "tts", DurationSec: 4, ShotSize: "近景",
		Staging:        "柳青禾位于画面主体倾听位，照原台词开口说话",
		Performance:    "柳青禾神情专注，薄唇开合贴合后半句台词",
		EndState:       "柳青禾仍在凝视，唇部自然开合贴合本镜台词",
		KeyframePrompt: "柳青禾扶窗站立，薄唇开合贴合台词，指尖轻搭窗沿",
		VisualPrompt:   "柳青禾眼睑轻抬，唇部开合贴合本镜台词，衣角轻扬",
	}
	voKF := compileDramaKeyframePrompt(model.DramaProject{AspectRatio: "9:16", VoiceMode: "tts"}, voShot, assets, nil)
	voVid := compileDramaVideoPromptWithOptions(model.DramaProject{AspectRatio: "9:16", VoiceMode: "tts"}, voShot, "seedance-2.5", assets, nil, nil, 4, false, dramaVideoPromptOptions{})
	for _, out := range []string{voKF, voVid} {
		for _, ph := range []string{"薄唇开合", "唇部开合", "贴合台词", "贴合本镜台词", "照原台词开口说话"} {
			if strings.Contains(out, ph) {
				t.Fatalf("VO compiled prompt still contains open-mouth phrase %q: %s", ph, out)
			}
		}
	}
}

func TestDramaR5OrphanClausesNeverKeepFabricColorsOrDanglingVerbs(t *testing.T) {
	banned := map[string]bool{"裴玄": true}
	// 1. 孤儿服装句含「雪白/云纹/月白/竹青」、孤儿眼神句含「目光」：均不是景物，必须连同跨场人名一起剥掉
	in := "裴玄，雪白云纹锦袍配月白长靴，竹青护腕扣紧，目光阴鸷冷厉；柳青禾立于碑前"
	out, changed := dramaDropForeignCharClauses(in, banned, []string{"柳青禾"})
	if !changed {
		t.Fatalf("expected changed=true, got out=%q", out)
	}
	for _, bad := range []string{"裴玄", "雪白", "云纹", "月白", "长靴", "护腕", "目光", "阴鸷"} {
		if strings.Contains(out, bad) {
			t.Errorf("orphan modifier leaked via scenery color/keyword %q: %q", bad, out)
		}
	}
	if !strings.Contains(out, "柳青禾立于碑前") {
		t.Errorf("on-scene keeper description was damaged: %q", out)
	}

	// 2. 真景物短句（石碑刻字/窗棂暮色）保留
	in2 := "裴玄斜倚石柱，碑面「天演无敌」四字被斜阳照亮"
	out2, _ := dramaDropForeignCharClauses(in2, banned, []string{"柳青禾"})
	if !strings.Contains(out2, "碑面") || strings.Contains(out2, "裴玄") {
		t.Errorf("real scenery clause lost or banned name kept: %q", out2)
	}

	// 3. 共用子句剥掉禁用角色后不得留下「望向/看向/与对峙」悬空病句
	in3 := "柳青禾望向裴玄，柳青禾与裴玄对峙"
	out3, _ := dramaDropForeignCharClauses(in3, banned, []string{"柳青禾"})
	for _, bad := range []string{"裴玄", "望向", "看向", "与对峙", "与,"} {
		if strings.Contains(out3, bad) {
			t.Errorf("dangling phrase %q left after stripping name: %q", bad, out3)
		}
	}
	if !strings.Contains(out3, "柳青禾") {
		t.Errorf("keeper name lost: %q", out3)
	}
}
