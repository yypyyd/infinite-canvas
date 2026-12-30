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
	"喝骂声", "怒喝声", "呵斥声", "呼喊声", "吆喝声", "说话声", "低语声", "嘶吼声", "惊呼声", "怒吼声", "歌声", "哭声", "叫骂声",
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
			// 子句与该角色声音相关（名字在子句内或子句本身以「场外/画外/传来…声」开头）则视为纯声音提及
			if strings.Contains(c, name) || strings.HasPrefix(c, "场外") || strings.HasPrefix(c, "画外") || strings.HasPrefix(c, "耳边") || strings.HasPrefix(c, "远处传来") {
				continue
			}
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

// dramaStripCrossSceneLeakedCharacters 清洗大模型拆镜把「其他场次才登场的角色」幻觉写进本场镜头提示词与出镜名单的问题。
// 判定条件刻意保守：该角色在剧本其它场有台词、在本场所有原始剧本行（含动作描述与台词正文）中均未被提及。
// 清洗时从首帧/视频提示词中彻底移除其姓名子句（不写「不要出现X」等否定提示，避免生图模型被角色名 token 反向诱导）。
func dramaStripCrossSceneLeakedCharacters(p *dramaScriptPlan, script string, rawLines []dramaScriptLine) {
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

	stripPromptNames := func(prompt string, banned map[string]bool, keepNames []string) string {
		p := strings.TrimSpace(prompt)
		if p == "" || len(banned) == 0 {
			return p
		}
		trailStop := strings.HasSuffix(p, "。")
		clauses := strings.Split(strings.TrimRight(p, "。"), "，")
		outCl := []string{}
		for _, cl := range clauses {
			cl = strings.TrimSpace(cl)
			if cl == "" {
				continue
			}
			hit := false
			for bn := range banned {
				if strings.Contains(cl, bn) {
					hit = true
					break
				}
			}
			if !hit {
				outCl = append(outCl, cl)
				continue
			}
			hasOther := false
			for _, kn := range keepNames {
				if kn != "" && !banned[kn] && strings.Contains(cl, kn) {
					hasOther = true
					break
				}
			}
			if !hasOther {
				continue // 纯泄露角色描述子句：整句剥离，避免残留无主语半句
			}
			for bn := range banned {
				cl = strings.ReplaceAll(cl, bn, "")
			}
			cl = strings.NewReplacer("与，", "，", "、，", "，", "和，", "，", "与。", "。", "、。", "。", "和。", "。", "与", "", "和", "").Replace(cl)
			cl = strings.Trim(cl, "，、与和 ")
			if cl != "" {
				outCl = append(outCl, cl)
			}
		}
		res := strings.Join(outCl, "，")
		if res != "" && trailStop {
			res += "。"
		}
		return res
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
		for _, sp := range speakers {
			if sp == s.SpeakerName {
				continue
			}
			if !strings.Contains(rawText, sp) {
				// 只剥离画面提示/名单，不动该镜头自身的台词文本（Dialogue 由逐字对齐保证）
				if slices.Contains(s.CharacterNames, sp) || strings.Contains(s.KeyframePrompt, sp) || strings.Contains(s.VisualPrompt, sp) {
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
		s.KeyframePrompt = stripPromptNames(s.KeyframePrompt, banned, newChars)
		s.VisualPrompt = stripPromptNames(s.VisualPrompt, banned, newChars)
		if strings.TrimSpace(s.KeyframePrompt) == "" {
			if len(newChars) > 0 {
				s.KeyframePrompt = scName + "场景画面，" + strings.Join(newChars, "、") + "自然入画"
			} else {
				s.KeyframePrompt = scName + "场景环境定场画面"
			}
		}
	}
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
		if !slices.Contains(chars, speakerName) {
			chars = append([]string{speakerName}, chars...)
		}
		// 首片同样给具体构图与微表情/手势动作，不用「面向对话对象自然开口说话」同质模板；ci=0 保证首片拍说话人本人而非反应镜
		sh := c.buildOnscreenContinuation(line, dramaScriptShot{SceneName: scene, ShotSize: "近景", LightingNote: ""}, speakerName, chars, dialogueChunk, 0, c.paceStyle)
		sh.ContinueFromPrev = false
		sh.BeatTag = "原句保真"
		return sh
	}
	limit := c.spec.MaxVoiceoverChars
	chunks := dramaChunkScriptDialogueVerbatim(dialogueChunk, limit)
	firstChunk := chunks[0]
	chars = filterCharsExcludingSpeaker(chars, speakerName)
	samePrev := prevOutScene != "" && scene != "" && prevOutScene == scene
	subj := strings.Join(filterCharsExcludingSpeaker(chars, speakerName), "、")
	var kf, vp, size, staging, endState string
	if !samePrev {
		if subj != "" {
			kf = truncateAgentRunes(scene+"定场起幅，"+subj+"按本场方位分立就位，保持戒备对峙的起势姿态，衣摆自然轻拂", 85)
			vp = scene + "定场展开：光线与微尘自然浮动，" + subj + "保持静态戒备站姿，仅呼吸起伏、衣摆轻摆与眼神细微移动，全程嘴唇闭合不说话。"
			staging = subj + "分立画面两侧相对而立，间距与方位清晰，互不遮挡"
		} else {
			kf = truncateAgentRunes(scene+"定场起幅，空间结构与陈设层次分明，光线氛围符合本场时段，环境空镜", 85)
			vp = scene + "空间纵深与陈设缓慢展开，薄雾或光线微尘自然浮动，环境氛围自然流动，画面无人开口说话。"
			staging = "以场景主要空间结构与地标为构图中心"
		}
		size = "全景"
		endState = "画面人物保持戒备站位，余音落定"
	} else {
		if subj != "" {
			kf = truncateAgentRunes(scene+"内景别构图，"+subj+"保持当前方位与姿态，神情专注，嘴唇自然闭合", 85)
			vp = subj + "保持原有站位与呼吸节奏，仅有眼神微动、发丝与衣摆轻拂，画面人物全程嘴唇闭合不开口。"
			staging = subj + "保持画面左右站位，间距稳定不重叠"
		} else {
			kf = truncateAgentRunes(scene+"环境近景构图，陈设纹理清晰，光影平稳自然", 85)
			vp = scene + "环境细节平稳呈现，空气微尘与光线缓慢浮动，全程安静无人说话。"
			staging = "以环境主体为画面中心"
		}
		size = "中景"
		endState = "保持当前站位与情绪余韵"
	}
	startSec := 0.35
	dur := dramaPlannedShotDuration(0, firstChunk, startSec, c.paceStyle)
	sound := "贴合画面的现场环境底噪"
	if mode == "voiceover" {
		sound = "现场环境底噪延续"
	}
	return dramaScriptShot{
		Title:            fmt.Sprintf("原句保真·%s", truncateAgentRunes(firstPricingNonEmpty(speakerName, "旁白"), 6)),
		SceneName:        scene,
		CharacterNames:   chars,
		PropNames:        nil,
		SpeakerName:      speakerName,
		DialogueMode:     mode,
		Dialogue:         firstChunk,
		DialogueStartSec: startSec,
		DurationSec:      dur,
		ShotSize:         size,
		CameraAngle:      "平视",
		CameraMove:       "缓推",
		Staging:          staging,
		Performance:      "眼神专注，微表情随语义自然变化",
		EndState:         endState,
		ContinueFromPrev: false,
		SoundDesign:      sound,
		LightingNote:     "",
		BeatTag:          "原句保真",
		KeyframePrompt:   kf,
		VisualPrompt:     vp,
	}
}

// alignDramaVerbatimScriptLines 用单调 DP 把分镜 dialogue 对齐到剧本原话：恢复漏句、剥掉脑补串词与画面复述、纠正张冠李戴并保持剧本顺序。
func alignDramaVerbatimScriptLines(p *dramaScriptPlan, script string, isKnownChar func(string) bool, paceStyle string, allowOnscreen ...func(string) bool) {
	if p == nil || strings.TrimSpace(script) == "" {
		return
	}
	rawLines := dramaScriptSpokenLines(script)
	dramaStripCrossSceneLeakedCharacters(p, script, rawLines)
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

	// 0. 预处理说话人张冠李戴：某镜 dialogue 原样（或近原样）属于角色 X 的剧本句，但挂在另一个具体角色 Y 镜头里且 Y 在剧本中没有这句 → 清空串词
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
		}
	}

	matches := computeDramaScriptShotAlignments(work, lines, lineSpeakers, isKnownChar)
	matchedShotAt := map[int]int{} // si -> 在 matches 中的下标
	for k, m := range matches {
		matchedShotAt[m.si] = k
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
			chars := filterCharsExcludingSpeaker(refChars, sp)
			if mode == "onscreen" {
				chars = []string{sp}
			}
			limit := ctx.spec.MaxOnscreenChars
			if mode == "voiceover" {
				limit = ctx.spec.MaxVoiceoverChars
			}
			chunks := dramaChunkScriptDialogueVerbatim(ln.Text, limit)
			s := ctx.buildShotFromLine(lnCopy, sc, prevOutScene, chars, chunks[0])
			// 用真实整行台词做首个 build 保证 mode/SpeakerName 一致后填入分片 1
			s.Dialogue = chunks[0]
			s.DurationSec = dramaPlannedShotDuration(s.DurationSec, chunks[0], s.DialogueStartSec, paceStyle)
			s.LightingNote = firstNonEmptyLighting(work, prevOutScene, refScene)
			emit(s, true)
			for ci := 1; ci < len(chunks); ci++ {
				cs := s
				if mode == "onscreen" {
					cs = ctx.buildOnscreenContinuation(lnCopy, s, s.SpeakerName, chars, chunks[ci], ci, paceStyle)
				} else {
					cs.Dialogue = chunks[ci]
					cs.DialogueStartSec = 0.25
					cs.ContinueFromPrev = false
					cs.ShotSize = sizeAlternateFromPrev(s.ShotSize, ci)
					cs.KeyframePrompt = syncDramaKeyframeSizeText(s.KeyframePrompt, cs.ShotSize)
					cs.DurationSec = dramaPlannedShotDuration(4, chunks[ci], cs.DialogueStartSec, paceStyle)
				}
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
			ln := lines[m.lj]
			lnCopy := ln
			lnCopy.Speaker = lineSpeakers[m.lj]
			base := work[m.si]
			mode, speakerName := ctx.modeAndSpeaker(lnCopy, &base)
			chars := append([]string(nil), base.CharacterNames...)
			forcedOffscreenVO := false
			if mode == "onscreen" && speakerName != "" {
				// 场外唱名/画外判断声但误标 onscreen（说话人不在首帧构图内且画面不含其入画说话，或画面明写全场不开口）：
				// 归为 voiceover 画外配音，避免台上其他角色被强加张嘴对口型指令、或把场外人物母图塞进首帧。
				inKP := dramaPromptMentionsName(base.KeyframePrompt, speakerName)
				depicted := dramaSpeakerDepictedInPrompt(speakerName, base.KeyframePrompt, base.VisualPrompt)
				allSilent := dramaEveryoneSilentRe.MatchString(base.VisualPrompt + "。" + base.KeyframePrompt)
				if !inKP && (!depicted || allSilent) {
					mode = "voiceover"
					forcedOffscreenVO = true
					chars = filterCharsExcludingSpeaker(chars, speakerName)
				}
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
				// 内心独白/自述：若原画面本身就把说话人画在镜头里（出镜名单或面部/身体表演描述），保留说话人出镜并锁死不动嘴；
				// 若画面拍的是他人反应或环境，则说话人保持画外，绝不在同一镜头里又「严禁画进画面」又写他开口说话。
				speakerShownInVO := !forcedOffscreenVO && dramaSpeakerDepictedOnScreen(speakerName, chars, base.KeyframePrompt, base.VisualPrompt)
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
				base.VisualPrompt = dramaCleanVoiceoverVisualText(base.VisualPrompt)
				base.KeyframePrompt = dramaCleanVoiceoverVisualText(base.KeyframePrompt)
				base.Performance = dramaCleanVoiceoverVisualText(base.Performance)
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
			}
			base.DurationSec = dramaPlannedShotDuration(base.DurationSec, firstChunk, base.DialogueStartSec, paceStyle)
			if base.DialogueStartSec < 0.1 {
				base.DialogueStartSec = 0.35
				base.DurationSec = dramaPlannedShotDuration(base.DurationSec, firstChunk, base.DialogueStartSec, paceStyle)
			}
			emit(base, true)
			for ci := 1; ci < len(chunks); ci++ {
				if mode == "voiceover" {
					// 内心独白/旁白拆句后各片延续同一画面人物与光线关系（保留主角入画则继续拍主角闭口表演），避免续段突然切成无人空镜或张嘴
					cs := base
					cs.Dialogue = chunks[ci]
					cs.DialogueStartSec = 0.25
					cs.ContinueFromPrev = false
					cs.CameraMove = "缓推"
					cs.ShotSize = sizeAlternateFromPrev(out[len(out)-1].ShotSize, ci)
					cs.KeyframePrompt = syncDramaKeyframeSizeText(base.KeyframePrompt, cs.ShotSize)
					cs.DurationSec = dramaPlannedShotDuration(4, chunks[ci], cs.DialogueStartSec, paceStyle)
					emit(cs, true)
					continue
				}
				prevSizeShot := base
				if len(out) > 0 {
					prevSizeShot.ShotSize = out[len(out)-1].ShotSize
				}
				cs := ctx.buildOnscreenContinuation(lnCopy, prevSizeShot, speakerName, chars, chunks[ci], ci, paceStyle)
				cs.LightingNote = base.LightingNote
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
	// 防御性跨场接力清理：相邻 SceneName 明确不同场景时关闭 ContinueFromPrev
	for i := 1; i < len(p.Shots); i++ {
		ps, cs := p.Shots[i-1].SceneName, p.Shots[i].SceneName
		if (ps != "" || cs != "") && !dramaSceneKeyCompatible(ps, cs) {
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
func (c *dramaScriptAlignContext) buildOnscreenContinuation(ln dramaScriptLine, base dramaScriptShot, speakerName string, chars []string, chunk string, ci int, paceStyle string) dramaScriptShot {
	size := sizeAlternateFromPrev(base.ShotSize, ci)
	startSec := 0.3
	dur := dramaPlannedShotDuration(0, chunk, startSec, paceStyle)
	lighting := base.LightingNote
	sound := "现场环境底噪延续"
	props := append([]string(nil), base.PropNames...)

	otherChar := ""
	for _, cn := range filterCharsExcludingSpeaker(chars, speakerName) {
		if strings.TrimSpace(cn) != "" && !dramaIsNonCharacterSpeakerLabel(cn) {
			otherChar = strings.TrimSpace(cn)
			break
		}
	}
	if otherChar == "" {
		for _, cn := range filterCharsExcludingSpeaker(base.CharacterNames, speakerName) {
			if strings.TrimSpace(cn) != "" {
				otherChar = strings.TrimSpace(cn)
				break
			}
		}
	}

	scene := strings.TrimSpace(base.SceneName)
	if scene == "" {
		scene = strings.TrimSpace(ln.Scene)
	}
	if scene == "" {
		scene = "本场场景"
	}

	// L-cut 听者反应：仅在同名台词拆片且确实有另一名入画角色时使用；prompt 里绝不写说话人名字，避免把说话人又塞回画面
	if ci%2 == 1 && otherChar != "" && dramaHanOnlyCount(chunk) <= 16 {
		reSize := size
		switch dramaNormalizeShotSize(size) {
		case "大特写", "特写":
			reSize = "近景"
		case "中景", "全景", "远景":
			reSize = "中近景"
		default:
			if reSize == "" {
				reSize = "中近景"
			}
		}
		kf := truncateAgentRunes(scene+"，"+otherChar+"眉眼与面部居画面主体，安静倾听的神情，眼神专注锁住说话方向，双唇紧闭", 85)
		vp := otherChar + "听着对方话音，眉心微微牵动，目光随字句一瞬不移，呼吸略沉，指尖在袖口边轻轻收紧，全程嘴唇紧闭不开口。"
		return dramaScriptShot{
			Title:            fmt.Sprintf("%s话落·%s反应", truncateAgentRunes(speakerName, 4), truncateAgentRunes(otherChar, 4)),
			SceneName:        scene,
			CharacterNames:   []string{otherChar},
			PropNames:        nil,
			SpeakerName:      speakerName,
			DialogueMode:     "voiceover",
			Dialogue:         chunk,
			DialogueStartSec: 0.2,
			DurationSec:      dramaPlannedShotDuration(0, chunk, 0.2, paceStyle),
			ShotSize:         reSize,
			CameraAngle:      "平视",
			CameraMove:       "缓推",
			Staging:          otherChar + "位于画面主体倾听位，胸口朝向说话声来源方向",
			Performance:      "眉心微蹙，眼神专注跟随话音变化，双唇紧闭",
			EndState:         otherChar + "保持凝神倾听姿态，呼吸稍顿",
			ContinueFromPrev: false,
			SoundDesign:      sound,
			LightingNote:     lighting,
			BeatTag:          "对手反应",
			KeyframePrompt:   kf,
			VisualPrompt:     vp,
		}
	}

	// 说话人继续说的镜头：按景别写具体身体范围、微表情与物理动作，避免多片共用一个「自然开口说话」模板
	normSize := dramaNormalizeShotSize(size)
	var kf, vp, endState string
	if normSize == "特写" || normSize == "大特写" {
		kf = truncateAgentRunes(scene+"，"+speakerName+"眉心、眼睫与唇角特写，眉心微蹙，目光定定锁住画外正前方，唇线轻启", 85)
		vp = speakerName + "眉心收紧、下颌微抬，迎着对方视线一字一句把话说定，眼底神色随语气一点点沉下来，额前发丝随呼吸轻拂脸侧。"
		endState = speakerName + "语毕唇线抿紧，目光依然定住不移"
	} else {
		switch (ci / 2) % 3 {
		case 0:
			kf = truncateAgentRunes(scene+"，"+speakerName+"肩胸以上居画面主体，身体前倾半分，右手抬至胸前半握，眉峰压低", 85)
			vp = speakerName + "接住方才话头继续往下说，右手抬起半寸用力一沉强调语气，眉峰微压，袖口随抬腕带起一阵轻风，目光始终钉在对方身上。"
			endState = speakerName + "手势停在半空收势，话音落定"
		case 1:
			kf = truncateAgentRunes(scene+"，"+speakerName+"侧前方半身构图，胸口微侧朝对话方向，下颌收紧，左手按紧腰间器物", 85)
			vp = speakerName + "侧过肩向前逼半步接着往下说，指节在身侧攥紧，腮帮微咬，眼神从对方脸上扫过带着压不住的急意，衣摆随踏步旋开。"
			endState = speakerName + "半步踏定，肩头起伏逐渐平复"
		default:
			kf = truncateAgentRunes(scene+"，"+speakerName+"半身立于画面三分线处，抬头直视正前方，眉眼展开，手臂自然垂在身侧微张", 85)
			vp = speakerName + "深吸一口气把后半句稳稳说完，紧锁的眉心略微松开，下颌轻点像是给自己下定论，胸口随长舒一口气沉下去，碎发在光里轻动。"
			endState = speakerName + "长舒一口气，肩膀微沉定住身形"
		}
	}
	kf = syncDramaKeyframeSizeText(kf, size)
	if !dramaCharacterListContains(chars, speakerName) {
		chars = append([]string{speakerName}, chars...)
	}
	return dramaScriptShot{
		Title:            fmt.Sprintf("承接·%s", truncateAgentRunes(speakerName, 6)),
		SceneName:        scene,
		CharacterNames:   chars,
		PropNames:        props,
		SpeakerName:      speakerName,
		DialogueMode:     "onscreen",
		Dialogue:         chunk,
		DialogueStartSec: startSec,
		DurationSec:      dur,
		ShotSize:         size,
		CameraAngle:      "平视",
		CameraMove:       "缓推",
		Staging:          speakerName + "保持本场相对站位与屏幕方向不变，重心随语气微移",
		Performance:      "眉心与下颌随语气递进收紧，眼神聚焦对方不移开",
		EndState:         endState,
		ContinueFromPrev: false,
		SoundDesign:      sound,
		LightingNote:     lighting,
		BeatTag:          "语气递进",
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
