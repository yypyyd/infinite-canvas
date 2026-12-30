package service

// 漫剧镜头工艺与模型方言辅助函数。
// 镜头语法、四层画面分工、首帧五步与模型方言规则改写吸收自 zenstory-ai/drama-skills (MIT License)
// 与 lixiaoxiao9888-create/manju-laoli-skill (MIT License)，空间锚点与边界切分思路参考 DramaFlow (arXiv:2612.00084)。

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/yypyyd/infinite-canvas/model"
)

func normalizeDramaPaceStyle(v string) string {
	if strings.EqualFold(strings.TrimSpace(v), "fast") {
		return "fast"
	}
	return "standard"
}

func videoModelBaseName(v string) string {
	s := strings.ToLower(strings.TrimSpace(v))
	if idx := strings.LastIndex(s, ":"); idx >= 0 {
		s = s[idx+1:]
	}
	return s
}

func familyKlingForceAudio(videoModel string, known bool, def model.ModelDefinition) bool {
	return dramaVideoModelFamily(videoModel) == "kling" && (!known || def.ReferenceMode == "mixed")
}

// 旧默认预设文案 → 预设 key：老项目没有显式改过 StylePrompt 时也能自动吃到升级版画风锁。
var legacyDramaStylePromptMap = map[string]string{}

func init() {
	for _, kv := range [][2]string{
		{"guoman", "高精度国漫番剧质感，细腻面部光影与发丝细节，电影级冷暖对比打光，强情绪特写张力，色彩通透干净，无文字水印"},
		{"anime", "剧场版日系赛璐璐动画风格，清晰细腻线稿，通透体积光与电影色温，背景层次丰富，人物五官稳定干净，无文字水印"},
		{"cinematic", "电影实拍写实短剧质感，35mm 电影镜头浅景深，自然皮肤质感与真实织物纹理，专业戏剧布光，胶片级调色，无文字水印"},
		{"3d", "次世代 3D 动画电影渲染风格，柔和次表面散射肤质，精细服装材质与全局光追踪氛围，电影感构图，无文字水印"},
		{"ink", "东方新国风仙侠美学，精致工笔人物结合水墨云雾意境，衣袂飘逸，鎏金与青黛电影光影，大气唯美，无文字水印"},
		{"cyberpunk", "高概念赛博朋克科幻动画风格，潮湿反光街道与紫青霓虹轮廓光，精密机械与未来服饰细节，电影宽银幕张力，无文字水印"},
	} {
		legacyDramaStylePromptMap[kv[1]] = kv[0]
	}
}

// dramaStyleCraftPrompt 返回完整媒介画风锁；用户自定义 StylePrompt 原样尊重，空值或旧默认预设用升级预设。
func dramaStyleCraftPrompt(project model.DramaProject) string {
	custom := strings.TrimSpace(project.StylePrompt)
	if _, ok := legacyDramaStylePromptMap[custom]; ok {
		custom = ""
	}
	if custom != "" {
		return strings.TrimRight(custom, "，,。；; ") + "，人物固有色与面部骨相特征稳定"
	}
	preset := "guoman"
	for _, p := range dramaStylePresets {
		if p.Key == preset {
			return p.StylePrompt
		}
	}
	return custom
}

func dramaPresetStyleByKey(project model.DramaProject) string {
	key := legacyDramaStylePromptMap[strings.TrimSpace(project.StylePrompt)]
	if key == "" && strings.TrimSpace(project.StylePrompt) == "" {
		key = "guoman"
	}
	if key != "" {
		for _, p := range dramaStylePresets {
			if p.Key == key {
				return p.StylePrompt
			}
		}
	}
	return ""
}

// dramaKeyframeMediumLock 静帧四层分工：人物精修定稿、背景概括度低半档、固有色不被氛围光污染。
func dramaKeyframeMediumLock(project model.DramaProject) string {
	style := dramaPresetStyleByKey(project)
	if style == "" {
		style = dramaStyleCraftPrompt(project)
	}
	return style + "；人物层精修完整、外轮廓与描边清晰，背景概括度比人物低半档不吞主体，发色瞳色服装固有色不被彩色氛围光改变"
}

// dramaVideoStyleShort 视频提示词里的精简画风锚（避免长画风挤占动作预算）。
func dramaVideoStyleShort(project model.DramaProject) string {
	s := dramaPresetStyleByKey(project)
	if s == "" {
		s = strings.TrimSpace(project.StylePrompt)
	}
	if s == "" {
		s = "电影感动态漫剧质感，人物画风稳定"
	}
	s = strings.ReplaceAll(s, "无文字水印", "")
	s = strings.ReplaceAll(s, "、", "，")
	return strings.TrimRight(truncateDramaClauses(s, 52), "。！？") + "（人物固有色与瞳色不随光变色）"
}

// dramaNormalizeShotSize 归一化景别并给出画面切线。
func dramaNormalizeShotSize(raw string) string {
	s := strings.TrimSpace(raw)
	switch {
	case strings.Contains(s, "大特写") || strings.Contains(s, "特写中的特写"):
		return "大特写"
	case strings.Contains(s, "特写"):
		return "特写"
	case strings.Contains(s, "中近景") || strings.Contains(s, "半身"):
		return "中近景"
	case strings.Contains(s, "近景") || s == "近":
		return "近景"
	case strings.Contains(s, "中全景"):
		return "中景"
	case strings.Contains(s, "中景") || s == "中":
		return "中景"
	case strings.Contains(s, "远景") || s == "远":
		return "远景"
	case strings.Contains(s, "全景") || strings.Contains(s, "全身") || s == "全":
		return "全景"
	}
	return ""
}

func dramaEffectiveShotSize(shot model.DramaShot) string {
	if ss := dramaNormalizeShotSize(shot.ShotSize); ss != "" {
		return ss
	}
	// 兼容老数据：从 cameraMove / keyframePrompt 提取景别词。
	combined := shot.CameraMove + " " + shot.KeyframePrompt
	if ss := dramaNormalizeShotSize(combined); ss != "" {
		return ss
	}
	return "中景"
}

func dramaFramingCutline(shotSize string) string {
	switch shotSize {
	case "大特写":
		return "切线在眉眼至鼻唇局部，五官细节充满画面，只保留极少量相邻皮肤与发丝，背景完全虚化为色光"
	case "特写":
		return "切线在肩部以上，头肩占画面高度约65%–80%，脸部是视觉中心，背景虚化为局部色块与光斑，不出现完整房间尺度"
	case "近景":
		return "切线在胸口至锁骨以下，头肩胸占画面高度约55%–70%，背景只露与机位方向一致的局部陈设并适度虚化"
	case "中近景":
		return "切线在腰际以上，人物上半身占画面高度约50%–62%，交代少量身侧环境道具"
	case "中景":
		return "切线在膝盖至大腿中部以上，人物占画面高度约45%–60%，保留动作手势与周围关键陈设的空间关系"
	case "全景":
		return "人物从头顶到脚底完整入画，保留脚下地面与头顶留白，人物占画面高度约65%–80%，环境与站位关系清晰"
	case "远景":
		return "大环境为主，人物完整身影占画面高度不超过25%–35%，空间纵深与场景地标清晰"
	default:
		return "景别明确统一，单一取景范围，不切接多个景别"
	}
}

func dramaIsCloseShot(shot model.DramaShot) bool {
	ss := dramaEffectiveShotSize(shot)
	return ss == "大特写" || ss == "特写"
}

var dramaMotionVerbsPattern = regexp.MustCompile(`(缓慢|缓缓|匀速|快速|轻微)?(缓推|慢推|快推|微推|推进|推近|推镜|拉远|拉出|拉升|拉开|横摇|摇镜|摇移|平移|横移|跟拍|跟随|环绕|绕拍|升降|甩镜|后拉|前移|左移|右移|上移|下移|变焦)[^，。；,;]{0,8}`)
var dramaAngleWordPattern = regexp.MustCompile(`(低机位平视|低机位|高机位|平视|微仰|仰视|仰拍|俯拍|俯视|正侧拍|侧面|侧拍|过肩|背面)`)
var dramaCutTriggerPattern = regexp.MustCompile(`(镜头)?(硬切|切镜|切换镜头|切换到|切到|切至|切入特写|反打镜头|正反打)`)

// dramaStaticAngle 提取静态机位高度/朝向（剔除推拉摇移等过程动词，供首帧与景别声明使用）。
func dramaStaticAngle(shot model.DramaShot) string {
	src := strings.TrimSpace(shot.CameraAngle)
	if src == "" {
		src = shot.CameraMove
	}
	cleaned := dramaMotionVerbsPattern.ReplaceAllString(src, "，")
	parts := strings.FieldsFunc(cleaned, func(r rune) bool { return r == '，' || r == ',' || r == '、' || r == ' ' })
	kept := []string{}
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if dramaNormalizeShotSize(p) != "" {
			continue
		}
		kept = append(kept, p)
	}
	out := strings.Join(kept, "，")
	if out == "" {
		if m := dramaAngleWordPattern.FindString(src); m != "" {
			return m
		}
		return "平视机位"
	}
	return truncateAgentRunes(out, 36)
}

// dramaCameraMotion 仅返回运镜方式（用于视频提示词，首帧不带运镜，剔除单镜内切镜指令）。
func dramaCameraMotion(shot model.DramaShot) string {
	raw := strings.TrimSpace(shot.CameraMove)
	if raw == "" {
		return "固定机位或极轻微呼吸感运镜，不大幅推拉"
	}
	parts := strings.Split(raw, "，")
	motionParts := []string{}
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" || dramaNormalizeShotSize(p) != "" || strings.Contains(p, "平视") && len([]rune(p)) <= 6 || dramaCameraMoveHasCut(p) {
			continue
		}
		motionParts = append(motionParts, p)
	}
	if len(motionParts) == 0 {
		cleaned := cleanDramaCameraMoveText(raw)
		if cleaned != "固定机位" && !dramaCameraMoveHasCut(cleaned) {
			return cleaned
		}
		// cameraMove 是“近景平视缓推”这类连写：提取动词附近短语
		matches := dramaMotionVerbsPattern.FindAllString(raw, -1)
		kept := []string{}
		for _, m := range matches {
			if !dramaCameraMoveHasCut(m) {
				kept = append(kept, m)
			}
		}
		if len(kept) > 0 {
			return strings.Join(kept, "，") + "，运动克制平滑"
		}
		return "缓慢平稳运镜，机位稳定"
	}
	return strings.Join(motionParts, "，")
}

var dramaTimeRangePattern = regexp.MustCompile(`\d+(?:\.\d+)?\s*(?:[-–~—至]|到)\s*\d+(?:\.\d+)?\s*(?:s|秒)`)
var dramaSecondStampPattern = regexp.MustCompile(`(?:(?:第|在)\s*\d+(?:\.\d+)?\s*秒(?:开始|时|左右)?)`)
var dramaSequentialLeadPattern = regexp.MustCompile(`(随后|紧接着|紧接着|接着|然后|继而|之后|最后|几秒后|与此同时)[，,]?`)

// cleanDramaStaticStart 把可能混入“先…随后…”或时间码的文本收敛到 t=0 单帧静态内容。
func cleanDramaStaticStart(text string) string {
	s := strings.TrimSpace(text)
	if s == "" {
		return ""
	}
	s = dramaTimeRangePattern.ReplaceAllString(s, "")
	s = dramaSecondStampPattern.ReplaceAllString(s, "")
	// 去掉以运镜开头的词组
	s = dramaMotionVerbsPattern.ReplaceAllString(s, "")
	if loc := dramaSequentialLeadPattern.FindStringIndex(s); loc != nil && loc[0] >= 6 {
		s = s[:loc[0]]
	}
	s = strings.Trim(s, " \t\r\n，,。；;：:")
	if s == "" {
		return strings.TrimSpace(text)
	}
	if !strings.ContainsAny(s, "。！？") {
		s += "。"
	}
	return s
}

// cleanDramaContinuousVisual 清洗动作描述中的硬时间码、剪辑残留与切镜触发词（避免单镜被拆成多镜硬切或残留剪辑提示）。
func cleanDramaContinuousVisual(text string) string {
	s := strings.TrimSpace(text)
	s = dramaTimeRangePattern.ReplaceAllString(s, "随后，")
	s = dramaCutTriggerPattern.ReplaceAllString(s, "镜头平滑转向")
	s = strings.ReplaceAll(s, "反打", "转向对面视角")
	s = strings.NewReplacer("，恢复高速动作", "", "恢复高速动作，", "", "恢复高速动作", "", "【", "", "】", "").Replace(s)
	s = regexp.MustCompile(`\s{2,}`).ReplaceAllString(s, " ")
	for _, rep := range [][2]string{{"。。", "。"}, {"，。", "。"}, {"，，", "，"}, {"。，", "。"}} {
		s = strings.ReplaceAll(s, rep[0], rep[1])
	}
	return strings.TrimRight(strings.TrimSpace(s), "，,、")
}

// dramaVisualOnlyRepairNote 从质检返工建议中筛掉台词/配音指令，避免首帧重绘出现文字气泡或视频重复念词。
func dramaVisualOnlyRepairNote(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	s = regexp.MustCompile(`返工修正[（(][^）)]*[）)][：:]?`).ReplaceAllString(s, "")
	clauses := strings.FieldsFunc(s, func(r rune) bool { return r == '。' || r == '；' || r == '\n' || r == ';' })
	kept := []string{}
	for _, c := range clauses {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		if strings.Contains(c, "台词") || strings.Contains(c, "对白原文") || strings.Contains(c, "重新念") || strings.Contains(c, "重新说") || strings.Contains(c, "配音") {
			continue
		}
		// 去掉“说：“…””引号内台词片段，保留外部画面要求
		c = regexp.MustCompile(`[“"][^”"]{4,}[”"]`).ReplaceAllString(c, "指定表情与动作")
		c = strings.TrimSpace(c)
		if c != "" {
			kept = append(kept, c)
		}
	}
	return strings.TrimRight(truncateDramaClauses(strings.Join(kept, "；"), 160), "。")
}

// truncateDramaClauses 按完整子句边界截断：绝不拦腰断半句，末尾永远是完整标点。
func truncateDramaClauses(text string, maxRunes int) string {
	s := strings.TrimSpace(text)
	s = strings.NewReplacer("【", "", "】", "").Replace(s)
	s = strings.ReplaceAll(s, "\r\n", "。")
	s = strings.ReplaceAll(s, "\n", "。")
	s = regexp.MustCompile(`。{2,}`).ReplaceAllString(s, "。")
	s = strings.TrimSpace(s)
	if maxRunes <= 0 || utf8.RuneCountInString(s) <= maxRunes {
		return finishDramaClauseEnding(s)
	}
	runes := []rune(s)
	lastStrong, lastComma := -1, -1
	limit := min(maxRunes, len(runes))
	for i := 0; i < limit; i++ {
		switch runes[i] {
		case '。', '！', '？', '!', '?', '；', ';':
			lastStrong = i
		case '”', '}', '）':
			if lastStrong == i-1 {
				lastStrong = i
			}
		case '，', ',', '、':
			lastComma = i
		}
	}
	cut := -1
	if lastStrong >= min(12, maxRunes/3)-1 {
		cut = lastStrong + 1
	} else if lastComma >= min(10, maxRunes/4)-1 {
		cut = lastComma
	}
	if cut <= 0 {
		cut = limit
	}
	out := strings.TrimRight(string(runes[:cut]), "，,、；;：: \t")
	out = strings.TrimRight(out, "“\"")
	return finishDramaClauseEnding(out)
}

func finishDramaClauseEnding(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "。"
	}
	if r, _ := utf8.DecodeLastRuneInString(s); strings.ContainsRune("。！？!”}", r) {
		return s
	}
	return strings.TrimRight(s, "，,、；;：: \t") + "。"
}

func dramaHanOnlyCount(s string) int {
	n := 0
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			n++
		}
	}
	return n
}

// dramaPlannedShotDuration 计算导演规划的成片剪辑秒数（不吸附模型档位，保证台词能读完且不空站虚胖）。
func dramaPlannedShotDuration(requested int, dialogue string, startSec float64, paceStyle string) int {
	spec := dramaPaceSpecFor(paceStyle)
	hi := spec.MaxShotSec
	dialogue = strings.TrimSpace(dialogue)
	if dialogue == "" {
		// 无台词动作/反应/空镜短促有力，最长 4 秒，杜绝 6–10 秒静止死等
		return min(max(requested, 2), 4)
	}
	lo := max(2, int(math.Ceil(max(0.0, startSec)+float64(max(1, dramaHanOnlyCount(dialogue)))/4.6+0.3)))
	capDur := max(hi, lo)
	d := min(max(requested, lo), capDur)
	if requested > lo+1 {
		// 剪掉超出语速需求 1 秒以上的冗长空拖，同时给 1 秒自然呼吸收势余量
		d = min(d, lo+1)
	}
	return min(max(d, lo), 15)
}

// dramaModelSecondsForShot 计算发给视频模型的素材生成秒数（向上吸附模型档位，不改动 shot.DurationSec）。
func dramaModelSecondsForShot(def model.ModelDefinition, known bool, planned int, dialogue string, startSec float64) int {
	planned = max(planned, 1)
	durations := def.Durations
	if len(durations) == 0 {
		if !known {
			return dramaSnapDurationForShot(def, planned, dialogue, startSec)
		}
		sec := max(2, min(planned, 30))
		if cleanDramaDialogueText(dialogue) != "" {
			need := max(0.0, startSec) + float64(max(1, dramaHanOnlyCount(dialogue)))/4.4 + 0.3
			if float64(sec) < need {
				sec = min(30, int(math.Ceil(need)))
			}
		}
		return sec
	}
	pickMin := func(threshold float64) int {
		best := 0
		for _, d := range durations {
			if float64(d) >= threshold-1e-6 && (best == 0 || d < best) {
				best = d
			}
		}
		return best
	}
	base := pickMin(float64(planned))
	maxD := 0
	for _, d := range durations {
		if d > maxD {
			maxD = d
		}
	}
	if base == 0 {
		base = maxD
	}
	if strings.TrimSpace(dialogue) != "" {
		need := max(0.0, startSec) + float64(max(1, dramaHanOnlyCount(dialogue)))/4.4 + 0.3
		if fit := pickMin(max(float64(base), need)); fit > 0 {
			base = fit
		} else if float64(base) < need {
			base = maxD
		}
	}
	return base
}

// dramaInferRefKind 兼容测试或外部构造只填 Role/Name 未填 Kind 的 dramaRefEntry。
func dramaInferRefKind(r dramaRefEntry, assets map[string]model.DramaAsset) string {
	if r.Kind != "" {
		return r.Kind
	}
	role := r.Role
	switch {
	case strings.Contains(role, "首帧") || strings.Contains(role, "尾帧") || strings.Contains(role, "起幅"):
		return "keyframe"
	case strings.Contains(role, "场景") || strings.Contains(role, "空间") || strings.Contains(role, "环境"):
		return "scene"
	case strings.Contains(role, "道具") || strings.Contains(role, "武器"):
		return "prop"
	}
	for _, a := range assets {
		if a.ImageStorageKey != "" && a.ImageStorageKey == r.StorageKey {
			switch a.Kind {
			case model.DramaAssetKindScene:
				return "scene"
			case model.DramaAssetKindProp:
				return "prop"
			default:
				return "character"
			}
		}
	}
	if r.Name == "首帧" {
		return "keyframe"
	}
	return "character"
}

func dramaAssetRoleText(a model.DramaAsset) string {
	return firstPricingNonEmpty(a.LockPrompt, a.Description, a.Name)
}

// dramaPrioritizedShotCharacters 把首帧/视频参考候选角色按「画面 prompt 里是否真具名入画」排序：
// keyframePrompt 明确具名入画者最优先，其次 visualPrompt 具名入画者；只在名单里挂着但画面写的是「某某的场外唱名声」的角色排到末尾。
func dramaPrioritizedShotCharacters(shot model.DramaShot, assets map[string]model.DramaAsset) []string {
	ids := make([]string, 0, len(shot.CharacterAssetIDs))
	for _, id := range shot.CharacterAssetIDs {
		if strings.TrimSpace(id) != "" && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	score := func(id string) int {
		a, ok := assets[id]
		if !ok {
			return 0
		}
		name := a.Name
		s := 0
		if dramaPromptMentionsName(shot.KeyframePrompt, name) {
			s += 4
		}
		if dramaSpeakerDepictedInPrompt(name, shot.VisualPrompt) {
			s += 2
		}
		if id == shot.SpeakerAssetID && !strings.EqualFold(strings.TrimSpace(shot.DialogueMode), "voiceover") && dramaSpeakerDepictedInPrompt(name, shot.KeyframePrompt, shot.VisualPrompt) {
			s += 1
		}
		return s
	}
	out := append([]string(nil), ids...)
	slices.SortStableFunc(out, func(a, b string) int { return score(b) - score(a) })
	return out
}

// selectDramaKeyframeImageRefs 按景别选择首帧参考图：特写/近景不挂全景场景母图，防止把特写拉成全景小人。
func selectDramaKeyframeImageRefs(shot model.DramaShot, assets map[string]model.DramaAsset, maxImages int) []dramaRefEntry {
	if maxImages <= 0 {
		return nil
	}
	if maxImages > 6 {
		maxImages = 6
	}
	ss := dramaEffectiveShotSize(shot)
	refs := make([]dramaRefEntry, 0, maxImages)
	seen := map[string]bool{}
	addAsset := func(id, kind, role string) {
		a, ok := assets[id]
		if !ok || a.ImageStorageKey == "" || seen[a.ImageStorageKey] || len(refs) >= maxImages {
			return
		}
		seen[a.ImageStorageKey] = true
		refs = append(refs, dramaRefEntry{StorageKey: a.ImageStorageKey, Kind: kind, Role: role, Name: a.Name})
	}
	charRole := func(id string) string {
		a := assets[id]
		base := fmt.Sprintf("角色「%s」定妆参考（只锁五官脸型、发型发色与服装材质，不参考其站姿或取景构图）", a.Name)
		if dramaIsGroupAsset(a) {
			if isNonHumanCreatureAsset(a) {
				base = fmt.Sprintf("「%s」兽群物种参考（参考兽群毛色、体型与物种特征，不锁母图站姿与排布；本镜兽群数量、阵型与体型比例严格按提示词文字执行）", a.Name)
			} else {
				base = fmt.Sprintf("「%s」群体成员制式参考（只锁同制式服装甲胄与装备风格，人物面孔发型各有差异；本镜实际出场人数、阵列与间距严格按提示词文字执行）", a.Name)
			}
		}
		return base
	}
	charOrder := dramaPrioritizedShotCharacters(shot, assets)

	switch ss {
	case "大特写", "特写":
		for _, id := range charOrder {
			addAsset(id, "character", charRole(id))
		}
		// 特写手持或面部附近的道具优先于远景道具
		for _, pid := range shot.PropAssetIDs {
			addAsset(pid, "prop", fmt.Sprintf("道具「%s」外观材质参考（只锁道具本身形状颜色，不参考摆放位置）", assets[pid].Name))
			break
		}
		return refs
	case "近景":
		for i, id := range charOrder {
			if i < 2 {
				addAsset(id, "character", charRole(id))
			}
		}
		for _, pid := range shot.PropAssetIDs {
			addAsset(pid, "prop", fmt.Sprintf("道具「%s」外观材质参考（只锁道具本身，不参考背景）", assets[pid].Name))
			break
		}
		for _, id := range charOrder {
			addAsset(id, "character", charRole(id))
		}
		// 近景场景图仅作背景色调与局部材质参考，且排在最后
		if a, ok := assets[shot.SceneAssetID]; ok && a.ImageStorageKey != "" {
			addAsset(shot.SceneAssetID, "scene", fmt.Sprintf("场景「%s」的局部材质与色调参考（严禁参考其全景构图与取景距离）", a.Name))
		}
		return refs
	}

	// 中景 / 全景 / 远景：主角色 → 关键道具 → 场景方位 → 次要角色（首帧本身已含场景环境，槽位紧时优先保关键道具不穿帮）
	for i, id := range charOrder {
		if i < 2 {
			addAsset(id, "character", charRole(id))
		}
	}
	for _, pid := range shot.PropAssetIDs {
		addAsset(pid, "prop", fmt.Sprintf("道具「%s」外观材质参考（只锁道具本身形状颜色与开刃状态，不参考背景）", assets[pid].Name))
	}
	if a, ok := assets[shot.SceneAssetID]; ok && a.ImageStorageKey != "" {
		addAsset(shot.SceneAssetID, "scene", fmt.Sprintf("场景「%s」建筑陈设与左右方位参考（只锁空间结构与陈设，不参考光线与景别）", a.Name))
	}
	for _, id := range charOrder {
		addAsset(id, "character", charRole(id))
	}
	return refs
}

// planDramaVideoReferences 决定首帧与素材参考图的 multipart 字段归属，返回的 imgRefs 顺序与编译器 @imageN/图N 严格 1:1。
func planDramaVideoReferences(shot model.DramaShot, assetsMap map[string]model.DramaAsset, referenceMode string, keyframeSeparate bool, maxImg, maxMedia int) (keyframeFiles []string, imgRefs []dramaRefEntry) {
	keyframeFiles = []string{}
	imgRefs = []dramaRefEntry{}
	seenImg := map[string]bool{}

	if maxImg > 0 && referenceMode == "frame" {
		if shot.KeyframeStorageKey != "" {
			imgRefs = append(imgRefs, dramaRefEntry{StorageKey: shot.KeyframeStorageKey, Kind: "keyframe", Role: "开场首帧画面", Name: "首帧"})
			seenImg[shot.KeyframeStorageKey] = true
		}
		return keyframeFiles, imgRefs
	}
	if maxImg <= 0 {
		return keyframeFiles, imgRefs
	}
	materialBudget := maxImg
	if keyframeSeparate {
		keyframeFiles = append(keyframeFiles, shot.KeyframeStorageKey)
		materialBudget = maxImg - 1
		if maxMedia > 0 {
			materialBudget = min(materialBudget, maxMedia-1)
		}
	}
	matRefs := selectDramaKeyframeImageRefs(shot, assetsMap, max(0, materialBudget))
	if !keyframeSeparate && shot.KeyframeStorageKey != "" {
		role := "本镜首帧锚点图（锁定开场构图、景别与人物起始位置）"
		if shot.TailFrameSourceKey != "" {
			role = "上一镜真实尾帧（锁定本镜开场构图、站位与动作起点）"
		}
		imgRefs = append(imgRefs, dramaRefEntry{StorageKey: shot.KeyframeStorageKey, Kind: "keyframe", Role: role, Name: "首帧"})
		seenImg[shot.KeyframeStorageKey] = true
	}
	for _, r := range matRefs {
		if len(imgRefs) >= maxImg {
			break
		}
		if seenImg[r.StorageKey] {
			continue
		}
		seenImg[r.StorageKey] = true
		imgRefs = append(imgRefs, r)
	}
	return keyframeFiles, imgRefs
}
