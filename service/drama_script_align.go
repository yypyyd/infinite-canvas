package service

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/yypyyd/infinite-canvas/model"
)

// 非人物标签：剧本里常见的「画面特写：」「音效：」「镜头：」等技术提示绝不能被当成角色台词。
var dramaNonCharacterSpeakerExact = map[string]bool{
	"画面": true, "画面特写": true, "画面描述": true, "画面提示": true, "镜头": true, "镜头提示": true, "镜头语言": true,
	"特写": true, "特写镜头": true, "近景": true, "中景": true, "全景": true, "远景": true, "大特写": true,
	"音效": true, "声效": true, "配乐": true, "音乐": true, "背景音乐": true, "BGM": true, "环境音": true, "动作": true, "动作提示": true,
	"字幕": true, "屏幕字": true, "场景": true, "环境": true, "道具": true, "光线": true, "光影": true, "色调": true,
	"导演": true, "导演备注": true, "备注": true, "注": true, "提示": true, "转场": true, "剪辑": true, "切镜": true,
	"黑场": true, "定格": true, "片头": true, "片尾": true, "字数": true, "时长": true, "景别": true, "运镜": true, "机位": true,
}

func dramaIsNonCharacterSpeakerLabel(label string) bool {
	s := strings.TrimSpace(label)
	if s == "" || strings.Contains(s, "旁白") {
		return false
	}
	if dramaBgmOrSfxLabelPattern.MatchString(s) {
		return true
	}
	if head := strings.TrimSpace(strings.Split(s, "·")[0]); dramaNonCharacterSpeakerExact[head] || dramaBgmOrSfxLabelPattern.MatchString(head) {
		return true
	}
	if dramaNonCharacterSpeakerExact[s] {
		return true
	}
	for _, prefix := range []string{"画面", "镜头", "音效", "声效", "配乐", "动作", "字幕", "转场", "景别", "运镜"} {
		if strings.HasPrefix(s, prefix) {
			return true
		}
	}
	return false
}

var (
	dramaScriptQuoteSegPattern   = regexp.MustCompile(`“([^”]+)”|"([^"]+)"|「([^」]+)」`)
	dramaBgmOrSfxLabelPattern    = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(?:BGM|SFX)(?:$|[^a-z0-9])`)
	dramaBracketScenePattern     = regexp.MustCompile(`^【场景[：:]\s*([^】]+)】`)
	dramaSpeakerVOPattern        = regexp.MustCompile(`旁白|内心|画外|(?i:OS)`)
	dramaSpeakerSuffixCleanRegex = regexp.MustCompile(`(?i)·旁白|·内心|·画外音?|[（(]\s*(?:旁白|内心|画外音?|os)\s*[）)]`)
)

// dramaExtractScriptQuoteSegments 按原文顺序提取所有成对引号内的台词片段（跨动作插叙的多段引号合并，绝不把动作文字夹进台词）。
func dramaExtractScriptQuoteSegments(body string) string {
	matches := dramaScriptQuoteSegPattern.FindAllStringSubmatch(body, -1)
	if len(matches) == 0 {
		return strings.TrimSpace(strings.Trim(body, "“”\"'「」"))
	}
	parts := []string{}
	for _, m := range matches {
		seg := ""
		for i := 1; i < len(m); i++ {
			if m[i] != "" {
				seg = strings.TrimSpace(m[i])
				break
			}
		}
		if seg != "" {
			parts = append(parts, seg)
		}
	}
	var b strings.Builder
	for i, p := range parts {
		if i > 0 {
			prev := b.String()
			pr, _ := lastRuneOfString(prev)
			nr, _ := firstRuneOfString(p)
			if !strings.ContainsRune("。！？!?，,—；;、", pr) && !strings.ContainsRune("。！？!?，,、", nr) {
				b.WriteString("，")
			}
		}
		b.WriteString(p)
	}
	return strings.TrimSpace(b.String())
}

func lastRuneOfString(s string) (rune, bool) {
	r := []rune(strings.TrimSpace(s))
	if len(r) == 0 {
		return 0, false
	}
	return r[len(r)-1], true
}

func firstRuneOfString(s string) (rune, bool) {
	r := []rune(strings.TrimSpace(s))
	if len(r) == 0 {
		return 0, false
	}
	return r[0], true
}

// dramaParseSmallChineseInt 解析阿拉伯数字或 1–99 的汉字数字（十、十二、二十、三十五、五十、两等），无法解析返回 0。
func dramaParseSmallChineseInt(s string) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	digits := map[rune]int{'一': 1, '二': 2, '两': 2, '三': 3, '四': 4, '五': 5, '六': 6, '七': 7, '八': 8, '九': 9, '〇': 0, '零': 0}
	r := []rune(s)
	if len(r) == 1 {
		if v, ok := digits[r[0]]; ok {
			return v
		}
		return 0
	}
	tenIdx := slices.Index(r, '十')
	if tenIdx < 0 {
		// 支持「二十余」之类纯数字组合仅当所有字都是数字时求和（简单两位「二三」不常见，忽略）
		return 0
	}
	tens := 1
	if tenIdx > 0 {
		v, ok := digits[r[tenIdx-1]]
		if !ok || v == 0 {
			return 0
		}
		tens = v
	}
	ones := 0
	if tenIdx+1 < len(r) {
		v, ok := digits[r[tenIdx+1]]
		if !ok {
			return 0
		}
		ones = v
	}
	return tens*10 + ones
}

var dramaSentenceClauseRe = regexp.MustCompile(`[。！？!?；;，,]`)

var dramaPastAgeEventRe = regexp.MustCompile(`^(?:他|她)?(?:\d{1,3}|[一二三四五六七八九十]{1,3})岁(?:时|那年)?(?:被|就|已|才|便|遭|因|流落|逃|拜|入|丧|失去|随)`)

func dramaStripMemoryAndRelationClauses(text string) string {
	kept := []string{}
	for _, seg := range dramaSentenceClauseRe.Split(text, -1) {
		seg = strings.TrimSpace(seg)
		if seg == "" {
			continue
		}
		if containsDramaAny(seg, "幼时", "童年", "小时候", "少时", "少年时", "年幼时", "儿时", "昔年", "当年他", "小时候他") {
			continue
		}
		// 「他五岁被逐出师门」「十岁时母亲去世」「五岁便流落街头」是往事经历而非当前年龄
		if dramaPastAgeEventRe.MatchString(seg) {
			continue
		}
		kept = append(kept, seg)
	}
	out := strings.Join(kept, "，")
	// 领属/关系修饰语（「女帝身边的贴身侍卫长」「他是女主的师兄」）不代表本人的性别年龄，剥掉关系主体短语
	relPatterns := []*regexp.Regexp{
		regexp.MustCompile(`(?:女主|女帝|男主|男帝|皇帝|王爷|师尊|师父|师傅|掌门|帮主|教主|魔尊|仙尊|将军|盟主|师姐|师妹|师兄|师弟)[^，。；]{0,4}身边(?:的)?`),
		regexp.MustCompile(`((?:女主|女帝|男主|男帝|师父|师尊|王爷|皇帝|帮主|掌门)[^，。；]{0,3}的)((?:师兄|师弟|师姐|师妹|贴身|侍卫|护卫|跟班|徒弟|弟子|部下|手下|随从|仆人|对手|父亲|母亲|叔父))`),
	}
	out = relPatterns[0].ReplaceAllString(out, "")
	out = relPatterns[1].ReplaceAllString(out, "${2}")
	return out
}

var dramaSceneLandmarkOrder = []string{
	"丙字台", "甲字台", "乙字台", "擂台", "演武场", "老槐树", "杂役院", "黑风岭", "绝壁", "雪谷", "山道", "山门",
	"议事厅", "大殿", "正殿", "后山", "竹林", "寒潭", "悬崖", "试炼场", "内门广场", "外门广场", "长老殿", "剑阁",
}

func dramaScenePlacePart(scene string) string {
	s := strings.TrimSpace(scene)
	s = strings.TrimPrefix(s, "【场景：")
	s = strings.TrimPrefix(s, "【")
	s = strings.TrimSuffix(s, "】")
	s = strings.TrimPrefix(s, "场景：")
	for _, sep := range []string{"·", "•", "（", "("} {
		if idx := strings.Index(s, sep); idx > 0 {
			s = s[:idx]
		}
	}
	return strings.TrimSpace(s)
}

func dramaSceneAnchorKey(scene string) string {
	place := dramaScenePlacePart(scene)
	for _, lm := range dramaSceneLandmarkOrder {
		if strings.Contains(place, lm) {
			return lm
		}
	}
	r := []rune(dramaHanOnlyString(place))
	if len(r) > 4 {
		return string(r[:4])
	}
	return string(r)
}

func dramaSceneKeyCompatible(a, b string) bool {
	pa, pb := dramaScenePlacePart(a), dramaScenePlacePart(b)
	if pa == "" || pb == "" {
		return true
	}
	if pa == pb || strings.Contains(pa, pb) || strings.Contains(pb, pa) {
		return true
	}
	ka, kb := dramaSceneAnchorKey(pa), dramaSceneAnchorKey(pb)
	if ka != "" && ka == kb {
		return true
	}
	// 同一村落/院落内的子地标（如杂役院与老槐树）兼容；演武场与丙字台同理
	for _, group := range []string{"杂役院", "演武场", "丙字台"} {
		if strings.Contains(pa, group) && strings.Contains(pb, group) {
			return true
		}
	}
	return false
}

func normalizeDramaPlanDurations(p *dramaScriptPlan, paceStyle string) {
	if p == nil {
		return
	}
	for i := range p.Shots {
		if strings.TrimSpace(p.Shots[i].Dialogue) == "" {
			p.Shots[i].DialogueStartSec = 0
		} else if p.Shots[i].DialogueStartSec < 0 {
			p.Shots[i].DialogueStartSec = 0
		}
		p.Shots[i].DurationSec = dramaPlannedShotDuration(p.Shots[i].DurationSec, p.Shots[i].Dialogue, p.Shots[i].DialogueStartSec, paceStyle)
	}
}

var dramaOffscreenVoiceClausePattern = regexp.MustCompile(`(?:画外|场外)[^，。；\n]{0,14}`)

var dramaEveryoneSilentRe = regexp.MustCompile(`都不开口|均不开口|都不说话|始终闭口|始终闭唇|全程紧闭|全程闭唇|嘴唇紧闭不说话|没人开口`)

var dramaSoundEventNouns = []string{
	"声音", "唱名声", "唱名", "判断声", "话音", "嗓音", "笑声", "喊声", "喊话声", "说笑声",
	"喝骂声", "怒喝声", "呵斥声", "呼喊声", "吆喝声", "说话声", "低语声", "嘶吼声", "惊呼声", "怒吼声", "歌声", "哭声", "叫骂声", "旁白", "画外音",
}

var dramaVisibleSpeechCues = []string{"开口", "张口", "张嘴", "嘴唇动", "唇形", "对口型", "贴着嘴唇"}

// dramaStripSoundOnlyClauses 按逗号/句号切子句，剔除仅描述某角色声音传来/响起的子句（如「孟苍的场外判断声响起」「执事的唱名声传遍擂台」），
// 保留真正描写该角色入画动作或张嘴表演的子句。
func dramaStripSoundOnlyClauses(text, name string) string {
	clauses := strings.FieldsFunc(text, func(r rune) bool { return r == '，' || r == ',' || r == '。' || r == '；' || r == ';' || r == '\n' })
	kept := make([]string, 0, len(clauses))
	for _, c := range clauses {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		hasSoundNoun := false
		for _, n := range dramaSoundEventNouns {
			if strings.Contains(c, n) {
				hasSoundNoun = true
				break
			}
		}
		hasVisible := false
		for _, v := range dramaVisibleSpeechCues {
			if strings.Contains(c, v) {
				hasVisible = true
				break
			}
		}
		if hasSoundNoun && !hasVisible {
			// 含声音/旁白名词且无可见唇部动作的子句均为听觉信息（如「内心旁白响起」「孟苍的场外判断声响起」），不进入视觉提示词
			continue
		}
		kept = append(kept, c)
	}
	return strings.Join(kept, "，")
}

// dramaSpeakerDepictedInPrompt 判断画面提示词里是否真的把说话人本人画在镜头内（排除「画外传来某某的声音」「某某的唱名声响起」等纯声音提及）。
func dramaSpeakerDepictedInPrompt(speaker string, prompts ...string) bool {
	sp := strings.TrimSpace(speaker)
	if sp == "" || sp == "旁白" {
		return false
	}
	short := strings.TrimSpace(dramaAssetShortAlias(sp))
	for _, p := range prompts {
		t := dramaStripSoundOnlyClauses(p, sp)
		if short != "" && short != sp {
			t = dramaStripSoundOnlyClauses(t, short)
		}
		t = dramaOffscreenVoiceClausePattern.ReplaceAllString(t, "")
		t = strings.NewReplacer(
			sp+"的声音", "", sp+"的旁白", "",
			short+"的声音", "", short+"的旁白", "",
		).Replace(t)
		if strings.Contains(t, sp) {
			return true
		}
		if short != "" && short != sp && len([]rune(short)) >= 2 && strings.Contains(t, short) {
			return true
		}
	}
	return false
}

func dramaPromptMentionsName(prompt, name string) bool {
	p := strings.TrimSpace(prompt)
	n := strings.TrimSpace(name)
	if p == "" || n == "" {
		return false
	}
	if strings.Contains(p, n) {
		return true
	}
	short := strings.TrimSpace(dramaAssetShortAlias(n))
	return short != "" && short != n && len([]rune(short)) >= 2 && strings.Contains(p, short)
}

// dramaSpeakerDepictedOnScreen 说话人是否在镜头出镜名单或画面提示词里明确出镜（用于区分「内心独白出镜」与「纯画外旁白」）。
func dramaSpeakerDepictedOnScreen(speaker string, names []string, prompts ...string) bool {
	if dramaCharacterListContains(names, speaker) {
		return true
	}
	return dramaSpeakerDepictedInPrompt(speaker, prompts...)
}

var dramaVOVisualShieldReplacer = strings.NewReplacer(
	"不做说话口型", "\x00S00\x00", "不做口型", "\x00S01\x00", "不对口型", "\x00S02\x00",
	"不张口说话", "\x00S03\x00", "不张嘴说话", "\x00S04\x00", "严禁张口说话", "\x00S05\x00",
	"严禁开口说话", "\x00S06\x00", "禁止张口说话", "\x00S07\x00", "禁止开口说话", "\x00S08\x00",
	"严禁张嘴", "\x00S09\x00", "禁止张嘴", "\x00S0A\x00", "不张口", "\x00S0B\x00", "不张嘴", "\x00S0C\x00",
	"不开口", "\x00S0D\x00", "不动嘴", "\x00S0E\x00", "不动口", "\x00S0F\x00", "不说话", "\x00S0G\x00",
	"嘴唇紧闭", "\x00S0H\x00", "嘴唇闭合", "\x00S0I\x00", "双唇紧闭", "\x00S0J\x00", "双唇闭合", "\x00S0K\x00",
	"双唇紧抿", "\x00S0L\x00", "唇角微抿", "\x00S0M\x00", "双唇始终紧闭", "\x00S0N\x00", "嘴唇全程紧闭", "\x00S0O\x00",
)

var dramaVOVisualUnshieldReplacer = strings.NewReplacer(
	"\x00S00\x00", "不做说话口型", "\x00S01\x00", "不做口型", "\x00S02\x00", "不对口型",
	"\x00S03\x00", "不张口说话", "\x00S04\x00", "不张嘴说话", "\x00S05\x00", "严禁张口说话",
	"\x00S06\x00", "严禁开口说话", "\x00S07\x00", "禁止张口说话", "\x00S08\x00", "禁止开口说话",
	"\x00S09\x00", "严禁张嘴", "\x00S0A\x00", "禁止张嘴", "\x00S0B\x00", "不张口", "\x00S0C\x00", "不张嘴",
	"\x00S0D\x00", "不开口", "\x00S0E\x00", "不动嘴", "\x00S0F\x00", "不动口", "\x00S0G\x00", "不说话",
	"\x00S0H\x00", "嘴唇紧闭", "\x00S0I\x00", "嘴唇闭合", "\x00S0J\x00", "双唇紧闭", "\x00S0K\x00", "双唇闭合",
	"\x00S0L\x00", "双唇紧抿", "\x00S0M\x00", "唇角微抿", "\x00S0N\x00", "双唇始终紧闭", "\x00S0O\x00", "嘴唇全程紧闭",
)

var dramaVOVisualMouthReplacer = strings.NewReplacer(
	"唇部自然开合贴合本镜台词", "双唇紧闭",
	"唇部开合贴合本镜台词", "双唇紧闭",
	"唇部自然开合贴合后半句台词", "双唇紧闭",
	"唇部开合贴合后半句台词", "双唇紧闭",
	"唇部开合贴合台词", "双唇紧闭",
	"薄唇自然开合", "双唇紧闭",
	"薄唇开合", "双唇紧闭",
	"照原台词开口说话", "双唇紧闭",
	"唇部开合说话", "双唇紧闭不语",
	"嘴唇开合说话", "双唇紧闭不语",
	"唇部自然开合贴合台词", "嘴唇紧闭",
	"唇部开合清晰贴合台词", "嘴唇紧闭",
	"唇形随话语自然开合", "双唇紧闭",
	"自然开口说话", "双唇紧闭",
	"唇部自然开合", "嘴唇紧闭",
	"嘴唇自然开合", "嘴唇紧闭",
	"唇部开合", "嘴唇紧闭",
	"嘴唇开合", "嘴唇紧闭",
	"嘴唇自然活动", "嘴唇紧闭",
	"唇部活动", "嘴唇紧闭",
	"唇形自然", "双唇自然闭合",
	"唇形清晰", "唇线清晰",
	"张口说话", "双唇紧闭",
	"张嘴说话", "双唇紧闭",
	"开口说话", "双唇紧闭",
	"开口说道", "唇角微抿",
	"开口说", "唇角微抿",
	"随即开口", "唇角微抿",
	"开口惊呼", "面露惊色",
	"嘴唇微张", "双唇紧抿",
	"双唇微张", "双唇紧抿",
	"嘴巴张开", "嘴唇紧闭",
	"嘴唇张开", "嘴唇紧闭",
	"正在说话的自然神情", "凝神专注的神情",
	"继续说话时的专注神情", "凝神专注的神情",
	"说话口型", "细微表情",
	"说话声", "呼吸声",
	"一番狠话", "一抹狠意",
	"把话说完", "做完动作",
	"说完", "片刻后",
	"张嘴", "抿唇",
	"张口", "抿唇",
)

// dramaCleanVoiceoverVisualText 把画外音/内心独白/无台词画面的视觉提示词里的张嘴说话词清洗为闭唇表演词；
// 先用占位符保护「严禁张口」「嘴唇紧闭」等否定句与已有闭唇句，绝不把禁止张嘴误替换成禁止闭嘴。
func dramaCleanVoiceoverVisualText(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return s
	}
	s = dramaVOVisualShieldReplacer.Replace(s)
	s = dramaVOVisualMouthReplacer.Replace(s)
	s = dramaVOVisualUnshieldReplacer.Replace(s)
	s = strings.NewReplacer("紧闭说话", "紧闭", "紧闭开口", "紧闭", "闭合说话", "闭合", "紧抿说话", "紧抿", "紧闭地说", "紧闭", "紧闭下说", "紧闭", "贴合本镜台词", "", "贴合后半句台词", "", "贴合台词", "", "照原台词", "", "语气里带一点沙砾感", "").Replace(s)
	for _, dup := range []string{
		"双唇紧闭，嘴唇紧闭", "嘴唇紧闭，双唇紧闭", "双唇紧闭，双唇紧闭", "嘴唇紧闭，嘴唇紧闭", "双唇紧闭，双唇自然闭合",
	} {
		for strings.Contains(s, dup) {
			s = strings.ReplaceAll(s, dup, "双唇紧闭")
		}
	}
	s = strings.NewReplacer("，，", "，", "。。", "。", "，。", "。", "。，", "。").Replace(s)
	return strings.TrimSpace(s)
}

func dramaStripHanSpanFromText(text, dropHan string) string {
	target := []rune(dropHan)
	if len(target) == 0 || strings.TrimSpace(text) == "" {
		return text
	}
	r := []rune(text)
	n := len(r)
	cleanJoin := func(s string) string {
		s = strings.TrimLeft(strings.TrimSpace(s), "，,、。！？!?；;：: \t")
		for k := 0; k < 3; k++ {
			prev := s
			s = strings.NewReplacer("，，", "，", "。。", "。", "！！", "！", "？？", "？", "，。", "。", "。，", "。", "！，", "！", "？，", "？").Replace(s)
			if s == prev {
				break
			}
		}
		return strings.TrimSpace(s)
	}
	for start := 0; start < n; start++ {
		if !isHanRune(r[start]) || r[start] != target[0] {
			continue
		}
		ti, end := 0, start
		for i := start; i < n && ti < len(target); i++ {
			if !isHanRune(r[i]) {
				continue
			}
			if r[i] != target[ti] {
				ti = -1
				break
			}
			ti++
			end = i
		}
		if ti == len(target) {
			out := append([]rune(nil), r[:start]...)
			out = append(out, r[end+1:]...)
			return cleanJoin(string(out))
		}
	}
	return text
}

var dramaDanglingEndRunes = "的把让被在对与和是了着将向从而但及"
var dramaAvoidSplitWordSet = map[string]bool{"出去": true, "进来": true, "下来": true, "起来": true, "过去": true, "出来": true, "回去": true, "听见": true, "看到": true, "知道": true, "说话": true, "时候": true, "心里": true, "自己": true, "什么": true, "怎么": true, "这个": true, "已经": true, "现在": true, "还是": true, "就是": true, "因为": true, "所以": true, "如果": true, "但是": true, "而且": true, "突然": true, "直接": true, "终于": true, "根本": true, "一点": true, "一下": true}

func dramaAvoidFunctionWordCut(r []rune, cut int) int {
	if len(r) < 4 {
		return cut
	}
	clamp := func(c int) int {
		if c < 2 {
			return 2
		}
		if c > len(r) {
			return len(r)
		}
		return c
	}
	cut = clamp(cut)
	isDangling := func(ch rune) bool { return strings.ContainsRune(dramaDanglingEndRunes, ch) }
	bestC := cut
	bestScore := math.MaxFloat64
	for _, delta := range []int{0, -1, 1, -2, 2, -3, 3, -4, 4, -5, 5} {
		c := clamp(cut + delta)
		score := math.Abs(float64(delta)) * 0.2
		if isDangling(r[c-1]) {
			score += 100 // 本段严禁以虚词「的/把/让/被/在…」结尾
		}
		if c < len(r) && isDangling(r[c]) {
			score += 25 // 下一段尽量避免以虚词开头
		}
		if score < bestScore-1e-9 {
			bestScore = score
			bestC = c
		}
	}
	return clamp(bestC)
}

func dramaHanLCSRatio(lh, sh string) float64 {
	lr := []rune(lh)
	sr := []rune(sh)
	if len(lr) == 0 || len(sr) == 0 {
		return 0
	}
	prev := make([]int, len(sr)+1)
	cur := make([]int, len(sr)+1)
	for i := 1; i <= len(lr); i++ {
		for j := 1; j <= len(sr); j++ {
			if lr[i-1] == sr[j-1] {
				cur[j] = prev[j-1] + 1
			} else if prev[j] >= cur[j-1] {
				cur[j] = prev[j]
			} else {
				cur[j] = cur[j-1]
			}
		}
		prev, cur = cur, prev
		for k := range cur {
			cur[k] = 0
		}
	}
	return float64(prev[len(sr)]) / float64(max(1, len(lr)))
}

// dramaBigramRecallSet 计算 target 去重二字组在 corpus 中的召回率（2–4 字短句同样可用）。
func dramaBigramRecallSet(target, corpus string) float64 {
	r := []rune(dramaHanOnlyString(target))
	c := dramaHanOnlyString(corpus)
	if len(r) == 0 {
		return 1
	}
	if strings.Contains(c, string(r)) {
		return 1
	}
	if len(r) < 2 {
		return 0
	}
	seen := map[string]bool{}
	hit := 0
	for i := 0; i+2 <= len(r); i++ {
		bg := string(r[i : i+2])
		if seen[bg] {
			continue
		}
		seen[bg] = true
		if strings.Contains(c, bg) {
			hit++
		}
	}
	if len(seen) == 0 {
		return 0
	}
	return float64(hit) / float64(len(seen))
}

// dramaChunkScriptDialogueVerbatim 将超长台词按原文字符边界切成若干段：拼接所有段与原文逐字 100% 一致（含标点）。
// 逐镜 TTS 需要自然气口：优先在标点之后切（不在「说起话来|却慢条斯理」这类分句中间硬砍），同时让各段字数尽量均衡（避免 22+5 头重脚轻）。
func dramaChunkScriptDialogueVerbatim(text string, limit int) []string {
	trimmed := strings.TrimSpace(text)
	r := []rune(trimmed)
	if limit <= 0 || dramaHanOnlyCount(trimmed) <= limit {
		return []string{trimmed}
	}
	isPunct := func(ch rune) bool { return strings.ContainsRune("，,。！？!?；;、：:…", ch) }
	hanPrefix := make([]int, len(r)+1)
	cuts := []int{}
	for i, ch := range r {
		hanPrefix[i+1] = hanPrefix[i]
		if isHanRune(ch) {
			hanPrefix[i+1]++
		}
		if isPunct(ch) {
			// 连续标点（如？！、……）只在整串标点后作为气口
			if i+1 >= len(r) || !isPunct(r[i+1]) {
				cuts = append(cuts, i+1)
			}
		}
	}
	totalHan := hanPrefix[len(r)]
	if totalHan == 0 {
		return []string{trimmed}
	}

	// DP 最小代价分段：严格保证每段汉字数 <= limit（不触发 lint 超限 LLM 返工），优先标点气口、少切、字数均衡
	segCount := (totalHan + limit - 1) / limit
	targetAvg := float64(totalHan) / float64(max(1, segCount))
	const inf = math.MaxFloat64
	n := len(r)
	dp := make([]float64, n+1)
	prev := make([]int, n+1)
	for i := range dp {
		dp[i] = inf
		prev[i] = -1
	}
	dp[0] = 0
	cutSet := map[int]bool{}
	for _, c := range cuts {
		cutSet[c] = true
	}
	isDangling := func(ch rune) bool { return strings.ContainsRune(dramaDanglingEndRunes, ch) }
	for start := 0; start < n; start++ {
		if dp[start] == inf {
			continue
		}
		ends := []int{}
		bestHard := -1
		for _, c := range cuts {
			if c <= start {
				continue
			}
			h := hanPrefix[c] - hanPrefix[start]
			if h > limit {
				break
			}
			if h >= 2 || c == n {
				ends = append(ends, c)
			}
		}
		for i := start + 1; i <= n; i++ {
			if hanPrefix[i]-hanPrefix[start] > limit {
				break
			}
			bestHard = i
		}
		if bestHard > start {
			hEnd := bestHard
			for hEnd < n && isPunct(r[hEnd]) {
				hEnd++
			}
			if hEnd < n && !cutSet[hEnd] {
				adj := start + dramaAvoidFunctionWordCut(r[start:hEnd], hEnd-start)
				// 退避后仍不超汉字上限才采用（避免调整位置带来重复子串）
				if adj > start && hanPrefix[adj]-hanPrefix[start] <= limit {
					hEnd = adj
				}
			}
			if hEnd > start {
				exists := false
				for _, e := range ends {
					if e == hEnd {
						exists = true
						break
					}
				}
				if !exists {
					ends = append(ends, hEnd)
				}
			}
		}
		for _, end := range ends {
			h := hanPrefix[end] - hanPrefix[start]
			if h <= 0 || h > limit {
				continue
			}
			punctCut := cutSet[end] || end == n
			pen := 3.0 // 每多切一段的固定成本
			if punctCut {
				// 优先句号/感叹号/问号等完整语气收尾，其次逗号/顿号气口
				lastCh := r[end-1]
				if !strings.ContainsRune("。！？!?…", lastCh) && end < n {
					pen += 0.4
				}
			} else {
				pen += 18.0 // 无标点硬切重罚，仅在无可用气口组合时兜底
				if end > 0 && end < n && dramaAvoidSplitWordSet[string(r[end-1:end+1])] {
					pen += 12.0 // 避免从「出去/起来/听见」等高频双字词中间劈开
				}
			}
			diff := float64(h) - targetAvg
			pen += 0.35 * diff * diff / max(4.0, targetAvg)
			if h < 4 && end != n {
				pen += float64(4-h) * 8.0 // 避免 1–3 字极短碎段
			}
			if isDangling(r[end-1]) {
				pen += 30.0
			}
			if end < n && isDangling(r[end]) {
				pen += 8.0
			}
			cand := dp[start] + pen
			if cand < dp[end]-1e-9 {
				dp[end] = cand
				prev[end] = start
			}
		}
	}
	if prev[n] < 0 {
		// 理论不可达（bestHard 恒有解），防御性退回纯字数切
		out := []string{}
		for s := 0; s < n; {
			h, e := 0, s
			for e < n && h < limit {
				if isHanRune(r[e]) {
					h++
				}
				e++
			}
			out = append(out, string(r[s:e]))
			s = e
		}
		return out
	}
	parts := []string{}
	for cur := n; cur > 0; cur = prev[cur] {
		parts = append(parts, string(r[prev[cur]:cur]))
	}
	slices.Reverse(parts)
	return parts
}

func dramaSpeakerSameCharacter(a, b string) bool {
	ca, cb := dramaAssetCanonicalName(a), dramaAssetCanonicalName(b)
	if ca != "" && ca == cb {
		return true
	}
	sa, sb := dramaAssetShortAlias(a), dramaAssetShortAlias(b)
	return sa != "" && sa == sb
}

func dramaShotHasSpecificSpeaker(s dramaScriptShot, isKnownChar func(string) bool) bool {
	sp := strings.TrimSpace(s.SpeakerName)
	if sp == "" || sp == "角色" || sp == "未指定" || sp == "旁白" || sp == "说话人" {
		return false
	}
	if isKnownChar == nil {
		return true
	}
	return isKnownChar(sp) || isKnownChar(dramaAssetShortAlias(sp))
}

func dramaCleanSceneNameForPlan(s string) string {
	return strings.TrimSpace(dramaScenePlacePart(s))
}

// alignLineSpeakerName 将剧本行说话人映射到分镜里一致使用的角色名（兼容资产名「孟苍（白须长老）」而剧本写「孟苍」或反向）。
func alignLineSpeakerName(rawSpeaker string, shots []dramaScriptShot, isKnownChar func(string) bool) string {
	rawSpeaker = strings.TrimSpace(rawSpeaker)
	if rawSpeaker == "" || rawSpeaker == "旁白" {
		return "旁白"
	}
	charKnown := func(n string) bool {
		if n == "" {
			return false
		}
		if isKnownChar == nil {
			return true
		}
		return isKnownChar(n) || isKnownChar(dramaAssetShortAlias(n))
	}
	if charKnown(rawSpeaker) {
		return rawSpeaker
	}
	// 在现有镜头的说话人与出镜名单里找括号别名一致且已知的角色全名
	for _, s := range shots {
		candidates := append([]string{s.SpeakerName}, s.CharacterNames...)
		for _, c := range candidates {
			if speaker := strings.TrimSpace(c); charKnown(speaker) && dramaSpeakerSameCharacter(speaker, rawSpeaker) {
				return speaker
			}
		}
	}
	return rawSpeaker
}

type dramaScriptAlignMatch struct {
	si int
	lj int
}

func computeDramaScriptShotAlignments(work []dramaScriptShot, lines []dramaScriptLine, lineSpeakers []string, isKnownChar func(string) bool) []dramaScriptAlignMatch {
	n, m := len(work), len(lines)
	if n == 0 || m == 0 {
		return nil
	}
	charKnown := func(name string) bool {
		if name == "" {
			return false
		}
		if isKnownChar == nil {
			return true
		}
		return isKnownChar(name) || isKnownChar(dramaAssetShortAlias(name))
	}
	w := make([][]float64, n)
	for i := 0; i < n; i++ {
		w[i] = make([]float64, m)
		sh := &work[i]
		shHan := dramaHanOnlyString(sh.Dialogue)
		for j := 0; j < m; j++ {
			w[i][j] = -1e9
			if shHan == "" {
				continue
			}
			ln := lines[j]
			lHan := dramaHanOnlyString(ln.Text)
			if lHan == "" {
				continue
			}
			// 说话人硬隔离：具体角色 A 的台词绝不吸进具体角色 B 的说话镜头
			knownSp := dramaShotHasSpecificSpeaker(*sh, isKnownChar)
			lnSpIsChar := ln.Speaker != "旁白" && !dramaIsNonCharacterSpeakerLabel(ln.Speaker)
			if lnSpIsChar && knownSp && !dramaSpeakerSameCharacter(sh.SpeakerName, lineSpeakers[j]) {
				continue
			}
			if ln.Speaker == "旁白" && strings.EqualFold(strings.TrimSpace(sh.DialogueMode), "onscreen") && sh.SpeakerName != "" && knownSp {
				continue
			}
			containsFull := strings.Contains(shHan, lHan)
			cov := dramaBigramRecallSet(lHan, shHan)
			if strings.Contains(shHan, lHan) && len([]rune(lHan)) < 2 {
				cov = 1
			}
			lcs := dramaHanLCSRatio(lHan, shHan)
			if !containsFull && cov < 0.08 && lcs < 0.14 {
				continue
			}
			spScore := 0.0
			if ln.Speaker == "旁白" {
				if strings.EqualFold(sh.DialogueMode, "voiceover") {
					spScore = 0.5
				} else {
					spScore = 0.1
				}
			} else if knownSp {
				spScore = 1.0
			}
			modeScore := -0.2
			if ln.IsVoiceover == strings.EqualFold(sh.DialogueMode, "voiceover") {
				modeScore = 0.5
			}
			sceneScore := 0.0
			if dramaSceneKeyCompatible(sh.SceneName, ln.Scene) && strings.TrimSpace(sh.SceneName) != "" {
				sceneScore = 0.3
			}
			posPrior := 0.8 * (1.0 - math.Abs(float64(j)/float64(max(1, m-1))-float64(i)/float64(max(1, n-1))))
			base := 3.0*lcs + 2.5*cov + spScore + modeScore + sceneScore + posPrior
			if shHan == lHan {
				base += 50.0
			} else if containsFull {
				base += 3.5
			}
			w[i][j] = math.Round(base*10000) / 10000
		}
		_ = charKnown
	}

	const negInf = -1e18
	const skipGain = 2.6
	dp := make([][]float64, m+1)
	choice := make([][]int, m+1) // 0 skipShot, 1 skipLine, 2 match
	for j := 0; j <= m; j++ {
		dp[j] = make([]float64, n+1)
		choice[j] = make([]int, n+1)
		for i := 0; i <= n; i++ {
			dp[j][i] = negInf
		}
		dp[j][0] = 0
		choice[j][0] = 1
	}
	for i := 0; i <= n; i++ {
		dp[0][i] = 0
		choice[0][i] = 0
	}
	for i := 1; i <= n; i++ {
		for j := 1; j <= m; j++ {
			best := dp[j][i-1]
			how := 0
			if cand := dp[j-1][i]; cand > best+1e-9 {
				best = cand
				how = 1
			}
			if w[i-1][j-1] > -100 {
				cand := dp[j-1][i-1] + (w[i-1][j-1] - skipGain)
				if cand > 0 && cand > best+1e-9 {
					best = cand
					how = 2
				}
			}
			dp[j][i] = best
			choice[j][i] = how
		}
	}
	matchesRev := []dramaScriptAlignMatch{}
	i, j := n, m
	for i > 0 || j > 0 {
		if i == 0 {
			j--
			continue
		}
		if j == 0 {
			i--
			continue
		}
		switch choice[j][i] {
		case 2:
			matchesRev = append(matchesRev, dramaScriptAlignMatch{si: i - 1, lj: j - 1})
			i--
			j--
		case 1:
			j--
		default:
			i--
		}
	}
	slices.Reverse(matchesRev)
	return matchesRev
}

// dramaScriptAlignContext 封装对齐上下文，统一决定说话人、发声模式、场景与首尾帧画面文本。
type dramaScriptAlignContext struct {
	paceStyle     string
	spec          dramaPaceSpec
	isKnownChar   func(string) bool
	allowOnscreen func(string) bool
	work          []dramaScriptShot
	sceneCastFn   func(string) []string
	curLineIdx    int
}

func (c *dramaScriptAlignContext) castForScene(scene string) []string {
	if c.sceneCastFn != nil {
		return c.sceneCastFn(scene)
	}
	out := []string{}
	for _, s := range c.work {
		if scene != "" && s.SceneName != "" && !dramaSceneKeyCompatible(scene, s.SceneName) {
			continue
		}
		for _, cn := range s.CharacterNames {
			cn = strings.TrimSpace(cn)
			if cn != "" && !dramaIsNonCharacterSpeakerLabel(cn) && !slices.Contains(out, cn) {
				out = append(out, cn)
			}
		}
	}
	return out
}

func newDramaScriptAlignContext(p *dramaScriptPlan, isKnownChar func(string) bool, paceStyle string, allowOnscreen []func(string) bool) *dramaScriptAlignContext {
	c := &dramaScriptAlignContext{
		paceStyle:   paceStyle,
		spec:        dramaPaceSpecFor(paceStyle),
		isKnownChar: isKnownChar,
		work:        append([]dramaScriptShot(nil), p.Shots...),
	}
	c.allowOnscreen = nil
	if len(allowOnscreen) > 0 && allowOnscreen[0] != nil {
		c.allowOnscreen = allowOnscreen[0]
	}
	return c
}

func (c *dramaScriptAlignContext) charKnown(n string) bool {
	if strings.TrimSpace(n) == "" {
		return false
	}
	if c.isKnownChar == nil {
		return true
	}
	return c.isKnownChar(n) || c.isKnownChar(dramaAssetShortAlias(n))
}

// dramaStripCrossSceneNames 对齐前仅做跨场人名与名单剥离（不动闭唇/唱名声等声画线索，避免干扰逐字对齐器的声画模式判定）。
// 判定条件刻意保守：该角色在剧本其它场有台词、在本场所有原始剧本行（含动作描述与台词正文）中均未被提及。
// 清洗时从首帧/视频提示词中彻底移除其姓名子句（不写「不要出现X」等否定提示，避免生图模型被角色名 token 反向诱导）。
func dramaStripCrossSceneNames(p *dramaScriptPlan, script string, rawLines []dramaScriptLine) {
	if p == nil || len(p.Shots) == 0 || len(rawLines) == 0 {
		return
	}
	sceneOrder := []string{}
	sceneRaw := map[string][]string{}
	curScene := ""
	for _, rawLine := range strings.Split(script, "\n") {
		ln := strings.TrimSpace(rawLine)
		if ln == "" || strings.HasPrefix(ln, "#") {
			continue
		}
		if strings.HasPrefix(ln, "【") {
			if m := dramaBracketScenePattern.FindStringSubmatch(ln); m != nil {
				curScene = strings.TrimSpace(m[1])
				if _, ok := sceneRaw[curScene]; !ok {
					sceneOrder = append(sceneOrder, curScene)
					sceneRaw[curScene] = []string{}
				}
			}
			continue
		}
		if m := dramaBracketLinePattern.FindStringSubmatch(ln); m == nil {
			if sepIdx := strings.IndexAny(ln, "：:"); sepIdx > 0 {
				speaker := strings.TrimSpace(ln[:sepIdx])
				if speaker == "场景" {
					body := strings.TrimSpace(ln[sepIdx+1:])
					curScene = body
					if _, ok := sceneRaw[curScene]; !ok {
						sceneOrder = append(sceneOrder, curScene)
						sceneRaw[curScene] = []string{}
					}
					continue
				}
			}
		}
		if curScene != "" {
			if _, ok := sceneRaw[curScene]; !ok {
				sceneOrder = append(sceneOrder, curScene)
			}
			sceneRaw[curScene] = append(sceneRaw[curScene], ln)
		}
	}
	if len(sceneOrder) < 2 {
		return // 单场剧本不存在跨场串人
	}
	speakerSet := map[string]bool{}
	speakers := []string{}
	for _, l := range rawLines {
		sp := strings.TrimSpace(l.Speaker)
		if sp == "" || dramaIsNonCharacterSpeakerLabel(sp) || len([]rune(sp)) < 2 || speakerSet[sp] {
			continue
		}
		speakerSet[sp] = true
		speakers = append(speakers, sp)
	}

	for i := range p.Shots {
		s := &p.Shots[i]
		scName := strings.TrimSpace(s.SceneName)
		if scName == "" {
			continue
		}
		matchedScenes := []string{}
		for _, k := range sceneOrder {
			if k == scName || (len([]rune(k)) >= 2 && strings.Contains(scName, k)) || (len([]rune(scName)) >= 2 && strings.Contains(k, scName)) {
				matchedScenes = append(matchedScenes, k)
			}
		}
		if len(matchedScenes) == 0 {
			continue
		}
		rawText := strings.Join(sceneRaw[matchedScenes[0]], "\n")
		if len(matchedScenes) > 1 {
			parts := make([]string, 0, len(matchedScenes))
			for _, k := range matchedScenes {
				parts = append(parts, strings.Join(sceneRaw[k], "\n"))
			}
			rawText = strings.Join(parts, "\n")
		}
		banned := map[string]bool{}
		allVis := strings.Join([]string{s.KeyframePrompt, s.VisualPrompt, s.Staging, s.Performance, s.EndState, s.CameraMove}, " ")
		for _, sp := range speakers {
			if sp == s.SpeakerName {
				continue
			}
			if !strings.Contains(rawText, sp) {
				// 只剥离画面提示/名单，不动该镜头自身的台词文本（Dialogue 由逐字对齐保证）
				if slices.Contains(s.CharacterNames, sp) || strings.Contains(allVis, sp) {
					banned[sp] = true
				}
			}
		}
		if len(banned) == 0 {
			continue
		}
		newChars := make([]string, 0, len(s.CharacterNames))
		for _, cn := range s.CharacterNames {
			if !banned[cn] {
				newChars = append(newChars, cn)
			}
		}
		s.CharacterNames = newChars
		s.KeyframePrompt, _ = dramaDropForeignCharClauses(s.KeyframePrompt, banned, newChars)
		s.VisualPrompt, _ = dramaDropForeignCharClauses(s.VisualPrompt, banned, newChars)
		s.Staging, _ = dramaDropForeignCharClauses(s.Staging, banned, newChars)
		s.Performance, _ = dramaDropForeignCharClauses(s.Performance, banned, newChars)
		s.EndState, _ = dramaDropForeignCharClauses(s.EndState, banned, newChars)
		if cmClean, cmDropped := dramaDropForeignCharClauses(s.CameraMove, banned, newChars); cmDropped {
			s.CameraMove = cleanDramaCameraMoveText(cmClean)
		}
		if strings.TrimSpace(s.KeyframePrompt) == "" {
			if len(newChars) > 0 {
				s.KeyframePrompt = scName + "场景画面，" + strings.Join(newChars, "、") + "自然入画"
			} else {
				s.KeyframePrompt = scName + "场景环境定场画面"
			}
		}
	}
}

// dramaStripCrossSceneLeakedCharacters 清洗大模型拆镜把「其他场次才登场的角色」幻觉写进本场镜头提示词与出镜名单的问题。
// 判定条件刻意保守：该角色在剧本其它场有台词、在本场所有原始剧本行（含动作描述与台词正文）中均未被提及。
// 清洗时从首帧/视频/站位/微表情/落幅/运镜提示词中彻底移除其姓名子句（不写「不要出现X」等否定提示，避免生图模型被角色名 token 反向诱导），
// 同时消除唇形自相矛盾；只做剥离与闭唇收敛，保留原画面细节，绝不凭空写入说话人名字。
func dramaStripCrossSceneLeakedCharacters(p *dramaScriptPlan, script string, rawLines []dramaScriptLine) {
	if p == nil || len(p.Shots) == 0 || strings.TrimSpace(script) == "" {
		return
	}
	sceneOrder := []string{}
	sceneRaw := map[string][]string{}
	curScene := ""
	for _, rawLine := range strings.Split(script, "\n") {
		ln := strings.TrimSpace(rawLine)
		if ln == "" || strings.HasPrefix(ln, "#") {
			continue
		}
		if strings.HasPrefix(ln, "【") {
			if m := dramaBracketScenePattern.FindStringSubmatch(ln); m != nil {
				curScene = strings.TrimSpace(m[1])
				if _, ok := sceneRaw[curScene]; !ok {
					sceneOrder = append(sceneOrder, curScene)
					sceneRaw[curScene] = []string{}
				}
			}
			continue
		}
		if m := dramaBracketLinePattern.FindStringSubmatch(ln); m == nil {
			if sepIdx := strings.IndexAny(ln, "：:"); sepIdx > 0 {
				speaker := strings.TrimSpace(ln[:sepIdx])
				if speaker == "场景" {
					body := strings.TrimSpace(ln[sepIdx+1:])
					curScene = body
					if _, ok := sceneRaw[curScene]; !ok {
						sceneOrder = append(sceneOrder, curScene)
						sceneRaw[curScene] = []string{}
					}
					continue
				}
			}
		}
		if curScene != "" {
			if _, ok := sceneRaw[curScene]; !ok {
				sceneOrder = append(sceneOrder, curScene)
			}
			sceneRaw[curScene] = append(sceneRaw[curScene], ln)
		}
	}
	speakerSet := map[string]bool{}
	speakers := []string{}
	for _, l := range rawLines {
		sp := strings.TrimSpace(l.Speaker)
		if sp == "" || dramaIsNonCharacterSpeakerLabel(sp) || len([]rune(sp)) < 2 || speakerSet[sp] {
			continue
		}
		speakerSet[sp] = true
		speakers = append(speakers, sp)
	}

	for i := range p.Shots {
		s := &p.Shots[i]
		scName := strings.TrimSpace(s.SceneName)
		scPrefix := ""
		if scName != "" {
			scPrefix = scName + "，"
		}
		banned := map[string]bool{}
		if len(sceneOrder) >= 2 && scName != "" {
			matchedScenes := []string{}
			for _, k := range sceneOrder {
				if k == scName || (len([]rune(k)) >= 2 && strings.Contains(scName, k)) || (len([]rune(scName)) >= 2 && strings.Contains(k, scName)) {
					matchedScenes = append(matchedScenes, k)
				}
			}
			if len(matchedScenes) > 0 {
				rawParts := make([]string, 0, len(matchedScenes))
				for _, k := range matchedScenes {
					rawParts = append(rawParts, strings.Join(sceneRaw[k], "\n"))
				}
				rawText := strings.Join(rawParts, "\n")
				for _, sp := range speakers {
					if sp == s.SpeakerName || strings.Contains(rawText, sp) {
						continue
					}
					allText := strings.Join([]string{s.KeyframePrompt, s.VisualPrompt, s.Staging, s.Performance, s.EndState, s.CameraMove}, " ")
					if slices.Contains(s.CharacterNames, sp) || strings.Contains(allText, sp) {
						banned[sp] = true
					}
				}
				// 跨场说话人原句在本场画面上必须走画外音，且其本人不得作为本场画面人物残留
				if spk := strings.TrimSpace(s.SpeakerName); spk != "" && !strings.Contains(rawText, spk) && strings.TrimSpace(s.Dialogue) != "" {
					s.DialogueMode = "voiceover"
					s.CharacterNames = filterCharsExcludingSpeaker(s.CharacterNames, spk)
					banned[spk] = true
				}
			}
		}
		newChars := make([]string, 0, len(s.CharacterNames))
		for _, cn := range s.CharacterNames {
			if cn = strings.TrimSpace(cn); cn != "" && !banned[cn] && !slices.Contains(newChars, cn) {
				newChars = append(newChars, cn)
			}
		}
		s.CharacterNames = newChars
		stageBan := map[string]bool{}
		for k := range banned {
			stageBan[k] = true
		}
		if s.DialogueMode == "voiceover" && strings.TrimSpace(s.SpeakerName) != "" && !slices.Contains(s.CharacterNames, s.SpeakerName) {
			stageBan[s.SpeakerName] = true
		}

		idx := i % 3
		prof := dramaDialogueActingProfile(s.Dialogue, s.Dialogue)
		isOnscreenSpeech := s.DialogueMode != "voiceover" && strings.TrimSpace(s.Dialogue) != "" && s.SpeakerName != "" && slices.Contains(s.CharacterNames, s.SpeakerName)

		// 1. 站位 staging（也进首帧与视频提示词，必须与最终出镜名单和唇形状态一致）
		stClean, _ := dramaDropForeignCharClauses(s.Staging, stageBan, s.CharacterNames)
		if isOnscreenSpeech {
			stClean = dramaEnsureOnscreenSpeechLips(stClean, false)
			if dramaHanOnlyCount(stClean) < 4 {
				stClean = "画面主体人物保持当前站位与对话朝向"
			}
			s.Staging = stClean
		} else {
			s.Staging = dramaCleanVoiceoverVisualText(stClean)
			if dramaHanOnlyCount(s.Staging) < 4 {
				if len(s.CharacterNames) > 0 {
					names := s.CharacterNames
					if len(names) > 2 {
						names = names[:2]
					}
					s.Staging = strings.Join(names, "、") + "位于画面主体位置，保持当前站位，双唇紧闭"
				} else {
					s.Staging = firstPricingNonEmpty(scName, "画面") + "环境陈设保持当前构图，光影自然流动"
				}
			}
		}

		// 2. 首帧与动态提示词（只做污染剥离与唇形互斥，保留原画面细节，绝不凭空写入说话人名字）
		kfClean, _ := dramaDropForeignCharClauses(s.KeyframePrompt, stageBan, s.CharacterNames)
		vpClean, _ := dramaDropForeignCharClauses(s.VisualPrompt, stageBan, s.CharacterNames)
		if isOnscreenSpeech {
			kfClean = dramaEnsureOnscreenSpeechLips(kfClean, false)
			if dramaHanOnlyCount(kfClean) < 5 {
				kfClean = dramaEnsureOnscreenSpeechLips(scPrefix+"画面主体人物"+prof.kfPoses[idx]+"，"+prof.emotion, false)
			}
			s.KeyframePrompt = kfClean
			vpClean = dramaEnsureOnscreenSpeechLips(vpClean, true)
			if dramaHanOnlyCount(vpClean) < 5 {
				vpClean = dramaEnsureOnscreenSpeechLips(scPrefix+prof.vpActs[idx]+"，衣摆与发丝随动作自然起伏", true)
			}
			s.VisualPrompt = vpClean
		} else {
			kfClean = dramaCleanVoiceoverVisualText(kfClean)
			if dramaHanOnlyCount(kfClean) < 4 {
				namesText := strings.Join(s.CharacterNames, "、")
				if namesText != "" {
					s.KeyframePrompt = scPrefix + namesText + "入画，双唇紧闭，保持当前姿态与站位构图，画面稳定"
				} else {
					s.KeyframePrompt = scPrefix + "环境陈设与光影自然流动，画面安静稳定"
				}
			} else {
				if len(s.CharacterNames) > 0 && !dramaClosedMouthCueInText(kfClean) {
					kfClean = strings.TrimRight(kfClean, "。；; ") + "，双唇紧闭"
				}
				s.KeyframePrompt = kfClean
			}
			vpClean = dramaCleanVoiceoverVisualText(vpClean)
			if dramaHanOnlyCount(vpClean) < 4 {
				namesText := strings.Join(s.CharacterNames, "、")
				if namesText != "" {
					namesText += "保持当前动作与站位，"
				}
				s.VisualPrompt = dramaCleanVoiceoverVisualText(scPrefix + namesText + "双唇紧闭神色专注，环境光影自然流动")
			} else {
				if !dramaClosedMouthCueInText(vpClean) {
					vpClean = strings.TrimRight(vpClean, "。；; ") + "，双唇紧闭"
				}
				s.VisualPrompt = vpClean
			}
		}

		// 3. 微表情 performance 与落幅 endState（均会拼入视频提示词，同样不能残留泄露人物或冲突唇形）
		pfClean, _ := dramaDropForeignCharClauses(s.Performance, stageBan, s.CharacterNames)
		edClean, _ := dramaDropForeignCharClauses(s.EndState, stageBan, s.CharacterNames)
		if isOnscreenSpeech {
			pfClean = dramaEnsureOnscreenSpeechLips(pfClean, false)
			if dramaHanOnlyCount(pfClean) < 4 {
				pfClean = dramaEnsureOnscreenSpeechLips(prof.emotion, false)
			}
			edClean = dramaEnsureOnscreenSpeechLips(edClean, false)
			if dramaHanOnlyCount(edClean) < 4 {
				edClean = dramaEnsureOnscreenSpeechLips(prof.endState[idx], false)
			}
		} else {
			pfClean = dramaCleanVoiceoverVisualText(pfClean)
			if dramaHanOnlyCount(pfClean) < 4 {
				pfClean = "眉心与眼神随对话内容细微牵动，双唇紧闭"
			}
			edClean = dramaCleanVoiceoverVisualText(edClean)
			if dramaHanOnlyCount(edClean) < 4 {
				edClean = dramaCleanVoiceoverVisualText(prof.endState[idx] + "，双唇紧闭")
			}
		}
		s.Performance, s.EndState = pfClean, edClean

		// 4. 运镜 cameraMove 若带泄露角色名前缀，清理后归一到合法运镜动词
		if len(stageBan) > 0 {
			if cmClean, cmDropped := dramaDropForeignCharClauses(s.CameraMove, stageBan, s.CharacterNames); cmDropped {
				s.CameraMove = cleanDramaCameraMoveText(cmClean)
			}
		}
	}
}

func dramaClosedMouthCueInText(s string) bool {
	return containsDramaAny(s, "双唇紧闭", "嘴唇紧闭", "双唇闭合", "嘴唇闭合", "唇部紧闭", "全程闭口", "始终闭口", "保持闭口", "闭口不语")
}

// dramaCleanClausesAfterNameRemoval 清理从共用子句中挖掉角色名后残留的连词与悬空动词（如「柳青禾望向」「与对峙」）。
func dramaCleanClausesAfterNameRemoval(cl string) string {
	cl = strings.NewReplacer(
		"与，", "，", "、，", "，", "和，", "，",
		"与对峙", "对峙", "与对视", "对视", "与并肩", "并肩", "与相", "相", "与争", "争", "与交", "交", "与同", "同",
		"和对峙", "对峙", "和对视", "对视", "和并肩", "并肩", "和相", "相", "和争", "争", "和交", "交", "和同", "同",
	).Replace(cl)
	cl = strings.Trim(cl, "，、与和 ")
	for i := 0; i < 2; i++ {
		for _, tail := range []string{"以及", "望向", "看向", "望着", "看着", "盯着", "凝视着", "凝视", "对着", "朝向", "面向", "与", "和", "同", "跟", "向", "朝"} {
			if strings.HasSuffix(cl, tail) {
				cl = strings.Trim(strings.TrimSpace(strings.TrimSuffix(cl, tail)), "，、与和 ")
				break
			}
		}
	}
	return cl
}

// dramaEnsureOnscreenSpeechLips 消除出镜说话镜头提示词里的闭口命令（如「全程闭口」与「唇部开合贴合台词」并存），
// ensureCue=true 时确保存在自然开唇提示；不触碰「牙关咬紧」「紧咬嘴唇」等咬字动作。
func dramaEnsureOnscreenSpeechLips(s string, ensureCue bool) string {
	s = strings.TrimSpace(s)
	if s == "" {
		if ensureCue {
			return "唇部自然开合贴合台词"
		}
		return ""
	}
	s = strings.NewReplacer(
		"全程双唇紧闭不动口型", "", "双唇紧闭不动口型", "", "双唇紧闭不语", "",
		"嘴唇紧闭不动口型", "", "嘴唇紧闭不语", "", "嘴唇紧闭不说话", "", "双唇紧闭不说话", "",
		"双唇始终紧闭", "", "嘴唇全程紧闭", "", "全程双唇紧闭", "", "全程双唇闭合", "",
		"嘴唇全程闭合", "", "双唇自然闭合", "", "双唇紧闭", "", "嘴唇紧闭", "",
		"双唇闭合", "", "嘴唇闭合", "", "唇部紧闭", "",
		"全程闭口不言", "", "全程保持闭口", "", "全程闭口", "", "始终闭口不言", "",
		"始终闭口", "", "始终不开口", "", "保持闭口不语", "", "保持闭口", "", "闭口不语", "",
		"不张嘴不做说话口型", "", "不做说话口型", "", "不对口型", "",
		"语气里带一点沙砾感", "", "照原台词", "",
	).Replace(s)
	for k := 0; k < 4; k++ {
		s = strings.NewReplacer("，，", "，", "。。", "。", "，。", "。", "。，", "。", "，；", "；", "；，", "；", "、，", "、", "，、", "、").Replace(s)
	}
	s = strings.Trim(s, "，,、。；; ")
	if !ensureCue {
		return s
	}
	if s != "" && !containsDramaAny(s, "唇部自然开合", "唇部开合", "嘴唇自然开合", "嘴唇开合", "薄唇开合", "唇形随话语") {
		s += "，唇部自然开合贴合台词"
	}
	return s
}

// dramaDropForeignCharClauses 剔除含禁用角色名的子句；若同一句内被剔除人物后紧跟无保留角色名与景物名词的修饰从句，
// 一并剔除，避免「裴玄，玄黑厚缎长袍，银冠束起…」只剩无主语服装句被算到别人头上。
// 返回值 changed 表示原文是否含禁用角色名；清洗结果绝不再包含禁用角色名，保证二次运行幂等。
func dramaDropForeignCharClauses(text string, banned map[string]bool, keepNames []string) (string, bool) {
	p := strings.TrimSpace(text)
	if p == "" || len(banned) == 0 {
		return p, false
	}
	bannedList := make([]string, 0, len(banned))
	for bn := range banned {
		if bn = strings.TrimSpace(bn); bn != "" {
			bannedList = append(bannedList, bn)
		}
	}
	if len(bannedList) == 0 {
		return p, false
	}
	keepList := []string{}
	for _, kn := range keepNames {
		if kn = strings.TrimSpace(kn); kn != "" && !banned[kn] {
			keepList = append(keepList, kn)
		}
	}
	byLenDesc := func(list []string) {
		slices.SortFunc(list, func(a, b string) int {
			if d := len([]rune(b)) - len([]rune(a)); d != 0 {
				return d
			}
			return strings.Compare(a, b)
		})
	}
	byLenDesc(bannedList)
	byLenDesc(keepList)
	changed := false
	for _, bn := range bannedList {
		if strings.Contains(p, bn) {
			changed = true
			break
		}
	}
	if !changed {
		return p, false
	}
	// 只用二字及以上的纯环境/建筑名词：严禁单字「雪/月/云/竹/光」等（会误命中服装色「雪白/月白/云纹」与「目光」）
	sceneryWords := []string{
		"石碑", "碑面", "碑身", "碑刻", "碑文", "刻字", "墙壁", "墙面", "窗棂", "窗格", "窗纸",
		"长廊", "回廊", "廊柱", "石柱", "飞檐", "屋檐", "殿檐", "青瓦", "瓦片", "石桥", "拱桥",
		"凉亭", "亭柱", "台阶", "石阶", "广场", "擂台", "高台", "看台", "牌坊", "树影", "竹影",
		"暮色", "晨光", "夕照", "薄暮", "夜色", "背景", "远景", "陈设", "建筑",
	}
	sentences := strings.FieldsFunc(p, func(r rune) bool { return r == '。' || r == '；' || r == ';' || r == '\n' })
	outSents := []string{}
	for _, sent := range sentences {
		sent = strings.TrimSpace(sent)
		if sent == "" {
			continue
		}
		clauses := strings.Split(sent, "，")
		outCl := []string{}
		droppedPerson := false
		for _, cl := range clauses {
			cl = strings.TrimSpace(cl)
			if cl == "" {
				continue
			}
			hasBan := false
			for _, bn := range bannedList {
				if strings.Contains(cl, bn) {
					hasBan = true
					break
				}
			}
			hasKeep := false
			for _, kn := range keepList {
				if strings.Contains(cl, kn) {
					hasKeep = true
					break
				}
			}
			if hasBan {
				if !hasKeep {
					droppedPerson = true
					continue
				}
				for _, bn := range bannedList {
					cl = strings.ReplaceAll(cl, bn, "")
				}
				cl = dramaCleanClausesAfterNameRemoval(cl)
				if cl == "" {
					droppedPerson = true
					continue
				}
				outCl = append(outCl, cl)
				droppedPerson = false
				continue
			}
			if hasKeep {
				droppedPerson = false
			}
			if droppedPerson && !hasKeep {
				hasScenery := false
				for _, sw := range sceneryWords {
					if strings.Contains(cl, sw) {
						hasScenery = true
						break
					}
				}
				if !hasScenery {
					continue
				}
			}
			outCl = append(outCl, cl)
		}
		if len(outCl) > 0 {
			outSents = append(outSents, strings.Join(outCl, "，")+"。")
		}
	}
	return strings.Join(outSents, ""), changed
}

func (c *dramaScriptAlignContext) modeAndSpeaker(line dramaScriptLine, matchedShot *dramaScriptShot) (mode, speakerName string) {
	speaker := strings.TrimSpace(line.Speaker)
	if speaker == "旁白" || speaker == "" {
		return "voiceover", ""
	}
	// 优先使用原镜头里与该行说话人同名/别名一致的写法，保持 SpeakerAssetID 与 CharacterNames 字面一致
	if matchedShot != nil {
		for _, cn := range matchedShot.CharacterNames {
			if strings.TrimSpace(cn) != "" && dramaSpeakerSameCharacter(cn, speaker) {
				speaker = strings.TrimSpace(cn)
				break
			}
		}
	}
	allowOn := c.allowOnscreen == nil || c.allowOnscreen(speaker) || c.allowOnscreen(line.Speaker)
	if line.IsVoiceover || !allowOn || !c.charKnown(speaker) {
		return "voiceover", speaker
	}
	if matchedShot != nil {
		if dramaCharacterListContains(matchedShot.CharacterNames, speaker) || len(matchedShot.CharacterNames) == 0 {
			return "onscreen", speaker
		}
		return "voiceover", speaker
	}
	return "onscreen", speaker
}

// regroupMultiChunkAlignments 解决 1 对 1 DP 面对「一句原台词已被拆成多个相邻分片镜」时的不稳定性：
// DP 只能为每个 lj 选一枚 si，会把同句另一枚分片镜（含首片或 L-cut 续片）漏在匹配外当残留处理。
// 这里按「相邻镜 Dialogue 汉字拼接是 ln.Text 严格前缀」把属于同一原句的连续分片镜收拢为一组：
// - m.si 收拢到该组真正的首片镜 start（保住首片开场构图与说话人本人出镜）；
// - 组内其余分片镜下标全部放进 claimed 返回，供主循环空隙保留逻辑跳过（交由 ci 循环确定性重建，幂等不翻倍）。
func regroupMultiChunkAlignments(work []dramaScriptShot, matches []dramaScriptAlignMatch, lines []dramaScriptLine) ([]dramaScriptAlignMatch, map[int]bool) {
	claimed := map[int]bool{}
	for _, m := range matches {
		claimed[m.si] = true
	}
	if len(matches) == 0 || len(lines) == 0 {
		return matches, claimed
	}
	allConsumed := map[int]bool{}
	for _, m := range matches {
		allConsumed[m.si] = true
	}

	concatHan := func(a, b int) string {
		if a < 0 || b >= len(work) || a > b {
			return ""
		}
		var sb strings.Builder
		for i := a; i <= b; i++ {
			sb.WriteString(work[i].Dialogue)
		}
		return dramaHanOnlyString(sb.String())
	}

	out := append([]dramaScriptAlignMatch(nil), matches...)
	prevGroupEnd := -1
	for k := 0; k < len(out); k++ {
		m := &out[k]
		if m.lj < 0 || m.lj >= len(lines) || m.si < 0 || m.si >= len(work) {
			prevGroupEnd = m.si
			continue
		}
		targetHan := dramaHanOnlyString(lines[m.lj].Text)
		if targetHan == "" {
			prevGroupEnd = m.si
			continue
		}
		loBound := 0
		if prevGroupEnd+1 > loBound {
			loBound = prevGroupEnd + 1
		}
		hiBound := len(work) - 1
		if k+1 < len(out) && out[k+1].si-1 < hiBound {
			hiBound = out[k+1].si - 1
		}

		start, end := m.si, m.si
		// 向后收拢：只要加上下一枚分片后仍是 targetHan 的严格前缀（未超出原句汉字长度）
		for e := end + 1; e <= hiBound && e-end <= 3; e++ {
			if claimed[e] && e != m.si {
				break // 属于另一句原话的锚点，绝不吞并
			}
			ch := concatHan(start, e)
			if ch == "" || !strings.HasPrefix(targetHan, ch) {
				break
			}
			end = e
			if ch == targetHan {
				break
			}
		}
		// 向前收拢：把排在当前锚点前面的同句首分片镜找回来（例如首轮 ci=0 首片排在左侧）
		for s := start - 1; s >= loBound && start-s <= 3; s-- {
			if claimed[s] {
				break
			}
			// 若 work[s] 明写另一个具体说话人，跳过（防误并）
			ch := concatHan(s, end)
			if ch == "" || !strings.HasPrefix(targetHan, ch) {
				break
			}
			start = s
		}
		m.si = start
		for i := start; i <= end; i++ {
			allConsumed[i] = true
		}
		prevGroupEnd = end
	}
	return out, allConsumed
}
func filterCharsExcludingSpeaker(chars []string, speaker string) []string {
	out := []string{}
	for _, c := range chars {
		c = strings.TrimSpace(c)
		if c == "" || c == "旁白" || c == "角色" || (speaker != "" && dramaSpeakerSameCharacter(c, speaker)) {
			continue
		}
		out = append(out, c)
	}
	return out
}

func (c *dramaScriptAlignContext) pickSceneForLine(line dramaScriptLine, refSceneName, prevOutScene string) string {
	targetPlace := dramaScenePlacePart(line.Scene)
	targetKey := dramaSceneAnchorKey(line.Scene)
	best := ""
	bestScore := -1e9
	for idx, s := range c.work {
		sn := strings.TrimSpace(s.SceneName)
		if sn == "" {
			continue
		}
		score := 0.0
		p := dramaScenePlacePart(sn)
		if strings.TrimSpace(line.Scene) != "" && sn == strings.TrimSpace(line.Scene) {
			score += 20
		}
		if targetPlace != "" && (p == targetPlace || strings.Contains(p, targetPlace) || strings.Contains(targetPlace, p)) {
			score += 12
		}
		if targetKey != "" && dramaSceneAnchorKey(sn) == targetKey {
			score += 8
		} else if !dramaSceneKeyCompatible(sn, line.Scene) {
			continue
		}
		// 离插入参考位置越近越好（不取距离太远但同地名的场）
		score -= float64(absInt(idx)) * 0.01
		if score > bestScore {
			bestScore = score
			best = sn
		}
	}
	if best != "" && (targetPlace == "" || bestScore >= 8 || strings.Contains(best, targetKey)) {
		return best
	}
	if refSceneName != "" && targetPlace != "" && dramaSceneKeyCompatible(refSceneName, line.Scene) {
		return refSceneName
	}
	if targetPlace != "" {
		return targetPlace
	}
	return firstPricingNonEmpty(prevOutScene, refSceneName, "本场场景")
}

func (c *dramaScriptAlignContext) buildShotFromLine(line dramaScriptLine, scene string, prevOutScene string, chars []string, dialogueChunk string) dramaScriptShot {
	mode, speakerName := c.modeAndSpeaker(line, nil)
	if mode == "onscreen" {
		if speakerName == "" {
			speakerName = line.Speaker
		}
		cast := c.castForScene(scene)
		onChars := []string{speakerName}
		for _, cn := range chars {
			cn = strings.TrimSpace(cn)
			if cn != "" && !dramaSpeakerSameCharacter(cn, speakerName) && slices.Contains(cast, cn) && !slices.Contains(onChars, cn) {
				onChars = append(onChars, cn)
			}
		}
		others := filterCharsExcludingSpeaker(cast, speakerName)
		return c.buildAlignedChunkShot(line, scene, speakerName, "onscreen", onChars, others, "近景", "", "", nil, dialogueChunk, 0, "原句保真")
	}
	return c.buildAlignedChunkShot(line, scene, speakerName, "voiceover", chars, filterCharsExcludingSpeaker(c.castForScene(scene), speakerName), "全景", "", "", nil, dialogueChunk, 0, "原句保真")
}

// alignDramaVerbatimScriptLines 用单调 DP 把分镜 dialogue 对齐到剧本原话：恢复漏句、剥掉脑补串词与画面复述、纠正张冠李戴并保持剧本顺序。
func alignDramaVerbatimScriptLines(p *dramaScriptPlan, script string, isKnownChar func(string) bool, paceStyle string, allowOnscreen ...func(string) bool) {
	if p == nil || strings.TrimSpace(script) == "" {
		return
	}
	rawLines := dramaScriptSpokenLines(script)
	dramaStripCrossSceneNames(p, script, rawLines)
	lines := []dramaScriptLine{}
	lineSpeakers := []string{}
	for _, ln := range rawLines {
		if dramaHanOnlyCount(ln.Text) < 1 || dramaIsNonCharacterSpeakerLabel(ln.Speaker) {
			continue
		}
		lines = append(lines, ln)
		sp := ln.Speaker
		if sp != "旁白" {
			sp = alignLineSpeakerName(sp, p.Shots, isKnownChar)
		}
		lineSpeakers = append(lineSpeakers, sp)
	}
	if len(lines) == 0 {
		return
	}
	ctx := newDramaScriptAlignContext(p, isKnownChar, paceStyle, allowOnscreen)
	work := append([]dramaScriptShot(nil), p.Shots...)
	ctx.work = work
	ctx.sceneCastFn = func(scene string) []string {
		cast := []string{}
		for i, ln := range lines {
			sp := strings.TrimSpace(lineSpeakers[i])
			if sp == "" || sp == "旁白" || dramaIsNonCharacterSpeakerLabel(sp) || slices.Contains(cast, sp) {
				continue
			}
			lnSc := strings.TrimSpace(ln.Scene)
			if scene == "" || lnSc == "" || dramaSceneKeyCompatible(scene, lnSc) || dramaScenePlacePart(scene) == dramaScenePlacePart(lnSc) {
				cast = append(cast, sp)
			}
		}
		return cast
	}

	// 0. 预处理说话人张冠李戴：某镜 dialogue 原样（或近原样）属于角色 X 的剧本句，但挂在另一个具体角色 Y 镜头里且 Y 在剧本中没有这句 → 清空串词
	strippedStolenSI := map[int]bool{}
	for i := range work {
		s := &work[i]
		shotHan := dramaHanOnlyString(s.Dialogue)
		if len([]rune(shotHan)) < 2 || !dramaShotHasSpecificSpeaker(*s, isKnownChar) {
			continue
		}
		ownMatch := false
		stolen := false
		for j, ln := range lines {
			if ln.Speaker == "旁白" {
				continue
			}
			lHan := dramaHanOnlyString(ln.Text)
			if lHan == "" {
				continue
			}
			rec := dramaBigramRecallSet(lHan, shotHan)
			if dramaSpeakerSameCharacter(s.SpeakerName, lineSpeakers[j]) {
				if strings.Contains(shotHan, lHan) || (len([]rune(lHan)) >= 4 && rec >= 0.45) {
					ownMatch = true
				}
			} else if strings.Contains(shotHan, lHan) || (len([]rune(lHan)) >= 4 && rec >= 0.85) {
				stolen = true
			}
		}
		if stolen && !ownMatch {
			s.Dialogue = ""
			s.DialogueStartSec = 0
			strippedStolenSI[i] = true
		}
	}

	matches := computeDramaScriptShotAlignments(work, lines, lineSpeakers, isKnownChar)
	matches, consumedGroupSI := regroupMultiChunkAlignments(work, matches, lines)
	matchedShotAt := map[int]int{} // si -> 在 matches 中的下标（含同句收拢分片，供空隙跳过）
	for k, m := range matches {
		matchedShotAt[m.si] = k
	}
	for si := range consumedGroupSI {
		matchedShotAt[si] = -1
	}

	out := make([]dramaScriptShot, 0, len(work)+4)
	ownedOutIdx := make([]bool, 0, cap(out))
	prevOutScene := ""
	emit := func(s dramaScriptShot, owned bool) {
		out = append(out, s)
		ownedOutIdx = append(ownedOutIdx, owned)
		prevOutScene = s.SceneName
	}

	// 按匹配序列切出空隙：每个空隙内先按剧本正序插入缺失原句，再保留原顺序未被匹配的画面镜，最后输出匹配镜本身。
	emitUnmatchedLinesInGap := func(fromLjExclusive, toLjExclusive int) {
		for lj := fromLjExclusive + 1; lj < toLjExclusive; lj++ {
			ctx.curLineIdx = lj
			ln := lines[lj]
			lnCopy := ln
			lnCopy.Speaker = lineSpeakers[lj]
			// 根据说话模式准备候选画面人物：默认取插入位置前最近镜头里的角色（去掉说话人自己）
			refChars := []string{}
			if len(out) > 0 {
				refChars = append([]string(nil), out[len(out)-1].CharacterNames...)
			} else if len(work) > 0 {
				refChars = append([]string(nil), work[0].CharacterNames...)
			}
			refScene := ""
			if len(out) > 0 {
				refScene = out[len(out)-1].SceneName
			} else if len(work) > 0 {
				refScene = work[0].SceneName
			}
			sc := ctx.pickSceneForLine(lnCopy, refScene, prevOutScene)
			mode, sp := ctx.modeAndSpeaker(lnCopy, nil)
			cast := ctx.castForScene(sc)
			othersInScene := filterCharsExcludingSpeaker(cast, sp)
			limit := ctx.spec.MaxOnscreenChars
			if mode == "voiceover" {
				limit = ctx.spec.MaxVoiceoverChars
			}
			chunks := dramaChunkScriptDialogueVerbatim(ln.Text, limit)
			lighting := firstNonEmptyLighting(work, prevOutScene, refScene)
			// onscreen 首片：保留插入位置紧邻的同场对手作为听镜候选（限制在本场同场角色池内，绝不拉跨场角色）
			onChars := []string{}
			if mode == "onscreen" && sp != "" {
				onChars = append(onChars, sp)
				for _, rc := range refChars {
					if slices.Contains(cast, rc) && !dramaSpeakerSameCharacter(rc, sp) && !slices.Contains(onChars, rc) {
						onChars = append(onChars, rc)
					}
				}
			}
			for ci := 0; ci < len(chunks); ci++ {
				prevSize, prevVP := "近景", ""
				if len(out) > 0 {
					prevSize = out[len(out)-1].ShotSize
					prevVP = out[len(out)-1].VisualPrompt
				}
				cs := ctx.buildAlignedChunkShot(lnCopy, sc, sp, mode, onChars, othersInScene, prevSize, prevVP, lighting, nil, chunks[ci], ci, "原句保真")
				emit(cs, true)
			}
		}
	}

	prevMatchedSI := -1
	prevMatchedLj := -1
	for mIdx := 0; mIdx <= len(matches); mIdx++ {
		nextLj := len(lines)
		nextSI := len(work)
		if mIdx < len(matches) {
			nextLj = matches[mIdx].lj
			nextSI = matches[mIdx].si
		}
		emitUnmatchedLinesInGap(prevMatchedLj, nextLj)
		// 原顺序中未被任何匹配占用的画面镜，按原相对位置保留
		for si := prevMatchedSI + 1; si < nextSI; si++ {
			if _, ok := matchedShotAt[si]; ok {
				continue
			}
			if strippedStolenSI[si] {
				continue // 偷词/张冠李戴台词壳镜已被剥掉台词，整镜剪掉，不留下没人说话却在张嘴的跨场僵尸空镜
			}
			s := work[si]
			s.ContinueFromPrev = false
			if strings.TrimSpace(s.Dialogue) != "" && s.DialogueStartSec < 0 {
				s.DialogueStartSec = 0
			}
			if s.SceneName == "" {
				s.SceneName = firstPricingNonEmpty(prevOutScene, prevSceneOfShot(work, si))
			}
			s.DurationSec = dramaPlannedShotDuration(s.DurationSec, s.Dialogue, s.DialogueStartSec, paceStyle)
			emit(s, false)
		}
		if mIdx < len(matches) {
			m := matches[mIdx]
			ctx.curLineIdx = m.lj
			ln := lines[m.lj]
			lnCopy := ln
			lnCopy.Speaker = lineSpeakers[m.lj]
			base := work[m.si]
			mode, speakerName := ctx.modeAndSpeaker(lnCopy, &base)
			chars := append([]string(nil), base.CharacterNames...)
			forcedOffscreenVO := false
			if speakerName != "" {
				allowSpHere := ctx.allowOnscreen == nil || ctx.allowOnscreen(speakerName)
				sceneMismatch := !ln.IsVoiceover && strings.TrimSpace(ln.Scene) != "" && strings.TrimSpace(base.SceneName) != "" && !dramaSceneKeyCompatible(base.SceneName, ln.Scene)
				if !allowSpHere || sceneMismatch {
					// 资产注明仅出声/不出镜，或普通开口台词属于另一剧本场景（跨场 J-cut 声桥）：每轮都稳定判为画外 VO
					forcedOffscreenVO = true
				}
			}
			if mode == "onscreen" && speakerName != "" {
				// 场外唱名/画外判断声但误标 onscreen（说话人不在首帧构图内且画面不含其入画说话、画面明写全场不开口，或 vp 明写其「场外/画外声音」）：
				inKP := dramaPromptMentionsName(base.KeyframePrompt, speakerName)
				depicted := dramaSpeakerDepictedInPrompt(speakerName, base.KeyframePrompt, base.VisualPrompt)
				allSilent := dramaEveryoneSilentRe.MatchString(base.VisualPrompt + "。" + base.KeyframePrompt)
				vpOffscreenVoice := !ln.IsVoiceover && (strings.Contains(base.VisualPrompt, "场外"+speakerName) || strings.Contains(base.VisualPrompt, speakerName+"的场外") ||
					strings.Contains(base.VisualPrompt, "画外"+speakerName) || strings.Contains(base.VisualPrompt, speakerName+"的画外") || strings.Contains(base.VisualPrompt, speakerName+"的唱名"))
				if (!inKP && (!depicted || allSilent)) || (vpOffscreenVoice && (!depicted || allSilent)) {
					forcedOffscreenVO = true
				}
			}
			if forcedOffscreenVO {
				mode = "voiceover"
				chars = filterCharsExcludingSpeaker(chars, speakerName)
			}
			if mode == "onscreen" {
				foundSp := false
				for _, cn := range chars {
					if dramaSpeakerSameCharacter(cn, speakerName) {
						speakerName = strings.TrimSpace(cn)
						foundSp = true
						break
					}
				}
				_ = foundSp
				if !dramaCharacterListContains(chars, speakerName) {
					chars = append([]string{speakerName}, chars...)
				}
				// 保证 SpeakerName 与 CharacterNames 某项字面完全一致（现有测试用 slices.Contains 校验）
				for i, cn := range chars {
					if dramaSpeakerSameCharacter(cn, speakerName) {
						speakerName = strings.TrimSpace(cn)
						chars[i] = speakerName
						break
					}
				}
			} else if speakerName != "" {
				// 内心独白/自述：若原画面本身就把说话人画在镜头里，保留说话人出镜并锁死不动嘴；
				// 普通台词被 LLM 主动标成 voiceover 时，只凭 kf/vp 视觉描写判断本人是否出镜（不被 CharacterNames 里的画外报名单误导）；
				// allowOnscreen 明确禁出镜的角色绝不塞进 CharacterNames。
				allowSpVO := ctx.allowOnscreen == nil || ctx.allowOnscreen(speakerName)
				speakerShownInVO := !forcedOffscreenVO && allowSpVO
				if speakerShownInVO {
					if ln.IsVoiceover {
						speakerShownInVO = dramaSpeakerDepictedOnScreen(speakerName, base.CharacterNames, base.KeyframePrompt, base.VisualPrompt)
					} else {
						speakerShownInVO = dramaSpeakerDepictedInPrompt(speakerName, base.KeyframePrompt, base.VisualPrompt)
					}
				}
				chars = filterCharsExcludingSpeaker(chars, speakerName)
				if speakerShownInVO {
					chars = append([]string{speakerName}, chars...)
				}
			}
			limit := ctx.spec.MaxOnscreenChars
			if mode == "voiceover" {
				limit = ctx.spec.MaxVoiceoverChars
			}
			chunks := dramaChunkScriptDialogueVerbatim(ln.Text, limit)
			if limit > 0 && len(chars) > limit {
				chars = append([]string(nil), chars[:limit]...)
			}
			firstChunk := chunks[0]
			base.Dialogue = firstChunk
			base.DialogueMode = mode
			if mode == "voiceover" && ln.Speaker == "旁白" {
				base.SpeakerName = ""
			} else {
				base.SpeakerName = speakerName
			}
			base.CharacterNames = chars
			if strings.TrimSpace(base.SceneName) == "" {
				base.SceneName = ctx.pickSceneForLine(lnCopy, prevOutScene, prevOutScene)
			}
			if strings.TrimSpace(base.Title) == "" {
				base.Title = firstPricingNonEmpty(speakerName, "原句保真") + "台词"
			}
			if strings.TrimSpace(base.KeyframePrompt) == "" {
				base.KeyframePrompt = strings.TrimSpace(base.VisualPrompt)
			}
			if mode == "voiceover" {
				cleanVO := func(s string) string {
					if speakerName != "" && speakerName != "旁白" {
						s = dramaStripSoundOnlyClauses(s, speakerName)
					}
					return dramaCleanVoiceoverVisualText(s)
				}
				base.VisualPrompt = cleanVO(base.VisualPrompt)
				base.KeyframePrompt = cleanVO(base.KeyframePrompt)
				base.Performance = dramaCleanVoiceoverVisualText(base.Performance)
				allowSpOnFrameVO := speakerName != "" && (ctx.allowOnscreen == nil || ctx.allowOnscreen(speakerName))
				if speakerName != "" && (forcedOffscreenVO || !allowSpOnFrameVO) {
					base.KeyframePrompt = dramaDropSpeakerClauses(base.KeyframePrompt, speakerName)
					base.VisualPrompt = cleanVO(dramaDropSpeakerClauses(base.VisualPrompt, speakerName))
					if dramaHanCount(base.KeyframePrompt) < 8 || dramaPromptMentionsName(base.KeyframePrompt, speakerName) {
						base.KeyframePrompt = ""
					}
					if dramaPromptMentionsName(base.VisualPrompt, speakerName) {
						base.VisualPrompt = ""
					}
				}
				sc := strings.TrimSpace(base.SceneName)
				if sc == "" {
					sc = "画面中"
				}
				if dramaHanCount(base.VisualPrompt) < 12 {
					if len(chars) > 0 {
						show := chars
						if len(show) > 2 {
							show = show[:2]
						}
						base.VisualPrompt = sc + "，" + strings.Join(show, "与") + "同框保持当前姿态，双唇紧闭神色专注，环境光影自然流动"
					} else {
						base.VisualPrompt = sc + "，环境细节与光影自然流动，空镜无人物口型"
					}
				} else if !strings.Contains(base.VisualPrompt, "唇") && !strings.Contains(base.VisualPrompt, "闭口") && !strings.Contains(base.VisualPrompt, "闭嘴") && !strings.Contains(base.VisualPrompt, "不开口") {
					base.VisualPrompt = strings.TrimRight(base.VisualPrompt, "。，, ") + "，人物双唇紧闭不动口型"
				}
				if strings.TrimSpace(base.KeyframePrompt) == "" {
					if len(chars) > 0 {
						show := chars
						if len(show) > 2 {
							show = show[:2]
						}
						pose := "保持当前动作与站位构图，画面稳定"
						if slices.Contains(chars, speakerName) {
							pose = "保持当前静态姿态，双唇紧闭"
						}
						base.KeyframePrompt = sc + "，" + strings.Join(show, "与") + pose
					} else {
						base.KeyframePrompt = sc + "，静态环境空镜构图"
					}
				}
			}
			if strings.TrimSpace(base.EndState) == "" {
				base.EndState = "保持当前姿态与视线收势"
			}
			if strings.TrimSpace(base.SoundDesign) == "" || strings.Contains(base.SoundDesign, "人声清晰突出") {
				base.SoundDesign = "贴合画面的现场环境底噪"
				if mode == "voiceover" {
					base.SoundDesign = "现场环境底噪延续"
				}
			}
			if mode == "onscreen" {
				// 说话人变或恢复真台词时清掉可能属于他人的引号串词描述
				base.VisualPrompt = cleanDramaVisualForRestoredDialogue(base.VisualPrompt, speakerName)
				base.KeyframePrompt = cleanDramaKeyframeForOnscreen(base.KeyframePrompt, speakerName, chars)
				// 质量下限：弱 LLM 常写「某人开口说话站在旁边」这类干巴巴模板句或漏掉唇部/说话人，换用情绪动作原型首片并同步 endState
				if dramaHanCount(base.VisualPrompt) < 24 || !strings.Contains(base.VisualPrompt, "唇") || !dramaPromptMentionsName(base.VisualPrompt, speakerName) {
					othersInScene := filterCharsExcludingSpeaker(ctx.castForScene(base.SceneName), speakerName)
					prevSize, prevVP := base.ShotSize, ""
					if len(out) > 0 {
						prevVP = out[len(out)-1].VisualPrompt
					}
					builtFirst := ctx.buildAlignedChunkShot(lnCopy, base.SceneName, speakerName, "onscreen", chars, othersInScene, prevSize, prevVP, base.LightingNote, base.PropNames, firstChunk, 0, base.BeatTag)
					base.VisualPrompt = builtFirst.VisualPrompt
					base.EndState = builtFirst.EndState
					if dramaHanCount(base.KeyframePrompt) < 14 || !dramaPromptMentionsName(base.KeyframePrompt, speakerName) {
						base.KeyframePrompt = builtFirst.KeyframePrompt
					}
				}
			}
			base.DurationSec = dramaPlannedShotDuration(base.DurationSec, firstChunk, base.DialogueStartSec, paceStyle)
			if base.DialogueStartSec < 0.1 {
				base.DialogueStartSec = 0.35
				base.DurationSec = dramaPlannedShotDuration(base.DurationSec, firstChunk, base.DialogueStartSec, paceStyle)
			}
			emit(base, true)
			for ci := 1; ci < len(chunks); ci++ {
				prevSize, prevVP := base.ShotSize, base.VisualPrompt
				if len(out) > 0 {
					prevSize = out[len(out)-1].ShotSize
					prevVP = out[len(out)-1].VisualPrompt
				}
				prevChars := chars
				if len(out) > 0 && len(out[len(out)-1].CharacterNames) > 0 {
					prevChars = out[len(out)-1].CharacterNames
				}
				othersInScene := filterCharsExcludingSpeaker(ctx.castForScene(base.SceneName), speakerName)
				cs := ctx.buildAlignedChunkShot(lnCopy, base.SceneName, speakerName, mode, prevChars, othersInScene, prevSize, prevVP, base.LightingNote, base.PropNames, chunks[ci], ci, base.BeatTag)
				emit(cs, true)
			}
			prevMatchedSI = m.si
			prevMatchedLj = m.lj
		}
	}
	_ = prevMatchedSI

	// 清理未被分配原话的残留镜头：
	// 所有剧本行已由上方 owned=true 镜头按正序逐字落位，因此未落位到原句（owned=false）且原本带台词的镜头，其台词必然是已被取代的改写/重复副本——
	// 直接剪掉整枚壳镜（而不是清空台词留下 5–6 秒「没人说话却在张嘴」的空转镜打断独白）。
	// 原本就无台词的动作/反应铺垫镜保留，但清掉残留张嘴词、清空说话人归属并压紧到 ≤4 秒。
	kept := make([]dramaScriptShot, 0, len(out))
	for i, s := range out {
		if !ownedOutIdx[i] && strings.TrimSpace(s.Dialogue) != "" {
			continue
		}
		if strings.TrimSpace(s.Dialogue) == "" {
			s.Dialogue = ""
			s.DialogueStartSec = 0
			s.SpeakerName = ""
			s.DialogueMode = "onscreen"
			s.KeyframePrompt = dramaCleanVoiceoverVisualText(s.KeyframePrompt)
			s.VisualPrompt = dramaCleanVoiceoverVisualText(s.VisualPrompt)
			s.Performance = dramaCleanVoiceoverVisualText(s.Performance)
		}
		kept = append(kept, s)
	}

	p.Shots = kept
	// 防御性接力清理：跨场景、正反打切换说话人、或前镜说话人特写尾帧后接他人画外音时不做尾帧接力（改独立首帧，避免尾帧脸被拉成他人）
	for i := 1; i < len(p.Shots); i++ {
		if !dramaContinueShotTailCompatible(&p.Shots[i-1], &p.Shots[i]) {
			p.Shots[i].ContinueFromPrev = false
		}
	}
}

func sizeAlternateFromPrev(prevSize string, idx int) string {
	if strings.TrimSpace(prevSize) == "" {
		return "近景"
	}
	switch dramaNormalizeShotSize(prevSize) {
	case "特写", "大特写":
		return "近景"
	case "近景":
		return "中近景"
	default:
		if idx%2 == 1 {
			return "近景"
		}
		return "中景"
	}
}

func prevSceneOfShot(work []dramaScriptShot, beforeIdx int) string {
	for i := beforeIdx - 1; i >= 0; i-- {
		if s := strings.TrimSpace(work[i].SceneName); s != "" {
			return s
		}
	}
	for i := beforeIdx + 1; i < len(work); i++ {
		if s := strings.TrimSpace(work[i].SceneName); s != "" {
			return s
		}
	}
	return ""
}

func firstNonEmptyLighting(work []dramaScriptShot, sceneNames ...string) string {
	for _, target := range sceneNames {
		if strings.TrimSpace(target) == "" {
			continue
		}
		for _, s := range work {
			if strings.TrimSpace(s.LightingNote) != "" && dramaSceneKeyCompatible(s.SceneName, target) {
				return s.LightingNote
			}
		}
	}
	return ""
}

func cleanDramaVisualForRestoredDialogue(vp, speaker string) string {
	if strings.TrimSpace(vp) == "" {
		return speaker + "面向对话对象自然开口说话，唇部开合贴合台词，神态自然。"
	}
	return vp
}

// buildOnscreenContinuation 为一句长台词拆出的后续分片生成有上下文、非同质化的分镜：
// 奇数片且同场有对手角色在场时用 L-cut（画面拍对手闭唇倾听反应、配音继续用原说话人声线），偶数片回到说话人按景别匹配微表情与动作递进。
type dramaActingProfile struct {
	beat     string
	emotion  string
	kfPoses  [3]string
	vpActs   [3]string
	endState [3]string
}

// dramaDialogueActingProfile 按台词文本的语义/标点/语气词判断戏核动作方向（8 类常见漫剧表演原型，每类 3 组微动作轮换）
func dramaDialogueActingProfile(fullLine, chunk string) dramaActingProfile {
	t := fullLine
	switch {
	case containsDramaAny(t, "不要命", "怎么可能", "怎么会", "小心", "退后", "让开", "不！") || strings.Contains(chunk, "？！") || strings.Contains(chunk, "?!"):
		return dramaActingProfile{
			beat: "急声惊呼", emotion: "眼底惊急交加",
			kfPoses: [3]string{"瞳孔一缩上半身猛向前探，眉峰高扬", "双眼圆睁嘴唇急张惊呼，肩线绷起", "脚下急停身体前倾欲伸手阻拦"},
			vpActs: [3]string{
				"瞳孔骤然一缩、上半身猛向前探，急声脱口而出，额前发丝被动作带起",
				"眉峰高高扬起、双眼瞪圆，脖子前倾半寸急声喊出，胸口剧烈起伏",
				"呼吸猛滞随即急声迸发，右手向前疾伸半寸又绷紧，眼底惊怒翻涌",
			},
			endState: [3]string{"前倾姿势收势定住，胸口急喘", "瞪圆的眼睛久久没有眨动", "伸出的手停在半空微微发抖"},
		}
	case containsDramaAny(t, "滚", "住手", "闭嘴", "找死", "领罚", "放肆", "混账", "大胆", "跪下", "饶命"):
		return dramaActingProfile{
			beat: "怒喝施压", emotion: "眉骨低压，狠意几乎破出眼眶",
			kfPoses: [3]string{"右手食指直指前方，眉骨压低怒目圆睁", "左脚踏前半步攥紧右拳，胸膛起伏", "手臂横挥半寸定住，下颌青筋微现"},
			vpActs: [3]string{
				"眉骨猛压、双眼怒睁，右手直指前方用力一点，指节绷得发白",
				"左脚向前踏出半步，右拳在肋侧攥紧一收，胸膛起伏着压不住火气",
				"下颌前送、牙关咬紧，手臂横抬半寸稳稳停住，额角青筋微跳",
			},
			endState: [3]string{"指着前方的手停住不收，余怒未消", "拳头攥紧停在身侧，胸口起伏", "手臂横定半空，牙关仍未松开"},
		}
	case containsDramaAny(t, "哟", "就凭", "也配", "大侠", "废物", "认输", "还少挨", "不自量力", "好戏", "拿啥", "拿什么", "凭什么", "轮得到") || (strings.HasPrefix(t, "呵") || strings.Contains(t, "呵呵")):
		return dramaActingProfile{
			beat: "冷嘲热讽", emotion: "眼尾轻挑，唇边带着冷诮",
			kfPoses: [3]string{"双臂抱胸嘴角斜扯冷笑，眉梢轻挑", "下巴微抬居高临下，手指在剑鞘上轻点", "脑袋微偏眯眼打量对方，眼尾带挑"},
			vpActs: [3]string{
				"嘴角斜扯出一抹冷笑、眉梢轻挑，抱臂的双臂微微收紧，慢悠悠开腔",
				"下巴微抬居高临下斜睨对方，手指在剑鞘口轻敲两下，视线带着居高临下的轻慢",
				"脑袋微偏半寸眯起眼打量对方，唇边嗤笑一勾，眼角冷意浮上来",
			},
			endState: [3]string{"抱臂不动，冷笑还挂在嘴角", "下巴仍高抬着，手指停在剑鞘上", "偏着的脑袋微微一正，笑意敛去半分"},
		}
	case containsDramaAny(t, "求你", "何苦", "何必", "不要走", "救救", "放过我"):
		return dramaActingProfile{
			beat: "恳切哀求", emotion: "眉间拧着苦楚与不甘，眼底微润",
			kfPoses: [3]string{"眉心拧紧眼眶微红，手掌向前摊开半寸", "眉头深锁轻轻摇头，唇角用力下压", "手指攥紧衣角，眼底急切又隐忍"},
			vpActs: [3]string{
				"眉心拧紧眼眶微润，向前摊开的手掌停在半空微微发颤，声音里压着急切",
				"苦笑一声轻轻摇头，下唇抿紧又缓缓松开，重新抬眼望着对方",
				"手指攥紧衣角骨节泛白，眼底水光一闪而过，喉咙滚了滚把话说下去",
			},
			endState: [3]string{"摊开的手缓缓垂下几分，眼眶仍红", "摇头停在半途，目光久久停在对方脸上", "攥紧的衣角没有松开，唇线微颤后抿平"},
		}
	case containsDramaAny(t, "那年", "当年", "老朽", "我这", "进山", "本以为", "这辈子") || strings.Contains(t, "年轻时"):
		return dramaActingProfile{
			beat: "追忆陈情", emotion: "眼底沉着旧事，眉宇间带着风霜",
			kfPoses: [3]string{"目光越过对方望向远处，指腹摩挲掌心", "眼睫半垂缓缓摇头半分，眉间纹路轻蹙", "负手立于原地微仰头，眼底蕴着光"},
			vpActs: [3]string{
				"目光在对方脸上停了一瞬便飘向远处，指腹慢慢摩挲掌心，低缓起声",
				"眼睫微垂轻轻摇头半分，眉间纹路先松后蹙，带着旧事的重量往下说",
				"缓缓抬眼，眼底沉淀的沧桑神色浮上来，眉尾轻垂把话说开",
			},
			endState: [3]string{"目光从远处收回，掌心摩挲停下", "摇头的动作停住，轻轻叹出一口气", "抬起的眼定定看着前方，余韵未散"},
		}
	case containsDramaAny(t, "十招", "必败", "破绽", "剑势", "力道", "赢不了", "挡不住", "火候", "这一招", "剑法"):
		return dramaActingProfile{
			beat: "沉稳点评", emotion: "目光老辣沉稳，神色淡淡的",
			kfPoses: [3]string{"负手而立目光俯视前方，指尖在袖口边轻点", "双臂抱胸眉梢微挑审视台下", "一手负后眯眼审视，下颌微抬"},
			vpActs: [3]string{
				"负手而立目光缓缓扫过前方，指尖在袖口边轻叩两下，不紧不慢地开口点评",
				"眉梢微挑眯起眼审视前方招式，双臂抱胸站得稳稳当当，语气笃定地下判断",
				"双臂负在身后，眼睑半垂审视片刻后缓缓掀开，缓缓道出对局势的判断",
			},
			endState: [3]string{"负手不动，点评完目光仍淡淡的", "抱着的双臂稳稳不收，神情笃定", "眼睑重新半阖，余下的话不说尽"},
		}
	case dramaHanOnlyCount(chunk) <= 7 || containsDramaAny(t, "就行", "必败", "绝不", "非死", "打吧", "退！") || strings.HasSuffix(strings.TrimSpace(t), "。") && dramaHanOnlyCount(t) <= 10 && (strings.Contains(t, "我") || strings.Contains(t, "你")):
		return dramaActingProfile{
			beat: "冷硬回击", emotion: "目光冷得像淬过，唇线抿成冷线",
			kfPoses: [3]string{"薄唇紧抿下颌线冷硬，目光直刺前方", "手指扣紧腰间柄首骨节微白，瞳孔定住", "肩头微沉重心压低，眉心一道竖纹"},
			vpActs: [3]string{
				"眼底最后一丝温度敛去，下颌微抬，目光像钉子一样钉在对方脸上",
				"指节在身侧缓缓收拢，下颌线绷得极紧，一字一顿把话钉死",
				"眉心竖纹深锁，肩头纹丝不动只有唇线在冷硬开合，气息沉得吓人",
			},
			endState: [3]string{"唇线闭合成一条冷线，目光不移", "攥紧的指节停住，杀气凝住", "冷硬的手势定住，眼神愈发沉"},
		}
	default:
		return dramaActingProfile{
			beat: "坦然陈词", emotion: "神色笃定认真",
			kfPoses: [3]string{"脊背挺直目光清正，右手抬起半寸做手势", "胸口微侧朝对话方向，右手按在身前", "站在画面三分线处，眉眼舒展定定看人"},
			vpActs: [3]string{
				"脊背微挺，右手从身侧抬至胸前半寸稳稳一压，眼神定定看着对方",
				"身体微微前倾，右手在胸前自然比出半寸手势，眉心轻聚认真往下说",
				"站在原地目光一瞬不移，手掌向外轻翻半寸把意思说明白，神情坦荡",
			},
			endState: [3]string{"右手停在胸前半寸处，目光仍定在对方身上", "前倾的身体缓缓收稳，眉心松开半分", "摊开的手缓缓收回身侧，神色笃定"},
		}
	}
}

// dramaContinueShotTailCompatible 判断后镜能否直接抽取前镜真实尾帧作为首帧接力。
func dramaContinueShotTailCompatible(prev, cur *dramaScriptShot) bool {
	if prev == nil || cur == nil {
		return false
	}
	if !dramaSceneKeyCompatible(prev.SceneName, cur.SceneName) {
		return false
	}
	if prev.DialogueMode == "onscreen" && cur.DialogueMode == "voiceover" && prev.SpeakerName != cur.SpeakerName {
		return false
	}
	if prev.DialogueMode == "onscreen" && cur.DialogueMode == "onscreen" && prev.SpeakerName != "" && cur.SpeakerName != "" && prev.SpeakerName != cur.SpeakerName {
		return false
	}
	return true
}

// dramaDropSpeakerClauses 剔除提示词中点名某角色的逗号分句（保留同镜其他角色/环境动作描写），用于强制画外音镜头的画面净化。
func dramaDropSpeakerClauses(text, name string) string {
	name = strings.TrimSpace(name)
	if name == "" || name == "旁白" || strings.TrimSpace(text) == "" {
		return text
	}
	short := strings.TrimSpace(dramaAssetShortAlias(name))
	parts := strings.FieldsFunc(text, func(r rune) bool { return r == '，' || r == ',' || r == '。' || r == '；' || r == ';' || r == '\n' })
	kept := make([]string, 0, len(parts))
	for _, c := range parts {
		c = strings.TrimSpace(c)
		if c == "" || strings.Contains(c, name) || (len([]rune(short)) >= 2 && strings.Contains(c, short)) {
			continue
		}
		kept = append(kept, c)
	}
	return strings.Join(kept, "，")
}

var dramaFacialCueAnchors = []string{"眼尾", "眼角", "眉梢", "眉心", "眉间", "眉骨", "眉尾", "眉宇", "眼底", "眼眸", "眼睑", "眼睫", "瞳孔", "嘴角", "唇角", "唇线", "下颌", "下巴", "喉结", "鼻翼", "额角", "额头"}

// dramaJoinDedupCues 拼接表演尾句时按子句去重：已在前文出现过的面部部位不再重复追加，避免同一五官出现两种冲突指令。
func dramaJoinDedupCues(base, extra string) string {
	parts := strings.FieldsFunc(extra, func(r rune) bool { return r == '，' || r == ',' || r == '、' })
	kept := make([]string, 0, len(parts))
	for _, pt := range parts {
		pt = strings.TrimSpace(pt)
		if pt == "" {
			continue
		}
		dup := false
		for _, a := range dramaFacialCueAnchors {
			if strings.Contains(pt, a) && strings.Contains(base, a) {
				dup = true
				break
			}
		}
		if !dup {
			kept = append(kept, pt)
		}
	}
	if len(kept) == 0 {
		return strings.TrimSpace(base)
	}
	return strings.TrimSpace(base) + "，" + strings.Join(kept, "，")
}
func dramaChunkHashMod(s string, mod int) int {
	h := 2166136261
	for _, r := range s {
		h = (h ^ int(r)) * 16777619
	}
	if h < 0 {
		h = -h
	}
	return h % mod
}

func variedChunkSize(prevSize string, ci int, mode string, chunk string) string {
	if ci <= 0 {
		p := dramaNormalizeShotSize(prevSize)
		if mode == "onscreen" {
			if p == "近景" {
				return "中近景"
			}
			return "近景"
		}
		if p == "全景" {
			return "中景"
		}
		return "全景"
	}
	ladder := []string{"近景", "中近景", "特写"}
	if mode != "onscreen" {
		ladder = []string{"中近景", "近景", "中景"}
	}
	np := dramaNormalizeShotSize(prevSize)
	for k := 0; k < len(ladder); k++ {
		cand := ladder[(ci-1+k)%len(ladder)]
		if cand == "特写" && dramaHanOnlyCount(chunk) > 15 {
			continue
		}
		if dramaNormalizeShotSize(cand) != np {
			return cand
		}
	}
	return sizeAlternateFromPrev(prevSize, ci)
}

// buildAlignedChunkShot 统一构造剧本对齐分片（首片 ci=0 与续片 ci>=1、onscreen 与 voiceover 共用）：
// - 首片按台词情绪原型给具体起幅构图与动作，绝不出现「接住方才话头」；相邻镜头 vp 若撞车自动换变体，保证前后镜画面不重复；
// - onscreen 续片奇数片且有本场同场其它角色时切 L-cut 听镜（画面只拍听者闭唇，voiceover 归属原说话人 TTS，不写说话人姓名防误塞出镜名单）；
// - 具名内心独白缺失镜优先拍说话人本人闭唇内心戏（不拍上一镜无关角色），纯第三人称旁白拍同场角色静默表演或场景空镜；
// - 所有补片 ContinueFromPrev=false 独立出首帧，避免尾帧接力把景别锁死或把前镜说话人尾帧带进听镜。
func (c *dramaScriptAlignContext) buildAlignedChunkShot(ln dramaScriptLine, scene, speakerName, mode string, prevChars, othersInScene []string, prevSize, prevVP, lighting string, propNames []string, chunk string, ci int, beatTag string) dramaScriptShot {
	scene = strings.TrimSpace(scene)
	if scene == "" {
		scene = firstPricingNonEmpty(strings.TrimSpace(ln.Scene), "本场场景")
	}
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode != "onscreen" {
		mode = "voiceover"
	}
	size := variedChunkSize(prevSize, ci, mode, chunk)
	if strings.TrimSpace(size) == "" {
		size = "近景"
	}
	if beatTag == "" {
		beatTag = "原句保真"
	}
	startSec := 0.3
	if mode == "voiceover" {
		startSec = 0.25
	}
	dur := dramaPlannedShotDuration(0, chunk, startSec, c.paceStyle)
	sound := "贴合画面的现场环境底噪"
	if mode == "voiceover" {
		sound = "现场环境底噪延续"
	}

	cleanOthers := make([]string, 0, len(othersInScene))
	for _, o := range othersInScene {
		o = strings.TrimSpace(o)
		if o != "" && o != "旁白" && !dramaIsNonCharacterSpeakerLabel(o) && (speakerName == "" || !dramaSpeakerSameCharacter(o, speakerName)) && !slices.Contains(cleanOthers, o) {
			cleanOthers = append(cleanOthers, o)
		}
	}

	if mode == "onscreen" {
		if speakerName == "" {
			speakerName = strings.TrimSpace(ln.Speaker)
		}
		spChars := filterCharsExcludingSpeaker(prevChars, speakerName)
		// 只在保留的画面角色里挑听者，再回退到本场同场角色池里的其它角色
		otherChar := ""
		for _, rc := range spChars {
			if slices.Contains(cleanOthers, rc) && strings.TrimSpace(rc) != "" {
				otherChar = strings.TrimSpace(rc)
				break
			}
		}
		if otherChar == "" && len(cleanOthers) > 0 {
			otherChar = cleanOthers[0]
		}
		// 说话人续说分片的画面名单：以说话人为主，允许带 1 个同场听者作为在场感参考
		onChars := []string{speakerName}
		if otherChar != "" {
			onChars = append(onChars, otherChar)
		}

		if ci >= 1 && ci%2 == 1 && otherChar != "" {
			lkKfs := []string{"眉心微蹙凝神细听，睫毛轻垂后抬起，双唇紧闭", "眼睑微抬目光定住不动，唇角缓缓抿紧", "眉梢轻颤一下随即收住，下颌微收神情专注"}
			lkVps := []string{
				"听着耳边的话音，眉心一点点蹙起，睫毛轻垂又猛地抬起，指尖在袖口下收紧，全程双唇紧闭。",
				"耳朵微动、眼睑轻轻抬起，目光死死锁住声源方向，唇角抿出一道细线，全程双唇紧闭。",
				"眉梢极轻地颤了一下便收住，呼吸放缓半拍，指尖无意识摩挲掌心，全程双唇紧闭。",
			}
			v := dramaChunkHashMod(chunk+ln.Speaker, 3) + ci
			chosenKf, chosenVp := lkKfs[v%3], lkVps[v%3]
			for k := 0; k < 3; k++ {
				vpCand := otherChar + lkVps[(v+k)%3]
				if strings.TrimSpace(vpCand) != strings.TrimSpace(prevVP) {
					chosenKf, chosenVp = lkKfs[(v+k)%3], lkVps[(v+k)%3]
					break
				}
			}
			kf := truncateAgentRunes(scene+"，"+otherChar+chosenKf, 85)
			kf = syncDramaKeyframeSizeText(kf, size)
			vp := scene + "，" + otherChar + chosenVp
			return dramaScriptShot{
				Title:            fmt.Sprintf("对手反应·%s", truncateAgentRunes(otherChar, 4)),
				SceneName:        scene,
				CharacterNames:   []string{otherChar},
				PropNames:        nil,
				SpeakerName:      speakerName,
				DialogueMode:     "voiceover",
				Dialogue:         chunk,
				DialogueStartSec: startSec,
				DurationSec:      dramaPlannedShotDuration(0, chunk, startSec, c.paceStyle),
				ShotSize:         size,
				CameraAngle:      "平视",
				CameraMove:       "缓推",
				Staging:          otherChar + "位于画面主体倾听位，胸口朝向说话声来源方向",
				Performance:      "眉心与眼神随对话内容细微牵动，双唇紧闭",
				EndState:         otherChar + "凝神不动，唇线紧闭，眼底余韵未落",
				ContinueFromPrev: false,
				SoundDesign:      sound,
				LightingNote:     lighting,
				BeatTag:          "对手反应",
				KeyframePrompt:   kf,
				VisualPrompt:     vp,
			}
		}

		prof := dramaDialogueActingProfile(ln.Text, chunk)
		baseV := dramaChunkHashMod(dramaHanOnlyString(chunk)+speakerName, 3)
		pick := baseV
		var vp, kfPose string
		for k := 0; k < 3; k++ {
			idx := (baseV + k) % 3
			var vpCand string
			if ci == 0 {
				vpCand = dramaJoinDedupCues(scene+"，"+speakerName+prof.vpActs[idx]+"，唇部开合清晰贴合台词", prof.emotion) + "。"
			} else {
				vpCand = dramaJoinDedupCues(speakerName+"话锋未收，"+prof.vpActs[idx]+"，唇部开合贴合后半句台词", prof.emotion) + "。"
			}
			pick, vp, kfPose = idx, vpCand, prof.kfPoses[idx]
			if strings.TrimSpace(vpCand) != strings.TrimSpace(prevVP) {
				break
			}
		}
		kf := truncateAgentRunes(scene+"，"+speakerName+kfPose, 85)
		kf = syncDramaKeyframeSizeText(kf, size)
		return dramaScriptShot{
			Title:            fmt.Sprintf("%s·%s", truncateAgentRunes(speakerName, 4), prof.beat),
			SceneName:        scene,
			CharacterNames:   onChars,
			PropNames:        append([]string(nil), propNames...),
			SpeakerName:      speakerName,
			DialogueMode:     "onscreen",
			Dialogue:         chunk,
			DialogueStartSec: startSec,
			DurationSec:      dur,
			ShotSize:         size,
			CameraAngle:      "平视",
			CameraMove:       "缓推",
			Staging:          speakerName + "居画面表演主体，保持本场相对站位与屏幕方向不变",
			Performance:      prof.emotion,
			EndState:         prof.endState[pick],
			ContinueFromPrev: false,
			SoundDesign:      sound,
			LightingNote:     lighting,
			BeatTag:          beatTag,
			KeyframePrompt:   kf,
			VisualPrompt:     vp,
		}
	}

	// voiceover：决定画面闭唇表演主体
	allowSpOnFrame := func(n string) bool {
		return n != "" && n != "旁白" && !dramaIsNonCharacterSpeakerLabel(n) && (c.allowOnscreen == nil || c.allowOnscreen(n))
	}
	speakerInPrev := false
	for _, cn := range prevChars {
		if speakerName != "" && dramaSpeakerSameCharacter(cn, speakerName) {
			speakerInPrev = true
			break
		}
	}
	onFrame := []string{}
	// 具名内心独白（ln.IsVoiceover）或原本就在画内的说话人：且允许上屏时，拍说话人本人的闭唇内心戏。
	// 场外唱名/画外判断（非内心独白被归为 VO，尤其 allowOnscreen=false 如报幕执事）绝不把说话人画上屏！
	canShowSpeaker := allowSpOnFrame(speakerName) && (ln.IsVoiceover || speakerInPrev)
	if canShowSpeaker {
		onFrame = []string{speakerName}
	} else {
		// 拍场上其他允许出镜的角色（优先沿用紧邻同镜已在画内的对手，再补本场开口角色池，绝不拉跨场角色）
		pool := append(append([]string(nil), prevChars...), othersInScene...)
		for _, cn := range pool {
			cn = strings.TrimSpace(cn)
			if allowSpOnFrame(cn) && !dramaSpeakerSameCharacter(cn, speakerName) && !slices.Contains(onFrame, cn) {
				onFrame = append(onFrame, cn)
			}
			if len(onFrame) >= 2 {
				break
			}
		}
	}

	var kf, vp, staging, endState string
	if len(onFrame) > 0 {
		subj := strings.Join(onFrame[:min(2, len(onFrame))], "、")
		osKfs := []string{
			"眉心微蹙眼底掠过一丝决绝，手指在袖口下缓缓收紧，双唇紧闭",
			"目光凝住正前方一瞬不移，眉梢轻颤后用力压住，双唇紧闭",
			"眸光微沉唇角抿出一道冷线，下颌微抬定住不动，双唇紧闭",
			"眼睫低垂半秒又猛地抬眼，眼底神色由沉转厉，双唇紧闭",
			"眼睑半垂盯着掌前某处呼吸放缓，喉结极轻滚动，双唇紧闭",
			"侧肩微转脖颈绷紧又缓缓松下，余光扫过侧旁，双唇紧闭",
		}
		osVps := []string{
			"双唇紧闭，眉心一点点蹙起，眼底掠过一丝冷意与决然，藏在袖口下的手指缓缓收紧，指节微微泛白。",
			"双唇紧闭，目光定定锁住正前方一瞬不移，眉梢轻颤一下便被强行压住，胸膛随压低的呼吸缓缓起伏。",
			"双唇紧闭，眸光一点点沉下来，唇角抿出一道冷线，下颌微抬又稳稳停住，目光里翻涌着未出口的话。",
			"双唇紧闭，眼睫低垂半秒随即猛地抬眼，眼底神色由沉转厉，鼻翼轻张，身侧拳头悄悄攥紧。",
			"双唇紧闭，眼睑半垂盯着掌前某处，呼吸一点点放沉，喉结极轻地滚了一下，下颌微微绷起又松开。",
			"双唇紧闭，肩膀绷紧半秒又缓缓松下，头微侧半寸余光扫向侧旁又收回，周身气息慢慢收敛。",
		}
		v := dramaChunkHashMod(speakerName+scene, 6) + c.curLineIdx + ci
		pick := v % 6
		vpCand := scene + "，" + subj + osVps[pick]
		for k := 0; k < 6; k++ {
			if strings.TrimSpace(scene+"，"+subj+osVps[(v+k)%6]) != strings.TrimSpace(prevVP) {
				pick = (v + k) % 6
				vpCand = scene + "，" + subj + osVps[pick]
				break
			}
		}
		vp = vpCand
		kf = truncateAgentRunes(scene+"，"+subj+osKfs[pick], 85)
		staging = subj + "居画面主体，胸口与目光朝向情绪焦点方向"
		endState = subj + "唇线紧闭保持神情定格，眼神余韵未散"
	} else {
		envVps := []string{
			scene + "镜头缓慢推过斑驳陈设与地面光影，浮尘在光束里轻轻飘动，空镜无人出现。",
			scene + "镜头平稳横移掠过环境建筑与静物轮廓，枝叶或帘角被微风拂动，空镜无人出现。",
			scene + "镜头微微下摇掠过地面纹理与积水反光，光斑缓缓晃动，空镜无人出现。",
		}
		pick := (dramaChunkHashMod(scene, 3) + c.curLineIdx + ci) % 3
		vp = envVps[pick]
		for k := 0; k < 3; k++ {
			if strings.TrimSpace(envVps[(pick+k)%3]) != strings.TrimSpace(prevVP) {
				pick = (pick + k) % 3
				vp = envVps[pick]
				break
			}
		}
		kf = truncateAgentRunes(scene+"环境空镜构图，光影与陈设层次分明", 85)
		staging = "以场景主要空间结构与光影层次为构图中心"
		endState = "环境光影微动收势"
	}
	kf = syncDramaKeyframeSizeText(kf, size)
	return dramaScriptShot{
		Title:            fmt.Sprintf("心声·%s", truncateAgentRunes(firstPricingNonEmpty(speakerName, "旁白"), 4)),
		SceneName:        scene,
		CharacterNames:   onFrame,
		PropNames:        append([]string(nil), propNames...),
		SpeakerName:      speakerName,
		DialogueMode:     "voiceover",
		Dialogue:         chunk,
		DialogueStartSec: startSec,
		DurationSec:      dramaPlannedShotDuration(0, chunk, startSec, c.paceStyle),
		ShotSize:         size,
		CameraAngle:      "平视",
		CameraMove:       "缓推",
		Staging:          staging,
		Performance:      "眼神与眉间微表情承载内心情绪，双唇紧闭",
		EndState:         endState,
		ContinueFromPrev: false,
		SoundDesign:      sound,
		LightingNote:     lighting,
		BeatTag:          beatTag,
		KeyframePrompt:   kf,
		VisualPrompt:     vp,
	}
}
func cleanDramaKeyframeForOnscreen(kf, speaker string, chars []string) string {
	if strings.TrimSpace(kf) == "" {
		return speaker + "张口说话的自然神情，目光看向对话对象"
	}
	return kf
}

// dramaLineCoveredByShots 检查剧本第 k 句原话是否逐字出现在某镜（或连续同说话人的拆句镜头）dialogue 中。
func dramaShotWindowMatchesLine(shots []dramaScriptShot, start, end int, line dramaScriptLine) bool {
	if start < 0 || end >= len(shots) || end < start || end-start >= 4 {
		return false
	}
	var hb strings.Builder
	for i := start; i <= end; i++ {
		s := shots[i]
		isVoMode := strings.EqualFold(strings.TrimSpace(s.DialogueMode), "voiceover")
		sp := strings.TrimSpace(s.SpeakerName)
		switch {
		case line.Speaker == "旁白" || line.Speaker == "":
			if !isVoMode {
				return false
			}
		case line.IsVoiceover:
			if !isVoMode || sp == "" || !dramaCharacterListContains([]string{sp}, line.Speaker) {
				return false
			}
		default:
			if sp == "" || !dramaCharacterListContains([]string{sp}, line.Speaker) {
				return false
			}
		}
		hb.WriteString(dramaHanOnlyString(s.Dialogue))
	}
	return strings.Contains(hb.String(), dramaHanOnlyString(line.Text))
}

// computeDramaMissingScriptNotes 以「单镜（或连续同说话人拆句）逐字包含 + 说话人一致 + 实例占用」口径找缺失原句。
func computeDramaMissingScriptNotes(script string, p *dramaScriptPlan, maxNotes int) []string {
	if p == nil {
		return nil
	}
	lines := dramaScriptSpokenLines(script)
	used := make([]bool, len(p.Shots))
	notes := []string{}
	hitStarts := []int{}
	for _, line := range lines {
		lineHan := dramaHanOnlyString(line.Text)
		if lineHan == "" || dramaIsNonCharacterSpeakerLabel(line.Speaker) {
			continue
		}
		foundEnd, foundStart := -1, -1
		for i := 0; i < len(p.Shots); i++ {
			if used[i] {
				continue
			}
			for end := i; end < min(len(p.Shots), i+4); end++ {
				skipWindow := false
				for k := i; k <= end; k++ {
					if used[k] {
						skipWindow = true
						break
					}
				}
				if skipWindow {
					break
				}
				if dramaShotWindowMatchesLine(p.Shots, i, end, line) {
					foundStart = i
					foundEnd = end
					for k := i; k <= end; k++ {
						used[k] = true
					}
					break
				}
			}
			if foundEnd >= 0 {
				break
			}
		}
		if foundEnd < 0 {
			preview := line.Text
			if len([]rune(preview)) > 38 {
				preview = string([]rune(preview)[:38]) + "…"
			}
			notes = append(notes, fmt.Sprintf("剧本原台词「%s」（说话人：%s）未逐字出现在该说话人镜头的 dialogue 中，请原样保留原字（严禁改写或塞进 visualPrompt）", preview, line.Speaker))
			if maxNotes > 0 && len(notes) >= maxNotes {
				return notes
			}
		} else {
			hitStarts = append(hitStarts, foundStart)
		}
	}
	outOfOrder := false
	for i := 1; i < len(hitStarts); i++ {
		if hitStarts[i] < hitStarts[i-1] {
			outOfOrder = true
			break
		}
	}
	if outOfOrder && (maxNotes <= 0 || len(notes) < maxNotes) {
		notes = append(notes, "剧本原台词出现的镜头先后顺序与剧本原文不一致（错序），请按剧本原顺序排列镜头")
	}
	return notes
}

// dramaSpeakerMismatchNotes 找出「A 的原台词逐字出现在 B 的说话镜头里（B 是另一个具体角色）」的张冠李戴。
func dramaSpeakerMismatchNotes(script string, p *dramaScriptPlan) []string {
	if p == nil || strings.TrimSpace(script) == "" {
		return nil
	}
	type scriptEntry struct {
		speaker string
		han     string
		raw     string
	}
	entries := []scriptEntry{}
	seenEntry := map[string]bool{}
	for _, ln := range dramaScriptSpokenLines(script) {
		if ln.Speaker == "旁白" || ln.Speaker == "" || dramaIsNonCharacterSpeakerLabel(ln.Speaker) {
			continue
		}
		h := dramaHanOnlyString(ln.Text)
		if len([]rune(h)) < 4 || seenEntry[ln.Speaker+"|"+h] {
			continue
		}
		seenEntry[ln.Speaker+"|"+h] = true
		entries = append(entries, scriptEntry{speaker: ln.Speaker, han: h, raw: ln.Text})
	}
	notes := []string{}
	for i, s := range p.Shots {
		sp := strings.TrimSpace(s.SpeakerName)
		if sp == "" || sp == "角色" || sp == "未指定" || sp == "旁白" || sp == "说话人" {
			continue
		}
		shotHan := dramaHanOnlyString(s.Dialogue)
		if shotHan == "" {
			continue
		}
		for _, e := range entries {
			if dramaSpeakerSameCharacter(sp, e.speaker) {
				continue
			}
			if strings.Contains(shotHan, e.han) {
				preview := e.raw
				if len([]rune(preview)) > 20 {
					preview = string([]rune(preview)[:20]) + "…"
				}
				notes = append(notes, fmt.Sprintf("第 %d 镜说话人为「%s」，台词却包含「%s」的原话「%s」，请核对说话人并拆开台词", i+1, sp, e.speaker, preview))
			}
		}
	}
	return notes
}

type dramaMergedPlanItem struct {
	Locked *model.DramaShot
	Script *dramaScriptShot
}

// mergeLockedDramaScriptShots 把锁定旧镜按原剧情顺序插回重拆的新分镜，去掉与锁定镜台词重复的 LLM 重拆副本，保证最终顺序与台词不重复。
// 规则：
// 1) 说话人隔离：锁定镜有明确说话人时，绝不吞掉另一个角色镜头的同台词（如沈清河锁定的「住手！」不能吃下周齐新拆的「住手！」）。
// 2) 部分锁定不吞整句：新镜完整原话比锁定句多出 ≥4 个汉字且锁定句是其前缀时，只剥掉新镜开头重复片段、保留后半句紧跟锁定镜之后。
// 3) 无台词锁定镜插位场次对齐：有同场块则夹进同场块内；找不到同场块则吸附到最近的场间边界，绝不插进另一场连续对白中间。
func mergeLockedDramaScriptShots(lockedShots []model.DramaShot, newShots []dramaScriptShot, origTotal int, sceneNameOf func(string) string, speakerNameOfOpt ...func(string) string) []dramaMergedPlanItem {
	locked := append([]model.DramaShot(nil), lockedShots...)
	ns := append([]dramaScriptShot(nil), newShots...)
	slices.SortStableFunc(locked, func(a, b model.DramaShot) int {
		if a.SortOrder != b.SortOrder {
			return a.SortOrder - b.SortOrder
		}
		return strings.Compare(a.ID, b.ID)
	})
	if len(locked) == 0 {
		out := make([]dramaMergedPlanItem, 0, len(ns))
		for i := range ns {
			s := ns[i]
			s.ContinueFromPrev = s.ContinueFromPrev && i > 0
			out = append(out, dramaMergedPlanItem{Script: &s})
		}
		return out
	}
	if origTotal <= 0 {
		origTotal = max(1, len(locked))
		for _, l := range locked {
			origTotal = max(origTotal, l.SortOrder)
		}
	}

	speakerNameOf := func(string) string { return "" }
	if len(speakerNameOfOpt) > 0 && speakerNameOfOpt[0] != nil {
		speakerNameOf = speakerNameOfOpt[0]
	}

	removed := make([]bool, len(ns))
	insertAtNewIdx := make([]int, len(locked)) // 插入在 ns 中哪个原下标之前（=len(ns) 表示尾部）
	searchFrom := 0
	prevNewIdx := 0
	for k, L := range locked {
		lockHan := dramaHanOnlyString(L.Dialogue)
		lSp := strings.TrimSpace(speakerNameOf(L.SpeakerAssetID))
		bestIdx := -1
		bestScore := 0.0
		for j := searchFrom; j < len(ns); j++ {
			if removed[j] {
				continue
			}
			candHan := dramaHanOnlyString(ns[j].Dialogue)
			if lockHan != "" && candHan != "" {
				cSp := strings.TrimSpace(ns[j].SpeakerName)
				if lSp != "" && cSp != "" && !dramaSpeakerSameCharacter(lSp, cSp) {
					continue // 不同角色的同名台词互不吞并
				}
				score := 0.0
				if strings.Contains(candHan, lockHan) || strings.Contains(lockHan, candHan) {
					score = 2.0
				} else {
					r := dramaBigramRecallSet(lockHan, candHan)
					if r >= 0.55 {
						score = r
					}
				}
				if score <= 0 {
					continue
				}
				scName := ns[j].SceneName
				if sceneNameOf != nil && L.SceneAssetID != "" {
					lScene := sceneNameOf(L.SceneAssetID)
					if lScene != "" && scName != "" {
						if strings.TrimSpace(lScene) == strings.TrimSpace(scName) || dramaSceneKeyCompatible(lScene, scName) {
							score += 0.4
						} else {
							score -= 1.5 // 跨场文本偶然相似不轻易吃掉
							if score < 1.0 {
								continue
							}
						}
					}
				}
				if score > bestScore {
					bestScore = score
					bestIdx = j
				}
			}
		}
		if bestIdx >= 0 {
			candHan := dramaHanOnlyString(ns[bestIdx].Dialogue)
			insertPos := bestIdx
			keepRem := false
			if lockHan != "" && candHan != "" && lockHan != candHan {
				extraHan := len([]rune(candHan)) - len([]rune(lockHan))
				if extraHan >= 4 && (strings.HasPrefix(candHan, lockHan) || strings.HasSuffix(candHan, lockHan)) {
					rem := dramaStripHanSpanFromText(ns[bestIdx].Dialogue, lockHan)
					if dramaHanOnlyCount(rem) >= 2 {
						ns[bestIdx].Dialogue = rem
						keepRem = true
						if strings.HasSuffix(candHan, lockHan) && !strings.HasPrefix(candHan, lockHan) {
							insertPos = bestIdx + 1
						}
					}
				}
			}
			if !keepRem {
				removed[bestIdx] = true
			}
			insertAtNewIdx[k] = insertPos
			searchFrom = bestIdx + 1
			if keepRem {
				searchFrom = bestIdx
			}
			prevNewIdx = insertPos
		} else {
			frac := float64(L.SortOrder-1) / float64(max(1, origTotal))
			est := int(math.Round(frac * float64(len(ns))))
			if sceneNameOf != nil && L.SceneAssetID != "" {
				lScene := strings.TrimSpace(sceneNameOf(L.SceneAssetID))
				if lScene != "" {
					firstIn, lastIn, foundScene := -1, -1, false
					for j, nj := range ns {
						scName := strings.TrimSpace(nj.SceneName)
						if scName != "" && dramaSceneKeyCompatible(lScene, scName) {
							if !foundScene {
								firstIn = j
								foundScene = true
							}
							lastIn = j
						}
					}
					if foundScene {
						est = min(max(est, firstIn), lastIn)
					} else {
						boundaries := []int{0, len(ns)}
						for j := 1; j < len(ns); j++ {
							ps, cs := strings.TrimSpace(ns[j-1].SceneName), strings.TrimSpace(ns[j].SceneName)
							if (ps != "" || cs != "") && !dramaSceneKeyCompatible(ps, cs) {
								boundaries = append(boundaries, j)
							}
						}
						nearest, bestDist := est, math.MaxInt
						for _, b := range boundaries {
							d := b - est
							if d < 0 {
								d = -d
							}
							if d < bestDist {
								bestDist = d
								nearest = b
							}
						}
						est = nearest
					}
				}
			}
			if est < prevNewIdx {
				est = prevNewIdx
			}
			if est > len(ns) {
				est = len(ns)
			}
			insertAtNewIdx[k] = est
			prevNewIdx = est
		}
	}
	// 单调位置夹紧：锁定镜保持原有先后顺序
	for k := 1; k < len(locked); k++ {
		if insertAtNewIdx[k] < insertAtNewIdx[k-1] {
			insertAtNewIdx[k] = insertAtNewIdx[k-1]
		}
	}

	out := []dramaMergedPlanItem{}
	lk := 0
	for j := 0; j <= len(ns); j++ {
		for lk < len(locked) && insertAtNewIdx[lk] <= j {
			l := locked[lk]
			out = append(out, dramaMergedPlanItem{Locked: &l})
			lk++
		}
		if j < len(ns) && !removed[j] {
			s := ns[j]
			out = append(out, dramaMergedPlanItem{Script: &s})
		}
	}
	return out
}
