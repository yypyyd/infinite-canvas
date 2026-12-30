package service

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/yypyyd/infinite-canvas/model"
)

func TestDramaUpgradeKlingMentionBinding(t *testing.T) {
	assets := map[string]model.DramaAsset{
		"c1": {ID: "c1", Kind: model.DramaAssetKindCharacter, Name: "沈知夏", LockPrompt: "冷白肤，桃花眼，青色长衫"},
	}
	shot := model.DramaShot{
		SpeakerAssetID: "c1", CharacterAssetIDs: []string{"c1"}, DialogueMode: "onscreen",
		Dialogue: "你终于肯来了", DialogueStartSec: 0.4, VisualPrompt: "她抬眼望向门口", EndState: "手按在门框上",
		KeyframeStorageKey: "kf-key", DurationSec: 6,
	}
	// Kling mixed 模式下首帧走独立 keyframes 字段，imgRefs 仅对应 input_reference。
	refs := []dramaRefEntry{{StorageKey: "c1-key", Role: "外貌与服装", Name: "沈知夏"}}
	got := compileDramaVideoPrompt(model.DramaProject{StylePrompt: "国漫厚涂"}, shot, "kling-4.0", assets, refs, nil, 6, true)
	if strings.Contains(got, "@Image") {
		t.Fatalf("Kling 参考标签必须小写 @imageN 才能被上游识别: %s", got)
	}
	if !strings.Contains(got, "@image1") || !strings.Contains(got, "沈知夏") {
		t.Fatalf("缺少 @image1 与角色绑定: %s", got)
	}
	if !strings.Contains(got, "不切") && !strings.Contains(strings.ToLower(got), "no internal cuts") {
		t.Fatalf("Kling 必须显式禁止镜头内部自动切镜: %s", got)
	}
	if !strings.Contains(got, "你终于肯来了") || !strings.Contains(strings.ToLower(got), "no background music") {
		t.Fatalf("缺少逐字台词或无配乐约束: %s", got)
	}
}

func TestDramaUpgradeSeedanceBudgetAndNoBGM(t *testing.T) {
	shot := model.DramaShot{
		Dialogue: "这笔账，我今天一定跟你算清楚。", DialogueMode: "onscreen", DialogueStartSec: 0.3,
		VisualPrompt: "他缓缓抬起右手，指节因为用力而发白，殿外暴雨敲打石阶，积水倒映着摇晃的烛火，远处传来沉闷雷声，他向前迈出一步，靴底碾碎地上的落叶，空气仿佛在这一刻凝固下来，所有人都屏住了呼吸",
		LightingNote: "雨夜冷蓝顶光，烛光暖橙补面", CameraMove: "近景平视缓推",
	}
	got := compileDramaVideoPrompt(model.DramaProject{StylePrompt: "国漫厚涂，电影感"}, shot, "seedance-2.0", nil, nil, nil, 6, true)
	if utf8.RuneCountInString(got) > 500 {
		t.Fatalf("Seedance 2.0 提示词超长 (%d): %s", utf8.RuneCountInString(got), got)
	}
	if strings.ContainsAny(got, "【】") {
		t.Fatalf("Seedance 提示词不应包含方头括号字幕标记: %s", got)
	}
	if !strings.Contains(got, "无背景音乐") || !strings.Contains(got, shot.Dialogue) {
		t.Fatalf("缺少无背景音乐约束或逐字台词: %s", got)
	}
	last, _ := utf8.DecodeLastRuneInString(got)
	if !strings.ContainsRune("。！？！”}", last) {
		t.Fatalf("提示词末尾截断在半句话中（尾字 %q）: %s", last, got)
	}
}

func TestDramaUpgradeStylePresetSpecificity(t *testing.T) {
	found := false
	for _, p := range dramaStylePresets {
		if p.Key == "guoman" {
			found = true
			if !strings.Contains(p.StylePrompt, "瞳孔") || (!strings.Contains(p.StylePrompt, "线稿") && !strings.Contains(p.StylePrompt, "线条") && !strings.Contains(p.StylePrompt, "笔触")) {
				t.Fatalf("国漫画风预设缺少线稿/笔触与瞳孔高光几何锁定: %s", p.StylePrompt)
			}
		}
	}
	if !found {
		t.Fatal("缺少 guoman 画风预设")
	}
}

func TestDramaUpgradeAssetPromptNoSheetGrid(t *testing.T) {
	p := compileDramaAssetImagePrompt(model.DramaProject{StylePrompt: "国漫风"}, model.DramaAsset{
		Kind: model.DramaAssetKindCharacter, Name: "沈知夏", LockPrompt: "桃花眼，黑发高马尾，青色交领长衫",
	})
	if !strings.Contains(p, "单人单幅") {
		t.Fatalf("角色定妆母图必须声明单人单幅，防止三视图设定板被当参考图后产生分身/分屏: %s", p)
	}
	if !strings.Contains(p, "瞳") {
		t.Fatalf("角色定妆母图必须锁定瞳色与瞳孔高光特征: %s", p)
	}
}

func TestDramaUpgradeVideoReferencePlanMatchesPromptIndex(t *testing.T) {
	assets := map[string]model.DramaAsset{
		"c1":  {ID: "c1", Kind: model.DramaAssetKindCharacter, Name: "沈知夏", ImageStorageKey: "c1-img"},
		"c2":  {ID: "c2", Kind: model.DramaAssetKindCharacter, Name: "顾长风", ImageStorageKey: "c2-img"},
		"sc1": {ID: "sc1", Kind: model.DramaAssetKindScene, Name: "青石长街", ImageStorageKey: "sc1-img"},
	}
	baseShot := model.DramaShot{
		KeyframeStorageKey: "kf-1", CharacterAssetIDs: []string{"c1", "c2"}, SceneAssetID: "sc1",
		SpeakerAssetID: "c1", DialogueMode: "onscreen", Dialogue: "站住！", DialogueStartSec: 0.4, DurationSec: 4,
	}

	// 1) Kling mixed 分离首帧：keyframes 字段只拿首帧，imgRefs 只有素材图，提示词里 @image1 必须对应素材第 1 张而非首帧。
	kfFiles, imgRefs := planDramaVideoReferences(baseShot, assets, "mixed", true, 4, 0)
	if len(kfFiles) != 1 || kfFiles[0] != "kf-1" {
		t.Fatalf("分离首帧时 keyframeFiles 错误: %#v", kfFiles)
	}
	for _, r := range imgRefs {
		if r.StorageKey == "kf-1" {
			t.Fatalf("分离首帧时 imgRefs 不应再包含首帧（否则 @image1 编号错位）: %#v", imgRefs)
		}
	}
	pSep := compileDramaVideoPromptWithOptions(model.DramaProject{}, baseShot, "kling-4.0", assets, imgRefs, nil, 5, true, dramaVideoPromptOptions{KeyframeSeparate: true})
	firstImgTag := -1
	for i := range imgRefs {
		tag := fmt.Sprintf("@image%d", i+1)
		if !strings.Contains(pSep, tag) {
			t.Fatalf("分离模式下提示词缺少 %s（对应第 %d 张 input_reference）: %s", tag, i+1, pSep)
		}
		if firstImgTag < 0 && strings.Contains(pSep, tag) {
			firstImgTag = i + 1
		}
	}
	if len(imgRefs) > 0 && firstImgTag != 1 {
		t.Fatalf("分离模式首张 input_reference 应对应 @image1，实际 %d", firstImgTag)
	}

	// 2) 非分离 asset 模式（如自定义渠道回落、Seedance/Muse）：首帧必须在 imgRefs[0]，与提示词首图引用一致。
	kfFiles2, imgRefs2 := planDramaVideoReferences(baseShot, assets, "asset", false, 4, 0)
	if len(kfFiles2) != 0 || len(imgRefs2) == 0 || imgRefs2[0].StorageKey != "kf-1" || imgRefs2[0].Kind != "keyframe" {
		t.Fatalf("asset 模式首帧必须位于 imgRefs[0]: %#v %#v", kfFiles2, imgRefs2)
	}
	pSeed := compileDramaVideoPrompt(model.DramaProject{}, baseShot, "seedance-2.0", assets, imgRefs2, nil, 5, true)
	if !strings.Contains(pSeed, "@图片1") || strings.Contains(pSeed, "@图片5") && len(imgRefs2) < 5 {
		t.Fatalf("Seedance 图片提及应与 imgRefs 1:1: %s", pSeed)
	}

	// 3) 纯 frame 模式只传帧图，严禁塞入角色/场景参考图。
	_, imgFrame := planDramaVideoReferences(baseShot, assets, "frame", false, 4, 0)
	if len(imgFrame) != 1 || imgFrame[0].StorageKey != "kf-1" {
		t.Fatalf("frame 模式只能传首帧: %#v", imgFrame)
	}
}

func TestDramaUpgradeCloseShotExcludesSceneAnchor(t *testing.T) {
	assets := map[string]model.DramaAsset{
		"c1":  {ID: "c1", Kind: model.DramaAssetKindCharacter, Name: "沈知夏", ImageStorageKey: "c1-img"},
		"sc1": {ID: "sc1", Kind: model.DramaAssetKindScene, Name: "大殿全景", ImageStorageKey: "sc1-img"},
	}
	shot := model.DramaShot{ShotSize: "特写", CharacterAssetIDs: []string{"c1"}, SceneAssetID: "sc1"}
	refs := selectDramaKeyframeImageRefs(shot, assets, 4)
	for _, r := range refs {
		if r.Kind == "scene" || r.StorageKey == "sc1-img" {
			t.Fatalf("特写/近景首帧挂全景场景参考会把景别拉远并混入全景构图，必须排除: %#v", refs)
		}
	}
	// 景别跨镜归一化与空景别兜底
	if dramaNormalizeShotSize("近景特写") == "" || dramaEffectiveShotSize(model.DramaShot{}) == "" {
		t.Fatal("景别归一化不应返回空")
	}
}

func TestDramaUpgradeDurationPlanAndModelTierDecoupled(t *testing.T) {
	// 15 字台词需约 0.4 + 15/4.6 + 0.3 ≈ 3.96 秒，规划成片秒数被抬到 4 且不超过 fast 上限 7。
	planned := dramaPlannedShotDuration(2, "你今日必须给我一个交代清楚", 0.4, "fast")
	if planned < 4 || planned > 7 {
		t.Fatalf("规划成片秒数应按语速抬升但受 fast 上限约束: %d", planned)
	}
	// 请求模型秒数向上吸附到支持档位（如 5/10 档应选 5 或 10 中满足规划与台词的档），规划值本身不被改写。
	got := dramaModelSecondsForShot(model.ModelDefinition{Durations: []int{5, 10}}, true, 4, "短句", 0.3)
	if got != 5 {
		t.Fatalf("模型档位 {5,10} 规划 4 秒应向上取 5 秒，实际 %d", got)
	}
	gotLong := dramaModelSecondsForShot(model.ModelDefinition{Durations: []int{5, 10}}, true, 6, "", 0)
	if gotLong != 10 {
		t.Fatalf("规划 6 秒在 {5,10} 档位应拍 10 秒原片再裁，实际 %d", gotLong)
	}
}

func TestDramaUpgradeRepairNoteNeverPollutesDialogue(t *testing.T) {
	raw := "返工修正（运镜问题）：人物站位偏左，背景突然变成了现代高楼。请把台词改成：“你根本不是沈家的人”"
	note := dramaVisualOnlyRepairNote(raw)
	if strings.Contains(note, "你根本不是沈家的人") || strings.Contains(note, "台词改成") {
		t.Fatalf("返工修正说明不能把改写后的台词带进去（会被原样念出或印成字幕）: %s", note)
	}
	if !strings.Contains(note, "现代高楼") && note == "" {
		t.Fatalf("视觉修正要点被误删为空: %s", note)
	}
	// 修复指令接入编译后，原始台词仍只有一处完整逐字台词
	s := model.DramaShot{SpeakerAssetID: "c1", CharacterAssetIDs: []string{"c1"}, DialogueMode: "onscreen", Dialogue: "我偏要试试", DialogueStartSec: 0.3, VisualPrompt: "他握拳上前", DurationSec: 4}
	p := compileDramaVideoPromptWithOptions(model.DramaProject{}, s, "seedance-2.0", nil, nil, nil, 5, true, dramaVideoPromptOptions{RepairNote: note})
	if !strings.Contains(p, "我偏要试试") || strings.Contains(p, "你根本不是沈家的人") {
		t.Fatalf("附加返工说明后原台词应完整保留且不被篡改: %s", p)
	}
}
