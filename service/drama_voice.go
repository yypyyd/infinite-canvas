package service

import (
	"fmt"
	"hash/fnv"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/yypyyd/infinite-canvas/model"
	"github.com/yypyyd/infinite-canvas/repository"
)

// 声线选角池：VoiceID 统一存 OpenAI 兼容 ID，上游为硅基流动时由 openAIToSiliconFlowVoice 映射到 8 个 CosyVoice 预置声线。
// 映射关系：
//
//	alloy/cedar→alex(清朗男)  echo/verse→charles(磁性男)  fable→david(醇厚男)  onyx/ash→benjamin(低沉男)
//	nova→anna(知性女声)        shimmer/marin→diana(温柔女声) coral→bella(甜美少女)  sage/ballad→claire(清冷女声)
var (
	dramaMaleVoicePool   = []string{"alloy", "echo", "onyx", "fable"}
	dramaFemaleVoicePool = []string{"nova", "coral", "sage", "shimmer"}
)

var dramaLiteraryLabels = []string{
	"身份与定位", "身份定位", "角色定位", "人物定位", "定位", "身份",
	"性格反差与核心作用", "性格反差", "性格特点", "性格特征", "性格", "核心作用", "剧情作用",
	"人物弧光", "角色弧光", "成长弧光", "弧光", "人物小传",
}

var dramaVisualCueTokens = []string{
	"少年", "青年", "中年", "老年", "老叟", "老翁", "少女", "幼童", "孩童", "鬓", "须发", "白发", "银发", "黑发", "乌发", "青丝",
	"脸型", "面庞", "面容", "脸颊", "颧骨", "下颌", "额头", "眉", "眼尾", "眼角", "瞳孔", "瞳色", "眼睛", "鼻梁", "高鼻", "鼻峰", "薄唇", "厚唇", "嘴角", "唇色", "虎牙", "獠牙", "犬齿", "尖牙", "牙齿", "耳廓",
	"长脸", "窄脸", "圆脸", "方脸", "瘦脸", "宽脸", "尖脸", "国字脸", "鹅蛋脸", "瓜子脸", "滚边", "银灰", "炭灰", "青灰",
	"发型", "长发", "短发", "高髻", "发髻", "马尾", "刘海", "束发", "披发", "散着长发", "麻花辫", "辫子", "发冠", "发簪",
	"疤", "痣", "胎记", "刺青", "皱纹", "肤", "肤色", "冷白", "苍白", "古铜", "黝黑", "小麦色", "红润",
	"岁的", "岁男", "岁女", "二十岁", "三十岁", "四十岁", "五十岁", "六十岁", "七十岁", "十八岁", "二十余岁",
	"下巴", "眼窝", "眼袋", "络腮胡", "短须", "胡须", "八字胡", "唇上", "蒜头鼻", "鼻头", "鼻翼", "圆阔", "阔脸",
	"灰须", "白须", "长须", "黑须", "山羊胡", "胡茬", "髯", "小眼", "细眼", "凤眼", "丹凤眼", "桃花眼", "杏眼", "圆眼",
	"浓眉", "淡眉", "长眉", "卧蚕", "护肩", "绑腿", "眼罩", "肩背", "躯干", "长吻", "体格", "残缺", "短耳", "尖耳", "耳廓", "四肢", "蹄",
	"高大", "矮小", "瘦削", "瘦弱", "精瘦", "微胖", "肥胖", "肥硕", "精壮", "消瘦", "敦实", "佝偻", "魁梧", "健壮", "结实", "娇小", "纤细", "修长身形", "修长", "身形", "身材", "体型", "体长", "身高",
	"长衫", "长袍", "短袍", "劲装", "剑袍", "外袍", "披风", "斗篷", "长衫", "内衬", "里衣", "中衣", "单衣", "短打", "衣袍", "衣衫", "衣裳", "衣裙", "长裙", "襦裙", "裙摆", "裙裾", "衣袖", "袖口", "宽袖", "窄袖", "交领", "立领", "圆领", "衣领", "衣襟",
	"铠甲", "皮甲", "铁甲", "软甲", "战甲", "护甲", "肩甲", "护腕", "护膝", "护心镜",
	"腰带", "束腰", "腰封", "腰悬", "腰间", "荷包", "锦囊", "玉佩", "香囊",
	"长靴", "皮靴", "短靴", "布鞋", "云履", "靴子", "鞋面",
	"头冠", "玉冠", "金冠", "银冠", "发带", "抹额", "头巾", "布巾", "幞头", "斗笠", "帷帽", "毡帽", "面具", "面纱", "耳坠", "耳饰", "项链", "项圈", "手镯", "玉镯", "指环", "戒指", "扳指", "吊坠", "剑穗", "刀穗", "红穗",
	"佩剑", "长剑", "短剑", "长刀", "短刀", "匕首", "短矛", "长矛", "铁矛", "矛杆", "矛尖", "矛头", "剑格", "剑刃", "剑柄", "剑鞘", "弧纹", "纹理", "枪杆", "枪头", "红缨枪", "长枪", "棍棒", "铁棍", "禅杖", "法杖", "木杖", "拐杖", "手杖", "折扇", "羽扇", "团扇", "长鞭", "软鞭", "铁锤", "巨锤", "双锤", "大斧", "战斧", "弓弩", "长弓", "箭囊", "盾牌", "葫芦", "书卷", "竹简", "灯笼",
	"绸", "缎", "麻布", "麻绳", "粗布", "棉布", "纱布", "轻纱", "皮革", "兽皮", "真丝", "丝绸", "绒毛", "羽毛", "绒羽", "羽毛", "铁质", "青铜", "黄铜", "纯银", "黄金", "白玉", "青玉", "墨玉", "玉石", "翡翠", "木料", "硬木", "檀木", "竹制", "石砌", "青石", "灰石", "汉白玉", "砖石", "石栏", "石柱", "石阶", "石墙", "飞檐", "斗拱", "朱漆", "木门", "木柱", "窗棂", "匾额", "灯笼",
	"青色", "蓝色", "红色", "紫色", "绿色", "黄色", "白色", "黑色", "灰色", "金色", "银色", "褐色", "棕色", "玄色", "墨色", "赭色", "靛青", "靛蓝", "藏青", "月白", "米白", "乳白", "深灰", "浅灰", "暗红", "朱红", "绯红", "深褐", "浅褐", "土黄", "橙黄", "碧绿", "墨绿", "青绿",
	"黑衣", "白衣", "青衣", "红衣", "紫衣", "灰衣", "蓝衣", "青衫", "白衫", "黑衫", "青袍", "白袍", "黑袍", "红袍", "灰袍", "蓝袍", "青裙", "白裙", "红裙",
	"锈迹", "锈斑", "磨损", "磨旧", "卷刃", "缺口", "裂纹", "划痕", "斑驳", "锤痕", "血迹", "泥渍", "覆霜", "薄霜", "霜叶", "霜花",
	"未开刃", "开刃", "钝头", "圆厚", "锋利", "狭长", "尖锥", "圆锥", "方正", "圆形", "方形", "三角形", "弧形", "月牙形",
	"毛色", "鬃毛", "鬃", "獠", "尖耳", "立耳", "垂耳", "长耳", "圆耳", "鳞片", "鳞甲", "甲壳", "硬壳", "羽翼", "翅膀", "尾羽", "长尾", "短尾", "尾巴", "尾尖", "利爪", "爪垫", "蹄子", "鹿角", "犄角", "犀角", "弯角", "双角", "独角", "喙", "羽毛", "绒毛", "厚毛", "短毛", "长毛",
	"米许", "丈许", "尺长", "米长", "厘米", "全长", "体长约", "肩高", "比人", "齐腰", "及胸", "及膝",
}

var dramaNonVisualStems = []string{
	"内心", "性格", "弧光", "使命", "宿命", "执念", "信念", "价值观", "精神内核", "成长线",
	"音色", "嗓音", "声线", "声音", "语调", "语气", "口音", "对白", "台词", "声优", "配音",
	"最终", "一路", "撞穿", "破尽", "赢下", "输掉", "觉醒", "复仇", "宿命", "跌宕",
	"本集无需", "无需正面", "无需出镜", "戏份", "定位：", "作用：", "从想利用", "从只为", "异类", "护道人", "道心", "灵草", "灵石",
}

var dramaSplitClausePattern = regexp.MustCompile(`[。；;！？\n]+`)

func stripDramaLeadingLabel(clause string) string {
	s := strings.TrimSpace(clause)
	for _, label := range dramaLiteraryLabels {
		if strings.HasPrefix(s, label+"：") || strings.HasPrefix(s, label+":") {
			rest := strings.TrimSpace(strings.TrimPrefix(s, label))
			rest = strings.TrimSpace(strings.TrimLeft(rest, "：:"))
			return rest
		}
	}
	return s
}

var dramaAgeCuePattern = regexp.MustCompile(`(?:[一二三四五六七八九十]{2,3}|[0-9]{1,2})岁`)

var dramaAgeNumberPattern = regexp.MustCompile(`([0-9]{1,3}|[一二三四五六七八九十两]{1,3})\s*岁`)

var dramaSceneVisualTokens = []string{
	"院墙", "围墙", "土墙", "砖墙", "石墙", "墙面", "墙根", "墙面", "地面", "泥地", "土地", "青石板", "石板", "石砖", "方砖", "青砖", "青瓦", "瓦片", "覆瓦",
	"飞檐", "屋檐", "房檐", "屋脊", "屋顶", "茅草", "木梁", "横梁", "梁柱", "柱子", "木柱", "石柱", "朱漆", "雕纹", "雕花", "门窗", "木门", "院门", "门框", "门槛", "门板", "朱门",
	"窗棂", "窗户", "槛窗", "台阶", "石阶", "阶梯", "楼梯", "九级", "栏杆", "扶手", "围栏", "篱笆", "木栏", "石栏", "白石栏", "楼阁", "亭台", "凉亭", "水榭", "廊桥", "石桥", "木桥", "拱桥",
	"大殿", "厅堂", "大厅", "正房", "厢房", "偏房", "土坯房", "瓦房", "茅屋", "木屋", "草屋", "杂役房", "房屋", "瓦房", "宅院", "院落", "院子", "庭院", "广场", "擂台", "青石台", "石台", "高台", "法坛", "祭坛", "石台",
	"石碑", "雕塑", "神像", "香炉", "铜鼎", "铁鼎", "水井", "井口", "水缸", "木桶", "水桶", "木盆", "方桌", "粗木桌", "长案", "桌案", "木椅", "长凳", "土炕", "木床", "木柜", "兵器架", "木架", "屏风", "帐幕", "帷幕", "布帘", "珠帘",
	"烛台", "火把", "灯笼", "宫灯", "火盆", "劈柴", "柴堆", "草垛", "草堆", "黑松", "老松", "青松", "松树", "松林", "树林", "老槐", "槐树", "树干", "树根", "虬根", "树根", "树枝", "枝干", "枝叶", "树冠", "树皮", "落叶",
	"竹林", "翠竹", "竹竿", "竹叶", "灌木", "草丛", "杂草", "野草", "青苔", "苔藓", "藤蔓", "古藤", "藤条", "花瓣", "桃花", "梅花", "荷花", "莲叶", "枫叶", "银杏", "垂柳", "柳树", "枯树", "老树", "枯枝",
	"岩壁", "峭壁", "绝壁", "悬崖", "山壁", "山体", "山峰", "山顶", "山腰", "山脚", "山谷", "峡谷", "山沟", "沟壑", "土沟", "泥沟", "狭沟", "土坡", "山坡", "坡壁", "土丘", "丘陵", "泥坑", "水坑", "坑洞", "凹坑", "脚坑", "深坑",
	"裂缝", "裂隙", "沟缝", "皲裂", "裂痕", "缝隙", "孔洞", "洞穴", "山洞", "石窟", "窟窿", "碎石", "石块", "石子", "沙砾", "沙土", "细沙", "冻土", "泥土", "黄土", "黑土", "泥沼", "沼泽", "泥水", "积水", "水洼", "水池", "池塘", "湖面", "水面", "湖水", "河水", "溪流", "溪水", "泉水", "瀑布", "深潭", "潭水", "海浪", "海水", "潮水",
	"积雪", "冰霜", "覆雪", "落雪", "风雪", "霜雪", "晨雾", "雾气", "薄雾", "云雾", "浓烟", "烟雾", "炊烟", "轻烟", "火星", "火光", "灰烬", "炭火", "烛火", "光线", "天光", "月光", "日光", "阳光", "冷光", "暖光", "光影", "倒影", "阴影", "云层", "乌云", "霞光", "云霞", "星空", "夜空", "苍穹", "天幕",
	"幽深", "狭窄", "狭长", "开阔", "宽敞", "高耸", "陡峭", "嶙峋", "崎岖", "平坦", "宽阔", "幽深", "古朴", "破败", "荒凉", "荒芜", "阴森", "潮湿", "干燥", "昏暗", "明亮", "巍峨", "宏伟", "富丽", "简陋", "逼仄", "层叠", "错落", "环绕", "林立", "密布", "排列", "散落", "堆放", "横贯", "交错", "裸露",
}

func dramaSceneClauseIsVisual(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	for _, bad := range []string{"身份与定位", "性格", "人物弧光", "弧光", "使命", "宿命", "台词", "音色", "嗓音", "配音", "声线", "剧情", "修为", "境界", "功法"} {
		if strings.Contains(s, bad) {
			return false
		}
	}
	for _, verb := range []string{"撞碎", "击杀", "杀死", "击败", "羞辱", "冷笑", "讥讽", "喊", "说", "骂", "哭", "怒吼", "对白"} {
		if strings.Contains(s, verb) {
			return false
		}
	}
	for _, tok := range dramaSceneVisualTokens {
		if strings.Contains(s, tok) {
			return true
		}
	}
	return dramaClauseIsVisual(s)
}

func dramaClauseIsVisualForKind(clause string, kind model.DramaAssetKind) bool {
	if kind == model.DramaAssetKindScene {
		return dramaSceneClauseIsVisual(clause)
	}
	return dramaClauseIsVisual(clause)
}

func dramaClauseIsVisual(clause string) bool {
	s := strings.TrimSpace(clause)
	if s == "" {
		return false
	}
	// 「原本极度自负、讲究衣袂飘飘的优雅剑客」「凭一招野猪突刺破尽万法」这类带行为/评价的句子不作为外观锚点
	for _, stem := range dramaNonVisualStems {
		if strings.Contains(s, stem) {
			return false
		}
	}
	for _, verb := range []string{"撞碎", "打碎", "斩断", "击杀", "杀死", "击败", "受伤", "倒下", "变成", "沦为", "学会", "练成", "悟出", "获得"} {
		if strings.Contains(s, verb) {
			return false
		}
	}
	for _, token := range dramaVisualCueTokens {
		if strings.Contains(s, token) {
			return true
		}
	}
	return dramaAgeCuePattern.MatchString(s)
}

// dramaHasVisualDetails 判断锁词是否含有可支撑绘图的真实外观细节，而非纯人设/性格摘要。
func dramaHasVisualDetails(lock string) bool {
	if strings.Contains(lock, "身份与定位") && !strings.Contains(lock, "锁词") {
		// 典型未提炼的人设段：必须先清洗且清洗后仍有实质外观内容
		cleaned := dramaCleanVisualLock(lock, "", "")
		return dramaRichVisualClauses(cleaned) >= 2 && len([]rune(cleaned)) >= 24
	}
	return dramaRichVisualClauses(dramaCleanVisualLock(lock, "", "")) >= 2 || (dramaRichVisualClauses(dramaCleanVisualLock(lock, "", "")) == 1 && len([]rune(strings.TrimSpace(lock))) >= 20)
}

func dramaRichVisualClauses(clean string) int {
	n := 0
	for _, c := range dramaSplitClausePattern.Split(clean, -1) {
		if dramaClauseIsVisual(strings.TrimSpace(c)) {
			n++
		}
	}
	return n
}

func utf8RuneLen(s string) int { return len([]rune(s)) }

// dramaCleanVisualLock 剥掉「身份与定位/性格反差/人物弧光」等文学段落与非视觉分句，保留完整纯视觉短句。
// 绝不把整段人设文案原样当成绘图外貌锁词返回；若无可提取视觉片段则返回空字符串交由上层处理。
func dramaCleanVisualLock(lock string, kind model.DramaAssetKind, description string) string {
	seen := map[string]bool{}
	clauses := []string{}
	shortNounFallback := []string{}
	collect := func(src string, allowLabelStrippedOnly bool) {
		if strings.TrimSpace(src) == "" {
			return
		}
		// 先按句号/分号/换行切成大段，大段内部若含冒号标签且冒号后部分有视觉词再提取
		for _, seg := range dramaSplitClausePattern.Split(src, -1) {
			seg = strings.TrimSpace(seg)
			if seg == "" {
				continue
			}
			// 段内若包含「性格反差：...；手持钝铁短矛」这类分号已由上面切好；若仍有「标签：A、B」结构，处理冒号后内容
			sepIdx, sepW := strings.Index(seg, "："), len("：")
			if sepIdx < 0 {
				sepIdx, sepW = strings.IndexByte(seg, ':'), 1
			}
			rest := seg
			subSources := []string{rest}
			if sepIdx >= 0 {
				headFull := seg[:sepIdx]
				isLabel := false
				for _, l := range dramaLiteraryLabels {
					if strings.Contains(headFull, l) {
						isLabel = true
						break
					}
				}
				if isLabel {
					// 仅剥掉紧邻冒号的标签头；若冒号前逗号分隔的更早已有外观短句（如「青白道袍，身份与定位：…」），保留它们
					headParts := strings.FieldsFunc(headFull, func(r rune) bool { return r == '，' || r == ',' })
					labelOnlyIsLabel := false
					if len(headParts) > 0 {
						lastH := strings.TrimSpace(headParts[len(headParts)-1])
						for _, l := range dramaLiteraryLabels {
							if strings.Contains(lastH, l) {
								labelOnlyIsLabel = true
								break
							}
						}
					}
					if labelOnlyIsLabel {
						keep := []string{}
						for _, hp := range headParts[:len(headParts)-1] {
							if strings.TrimSpace(hp) != "" {
								keep = append(keep, strings.TrimSpace(hp))
							}
						}
						subSources = append(keep, strings.TrimSpace(seg[sepIdx+sepW:]))
					} else {
						subSources = []string{strings.TrimSpace(seg[sepIdx+sepW:])}
					}
				}
			}
			for _, oneSrc := range subSources {
				for _, sub := range strings.FieldsFunc(oneSrc, func(r rune) bool { return r == '，' || r == ',' || r == '、' }) {
					sub = strings.TrimSpace(sub)
					sub = strings.Trim(sub, "。，、；：: \t")
					if sub == "" || len([]rune(sub)) < 2 {
						continue
					}
					sub = stripDramaLeadingLabel(sub)
					sub = stripDramaParentheticalNotes(sub)
					if !dramaClauseIsVisualForKind(sub, kind) {
						if allowLabelStrippedOnly {
							continue
						}
						forbiddenGram := []string{"的", "/", "｜", "|", "·", "被", "把", "将", "让", "是", "有", "在", "从", "为", "和", "与", "或", "及", "靠", "凭", "用", "吃", "啃", "撞", "打", "碎", "赢", "输", "救", "修", "练", "破", "道心", "灵草", "灵石", "剑阁", "异类", "护道", "突刺", "招式", "宿主", "天骄", "天才", "搭档", "后裔", "战宠", "坐骑", "身份", "定位", "性格", "弧光"}
						badGram := false
						for _, fg := range forbiddenGram {
							if strings.Contains(sub, fg) {
								badGram = true
								break
							}
						}
						if utf8RuneLen(sub) <= 8 && len([]rune(sub)) >= 2 && !badGram && !containsDramaAny(sub, dramaNonVisualStems...) &&
							containsDramaAny(sub, "柄", "刃", "鞘", "剑", "刀", "枪", "矛", "棍", "镜", "灯", "印", "牌", "环", "坠", "囊", "匣", "瓶", "鼎", "炉", "铃", "簪", "冠", "镯", "扣", "甲", "袍", "衫", "裙", "靴", "帽", "巾", "绳", "鞭", "弓", "盾", "斧", "锤", "杖", "扇", "珠", "佩", "绦", "穗") {
							shortNounFallback = append(shortNounFallback, sub)
						}
						continue
					}
					key := sub
					if !seen[key] {
						seen[key] = true
						clauses = append(clauses, sub)
					}
				}
			}
			_ = allowLabelStrippedOnly
		}
	}
	collect(lock, false)
	// 如果主锁词几乎没有视觉内容，再从 description 提取视觉片段
	totalLen := 0
	for _, c := range clauses {
		totalLen += len([]rune(c))
	}
	if totalLen < 18 {
		collect(description, true)
	}
	if len(clauses) == 0 {
		if len(shortNounFallback) > 0 {
			return strings.Join(shortNounFallback, "，") + "。"
		}
		return ""
	}
	return strings.Join(clauses, "，") + "。"
}

func stripDramaParentheticalNotes(s string) string {
	for {
		start := strings.IndexAny(s, "（(")
		if start < 0 {
			break
		}
		rest := s[start:]
		closeSep := "）"
		openW := len("（")
		if strings.HasPrefix(rest, "(") {
			closeSep = ")"
			openW = 1
		}
		end := strings.Index(rest, closeSep)
		if end < openW {
			break
		}
		inside := rest[openW:end]
		// 备注型括号（本集无需… / 可不出镜 / 仅台词）删掉，外观型括号（如发色说明）保留
		if strings.Contains(inside, "无需") || strings.Contains(inside, "出镜") || strings.Contains(inside, "戏份") || strings.Contains(inside, "仅") {
			s = strings.TrimSpace(s[:start] + "，" + rest[end+len(closeSep):])
			continue
		}
		break
	}
	return strings.Trim(s, "，,、 ")
}

// dramaAssetVisualAnchor 返回用于图片/视频提示词的纯视觉外观锚点：按完整短句拼入，不超预算半句截断。
func dramaAssetVisualAnchor(a model.DramaAsset, maxRunes int) string {
	raw := dramaCleanVisualLock(a.LockPrompt, a.Kind, a.Description)
	if raw == "" {
		raw = dramaCleanVisualLock(a.Description, a.Kind, "")
	}
	clauses := strings.FieldsFunc(raw, func(r rune) bool { return strings.ContainsRune("，,。；;！？!?\n", r) })
	picked := []string{}
	used := 0
	for _, c := range clauses {
		c = strings.TrimSpace(strings.Trim(c, "，,、。"))
		if c == "" {
			continue
		}
		// 角色定妆锁词剔除瞬时持物动作句（如「手持连刃都没开的钝铁短矛」）：兵器外观交给道具资产，不污染人物自身造型锁
		if a.Kind == model.DramaAssetKindCharacter {
			trimLeft := strings.TrimLeft(c, " \t")
			isHandheld := false
			for _, p := range []string{"手持", "握着", "提着", "扛着", "肩扛", "背着", "双手持", "手举", "高举"} {
				if strings.HasPrefix(trimLeft, p) {
					isHandheld = true
					break
				}
			}
			if isHandheld && !containsDramaAny(c, "袍", "衫", "衣", "甲", "发", "眉", "眼", "脸", "须", "肩", "腰", "裙", "靴", "带", "肤", "颊", "面具") {
				continue
			}
		}
		n := len([]rune(c))
		if maxRunes > 0 && used+n > maxRunes && len(picked) > 0 {
			continue // 跳过装不下的大句，优先尝试后续短句（如关键的疤/獠牙短句）
		}
		if maxRunes > 0 && used+n > maxRunes && len(picked) == 0 {
			r := []rune(c)
			c = strings.TrimRight(string(r[:maxRunes]), "的和与跟穿戴佩肩披挂、， ")
		}
		if c == "" {
			continue
		}
		picked = append(picked, c)
		used += n
		if maxRunes > 0 && used >= maxRunes {
			break
		}
	}
	// 名称括号里的外观外号（如「孟苍（白须长老）」里的白须）补充进已有视觉锚点；纯文学小传仍返回空交母图与视觉补全，不硬凑单碎片当外貌
	if a.Kind == model.DramaAssetKindCharacter && len(picked) > 0 {
		nameStr := a.Name
		for _, pair := range [][2]string{{"（", "）"}, {"(", ")"}} {
			start := strings.Index(nameStr, pair[0])
			for start >= 0 {
				rest := nameStr[start+len(pair[0]):]
				end := strings.Index(rest, pair[1])
				if end < 0 {
					break
				}
				inside := rest[:end]
				for _, marker := range []string{"白须", "灰须", "长须", "白发", "银发", "红发", "金发", "蓝发", "独眼", "眼罩", "刀疤", "伤疤", "面具", "斗笠", "龙角", "狐耳", "狼耳", "猫耳"} {
					if strings.Contains(inside, marker) && !strings.Contains(strings.Join(picked, "，"), marker) {
						picked = append([]string{marker}, picked...)
					}
				}
				nameStr = rest[end+len(pair[1]):]
				start = strings.Index(nameStr, pair[0])
			}
		}
	}
	if len(picked) == 0 {
		return ""
	}
	return strings.Join(picked, "，")
}

// dramaAssetImageLockFallback 仅在母图定妆且无任何纯视觉锁词时使用：提取「身份与定位」原型（如“落魄阵道天才”），
// 彻底剔除性格、弧光与剧情句，避免把人物小传直接喂给生图模型。
func dramaAssetImageLockFallback(a model.DramaAsset) string {
	src := a.LockPrompt
	if strings.TrimSpace(src) == "" {
		src = a.Description
	}
	for _, seg := range dramaSplitClausePattern.Split(src, -1) {
		seg = strings.TrimSpace(seg)
		if strings.HasPrefix(seg, "身份与定位") || strings.HasPrefix(seg, "身份定位") || strings.HasPrefix(seg, "角色定位") {
			if idx := strings.Index(seg, "："); idx >= 0 {
				seg = seg[idx+len("："):]
			} else if idx := strings.Index(seg, ":"); idx >= 0 {
				seg = seg[idx+1:]
			}
			seg = strings.TrimSpace(strings.ReplaceAll(seg, " / ", "，"))
			seg = strings.TrimSpace(seg)
			if dramaHanOnlyCount(seg) >= 2 {
				return truncateAgentRunes(seg, 40)
			}
		}
	}
	return a.Name
}

func dramaIsGroupAsset(a model.DramaAsset) bool {
	if a.Kind != model.DramaAssetKindCharacter {
		return false
	}
	if strings.Contains(a.Name, "群") || strings.Contains(a.Name, "众") || strings.Contains(a.Name, "侍卫队") || strings.Contains(a.Name, "弟子") && (strings.Contains(a.LockPrompt, "数名") || strings.Contains(a.LockPrompt, "多名")) {
		return true
	}
	for _, pat := range []string{"三头", "两头", "四头", "多头", "三只", "两只", "多只", "数只", "几只", "一群", "众人", "多人", "两名", "三名"} {
		if strings.Contains(a.LockPrompt, pat) {
			return true
		}
	}
	return false
}

type dramaVoiceProfile struct {
	Gender string // "female" | "male" | "none"
	Age    string // "elder" | "adult" | "youth" | "child"
	Human  bool
}

var (
	femaleStrongWords = []string{"女主", "女子", "少女", "姑娘", "小姐", "女孩", "女童", "妇人", "夫人", "女侠", "仙子", "仙女", "妖女", "魔女", "公主", "郡主", "皇后", "贵妃", "妃子", "王妃", "姐姐", "师妹", "师姐", "嫂", "娘", "奶", "外婆", "婆婆", "老婆婆", "老太太", "老太婆", "姨", "婶", "姑母", "姨妈", "女王", "女帝", "女将", "宫女", "婢女", "侍女", "丫鬟", "修女", "舞姬", "花魁", "闺"}
	maleStrongWords   = []string{"男主", "男子", "少年", "青年男子", "公子", "少爷", "男声", "男孩", "男童", "男人", "老头", "老翁", "老叟", "老汉", "老大爷", "老者", "爷爷", "外公", "老爹", "父亲", "爹", "叔父", "叔", "伯伯", "伯", "舅", "师兄", "师弟", "大哥", "兄长", "王爷", "皇帝", "陛下", "将军", "长老", "掌门", "剑客", "刀客", "侠客", "大汉", "壮汉", "和尚", "道士", "住持", "方丈", "执事", "管事", "仆役", "杂役", "侍卫", "家丁", "士兵", "兵卒", "屠夫", "猎户"}
	animalWords       = []string{"野猪", "灰狼", "狼", "虎", "豹", "熊", "狮", "蛇", "蟒", "鹰", "雕", "隼", "鹤", "鹿", "马", "牛", "羊", "犬", "狗", "猫", "狐狸", "猴", "猿", "猩猩", "鳄", "鲨", "鲸", "蛟", "龙", "凤", "麒麟", "貔貅", "妖兽", "灵兽", "异兽", "凶兽", "神兽", "坐骑", "四足", "野兽"}
)

var (
	dramaFemaleGenderWords = func() []string {
		out := []string{}
		for _, w := range femaleStrongWords {
			switch w {
			case "嫂", "娘", "奶", "姨", "婶", "闺":
				continue // 裸单字会误伤「婆娘/娘胎/小姨/闺女(男子自指闺事)/闺秀之夫」等关系词，关系清洗后仍用双字词判定
			}
			out = append(out, w)
		}
		return append(out, "淑女", "女修", "少妇", "长裙", "襦裙", "罗裙", "发钗", "女弟子", "女修士", "姑娘家")
	}()
	dramaMaleGenderWords = func() []string {
		out := []string{}
		for _, w := range maleStrongWords {
			switch w {
			case "爹", "叔", "伯", "舅":
				continue
			}
			out = append(out, w)
		}
		return append(out, "刀客", "帮主", "首领", "头领", "山贼", "侠士", "武者", "少侠", "统领", "男弟子", "男修", "武师", "哥哥", "丈夫", "夫君")
	}()
	dramaHardNonHumanMarks = []string{"四足", "绝不拟人", "非人形", "兽形", "本体为", "原型为", "四条腿", "四足着地"}
	dramaHumanFormMarks    = []string{"人形", "化形", "人族", "人类", "男子", "女子", "壮汉", "大汉", "汉子", "修士", "剑客", "刀客", "长老", "侍卫", "武师", "猎户", "弟子", "杂役", "执事", "管事", "少女", "少年", "青年", "老者", "老头", "老人", "姑娘", "夫人", "统领", "掌门", "帮主", "首领", "山贼", "侠士", "武者", "武师", "村民", "掌柜"}
	dramaSpeciesWords      = []string{"野猪", "灰狼", "野狼", "恶狼", "狼王", "头狼", "雪狼", "猛虎", "虎王", "黑熊", "狮王", "黑豹", "巨蟒", "蟒蛇", "灵狐", "白狐", "狐妖", "灵兽", "妖兽", "凶兽", "异兽", "神兽", "巨龙", "恶犬", "猛犬"}
	dramaWeakFemaleEndRune = map[rune]bool{}
)

func init() {
	for _, r := range "窈嫣雪柔薇兰月璃霜晴瑶瑾烟婉婷娴姝妍萱蕊馨莺燕黛娥娟" {
		dramaWeakFemaleEndRune[r] = true
	}
}

var (
	dramaPossessiveMaleRelRe = regexp.MustCompile(`((?:女子|少女|姑娘|师妹|师姐|姐姐|妻子|娘子|婆娘|女帝)[^，。；]{0,3}的)((?:夫君|丈夫|哥哥|弟弟|师兄|师弟|叔父|父亲|爹|爷爷|儿子))`)
)

func dramaCleanDescForGender(desc string) string {
	s := dramaStripMemoryAndRelationClauses(desc)
	s = dramaPossessiveMaleRelRe.ReplaceAllString(s, "${2}")
	s = strings.ReplaceAll(s, "婆娘", "")
	return s
}

func humanVoiceHintText(ins string) bool {
	return containsDramaAny(ins, "人声", "男声", "女声", "配音", "男音", "女音")
}

func dramaInferVoiceProfile(a model.DramaAsset) dramaVoiceProfile {
	if a.Kind != "" && a.Kind != model.DramaAssetKindCharacter {
		return dramaVoiceProfile{Gender: "none", Age: "adult", Human: false}
	}
	// 1. 年龄：先剥「小时候/昔年」等往事分句，再优先按明确岁数数字判定，避免「五十岁的少年心性」「女主身边的男孩」误判。
	ageRaw := dramaStripMemoryAndRelationClauses(a.Name + "，" + a.Description + "，" + a.LockPrompt + "，" + dramaStripSpeedTag(a.VoiceInstructions))
	age := "adult"
	if containsDramaAny(a.LockPrompt, "成年男子", "成年女子", "成年男性", "成年女性", "成年人类") {
		age = "adult"
	} else if m := dramaAgeNumberPattern.FindStringSubmatch(ageRaw); len(m) > 1 {
		if v := dramaParseSmallChineseInt(m[1]); v > 0 {
			switch {
			case v <= 12:
				age = "child"
			case v <= 19:
				age = "youth"
			case v >= 48:
				age = "elder"
			default:
				age = "adult"
			}
		}
	} else {
		switch {
		case containsDramaAny(ageRaw, "老婆婆", "老太太", "老太婆", "老奶奶", "老头", "老翁", "老叟", "老汉", "老者", "老猎户", "爷爷", "外公", "老朽", "老夫", "老妇", "六旬", "七旬", "八旬", "花甲", "古稀", "白发苍苍", "银发老人", "须发皆白", "白须", "白髯", "银须", "鹤发"):
			age = "elder"
		case containsDramaAny(ageRaw, "女童", "男孩", "男童", "孩童", "幼童", "小女孩", "小男孩", "小男孩"):
			age = "child"
		case containsDramaAny(ageRaw, "少年", "少女", "十几岁", "十四五", "弱冠"):
			age = "youth"
		}
	}

	// 2. 是否人类：硬解剖标记优先，其次人形/人类身份标记，最后名称/锁词明确物种词且无任何人类身份词时才判兽类（防招式名/坐骑词污染）。
	rawForSpecies := a.Name + " " + a.LockPrompt + " " + a.Description + " " + a.VoiceInstructions
	// 四足野兽设定里常见的「绝不拟人化、不穿人类衣物」不能被「人类衣物」误判为人形角色
	hfHay := strings.NewReplacer("不穿人类衣物", "", "人类衣物", "", "人类服装", "", "人类衣服", "").Replace(rawForSpecies)
	hardNonHuman := containsDramaAny(a.LockPrompt+" "+a.Description, dramaHardNonHumanMarks...)
	explicitHumanShape := containsDramaAny(hfHay, "人形", "化形") || humanVoiceHintText(a.VoiceInstructions)
	humanForm := containsDramaAny(hfHay, dramaHumanFormMarks...)
	trimmedName := strings.TrimSpace(a.Name)
	for _, pair := range [][2]string{{"（", "）"}, {"(", ")"}} {
		if idx := strings.Index(trimmedName, pair[0]); idx >= 0 {
			trimmedName = strings.TrimSpace(trimmedName[:idx])
		}
	}
	nameRunes := []rune(trimmedName)
	nameAnimal := false
	for _, w := range dramaSpeciesWords {
		if strings.Contains(trimmedName, w) {
			nameAnimal = true
			break
		}
	}
	if !nameAnimal && len(nameRunes) == 1 && containsDramaAny(trimmedName, "狼", "虎", "熊", "豹", "狮", "鹰", "蛇", "龙", "狗", "猫", "牛", "马") {
		nameAnimal = true
	}
	lockSpecies := containsDramaAny(a.LockPrompt, dramaSpeciesWords...)
	// 显式人形/化形或人声设定优先于纯兽形标记
	isAnimal := false
	switch {
	case explicitHumanShape:
		isAnimal = false
	case hardNonHuman:
		isAnimal = true
	case humanForm:
		isAnimal = false
	case nameAnimal:
		isAnimal = true
	case lockSpecies:
		isAnimal = true
	}

	// 3. 性别：声线设定明确男女声 > 名字称谓尾字 > LockPrompt 外观/称谓词 > 关系清洗后的 Description > 弱女名尾字。
	gender := ""
	ins := a.VoiceInstructions
	if strings.Contains(ins, "女声") || strings.Contains(ins, "女音") {
		gender = "female"
	} else if strings.Contains(ins, "男声") || strings.Contains(ins, "男音") {
		gender = "male"
	}
	if gender == "" && len(nameRunes) > 0 {
		switch nameRunes[len(nameRunes)-1] {
		case '娘', '婆', '姨', '嫂', '姐', '姑':
			gender = "female"
		case '爷', '公', '伯', '叔', '爹':
			gender = "male"
		}
	}
	if gender == "" && strings.TrimSpace(a.LockPrompt) != "" {
		if containsDramaAny(a.LockPrompt, dramaFemaleGenderWords...) {
			gender = "female"
		} else if containsDramaAny(a.LockPrompt, dramaMaleGenderWords...) {
			gender = "male"
		}
	}
	if gender == "" {
		cleanDesc := dramaCleanDescForGender(a.Description)
		if containsDramaAny(cleanDesc, dramaFemaleGenderWords...) {
			gender = "female"
		} else if containsDramaAny(cleanDesc, dramaMaleGenderWords...) {
			gender = "male"
		}
	}
	if gender == "" {
		if isAnimal {
			gender = "none"
		} else if len(nameRunes) > 0 && dramaWeakFemaleEndRune[nameRunes[len(nameRunes)-1]] {
			gender = "female"
		} else {
			gender = "male"
		}
	}
	if isAnimal {
		return dramaVoiceProfile{Gender: "none", Age: age, Human: false}
	}
	return dramaVoiceProfile{Gender: gender, Age: age, Human: true}
}

// dramaCanonicalVoiceFamily 映射到上游真实底层音色族（硅基 CosyVoice 中 alloy/cedar→alex、onyx/ash→benjamin、
// echo/verse→charles、fable→david，女声同理），防止用不同别名选出同一个真实嗓子。
func dramaCanonicalVoiceFamily(voice string) string {
	switch strings.ToLower(strings.TrimSpace(voice)) {
	case "alloy", "cedar", "alex":
		return "alex"
	case "echo", "verse", "charles":
		return "charles"
	case "onyx", "ash", "benjamin":
		return "benjamin"
	case "fable", "david":
		return "david"
	case "nova", "anna":
		return "anna"
	case "coral", "bella":
		return "bella"
	case "sage", "ballad", "claire":
		return "claire"
	case "shimmer", "marin", "diana":
		return "diana"
	default:
		return strings.ToLower(strings.TrimSpace(voice))
	}
}

func dramaOpenAIVoiceIsMale(voice string) bool {
	switch strings.ToLower(strings.TrimSpace(voice)) {
	case "alloy", "cedar", "echo", "verse", "onyx", "ash", "fable", "alex", "charles", "benjamin", "david":
		return true
	}
	return false
}

func dramaOpenAIVoiceIsFemale(voice string) bool {
	switch strings.ToLower(strings.TrimSpace(voice)) {
	case "nova", "coral", "shimmer", "sage", "ballad", "marin", "anna", "bella", "claire", "diana":
		return true
	}
	return false
}

func dramaVoicePoolFor(gender, age string) []string {
	if gender == "female" {
		switch age {
		case "youth", "child":
			return []string{"coral", "shimmer", "sage", "nova"}
		case "elder":
			return []string{"sage", "nova", "shimmer", "coral"}
		default:
			return []string{"sage", "nova", "coral", "shimmer"}
		}
	}
	switch age {
	case "youth", "child":
		return []string{"echo", "alloy", "onyx", "fable"}
	case "elder":
		return []string{"onyx", "fable", "echo", "alloy"}
	default:
		return []string{"alloy", "echo", "fable", "onyx"}
	}
}

func dramaVoiceHashOffset(seed string) float64 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(seed))
	offsets := []float64{-0.06, -0.04, -0.02, 0, 0.02, 0.04, 0.06}
	return offsets[int(h.Sum32())%len(offsets)]
}

// dramaVoiceSpeedFor 根据年龄段、声线描述语速词与角色哈希抖动计算稳定语速，使共用同一预置声线的角色也有明显节奏差。
var dramaSpeedTagPattern = regexp.MustCompile(`\[speed=([0-9]+(?:\.[0-9]+)?)\]`)

func dramaStripSpeedTag(ins string) string {
	return strings.TrimSpace(dramaSpeedTagPattern.ReplaceAllString(ins, ""))
}

func dramaParseSpeedTag(ins string) (float64, bool) {
	m := dramaSpeedTagPattern.FindStringSubmatch(ins)
	if len(m) < 2 {
		return 0, false
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil || v < 0.85 || v > 1.2 {
		return 0, false
	}
	return v, true
}

var (
	dramaLocalShortPaceRe   = regexp.MustCompile(`笑声短促|语尾短促|短句收尾短促|收尾短促|句尾短促|短促收尾|尾音[^，。、；\s]{0,10}短促|尾音短促|拉腔拿调|拿腔拿调|短促有力|短促利落`)
	dramaExplicitSlowRateRe = regexp.MustCompile(`(语速|吐字|讲话|说话)[^，。、；]{0,4}(偏慢|较慢|中慢|缓慢|慢|舒缓|从容)`)
	dramaExplicitFastRateRe = regexp.MustCompile(`(语速|吐字|讲话|说话)[^，。、；]{0,4}(偏快|较快|很快|极快|飞快|快)`)
)

func dramaVoiceSpeedSemantics(a model.DramaAsset) (lo, hi float64, baseCenter float64) {
	// 语速只看声线描述本身（不把视觉外观 LockPrompt/小传里的「衣袂飘飘/动作利落」混进语速判定）；
	// 先剥离「笑声短促/尾音收得极冷极短促/拉腔拿调」等局部发声与腔调特征，再看全局语速快慢。
	ins := dramaLocalShortPaceRe.ReplaceAllString(dramaStripSpeedTag(a.VoiceInstructions), " ")
	hasSlow := containsDramaAny(ins, "咬字拖长", "吐字缓慢", "拖腔", "拖长", "语速缓慢", "语速偏慢", "语速较慢", "语速慢", "语速中慢", "慢条斯理", "气息从容", "语速从容", "语速沉稳", "沉缓", "缓缓", "语速舒缓", "低缓", "缓慢")
	hasFast := containsDramaAny(ins, "语速极快", "语速飞快", "语速很快", "语速偏快", "语速较快", "语速快", "快人快语", "连珠炮", "语速急促", "疾言快语")
	hasMildFast := !hasSlow && containsDramaAny(ins, "干脆", "利落", "果断", "干练")
	explicitSlow := dramaExplicitSlowRateRe.MatchString(ins)
	explicitFast := dramaExplicitFastRateRe.MatchString(ins)
	age := dramaInferVoiceProfile(a).Age
	switch {
	case hasSlow && (!hasFast || (explicitSlow && !explicitFast)):
		return 0.86, 0.97, 0.92
	case hasFast && !hasSlow:
		return 1.08, 1.20, 1.14
	case hasSlow && hasFast:
		return 0.94, 1.04, 0.99
	case hasMildFast:
		return 1.03, 1.12, 1.07
	default:
		switch age {
		case "elder":
			return 0.90, 1.02, 0.94
		case "child":
			return 0.98, 1.12, 1.05
		case "youth":
			return 0.95, 1.10, 1.03
		default:
			return 0.94, 1.08, 1.00
		}
	}
}

// dramaCharacterNeedsVisualLock 是「角色是否缺纯外观锁」的唯一权威判据（替换宽松 dramaHasVisualDetails 与「只要非空就算有」两套不一致口径）。
// 纯文学小传或只剩「衣袂飘飘」这类单薄空泛短句（有效视觉分句 < 2）都算缺外观锁，交由分镜挖掘 + 文本模型外观提炼兜底。
func dramaCharacterNeedsVisualLock(a model.DramaAsset) bool {
	if a.Kind != "" && a.Kind != model.DramaAssetKindCharacter {
		return false
	}
	probe := model.DramaAsset{Kind: model.DramaAssetKindCharacter, Name: a.Name, LockPrompt: a.LockPrompt, Description: a.Description}
	anchor := dramaAssetVisualAnchor(probe, 120)
	if anchor == "" {
		return true
	}
	clauses := strings.FieldsFunc(anchor, func(r rune) bool { return strings.ContainsRune("，,。；;！？!?\n", r) })
	rich := 0
	for _, c := range clauses {
		if dramaClauseIsVisual(strings.TrimSpace(c)) {
			rich++
		}
	}
	return rich < 2
}

func dramaVoiceBaseSpeedFor(a model.DramaAsset, age string) float64 {
	lo, hi, center := dramaVoiceSpeedSemantics(a)
	_ = age
	// 在语义区间内围绕中心值做确定性哈希微调，避免同族角色语速雷同
	h := fnv32(a.ID + "|" + a.Name)
	slots := []float64{}
	step := math.Round((hi-lo)/6*100) / 100
	if step <= 0 {
		step = 0.01
	}
	for v := lo; v <= hi+1e-6; v += step {
		vv := math.Round(v*100) / 100
		if math.Abs(vv-center) <= (hi-lo)/2+1e-6 {
			slots = append(slots, vv)
		}
	}
	if len(slots) == 0 {
		return center
	}
	return slots[int(h)%len(slots)]
}

func dramaVoiceSpeedFor(a model.DramaAsset, age string) float64 {
	if sp, ok := dramaParseSpeedTag(a.VoiceInstructions); ok {
		return sp
	}
	return dramaVoiceBaseSpeedFor(a, age)
}

func dramaVoiceChoice(a model.DramaAsset, fallbackVoice string) (string, float64, string, bool) {
	prof := dramaInferVoiceProfile(a)
	ins := dramaStripSpeedTag(a.VoiceInstructions)
	if prof.Human && ins == "" {
		ins = dramaDefaultVoiceInstructions(prof.Gender, prof.Age)
	}
	if !prof.Human {
		return firstPricingNonEmpty(a.VoiceID, fallbackVoice, "echo"), 1.0, ins, false
	}
	pool := dramaVoicePoolFor(prof.Gender, prof.Age)
	voice := strings.TrimSpace(a.VoiceID)
	needsPoolPick := voice == "" || prof.Gender == "female" && !dramaOpenAIVoiceIsFemale(voice) || prof.Gender == "male" && !dramaOpenAIVoiceIsMale(voice)
	if needsPoolPick {
		if prof.Gender != "female" && prof.Gender != "male" {
			return firstPricingNonEmpty(voice, fallbackVoice, "echo"), dramaVoiceSpeedFor(a, prof.Age), ins, true
		}
		voice = pool[0]
	}
	return voice, dramaVoiceSpeedFor(a, prof.Age), ins, true
}

// applyDramaVoiceCastToSlice 对一组资产做全剧去重声线分配：尊重已有合规且不撞车的 voiceId，撞车或缺失时从对应性别/年龄池分配，
// 池子用尽后复用声线但依靠各自确定性 speed 区分。原地修改切片副本并返回变更后的切片（纯函数，不写 DB）。
func dramaDefaultVoiceInstructions(gender, age string) string {
	switch gender + "/" + age {
	case "female/elder":
		return "年长女性声线，苍老沉稳，气息略沉，咬字清晰"
	case "female/child":
		return "女童声线，清脆稚嫩，天真灵动"
	case "female/youth":
		return "年轻女性声线，清亮自然，情绪真挚"
	case "male/elder":
		return "苍老男性声线，低沉浑厚，威严沧桑，语速偏稳"
	case "male/child":
		return "男童声线，清亮童稚，活泼率真"
	case "male/youth":
		return "青年男性声线，干净有力量，少年气与坚韧感并存"
	case "male/adult":
		return "成年男性声线，醇厚自然，吐字清晰有力量"
	case "female/adult":
		return "成年女性声线，清亮自然，情绪细腻"
	}
	return "自然真人声线，情绪贴合台词，咬字清晰，不播音腔"
}

func dramaIsGenericVoiceInstructions(ins string) bool {
	ins = strings.TrimSpace(ins)
	return ins == "" || ins == "自然真人声线，情绪贴合台词，咬字清晰，不播音腔"
}

func applyDramaVoiceCastToSlice(assets []model.DramaAsset, fallbackVoice string) []model.DramaAsset {
	out := append([]model.DramaAsset(nil), assets...)
	usedFamilyCount := map[string]int{}
	usedSpeeds := map[string][]float64{}

	type slotInfo struct {
		idx    int
		prof   dramaVoiceProfile
		pool   []string
		locked bool
	}
	slots := []slotInfo{}
	for i := range out {
		a := &out[i]
		prof := dramaInferVoiceProfile(*a)
		if a.Kind != "" && a.Kind != model.DramaAssetKindCharacter {
			if !a.Locked {
				a.VoiceID = ""
				a.VoiceInstructions = ""
			}
			continue
		}
		if !prof.Human {
			// 只清理误配给野兽的人声预置音色；保留用户自定义音效/吼叫声线（如 custom_lion_roar）与克隆音色
			if a.VoiceID != "" && a.RefAudioStorageKey == "" && !strings.HasPrefix(a.VoiceID, "speech:") {
				v := strings.TrimSpace(a.VoiceID)
				if !a.Locked && (dramaOpenAIVoiceIsMale(v) || dramaOpenAIVoiceIsFemale(v)) {
					a.VoiceID = ""
				}
			}
			continue
		}
		if a.RefAudioStorageKey != "" || strings.HasPrefix(a.VoiceID, "speech:") {
			continue // 用户克隆音色绝不改动
		}
		slots = append(slots, slotInfo{idx: i, prof: prof, pool: dramaVoicePoolFor(prof.Gender, prof.Age), locked: a.Locked})
	}

	// 先排 Locked（保留其已有 VoiceID 音色家族不变），再排普通角色，保证锁定角色优先占位且结果跨集确定
	order := append([]slotInfo(nil), slots...)
	slices.SortStableFunc(order, func(a, b slotInfo) int {
		if a.locked != b.locked {
			if a.locked {
				return -1
			}
			return 1
		}
		return 0
	})

	validGenderVoice := func(prof dramaVoiceProfile, v string) bool {
		return prof.Gender == "female" && dramaOpenAIVoiceIsFemale(v) || prof.Gender == "male" && dramaOpenAIVoiceIsMale(v)
	}

	for _, sl := range order {
		i := sl.idx
		voice := strings.TrimSpace(out[i].VoiceID)
		valid := validGenderVoice(sl.prof, voice)
		fam := dramaCanonicalVoiceFamily(voice)
		switch {
		case sl.locked && voice != "" && valid:
			// Locked 保留用户已选音色不变
		case valid && usedFamilyCount[fam] == 0:
			// 合规且底层音色族尚未被其他说话人占用：保留角色既有音色，维持跨集辨识度
		default:
			chosen := ""
			bestLoad := 1 << 30
			for _, cand := range sl.pool {
				cf := dramaCanonicalVoiceFamily(cand)
				if !validGenderVoice(sl.prof, cand) {
					continue
				}
				if usedFamilyCount[cf] < bestLoad {
					bestLoad = usedFamilyCount[cf]
					chosen = cand
				}
			}
			if chosen == "" {
				chosen = firstPricingNonEmpty(fallbackVoice, "alloy")
				if sl.prof.Gender == "female" {
					chosen = firstPricingNonEmpty(sl.pool[0], "nova")
				}
			}
			voice = chosen
			fam = dramaCanonicalVoiceFamily(voice)
		}
		usedFamilyCount[fam]++

		// 同一底层音色族内用语义区间内的语速区分（同族两两差 ≥0.055），保留旧 [speed] 前必须先通过语义区间校验（纠正历史误打的 1.20）
		lo, hi, center := dramaVoiceSpeedSemantics(out[i])
		base := dramaVoiceBaseSpeedFor(out[i], sl.prof.Age)
		bandLo, bandHi := lo, hi
		if sl.locked {
			bandLo, bandHi = math.Max(0.85, lo-0.06), math.Min(1.2, hi+0.06)
		}
		_ = center
		freeOfUsed := func(cand float64, minGap float64) bool {
			for _, u := range usedSpeeds[fam] {
				if math.Abs(u-cand) < minGap {
					return false
				}
			}
			return true
		}
		if existing, ok := dramaParseSpeedTag(out[i].VoiceInstructions); ok && existing >= bandLo-0.005 && existing <= bandHi+0.005 && freeOfUsed(existing, 0.095) {
			usedSpeeds[fam] = append(usedSpeeds[fam], existing)
			cleanIns := dramaStripSpeedTag(out[i].VoiceInstructions)
			if dramaIsGenericVoiceInstructions(cleanIns) {
				cleanIns = dramaDefaultVoiceInstructions(sl.prof.Gender, sl.prof.Age)
			}
			out[i].VoiceID = voice
			out[i].VoiceInstructions = fmt.Sprintf("[speed=%.2f] %s", math.Round(existing*100)/100, cleanIns)
			continue
		}
		grid := []float64{}
		for v := math.Round(bandLo * 100); v <= math.Round(bandHi*100); v++ {
			grid = append(grid, math.Round(v)/100)
		}
		slices.SortFunc(grid, func(a, b float64) int {
			da, db := math.Abs(a-base), math.Abs(b-base)
			if math.Abs(da-db) < 1e-9 {
				if a < b {
					return -1
				}
				return 1
			}
			if da < db {
				return -1
			}
			return 1
		})
		pick := 0.0
		if len(usedSpeeds[fam]) == 0 {
			for _, cand := range grid {
				if freeOfUsed(cand, 0.055) {
					pick = cand
					break
				}
			}
		} else {
			// 同底层音色族第 2+ 个角色（上游如 CosyVoice2 只吃 speed）：优先保持 ≥0.10 语速差拉开听感，语义区间过窄放不下时再退到 0.06
			pickWithGap := func(minGap float64) float64 {
				best := 0.0
				bestDist := -1.0
				bestBaseGap := math.MaxFloat64
				for _, cand := range grid {
					if !freeOfUsed(cand, minGap) {
						continue
					}
					minD := math.MaxFloat64
					for _, u := range usedSpeeds[fam] {
						minD = math.Min(minD, math.Abs(u-cand))
					}
					baseGap := math.Abs(cand - base)
					if minD > bestDist+1e-9 || (math.Abs(minD-bestDist) < 1e-9 && baseGap < bestBaseGap) {
						bestDist = minD
						bestBaseGap = baseGap
						best = cand
					}
				}
				return best
			}
			pick = pickWithGap(0.10)
			if pick == 0 {
				pick = pickWithGap(0.06)
			}
		}
		if pick == 0 {
			// 语义区间实在无空位时（同一底层族超过 6 个角色），在 [0.86,1.20] 内优先挑同语义侧、且与已用值距离最大的值
			bestScore := -1.0
			for v := 86; v <= 120; v++ {
				cand := math.Round(float64(v)) / 100
				minDist := 10.0
				for _, u := range usedSpeeds[fam] {
					if d := math.Abs(u - cand); d < minDist {
						minDist = d
					}
				}
				score := minDist
				if cand >= lo-0.02 && cand <= hi+0.02 {
					score += 1.0
				}
				if score > bestScore+1e-9 {
					bestScore = score
					pick = cand
				}
			}
		}
		pick = math.Max(0.85, math.Min(1.2, math.Round(pick*100)/100))
		usedSpeeds[fam] = append(usedSpeeds[fam], pick)
		cleanIns := dramaStripSpeedTag(out[i].VoiceInstructions)
		if dramaIsGenericVoiceInstructions(cleanIns) {
			cleanIns = dramaDefaultVoiceInstructions(sl.prof.Gender, sl.prof.Age)
		}
		out[i].VoiceID = voice
		out[i].VoiceInstructions = fmt.Sprintf("[speed=%.2f] %s", pick, cleanIns)
	}
	_ = fallbackVoice
	return out
}
func fnv32(s string) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(s))
	return h.Sum32()
}

func isHanRune(r rune) bool { return unicode.Is(unicode.Han, r) }

func containsDramaAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if sub != "" && strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// ensureDramaVoiceCastInMap 对项目资产做全剧声线去重与性别纠偏，持久化非锁定资产并把结果写回 assetsMap 供后续 TTS 立即使用。
func ensureDramaVoiceCastInMap(organizationID, projectID, defaultVoice string, assetsMap map[string]model.DramaAsset) {
	list, err := repository.ListDramaAssets(organizationID, projectID)
	if err != nil || len(list) == 0 {
		return
	}
	updated := applyDramaVoiceCastToSlice(list, defaultVoice)
	for i := range updated {
		before := list[i]
		after := updated[i]
		if after.VoiceID == before.VoiceID && after.VoiceInstructions == before.VoiceInstructions {
			continue
		}
		// 写回内存 map 并落库声线配置；本函数由单镜配音入口调用，绝不在此清空其它镜头的 TTS 音频缓存
		//（其它镜头是否重配由用户显式批量配音或流水线补配决定；Locked 镜头缓存任何情况都不清）
		assetsMap[after.ID] = after
		if after.RefAudioStorageKey != "" || strings.HasPrefix(after.VoiceID, "speech:") {
			continue
		}
		after.UpdatedAt = now()
		_ = repository.SaveDramaAsset(after, after.UpdatedAt)
	}
}
