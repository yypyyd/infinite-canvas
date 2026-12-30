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
		if id != "" && !seen[id] {
			seen[id] = true
			candidates = append(candidates, id)
		}
	}
	add(preferredText)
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
	textModel := firstPricingNonEmpty(strings.TrimSpace(project.TextModel), strings.TrimSpace(prefAI["textModel"]), firstPublic("text"), FirstEnabledUserProviderModel(user.ID, "text"))
	visionModel, visionFallback := resolveDramaVisionModels(user.ID, textModel, settings)
	res := resolvedDramaModels{
		TextModel:           textModel,
		VisionModel:         visionModel,
		VisionFallbackModel: visionFallback,
		ImageModel:          firstPricingNonEmpty(strings.TrimSpace(project.ImageModel), strings.TrimSpace(prefAI["imageModel"]), strings.TrimSpace(prefAI["model"]), firstPublic("image")),
		VideoModel:          firstPricingNonEmpty(strings.TrimSpace(project.VideoModel), strings.TrimSpace(prefAI["videoModel"]), firstPublic("video")),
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
			return len(settings.ModelChannel.AvailableModels) > 0 && slices.Contains(settings.ModelChannel.AvailableModels, id)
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
	text := strings.ToLower(asset.Name + " " + asset.Description + " " + asset.LockPrompt)
	if containsAny(text, "化形", "人形", "少女", "少年", "青年", "老者", "老头", "长老", "叔父", "猎户", "剑客", "弟子", "修士") && !containsAny(text, "四足", "绝不拟人", "非人", "坐骑", "战宠") {
		return false
	}
	return containsAny(text, "四足", "绝不拟人", "非人", "野猪", "坐骑", "战宠", "灵兽", "妖兽", "凶彘", "恶狼", "狼王", "猛虎", "巨龙", "异兽", "妖王真身", "黑狗", "老黄狗", "骏马")
}

func compileDramaAssetImagePrompt(project model.DramaProject, asset model.DramaAsset) string {
	medium := dramaKeyframeMediumLock(project)
	lock := strings.TrimSpace(firstPricingNonEmpty(asset.LockPrompt, asset.Description, asset.Name))
	switch asset.Kind {
	case model.DramaAssetKindCharacter:
		if isNonHumanCreatureAsset(asset) {
			return strings.TrimSpace(fmt.Sprintf(
				"自然动物/灵兽定妆母图（单体单幅、唯一完整视角），生物：%s。外观特征锁定：%s。构图：从头顶到四肢爪部的完整侧正面站姿，四足自然着地、毛发斑纹/獠牙/角/伤疤形状与毛色固有色锁死；低饱和纯色干净背景，均匀自然光。严禁拟人化、严禁直立行走、严禁穿戴人类衣物铠甲或配饰，严禁多格多角度并排设定板。画风与材质：%s。画面干净，无任何文字、标签、编号、箭头、边框或水印。",
				asset.Name, lock, medium,
			))
		}
		return strings.TrimSpace(fmt.Sprintf(
			"角色视觉定妆母图（单人单幅、唯一视角、绝不拼接多视图），人物：%s。外貌与服装锁定：%s。构图：正面微侧约15度、目光平视镜头，从头顶到鞋底的全身清晰站姿（双手自然垂放不遮挡服装剪裁），人物居中约占画面高度85%%；严格锁死脸型骨点、五官比例、瞳色与瞳孔高光形状、发型外轮廓与发缝层次、发色固有色、服装领口衣褶结构与材质纹理、固定配饰位置。布光：柔和前侧主光加微弱补光，面部明暗交界干净清晰，轮廓光利落。背景：低饱和纯色无缝背景，无杂物。画风与材质媒介：%s。严禁三视图/四视图设定板、严禁正侧背并排、严禁表情差分九宫格或多格分栏、严禁第二张脸或分身双胞胎、严禁画外文字标签编号箭头尺寸线、严禁边框水印。",
			asset.Name, lock, medium,
		))
	case model.DramaAssetKindScene:
		return strings.TrimSpace(fmt.Sprintf(
			"影视场景空间锚点空镜（纯空镜无人），场景：%s。环境与建筑结构锁定：%s。机位与布局：固定广角平视全景机位，严格呈现画面**从左到右**的固定陈设顺序与相对方位（明确左侧前景/左墙陈设、中央主体建筑或门窗结构、右侧陈设与远景出口位置，后续所有分镜引用本场景时保持同一左右顺序，镜像反转除外须由机位说明），前景遮挡物、中景主体空间与远景纵深层次清楚，主走位通道一目了然。光线：中性自然天光色温平光（不锁死黄昏或深夜色温，方便分镜按场次 lightingNote 重新布光），保留材质纹理与地面反射特征。画风与材质媒介：%s。画面中严禁出现任何人物、人脸、背影或人影，严禁多格拼接、平面俯视图或轴测图、文字标注与水印。",
			asset.Name, lock, medium,
		))
	default:
		return strings.TrimSpace(fmt.Sprintf(
			"核心影视道具设定图（单件单幅、不并排多角度），道具：%s。细节锁定：%s。构图：45度微俯视单件完整特写居中，外轮廓剪影与结构比例清晰，锁死材质属性（金属/木质/布料/玉石）、表面磨损与纹样、颜色固有色与高光反射特征；中性柔和光、纯色干净背景，严禁出现手持的人手或人物半身。画风与材质媒介：%s。画面干净，无多格拼贴、无文字标签尺寸线与水印。",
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
	// 多人镜先保留主体和场景，旁观角色不能挤掉场景图。角色列表由导演按主次排序。
	characters := shot.CharacterAssetIDs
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
	for _, cid := range shot.CharacterAssetIDs[len(characters):] {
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
	if scene, ok := assets[shot.SceneAssetID]; ok && strings.TrimSpace(scene.LockPrompt) != "" && !dramaIsCloseShot(shot) {
		spaceText += fmt.Sprintf("；场景空间锚点（%s）：%s，保持陈设左右相对方位与参考图一致", scene.Name, truncateAgentRunes(scene.LockPrompt, 110))
	} else if scene, ok := assets[shot.SceneAssetID]; ok {
		spaceText += fmt.Sprintf("；所属场景为「%s」，背景局部材质与时代特征与该场景统一即可", scene.Name)
	}
	parts = append(parts, spaceText+"。")
	if staging := strings.TrimSpace(shot.Staging); staging != "" {
		parts = append(parts, "人物站位与朝向锁定（胸口身体朝向与头部转向分开严格执行，写明视线落点）："+truncateDramaClauses(staging, 180))
	} else {
		parts = append(parts, "人物站位要求：每个入画角色的站位左右顺序、胸口朝向、头部转向、视线落点与双手位置明确且互不重叠遮挡。")
	}

	if len(shot.CharacterAssetIDs) > 0 {
		chars := []string{}
		for _, cid := range shot.CharacterAssetIDs {
			if c, ok := assets[cid]; ok {
				chars = append(chars, fmt.Sprintf("「%s」：%s", c.Name, truncateAgentRunes(dramaAssetRoleText(c), 130)))
			}
		}
		parts = append(parts, "本帧严格出镜角色名单（只画这些人，外貌服装以定妆母图与此锁词双重锁定）："+strings.Join(chars, "；")+"。")
	} else {
		parts = append(parts, "本帧出镜角色：无人物出镜（空镜、物件或纯环境画面），严禁添加人物面部、背影或路人。")
	}
	// 画外音人物防闯入：旁白者不在 CharacterAssetIDs 时显式排除。
	if shot.SpeakerAssetID != "" && !slices.Contains(shot.CharacterAssetIDs, shot.SpeakerAssetID) {
		spName := "旁白角色"
		if sp, ok := assets[shot.SpeakerAssetID]; ok {
			spName = sp.Name
		}
		parts = append(parts, fmt.Sprintf("画外音约束：本镜有「%s」的画外音或内心独白，但此人不在画面内——严禁把%s画进画面，严禁为其添加人物轮廓、倒影或手部特写，画面内人物一律闭嘴不动嘴。", spName, spName))
	} else if slices.Contains(shot.CharacterAssetIDs, shot.SpeakerAssetID) && shot.DialogueMode == "voiceover" {
		parts = append(parts, "内心独白口型约束：旁白说话者虽在本镜画面中，但此刻嘴唇自然闭合、绝不开口说话。")
	}
	if len(shot.PropAssetIDs) > 0 {
		props := []string{}
		for _, pid := range shot.PropAssetIDs {
			if p, ok := assets[pid]; ok {
				props = append(props, fmt.Sprintf("%s（%s）", p.Name, truncateAgentRunes(dramaAssetRoleText(p), 60)))
			}
		}
		if len(props) > 0 {
			parts = append(parts, "本镜绑定关键道具（外观材质严格一致，握持手别与动作描述匹配，不凭空增减）："+strings.Join(props, "；")+"。")
		}
	}

	// ④ 定格肌肉神态（静态、无过程词）+ 主光来向 + 画风材质媒介锁。
	staticDesc := strings.TrimSpace(shot.KeyframePrompt)
	if staticDesc == "" {
		staticDesc = firstStaticMoment(shot.VisualPrompt)
	}
	parts = append(parts, "第0秒起幅定格动作与姿态（只画这一个瞬间，绝不画动作先后过程）："+cleanDramaStaticStart(staticDesc))
	if perf := strings.TrimSpace(shot.Performance); perf != "" {
		parts = append(parts, "定格神情与肌肉状态（眉眼嘴角与眼神焦点的静态紧绷感，不写情绪变化过程）："+truncateDramaClauses(perf, 100))
	}
	lighting := strings.TrimSpace(shot.LightingNote)
	if lighting != "" {
		parts = append(parts, "当前场次主光方向与时段物理光影（强制覆盖参考图默认光线，但绝不改变人物发色瞳色与服装固有色）："+truncateDramaClauses(lighting, 80))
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
		speakerVoiceHint = strings.TrimSpace(sp.VoiceInstructions)
	} else if shot.DialogueMode != "voiceover" && len(shot.CharacterAssetIDs) > 0 {
		if sp, ok := assets[shot.CharacterAssetIDs[0]]; ok {
			speakerName = sp.Name
			speakerVoiceHint = strings.TrimSpace(sp.VoiceInstructions)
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

	visualBody := cleanDramaContinuousVisual(shot.VisualPrompt)
	for _, id := range shot.PropAssetIDs {
		if prop, ok := assets[id]; ok && !slices.ContainsFunc(imgRefs, func(ref dramaRefEntry) bool { return ref.StorageKey == prop.ImageStorageKey }) {
			visualBody = strings.TrimSpace(visualBody + " " + prop.Name + "外观：" + truncateAgentRunes(dramaAssetRoleText(prop), 60))
		}
	}
	if perf != "" {
		visualBody = strings.TrimSpace(visualBody + " 神情细节：" + truncateDramaClauses(perf, 70))
	}
	if end := strings.TrimSpace(shot.EndState); end != "" {
		visualBody = strings.TrimSpace(visualBody + " 收尾落幅在：" + end)
	}

	repairLead := ""
	if repair != "" {
		repairLead = "画面重点修正（仅修画面动作与质感，不改变台词内容）：" + repair + "。"
	}
	if staging != "" {
		repairLead += "站位与朝向：" + truncateDramaClauses(staging, 90) + "。"
	}
	voiceTag := ""
	if speakerVoiceHint != "" {
		voiceTag = "（声线锁定：" + truncateAgentRunes(speakerVoiceHint, 36) + "）"
	}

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
			tail = append(tail, "其余出镜人物闭嘴倾听不抢话，环境声与动作音效贴合画面"+dramaSoundSuffix(sound)+"。")
		} else if isTTS {
			tail = append(tail, "原片只保留真实环境声与动作音效"+dramaSoundSuffix(sound)+"，禁止生成任何人声、旁白与口型发声。")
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
				roles = append(roles, fmt.Sprintf("- @image%d: locks shape, material and color of prop \"%s\" only.", i+1, firstPricingNonEmpty(r.Name, r.Role)))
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
		seq = "Begin directly from the opening keyframe pose without any jump cut. " + seq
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
		if len(imgRefs) > 0 {
			refDesc := make([]string, 0, len(imgRefs))
			for i, r := range imgRefs {
				refDesc = append(refDesc, fmt.Sprintf("图%d为%s", i+1, r.Role))
			}
			head = append(head, "参考图约束："+strings.Join(refDesc, "，")+"，严格保持人物相貌服装与场景结构一致，绝不把未出镜角色画入画面。")
		}
		shotSpec := fmt.Sprintf("本镜时长 %d 秒，画幅 %s，景别为%s，机位%s，全程单一连续镜头不切镜。", durationSec, firstPricingNonEmpty(project.AspectRatio, "9:16"), ss, angle)
		if c := strings.TrimSpace(shot.CameraMove); c != "" {
			shotSpec += "运镜：" + c + "。"
		} else {
			shotSpec += "运镜：" + motion + "。"
		}
		head = append(head, shotSpec)
		if lighting != "" {
			head = append(head, "时段与光影锁定（全程严格统一，不得跳变昼夜色温）："+lighting+"。")
		}
		actionHead := repairLead
		if isVoiceover {
			actionHead += dramaVoiceoverRule(shot)
		}
		if isTTS && strings.TrimSpace(shot.Dialogue) != "" {
			actionHead += "对白另轨制作，原片只保留拟音与环境声，禁止生成人声台词。"
		} else if speakNative {
			actionHead += fmt.Sprintf("在第 %.1f 秒开始说话，逐字说完，不得漏句或在结尾截断。", shot.DialogueStartSec)
		}
		tail := []string{"表演与物理质感：动作有起势预备、发力与惯性缓冲，衣褶发丝同步响应，空间站位稳定不瞬移。"}
		switch {
		case speakNative && isVoiceover:
			tail = append(tail, fmt.Sprintf("画外音旁白与环境声：以%s%s清晰沉稳的中文画外音旁白说出：“%s”，并融合贴合画面的真实环境音与动作拟音。", firstPricingNonEmpty(speakerName, "旁白"), voiceTag, dialogue))
		case speakNative:
			tail = append(tail, fmt.Sprintf("现场对白与声音：仅由出镜角色%s%s以自然气息与口型说出中文台词：“%s”，画面中其余人物闭嘴倾听不抢话；同时融合贴合场景的环境底噪与动作拟音。", firstPricingNonEmpty(speakerName, "角色"), voiceTag, dialogue))
		case isTTS && strings.TrimSpace(shot.Dialogue) != "":
			tail = append(tail, "现场音效：只保留贴合场景的真实环境声与动作拟音，不生成任何人声说话或旁白，无背景音乐。")
		default:
			tail = append(tail, "现场音效：纯动作无对白镜，仅保留贴合环境的真实底噪、风声、呼吸与动作拟音，不加旁白、无背景音乐。")
		}
		tail = append(tail, "画风锁定："+styleShort+"。")
		tail = append(tail, "单幅全屏流畅电影画面，无分屏、无文字、无水印、无自带字幕条、无背景音乐。")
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
		head = append(head, fmt.Sprintf("本镜为%d秒、画幅%s的一镜到底连续镜头，景别%s，机位%s，运镜%s。", durationSec, firstPricingNonEmpty(project.AspectRatio, "9:16"), ss, angle, motion))
		if lighting != "" {
			head = append(head, "时段光影："+truncateDramaClauses(lighting, 50)+"。")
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
	if strings.TrimSpace(sound) == "" {
		return ""
	}
	return "（" + truncateDramaClauses(sound, 35) + "）"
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
func dramaDialogueLines(dialogue string) []string {
	clean := cleanDramaDialogueText(dialogue)
	rawParts := dramaSentenceSplitPattern.Split(clean, -1)
	chunks := make([]string, 0, len(rawParts))
	for _, p := range rawParts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		runes := []rune(p)
		for len(runes) > 8 {
			cut := 0
			for i := min(15, len(runes)-5); i >= 4; i-- {
				if runes[i] == '，' || runes[i] == ',' || runes[i] == '、' || runes[i] == ' ' {
					cut = i
					break
				}
			}
			if cut == 0 {
				if len(runes) <= 22 {
					break
				}
				cut = min(16, len(runes)/2)
			}
			part := strings.TrimSpace(strings.TrimRight(string(runes[:cut]), "，,、 "))
			if part != "" {
				chunks = append(chunks, part)
			}
			runes = []rune(strings.TrimLeft(string(runes[cut:]), "，,、 "))
		}
		if len(runes) > 0 {
			chunks = append(chunks, strings.TrimSpace(string(runes)))
		}
	}
	return chunks
}
