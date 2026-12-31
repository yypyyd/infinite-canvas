package service

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/yypyyd/infinite-canvas/model"
)

var dramaStylePresets = []model.DramaStylePreset{
	{
		Key:         "guoman",
		Name:        "国漫燃系",
		Description: "高精度 2D/2.5D 国漫厚涂与锐利勾线，适合玄幻、都市逆袭、爽文短剧",
		StylePrompt: "高精度国漫番剧厚涂质感，利落清晰的勾线线稿与固有色块，锁死人物外轮廓剪影、瞳色与瞳孔高光几何、面部明暗交界线，浓重氛围光不改发色瞳色，电影级冷暖对比，发丝与衣摆层次锐利",
	},
	{
		Key:         "anime",
		Name:        "日系赛璐璐",
		Description: "剧场版日系赛璐璐动画画风，通透光感与精致手绘线稿，适合青春、恋爱、校园、悬疑",
		StylePrompt: "剧场版日系赛璐璐手绘动画风，均匀干净闭合线稿与二值化色块阴影，锁死瞳孔高光形状、发色与服装固有色，面部明暗交界清晰，通透空气感与体积光，背景概括度低于人物半档",
	},
	{
		Key:         "cinematic",
		Name:        "电影写实短剧",
		Description: "实拍影视级质感，35mm 镜头景深与自然肤质，适合现代都市、悬疑反转、霸总短剧",
		StylePrompt: "真人影视实拍电影质感，35mm 胶片颗粒与自然镜头景深，真实皮肤毛孔与织物纹理，颧骨下颌面部明暗交界稳定，瞳孔反光自然，专业戏剧布光与胶片调色，人物肤色发色不随光变色",
	},
	{
		Key:         "3d",
		Name:        "3D 电影动画",
		Description: "虚幻引擎级三维渲染质感，材质与光影表现强，适合奇幻、科幻、冒险题材",
		StylePrompt: "次世代 3D 动画电影渲染风格，稳定角色建模比例与雕刻面部骨点，柔润次表面散射肤质，布料皮革金属材质分层清晰，眼球角膜高光几何固定，全局光照与轮廓光通透，固有色稳定",
	},
	{
		Key:         "ink",
		Name:        "古风水墨仙侠",
		Description: "东方写意美学融合工笔人物，云雾留白与鎏金光效，适合古言、修仙、武侠",
		StylePrompt: "新中式工笔水墨仙侠美学，铁线描工笔人物线稿与水墨晕染笔触背景，人物面部干净留白、骨相与瞳色墨韵固定，青黛赭石与鎏金固有色，衣袂云气留白层次分明",
	},
	{
		Key:         "cyberpunk",
		Name:        "赛博霓虹科幻",
		Description: "霓虹雨夜、高对比光晕与金属质感，适合末世、机甲、悬疑科幻、未来都市",
		StylePrompt: "高概念赛博朋克动画电影风，精密硬表面机械线稿与潮湿霓虹反射，角色面部固有色与瞳孔高光几何不被紫青氛围光污染，冷暖洋青对比，材质分层与轮廓光清晰",
	},
}

func DramaStylePresets() []model.DramaStylePreset {
	out := make([]model.DramaStylePreset, len(dramaStylePresets))
	copy(out, dramaStylePresets)
	return out
}

func resolveDramaStylePrompt(styleKey, customPrompt string) (string, string) {
	key := strings.ToLower(strings.TrimSpace(styleKey))
	custom := strings.TrimSpace(customPrompt)
	for _, preset := range dramaStylePresets {
		if preset.Key == key {
			if custom == "" {
				return preset.Key, preset.StylePrompt
			}
			return preset.Key, custom
		}
	}
	if custom != "" {
		return "custom", custom
	}
	return dramaStylePresets[0].Key, dramaStylePresets[0].StylePrompt
}

type resolvedDramaModels struct {
	TextModel           string
	VisionModel         string
	VisionFallbackModel string
	ImageModel          string
	VideoModel          string
	AudioModel          string
	AudioVoice          string
	Settings            model.PublicSetting
}

func dramaVisionModelScore(modelID string) int {
	lower := strings.ToLower(strings.TrimSpace(modelID))
	if lower == "" {
		return -1
	}
	if idx := strings.LastIndex(lower, ":"); idx >= 0 {
		lower = lower[idx+1:]
	}
	if strings.Contains(lower, "vl") || strings.Contains(lower, "vision") || strings.Contains(lower, "omni") ||
		strings.Contains(lower, "gemini") || strings.Contains(lower, "gpt-4o") || strings.Contains(lower, "gpt-4.1") ||
		strings.Contains(lower, "gpt-5") || strings.Contains(lower, "gpt-6") || strings.Contains(lower, "claude-3") || strings.Contains(lower, "claude-4") ||
		strings.Contains(lower, "claude-sonnet") || strings.Contains(lower, "claude-opus") || strings.Contains(lower, "grok") ||
		strings.Contains(lower, "pixtral") || strings.Contains(lower, "llava") || strings.Contains(lower, "glm-4v") ||
		strings.Contains(lower, "kimi-k2.5") || strings.Contains(lower, "doubao-seed-1-6") {
		return 2
	}
	if strings.Contains(lower, "deepseek") || strings.Contains(lower, "o1-mini") || strings.Contains(lower, "o3-mini") ||
		strings.Contains(lower, "qwen-turbo") || strings.Contains(lower, "qwen-plus") || strings.Contains(lower, "qwen-max") {
		return 0
	}
	return 1
}

func resolveDramaVisionModels(userID, preferredText string, settings model.PublicSetting) (string, string) {
	candidates := []string{}
	seen := map[string]bool{}
	add := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] || dramaVisionModelScore(id) == 0 {
			return
		}
		// 已删除/停用的自定义 BYOK 模型绝不能进入候选（否则首候选必挂或首轮即中断）
		if IsUserTextModelID(id) && !slices.Contains(ListEnabledUserProviderModels(userID, "text"), id) {
			return
		}
		seen[id] = true
		candidates = append(candidates, id)
	}
	add(resolveAvailableModalityModel(userID, settings, "text", preferredText))
	for _, item := range settings.ModelChannel.Models {
		if item.Enabled && item.Modality == "text" && (len(settings.ModelChannel.AvailableModels) == 0 || slices.Contains(settings.ModelChannel.AvailableModels, item.ID)) {
			add(item.ID)
		}
	}
	for _, id := range ListEnabledUserProviderModels(userID, "text") {
		add(id)
	}
	// Pick top 2 models ordered by vision capability score (preserving preference order within same tier)
	best := make([]string, 0, 2)
	for tier := 2; tier >= 1; tier-- {
		for _, id := range candidates {
			if dramaVisionModelScore(id) == tier {
				best = append(best, id)
				if len(best) == 2 {
					return best[0], best[1]
				}
			}
		}
	}
	if len(best) == 1 {
		return best[0], ""
	}
	return "", ""
}

func resolveDramaModels(user model.AuthUser, project model.DramaProject) (resolvedDramaModels, error) {
	settings, err := PublicSettings()
	if err != nil {
		return resolvedDramaModels{}, err
	}
	prefAI := map[string]string{}
	if raw, prefErr := UserPreferences(user.ID); prefErr == nil && len(raw) > 0 {
		var payload struct {
			AIConfig map[string]string `json:"aiConfig"`
		}
		if json.Unmarshal(raw, &payload) == nil && payload.AIConfig != nil {
			prefAI = payload.AIConfig
		}
	}
	firstPublic := func(modality string) string {
		for _, item := range settings.ModelChannel.Models {
			if item.Enabled && item.Modality == modality && (len(settings.ModelChannel.AvailableModels) == 0 || slices.Contains(settings.ModelChannel.AvailableModels, item.ID)) {
				return item.ID
			}
		}
		return ""
	}
	audioModel := resolveAvailableModalityModel(user.ID, settings, "audio", project.AudioModel, prefAI["audioModel"], firstPublic("audio"), FirstEnabledUserProviderModel(user.ID, "audio"))
	// 项目里保存的模型若已被删除/停用（尤其是自定义 BYOK 文本模型），自动回退到当前仍可用模型，避免拆镜/编剧/视觉候选整条链被毒化。
	textModel := resolveAvailableModalityModel(user.ID, settings, "text",
		strings.TrimSpace(project.TextModel), strings.TrimSpace(prefAI["textModel"]), firstPublic("text"), FirstEnabledUserProviderModel(user.ID, "text"))
	if textModel == "" {
		// 防御：部分部署公共池 Models 列表为空但 AvailableModels 有值时，仍允许偏好非 BYOK 文本模型
		for _, cand := range []string{strings.TrimSpace(project.TextModel), strings.TrimSpace(prefAI["textModel"])} {
			if cand != "" && !IsUserTextModelID(cand) && (len(settings.ModelChannel.Models) > 0 || slices.Contains(settings.ModelChannel.AvailableModels, cand)) {
				textModel = cand
				break
			}
		}
	}
	visionModel, visionFallback := resolveDramaVisionModels(user.ID, textModel, settings)
	imageModel := resolveAvailableModalityModel(user.ID, settings, "image",
		strings.TrimSpace(project.ImageModel), strings.TrimSpace(prefAI["imageModel"]), strings.TrimSpace(prefAI["model"]), firstPublic("image"), FirstEnabledUserProviderModel(user.ID, "image"))
	if imageModel == "" {
		imageModel = firstPricingNonEmpty(strings.TrimSpace(project.ImageModel), strings.TrimSpace(prefAI["imageModel"]))
	}
	videoModel := resolveAvailableModalityModel(user.ID, settings, "video",
		strings.TrimSpace(project.VideoModel), strings.TrimSpace(prefAI["videoModel"]), firstPublic("video"), FirstEnabledUserProviderModel(user.ID, "video"))
	if videoModel == "" {
		videoModel = firstPricingNonEmpty(strings.TrimSpace(project.VideoModel), strings.TrimSpace(prefAI["videoModel"]))
	}
	res := resolvedDramaModels{
		TextModel:           textModel,
		VisionModel:         visionModel,
		VisionFallbackModel: visionFallback,
		ImageModel:          imageModel,
		VideoModel:          videoModel,
		AudioModel:          audioModel,
		AudioVoice:          firstPricingNonEmpty(strings.TrimSpace(prefAI["audioVoice"]), "alloy"),
		Settings:            settings,
	}
	return res, nil
}

func resolveAvailableModalityModel(userID string, settings model.PublicSetting, modality string, candidates ...string) string {
	byokModels := ListEnabledUserProviderModels(userID, modality)
	isPublicAvailable := func(id string) bool {
		if len(settings.ModelChannel.Models) == 0 {
			if len(settings.ModelChannel.AvailableModels) == 0 {
				return !IsUserTextModelID(id) // 未配置公共模型目录时不白名单拦截非 BYOK 模型；BYOK 仍必须校验提供方存在
			}
			return slices.Contains(settings.ModelChannel.AvailableModels, id)
		}
		for _, item := range settings.ModelChannel.Models {
			if item.Enabled && item.Modality == modality && item.ID == id && (len(settings.ModelChannel.AvailableModels) == 0 || slices.Contains(settings.ModelChannel.AvailableModels, item.ID)) {
				return true
			}
		}
		return false
	}
	for _, raw := range candidates {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if IsUserTextModelID(id) {
			if slices.Contains(byokModels, id) {
				return id
			}
			continue
		}
		if isPublicAvailable(id) {
			return id
		}
	}
	return ""
}

func dramaVideoModelFamily(modelID string) string {
	lower := strings.ToLower(strings.TrimSpace(modelID))
	switch {
	case strings.Contains(lower, "seedance"):
		return "seedance"
	case strings.Contains(lower, "kling"):
		return "kling"
	case strings.Contains(lower, "muse"):
		return "muse"
	case strings.HasPrefix(lower, "wan") || strings.Contains(lower, "wan-") || strings.Contains(lower, "wan2") || strings.Contains(lower, "wanx"):
		return "wan"
	case strings.Contains(lower, "minimax") || strings.Contains(lower, "hailuo") || strings.Contains(lower, "h3"):
		return "minimax"
	default:
		return "generic"
	}
}

func dramaSnapDuration(def model.ModelDefinition, requested int) int {
	durations := def.Durations
	if len(durations) == 0 {
		durations = agentDefaultVideoDurations
	}
	if requested <= 0 {
		requested = 10
	}
	if slices.Contains(durations, requested) {
		return requested
	}
	best := durations[0]
	bestDiff := int(math.Abs(float64(best - requested)))
	for _, d := range durations[1:] {
		diff := int(math.Abs(float64(d - requested)))
		if diff < bestDiff || (diff == bestDiff && d > best) {
			best = d
			bestDiff = diff
		}
	}
	return best
}

func dramaSnapDurationForShot(def model.ModelDefinition, requested int, dialogue string, startSec float64) int {
	snapped := dramaSnapDuration(def, requested)
	if strings.TrimSpace(dialogue) == "" {
		return snapped
	}
	needed := max(0.0, startSec) + float64(dramaHanCount(dialogue))/4.5
	if float64(snapped) >= needed {
		return snapped
	}
	durations := def.Durations
	if len(durations) == 0 {
		durations = agentDefaultVideoDurations
	}
	best := 0
	for _, d := range durations {
		if float64(d) >= needed && (best == 0 || d < best) {
			best = d
		}
	}
	if best > 0 {
		return best
	}
	return snapped
}

func dramaModelDurationRange(def model.ModelDefinition) (int, int) {
	if len(def.Durations) == 0 {
		return 5, 10
	}
	lo, hi := def.Durations[0], def.Durations[0]
	for _, d := range def.Durations[1:] {
		if d < lo {
			lo = d
		}
		if d > hi {
			hi = d
		}
	}
	return lo, hi
}

func isNonHumanCreatureAsset(asset model.DramaAsset) bool {
	text := asset.Name + " " + asset.Description + " " + asset.LockPrompt
	if containsDramaAny(text, "化形人形", "化形成人", "人形外表") {
		return false
	}
	if containsDramaAny(asset.LockPrompt+" "+asset.Description, "四足", "绝不拟人", "非人形", "四条腿", "四足着地") {
		return true
	}
	humanMarks := []string{"男子", "女子", "壮汉", "大汉", "汉子", "修士", "剑客", "刀客", "长老", "侍卫", "武师", "统领", "人族", "人类", "弟子", "杂役", "猎户", "少女", "少年", "青年", "老者", "老头", "掌门", "姑娘", "夫人", "小姐"}
	if containsDramaAny(text, humanMarks...) {
		return false
	}
	if containsDramaAny(asset.Name+" "+asset.LockPrompt, "野猪", "灰狼", "野狼", "恶狼", "狼王", "头狼", "猛虎", "黑熊", "狮王", "黑豹", "巨蟒", "蟒蛇", "灵狐", "白狐", "狐妖", "灵兽", "妖兽", "凶兽", "异兽", "神兽", "凶彘", "黑狗", "老黄狗", "兽群", "猛兽") {
		return true
	}
	nameRunes := []rune(strings.TrimSpace(dramaAssetShortAlias(asset.Name)))
	return len(nameRunes) == 1 && strings.ContainsRune("狼虎熊豹狮鹰蛇龙犬", nameRunes[0])
}

func compileDramaAssetImagePrompt(project model.DramaProject, asset model.DramaAsset) string {
	medium := dramaKeyframeMediumLock(project)
	lock := strings.TrimSpace(dramaAssetVisualAnchor(asset, 380))
	switch asset.Kind {
	case model.DramaAssetKindCharacter:
		if isNonHumanCreatureAsset(asset) {
			if lock == "" {
				lock = asset.Name + "自然物种体态与毛色特征"
			}
			return strings.TrimSpace(fmt.Sprintf(
				"自然动物/灵兽定妆母图（单体单幅、唯一完整视角），生物：%s。外观特征锁定：%s。构图：从头顶到四肢爪部的完整侧正面站姿，四足自然着地、毛发斑纹/獠牙/角/伤疤形状与毛色固有色锁死；低饱和纯色干净背景，均匀自然光。严禁拟人化、严禁直立行走、严禁穿戴人类衣物铠甲或配饰，严禁多格多角度并排设定板。画风与材质：%s。画面干净，无任何文字、标签、编号、箭头、边框或水印。",
				asset.Name, lock, medium,
			))
		}
		lookLock := lock
		if lookLock == "" {
			// 纯文学身份/小传没有视觉外观词时，绝不把「护道人/落魄天才」身份标签冒充服装特征；
			// 名字括号里的真外观特征（如「白须」）可提炼进造型描述，再规定全剧跨镜造型统一
			parenHint := ""
			if l, r := strings.Index(asset.Name, "（"), strings.Index(asset.Name, "）"); l >= 0 && r > l {
				inner := asset.Name[l+len("（") : r]
				for _, tok := range []string{"白须", "灰须", "白发", "银发", "独牙", "眼罩", "刀疤", "面具", "斗笠"} {
					if strings.Contains(inner, tok) {
						parenHint += tok + "、"
					}
				}
			}
			parenHint = strings.TrimRight(parenHint, "、")
			if parenHint != "" {
				lookLock = fmt.Sprintf("显著外观特征：%s；围绕角色出身年代设计得体且全剧跨镜统一的服装剪裁、领口结构与发型发饰，严格以本张定妆母图为准，全套剧集不得换装", parenHint)
			} else {
				lookLock = fmt.Sprintf("围绕角色「%s」的出身年代与身份气质设计得体且全剧跨镜统一的服装剪裁、领口结构与发型发饰，严格以本张定妆母图为准，全套剧集不得换装", asset.Name)
			}
		}
		return strings.TrimSpace(fmt.Sprintf(
			"角色视觉定妆母图（单人单幅、唯一视角、绝不拼接多视图），人物：%s。外貌与服装锁定：%s。构图：正面微侧约15度、目光平视镜头，从头顶到鞋底的全身清晰站姿（双手自然垂放不遮挡服装剪裁），人物居中约占画面高度85%%；严格锁死脸型骨点、五官比例、瞳色与瞳孔高光形状、发型外轮廓与发缝层次、发色固有色、服装领口衣褶结构与材质纹理、固定配饰位置。布光：柔和前侧主光加微弱补光，面部明暗交界干净清晰，轮廓光利落。背景：低饱和纯色无缝背景，无杂物。画风与材质媒介：%s。严禁三视图/四视图设定板、严禁正侧背并排、严禁表情差分九宫格或多格分栏、严禁第二张脸或分身双胞胎、严禁画外文字标签编号箭头尺寸线、严禁边框水印。",
			asset.Name, lookLock, medium,
		))
	case model.DramaAssetKindScene:
		if lock == "" {
			lock = dramaAssetImageLockFallback(asset)
		}
		return strings.TrimSpace(fmt.Sprintf(
			"影视场景空间锚点空镜（纯空镜无人），场景：%s。环境与建筑结构锁定（严格按设定结构还原地标、建筑纵深与陈设方位，不擅自改成寺庙门楼或错位地标）：%s。机位与布局：广角平视概览机位，完整呈现空间主体地标（如中央擂台/主建筑）的四至边界、周边立柱栏杆与远景出入口的真实相对位置与前后纵深关系，前中后景层次分明、走位通道清晰。光线与季节基调：中性偏冷的均匀漫射自然光、低饱和固有色表现（不画烈日暴晒的深绿浓荫、不画强烈黄昏暖橙或黑夜蓝光，地面保持干净干燥中性状态，方便后续各分镜按 lightingNote 重新叠加黎明薄霜/雨雪/黄昏等光线氛围，但必须看清材质纹理与结构）。画风与材质媒介：%s。画面中严禁出现任何人物、人脸、背影或人影，严禁多格拼接、平面俯视图或轴测图、文字标注与水印。",
			asset.Name, lock, medium,
		))
	default:
		if lock == "" {
			lock = dramaAssetImageLockFallback(asset)
		}
		return strings.TrimSpace(fmt.Sprintf(
			"核心影视道具设定图（单件单幅、不并排多角度、完整展示全长不裁两端），道具：%s。结构与细节锁定（尺寸、尖端形状是否开刃、缠绕物与配色逐字还原，不擅自把钝头画成锋利枪尖）：%s。构图：45度微侧透视单件完整立放居中，外轮廓剪影与长宽比例真实清晰，锁死材质属性（金属锤痕/木质纹理/布料麻绳/玉石）、表面磨损与颜色固有色；均匀柔和的棚拍平光，浅灰白或低饱和纯色无缝干净背景（禁止深灰戏剧暗角舞台背景），严禁出现手持的人手、人物身体或支架影子。画风与材质媒介：%s。画面干净，无多格拼贴、无文字标签尺寸线与水印。",
			asset.Name, lock, medium,
		))
	}
}

type dramaRefEntry struct {
	StorageKey string
	Role       string
	Name       string
	Kind       string // keyframe | character | scene | prop（空则按 Role/资产推断）
}

func collectDramaShotImageRefs(shot model.DramaShot, assets map[string]model.DramaAsset, includeKeyframe bool, maxImages int) []dramaRefEntry {
	if maxImages <= 0 {
		return nil
	}
	refs := make([]dramaRefEntry, 0, maxImages)
	seen := map[string]bool{}
	add := func(storageKey, kind, role, name string) {
		key := strings.TrimSpace(storageKey)
		if key == "" || seen[key] || len(refs) >= maxImages {
			return
		}
		seen[key] = true
		refs = append(refs, dramaRefEntry{StorageKey: key, Role: role, Name: name, Kind: kind})
	}
	if includeKeyframe && shot.KeyframeStorageKey != "" {
		role := "开场首帧构图与动作起点"
		if shot.ContinueFromPrev {
			role = "接续上一镜头的真实尾帧动作起点"
		}
		add(shot.KeyframeStorageKey, "keyframe", role, "首帧")
	}
	// 多人镜先保留画面真正出现的主体与场景，旁观或画外说话人不能挤掉画面真主角参考图。
	prioChars := dramaPrioritizedShotCharacters(shot, assets)
	characters := prioChars
	if includeKeyframe && len(characters) > 2 {
		characters = characters[:2]
	}
	for _, cid := range characters {
		if a, ok := assets[cid]; ok && a.ImageStorageKey != "" {
			add(a.ImageStorageKey, "character", fmt.Sprintf("角色「%s」的人物脸部、发型与服装定妆参考", a.Name), a.Name)
		}
	}
	if a, ok := assets[shot.SceneAssetID]; ok && a.ImageStorageKey != "" {
		add(a.ImageStorageKey, "scene", fmt.Sprintf("场景「%s」的空间结构与光影氛围参考", a.Name), a.Name)
	}
	for _, pid := range shot.PropAssetIDs {
		if a, ok := assets[pid]; ok && a.ImageStorageKey != "" {
			add(a.ImageStorageKey, "prop", fmt.Sprintf("道具「%s」外观参考", a.Name), a.Name)
		}
	}
	for _, cid := range prioChars[len(characters):] {
		if a, ok := assets[cid]; ok {
			add(a.ImageStorageKey, "character", fmt.Sprintf("角色「%s」外观参考", a.Name), a.Name)
		}
	}
	return refs
}

// 导演、表演动机、物理光影与声音叙事提示词编译原则参考 tianlaiyinge/cinematic-video-master (MIT License, Copyright (c) 2026 Mason Mosen & tianlaiyinge)。
// 首帧五步与四层画面分工改写吸收自 zenstory-ai/drama-skills (MIT License)。
func compileDramaKeyframePrompt(project model.DramaProject, shot model.DramaShot, assets map[string]model.DramaAsset, refs []dramaRefEntry, repairNotes ...string) string {
	parts := []string{}
	ss := dramaEffectiveShotSize(shot)
	angle := dramaStaticAngle(shot)

	// ① 参考图职责与边界：明确每张图管什么、不管什么，防止串脸或照搬母图站姿。
	if len(refs) > 0 {
		mapping := make([]string, 0, len(refs))
		for i, r := range refs {
			kind := dramaInferRefKind(r, assets)
			role := r.Role
			if role == "" {
				switch kind {
				case "character":
					role = fmt.Sprintf("角色「%s」五官发型与服装参考（只锁外貌服装，不锁姿势构图）", r.Name)
				case "scene":
					role = "场景建筑陈设与左右方位参考（不锁光线与景别）"
				case "prop":
					role = fmt.Sprintf("道具「%s」形状材质参考", r.Name)
				default:
					role = "首帧构图参考"
				}
			}
			mapping = append(mapping, fmt.Sprintf("图片%d：%s", i+1, role))
		}
		parts = append(parts, "参考图职责与使用边界："+strings.Join(mapping, "；")+"。角色参考图只提取五官骨相、发型发色、瞳色与服装配饰，绝不照搬参考图的站姿、白底背景或半身构图；场景参考图只提取建筑结构与陈设左右位置，绝不照搬参考图的景别远近和色温；多张角色参考图各自严格对应同名角色，严禁互相换脸、串衣服或融合长相。")
	}

	// ② 画幅 + 景别切线（防近景拉成全景小人）+ 静态机位高度/朝向（不写运镜过程）。
	parts = append(parts, fmt.Sprintf("画面规格与景别切线：画幅比例 %s；景别为%s——%s。机位高度与拍摄角度：%s（固定静态机位，严禁在图中表现推拉摇移或环绕轨迹）。",
		firstPricingNonEmpty(project.AspectRatio, "9:16"), ss, dramaFramingCutline(ss), angle))

	// ③ 空间前中后景与陈设 + 入画角色胸口朝向/头朝向/视线/四肢 + 道具锁。
	spaceText := "空间层次：按上述景别切线呈现前中后景纵深，特写近景只保留局部背景陈设或虚化光影，不强行把全景房间所有家具塞进背景"
	if scene, ok := assets[shot.SceneAssetID]; ok && !dramaIsCloseShot(shot) {
		if sceneAnchor := dramaAssetVisualAnchor(scene, 150); sceneAnchor != "" {
			spaceText += fmt.Sprintf("；场景空间锚点（%s）：%s，建筑结构与关键陈设方位参考场景图，但时段天气与色温严格服从本镜光影锁定", scene.Name, sceneAnchor)
		} else {
			spaceText += fmt.Sprintf("；所属场景为「%s」，建筑结构与陈设参考场景图，但时段天气与色温严格服从本镜光影锁定", scene.Name)
		}
	} else if scene, ok := assets[shot.SceneAssetID]; ok {
		spaceText += fmt.Sprintf("；所属场景为「%s」，背景局部材质与时代特征与该场景统一即可", scene.Name)
	}
	parts = append(parts, spaceText+"。")
	isVoLine := strings.EqualFold(strings.TrimSpace(shot.DialogueMode), "voiceover") && strings.TrimSpace(shot.Dialogue) != ""
	foreignBan, keepChars := dramaCompileFrameForeignChars(shot, assets)
	if staging := strings.TrimSpace(shot.Staging); staging != "" {
		stCl, _ := dramaDropForeignCharClauses(staging, foreignBan, keepChars)
		if isVoLine || strings.TrimSpace(shot.Dialogue) == "" {
			stCl = dramaCleanVoiceoverVisualText(stCl)
		} else {
			stCl = dramaEnsureOnscreenSpeechLips(stCl, false)
		}
		if stText := truncateDramaClauses(stCl, 200); stText != "" {
			parts = append(parts, "人物站位与相对距离锁定（胸口身体朝向与头部转向分开写；人物之间的实际间距、前后遮挡关系与视角透视严格照此绘制，禁止把隔两三步的人画成相距十几米）："+stText)
		} else {
			parts = append(parts, "人物站位要求：每个入画角色的站位左右顺序、胸口朝向、头部转向、视线落点与双手位置明确且互不重叠遮挡。")
		}
	} else {
		parts = append(parts, "人物站位要求：每个入画角色的站位左右顺序、胸口朝向、头部转向、视线落点与双手位置明确且互不重叠遮挡。")
	}

	if len(shot.CharacterAssetIDs) > 0 {
		chars := []string{}
		for _, cid := range shot.CharacterAssetIDs {
			if c, ok := assets[cid]; ok {
				cAnchor := dramaAssetVisualAnchor(c, 130)
				entry := fmt.Sprintf("「%s」", c.Name)
				refIdx := -1
				for i, r := range refs {
					if dramaInferRefKind(r, assets) == "character" && r.StorageKey == c.ImageStorageKey && c.ImageStorageKey != "" {
						refIdx = i + 1
						break
					}
				}
				if refIdx > 0 {
					entry = fmt.Sprintf("「%s」（严格对应图片%d该角色的定妆母图，完整复刻图片%d里的整套服装版型、内外袍配色、袖口长度与披风/腰带形制，严禁改色、换款或把长袍改成半披风）", c.Name, refIdx, refIdx)
				}
				if cAnchor != "" {
					entry += "，文字补充锁词：" + cAnchor
				}
				if dramaIsGroupAsset(c) {
					if isNonHumanCreatureAsset(c) {
						entry += "（参考兽群毛色、体型与物种特征，本镜兽群数量、阵型与体量比例严格按动作描述画出，不机械照搬母图排布）"
					} else {
						entry += "（母图仅作单名成员的服装制式与装备参考，人物面容各有差异；本镜实际出场人数、阵列与间距严格按动作文字执行）"
					}
				}
				chars = append(chars, entry)
			}
		}
		parts = append(parts, "本帧严格出镜角色名单（只画这些角色及指定数量，五官发型服装以各自定妆母图为准，文字锁词补充细节）："+strings.Join(chars, "；")+"。")
	} else {
		presenceText := shot.KeyframePrompt + " " + shot.VisualPrompt
		hasPeopleInText := containsDramaAny(presenceText, "男子", "女子", "少年", "少女", "老者", "老人", "男人", "女人", "两人", "二人", "众人", "人群", "弟子", "侍卫", "师兄", "师弟", "长老", "壮汉", "老汉", "孩童", "武者", "修士", "猎户", "队人", "士兵")
		if !hasPeopleInText {
			for _, a := range assets {
				if a.Kind == model.DramaAssetKindCharacter && a.Name != "" && dramaSpeakerDepictedInPrompt(a.Name, shot.KeyframePrompt, shot.VisualPrompt) {
					hasPeopleInText = true
					break
				}
			}
		}
		if hasPeopleInText {
			parts = append(parts, "本帧出镜人物：画面描述中涉及的人物与站位以动作文字为准自然绘出，五官服装风格与全剧画风保持统一，不凭空添加无关路人围观。")
		} else {
			parts = append(parts, "本帧出镜角色：无人物出镜（空镜、物件或纯环境画面），严禁添加人物面部、背影或路人。")
		}
	}
	// 口型与人物在场约束：严格区分「说话人真在画面内的内心独白」与「说话人不在画面的画外音」，绝不同一句又写他面部特写又严禁画他。
	if isVoLine && shot.SpeakerAssetID != "" && !slices.Contains(shot.CharacterAssetIDs, shot.SpeakerAssetID) {
		spName := "旁白角色"
		if sp, ok := assets[shot.SpeakerAssetID]; ok && strings.TrimSpace(sp.Name) != "" {
			spName = strings.TrimSpace(sp.Name)
		}
		if spName != "旁白角色" && dramaSpeakerDepictedInPrompt(spName, shot.KeyframePrompt, shot.VisualPrompt) {
			parts = append(parts, fmt.Sprintf("内心独白画面口型约束：画面中「%s」本人按动作与神情表演（非开口说话），全程双唇紧闭、不张嘴、不做说话口型，画面内其余人物也一律闭嘴。", spName))
		} else {
			parts = append(parts, fmt.Sprintf("画外音约束：本镜有「%s」的画外音或内心独白，但此人不在画面内——严禁把%s画进画面，严禁为其添加人物轮廓、倒影或手部特写，画面内人物一律闭嘴不动嘴。", spName, spName))
		}
	} else if isVoLine && shot.SpeakerAssetID != "" && slices.Contains(shot.CharacterAssetIDs, shot.SpeakerAssetID) {
		parts = append(parts, "内心独白口型约束：旁白说话者虽在本镜画面中，但此刻嘴唇自然闭合、绝不开口说话。")
	} else if isVoLine && len(shot.CharacterAssetIDs) > 0 {
		parts = append(parts, "旁白配音画面口型约束：本镜配画外旁白，画面中所有人物全程双唇紧闭、不做说话口型。")
	}
	if len(shot.PropAssetIDs) > 0 {
		props := []string{}
		for _, pid := range shot.PropAssetIDs {
			if p, ok := assets[pid]; ok {
				if pa := dramaAssetVisualAnchor(p, 100); pa != "" {
					props = append(props, fmt.Sprintf("%s（%s）", p.Name, pa))
				} else {
					props = append(props, p.Name)
				}
			}
		}
		if len(props) > 0 {
			parts = append(parts, "本镜绑定关键道具（外观材质严格一致，握持手别与动作描述匹配，不凭空增减）："+strings.Join(props, "；")+"。")
		}
	}

	// ④ 第0秒起幅定格动作与姿态 + 当前场次时段天气光影（前置强压参考图晴天色温）+ 画风材质媒介锁。
	staticDesc := strings.TrimSpace(stripDramaSpeechQuotes(shot.KeyframePrompt))
	if staticDesc == "" {
		staticDesc = firstStaticMoment(shot.VisualPrompt)
	}
	staticDesc, _ = dramaDropForeignCharClauses(staticDesc, foreignBan, keepChars)
	if isVoLine || strings.TrimSpace(shot.Dialogue) == "" {
		staticDesc = dramaCleanVoiceoverVisualText(staticDesc)
	} else {
		staticDesc = dramaEnsureOnscreenSpeechLips(staticDesc, false)
	}
	lighting := strings.TrimSpace(shot.LightingNote)
	if lighting != "" {
		parts = append(parts, "当前场次时段、天气与光线（最高优先，必须覆盖场景参考图的原始天光与季节色温；如场景参考图是晴天烈日绿树，而此处要求黎明薄霜阴天冷光，必须画出薄霜、阴天冷青灰光线、地面冷反光，把背景植被调成低饱和冷绿，不得照搬参考图蓝天白云）："+truncateDramaClauses(lighting, 110))
	}
	parts = append(parts, "第0秒起幅定格动作与姿态（只画这一个瞬间，绝不画动作先后过程）："+cleanDramaStaticStart(staticDesc))
	if perf := strings.TrimSpace(shot.Performance); perf != "" {
		perf, _ = dramaDropForeignCharClauses(perf, foreignBan, keepChars)
		if isVoLine || strings.TrimSpace(shot.Dialogue) == "" {
			perf = dramaCleanVoiceoverVisualText(perf)
		} else {
			perf = dramaEnsureOnscreenSpeechLips(perf, false)
		}
		if perfText := truncateDramaClauses(perf, 100); perfText != "" {
			parts = append(parts, "定格神情与肌肉状态（眉眼嘴角与眼神焦点的静态紧绷感，不写情绪变化过程）："+perfText)
		}
	}
	parts = append(parts, "画风与媒介材质锁定："+dramaKeyframeMediumLock(project)+"。")

	// ⑤ 少量但强硬的排除项。
	parts = append(parts, "硬性排除项：必须是整张连续的一张电影级剧照，只画第0秒这一个定格瞬间；严禁多格漫画、三视图/角色设定板排版、上下或左右分屏、画中画、分镜格边框、箭头标注、任何字幕文字、对白气泡、水印。")
	for _, note := range repairNotes {
		if r := dramaVisualOnlyRepairNote(note); r != "" {
			parts = append(parts, "首帧定向修正（本次重绘必须重点落实以下画面修正，同时保持上述角色长相、服装与画风不变）："+r+"。")
		}
	}
	return strings.Join(parts, "\n")
}

func firstStaticMoment(visualPrompt string) string {
	s := strings.TrimSpace(visualPrompt)
	if s == "" {
		return ""
	}
	// Strip trailing sound cues and truncate to opening moment so static image models don't draw multi-panel sequences
	if idx := strings.Index(s, "环境音"); idx > 15 {
		s = strings.TrimSpace(s[:idx])
	}
	return truncateAgentRunes(s, 180)
}

func dramaVoiceoverRule(shot model.DramaShot) string {
	if slices.Contains(shot.CharacterAssetIDs, shot.SpeakerAssetID) {
		return "旁白者本人在画面中按动作表演，内心独白不动嘴、不对口型。"
	}
	return "旁白者不在本镜出镜名单内，保持画外，不添加人物或对口型。"
}

// dramaCompileFrameForeignChars 给首帧/视频编译器返回不得写入站位、神情与落幅描述的非出镜具名角色集合，
// 避免「本帧只画柳青禾」与「站位：裴玄在右前景」并存把模型提示词撕裂。
func dramaCompileFrameForeignChars(shot model.DramaShot, assets map[string]model.DramaAsset) (map[string]bool, []string) {
	keep := make([]string, 0, len(shot.CharacterAssetIDs))
	for _, cid := range shot.CharacterAssetIDs {
		if c, ok := assets[cid]; ok && strings.TrimSpace(c.Name) != "" {
			keep = append(keep, strings.TrimSpace(c.Name))
		}
	}
	banned := map[string]bool{}
	for cid, a := range assets {
		if a.Kind != model.DramaAssetKindCharacter || slices.Contains(shot.CharacterAssetIDs, cid) || dramaIsGroupAsset(a) {
			continue
		}
		name := strings.TrimSpace(a.Name)
		if len([]rune(name)) < 2 {
			continue
		}
		if cid == shot.SpeakerAssetID && !strings.EqualFold(strings.TrimSpace(shot.DialogueMode), "voiceover") {
			continue
		}
		banned[name] = true
	}
	return banned, keep
}

type dramaVideoPromptOptions struct {
	KeyframeSeparate bool   // 首帧单独走 keyframes 字段（Kling mixed），imgRefs 仅对应 input_reference
	RepairNote       string // 质检/手动返工的画面修正要求（附加而非覆盖原 VisualPrompt）
}

func compileDramaVideoPrompt(project model.DramaProject, shot model.DramaShot, videoModel string, assets map[string]model.DramaAsset, imgRefs []dramaRefEntry, audioRefs []dramaRefEntry, durationSec int, generateAudio bool) string {
	keyframeSeparate := dramaVideoModelFamily(videoModel) == "kling" && shot.KeyframeStorageKey != "" &&
		(len(imgRefs) == 0 || dramaInferRefKind(imgRefs[0], assets) != "keyframe")
	return compileDramaVideoPromptWithOptions(project, shot, videoModel, assets, imgRefs, audioRefs, durationSec, generateAudio, dramaVideoPromptOptions{
		KeyframeSeparate: keyframeSeparate,
	})
}

func dramaJoinBudget(head []string, actionHead, actionBody string, tail []string, maxRunes int) string {
	build := func(act string) string {
		all := append([]string{}, head...)
		if strings.TrimSpace(actionHead) != "" {
			all = append(all, strings.TrimSpace(actionHead))
		}
		if strings.TrimSpace(act) != "" {
			all = append(all, strings.TrimSpace(act))
		}
		all = append(all, tail...)
		nonEmpty := make([]string, 0, len(all))
		for _, p := range all {
			if p = strings.TrimSpace(p); p != "" {
				nonEmpty = append(nonEmpty, p)
			}
		}
		return strings.Join(nonEmpty, "\n")
	}
	if maxRunes <= 0 {
		return strings.NewReplacer("【", "", "】", "").Replace(build(actionBody))
	}
	baseLen := utf8.RuneCountInString(build(""))
	budget := maxRunes - baseLen - 1
	if budget >= 12 && strings.TrimSpace(actionBody) != "" {
		return strings.NewReplacer("【", "", "】", "").Replace(build(truncateDramaClauses(actionBody, budget)))
	}
	return strings.NewReplacer("【", "", "】", "").Replace(build(""))
}

// compileDramaVideoPromptWithOptions 按各视频模型真实上游契约编译提示词：
// - Seedance：@图片N 绑定用途，{角色用中文说：“...”} 台词，禁【】，2.0 限 500 字预算且子句完整收尾，显式无背景音乐。
// - Kling 4.0（Adobe 网关）：小写 @image1..N 对应 input_reference（keyframes 不占编号），四段结构、no internal cuts、no background music、Sequence 不塞硬秒数切点。
// - Muse / Wan / MiniMax / 通用：各自参考标签与台词格式，统一保留旁白闭嘴、TTS 禁人声与时长画幅声明。
func compileDramaVideoPromptWithOptions(project model.DramaProject, shot model.DramaShot, videoModel string, assets map[string]model.DramaAsset, imgRefs []dramaRefEntry, audioRefs []dramaRefEntry, durationSec int, generateAudio bool, opts dramaVideoPromptOptions) string {
	family := dramaVideoModelFamily(videoModel)
	speakerName := ""
	speakerVoiceHint := ""
	if sp, ok := assets[shot.SpeakerAssetID]; ok {
		speakerName = sp.Name
		speakerVoiceHint = strings.TrimSpace(dramaStripSpeedTag(sp.VoiceInstructions))
	} else if shot.DialogueMode != "voiceover" && len(shot.CharacterAssetIDs) > 0 {
		if sp, ok := assets[shot.CharacterAssetIDs[0]]; ok {
			speakerName = sp.Name
			speakerVoiceHint = strings.TrimSpace(dramaStripSpeedTag(sp.VoiceInstructions))
		}
	}
	dialogue := cleanDramaDialogueText(shot.Dialogue)
	isVoiceover := strings.EqualFold(strings.TrimSpace(shot.DialogueMode), "voiceover") ||
		(shot.SpeakerAssetID != "" && !slices.Contains(shot.CharacterAssetIDs, shot.SpeakerAssetID))
	isTTS := strings.EqualFold(firstPricingNonEmpty(shot.AudioMode, project.VoiceMode), "tts")
	speakNative := generateAudio && dialogue != "" && !isTTS
	if isTTS {
		dialogue = ""
	}

	lighting := strings.TrimSpace(shot.LightingNote)
	angle := dramaStaticAngle(shot)
	motion := dramaCameraMotion(shot)
	ss := dramaEffectiveShotSize(shot)
	staging := strings.TrimSpace(shot.Staging)
	perf := strings.TrimSpace(shot.Performance)
	sound := strings.TrimSpace(shot.SoundDesign)
	styleShort := dramaVideoStyleShort(project)
	repair := dramaVisualOnlyRepairNote(opts.RepairNote)

	hasDialogueInShot := strings.TrimSpace(shot.Dialogue) != ""
	vidForeignBan, vidKeepChars := dramaCompileFrameForeignChars(shot, assets)
	hasKF := opts.KeyframeSeparate || slices.ContainsFunc(imgRefs, func(r dramaRefEntry) bool { return dramaInferRefKind(r, assets) == "keyframe" })
	visualBody := stripDramaSpeechQuotes(cleanDramaContinuousVisual(shot.VisualPrompt))
	visualBody, _ = dramaDropForeignCharClauses(visualBody, vidForeignBan, vidKeepChars)
	// TTS 原片不由视频模型发声：唇形描述必须与发声模式一致（画外音闭嘴不动口，出镜贴配音唇形但不发原声）
	if isTTS && isVoiceover {
		visualBody = strings.NewReplacer("唇部自然开合贴合台词", "嘴唇闭合不说话", "嘴唇自然活动", "嘴唇闭合", "唇部自然开合", "嘴唇闭合").Replace(visualBody)
	} else if isTTS && hasDialogueInShot && !isVoiceover {
		visualBody = strings.NewReplacer("嘴唇闭合不说话", "唇部自然开合贴合台词", "全程嘴唇闭合不动口型", "唇部自然开合", "不张嘴不做说话口型", "唇部自然开合").Replace(visualBody)
	}
	if !isVoiceover && hasDialogueInShot {
		visualBody = dramaEnsureOnscreenSpeechLips(visualBody, isTTS)
	}
	visualBody = strings.TrimSpace(visualBody)
	// 道具纯视觉锁词只在本镜画面动作真正提到该道具时补入，避免无关道具尺寸细节串进无关镜头
	for _, id := range shot.PropAssetIDs {
		if prop, ok := assets[id]; ok && strings.TrimSpace(prop.Name) != "" && strings.Contains(visualBody, strings.TrimSpace(prop.Name)) {
			propAnchor := strings.TrimSpace(dramaAssetVisualAnchor(prop, 80))
			if propAnchor != "" && !strings.Contains(visualBody, propAnchor) {
				visualBody = strings.TrimSpace(visualBody + " " + strings.TrimSpace(prop.Name) + "为" + strings.TrimLeft(propAnchor, "，,：: "))
			}
		}
	}
	// 说话人角色自身纯视觉锚点补入（仅在没有参考图直接锁外貌时补一句，避免与参考图抢权重）
	charAnchors := []string{}
	for _, cid := range shot.CharacterAssetIDs {
		if c, ok := assets[cid]; ok {
			hasRef := slices.ContainsFunc(imgRefs, func(ref dramaRefEntry) bool { return ref.StorageKey == c.ImageStorageKey })
			if !hasRef || dramaIsGroupAsset(c) {
				a := dramaAssetVisualAnchor(c, 70)
				if dramaIsGroupAsset(c) {
					if isNonHumanCreatureAsset(c) {
						a += "（参考兽群毛色与物种特征，本镜兽群数量与阵型严格按提示词文字执行）"
					} else {
						a += "（参考群体成员的服装制式与装备风格，人物面容各有差异；本镜人数与站位严格按动作描述执行）"
					}
				}
				if a != "" {
					charAnchors = append(charAnchors, c.Name+"："+a)
				}
			}
		}
	}
	if len(charAnchors) > 0 {
		visualBody = strings.TrimSpace(visualBody + " 外观参考：" + strings.Join(charAnchors, "；"))
	}
	if perf != "" {
		pCl, _ := dramaDropForeignCharClauses(perf, vidForeignBan, vidKeepChars)
		if isVoiceover || !hasDialogueInShot {
			pCl = dramaCleanVoiceoverVisualText(pCl)
		} else {
			pCl = dramaEnsureOnscreenSpeechLips(pCl, false)
		}
		if perfClean := strings.TrimRight(truncateDramaClauses(pCl, 70), "。；;，, "); perfClean != "" {
			visualBody = strings.TrimSpace(visualBody + "。神情细节：" + perfClean)
		}
	}
	if end := strings.TrimSpace(shot.EndState); end != "" {
		eCl, _ := dramaDropForeignCharClauses(end, vidForeignBan, vidKeepChars)
		if isVoiceover || !hasDialogueInShot {
			eCl = dramaCleanVoiceoverVisualText(eCl)
		} else {
			eCl = dramaEnsureOnscreenSpeechLips(eCl, false)
		}
		if endClean := strings.TrimRight(truncateDramaClauses(eCl, 40), "。；;，, "); endClean != "" {
			visualBody = strings.TrimRight(visualBody, "。；; ") + "。收尾落幅在：" + endClean
		}
	}
	// 画外音/内心独白以及无台词纯动作镜，画面描述绝不留「张口说话/开口说道/唇部开合」等张嘴词（防默片张嘴对空气说话）
	if isVoiceover || !hasDialogueInShot {
		visualBody = dramaCleanVoiceoverVisualText(visualBody)
	} else {
		visualBody = dramaEnsureOnscreenSpeechLips(visualBody, isTTS)
	}

	repairLead := ""
	if repair != "" {
		repairLead = "画面重点修正（仅修画面动作与质感，不改变台词内容）：" + strings.TrimRight(repair, "。；; ") + "。"
	}
	if staging != "" {
		stClean, _ := dramaDropForeignCharClauses(staging, vidForeignBan, vidKeepChars)
		stagingClean := strings.TrimRight(truncateDramaClauses(stClean, 90), "。；;，, ")
		if isVoiceover || !hasDialogueInShot {
			stagingClean = dramaCleanVoiceoverVisualText(stagingClean)
		} else {
			stagingClean = dramaEnsureOnscreenSpeechLips(stagingClean, false)
		}
		if stagingClean != "" {
			repairLead += "站位与朝向：" + stagingClean + "。"
		}
	}
	voiceTag := dramaVoiceToneTag(speakerVoiceHint)

	switch family {
	case "seedance":
		maxRunes := 490
		lowerModel := strings.ToLower(videoModel)
		if strings.Contains(lowerModel, "2.5") || strings.Contains(lowerModel, "2.6") {
			maxRunes = 1050
		}
		head := []string{}
		if len(imgRefs) > 0 {
			refParts := make([]string, 0, len(imgRefs))
			for i, r := range imgRefs {
				switch dramaInferRefKind(r, assets) {
				case "keyframe":
					refParts = append(refParts, fmt.Sprintf("@图片%d作为开场首帧画面（锁定起始构图与人物位置）", i+1))
				case "scene":
					refParts = append(refParts, fmt.Sprintf("@图片%d作为场景陈设方位参考（只参考布局不参考光线景别）", i+1))
				case "prop":
					refParts = append(refParts, fmt.Sprintf("@图片%d作为%s道具外观参考", i+1, firstPricingNonEmpty(r.Name, "该")))
				default:
					name := r.Name
					if name == "" || name == "首帧" {
						name = r.Role
					}
					refParts = append(refParts, fmt.Sprintf("@图片%d作为%s的外貌服装参考（只锁外貌服装不锁姿势构图）", i+1, name))
				}
			}
			head = append(head, strings.Join(refParts, "；")+"。")
		}
		if len(audioRefs) > 0 && speakNative {
			head = append(head, fmt.Sprintf("@音频1仅作为%s的音色参考（只借音色质感，不模仿其情绪语速与背景混响）。", firstPricingNonEmpty(speakerName, "说话角色")))
		}
		if lighting != "" {
			head = append(head, "光影锁定："+truncateDramaClauses(lighting, 45))
		}
		head = append(head, fmt.Sprintf("景别与机位：%s，%s；运镜：%s。", ss, angle, motion))
		actionHead := repairLead
		if isVoiceover && speakNative {
			actionHead += dramaVoiceoverRule(shot)
		}
		tail := []string{}
		if speakNative {
			if isVoiceover {
				tail = append(tail, fmt.Sprintf("{%s用中文画外音说：“%s”}", firstPricingNonEmpty(speakerName, "旁白"), dialogue))
			} else {
				tail = append(tail, fmt.Sprintf("{%s用中文说：“%s”}", firstPricingNonEmpty(speakerName, "角色"), dialogue))
			}
			if voiceTag != "" {
				tail = append(tail, strings.TrimRight(voiceTag, "）")+"，仅作说话音色参考）")
			}
			tail = append(tail, "其余出镜人物闭嘴倾听不抢话，环境声与动作音效贴合画面"+dramaSoundSuffix(sound)+"。")
		} else if isTTS {
			tail = append(tail, "原片只保留真实环境声与动作音效"+dramaSoundSuffix(sound)+"，禁止生成任何人声与旁白语音。")
		} else {
			tail = append(tail, "纯动作无对白镜，只保留自然真实的环境声与动作音效"+dramaSoundSuffix(sound)+"。")
		}
		tail = append(tail, "画风："+styleShort+"。")
		tail = append(tail, "全程一镜到底不切镜，人物五官服装与光影稳定，无分屏、无文字水印、无背景音乐、无字幕叠加。")
		return dramaJoinBudget(head, actionHead, visualBody, tail, maxRunes)

	case "kling":
		sections := []string{}
		roles := []string{}
		if opts.KeyframeSeparate {
			roles = append(roles, "- Opening keyframe (first_frame input): strictly keep its exact composition, shot size and starting character poses; do not reframe or zoom out.")
		}
		for i, r := range imgRefs {
			switch dramaInferRefKind(r, assets) {
			case "keyframe":
				roles = append(roles, fmt.Sprintf("- @image%d: exact opening frame image; use its composition and starting character positions strictly.", i+1))
			case "scene":
				roles = append(roles, fmt.Sprintf("- @image%d: locks architecture and left-to-right layout of scene \"%s\" only; ignore its lighting and camera distance.", i+1, firstPricingNonEmpty(r.Name, r.Role)))
			case "prop":
				roles = append(roles, fmt.Sprintf("- @image%d: locks shape, blade/blunt state, material and color of prop \"%s\" only.", i+1, firstPricingNonEmpty(r.Name, r.Role)))
			default:
				name := firstPricingNonEmpty(r.Name, r.Role)
				roles = append(roles, fmt.Sprintf("- @image%d: locks face, hairstyle, hair color and costume of \"%s\"（只锁外貌服装，不参考姿势构图）", i+1, name))
			}
		}
		if len(roles) > 0 {
			sections = append(sections, "[Asset Roles]\n"+strings.Join(roles, "\n"))
		}
		overall := fmt.Sprintf("[Overall Settings]\nOne continuous %d-second shot, no internal cuts（一镜到底不切镜）, in %s aspect ratio. Shot size: %s; camera angle: %s; camera movement: %s. Visual style: %s.",
			durationSec, firstPricingNonEmpty(project.AspectRatio, "9:16"), ss, angle, motion, styleShort)
		if lighting != "" {
			overall += " Locked lighting: " + truncateDramaClauses(lighting, 50) + "."
		}
		overall += " Strict character identity, eye color and costume color consistency. Single full-frame view, no split-screen, no collage, no subtitles, no on-screen text, no background music."
		sections = append(sections, overall)

		seq := cleanDramaContinuousVisual(visualBody)
		if hasKF || opts.KeyframeSeparate {
			seq = "Begin directly from the opening keyframe pose without any jump cut. " + seq
		} else {
			seq = "Begin directly from the described starting staging and pose. " + seq
		}
		if isVoiceover && speakNative {
			seq = dramaVoiceoverRule(shot) + seq
		}
		if repair != "" {
			seq += " Visual correction priority: " + repair + "."
		}
		seq += " All movements progress continuously by cause and effect inside one unbroken take, never switching camera angle mid-shot."
		sections = append(sections, "[Sequence of Events]\n"+seq)

		audioSec := "[Audio]\n"
		switch {
		case speakNative && isVoiceover:
			audioSec += fmt.Sprintf("Off-screen voiceover narration in Chinese by %s%s (characters on screen keep lips closed, no lip movement): \"%s\". Realistic ambient sound and foley, no background music, no BGM, no extra dialogue.", firstPricingNonEmpty(speakerName, "narrator"), voiceTag, dialogue)
		case speakNative:
			startHint := "Starts speaking smoothly after the opening beat and finishes every word clearly without rushing."
			if shot.DialogueStartSec > 0.8 {
				startHint = "Finishes the first gesture briefly then speaks all lines clearly without rushing."
			}
			audioSec += fmt.Sprintf("%s%s speaks naturally in Chinese with accurate lip-sync. %s Lines: \"%s\". Other characters in frame listen silently with lips closed. Realistic ambient sound and foley, no background music, no BGM, no extra speech.", firstPricingNonEmpty(speakerName, "Character"), voiceTag, startHint, dialogue)
		case isTTS && strings.TrimSpace(shot.Dialogue) != "":
			audioSec += "No speech, no human voice, no lip-synced dialogue; only realistic ambient atmosphere and foley matching the action（原片只保留环境声与动作音效）, no background music, no BGM."
		default:
			audioSec += "Natural ambient atmosphere and realistic foley sound effects matching the action. No speech, no narration, no background music, no BGM."
		}
		if sound != "" {
			audioSec += " Foley detail: " + truncateDramaClauses(sound, 40) + "."
		}
		sections = append(sections, strings.TrimRight(audioSec, "。"))
		return strings.NewReplacer("【", "", "】", "").Replace(strings.Join(sections, "\n\n"))

	case "muse":
		head := []string{}
		if hasKF {
			head = append(head, "DIRECTOR_KF_ANCHOR_V1首帧指令：从附带的第 1 张图片（本镜开场首帧）的画面直接开始运动，保持首帧的构图、景别远近、人物位置、姿态与手持道具作为第 0 秒起点，其余附件仅作人物外观与道具细节参考。")
		} else {
			// 网关 Muse 客户端通过 DIRECTOR_REF_ONLY_V1 显式识别「纯参考图、不绑首帧」（即便用户返修备注里写了「首帧」二字也不误判）
			head = append(head, "DIRECTOR_REF_ONLY_V1开场画面搭建说明：参考图仅用于锁定角色长相服装、道具形制与场景空间结构（立绘与设定参考图不是剧情开场画面，严禁照搬其白底背景与站姿构图），请严格按照下文景别、机位、人物站位与动作起势描述搭建剧情第 0 秒开场画面。")
		}
		if len(imgRefs) > 1 {
			refDesc := make([]string, 0, len(imgRefs)-1)
			for i := 1; i < len(imgRefs); i++ {
				r := imgRefs[i]
				role := r.Role
				if r.Kind == "prop" || strings.Contains(role, "道具") {
					role = r.Name + "道具形状材质外观参考"
				}
				refDesc = append(refDesc, fmt.Sprintf("图%d为%s", i+1, role))
			}
			if hasKF {
				head = append(head, "外观参考说明："+strings.Join(refDesc, "，")+"，仅用来锁定人物相貌服装与道具形状，不改变第 1 张首帧图的构图与景别；画面里只出现首帧和动作描述中该出现的人物。")
			} else {
				head = append(head, "外观参考说明："+strings.Join(refDesc, "，")+"，仅用来锁定人物相貌服装与道具形状，不改变上述剧情开场构图与景别；画面里只出现动作描述中该出现的人物。")
			}
		}
		shotSpec := fmt.Sprintf("本镜时长 %d 秒，画幅 %s，景别为%s，拍摄角度%s，全程单一连续镜头一镜到底。", durationSec, firstPricingNonEmpty(project.AspectRatio, "9:16"), ss, angle)
		cleanMotion := cleanDramaCameraMoveText(shot.CameraMove)
		shotSpec += "运镜：" + cleanMotion + "（运镜保持平稳单一，始终跟随同一画面主体）。"
		head = append(head, shotSpec)
		if lighting != "" {
			head = append(head, "时段与光影锁定（全程统一的光源方向、天气与色温，覆盖参考图默认光线）："+strings.TrimRight(lighting, "。；;，,")+"。")
		}
		// 动作分段时间表：无台词镜头演满全片 88%（只在最后留收势呼吸），有台词按语音时长保底
		activeSec := float64(durationSec) * 0.88
		if hasDialogueInShot {
			voiceLen := float64(max(1, dramaHanOnlyCount(shot.Dialogue)))/4.4 + max(0, shot.DialogueStartSec) + 0.35
			// 有台词镜的主动作窗口随实际语音结束点收尾（不再强拉满全片 72% 制造长静止尾）
			activeSec = voiceLen + 0.2
		}
		activeSec = math.Max(1.6, math.Min(float64(durationSec)-0.3, math.Round(activeSec*10)/10))
		if activeSec < float64(durationSec)-0.4 {
			head = append(head, fmt.Sprintf("节奏时间表：0 至 %.1f 秒内干净利落完成下面这段核心动作并收势到位；%.1f 秒至第 %d 秒保持收势姿态，只做自然的呼吸起伏、眼神微光与发丝衣摆随风轻动，动作自然收尾结束。", activeSec, activeSec, durationSec))
		} else {
			head = append(head, "节奏时间表：全程匀速连贯完成核心动作并在末尾收势到位，以自然的呼吸与发丝微动收束。")
		}
		actionHead := repairLead
		if isVoiceover {
			actionHead += dramaVoiceoverRule(shot)
		}
		if isTTS && hasDialogueInShot {
			if isVoiceover {
				actionHead += "画面中所有入画人物全程嘴唇闭合、不张嘴不做说话口型（仅自然呼吸与眼神表情），原片只需干净的环境声与动作音效。"
			} else {
				actionHead += "出镜说话角色的唇部自然开合贴合配音节奏，但原片不发出任何人声语音，只保留干净环境声与动作音效。"
			}
		} else if speakNative {
			actionHead += fmt.Sprintf("在第 %.1f 秒自然开口，语速适中清晰，逐字完整说完。", shot.DialogueStartSec)
		}
		tail := []string{"表演质感：动作一次完成，有起势、发力与惯性收势，重心与落脚真实（腾跃后正常落回地面站稳），衣褶发丝与尘土同步响应。"}
		switch {
		case speakNative && isVoiceover:
			tail = append(tail, fmt.Sprintf("画外音旁白与环境声：以%s%s清晰沉稳的中文画外音旁白说出：“%s”，配合贴合画面的真实环境音与动作拟音。", firstPricingNonEmpty(speakerName, "旁白"), voiceTag, dialogue))
		case speakNative:
			tail = append(tail, fmt.Sprintf("现场对白与声音：由出镜角色%s%s以自然气息与口型说出中文台词：“%s”，画面中其余人物安静倾听；配合贴合场景的环境底噪与动作拟音。", firstPricingNonEmpty(speakerName, "角色"), voiceTag, dialogue))
		case isTTS && hasDialogueInShot:
			tail = append(tail, "现场音效：只保留贴合场景的环境声与动作拟音（风声、脚步、衣料摩擦、器物碰撞），原片不发出任何人声语音（人声由后期配音），无背景音乐。")
		default:
			tail = append(tail, "现场音效：纯动作无对白镜，保留贴合环境的真实底噪、风声与动作拟音，无人声对白，无背景音乐。")
		}
		tail = append(tail, "画风锁定："+styleShort+"。")
		tail = append(tail, "全片保持单幅流畅画面与统一画风笔触，不出现分屏拼格、屏幕文字、水印或自带字幕条，无背景音乐。")
		return dramaJoinBudget(head, actionHead, visualBody, tail, 1100)

	default:
		maxRunes := 1000
		if family == "wan" {
			maxRunes = 900
		}
		head := []string{}
		if len(imgRefs) > 0 {
			refDesc := make([]string, 0, len(imgRefs))
			for i, r := range imgRefs {
				role := r.Role
				if dramaInferRefKind(r, assets) == "keyframe" {
					role = "开场首帧画面（锁定起始构图与人物位置）"
				}
				refDesc = append(refDesc, fmt.Sprintf("图%d（%s）", i+1, role))
			}
			head = append(head, "参考素材："+strings.Join(refDesc, "、")+"，严格保持人物长相服装与场景一致。")
		}
		head = append(head, fmt.Sprintf("本镜为%d秒、画幅%s的一镜到底连续镜头，景别%s，角度%s，运镜%s。", durationSec, firstPricingNonEmpty(project.AspectRatio, "9:16"), ss, angle, motion))
		if lighting != "" {
			head = append(head, "时段光影："+strings.TrimRight(truncateDramaClauses(lighting, 50), "。；;，,")+"。")
		}
		actionHead := repairLead
		if isVoiceover && speakNative {
			actionHead += dramaVoiceoverRule(shot)
		}
		if isTTS && strings.TrimSpace(shot.Dialogue) != "" {
			actionHead += "原片不生成任何人声与旁白，只保留环境声与动作音效。"
		}
		tail := []string{}
		if speakNative {
			if isVoiceover {
				tail = append(tail, fmt.Sprintf("画外音旁白（%s%s用中文说出，画面人物不动嘴）：“%s”。", firstPricingNonEmpty(speakerName, "旁白"), voiceTag, dialogue))
			} else {
				tail = append(tail, fmt.Sprintf("%s%s用普通话说道：“%s”，其余人物闭嘴倾听。", firstPricingNonEmpty(speakerName, "角色"), voiceTag, dialogue))
			}
		}
		tail = append(tail, "自然的环境声与动作音效，无背景音乐。")
		tail = append(tail, "画风："+styleShort+"；全程一镜到底不切镜，人物服装与光影稳定，无分屏、无字幕、无水印。")
		return dramaJoinBudget(head, actionHead, visualBody, tail, maxRunes)
	}
}

func dramaSoundSuffix(sound string) string {
	s := strings.TrimRight(truncateDramaClauses(sound, 35), "。；;，, ")
	if s == "" {
		return ""
	}
	return "（" + s + "）"
}

// dramaVoiceToneTag 按完整子句拼装声线参考提示，绝不把半截形容词或 [speed=] 标签截断进括号。
func dramaVoiceToneTag(hint string) string {
	h := strings.TrimSpace(dramaStripSpeedTag(hint))
	if h == "" {
		return ""
	}
	parts := strings.FieldsFunc(h, func(r rune) bool {
		return r == '，' || r == ',' || r == '；' || r == ';' || r == '。' || r == '、'
	})
	picked := []string{}
	total := 0
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" || containsDramaAny(p, "speed=", "朗读台词") {
			continue
		}
		cost := len([]rune(p)) + 1
		if len(picked) == 0 && len([]rune(p)) > 40 {
			p = strings.TrimRight(string([]rune(p)[:40]), "，,、；;。 ")
			picked = append(picked, p)
			break
		}
		if total+cost > 42 {
			continue
		}
		picked = append(picked, p)
		total += cost
	}
	if len(picked) == 0 {
		return ""
	}
	return "（音色参考：" + strings.Join(picked, "，") + "）"
}

var dramaSpeakerPrefixPattern = regexp.MustCompile(`^\s*[^：:]{1,12}[：:]\s*`)
var dramaSentenceSplitPattern = regexp.MustCompile(`[。！？!?；;\n]+`)

func cleanDramaDialogueText(raw string) string {
	text := strings.TrimSpace(raw)
	if text == "" {
		return ""
	}
	lines := strings.Split(text, "\n")
	cleaned := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(dramaSpeakerPrefixPattern.ReplaceAllString(strings.TrimSpace(line), ""))
		line = strings.Trim(line, `“”"'「」`)
		line = strings.TrimSpace(line)
		if line != "" {
			cleaned = append(cleaned, line)
		}
	}
	var sb strings.Builder
	for i, part := range cleaned {
		if i > 0 {
			prev := cleaned[i-1]
			if !strings.HasSuffix(prev, "。") && !strings.HasSuffix(prev, "！") && !strings.HasSuffix(prev, "？") &&
				!strings.HasSuffix(prev, "!") && !strings.HasSuffix(prev, "?") && !strings.HasSuffix(prev, "…") {
				sb.WriteString("。")
			}
		}
		sb.WriteString(part)
	}
	return sb.String()
}

// 只在台词被识别并对齐后生成正式字幕，不用环境音长度猜测时间。
// 切分原则：标点优先、不腰斩词组、短尾并入邻句、单条字幕控制在 18 字以内（竖屏两行排得下且不与 17 字整句冲突）。
func dramaDialogueLines(dialogue string) []string {
	clean := cleanDramaDialogueText(dialogue)
	rawParts := dramaSentenceSplitPattern.Split(clean, -1)
	clauses := []string{}
	for _, p := range rawParts {
		for _, sub := range strings.FieldsFunc(p, func(r rune) bool { return r == '，' || r == ',' || r == '、' || r == '：' || r == ':' }) {
			sub = strings.TrimSpace(strings.Trim(sub, "，,、。．.！!？?；;：: \t\n"))
			if sub != "" {
				clauses = append(clauses, sub)
			}
		}
	}
	// 先把 <3 字的语气碎片（如「哼」「罢了」外的单双字）并入前一条或后一条，避免短闪字幕
	merged := make([]string, 0, len(clauses))
	for i, c := range clauses {
		if len([]rune(c)) < 3 && len(merged) > 0 {
			merged[len(merged)-1] += c
			continue
		}
		if len([]rune(c)) < 3 && i+1 < len(clauses) {
			clauses[i+1] = c + clauses[i+1]
			continue
		}
		merged = append(merged, c)
	}
	chunks := []string{}
	for _, c := range merged {
		runes := []rune(c)
		for len(runes) > 18 {
			// 优先在助词/连词之后、且位于 [5, len-4] 的切点断句
			cut := 0
			lo, hi := 5, min(14, len(runes)-4)
			bestDist := 999
			for i := lo; i <= hi; i++ {
				r := runes[i]
				if r == '，' || r == '、' || r == ' ' || strings.ContainsRune("了着过的就也都并可但而却又才再", runes[i-1]) {
					if next := i; next+1 < len(runes) {
						d := absInt(next - len(runes)/2)
						if d < bestDist {
							bestDist, cut = d, next
						}
					}
				}
			}
			if cut <= 0 {
				cut = min(14, len(runes)/2)
			}
			part := strings.TrimSpace(strings.TrimRight(string(runes[:cut]), "，,、；;：: "))
			if part != "" {
				chunks = append(chunks, part)
			}
			runes = []rune(strings.TrimLeft(string(runes[cut:]), "，,、；;：: "))
		}
		if len(runes) > 0 {
			last := strings.TrimSpace(string(runes))
			if len([]rune(last)) < 3 && len(chunks) > 0 && len([]rune(chunks[len(chunks)-1]+last)) <= 18 {
				chunks[len(chunks)-1] += last
			} else {
				chunks = append(chunks, last)
			}
		}
	}
	return chunks
}

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
