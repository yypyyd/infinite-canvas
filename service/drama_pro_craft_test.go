package service

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/yypyyd/infinite-canvas/model"
)

func TestDramaProVisualLockCleaning(t *testing.T) {
	luDesc := "身份与定位：主角 / 黑风岭猎户、青霜剑阁杂役；性格反差与核心作用：沉默寡言、死犟务实、不知风雅为何物；手持连刃都没开的钝铁短矛，凭一招“野猪突刺”破尽万法。；人物弧光：从只为给瘸腿叔父换暖阳丹的底层泥腿子，一路撞穿宗门规矩、妖域骨墙与仙庭宿命，重开人族破笼之路。"
	if dramaHasVisualDetails(luDesc) {
		t.Fatalf("文学人设不应被判为有效视觉锁词: %s", luDesc)
	}
	cleanedLu := dramaCleanVisualLock(luDesc, model.DramaAssetKindCharacter, luDesc)
	for _, bad := range []string{"性格反差", "人物弧光", "身份与定位"} {
		if strings.Contains(cleanedLu, bad) {
			t.Fatalf("清洗后仍含文学标签 %s: %s", bad, cleanedLu)
		}
	}
	zhouLock := "约二十岁青年男子，窄长脸，细挑眉，眼尾上扬，薄唇，乌黑长发束高髻，青玉发冠，靛青色暗纹绸缎交领剑袍，银灰滚边，黑色皮革束腰，腰悬佩剑。"
	if got := dramaCleanVisualLock(zhouLock, model.DramaAssetKindCharacter, ""); got != zhouLock {
		t.Fatalf("有效外观锁词被误删: %s -> %s", zhouLock, got)
	}
	propLock := "全长约四尺的粗重短矛，暗灰色实心铁质矛头，狭长三角形钝头，边缘圆厚未开刃，表面密布细小锤痕与褐色锈斑，深褐色硬木矛杆，后段缠绕磨旧的灰黑麻绳。"
	cleanedProp := dramaCleanVisualLock(propLock, model.DramaAssetKindProp, "")
	if !strings.Contains(cleanedProp, "未开刃") || !strings.Contains(cleanedProp, "麻绳") {
		t.Fatalf("道具钝头/麻绳形态被截断丢失: %s", cleanedProp)
	}
	if !dramaIsGroupAsset(model.DramaAsset{Kind: model.DramaAssetKindCharacter, Name: "灰狼群", LockPrompt: "四足自然动物/野兽，绝不拟人化、不穿人类衣物。三头成年山地灰狼，居中狼王体型最大，浅灰厚毛，颈部银白长毛，额头深灰纵纹，琥珀色眼睛；另外两头体型略小，深灰短毛，尖耳，黑色背脊，蓬松长尾。"}) {
		t.Fatal("灰狼群未被识别为群体资产")
	}
	profWolf := dramaInferVoiceProfile(model.DramaAsset{Kind: model.DramaAssetKindCharacter, Name: "独牙老野猪", LockPrompt: "四足自然动物/野兽，绝不拟人化、不穿人类衣物。成年雄性野猪，肩背高耸，躯干粗壮，灰黑硬鬃密集竖立，宽厚长吻，右侧一根粗长弯曲獠牙，左侧獠牙残缺，短耳，粗短四肢，黑褐色分趾蹄。"})
	if profWolf.Human {
		t.Fatal("四足动物被误判为人声角色")
	}
	profSu := dramaInferVoiceProfile(model.DramaAsset{Kind: model.DramaAssetKindCharacter, Name: "苏窈", Description: "身份与定位：落魄阵道天才 / 女主兼搭档；性格反差与核心作用：精明爱财、语速极快、凡事讲究算计与性价比，最受不了莽夫，却偏偏绑定了全天下最大的莽夫。；人物弧光：从想利用陆莽当打手，到成为他最信任的“后勤与导航”——她负责算准墙哪块最薄，陆莽负责撞穿。"})
	if profSu.Gender != "female" {
		t.Fatalf("苏窈性别推断错误: %+v", profSu)
	}
	propPrompt := compileDramaAssetImagePrompt(model.DramaProject{}, model.DramaAsset{Kind: model.DramaAssetKindProp, Name: "钝铁短矛", LockPrompt: propLock})
	for _, want := range []string{"未开刃", "麻绳"} {
		if !strings.Contains(propPrompt, want) {
			t.Fatalf("道具母图提示词丢失 %q: %s", want, propPrompt)
		}
	}
}

func TestDramaProVoiceCasting(t *testing.T) {
	maleVoices := map[string]bool{"alloy": true, "echo": true, "onyx": true, "fable": true}
	input := []model.DramaAsset{
		{ID: "su", Name: "苏窈", Kind: model.DramaAssetKindCharacter, Description: "身份与定位：落魄阵道天才 / 女主兼搭档；性格反差与核心作用：精明爱财、语速极快、凡事讲究算计与性价比，最受不了莽夫，却偏偏绑定了全天下最大的莽夫。；人物弧光：从想利用陆莽当打手，到成为他最信任的“后勤与导航”——她负责算准墙哪块最薄，陆莽负责撞穿。", VoiceID: ""},
		{ID: "f2", Name: "林青鸢", Kind: model.DramaAssetKindCharacter, Description: "年轻女子，青衣长发", VoiceID: "onyx"},
		{ID: "locked", Name: "女主师尊", Kind: model.DramaAssetKindCharacter, Description: "冷艳女修", VoiceID: "shimmer", Locked: true},
		{ID: "scene", Name: "杂役院", Kind: model.DramaAssetKindScene, VoiceID: "alloy"},
		{ID: "boar", Name: "独牙老野猪", Kind: model.DramaAssetKindCharacter, LockPrompt: "四足自然动物/野兽，绝不拟人化、不穿人类衣物。成年雄性野猪，肩背高耸，躯干粗壮，灰黑硬鬃密集竖立，宽厚长吻，右侧一根粗长弯曲獠牙，左侧獠牙残缺，短耳，粗短四肢，黑褐色分趾蹄。"},
	}
	names := []string{"陆莽", "沈清河", "周齐", "赵德发", "孟苍", "陈玄", "韩立", "顾长风"}
	for i, n := range names {
		input = append(input, model.DramaAsset{ID: fmt.Sprintf("m%d", i), Name: n, Kind: model.DramaAssetKindCharacter, Description: "青年男子，束发", VoiceID: "alloy"})
	}
	out := applyDramaVoiceCastToSlice(input, "alloy")
	if out[0].VoiceID == "" || maleVoices[out[0].VoiceID] {
		t.Fatalf("苏窈女声分配到了男声或未分配: %q", out[0].VoiceID)
	}
	if maleVoices[out[1].VoiceID] {
		t.Fatalf("女角色误配男声未被纠正: %q", out[1].VoiceID)
	}
	if out[2].VoiceID != "shimmer" {
		t.Fatalf("Locked 角色声线被改动: %q", out[2].VoiceID)
	}
	if out[3].VoiceID != "" {
		t.Fatalf("场景不应分配人声: %q", out[3].VoiceID)
	}
	if out[4].VoiceID != "" {
		t.Fatalf("动物不应强行分配人声: %q", out[4].VoiceID)
	}
	seen := map[string]bool{}
	for i := 5; i < len(out); i++ {
		v, sp, _, _ := dramaVoiceChoice(out[i], "alloy")
		key := fmt.Sprintf("%s/%.2f", v, sp)
		if seen[key] {
			t.Fatalf("第 %d 个男角色声线与语速组合重复: %s", i, key)
		}
		seen[key] = true
	}
}

func TestDramaProPromptSanitizationOnRealEpisode(t *testing.T) {
	s6vp := "以陆莽夹矛的姿势匹配切入三日后晴昼的丙字台。秋试铜锣骤响，画外执事清晰报幕：“外门秋试，杂役陆莽对沈清河！”报幕结束后观武席爆发短促欢呼。右侧沈清河从容抬起流云剑，平指陆莽胸前，微扬下巴开口劝降。左侧陆莽双脚扎稳，双手横握矛杆，无声迎视剑锋。"
	gotVP := stripDramaSpeechQuotes(s6vp)
	if strings.Contains(gotVP, "外门秋试") || strings.ContainsAny(gotVP, "“”") {
		t.Fatalf("视觉提示词仍残留执事台词引号或半句引号: %s", gotVP)
	}
	if !strings.Contains(gotVP, "沈清河") {
		t.Fatalf("清洗误删画面主体动作: %s", gotVP)
	}
	moveName := stripDramaSpeechQuotes("陆莽沉腰跨步使出“野猪突刺”")
	if !strings.Contains(moveName, "野猪突刺") {
		t.Fatalf("招式名引号被误删: %s", moveName)
	}
	cm1 := cleanDramaCameraMoveText("竖屏低机位中全景，轻微仰跟")
	cm2 := cleanDramaCameraMoveText("猛切贴地中全景，沿冲撞方向短促跟拍")
	cm10 := cleanDramaCameraMoveText("竖屏低机位从陆莽后脚急推，随碎石迸裂迅速抬升，侧向跟进冲撞，最后急切沈清河眼部特写。")
	if cm1 != "轻微仰跟" {
		t.Fatalf("镜1运镜清洗不符预期: %q", cm1)
	}
	for _, pair := range []string{cm2, cm10} {
		if strings.Contains(pair, "猛切") || strings.Contains(pair, "切") {
			t.Fatalf("运镜仍含切镜词: %q", pair)
		}
	}
	if strings.Contains(cm10, "特写") {
		t.Fatalf("镜10运镜仍含结尾急切特写: %q", cm10)
	}
}

func TestDramaProPlanRepairAndMissingLineRestore(t *testing.T) {
	realScript := "【场景：青霜剑阁杂役院·黎明薄霜】\n白衣剑修凌空挽花。猛切泥地，陆莽夹矛猛撞，老槐树剧颤！\n[陆莽·旁白]：“我这杂役得靠跟猪学的这招，赢下秋试救叔父。”\n霜叶落满肩头。陆莽拔出陷进树坑的钝矛。\n[陆莽·旁白]：“进山三年，我连引气都费劲。”\n[周齐]：“哟，野猪大侠又练上野猪突刺了？”\n\n【场景：黑风岭绝壁下·昔年白昼大雪】\n[陆莽·旁白]：“那年打猎，我亲眼见过一头独牙老野猪。”\n群狼扑咬，老野猪背上挂着两头狼，四蹄刨开冻土，迎头撞飞狼王！松树应声折断。\n\n【场景：杂役院老槐树·黎明薄霜】\n周齐隔着篱笆，拿剑鞘敲醒陆莽。\n[周齐]：“三天后秋试再输，你就得滚出山门！”\n[周齐]：“领不到暖阳丹，你那瘸腿叔父拿啥过冬？”\n陆莽盯住他腰间的剑。\n[陆莽]：“能撞碎就行。”\n陆莽沉肩起势，泥水一震。周齐吓退半步，笑声戛然而止。\n\n【场景：演武场丙字台·三日后晴昼】\n[执事]：“外门秋试，杂役陆莽对沈清河！”\n[沈清河]：“现在认输，还能少挨几剑。”\n[陆莽]：“这颗丹我得拿。打吧！”\n流云剑绕身疾走，陆莽连挡三矛全落空，左臂、右肋接连洇红。\n[孟苍]：“这杂役，十招之内必败。”\n沈清河折身一剑直刺胸口！\n[陆莽·旁白]：“不挡了！他肯贴近，我就撞得着！”\n陆莽沉膝弓背，钝矛夹肋，人矛一线。\n一脚蹬下，三寸青石轰然迸裂！陆莽迎着剑尖暴冲，沈清河瞳孔骤缩！\n[沈清河]：“你不要命了？！”"
	charNames := strings.Split("陆莽|陆老瘸|孟苍（白须长老）|苏窈|沈清河|大黑|周齐|孙文远|胡老三|赵德发|独牙老野猪|灰狼群|执事", "|")
	known := map[string]bool{}
	assets := map[string]model.DramaAsset{}
	for _, n := range charNames {
		known[n] = true
		assets["id-"+n] = model.DramaAsset{ID: "id-" + n, Name: n, Kind: model.DramaAssetKindCharacter}
	}
	var plan dramaScriptPlan
	plan.Shots = []dramaScriptShot{
		{SceneName: "", DurationSec: 6, Dialogue: "他们练剑。我这招，是跟一头猪学的。", DialogueMode: "voiceover", SpeakerName: "陆莽", CharacterNames: strings.Split("沈清河", "|"), PropNames: strings.Split("流云剑", "|"), ShotSize: "", KeyframePrompt: "九比十六竖幅国漫画面，院墙上方白衣沈清河凌空展袖，右手流云剑斜举，背后青瓦飞檐覆霜，冷青天光映亮剑锋。", VisualPrompt: "沈清河凌空旋腕挽出一朵银亮剑花，白袍衣摆随身舒展，剑穗划出优雅弧线，收势剑尖向下。剑鸣清越，衣袂猎猎，全程闭口不语。", CameraMove: "竖屏低机位中全景，轻微仰跟", LightingNote: "黎明薄霜阴晴间隙，冷青天光为主，浅金晨光勾边", ContinueFromPrev: false, DialogueStartSec: 0},
		{SceneName: "", DurationSec: 9, Dialogue: "进山三年，我连引气都费劲。可我得赢下秋试，给叔父换药。", DialogueMode: "voiceover", SpeakerName: "陆莽", CharacterNames: strings.Split("陆莽", "|"), PropNames: strings.Split("钝铁短矛", "|"), ShotSize: "", KeyframePrompt: "竖幅低机位，陆莽居左俯身压肩，双脚陷进泥坑，钝铁短矛紧夹右肋，矛尖正对右侧老槐树密布凹坑的粗糙树干。", VisualPrompt: "陆莽猛蹬泥地，夹矛直撞槐树，闷响震得枝干剧颤，木屑与霜叶扑落肩头。他咬紧牙关拔出陷进树坑的钝矛，粗重呼吸混着落叶沙响，始终闭口。", CameraMove: "猛切贴地中全景，沿冲撞方向短促跟拍", LightingNote: "黎明薄霜阴晴间隙，冷青天光为主，浅金晨光勾边", ContinueFromPrev: false, DialogueStartSec: 0},
		{SceneName: "", DurationSec: 10, Dialogue: "那年打猎，我见过一头独牙老野猪。背上挂着两头狼，照样撞飞了狼王！", DialogueMode: "voiceover", SpeakerName: "陆莽", CharacterNames: strings.Split("独牙老野猪|灰狼群", "|"), PropNames: nil, ShotSize: "", KeyframePrompt: "雪谷竖幅侧视，独牙老野猪低头伏在画面左下，两头深灰狼攀附肩背，浅灰狼王堵住右前方去路，背后老松覆满积雪。", VisualPrompt: "两头灰狼紧咬厚鬃不放，老野猪四蹄刨开冻土，压低独牙迎头猛撞，狼王腾空撞折老松，背上灰狼被惯性甩落。风雪呼啸，松木爆裂，积雪轰然倾泻。", CameraMove: "雪谷侧面中全景，贴随野猪直线冲锋", LightingNote: "昔年白昼大雪，阴云冷白漫射光，雪地反射青光", ContinueFromPrev: false, DialogueStartSec: 0},
		{SceneName: "", DurationSec: 14, Dialogue: "哟，野猪大侠又练上野猪突刺了？三天后秋试再输，你就得滚出山门！领不到暖阳丹，你那瘸腿叔父拿啥过冬？", DialogueMode: "onscreen", SpeakerName: "周齐", CharacterNames: strings.Split("周齐|陆莽", "|"), PropNames: strings.Split("钝铁短矛", "|"), ShotSize: "", KeyframePrompt: "黎明老槐树旁，陆莽肩头覆满霜叶，右手垂握钝铁短矛立于左侧泥坑旁，周齐在右侧半人高的木篱笆外俯身，两人相距约两步，周齐右手扶着腰间佩剑的剑鞘，薄唇挂着讥笑。", VisualPrompt: "从雪谷断松的爆裂声切回杂役院剑鞘敲击木栏的笃响。周齐隔着篱笆用剑鞘轻敲木栏，唤回陆莽的思绪，挑眉讥讽他的野猪突刺，随即拿逐出山门和叔父断药羞辱他。周齐将剑鞘放回腰侧，提到叔父时故意拖长尾音。陆莽沉默侧目，视线落向周齐腰间的佩剑，握矛的指节逐渐发白。", CameraMove: "篱笆内侧双人中景，缓慢推近周齐", LightingNote: "黎明薄霜阴晴间隙，冷青天光为主，浅金晨光勾边", ContinueFromPrev: false, DialogueStartSec: 0},
		{SceneName: "", DurationSec: 7, Dialogue: "能撞碎就行。", DialogueMode: "onscreen", SpeakerName: "陆莽", CharacterNames: strings.Split("陆莽|周齐", "|"), PropNames: strings.Split("钝铁短矛", "|"), ShotSize: "", KeyframePrompt: "陆莽在左侧树前泥坑旁，肩头覆着霜叶，右手垂握钝铁短矛，目光紧盯右侧周齐腰间佩剑；周齐隔着半人高木篱笆俯身冷笑，右手扶着腰侧剑鞘，两人相距约两步。", VisualPrompt: "陆莽盯着周齐腰间佩剑，平静说完，右腕翻矛夹进右肋下，双膝微屈，沉肩压背，脚底泥水猛地一震。周齐的笑声戛然而止，笑容僵住，本能后撤半步，腰间剑鞘磕响篱笆，院中骤静。", CameraMove: "院内侧向双人中景，低机位固定构图", LightingNote: "黎明薄霜阴晴间隙，冷青天光为主，浅金晨光勾边", ContinueFromPrev: false, DialogueStartSec: 0},
		{SceneName: "", DurationSec: 10, Dialogue: "现在认输，还能少挨几剑。", DialogueMode: "onscreen", SpeakerName: "沈清河", CharacterNames: strings.Split("沈清河|陆莽", "|"), PropNames: strings.Split("流云剑|钝铁短矛", "|"), ShotSize: "", KeyframePrompt: "竖幅青石丙字台，陆莽居左双手握钝铁短矛，白衣沈清河居右握流云剑，两人相距三步，雕纹石柱与阶梯观武席环绕。", VisualPrompt: "以陆莽夹矛的姿势匹配切入三日后晴昼的丙字台。秋试铜锣骤响，画外执事清晰报幕：“外门秋试，杂役陆莽对沈清河！”报幕结束后观武席爆发短促欢呼。右侧沈清河从容抬起流云剑，平指陆莽胸前，微扬下巴开口劝降。左侧陆莽双脚扎稳，双手横握矛杆，无声迎视剑锋。", CameraMove: "丙字台侧面中全景，平稳向前推进", LightingNote: "三日后晴昼，左上方暖白日光，青石冷灰反光", ContinueFromPrev: false, DialogueStartSec: 5},
		{SceneName: "", DurationSec: 10, Dialogue: "我叔父等着这颗暖阳丹。打吧！", DialogueMode: "onscreen", SpeakerName: "陆莽", CharacterNames: strings.Split("陆莽|沈清河", "|"), PropNames: strings.Split("钝铁短矛|流云剑", "|"), ShotSize: "", KeyframePrompt: "陆莽在画面左侧双脚扎稳，双手横握钝铁短矛，眉骨下目光坚定；右侧沈清河右手平举流云剑，剑尖直指陆莽胸口，两人相距三步，脚下青石接缝清晰可见。", VisualPrompt: "陆莽迎着剑锋说完拒降的话，沈清河随即踏步欺近，流云剑绕开矛杆连续变向。陆莽仓促横挡三次全落空，剑锋接连划破左臂、右肋，左袖与右肋衣料相继洇红。他踉跄退至左侧石缝旁，重新双手横矛护身。沈清河在右侧顺势收剑至腰际，白衣翻卷，两人相距两步。", CameraMove: "陆莽正侧方中景，沿擂台横向跟拍", LightingNote: "三日后晴昼，左上方暖白日光，青石冷灰反光", ContinueFromPrev: false, DialogueStartSec: 0},
		{SceneName: "", DurationSec: 6, Dialogue: "这杂役，连流云剑的影子都摸不着。十招之内必败。", DialogueMode: "voiceover", SpeakerName: "孟苍（白须长老）", CharacterNames: strings.Split("陆莽|沈清河", "|"), PropNames: strings.Split("钝铁短矛|流云剑", "|"), ShotSize: "", KeyframePrompt: "陆莽退至左侧青石接缝处，左袖右肋洇红，双手横矛护身，右侧沈清河白衣翻卷，流云剑横于腰际，两人相隔两步。", VisualPrompt: "高台传来孟苍笃定的断言。沈清河拧腰折身，收剑蓄势直刺陆莽胸口。陆莽手中横矛反而缓缓下沉，眼神死死锁住来剑，两人均不开口。", CameraMove: "延续台侧中景，缓推压缩交锋距离", LightingNote: "三日后晴昼，左上方暖白日光，青石冷灰反光", ContinueFromPrev: true, DialogueStartSec: 0},
		{SceneName: "", DurationSec: 7, Dialogue: "不挡了！他肯贴近，我就撞得着！", DialogueMode: "voiceover", SpeakerName: "陆莽", CharacterNames: strings.Split("陆莽|沈清河", "|"), PropNames: strings.Split("钝铁短矛|流云剑", "|"), ShotSize: "", KeyframePrompt: "陆莽在左侧青石缝旁微屈双膝，左袖与右肋衣料洇红，双手握住已下沉至胸腹前的钝铁短矛，目光锁住来剑；右侧沈清河折身前探，白袖包裹的右臂伸出，银亮剑尖距陆莽胸口约一尺。", VisualPrompt: "来剑以高速慢放逼近，陆莽闭口凝视剑锋，彻底撤去横挡，沉膝弓背将矛杆夹死右肋，肩背与矛尖压成直线。心跳骤重，独白说完才绷紧后腿。", CameraMove: "贴近陆莽侧面中近景，轻微下压", LightingNote: "三日后晴昼，左上方暖白日光，青石冷灰反光", ContinueFromPrev: false, DialogueStartSec: 0},
		{SceneName: "", DurationSec: 7, Dialogue: "你不要命了？！", DialogueMode: "onscreen", SpeakerName: "沈清河", CharacterNames: strings.Split("沈清河|陆莽", "|"), PropNames: strings.Split("流云剑|钝铁短矛", "|"), ShotSize: "", KeyframePrompt: "陆莽居左沉膝弓背，左袖和右肋衣料洇红，右手紧握矛杆后段，左手扶住前段，钝铁短矛夹死右肋，人矛一线，后脚抵紧尚未碎裂的青石；右侧沈清河折身前探，右手持流云剑直刺，剑尖距陆莽胸口仅半尺。", VisualPrompt: "陆莽后脚轰然蹬下，三寸厚青石贯穿迸裂，裂纹向四周炸开，碎石腾空！恢复高速动作，他保持沉肩夹矛、人矛一线的姿势，迎着刺向胸口的剑尖直线暴冲。碰撞前瞬间转入极限慢动作，沈清河白袍被劲风掀起，瞳孔骤缩，惊恐喊出声。剑尖与胸口尚未接触便硬切黑，绝不提前展示胜负。", CameraMove: "竖屏低机位从陆莽后脚急推，随碎石迸裂迅速抬升，侧向跟进冲撞，最后急切沈清河眼部特写。", LightingNote: "三日后晴昼，左上方暖白日光，青石冷灰反光", ContinueFromPrev: false, DialogueStartSec: 4},
	}
	autoRepairDramaPlan(&plan, "standard")
	totalHan := 0
	for _, s := range plan.Shots {
		if strings.TrimSpace(s.Dialogue) != "" && s.DialogueMode != "voiceover" {
			if c := dramaHanOnlyCount(s.Dialogue); c > 24 {
				t.Fatalf("自动拆镜后单镜仍超载 %d 字: %s", c, s.Dialogue)
			}
		}
		totalHan += dramaHanOnlyCount(s.Dialogue)
	}
	if totalHan < 85 {
		t.Fatalf("拆镜后剧本台词汉字数异常减少: %d", totalHan)
	}
	beforeNotes := dramaMissingScriptNotes(realScript, &plan, 10)
	foundBefore := false
	for _, n := range beforeNotes {
		if strings.Contains(n, "外门秋试") {
			foundBefore = true
		}
	}
	if !foundBefore {
		t.Fatalf("修复前未检出执事报幕丢失，notes=%v", beforeNotes)
	}
	fillMissingDramaScriptLines(&plan, realScript, func(name string) bool { return known[name] }, "standard")
	restoredIdx := -1
	for i, s := range plan.Shots {
		if strings.Contains(dramaHanOnlyString(s.Dialogue), "外门秋试") {
			restoredIdx = i
			if s.DialogueMode == "onscreen" {
				// 出镜补镜必须把说话人放进 CharacterNames 以绑定参考图，且首帧提到他保持一致
				foundSpeaker := slices.Contains(s.CharacterNames, s.SpeakerName)
				if !foundSpeaker {
					t.Fatalf("出镜补镜未绑定说话人参考图角色: %+v", s)
				}
			} else if strings.Contains(s.KeyframePrompt, s.SpeakerName) {
				t.Fatalf("画外补镜不应把画外说话人写进首帧人物描述: %s", s.KeyframePrompt)
			}
		}
	}
	if restoredIdx < 0 {
		t.Fatalf("执事报幕台词未被自动补回")
	}
	for _, n := range dramaMissingScriptNotes(realScript, &plan, 10) {
		if strings.Contains(n, "外门秋试") {
			t.Fatalf("补回后仍报执事台词缺失: %s", n)
		}
	}
	if len(plan.Shots) > 28 {
		t.Fatalf("补镜后镜头数异常膨胀: %d", len(plan.Shots))
	}
}

func TestDramaProDialogueSegmentation(t *testing.T) {
	if got := dramaDialogueLines("首先呢就是这一轮全球金融动荡的表现。胜负作废，丹药没收！"); !slices.Equal(got, []string{"首先呢就是这一轮全球金融动荡的表现", "胜负作废", "丹药没收"}) {
		t.Fatalf("错误断句: %v", got)
	}
	for _, line := range []string{
		"我不过是一个黑风岭猎户家的杂役，凭什么不能站在这演武场中央与你们论一场剑道高低！",
		"赵德发眯起眼冷笑道三招之内你若不退这枚暖阳丹便再与你无半点干系听清楚了吗",
	} {
		for _, seg := range dramaDialogueLines(line) {
			if r := []rune(seg); len(r) == 0 || len(r) > 18 {
				t.Fatalf("分句长度不合格 (%d): %s", len(r), seg)
			}
		}
	}
}

func TestDramaProMotionTailEnd(t *testing.T) {
	const w, h, fps, dur = 36, 64, 15, 6
	pixels := w * h
	makeGray := func(tailMode string) []byte {
		frames := dur * fps
		buf := make([]byte, frames*pixels)
		for f := 0; f < frames; f++ {
			for j := 0; j < pixels; j++ {
				v := (j%41)*5 + 60
				if tailMode == "low" {
					buf[f*pixels+j] = byte((v + (f % 2)) % 255)
					continue
				}
				if f < 69 {
					buf[f*pixels+j] = byte((v + f*13 + (j%7)*11) % 220)
				} else if tailMode == "breath" {
					if j%2 == 0 {
						buf[f*pixels+j] = byte(60 + (f%4)*4)
					} else {
						buf[f*pixels+j] = byte((v + 68*13 + (j%7)*11) % 220)
					}
				}
			}
		}
		if tailMode == "freeze" {
			for f := 69; f < frames; f++ {
				copy(buf[f*pixels:(f+1)*pixels], buf[68*pixels:69*pixels])
			}
		}
		return buf
	}
	cutFreeze := dramaMotionTailEnd(makeGray("freeze"), w, h, fps)
	if cutFreeze < 4.4 || cutFreeze > 5.1 {
		t.Fatalf("冻帧尾巴切点异常: %v（期望 4.4–5.1s）", cutFreeze)
	}
	if cutBreath := dramaMotionTailEnd(makeGray("breath"), w, h, fps); cutBreath != 0 {
		t.Fatalf("末尾仍有微动不应判为死静罚站，却给出切点 %v", cutBreath)
	}
	if cutLow := dramaMotionTailEnd(makeGray("low"), w, h, fps); cutLow != 0 {
		t.Fatalf("全片低运动氛围片不应触发罚站裁切: %v", cutLow)
	}

	if clip := os.Getenv("DRAMA_REAL_CLIP"); clip != "" {
		if _, err := os.Stat(clip); err == nil {
			if _, err := exec.LookPath("ffmpeg"); err != nil {
				t.Skip("ffmpeg unavailable")
			}
			end := 6.0
			shot := model.DramaShot{ID: "real-shot1", DurationSec: 6, TrimAuto: true, Dialogue: "他们练剑。我这招，是跟一头猪学的。", TrimEndSec: &end}
			applyDramaMotionTailTrim(t.Context(), &shot, clip, 6.0)
			if shot.TrimEndSec == nil || *shot.TrimEndSec < 4.4 || *shot.TrimEndSec > 5.2 {
				v := -1.0
				if shot.TrimEndSec != nil {
					v = *shot.TrimEndSec
				}
				t.Fatalf("真实镜1死静尾段裁切点不在预期区间: %.2f", v)
			}
			t.Logf("真实镜1 TrimEndSec 裁切结果: %.2fs", *shot.TrimEndSec)
		}
	}
}

func TestDramaProCompiledPromptContracts(t *testing.T) {
	zhou := model.DramaAsset{ID: "zhou", Name: "周齐", Kind: model.DramaAssetKindCharacter, LockPrompt: "约二十岁青年男子，窄长脸，细挑眉，眼尾上扬，薄唇，乌黑长发束高髻，青玉发冠，靛青色暗纹绸缎交领剑袍，银灰滚边，黑色皮革束腰，腰悬佩剑。", ImageStorageKey: "img-zhou"}
	spear := model.DramaAsset{ID: "spear", Name: "钝铁短矛", Kind: model.DramaAssetKindProp, LockPrompt: "全长约四尺的粗重短矛，暗灰色实心铁质矛头，狭长三角形钝头，边缘圆厚未开刃，表面密布细小锤痕与褐色锈斑，深褐色硬木矛杆，后段缠绕磨旧的灰黑麻绳。", ImageStorageKey: "img-spear"}
	yard := model.DramaAsset{ID: "yard", Name: "青霜剑阁杂役院", Kind: model.DramaAssetKindScene, LockPrompt: "低矮灰砖院墙围合泥地院落，院中央粗壮老槐树", ImageStorageKey: "img-yard"}
	assets := map[string]model.DramaAsset{"zhou": zhou, "spear": spear, "yard": yard}
	shot := model.DramaShot{
		SceneAssetID: "yard", DurationSec: 6, ShotSize: "中全景",
		CharacterAssetIDs: []string{"zhou"}, PropAssetIDs: []string{"spear"},
		VisualPrompt: "以陆莽夹矛的姿势匹配切入三日后晴昼的丙字台。秋试铜锣骤响，画外执事清晰报幕：“外门秋试，杂役陆莽对沈清河！”报幕结束后观武席爆发短促欢呼。右侧沈清河从容抬起流云剑，平指陆莽胸前，微扬下巴开口劝降。左侧陆莽双脚扎稳，双手横握矛杆，无声迎视剑锋。", CameraMove: "竖屏低机位从陆莽后脚急推，随碎石迸裂迅速抬升，侧向跟进冲撞，最后急切沈清河眼部特写。",
		LightingNote: "黎明薄霜阴晴间隙，冷青天光为主，浅金晨光勾边", Dialogue: "他们练剑",
	}
	refs := []dramaRefEntry{
		{StorageKey: "kf-1", Kind: "keyframe", Role: "开场首帧"},
		{StorageKey: "img-zhou", Kind: "character", Name: "周齐", Role: "角色外观"},
	}
	p := compileDramaVideoPrompt(model.DramaProject{StylePrompt: "新国漫厚涂风"}, shot, "muse-video", assets, refs, nil, 6, false)
	for _, bad := range []string{"外门秋试", "猛切", "急切沈清河"} {
		if strings.Contains(p, bad) {
			t.Fatalf("视频提示词仍含污染词 %q:\n%s", bad, p)
		}
	}
	if !strings.Contains(p, "首帧") {
		t.Fatalf("视频提示词缺少首帧绑定指令:\n%s", p)
	}

	shot.VisualPrompt = stripDramaSpeechQuotes("以陆莽夹矛的姿势匹配切入三日后晴昼的丙字台。秋试铜锣骤响，画外执事清晰报幕：“外门秋试，杂役陆莽对沈清河！”报幕结束后观武席爆发短促欢呼。右侧沈清河从容抬起流云剑，平指陆莽胸前，微扬下巴开口劝降。左侧陆莽双脚扎稳，双手横握矛杆，无声迎视剑锋。")
	shot.Dialogue = ""
	shot.PropAssetIDs = []string{"spear"}
	kf := compileDramaKeyframePrompt(model.DramaProject{StylePrompt: "新国漫厚涂风"}, shot, assets, refs)
	for _, want := range []string{"黎明薄霜", "未开刃", "麻绳"} {
		if !strings.Contains(kf, want) {
			t.Fatalf("首帧提示词缺少 %q:\n%s", want, kf)
		}
	}
	for _, bad := range []string{"性格反差", "身份与定位", "外门秋试"} {
		if strings.Contains(kf, bad) {
			t.Fatalf("首帧提示词含污染词 %q:\n%s", bad, kf)
		}
	}
	if dir := os.Getenv("DRAMA_COMPARE_OUT"); dir != "" {
		_ = os.MkdirAll(dir, 0o755)
		_ = os.WriteFile(filepath.Join(dir, "shot6_new_video_prompt.txt"), []byte(p), 0o644)
		_ = os.WriteFile(filepath.Join(dir, "shot6_new_keyframe_prompt.txt"), []byte(kf), 0o644)
	}
}

func TestDramaProCameraAndDialogueStartPolish(t *testing.T) {
	if got := cleanDramaCameraMoveText("贴近陆莽侧面中近景，轻微下压"); got != "轻微下压" {
		t.Fatalf("下压运镜被误判为固定机位: %q", got)
	}
	if got := cleanDramaCameraMoveText("猛切贴地中全景，沿冲撞方向短促跟拍"); strings.Contains(got, "切") || strings.Contains(got, "中全景") || !strings.Contains(got, "跟拍") {
		t.Fatalf("猛切运镜未清洗干净: %q", got)
	}
	if got := cleanDramaCameraMoveText("院内侧向双人中景，低机位固定构图"); got != "固定机位" {
		t.Fatalf("固定构图未归一为固定机位: %q", got)
	}
	longMove := cleanDramaCameraMoveText("低角度环绕跟拍保持对峙张力，缓慢后拉")
	if strings.HasSuffix(longMove, "对峙") || longMove == "" {
		t.Fatalf("长运镜被硬截断断词: %q", longMove)
	}

	plan := &dramaScriptPlan{Shots: []dramaScriptShot{{
		SceneName:        "丙字台",
		CharacterNames:   []string{"沈清河", "陆莽"},
		SpeakerName:      "沈清河",
		DialogueMode:     "onscreen",
		ShotSize:         "中全景",
		CameraMove:       "丙字台侧面中全景，平稳向前推进",
		Dialogue:         "现在认输，还能少挨几剑。",
		DialogueStartSec: 5,
		DurationSec:      10,
		KeyframePrompt:   "竖幅青石丙字台，陆莽居左双手握钝铁短矛，白衣沈清河居右握流云剑。",
		VisualPrompt:     "以陆莽夹矛的姿势匹配切入三日后晴昼的丙字台。秋试铜锣骤响，画外执事清晰报幕：“外门秋试，杂役陆莽对沈清河！”报幕结束后观武席爆发短促欢呼。右侧沈清河从容抬起流云剑，平指陆莽胸前，微扬下巴开口劝降。剑尖与胸口尚未接触便硬切黑。",
	}}}
	autoRepairDramaPlan(plan, "fast")
	got := plan.Shots[0]
	if strings.Contains(got.VisualPrompt, "外门秋试") || strings.Contains(got.VisualPrompt, "硬切黑") || strings.Contains(got.VisualPrompt, "切入") {
		t.Fatalf("串声/剪辑指令未剥离: %q", got.VisualPrompt)
	}
	if strings.Count(got.VisualPrompt, "“") != strings.Count(got.VisualPrompt, "”") {
		t.Fatalf("出现半个引号: %q", got.VisualPrompt)
	}
	if got.DialogueStartSec > 1.2 {
		t.Fatalf("剥除执事报幕后开口延迟未收回: %.2f", got.DialogueStartSec)
	}
	if got.DurationSec > 8 {
		t.Fatalf("fast 节奏单镜时长超过上限: %d", got.DurationSec)
	}

	// 底层音色族去重：Locked 执事为 ash(=benjamin)，孙文远原 onyx(=benjamin) 必须换成别的音色族
	assets := []model.DramaAsset{
		{ID: "zs", Name: "执事", Kind: model.DramaAssetKindCharacter, Locked: true, VoiceID: "ash", VoiceInstructions: "三十五岁左右中年男声，吐字清楚"},
		{ID: "sw", Name: "孙文远", Kind: model.DramaAssetKindCharacter, VoiceID: "onyx", VoiceInstructions: "中老年男声，低沉偏干"},
		{ID: "sy", Name: "苏窈", Kind: model.DramaAssetKindCharacter, Description: "女主，落魄阵道天才少女", VoiceID: ""},
	}
	out := applyDramaVoiceCastToSlice(assets, "")
	fam0 := dramaCanonicalVoiceFamily(out[0].VoiceID)
	fam1 := dramaCanonicalVoiceFamily(out[1].VoiceID)
	if fam0 == fam1 {
		t.Fatalf("ash 与 onyx 同属 benjamin 底层音色不应分给不同角色: %s / %s", out[0].VoiceID, out[1].VoiceID)
	}
	if !dramaOpenAIVoiceIsFemale(out[2].VoiceID) {
		t.Fatalf("苏窈应配女声而非男声: %q", out[2].VoiceID)
	}
}

func TestDramaProDumpRealEpisodePlan(t *testing.T) {
	path := os.Getenv("DRAMA_AUDIT_JSON")
	if path == "" {
		t.Skip("no DRAMA_AUDIT_JSON")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Assets []model.DramaAsset `json:"assets"`
		Shots  []model.DramaShot  `json:"shots"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	assetsMap := map[string]model.DramaAsset{}
	assetList := append([]model.DramaAsset(nil), doc.Assets...)
	cast := applyDramaVoiceCastToSlice(assetList, "")
	for _, a := range cast {
		assetsMap[a.ID] = a
	}
	for i, s := range doc.Shots {
		t.Logf("=== 镜 %d ===", i+1)
		t.Logf("运镜清洗: %q -> %q", s.CameraMove, cleanDramaCameraMoveText(s.CameraMove))
		vp := stripDramaSpeechQuotes(dramaMoveCutBlack.ReplaceAllString(s.VisualPrompt, ""))
		t.Logf("画面清洗: %q", vp)
		if s.Dialogue != "" {
			t.Logf("台词(%s): %q 开口 %.2f 时长 %ds 汉字 %d", s.DialogueMode, s.Dialogue, s.DialogueStartSec, s.DurationSec, dramaHanOnlyCount(s.Dialogue))
		}
	}
}

func TestDramaProSplitDialoguePlanConsistency(t *testing.T) {
	origDialogue := "哟，野猪大侠又练上野猪突刺了？三天后秋试再输，你就得滚出山门！领不到暖阳丹，你那瘸腿叔父拿啥过冬？"
	p := dramaScriptPlan{Shots: []dramaScriptShot{{
		Title: "周齐羞辱", SpeakerName: "周齐", Dialogue: origDialogue, DialogueMode: "onscreen",
		DialogueStartSec: 0.2, DurationSec: 14, ShotSize: "中景", CameraAngle: "平视", CameraMove: "缓慢推近周齐",
		VisualPrompt:   "周齐隔着篱笆用剑鞘轻敲木栏，挑眉讥讽他的野猪突刺，随即拿逐出山门和叔父断药羞辱他，陆莽沉默侧目握矛的指节逐渐发白。",
		KeyframePrompt: "周齐站在右侧篱笆外手持剑鞘，陆莽在左侧握矛", EndState: "陆莽握矛指节发白", LightingNote: "黎明薄霜冷光。",
	}}}
	autoRepairDramaPlan(&p, "standard")
	if len(p.Shots) < 2 {
		t.Fatalf("43字超载台词应拆成至少2镜，实际 %d", len(p.Shots))
	}
	joinedAll := ""
	seenClauses := map[string]int{}
	for i, s := range p.Shots {
		joinedAll += strings.Map(func(r rune) rune {
			if unicode.Is(unicode.Han, r) {
				return r
			}
			return -1
		}, s.Dialogue)
		for _, bad := range []string{"？，", "!，", "!，", "。。", "！，"} {
			if strings.Contains(s.Dialogue, bad) {
				t.Fatalf("拆分后台词含异常拼接标点 %q: %s", bad, s.Dialogue)
			}
		}
		if s.DurationSec < 2 || s.DurationSec > 10 {
			t.Fatalf("拆镜后时长越界 %d: %+v", s.DurationSec, s)
		}
		if strings.Contains(s.VisualPrompt, "轻敲木栏") {
			seenClauses["轻敲木栏"]++
		}
		if i == 0 && s.VisualPrompt == p.Shots[1].VisualPrompt {
			t.Fatalf("拆镜后各段 VisualPrompt 不应完全相同: %s", s.VisualPrompt)
		}
	}
	wantHan := strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Han, r) {
			return r
		}
		return -1
	}, origDialogue)
	if joinedAll != wantHan {
		t.Fatalf("拆镜后拼接台词汉字应完整保持原顺序: got %q want %q", joinedAll, wantHan)
	}
	last := p.Shots[len(p.Shots)-1]
	if last.ContinueFromPrev {
		t.Fatalf("切近景拆镜后半段不能设 ContinueFromPrev=true（中景尾帧与近景首帧冲突）")
	}
	hasSpeakerClose := false
	for i, s := range p.Shots {
		if dramaNormalizeShotSize(s.ShotSize) == "近景" && (s.SpeakerName == "周齐" || s.Dialogue != "") {
			hasSpeakerClose = true
		}
		if i > 0 && !s.ContinueFromPrev && s.ShotSize == p.Shots[i-1].ShotSize {
			t.Fatalf("拆镜相邻镜头不应同景别直切: %d-%d 都是 %s", i-1, i, s.ShotSize)
		}
	}
	if !hasSpeakerClose {
		t.Fatalf("拆镜后应包含说话人近景以形成景别递进")
	}
	if last.Dialogue == "" || last.DialogueMode == "onscreen" && last.SpeakerName != "周齐" {
		t.Fatalf("拆镜末段应保留剩余台词或作为周齐 L-cut 画外音延续: %+v", last)
	}
	if seenClauses["轻敲木栏"] > 1 {
		t.Fatalf("起始动作「轻敲木栏」被多个拆镜重复表演")
	}
	vp := compileDramaVideoPrompt(model.DramaProject{AspectRatio: "9:16"}, model.DramaShot{ShotSize: "中景", CameraAngle: "", DurationSec: 5, LightingNote: "黎明薄霜冷光。"}, "muse-video", nil, nil, nil, 5, false)
	if strings.Contains(vp, "机位平视机位") || strings.Contains(vp, "。。") {
		t.Fatalf("视频提示词含重复机位或双句号: %s", vp)
	}
}

func TestDramaProVisualLockRejectsPlotFragments(t *testing.T) {
	shen := model.DramaAsset{Kind: model.DramaAssetKindCharacter, Name: "沈清河", LockPrompt: "身份与定位：昔日外门天骄 / 宿敌转挚友；性格反差与核心作用：原本极度自负、讲究衣袂飘飘的优雅剑客，被陆莽一矛撞碎佩剑和道心。；人物弧光：跌入谷底后弃繁就简练成快剑。"}
	dahei := model.DramaAsset{Kind: model.DramaAssetKindCharacter, Name: "大黑", LockPrompt: "身份与定位：独牙野猪后裔 / 战宠坐骑；性格反差与核心作用：脾气比陆莽还臭，不吃灵草只啃铁矿和灵石。"}
	meng := model.DramaAsset{Kind: model.DramaAssetKindCharacter, Name: "孟苍（白须长老）", LockPrompt: "身份与定位：青霜剑阁异类 / 护道人；性格反差与核心作用：表面仙风道骨爱喝茶，实则暴脾气老头。"}
	for _, a := range []model.DramaAsset{shen, dahei, meng} {
		anchor := dramaAssetVisualAnchor(a, 130)
		for _, bad := range []string{"撞碎", "道心", "灵草", "灵石", "剑阁", "异类", "护道", a.Name} {
			if strings.Contains(anchor, bad) {
				t.Fatalf("角色 %s 视觉锚点混入非外观片段 %q: %q", a.Name, bad, anchor)
			}
		}
		if anchor != "" {
			t.Fatalf("纯文学小传角色不应硬凑外貌锚点: %s -> %q", a.Name, anchor)
		}
	}
	// 纯器物名词兜底仍可保留（真视觉锚点不能被误伤）
	zh := dramaAssetVisualAnchor(model.DramaAsset{Kind: model.DramaAssetKindCharacter, Name: "老剑修", LockPrompt: "灰白短发束髻，深青旧布长袍，腰间挂旧铜剑柄"}, 120)
	if !strings.Contains(zh, "灰白短发") || !strings.Contains(zh, "深青旧布长袍") {
		t.Fatalf("有效外观锁词被误删: %q", zh)
	}
}

func TestDramaProVoiceCanonicalAndLockedFamily(t *testing.T) {
	assets := []model.DramaAsset{
		{ID: "l1", Name: "陆莽", Kind: model.DramaAssetKindCharacter, VoiceID: "alloy", Locked: true},
		{ID: "l2", Name: "陆老瘸", Kind: model.DramaAssetKindCharacter, VoiceID: "alloy", Locked: true},
		{ID: "u1", Name: "孙文远", Kind: model.DramaAssetKindCharacter, VoiceID: "ash"},
		{ID: "u2", Name: "胡老三", Kind: model.DramaAssetKindCharacter, VoiceID: "onyx"},
	}
	out := applyDramaVoiceCastToSlice(assets, "")
	_, sp1, _, _ := dramaVoiceChoice(out[0], "alloy")
	_, sp2, _, _ := dramaVoiceChoice(out[1], "alloy")
	if out[0].VoiceID != "alloy" || out[1].VoiceID != "alloy" {
		t.Fatalf("Locked 角色 VoiceID 不应被改动: %q / %q", out[0].VoiceID, out[1].VoiceID)
	}
	if math.Abs(sp1-sp2) < 0.05 {
		t.Fatalf("两个 Locked 角色同音色族语速差过小听不出区别: %.2f vs %.2f", sp1, sp2)
	}
	if dramaCanonicalVoiceFamily(out[2].VoiceID) == dramaCanonicalVoiceFamily(out[3].VoiceID) {
		t.Fatalf("尚有空闲音色族时不应让 ash/onyx 共族: %s / %s", out[2].VoiceID, out[3].VoiceID)
	}
	// 再次运行结果完全一致（跨集确定性）
	out2 := applyDramaVoiceCastToSlice(assets, "")
	if !slices.EqualFunc(out, out2, func(a, b model.DramaAsset) bool {
		return a.VoiceID == b.VoiceID && a.VoiceInstructions == b.VoiceInstructions
	}) {
		t.Fatal("声线分配结果非确定性，跨集会产生声线漂移")
	}
}

func TestDramaProSpokenDialoguePunctuationPreserved(t *testing.T) {
	joined := dramaJoinDialogueChunks(dramaDialogueClauseForShot(dramaScriptShot{Dialogue: "哟，野猪大侠又练上野猪突刺了？"}))
	if !strings.Contains(joined, "哟，") || !strings.Contains(joined, "了？") {
		t.Fatalf("TTS 台词拆句丢失气口或疑问尾调: %q", joined)
	}
	// 含多句带情绪标点的长台词自动拆镜后不得丢问号、不得产生叠标点
	plan := dramaScriptPlan{Shots: []dramaScriptShot{{
		Title: "长台词", SpeakerName: "周齐", DialogueMode: "onscreen", DurationSec: 14, DialogueStartSec: 0.4,
		ShotSize: "中景", CameraMove: "固定机位",
		Dialogue:     "哟，野猪大侠又练上野猪突刺了？三天后秋试再输，你就得滚出山门！领不到暖阳丹，你那瘸腿叔父拿啥过冬？",
		VisualPrompt: "周齐隔着篱笆轻敲木栏，挑眉讥讽。周齐提到叔父时故意拖长尾音，陆莽握矛的指节发白。",
	}}}
	autoRepairDramaPlan(&plan, "standard")
	if len(plan.Shots) < 2 {
		t.Fatalf("43字长台词未拆镜: %d", len(plan.Shots))
	}
	total := ""
	for _, sh := range plan.Shots {
		total += sh.Dialogue
		for _, bad := range []string{"？，", "。，", "！，", "，，", "？，"} {
			if strings.Contains(sh.Dialogue, bad) {
				t.Fatalf("拆镜台词出现叠标点 %q: %q", bad, sh.Dialogue)
			}
		}
	}
	if strings.Count(total, "？") != 2 || strings.Count(total, "！") != 1 || !strings.Contains(total, "哟，") {
		t.Fatalf("拆镜后情绪标点数量与原台词不一致: %q", total)
	}
}

func TestDramaProFillMissingMonotonicNoDuplicate(t *testing.T) {
	raw, err := os.ReadFile("../.tmp/drama-audit/ep1-detail.json")
	if err != nil {
		t.Skip("本机无真实审计数据，跳过真实剧本回归（CI 外文件）")
	}
	var doc struct {
		Script struct {
			Script string `json:"script"`
		} `json:"episode"`
		Shots []model.DramaShot `json:"shots"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	// 用现有线上 10 镜台词构建分镜计划，验证逐字原话全部恢复（不保留 LLM 改写句）、顺序与剧本严格一致，且不重复念
	plan := dramaScriptPlan{}
	known := map[string]bool{"陆莽": true, "周齐": true, "执事": true, "沈清河": true, "孟苍（白须长老）": true}
	for _, s := range doc.Shots {
		plan.Shots = append(plan.Shots, dramaScriptShot{Title: s.Title, Dialogue: s.Dialogue, SpeakerName: "角色", DialogueMode: s.DialogueMode, DurationSec: s.DurationSec, DialogueStartSec: s.DialogueStartSec})
	}
	fillMissingDramaScriptLines(&plan, doc.Script.Script, func(n string) bool { return known[n] }, "standard")
	allow := func(string) bool { return true }
	fillMissingDramaScriptLines(&plan, doc.Script.Script, func(n string) bool { return known[n] }, "standard", allow)
	fuRen, wozhe, zheke := 0, 0, 0
	newIdx5, zhis, newIdx6 := -1, -1, -1
	wozheIdx, zhekeIdx := -1, -1
	for i, sh := range plan.Shots {
		h := dramaHanOnlyString(sh.Dialogue)
		if strings.Contains(h, "能撞碎就行") {
			newIdx5 = i
		}
		if strings.Contains(h, "现在认输") {
			newIdx6 = i
		}
		if strings.Contains(h, "外门秋试") {
			fuRen++
			zhis = i
		}
		if strings.Contains(h, "我这杂役得靠跟猪学的这招赢下秋试救叔父") {
			wozhe++
			wozheIdx = i
		}
		if strings.Contains(h, "这颗丹我得拿打吧") {
			zheke++
			zhekeIdx = i
		}
		if strings.Contains(sh.Dialogue, "是跟一头猪学的") || strings.Contains(sh.Dialogue, "我叔父等着这颗暖阳丹") {
			t.Fatalf("旧 LLM 改写句残留未被原话替换: %s", sh.Dialogue)
		}
	}
	if fuRen != 1 || wozhe != 1 || zheke != 1 {
		t.Fatalf("原话恢复计数异常（应各恰好 1 次）: 执事=%d S01=%d S10=%d", fuRen, wozhe, zheke)
	}
	if !(wozheIdx >= 0 && wozheIdx < newIdx5 && newIdx5 < zhis && zhis < newIdx6 && newIdx6 < zhekeIdx) {
		t.Fatalf("恢复后台词顺序不符合剧本: S01=%d idx5=%d 执事=%d idx6=%d S10=%d", wozheIdx, newIdx5, zhis, newIdx6, zhekeIdx)
	}
}

func TestDramaProLCutListenerAndNativeHintClean(t *testing.T) {
	plan := dramaScriptPlan{Shots: []dramaScriptShot{{
		Title: "嘲讽", ShotSize: "中景", DurationSec: 12, DialogueStartSec: 0, DialogueMode: "onscreen",
		Dialogue:    "哟，野猪大侠又练上野猪突刺了？三天后秋试再输，你就得滚出山门！领不到暖阳丹，你那瘸腿叔父拿啥过冬？",
		SpeakerName: "周齐", CharacterNames: []string{"周齐", "陆莽"}, SceneName: "剑阁演武场",
		KeyframePrompt: "周齐抱着剑站在木栏边", VisualPrompt: "周齐抱剑嘲讽轻敲木栏，陆莽低头握紧木棍，阳光斜照",
		CameraMove: "缓慢推近", EndState: "周齐冷笑",
	}}}
	autoRepairDramaPlan(&plan, "fast")
	if len(plan.Shots) != 3 {
		t.Fatalf("expected 3 split shots, got %d", len(plan.Shots))
	}
	last := plan.Shots[2]
	if last.DialogueMode != "voiceover" || last.ShotSize != "中近景" || last.SpeakerName != "周齐" {
		t.Fatalf("3rd segment should be L-cut listener reaction voiced by speaker VO: %+v", last)
	}
	if len(last.CharacterNames) != 1 || last.CharacterNames[0] != "陆莽" || !strings.Contains(last.VisualPrompt, "陆莽") || !strings.Contains(last.VisualPrompt, "嘴唇闭合不说话") {
		t.Fatalf("listener shot must show listener only and not make listener lip-sync: %+v", last)
	}
	if last.Dialogue != "领不到暖阳丹，你那瘸腿叔父拿啥过冬？" {
		t.Fatalf("segment dialogue punctuation preserved: %q", last.Dialogue)
	}

	p := model.DramaProject{VoiceMode: "native"}
	shot := model.DramaShot{
		Dialogue: "现在认输，还能少挨几剑", DialogueMode: "onscreen", AudioMode: "native",
		SpeakerAssetID: "c1", CharacterAssetIDs: []string{"c1"}, VisualPrompt: "周齐冷笑前指", DurationSec: 4,
	}
	assets := map[string]model.DramaAsset{
		"c1": {ID: "c1", Name: "周齐", Kind: model.DramaAssetKindCharacter, VoiceInstructions: "青年男声 [speed=1.16]"},
	}
	vp := compileDramaVideoPrompt(p, shot, "seedance-2.5", assets, nil, nil, 4, true)
	if strings.Contains(vp, "speed=") || !strings.Contains(vp, "青年男声") {
		t.Fatalf("native speakerVoiceHint leaked [speed=] tag: %s", vp)
	}

	anchor := dramaCleanVisualLock("身份与定位：外门管事；性格反差与核心作用：趋炎附势", model.DramaAssetKindCharacter, "四十五岁左右肥硕男子，稀疏短眉，黑色软缎方帽")
	if !strings.Contains(anchor, "四十五岁") || !strings.Contains(anchor, "肥硕") || strings.Contains(anchor, "趋炎附势") {
		t.Fatalf("age/build visual clause lost: %q", anchor)
	}
}

func TestDramaProSpeciesInferAndOffscreenFillRespectDesign(t *testing.T) {
	luman := model.DramaAsset{Kind: model.DramaAssetKindCharacter, Name: "陆莽", LockPrompt: "身份与定位：主角 / 黑风岭猎户、青霜剑阁杂役；凭一招“野猪突刺”破尽万法。特性：蛮牛冲撞、龙形步"}
	if p := dramaInferVoiceProfile(luman); !p.Human || p.Gender != "male" {
		t.Fatalf("male lead Lu Mang must not be classified as boar because of skill name: %+v", p)
	}
	leihu := model.DramaAsset{Kind: model.DramaAssetKindCharacter, Name: "雷虎", Description: "宗门壮汉，善用虎形拳"}
	if p := dramaInferVoiceProfile(leihu); !p.Human {
		t.Fatalf("human named Hu with strong human role must be human: %+v", p)
	}
	boar := model.DramaAsset{Kind: model.DramaAssetKindCharacter, Name: "大黑", LockPrompt: "身份与定位：独牙野猪后裔 / 战宠坐骑"}
	if p := dramaInferVoiceProfile(boar); p.Human {
		t.Fatalf("boar mount must stay non-speaking beast: %+v", p)
	}
	foxSpirit := model.DramaAsset{Kind: model.DramaAssetKindCharacter, Name: "白狐妖", Description: "化形人形的狐族女子"}
	if p := dramaInferVoiceProfile(foxSpirit); !p.Human || p.Gender != "female" {
		t.Fatalf("shape-shifted human-form fox spirit should get human voice: %+v", p)
	}

	plan := dramaScriptPlan{Shots: []dramaScriptShot{
		{Title: "前镜", SceneName: "演武场", CharacterNames: []string{"陆莽"}, SpeakerName: "沈清河", Dialogue: "现在认输，还能少挨几剑。", DialogueMode: "onscreen", DurationSec: 4, KeyframePrompt: "陆莽与沈清河对峙", VisualPrompt: "两人台上对峙"},
	}}
	script := `【场景：演武场】
[执事]：“外门秋试，杂役陆莽对沈清河！”
[沈清河]：“现在认输，还能少挨几剑。”`
	fillMissingDramaScriptLines(&plan, script, func(n string) bool { return n == "执事" || n == "沈清河" }, "standard",
		func(n string) bool { return n != "执事" })
	if len(plan.Shots) != 2 {
		t.Fatalf("expected 1 inserted shot, got %d", len(plan.Shots))
	}
	got := plan.Shots[0]
	if got.DialogueMode != "voiceover" || got.SpeakerName != "执事" || strings.Contains(got.VisualPrompt, "延续上一镜") || !strings.Contains(got.Dialogue, "外门秋试") {
		t.Fatalf("offscreen-only steward must be inserted as clean voiceover without fake prev continuation, got: %+v", got)
	}

	mengcang := model.DramaAsset{Kind: model.DramaAssetKindCharacter, Name: "孟苍（白须长老）", LockPrompt: "青白道袍广袖长衫，身份与定位：青霜剑阁异类 / 护道人"}
	if an := dramaAssetVisualAnchor(mengcang, 130); !strings.Contains(an, "白须") || !strings.Contains(an, "道袍") {
		t.Fatalf("parenthetical appearance cue 白须 must enrich real visual anchor, got %q", an)
	}
	swy := model.DramaAsset{Kind: model.DramaAssetKindCharacter, Name: "孙文远", LockPrompt: "五十岁左右男子，瘦削长脸，眼窝深陷，三缕灰须"}
	if an := dramaAssetVisualAnchor(swy, 130); !strings.Contains(an, "灰须") {
		t.Fatalf("灰须 must survive in visual anchor, got %q", an)
	}
	// 五官/须发高辨识度词根保留测试
	lock := "四十五岁左右肥硕男子，圆阔脸，双层下巴，稀疏短眉，蒜头鼻，唇上两撇短须，眼窝深陷，下颌方正"
	clean := dramaCleanVisualLock(lock, model.DramaAssetKindCharacter, "")
	for _, want := range []string{"圆阔脸", "双层下巴", "蒜头鼻", "短须", "眼窝", "下颌"} {
		if !strings.Contains(clean, want) {
			t.Fatalf("visual lock missing %q: %q", want, clean)
		}
	}
}

func TestDramaProShotSizeVarietyAvoidsFlatMediumRuns(t *testing.T) {
	plan := dramaScriptPlan{Shots: []dramaScriptShot{
		{Title: "全景 establishing", ShotSize: "中景", DialogueMode: "voiceover", CharacterNames: []string{"沈清河"}, KeyframePrompt: "院墙上方白衣沈清河凌空展袖，背后青瓦飞檐覆霜", VisualPrompt: "沈清河凌空挽剑花", DurationSec: 5},
		{Title: "中景2", ShotSize: "中景", DialogueMode: "voiceover", CharacterNames: []string{"陆莽"}, KeyframePrompt: "陆莽俯身压肩咬紧牙关，握紧短矛", VisualPrompt: "陆莽咬紧牙关", DurationSec: 5},
		{Title: "中景3", ShotSize: "中景", DialogueMode: "voiceover", CharacterNames: []string{"陆莽"}, KeyframePrompt: "剑尖距胸口半尺", VisualPrompt: "剑尖寒光刺眼", DurationSec: 4},
		{Title: "清晰特写保留", ShotSize: "特写", DialogueMode: "onscreen", CharacterNames: []string{"陆莽"}, Dialogue: "打吧", SpeakerName: "陆莽", KeyframePrompt: "陆莽眼神特写", VisualPrompt: "陆莽抬眼", DurationSec: 3},
		{Title: "爆点惊呼", ShotSize: "中景", DialogueMode: "onscreen", CharacterNames: []string{"沈清河"}, Dialogue: "你不要命了？！", SpeakerName: "沈清河", KeyframePrompt: "沈清河瞳孔骤缩", VisualPrompt: "沈清河瞳孔骤缩露出惊恐神情", DurationSec: 4},
		{Title: "尾帧接力镜", ShotSize: "中景", ContinueFromPrev: true, DialogueMode: "voiceover", CharacterNames: []string{"孟苍"}, KeyframePrompt: "陆莽退至左侧", VisualPrompt: "陆莽退至左侧", DurationSec: 4},
	}}
	autoRepairDramaPlan(&plan, "standard")
	for i, s := range plan.Shots {
		if s.ShotSize == "" {
			t.Fatalf("shot %d has empty ShotSize", i)
		}
		if i > 0 {
			prev := plan.Shots[i-1]
			if s.ContinueFromPrev {
				if s.ShotSize != prev.ShotSize {
					t.Fatalf("ContinueFromPrev shot %d size %s != prev %s", i, s.ShotSize, prev.ShotSize)
				}
				continue
			}
			if s.ShotSize == prev.ShotSize {
				t.Fatalf("adjacent shots %d-%d still same size %s", i-1, i, s.ShotSize)
			}
			if (s.ShotSize == "中景" && prev.ShotSize == "中近景") || (s.ShotSize == "中近景" && prev.ShotSize == "中景") {
				t.Fatalf("weak half-step medium swap at %d-%d: %s -> %s", i-1, i, prev.ShotSize, s.ShotSize)
			}
		}
	}
	if plan.Shots[3].ShotSize != "特写" {
		t.Fatalf("explicit close-up after non-close-up must be preserved, got %s", plan.Shots[3].ShotSize)
	}
}

func TestDramaProCrossSceneFillAndAbstractVisualAndStartSec(t *testing.T) {
	// 1. 跨场报幕补镜：前镜杂役院，后镜丙字台 -> 不接力、不写延续上一镜、不照抄后镜首帧、景别全景
	plan := dramaScriptPlan{Shots: []dramaScriptShot{
		{Title: "杂役院对峙", SceneName: "杂役院", CharacterNames: []string{"陆莽", "周齐"}, SpeakerName: "陆莽", Dialogue: "能撞碎就行。", DialogueMode: "onscreen", DurationSec: 6, KeyframePrompt: "老槐树旁两人对峙", VisualPrompt: "陆莽收矛"},
		{Title: "丙字台劝降", SceneName: "丙字台", CharacterNames: []string{"陆莽", "沈清河"}, SpeakerName: "沈清河", Dialogue: "现在认输，还能少挨几剑。", DialogueMode: "onscreen", DurationSec: 6, KeyframePrompt: "丙字台两人持兵对峙定场首帧原文", VisualPrompt: "沈清河抬剑"},
	}}
	script := "【场景：杂役院】\n[陆莽]：“能撞碎就行。”\n【场景：丙字台】\n[执事]：“外门秋试，杂役陆莽对沈清河！”\n[沈清河]：“现在认输，还能少挨几剑。”"
	fillMissingDramaScriptLines(&plan, script, func(n string) bool { return n == "执事" || n == "陆莽" || n == "沈清河" || n == "周齐" }, "standard",
		func(n string) bool { return n != "执事" })
	if len(plan.Shots) != 3 {
		t.Fatalf("expected 3 shots after fill, got %d", len(plan.Shots))
	}
	mid := plan.Shots[1]
	if mid.DialogueMode != "voiceover" || mid.ContinueFromPrev || strings.Contains(mid.VisualPrompt, "延续上一镜") ||
		strings.Contains(mid.KeyframePrompt, "持兵对峙定场首帧原文") || mid.SceneName != "丙字台" || mid.ShotSize != "全景" {
		t.Fatalf("cross-scene announcer shot built incorrectly: %+v", mid)
	}

	// 2. 拆镜剥离抽象羞辱/讥讽目的句、补主语；高潮动作铺垫保留合理惊呼延迟
	plan2 := dramaScriptPlan{Shots: []dramaScriptShot{
		{Title: "长台词", SceneName: "杂役院", CharacterNames: []string{"周齐", "陆莽"}, SpeakerName: "周齐", Dialogue: "哟，野猪大侠又练上野猪突刺了？三天后秋试再输，你就得滚出山门！领不到暖阳丹，你那瘸腿叔父拿啥过冬？",
			DialogueMode: "onscreen", DurationSec: 14, DialogueStartSec: 0.2, ShotSize: "中景", KeyframePrompt: "周齐倚篱笆冷笑", VisualPrompt: "周齐隔着篱笆用剑鞘轻敲木栏，唤回陆莽的思绪，挑眉讥讽他的野猪突刺，随即拿逐出山门和叔父断药羞辱他，周齐将剑鞘放回腰侧，陆莽沉默侧目，握矛的指节逐渐发白。"},
		{Title: "高潮惊呼", SceneName: "丙字台", CharacterNames: []string{"沈清河", "陆莽"}, SpeakerName: "沈清河", Dialogue: "你不要命了？！",
			DialogueMode: "onscreen", DurationSec: 7, DialogueStartSec: 4.2, ShotSize: "中景", KeyframePrompt: "两人对冲前瞬间", VisualPrompt: "陆莽后脚蹬下，三寸青石贯穿迸裂炸开碎石腾空，他迎着剑尖暴冲，沈清河白袍被劲风掀起，瞳孔骤缩惊恐喊出声"},
	}}
	autoRepairDramaPlan(&plan2, "standard")
	lastShot := plan2.Shots[len(plan2.Shots)-1]
	if lastShot.Dialogue != "你不要命了？！" || lastShot.DialogueStartSec < 2.5 {
		t.Fatalf("climax shout after strong physical prelude must keep delayed start, got start=%.2f shot=%+v", lastShot.DialogueStartSec, lastShot)
	}
	for i, s := range plan2.Shots[:len(plan2.Shots)-1] {
		for _, bad := range []string{"羞辱", "唤回", "讥讽他的"} {
			if strings.Contains(s.VisualPrompt, bad) || strings.Contains(s.KeyframePrompt, bad) {
				t.Fatalf("shot %d contains abstract intent %q in visual/kf: vp=%s kf=%s", i, bad, s.VisualPrompt, s.KeyframePrompt)
			}
		}
		if s.DialogueMode == "onscreen" && s.VisualPrompt != "" && !strings.Contains(firstDramaClause(s.VisualPrompt), "周齐") {
			// L-cut 末段是陆莽倾听属于 voiceover；onscreen 说话镜首句必须带说话人主语
			t.Fatalf("onscreen split shot %d first visual clause missing speaker subject: %s", i, firstDramaClause(s.VisualPrompt))
		}
	}

	// 3. 空等冷场仍提前到 0.6s；场景老槐树/凹坑保留
	plan3 := dramaScriptPlan{Shots: []dramaScriptShot{
		{Title: "空等", Dialogue: "现在认输吧。", DialogueMode: "onscreen", DurationSec: 8, DialogueStartSec: 4.5, VisualPrompt: "两人静静站着，远处云缓缓飘动", KeyframePrompt: "两人静立"},
	}}
	autoRepairDramaPlan(&plan3, "standard")
	if plan3.Shots[0].DialogueStartSec > 0.7 {
		t.Fatalf("empty wait DialogueStartSec should collapse to 0.6, got %.2f", plan3.Shots[0].DialogueStartSec)
	}
	scene := model.DramaAsset{Kind: model.DramaAssetKindScene, Name: "杂役院", LockPrompt: "低矮灰砖院墙围合长方形泥地院落，两侧排列青瓦木梁杂役房，院中央立一株粗壮老槐树，树皮皲裂，树干离地半人高处密布凹坑与翻卷木屑，树前泥地有两道深陷脚坑，墙根堆放劈柴。"}
	an := dramaAssetVisualAnchor(scene, 150)
	if !strings.Contains(an, "老槐树") || !strings.Contains(an, "凹坑") {
		t.Fatalf("scene anchor lost key environment landmarks (old locust tree/pits): %q", an)
	}
}

func TestDramaProOnscreenDialogueNeverWideAndActionVOAvoidsCloseup(t *testing.T) {
	p := dramaScriptPlan{Shots: []dramaScriptShot{
		{ShotSize: "全景", DialogueMode: "voiceover", SpeakerName: "执事", Dialogue: "外门秋试开始！", CharacterNames: []string{"陆莽", "沈清河"}, DurationSec: 5, VisualPrompt: "青霜剑阁演武场定场展开"},
		{ShotSize: "中全景", DialogueMode: "onscreen", SpeakerName: "沈清河", Dialogue: "现在认输，还能少挨几剑。", CharacterNames: []string{"沈清河", "陆莽"}, DurationSec: 6, VisualPrompt: "右侧沈清河从容抬起流云剑平指陆莽胸前，观武席欢呼", KeyframePrompt: "两人对峙"},
		{ShotSize: "中景", DialogueMode: "voiceover", SpeakerName: "陆莽", Dialogue: "进山三年，我得赢。", CharacterNames: []string{"陆莽"}, DurationSec: 7, VisualPrompt: "陆莽猛蹬泥地，夹矛直撞槐树，矛尖正对树干，拔出钝矛", KeyframePrompt: "陆莽猛蹬泥地夹矛撞树"},
	}}
	autoRepairDramaPlan(&p, "standard")
	s1 := p.Shots[1]
	if s1.ShotSize == "远景" || s1.ShotSize == "全景" {
		t.Fatalf("onscreen dialogue shot must never be pushed to 远景/全景, got %s", s1.ShotSize)
	}
	s2 := p.Shots[2]
	if s2.ShotSize == "特写" || s2.ShotSize == "大特写" {
		t.Fatalf("full-body boar-spear ramming action VO shot must not be forced into facial close-up, got %s", s2.ShotSize)
	}
}

func TestDramaProEditorialCutCleanupDoesNotResetSpeechPrelude(t *testing.T) {
	p := dramaScriptPlan{Shots: []dramaScriptShot{
		{Title: "高潮", Dialogue: "你不要命了？！", DialogueMode: "onscreen", SpeakerName: "沈清河", DurationSec: 7, DialogueStartSec: 4.2,
			VisualPrompt: "陆莽后脚轰然蹬下，三寸厚青石贯穿迸裂，裂纹向四周炸开，碎石腾空！恢复高速动作，迎着刺向胸口的剑尖直线暴冲。碰撞前瞬间转入极限慢动作，沈清河白袍被劲风掀起，瞳孔骤缩，惊恐喊出声。剑尖与胸口尚未接触便硬切黑，绝不提前展示胜负。"},
	}}
	autoRepairDramaPlan(&p, "standard")
	s := p.Shots[0]
	if strings.Contains(s.VisualPrompt, "硬切黑") || strings.Contains(s.VisualPrompt, "不提前展示") {
		t.Fatalf("editorial cut phrases must still be removed from visual prompt: %s", s.VisualPrompt)
	}
	if s.DialogueStartSec < 2.5 {
		t.Fatalf("removing 硬切黑 editorial phrases must NOT collapse physical-action speech prelude to 0.5s, got %.2f", s.DialogueStartSec)
	}
}

func TestDramaProShotSizeIdempotentAndMultiCharKeyframeFit(t *testing.T) {
	mk := func(title, size, vp, kf, dlg, mode string, chars []string, cont bool) dramaScriptShot {
		return dramaScriptShot{Title: title, ShotSize: size, DurationSec: 6, DialogueStartSec: 0.3, VisualPrompt: vp, KeyframePrompt: kf, Dialogue: dlg, DialogueMode: mode, CharacterNames: chars, ContinueFromPrev: cont}
	}
	p := dramaScriptPlan{Shots: []dramaScriptShot{
		mk("1", "中景", "两人隔栏对峙。", "黎明老槐树旁，陆莽居左持矛，周齐在右侧篱笆外，两人相距三步。", "", "voiceover", []string{"陆莽", "周齐"}, false),
		mk("2", "中景", "周齐开口。", "黎明老槐树旁，陆莽居左持矛，周齐在右侧篱笆外，两人相距三步。", "三天后秋试！", "onscreen", []string{"周齐", "陆莽"}, false),
		mk("3", "特写", "两人冲突。", "陆莽与沈清河两人对峙，相距三步。", "现在认输！", "onscreen", []string{"陆莽", "沈清河"}, false),
		mk("4", "特写", "野猪猛蹬直撞老槐树。", "陆莽特写冲撞。", "", "voiceover", []string{"陆莽"}, false),
	}}
	autoRepairDramaPlan(&p, "standard")
	sizes1 := make([]string, len(p.Shots))
	kfs1 := make([]string, len(p.Shots))
	for i, s := range p.Shots {
		sizes1[i] = s.ShotSize
		kfs1[i] = s.KeyframePrompt
	}
	autoRepairDramaPlan(&p, "standard")
	for i, s := range p.Shots {
		if s.ShotSize != sizes1[i] || s.KeyframePrompt != kfs1[i] {
			t.Fatalf("second autoRepair pass changed shot %d: (%s,%q) -> (%s,%q)", i, sizes1[i], kfs1[i], s.ShotSize, s.KeyframePrompt)
		}
	}
	// Shots 1-3 have multi-character staging in keyframe prompt: sizes must fit multiple people (not closeup/chest-only close shot)
	for _, i := range []int{0, 1, 2} {
		if p.Shots[i].ShotSize == "近景" || p.Shots[i].ShotSize == "特写" {
			t.Fatalf("multi-character keyframe shot %d got tight framing %s: kf=%s", i, p.Shots[i].ShotSize, p.Shots[i].KeyframePrompt)
		}
	}
}
