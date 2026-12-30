package service

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/yypyyd/infinite-canvas/model"
)

type dramaPaceSpec struct {
	ShotCountRange    string
	DurRange          string
	DurFocus          string
	TotalSecRange     string
	ScriptWordRange   string
	DialogueBudget    string
	MaxShotSec        int
	MaxOnscreenChars  int
	MaxVoiceoverChars int
	TargetShotMedian  string
}

func dramaPaceSpecFor(paceStyle string) dramaPaceSpec {
	if normalizeDramaPaceStyle(paceStyle) == "fast" {
		return dramaPaceSpec{
			ShotCountRange:    "14–20 个",
			DurRange:          "2–6",
			DurFocus:          "动作交锋 2–4 秒、短台词 3–4 秒、眼神/道具特写 2–3 秒、大招爆点最多 6 秒",
			TotalSecRange:     "50–68 秒",
			ScriptWordRange:   "正文（动作提示+台词）建议 380–560 字",
			DialogueBudget:    "135–210 字",
			MaxShotSec:        8,
			MaxOnscreenChars:  22,
			MaxVoiceoverChars: 26,
			TargetShotMedian:  "3–4 秒",
		}
	}
	return dramaPaceSpec{
		ShotCountRange:    "16–24 个",
		DurRange:          "2–7",
		DurFocus:          "常规对白 3–5 秒、反应/特写 2–4 秒、对峙铺垫 4–6 秒、高潮重场最多 8–10 秒",
		TotalSecRange:     "70–90 秒",
		ScriptWordRange:   "正文（动作提示+台词）建议 520–720 字",
		DialogueBudget:    "160–250 字",
		MaxShotSec:        10,
		MaxOnscreenChars:  24,
		MaxVoiceoverChars: 30,
		TargetShotMedian:  "4 秒左右",
	}
}

// dramaGenreDirectorBlock 按题材注入专属镜头语言与节奏方法论（文戏怎么压、打戏怎么拆、情绪怎么给）。
func dramaGenreDirectorBlock(project model.DramaProject, script string) string {
	text := project.StyleKey + " " + project.StylePrompt + " " + project.Title + " " + project.WorldSummary + " " + string([]rune(script)[:min(len([]rune(script)), 320)])
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(text, w) {
				return true
			}
		}
		return false
	}
	switch {
	case has("玄幻", "修仙", "仙侠", "国漫", "热血", "宗门", "剑阁", "灵力", "飞剑", "妖兽", "突破", "xianxia", "guoman"):
		return "【本剧题材导演基调：玄幻/国漫热血——文戏压稳，武戏碎切】：对峙与放狠话用中近景/近景稳住气场（缓推或固定，配眼神压迫，不要慌手慌脚乱动）；真正交手必须拆成 2–4 秒短镜按「起势蓄力 → 碰撞瞬间特写 → 受力/倒退反应」逐拍切分，严禁一镜塞完三剑三挡；主角憋大招/绝杀前留一拍 2 秒静止蓄力特写，再切爆发；内心独白用面部特写+画外旁白承载，人物不张嘴。"
	case has("权谋", "宫斗", "宅斗", "古言", "王爷", "侯府", "贵妃", "丞相"):
		return "【本剧题材导演基调：古风权谋/古言——藏锋、潜台词与微表情博弈】：以过肩正反打与中近景对峙为主，话里有话时用 2–3 秒眼神、指尖摩挲杯盏、佛珠停住等细节特写切出潜台词；反转揭晓前压慢节奏给一方笃定特写，再切另一方瞳孔骤缩。"
	case has("悬疑", "探案", "惊悚", "诡", "凶案", "灵异", "谜案"):
		return "【本剧题材导演基调：悬疑探案——信息控制与不安感】：多用低机位、过肩窥视构图与半明半暗的光影交界；线索先给道具微距特写、再给人物瞳孔变化反应，不一次把谜底全拍出来；压迫感靠环境声音（脚步、门锁、水滴）先于危险画面出现。"
	case has("末世", "废土", "丧尸", "科幻", "星际", "机甲", "末日"):
		return "【本剧题材导演基调：末世/科幻——尺度压迫与生存紧迫感】：环境大远景交代废土压迫与人物渺小，紧接近景伤痕/物资匮乏细节，景别反差要大；战斗与逃亡镜头短促（2–4 秒），危机来临前用半秒级静帧蓄力制造窒息感。"
	case has("都市", "总裁", "霸总", "婚恋", "离婚", "职场", "豪门", "情感"):
		return "【本剧题材导演基调：都市情感——近景表演与关系张力】：以中近景、过肩正反打和手持微晃贴近感为主，少用大全景空镜拖时间；争吵升级时景别从双人中景收进单人近景再切特写，委屈/隐忍用眼眶泛红、咬唇、指尖攥紧等具体微表情表达。"
	default:
		return "【本剧题材导演基调：短剧爽感节奏】：文戏对峙稳（中近景正反打+微表情递进），冲突与动作碎（2–4 秒短镜按起因→碰撞→结果逐拍拆解），情绪爆点给特写，景别随情绪张力递进不要平推。"
	}
}

var dramaCameraCutTokens = []string{
	"切镜", "切至", "切到", "切入", "切换", "转切", "跳切", "急切", "快切", "硬切", "猛切",
	"切特写", "切眼部", "切近景", "切中景", "切全景", "换机位", "换角度", "另一机位", "分屏", "切黑", "黑场",
}

func dramaCameraMoveHasCut(s string) bool {
	for _, tok := range dramaCameraCutTokens {
		if strings.Contains(s, tok) {
			return true
		}
	}
	return strings.Contains(s, "切") && strings.Contains(s, "特写")
}

var (
	dramaCameraFramingPrefix = regexp.MustCompile(`^(竖屏|横屏|竖幅|横幅|低机位|高机位|平视|微仰|仰视|俯视|俯拍|仰拍|正面|侧面|侧向|背面|内侧|外侧|镜头|院内|台侧)+`)
	dramaCameraSizeNoun      = regexp.MustCompile(`^(两人|双人|三人|多人)?(中全景|中近景|中景|近景|大特写|特写|全景|远景)+`)
	dramaCameraParenNote     = regexp.MustCompile(`（[^）]*）|\([^)]*\)`)
)

func dramaIsMotionClause(s string) bool {
	return containsDramaAny(s, "推", "拉", "摇", "移", "跟", "升", "降", "环", "旋", "固定", "静止", "稳", "晃", "俯冲", "手持", "下压", "抬升", "压低", "跟拍", "横移", "变焦", "贴随", "追随", "冲锋", "突进")
}

// cleanDramaCameraMoveText 剥掉运镜里混入的「竖屏低机位中全景」机位景别前缀、「最后急切沈清河眼部特写」切镜分句，
// 一镜只保留一种干净的连续运镜，绝不按字节截断词语。
func cleanDramaCameraMoveText(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "固定机位"
	}
	parts := strings.FieldsFunc(s, func(r rune) bool {
		return r == '，' || r == ',' || r == '。' || r == '；' || r == ';' || r == '\n'
	})
	for _, p := range parts {
		c := strings.TrimSpace(dramaCameraParenNote.ReplaceAllString(p, ""))
		if c == "" || dramaCameraMoveHasCut(c) {
			continue
		}
		// 去掉「随XX」场景描述前缀，保留具体运镜动作（如「随碎石迸裂迅速抬升」保留）
		c = dramaCameraFramingPrefix.ReplaceAllString(c, "")
		c = strings.TrimSpace(c)
		for {
			next := dramaCameraSizeNoun.ReplaceAllString(c, "")
			if next == c {
				break
			}
			c = strings.TrimSpace(next)
		}
		c = strings.Trim(c, "，,、。 ")
		if c == "" {
			continue
		}
		if !dramaIsMotionClause(c) {
			continue
		}
		c = strings.ReplaceAll(c, "固定构图", "固定机位")
		c = strings.ReplaceAll(c, "固定镜头", "固定机位")
		c = strings.ReplaceAll(c, "固定拍摄", "固定机位")
		r := []rune(c)
		if len(r) > 24 {
			continue
		}
		return strings.Trim(c, "，,、。 ")
	}
	return "固定机位"
}

var dramaSpeechVerbs = []string{
	"说道", "喊道", "吼道", "低喝", "怒吼", "暴喝", "喝道", "质问", "问道", "答道", "回道",
	"报幕", "念道", "念叨", "自语", "低语", "耳语", "嘀咕", "骂道", "冷笑道", "笑道", "叹道", "提醒道",
	"开口道", "出声道", "宣告", "宣布", "高呼", "嘶吼", "咆哮", "轻声道", "沉声道", "厉声道",
	"说", "喊", "吼", "问", "答", "喝", "念", "讲",
}

var (
	dramaColonQuotePattern = regexp.MustCompile(`[^，。；\n]{0,24}[：:]\s*(?:“[^”]*”|「[^」]*」|"[^"]*")`)
	dramaAnyQuotePattern   = regexp.MustCompile(`“[^”]*”|「[^」]*」|"[^"]*"`)
	dramaMoveCutBlack      = regexp.MustCompile(`[^，。；]{0,12}(硬切黑|切黑|切至黑场)[^，。；]{0,12}`)
	// 只匹配紧邻引号的前缀末尾发声动词，严禁裸子串 Contains("道") 把「剑道石碑」误判成说话
	dramaSpeechPrefixTailRe     = regexp.MustCompile(`(?:说道|喊道|吼道|讲道|低喝|怒吼|暴喝|冷喝|轻喝|厉喝|喝道|质问|问道|答道|回道|报幕|念道|念叨|自语|低语|耳语|嘀咕|骂道|冷笑道|笑道|叹道|提醒道|提醒|开口道|开口|出声道|出声|宣告|宣布|高呼|嘶吼|咆哮|轻声道|沉声道|厉声道|冷声道|柔声道|命令|求饶|哭诉|呼喊|喊声|叫声|答话|说话|回话|接话|搭话|念白|独白|旁白|画外音?|内心独白|心声|[说喊问答案喝念吼讲])(?:一声|了一声|了声)?\s*[：:]?\s*$`)
	dramaNonSpeechQuotePrefixRe = regexp.MustCompile(`(?:默念|默诵|口诀|心法|功法|咒语|经文|铭文|碑文|石刻|石碑|牌匾|招牌|绣着|印着|刻着|刻有|写着|上书|字条|纸条|书信|玉简|符箓|卷轴|墙上|门上|碑上|掌心|袖口|锦囊)[^，。；]{0,6}$`)
)

func dramaQuotePrefixClause(s string, quoteStart int) string {
	rp := []rune(s[:quoteStart])
	prefix := string(rp[max(0, len(rp)-16):])
	lastCut := 0
	for _, sep := range []string{"，", "。", "；", ",", ".", ";", "\n", "：", ":"} {
		if pos := strings.LastIndex(prefix, sep); pos >= 0 && pos+len(sep) > lastCut {
			lastCut = pos + len(sep)
		}
	}
	return strings.TrimSpace(prefix[lastCut:])
}

func dramaSpanIsSpeechPrefix(prefix string) bool {
	p := strings.TrimSpace(prefix)
	if p == "" {
		return false
	}
	// 也允许冒号前整段含画外/旁白/内心
	plain := strings.TrimRight(p, "：: ")
	if strings.HasSuffix(plain, "画外") || strings.HasSuffix(plain, "旁白") || strings.HasSuffix(plain, "画外音") || strings.HasSuffix(plain, "内心") {
		return true
	}
	return dramaSpeechPrefixTailRe.MatchString(p)
}

func dramaColonQuoteIsSpeech(full string) bool {
	s := strings.TrimSpace(full)
	idx := strings.Index(s, "：")
	if idx < 0 {
		idx = strings.IndexByte(s, ':')
	}
	if idx <= 0 {
		return false
	}
	head := strings.TrimSpace(s[:idx])
	return dramaSpanIsSpeechPrefix(head) || containsDramaAny(head, "旁白", "画外", "内心", "报幕", "齐声", "同声")
}

func trimUnbalancedDramaQuotes(s string) string {
	// 若小句内引号未成对，清掉残余孤立引号，绝不留半个引号污染提示词
	if strings.Count(s, "“") != strings.Count(s, "”") || strings.Count(s, "「") != strings.Count(s, "」") || strings.Count(s, "\"")%2 != 0 {
		s = strings.NewReplacer("“", "", "”", "", "「", "", "」", "", "\"", "").Replace(s)
	}
	return s
}

func stripDramaSpeechQuotes(text string) string {
	s := strings.TrimSpace(text)
	if s == "" {
		return s
	}
	// 1. 冒号引语仅当是「说话/旁白」语境才整段删；「石碑刻着：“剑心”」之类保留文字仅剥引号
	s = dramaColonQuotePattern.ReplaceAllStringFunc(s, func(full string) string {
		if dramaColonQuoteIsSpeech(full) {
			return ""
		}
		return strings.NewReplacer("“", "", "”", "", "「", "", "」", "", "\"", "").Replace(full)
	})
	// 2. 处理发声语境或明显夹带长台词的引号段，从右往左替换避免索引偏移
	matches := dramaAnyQuotePattern.FindAllStringIndex(s, -1)
	for i := len(matches) - 1; i >= 0; i-- {
		m := matches[i]
		prefix := dramaQuotePrefixClause(s, m[0])
		inner := strings.Trim(s[m[0]:m[1]], "“”「」\"")
		// 「他默念心法口诀“气沉丹田意守玄关”」「碑上刻着“剑心”」里的引号是默念内容或刻字而非开口台词：
		// 保留文字内容（默念/心法给动作微表情参考，刻字不带引号符号），绝不整段删空
		if dramaNonSpeechQuotePrefixRe.MatchString(prefix) {
			s = s[:m[0]] + inner + s[m[1]:]
			continue
		}
		if dramaSpanIsSpeechPrefix(prefix) || dramaHanOnlyCount(inner) >= 6 {
			s = s[:m[0]] + s[m[1]:]
		}
	}
	// 3. 清理切黑、切镜等剪辑指令与残留孤立引号，只保留连续动作描述
	s = dramaMoveCutBlack.ReplaceAllString(s, "动作定格在这一瞬")
	s = strings.NewReplacer("硬切黑", "", "切黑", "", "硬切", "").Replace(s)
	clauses := strings.FieldsFunc(s, func(r rune) bool { return r == '，' || r == ',' || r == '。' || r == '；' || r == ';' || r == '\n' })
	kept := []string{}
	for _, c := range clauses {
		c = strings.Trim(c, " ，,、。；;") // 不 Trim 引号，招式名成对引号完整保留
		c = trimUnbalancedDramaQuotes(c)
		c = strings.TrimSpace(c)
		if c == "" || c == "恢复高速动作" {
			continue
		}
		for _, prefix := range []string{"报幕结束后", "画外音结束后", "解说结束后"} {
			c = strings.TrimSpace(strings.TrimPrefix(c, prefix))
		}
		isEditorialCut := false
		for _, tok := range []string{"匹配切入", "画面切入", "镜头切入", "切回", "切至", "切到", "跳切", "转场", "分屏", "绝不提前展示", "不提前展示"} {
			if strings.Contains(c, tok) {
				isEditorialCut = true
				break
			}
		}
		if isEditorialCut || c == "" {
			continue
		}
		kept = append(kept, c)
	}
	out := strings.Join(kept, "，")
	if out == "" {
		return "人物保持原有站位自然延续当前动作。"
	}
	return trimUnbalancedDramaQuotes(out) + "。"
}

// dramaSpeechQuoteHanCount 统计文本中「发声语境」引号台词的汉字量（不含招式名引号），不受剪辑语清洗影响。
func dramaSpeechQuoteHanCount(raw string) int {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0
	}
	count := 0
	colonSpans := [][2]int{}
	for _, loc := range dramaColonQuotePattern.FindAllStringIndex(s, -1) {
		full := s[loc[0]:loc[1]]
		if !dramaColonQuoteIsSpeech(full) {
			continue
		}
		colonSpans = append(colonSpans, [2]int{loc[0], loc[1]})
		for _, q := range dramaAnyQuotePattern.FindAllString(full, -1) {
			q = strings.Trim(q, "“”「」\"")
			count += dramaHanOnlyCount(q)
		}
	}
	for _, m := range dramaAnyQuotePattern.FindAllStringIndex(s, -1) {
		inColon := false
		for _, cs := range colonSpans {
			if m[0] >= cs[0] && m[1] <= cs[1] {
				inColon = true
				break
			}
		}
		if inColon {
			continue
		}
		prefix := dramaQuotePrefixClause(s, m[0])
		if dramaSpanIsSpeechPrefix(prefix) {
			q := strings.Trim(s[m[0]:m[1]], "“”「」\"")
			count += dramaHanOnlyCount(q)
		}
	}
	return count
}

var (
	dramaBracketLinePattern = regexp.MustCompile(`^\s*\[([^\]\n]{1,24})\]\s*[：:]\s*(.*)$`)
	dramaStageParenPattern  = regexp.MustCompile(`（[^）]{0,20}）|\([^)]{0,20}\)`)
)

type dramaScriptLine struct {
	Speaker     string
	Text        string
	Scene       string
	IsVoiceover bool
}

func dramaScriptSpokenLines(script string) []dramaScriptLine {
	out := []dramaScriptLine{}
	curScene := ""
	for _, line := range strings.Split(script, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "【") {
			if m := dramaBracketScenePattern.FindStringSubmatch(line); m != nil {
				curScene = strings.TrimSpace(m[1])
			}
			continue
		}
		speaker, body := "", ""
		hasExplicitBracket := false
		if m := dramaBracketLinePattern.FindStringSubmatch(line); m != nil {
			speaker, body = strings.TrimSpace(m[1]), strings.TrimSpace(m[2])
			hasExplicitBracket = true
		} else if sepIdx := strings.IndexAny(line, "：:"); sepIdx > 0 {
			sepW := len("：")
			if line[sepIdx] == ':' {
				sepW = 1
			}
			if rc := len([]rune(line[:sepIdx])); rc >= 1 && rc <= 12 {
				speaker, body = strings.TrimSpace(line[:sepIdx]), strings.TrimSpace(line[sepIdx+sepW:])
			}
		}
		if body == "" {
			continue
		}
		rawSpeakerLabel := speaker
		if rawSpeakerLabel == "场景" {
			curScene = body
			continue
		}
		if dramaIsNonCharacterSpeakerLabel(rawSpeakerLabel) {
			continue
		}
		hadQuote := dramaScriptQuoteSegPattern.MatchString(body)
		isVO := dramaSpeakerVOPattern.MatchString(rawSpeakerLabel)
		speaker = strings.TrimSpace(dramaSpeakerSuffixCleanRegex.ReplaceAllString(speaker, ""))
		if speaker == "" || speaker == "画外音" || strings.Contains(speaker, "旁白") {
			speaker = "旁白"
		}
		body = dramaStageParenPattern.ReplaceAllString(body, " ")
		extracted := dramaExtractScriptQuoteSegments(body)
		body = strings.Join(strings.Fields(extracted), " ")
		hanCount := dramaHanOnlyCount(body)
		minHan := 4
		if hasExplicitBracket || (speaker != "旁白" && hadQuote && rawSpeakerLabel != "" && !dramaIsNonCharacterSpeakerLabel(rawSpeakerLabel)) {
			minHan = 1
		}
		if hanCount >= minHan {
			out = append(out, dramaScriptLine{Speaker: speaker, Text: body, Scene: curScene, IsVoiceover: isVO})
		}
	}
	return out
}

func dramaHanOnlyString(s string) string {
	var b strings.Builder
	for _, r := range s {
		if isHanRune(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func dramaBigramCoverage(target, corpus string) float64 {
	r := []rune(target)
	if len(r) == 0 {
		return 1
	}
	if len(r) < 5 {
		return 0
	}
	if strings.Contains(corpus, target) {
		return 1
	}
	total, hit := 0, 0
	for i := 0; i+2 <= len(r); i++ {
		bg := string(r[i : i+2])
		total++
		if strings.Contains(corpus, bg) {
			hit++
		}
	}
	if total == 0 {
		return 0
	}
	return float64(hit) / float64(total)
}

// dramaMissingScriptNotes 按「逐字原话出现在对应说话人镜头 + 重复台词实例不被合并抵消」口径找出缺失剧本原台词。
func dramaMissingScriptNotes(script string, p *dramaScriptPlan, maxNotes int) []string {
	if maxNotes <= 0 {
		maxNotes = 20
	}
	return computeDramaMissingScriptNotes(script, p, maxNotes)
}

func dramaStagingPair(s string) (left, right string) {
	// 提取形如「甲在左/甲位于左侧」与「乙在右/乙居右」的简单左右关系
	leftName, rightName := "", ""
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == '，' || r == '、' || r == ' ' })
	for _, p := range parts {
		for _, lkw := range []string{"位于画面左", "在画面左", "居画面左", "在左侧", "居左", "在左"} {
			if idx := strings.Index(p, lkw); idx > 0 {
				leftName = p[:idx]
				leftName = strings.Trim(leftName, "、，：: ")
			}
		}
		for _, rkw := range []string{"位于画面右", "在画面右", "居画面右", "在右侧", "居右", "在右"} {
			if idx := strings.Index(p, rkw); idx > 0 {
				rightName = p[:idx]
				rightName = strings.Trim(rightName, "、，：: ")
			}
		}
	}
	return leftName, rightName
}

// dramaPlanDirectorNotes 汇总确定性导演审查意见（不阻断流程，作为场记复核的修改依据）。
func dramaPlanDirectorNotes(p *dramaScriptPlan, script string, project model.DramaProject, maxNotes int) []string {
	spec := dramaPaceSpecFor(project.PaceStyle)
	notes := []string{}
	add := func(format string, args ...any) {
		if len(notes) < maxNotes {
			notes = append(notes, fmt.Sprintf(format, args...))
		}
	}
	// 1. 剧本原台词丢失/改写
	for _, m := range dramaMissingScriptNotes(script, p, 4) {
		add("%s", m)
	}
	// 2. 第 1 镜主角主体钩子
	if len(p.Shots) > 0 {
		counts := map[string]int{}
		for _, l := range dramaScriptSpokenLines(script) {
			if l.Speaker != "旁白" && l.Speaker != "" {
				counts[l.Speaker]++
			}
		}
		lead := ""
		best := 0
		for name, c := range counts {
			if c > best {
				best, lead = c, name
			}
		}
		if lead != "" {
			found := false
			for _, cn := range p.Shots[0].CharacterNames {
				if dramaCanonicalAssetMatch(cn, lead) {
					found = true
					break
				}
			}
			if !found {
				add("第 1 镜画面人物名单里没有主角「%s」，出现配角表演/空镜配主角旁白的假开场风险：请让主角在第 1 镜画面中直接承受冲突或出镜反应，前史融进台词", lead)
			}
		}
	}
	// 3. 单镜超载、切镜词、引号串声、连续同景别与跳切越轴
	for i, s := range p.Shots {
		chars := dramaHanOnlyCount(s.Dialogue)
		limit := spec.MaxOnscreenChars
		if strings.EqualFold(s.DialogueMode, "voiceover") {
			limit = spec.MaxVoiceoverChars
		}
		if chars > limit {
			add("第 %d 镜单镜台词 %d 字超出上限 %d 字，请按语气停顿拆成相邻两镜（一镜一位说话人一句短话）", i+1, chars, limit)
		}
		if s.DurationSec > spec.MaxShotSec {
			add("第 %d 镜规划时长 %d 秒超过单镜上限 %d 秒，请把多余动作/台词拆成独立短镜", i+1, s.DurationSec, spec.MaxShotSec)
		}
		vpRunes := []rune(stripDramaSpeechQuotes(s.VisualPrompt))
		if len(vpRunes) > 95 {
			add("第 %d 镜 visualPrompt 达 %d 字且动作分句过多（%s），单镜塞进了多个叙事节拍，请拆成「起势/碰撞/反应」2–4 秒短镜，每镜只演 1 个主动作", i+1, len(vpRunes), truncateAgentRunes(s.VisualPrompt, 32))
		}
		if dramaCameraMoveHasCut(s.CameraMove) {
			add("第 %d 镜 cameraMove「%s」夹带切镜指令（如急切特写），请删除切镜部分，单镜只保留一种连续运镜", i+1, s.CameraMove)
		}
		if strings.TrimSpace(stripDramaSpeechQuotes(s.VisualPrompt)) != strings.TrimRight(strings.TrimSpace(s.VisualPrompt), "。") && strings.Contains(s.VisualPrompt, "“") {
			add("第 %d 镜 visualPrompt 含引号台词（%s），会导致非 dialogue 说话人对口型串声，请从 visualPrompt 删掉引号对白只写动作", i+1, truncateAgentRunes(s.VisualPrompt, 40))
		}
		if i >= 2 {
			s0, s1, s2 := dramaNormalizeShotSize(p.Shots[i-2].ShotSize), dramaNormalizeShotSize(p.Shots[i-1].ShotSize), dramaNormalizeShotSize(s.ShotSize)
			if s0 != "" && s0 == s1 && s1 == s2 {
				add("第 %d–%d 镜连续三镜同为「%s」景别，画面平铺站桩，请将中间或末镜拉开一档（全景交代环境或近景/特写抓反应）", i-1, i+1, s2)
			}
		}
		if i >= 1 {
			prev := p.Shots[i-1]
			sameScene := prev.SceneName != "" && prev.SceneName == s.SceneName
			if !s.ContinueFromPrev && sameScene && dramaNormalizeShotSize(prev.ShotSize) != "" && dramaNormalizeShotSize(prev.ShotSize) == dramaNormalizeShotSize(s.ShotSize) {
				// 纯正反打换人说话中景对中景是允许的经典语法，仅当说话人相同且非对视切换时提示
				if prev.SpeakerName == "" || prev.SpeakerName == s.SpeakerName || prev.SceneName == "" {
					add("第 %d 与第 %d 镜同场景硬切但景别相同（%s），有跳切卡顿感，请错开一档景别或调整机位", i, i+1, dramaNormalizeShotSize(s.ShotSize))
				}
			}
			if sameScene && !s.ContinueFromPrev {
				l1, r1 := dramaStagingPair(prev.Staging)
				l2, r2 := dramaStagingPair(s.Staging)
				if l1 != "" && r2 != "" && l1 == r2 && r1 != "" && l2 == r1 {
					add("第 %d 与第 %d 镜人物左右站位发生对调（%s左%s右 → %s左%s右），疑似越轴，请保持同场屏幕方位一致", i, i+1, l1, r1, l2, r2)
				}
			}
		}
	}
	return notes
}

func dramaCanonicalAssetMatch(a, b string) bool {
	ca, cb := dramaAssetCanonicalName(a), dramaAssetCanonicalName(b)
	return ca != "" && ca == cb
}

// dramaDialogueClauseForShot 返回单镜可拆出的纯台词分句（不写半句破折号）。
func dramaDialogueClauseForShot(s dramaScriptShot) []string {
	return dramaSpokenClauses(s.Dialogue)
}

// dramaSpokenClauses 面向 TTS 台词断句：保留 ！？ 句调与 ，、 气口停顿（与剥标点的字幕切分 dramaDialogueLines 区分）。
func dramaSpokenClauses(raw string) []string {
	clean := cleanDramaDialogueText(raw)
	clean = strings.TrimSpace(clean)
	if clean == "" {
		return nil
	}
	cutByRunes := func(src string, delims string) []string {
		out := []string{}
		var cur []rune
		for _, r := range src {
			if r == '\n' || r == '\r' {
				r = '。'
			}
			cur = append(cur, r)
			if strings.ContainsRune(delims, r) {
				seg := strings.TrimSpace(string(cur))
				if seg != "" {
					out = append(out, seg)
				}
				cur = nil
			}
		}
		if strings.TrimSpace(string(cur)) != "" {
			out = append(out, strings.TrimSpace(string(cur)))
		}
		return out
	}
	sentences := cutByRunes(clean, "。！？!?；;")
	clauses := []string{}
	for _, sent := range sentences {
		if len([]rune(sent)) <= 24 {
			clauses = append(clauses, sent)
			continue
		}
		clauses = append(clauses, cutByRunes(sent, "，,、：:")...)
	}
	// 过短的语气尾巴并入前句，保留结尾情绪标点（避免把「哟，」丢掉或独立成碎片）
	merged := []string{}
	for _, c := range clauses {
		if dramaHanOnlyCount(c) < 3 && len(merged) > 0 {
			prev := strings.TrimSpace(merged[len(merged)-1])
			last, _ := utf8.DecodeLastRuneInString(prev)
			if strings.ContainsRune("。，,、：:；;", last) {
				prev = string(prev[:len(prev)-len(string(last))])
			}
			if prev != "" {
				prev += "，"
			}
			merged[len(merged)-1] = prev + strings.TrimLeft(c, "，,、 ")
			continue
		}
		merged = append(merged, c)
	}
	return merged
}

// autoRepairDramaPlan 用确定性规则就地修复明确硬伤：切镜运镜词、夹带引号串声、超长台词自动拆成相邻短镜，避免校验失败整集报废。
// nativeSpeakerProtectOpt=true 表示原生声线优先：不为了 L-cut 把出镜原生嗓切成 TTS 画外音换嗓子。
func autoRepairDramaPlan(p *dramaScriptPlan, paceStyle string, nativeSpeakerProtectOpt ...bool) {
	spec := dramaPaceSpecFor(paceStyle)
	nativeProtect := len(nativeSpeakerProtectOpt) > 0 && nativeSpeakerProtectOpt[0]
	out := make([]dramaScriptShot, 0, len(p.Shots)+4)
	for i := range p.Shots {
		s := p.Shots[i]
		if i > 0 && s.ContinueFromPrev {
			prevScene := p.Shots[i-1].SceneName
			if (strings.TrimSpace(prevScene) != "" || strings.TrimSpace(s.SceneName) != "") && !dramaSceneKeyCompatible(prevScene, s.SceneName) {
				s.ContinueFromPrev = false
			}
		}
		if strings.TrimSpace(s.CameraMove) != "" {
			s.CameraMove = cleanDramaCameraMoveText(s.CameraMove)
		}
		rawVP := strings.TrimSpace(s.VisualPrompt)
		s.VisualPrompt = stripDramaSpeechQuotes(s.VisualPrompt)
		// 只有确实从画面里剥掉了发声语境的引号台词才收回报幕预留；招式名引号与纯格式差异绝不触发清零
		removedQuotedSpeech := dramaSpeechQuoteHanCount(rawVP) >= 3
		if removedQuotedSpeech && s.DialogueStartSec > 1.0 {
			s.DialogueStartSec = 0.5
		}
		if s.Dialogue != "" && s.DialogueStartSec > 2.2 {
			// 只有画面在开口前没有实质动作铺垫（空等冷场）才把开口提前到 0.6s；
			// 若开口前画面有蹬地裂石/暴冲/兵器交锋等强动作链，惊呼/暴喝必须等动作铺垫到位（因果顺序）；
			// 若有明确情绪酝酿微动作（摩挲/攥紧/喉结/眼眶/深呼吸等）且说完仍留足余量，保留窄口径情绪留白。
			actionVerbs := []string{"蹬", "迸裂", "炸开", "暴冲", "冲上", "掀起", "撞", "刺", "劈", "斩", "砸", "碎", "腾", "扑", "挥剑", "拔剑"}
			hit := 0
			for _, v := range actionVerbs {
				if strings.Contains(s.VisualPrompt, v) {
					hit++
				}
			}
			speechSec := float64(dramaHanOnlyCount(s.Dialogue)) / 4.3
			emotionBeat := containsDramaAny(s.VisualPrompt, "摩挲", "攥紧", "叹息", "哽咽", "喉结", "眼眶", "深吸一口气", "嘴唇微颤", "迟疑") &&
				!strings.Contains(s.VisualPrompt, "静静站着") &&
				float64(s.DurationSec)-s.DialogueStartSec-speechSec >= 1.2
			idleStatic := containsDramaAny(s.VisualPrompt, "静静", "静立", "呆立", "一动不动", "云缓缓飘动") && !containsDramaAny(s.VisualPrompt, "蹬", "撞", "刺", "劈", "斩", "拔剑", "挥剑")
			hasPhysicalPrelude := !idleStatic && (hit >= 2 || (!strings.EqualFold(s.DialogueMode, "voiceover") && (hit >= 1 || dramaClauseHasVisibleAction(s.VisualPrompt))))
			if hasPhysicalPrelude {
				maxStart := math.Min(3.6, float64(max(spec.MaxShotSec, int(math.Ceil(s.DialogueStartSec+speechSec+0.5))))-speechSec-0.5)
				if maxStart < 0.5 {
					maxStart = 0.5
				}
				if s.DialogueStartSec > maxStart {
					s.DialogueStartSec = maxStart
				}
			} else if !emotionBeat {
				oldStart := s.DialogueStartSec
				s.DialogueStartSec = 0.6
				// 压掉空等时同步回收多出的干等秒数，避免后半段观众看好几秒空站
				shrink := int(math.Round((oldStart - 0.6) * 0.8))
				minDurFloor := int(math.Ceil(0.6 + speechSec + 0.5))
				if floor := max(2, minDurFloor); s.DurationSec-shrink >= floor {
					s.DurationSec -= shrink
				} else {
					s.DurationSec = floor
				}
			}
		}
		if strings.TrimSpace(s.EndState) == "" {
			s.EndState = "保持收势姿态，目光锁定对面"
		}
		if strings.TrimSpace(s.CameraAngle) == "" {
			s.CameraAngle = "平视"
		}
		if strings.TrimSpace(s.ShotSize) == "" {
			s.ShotSize = "中景"
		}
		if strings.TrimSpace(s.KeyframePrompt) == "" {
			s.KeyframePrompt = firstPricingNonEmpty(s.Staging, s.VisualPrompt)
		}
		limit := spec.MaxOnscreenChars
		if strings.EqualFold(s.DialogueMode, "voiceover") {
			limit = spec.MaxVoiceoverChars
		}
		needSplit := strings.TrimSpace(s.Dialogue) != "" && dramaHanOnlyCount(s.Dialogue) > limit
		if !needSplit {
			s.DurationSec = dramaPlannedShotDuration(s.DurationSec, s.Dialogue, s.DialogueStartSec, paceStyle)
			out = append(out, s)
			continue
		}
		chunks := dramaDialogueClauseForShot(s)
		if len(chunks) <= 1 {
			chunks = dramaChunkScriptDialogueVerbatim(strings.TrimSpace(s.Dialogue), limit)
		}
		// 把 chunks 贪心分组成每组汉字 <= limit 的若干镜头（每段汉字数严格不超 limit，拼接逐字守恒）
		groups := [][]string{}
		cur := []string{}
		curHan := 0
		for _, ch := range chunks {
			chHan := dramaHanOnlyCount(ch)
			if chHan > limit {
				pieces := dramaChunkScriptDialogueVerbatim(ch, limit)
				for pi, piece := range pieces {
					if len(cur) > 0 {
						groups = append(groups, cur)
						cur, curHan = nil, 0
					}
					groups = append(groups, []string{piece})
					_ = pi
				}
				continue
			}
			if curHan+chHan > limit && len(cur) > 0 {
				groups = append(groups, cur)
				cur, curHan = nil, 0
			}
			cur = append(cur, ch)
			curHan += chHan
		}
		if len(cur) > 0 {
			groups = append(groups, cur)
		}
		groupHan := make([]int, len(groups))
		for gi, g := range groups {
			groupHan[gi] = dramaHanOnlyCount(strings.Join(g, ""))
		}
		vpSlices := dramaSplitVisualClausesForGroups(s.VisualPrompt, groupHan)
		for gIdx, g := range groups {
			part := s
			part.Dialogue = dramaJoinDialogueChunks(g)
			sliceVP := dramaCleanSplitVisualSlice(strings.TrimSpace(vpSlices[gIdx]), s.SpeakerName, s.CharacterNames)
			if sliceVP == "" {
				sliceVP = dramaCleanSplitVisualSlice(s.VisualPrompt, s.SpeakerName, s.CharacterNames)
			}
			part.VisualPrompt = sliceVP
			if gIdx == 0 {
				if part.DialogueStartSec < 0.2 {
					part.DialogueStartSec = 0.3
				}
			} else {
				// 后半段独立机位（不走尾帧接力，避免中景尾帧首帧与近景提示词冲突）
				part.DialogueStartSec = 0.25
				part.ContinueFromPrev = false
				part.CameraMove = "缓推"
				// 三段及以上长台词的最后一段：非 native 保护时切「听者反应中近景 + 说话人画外音延续」（L-cut）；
				// native 原生嗓保护时保持同一说话人原声继续说完，避免换嗓子。
				listener := ""
				speakerNameClean := strings.TrimSpace(s.SpeakerName)
				if len(groups) >= 3 && gIdx == len(groups)-1 && speakerNameClean != "" && (!nativeProtect || s.DialogueMode != "onscreen") {
					for _, cn := range s.CharacterNames {
						cn = strings.TrimSpace(cn)
						if cn == "" || cn == "旁白" || dramaAssetCanonicalName(cn) == dramaAssetCanonicalName(speakerNameClean) {
							continue
						}
						listener = cn
						break
					}
				}
				if listener != "" {
					matched := make([]string, 0, 3)
					for _, cl := range strings.FieldsFunc(sliceVP, func(r rune) bool { return r == '，' || r == '。' || r == '；' || r == ',' }) {
						cl = strings.TrimSpace(cl)
						if cl != "" && strings.Contains(cl, listener) {
							matched = append(matched, cl)
						}
					}
					listenerAction := strings.Join(matched, "，")
					if listenerAction == "" {
						listenerAction = listener + "凝神倾听，眉眼细微牵动，呼吸轻缓"
					}
					part.DialogueMode = "voiceover"
					part.CharacterNames = []string{listener}
					part.ShotSize = "中近景"
					part.VisualPrompt = listenerAction + "，全程自然倾听，嘴唇闭合不说话"
					part.KeyframePrompt = listener + "专注倾听的神情，" + cleanDramaStaticStart(listenerAction)
					part.EndState = strings.TrimRight(listenerAction, "，,、。 ")
					if part.EndState == "" {
						part.EndState = listener + "保持倾听，目光凝住"
					}
				} else if nativeProtect && strings.EqualFold(s.DialogueMode, "onscreen") {
					// native 保护下同说话人继续原声说话（保留同角色出镜，不与上镜重景别由末尾 variety 统一调整）
					part.DialogueMode = "onscreen"
					part.SpeakerName = speakerNameClean
					part.CharacterNames = []string{speakerNameClean}
					part.ShotSize = "中近景"
					part.VisualPrompt = speakerNameClean + "继续把话说完，目光与下颌情绪递进，唇部开合自然贴合话语。"
					part.KeyframePrompt = speakerNameClean + "继续说话时的专注神情，眉眼随情绪变化，唇形自然"
					part.EndState = speakerNameClean + "说完本句后自然收势"
				} else {
					if dramaNormalizeShotSize(part.ShotSize) != "特写" && dramaNormalizeShotSize(part.ShotSize) != "大特写" {
						part.ShotSize = "近景"
					}
					speakerLabel := strings.TrimSpace(firstPricingNonEmpty(s.SpeakerName, "说话人"))
					actClause := dramaConcreteActionClause(sliceVP, speakerLabel)
					if actClause != "" {
						part.KeyframePrompt = speakerLabel + "正在说话的自然神情，" + cleanDramaStaticStart(actClause)
					} else {
						part.KeyframePrompt = speakerLabel + "正在说话的自然神情，眉眼专注，唇形随话语自然开合"
					}
				}
			}
			if gIdx < len(groups)-1 {
				part.EndState = strings.TrimRight(lastDramaClause(sliceVP), "，,、。 ")
			}
			if strings.EqualFold(strings.TrimSpace(part.DialogueMode), "voiceover") {
				part.VisualPrompt = dramaCleanVoiceoverVisualText(part.VisualPrompt)
				part.KeyframePrompt = dramaCleanVoiceoverVisualText(part.KeyframePrompt)
			}
			// 每段时长按本段自己的台词字数计算，不继承原超载长镜时长导致两段各拿 10 秒，也绝不压到台词读不完
			reqDur := int(math.Ceil(part.DialogueStartSec + float64(dramaHanOnlyCount(part.Dialogue))/4.3 + 0.5))
			dur := dramaPlannedShotDuration(reqDur, part.Dialogue, part.DialogueStartSec, paceStyle)
			part.DurationSec = max(2, dur)
			out = append(out, part)
		}
	}
	for i := range out {
		if strings.TrimSpace(out[i].Dialogue) == "" || strings.EqualFold(strings.TrimSpace(out[i].DialogueMode), "voiceover") {
			out[i].VisualPrompt = dramaCleanVoiceoverVisualText(out[i].VisualPrompt)
			out[i].KeyframePrompt = dramaCleanVoiceoverVisualText(out[i].KeyframePrompt)
			out[i].Performance = dramaCleanVoiceoverVisualText(out[i].Performance)
		}
	}
	p.Shots = out
	// 兜底：极端情况下若某镜时长仍容不下其台词，放宽时长优先保证台词完整读完
	for i := range p.Shots {
		s := &p.Shots[i]
		if s.Dialogue != "" {
			need := s.DialogueStartSec + float64(dramaHanOnlyCount(s.Dialogue))/4.5 + 0.15
			if float64(s.DurationSec) < need {
				s.DurationSec = int(math.Ceil(need))
			}
		}
	}
	enforceDramaShotSizeVariety(p)
}

var dramaLeadingSizeLabelPattern = regexp.MustCompile(`^(大特写|中近景|中全景|特写|近景|中景|全景|远景)(构图|镜头|画面|视角下|视角)?[，,、:： ]*`)
var dramaLeadingSizeWordPattern = regexp.MustCompile(`^(大特写|中近景|中全景|特写|近景|中景|全景|远景)`)
var dramaKFSizeClausePattern = regexp.MustCompile(`(大特写|中近景|中全景|特写|近景|中景|全景|远景)(构图)`)
var dramaKFRangeClausePattern = regexp.MustCompile(`(肩部以上至胸口清晰入画|腰部以上清晰入画|胸口以上清晰入画)[，,]?`)
var dramaKFFullBodyPhrasePattern = regexp.MustCompile(`((?:两人|二人|众人|人物)的?)?全身(清晰)?入画[，,、]?`)

func syncDramaKeyframeSizeText(kf, size string) string {
	kf = strings.TrimSpace(kf)
	if kf == "" || size == "" {
		return kf
	}
	kf = dramaKFSizeClausePattern.ReplaceAllString(kf, size+"${2}")
	// 「全景视角下…」「全景画面…」等开头景别前缀同步成目标景别，避免改了 ShotSize 首帧仍写「全景视角」
	kf = dramaLeadingSizeWordPattern.ReplaceAllString(kf, dramaNormalizeShotSize(size))
	norm := dramaNormalizeShotSize(size)
	switch norm {
	case "中近景":
		kf = strings.ReplaceAll(kf, "肩部以上至胸口清晰入画", "胸口以上清晰入画")
		kf = strings.ReplaceAll(kf, "肩部以上清晰入画", "胸口以上清晰入画")
		kf = dramaKFFullBodyPhrasePattern.ReplaceAllString(kf, "")
	case "中景":
		kf = strings.ReplaceAll(kf, "肩部以上至胸口清晰入画", "腰部以上清晰入画")
		kf = strings.ReplaceAll(kf, "胸口以上清晰入画", "腰部以上清晰入画")
		kf = dramaKFFullBodyPhrasePattern.ReplaceAllString(kf, "")
	default:
		if size != "中近景" && size != "中景" {
			kf = strings.TrimSpace(dramaKFRangeClausePattern.ReplaceAllString(kf, ""))
		}
		if norm == "特写" || norm == "大特写" || norm == "近景" {
			kf = dramaKFFullBodyPhrasePattern.ReplaceAllString(kf, "")
		}
	}
	kf = strings.TrimLeft(kf, " ，,、")
	for _, rep := range [][2]string{{"，，", "，"}, {"。。", "。"}, {"，。", "。"}, {"。，", "。"}} {
		kf = strings.ReplaceAll(kf, rep[0], rep[1])
	}
	return strings.TrimSpace(kf)
}

var dramaAbstractIntentCutPattern = regexp.MustCompile(`(讥讽|羞辱|嘲讽|奚落|嘲笑|挖苦|揶揄)(他|她|它|他们|对方|人)?.*$`)

func dramaClauseHasVisibleAction(s string) bool {
	return containsDramaAny(s,
		"敲", "抬", "握", "放", "收", "拔", "推", "拉", "扶", "按", "捏", "攥", "松", "迈", "踏", "退", "站", "立", "坐", "蹲", "俯", "仰", "侧", "转", "拧", "折", "点", "摇",
		"挑眉", "皱眉", "瞪", "眯", "闭", "睁", "咬紧", "咬牙", "抿", "勾唇", "冷笑", "微笑", "笑", "喘", "呼吸", "溅", "落", "飞", "散", "碎", "裂", "震", "颤", "晃", "掀", "卷",
		"飘", "垂", "绷紧", "僵", "后撤", "倒退", "冲", "撞", "挡", "架", "刺", "划", "砍", "挥", "舞", "扯", "披", "脱", "摘", "戴", "擦", "抹", "摸", "抚", "拍", "踢", "蹬", "跃", "跳",
		"腾", "趴", "跪", "倒", "卧", "躲", "闪", "避", "倾", "靠", "倚", "凑", "探", "缩", "伸", "屈", "弓", "挺", "绷")
}

// dramaCleanSplitVisualSlice 把拆镜切出的动作段过滤为「镜头真正能拍到的可见动作」：剥掉羞辱/唤回思绪等叙事潜台词，给缺主语的动补主语。
func dramaCleanSplitVisualSlice(vp, speaker string, chars []string) string {
	if strings.TrimSpace(vp) == "" {
		return ""
	}
	who := strings.TrimSpace(speaker)
	if who == "" || who == "旁白" {
		for _, c := range chars {
			if strings.TrimSpace(c) != "" {
				who = strings.TrimSpace(c)
				break
			}
		}
	}
	parts := strings.FieldsFunc(vp, func(r rune) bool { return r == '，' || r == ',' || r == '。' || r == '；' || r == ';' || r == '\n' })
	kept := []string{}
	for _, raw := range parts {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		if containsDramaAny(p, "唤回", "思绪", "羞辱", "潜台词", "意味着", "画外传来", "回忆涌") {
			continue
		}
		if dramaAbstractIntentCutPattern.MatchString(p) {
			p = strings.TrimSpace(dramaAbstractIntentCutPattern.ReplaceAllString(p, ""))
			switch p {
			case "挑眉":
				p = "眉梢向上挑起"
			case "皱眉":
				p = "眉头紧锁拧起"
			case "冷笑":
				p = "嘴角向一侧微扯"
			case "抿唇":
				p = "双唇紧紧抿起"
			case "眯眼":
				p = "双眼微微眯起"
			case "咬牙":
				p = "后槽牙咬紧腮帮微鼓"
			}
		}
		if utf8RuneLen(p) < 3 || !dramaClauseHasVisibleAction(p) {
			continue
		}
		hasSubj := false
		for _, nm := range append([]string{who}, chars...) {
			if nm != "" && nm != "旁白" && strings.Contains(p, nm) {
				hasSubj = true
				break
			}
		}
		if !hasSubj && who != "" {
			p = who + p
		}
		kept = append(kept, p)
	}
	if len(kept) == 0 {
		if who != "" {
			return who + "站在原处保持戒备，手指微微收紧，目光锁定对面"
		}
		return strings.TrimSpace(vp)
	}
	return strings.Join(kept, "，") + "。"
}

func dramaConcreteActionClause(vp, prefer string) string {
	for _, p := range strings.FieldsFunc(vp, func(r rune) bool { return r == '，' || r == '。' || r == ',' }) {
		p = strings.TrimSpace(p)
		if p == "" || !dramaClauseHasVisibleAction(p) || utf8RuneLen(p) < 3 {
			continue
		}
		// 优先选说话人本人的动作短句，避免首帧只有对手背影或纯环境
		if prefer != "" && strings.Contains(p, prefer) {
			return p
		}
	}
	for _, p := range strings.FieldsFunc(vp, func(r rune) bool { return r == '，' || r == '。' || r == ',' }) {
		p = strings.TrimSpace(p)
		if p != "" && dramaClauseHasVisibleAction(p) && utf8RuneLen(p) >= 3 {
			return p
		}
	}
	return ""
}

func stripDramaLeadingSizeLabel(text string) string {
	s := strings.TrimSpace(text)
	for i := 0; i < 3; i++ {
		s = strings.TrimLeft(s, " ，,、")
		s2 := dramaLeadingSizeLabelPattern.ReplaceAllString(s, "")
		s = strings.TrimSpace(s2)
		if !strings.HasPrefix(s, "视角下") && !strings.HasPrefix(s, "视角") {
			break
		}
		s = strings.TrimLeft(strings.TrimPrefix(strings.TrimPrefix(s, "视角下"), "视角"), " ，,、")
	}
	return s
}

// enforceDramaShotSizeVariety 消除「全集中景平铺」与弱景别直切：
// 保留模型明确给出的近景/特写/全景，仅对通用中景/中近景在相邻同景别或景别跨度过小时按画面内容选对比景别；
// 尾帧接力（ContinueFromPrev）镜头首帧来自前镜尾帧，景别必须与上一镜保持一致。
func dramaPlanSizeNorm(s string) string {
	if strings.Contains(s, "中全景") {
		return "中景"
	}
	return dramaNormalizeShotSize(s)
}

func enforceDramaShotSizeVariety(p *dramaScriptPlan) {
	if p == nil || len(p.Shots) == 0 {
		return
	}
	for i := range p.Shots {
		s := &p.Shots[i]
		crossScene := false
		if i > 0 && (strings.TrimSpace(p.Shots[i-1].SceneName) != "" || strings.TrimSpace(s.SceneName) != "") && !dramaSceneKeyCompatible(p.Shots[i-1].SceneName, s.SceneName) {
			crossScene = true
			if s.ContinueFromPrev {
				s.ContinueFromPrev = false
			}
		}
		if i > 0 && s.ContinueFromPrev {
			s.ShotSize = p.Shots[i-1].ShotSize
			s.KeyframePrompt = syncDramaKeyframeSizeText(s.KeyframePrompt, s.ShotSize)
			continue
		}
		cur := dramaPlanSizeNorm(s.ShotSize)
		if cur == "" {
			cur = dramaPlanSizeNorm(s.CameraMove + " " + s.KeyframePrompt)
		}
		if cur == "" {
			cur = "中景"
		}
		prevSize := ""
		if i > 0 && !crossScene {
			prevSize = p.Shots[i-1].ShotSize
		}
		text := s.Dialogue + " " + s.VisualPrompt + " " + s.KeyframePrompt + " " + s.Performance
		kf := strings.TrimSpace(s.KeyframePrompt)
		isOnscreenSpeech := strings.EqualFold(s.DialogueMode, "onscreen") && strings.TrimSpace(s.Dialogue) != ""
		fullBodyAction := containsDramaAny(text, "猛蹬", "直撞", "猛撞", "冲撞", "飞奔", "奔跑", "腾跃", "跃起", "暴冲", "挥剑", "斩落", "横扫", "纵身", "凌空", "腾空", "跨步", "疾步")
		singleFocusKF := strings.Contains(kf, "正在说话的自然神情") || strings.Contains(kf, "专注倾听") || strings.Contains(kf, "定场起幅") || strings.Contains(kf, "戒备对峙的起势姿态")
		nameHits := 0
		if !singleFocusKF {
			seenName := map[string]bool{}
			for _, cn := range s.CharacterNames {
				canon := strings.TrimSpace(dramaAssetCanonicalName(cn))
				if canon == "" || seenName[canon] {
					continue
				}
				if strings.Contains(kf, canon) || strings.Contains(kf, strings.TrimSpace(cn)) {
					seenName[canon] = true
					nameHits++
				}
			}
		}
		multiPersonKF := nameHits >= 2 || ((strings.Contains(kf, "两人") || strings.Contains(kf, "相距")) && !singleFocusKF)

		// 硬伤判定：即使 cur 不与 prevSize 同标签，也必须重选
		hardBad := false
		if cur == "" || (isOnscreenSpeech && (cur == "远景" || cur == "全景")) {
			hardBad = true
		}
		if !isOnscreenSpeech && fullBodyAction && (cur == "特写" || cur == "大特写") {
			hardBad = true
		}
		if multiPersonKF && (cur == "近景" || cur == "特写" || cur == "大特写") {
			hardBad = true
		}
		// 合规即保留（保证二次执行幂等，并尊重模型/导演原意与 L-cut 中近景设定）
		if !hardBad && cur != prevSize {
			s.ShotSize = cur
			s.KeyframePrompt = syncDramaKeyframeSizeText(s.KeyframePrompt, s.ShotSize)
			continue
		}

		shock := containsDramaAny(text, "你不要命", "惊恐", "瞳孔骤", "瞪大", "惊呼", "暴喝", "震怒", "不可置信")
		ladder := []string{"中近景", "近景", "中景"}
		switch {
		case multiPersonKF && isOnscreenSpeech:
			ladder = []string{"中近景", "中景"}
		case multiPersonKF:
			ladder = []string{"中近景", "中景"}
		case isOnscreenSpeech && shock:
			ladder = []string{"特写", "近景", "中近景", "中景"}
		case isOnscreenSpeech:
			ladder = []string{"近景", "中近景", "中景"}
		case fullBodyAction:
			ladder = []string{"中景", "全景", "中近景"}
		case len(s.CharacterNames) >= 3 || containsDramaAny(text, "观武席", "雪谷", "飞檐", "狼群", "战阵", "定场起幅", "定场展开"):
			ladder = []string{"全景", "中景", "中近景"}
		case s.DialogueMode == "voiceover" && len(s.CharacterNames) == 1 && containsDramaAny(text, "眼神", "目光", "凝视", "专注倾听", "神情", "心声", "沉默侧目"):
			ladder = []string{"近景", "中近景", "特写", "中景"}
		default:
			ladder = []string{"中近景", "近景", "中景"}
		}
		candOK := func(c string, strictHalf bool) bool {
			if c == "" || c == prevSize {
				return false
			}
			if isOnscreenSpeech && (c == "远景" || c == "全景") {
				return false
			}
			if multiPersonKF && (c == "近景" || c == "特写" || c == "大特写") {
				return false
			}
			if isOnscreenSpeech && (c == "特写" || c == "大特写") && !shock {
				return false
			}
			if !isOnscreenSpeech && fullBodyAction && (c == "特写" || c == "大特写") {
				return false
			}
			if strictHalf && ((c == "中近景" && prevSize == "中景") || (c == "中景" && prevSize == "中近景")) {
				return false
			}
			return true
		}
		ordered := append(append([]string{}, ladder...), cur)
		chosen := ""
		for _, strictHalf := range []bool{true, false} {
			seenC := map[string]bool{}
			for _, c := range ordered {
				if seenC[c] {
					continue
				}
				seenC[c] = true
				if candOK(c, strictHalf) {
					chosen = c
					break
				}
			}
			if chosen != "" {
				break
			}
		}
		if chosen == "" {
			chosen = "中景"
			if prevSize == "中景" {
				chosen = "近景"
			}
		}
		if chosen != cur {
			s.KeyframePrompt = stripDramaLeadingSizeLabel(s.KeyframePrompt)
			s.VisualPrompt = stripDramaLeadingSizeLabel(s.VisualPrompt)
		}
		s.ShotSize = chosen
		s.KeyframePrompt = syncDramaKeyframeSizeText(s.KeyframePrompt, s.ShotSize)
	}
}

func dramaJoinDialogueChunks(g []string) string {
	var b strings.Builder
	for _, p := range g {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if b.Len() > 0 {
			last, _ := utf8.DecodeLastRuneInString(b.String())
			if !strings.ContainsRune("。！？!?；;，,、…", last) {
				b.WriteString("，")
			}
		}
		b.WriteString(strings.TrimLeft(p, "，,、 "))
	}
	return strings.TrimSpace(b.String())
}

func firstDramaClause(vp string) string {
	for _, part := range strings.FieldsFunc(vp, func(r rune) bool { return r == '，' || r == ',' || r == '。' || r == '；' || r == ';' }) {
		p := strings.TrimSpace(part)
		if p != "" {
			return p
		}
	}
	return strings.TrimSpace(vp)
}

func lastDramaClause(vp string) string {
	parts := strings.FieldsFunc(vp, func(r rune) bool { return r == '，' || r == ',' || r == '。' || r == '；' || r == ';' })
	for i := len(parts) - 1; i >= 0; i-- {
		if p := strings.TrimSpace(parts[i]); p != "" {
			return p
		}
	}
	return ""
}

// dramaSplitVisualClausesForGroups 按各段台词汉字占比把原画面描述切成互不重叠的动作分句区间，防止拆镜后每段都把全段动作从头重演。
func dramaSplitVisualClausesForGroups(vp string, groupHan []int) []string {
	out := make([]string, len(groupHan))
	clauses := []string{}
	for _, c := range strings.FieldsFunc(vp, func(r rune) bool { return r == '。' || r == '；' || r == ';' || r == '\n' }) {
		c = strings.TrimSpace(c)
		if c != "" {
			clauses = append(clauses, c)
		}
	}
	// 保留逗号级动作顺序：若句号大段太少再细切到逗号分句
	if len(clauses) < len(groupHan) || len(clauses) < 4 {
		clauses = nil
		for _, c := range strings.FieldsFunc(vp, func(r rune) bool { return r == '，' || r == ',' || r == '。' || r == '；' || r == ';' || r == '\n' }) {
			if p := strings.TrimSpace(c); p != "" {
				clauses = append(clauses, p)
			}
		}
	}
	if len(clauses) == 0 {
		return out
	}
	used := 0
	for gi, h := range groupHan {
		remC := len(clauses) - used
		if remC <= 0 {
			break
		}
		remW := 0
		for k := gi; k < len(groupHan); k++ {
			remW += groupHan[k]
		}
		if remW <= 0 {
			remW = len(groupHan) - gi
			h = 1
		}
		want := int(math.Round(float64(remC) * float64(max(0, h)) / float64(max(1, remW))))
		remG := len(groupHan) - gi
		if remC >= remG {
			minTake, maxTake := 1, remC-(remG-1)
			if want < minTake {
				want = minTake
			}
			if want > maxTake {
				want = maxTake
			}
		} else {
			if want < 0 {
				want = 0
			}
			if want > remC {
				want = remC
			}
			// 分句少于组数时优先保证当前组有内容（最后组若空则由调用方回退干净描述，绝不重复粘贴前段分句）
			if remC == remG-1 && want == 0 && gi == len(groupHan)-2 {
				want = 0
			}
		}
		if used+want > len(clauses) {
			want = len(clauses) - used
		}
		if want > 0 {
			out[gi] = strings.Join(clauses[used:used+want], "，") + "。"
			used += want
		}
	}
	return out
}

func dramaAssetAvoidsOnscreenText(lock, desc string) bool {
	return containsDramaAny(lock+" "+desc, "无需正面出镜", "无需出镜", "本集无需", "不出镜", "不露面", "不露脸", "仅画外音", "只画外音", "只闻其声", "只出声不出镜", "本集仅出声", "本集只出声", "仅出声不出镜", "本集仅出画外音", "仅闻其声", "本集不登场", "本集不出场", "全程画外", "始终在场外")
}

func fillMissingDramaScriptLines(p *dramaScriptPlan, script string, isKnownChar func(string) bool, paceStyle string, allowOnscreen ...func(string) bool) {
	alignDramaVerbatimScriptLines(p, script, isKnownChar, paceStyle, allowOnscreen...)
}
