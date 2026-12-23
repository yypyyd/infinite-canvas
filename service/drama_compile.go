package service

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/yypyyd/infinite-canvas/model"
)

var dramaStylePresets = []model.DramaStylePreset{
	{
		Key:         "guoman",
		Name:        "国漫燃系",
		Description: "高精度 3D/2.5D 国漫质感，锐利轮廓光与电影级氛围，适合玄幻、都市逆袭、爽文短剧",
		StylePrompt: "高精度国漫番剧质感，细腻面部光影与发丝细节，电影级冷暖对比打光，强情绪特写张力，色彩通透干净，无文字水印",
	},
	{
		Key:         "anime",
		Name:        "日系赛璐璐",
		Description: "新海诚/现代剧场版动画画风，通透光感与精致手绘线条，适合青春、恋爱、校园、悬疑",
		StylePrompt: "剧场版日系赛璐璐动画风格，清晰细腻线稿，通透体积光与电影色温，背景层次丰富，人物五官稳定干净，无文字水印",
	},
	{
		Key:         "cinematic",
		Name:        "电影写实短剧",
		Description: "实拍影视级质感，35mm 镜头景深与自然肤质，适合现代都市、悬疑反转、霸总短剧",
		StylePrompt: "电影实拍写实短剧质感，35mm 电影镜头浅景深，自然皮肤质感与真实织物纹理，专业戏剧布光，胶片级调色，无文字水印",
	},
	{
		Key:         "3d",
		Name:        "3D 电影动画",
		Description: "虚幻引擎/皮克斯级三维渲染质感，材质与光影表现极强，适合奇幻、科幻、冒险题材",
		StylePrompt: "次世代 3D 动画电影渲染风格，柔和次表面散射肤质，精细服装材质与全局光追踪氛围，电影感构图，无文字水印",
	},
	{
		Key:         "ink",
		Name:        "古风水墨仙侠",
		Description: "东方写意美学融合细腻工笔人物，云雾留白与鎏金光效，适合古言、修仙、武侠",
		StylePrompt: "东方新国风仙侠美学，精致工笔人物结合水墨云雾意境，衣袂飘逸，鎏金与青黛电影光影，大气唯美，无文字水印",
	},
	{
		Key:         "cyberpunk",
		Name:        "赛博霓虹科幻",
		Description: "霓虹雨夜、高对比光晕与金属质感，适合末世、机甲、悬疑科幻、未来都市",
		StylePrompt: "高概念赛博朋克科幻动画风格，潮湿反光街道与紫青霓虹轮廓光，精密机械与未来服饰细节，电影宽银幕张力，无文字水印",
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
	style := strings.TrimSpace(project.StylePrompt)
	lock := strings.TrimSpace(firstPricingNonEmpty(asset.LockPrompt, asset.Description, asset.Name))
	switch asset.Kind {
	case model.DramaAssetKindCharacter:
		if isNonHumanCreatureAsset(asset) {
			return strings.TrimSpace(fmt.Sprintf(
				"自然动物/灵兽视觉设定图，生物：%s。外观特征锁定：%s。构图：纯色简洁中性背景，真实四足自然动物完整侧正面全身姿态，毛发、獠牙、体型与伤疤纹理清晰；严禁拟人化、严禁直立行走、严禁穿戴人类衣物铠甲或配饰。画风：%s。画面干净，禁止出现任何文字、标签、编号、边框或水印。",
				asset.Name, lock, style,
			))
		}
		return strings.TrimSpace(fmt.Sprintf(
			"角色视觉定妆设定图，人物：%s。外貌与服装锁定：%s。构图：纯色简洁柔和背景，正面半身至全身清晰人像，五官端正、服装结构与配饰清晰完整，自然均匀布光，便于后续影视分镜多角度保持角色一致。画风：%s。画面干净，禁止出现任何文字、标签、编号、边框或水印。",
			asset.Name, lock, style,
		))
	case model.DramaAssetKindScene:
		return strings.TrimSpace(fmt.Sprintf(
			"影视级场景空镜锚点图，场景：%s。环境与建筑结构锁定：%s。构图：开阔清晰的空间结构、建筑/陈设布局与景深层次，中性自然天光（便于不同分镜按时段调整冷暖光影），画面中不出现无关主角人物。画风：%s。画面干净，禁止出现文字、边框或水印。",
			asset.Name, lock, style,
		))
	default:
		return strings.TrimSpace(fmt.Sprintf(
			"核心影视道具设定图，道具：%s。细节锁定：%s。构图：简洁中性背景，道具主体居中、材质纹理和造型清晰可辨。画风：%s。画面干净，无文字水印。",
			asset.Name, lock, style,
		))
	}
}

type dramaRefEntry struct {
	StorageKey string
	Role       string
	Name       string
}

func collectDramaShotImageRefs(shot model.DramaShot, assets map[string]model.DramaAsset, includeKeyframe bool, maxImages int) []dramaRefEntry {
	if maxImages <= 0 {
		return nil
	}
	refs := make([]dramaRefEntry, 0, maxImages)
	seen := map[string]bool{}
	add := func(storageKey, role, name string) {
		key := strings.TrimSpace(storageKey)
		if key == "" || seen[key] || len(refs) >= maxImages {
			return
		}
		seen[key] = true
		refs = append(refs, dramaRefEntry{StorageKey: key, Role: role, Name: name})
	}
	if includeKeyframe && shot.KeyframeStorageKey != "" {
		role := "开场首帧构图与动作起点"
		if shot.ContinueFromPrev {
			role = "接续上一镜头的真实尾帧动作起点"
		}
		add(shot.KeyframeStorageKey, role, "首帧")
	}
	// 多人镜先保留主体和场景，旁观角色不能挤掉场景图。角色列表由导演按主次排序。
	characters := shot.CharacterAssetIDs
	if includeKeyframe && len(characters) > 2 {
		characters = characters[:2]
	}
	for _, cid := range characters {
		if a, ok := assets[cid]; ok && a.ImageStorageKey != "" {
			add(a.ImageStorageKey, fmt.Sprintf("角色「%s」的人物脸部、发型与服装定妆参考", a.Name), a.Name)
		}
	}
	// Scene mother sheet to lock background architecture
	if a, ok := assets[shot.SceneAssetID]; ok && a.ImageStorageKey != "" {
		add(a.ImageStorageKey, fmt.Sprintf("场景「%s」的空间结构与光影氛围参考", a.Name), a.Name)
	}
	// Props if budget permits
	for _, pid := range shot.PropAssetIDs {
		if a, ok := assets[pid]; ok && a.ImageStorageKey != "" {
			add(a.ImageStorageKey, fmt.Sprintf("道具「%s」外观参考", a.Name), a.Name)
		}
	}
	for _, cid := range shot.CharacterAssetIDs[len(characters):] {
		if a, ok := assets[cid]; ok {
			add(a.ImageStorageKey, fmt.Sprintf("角色「%s」外观参考", a.Name), a.Name)
		}
	}
	return refs
}

// 导演、表演动机、物理光影与声音叙事提示词编译原则参考 tianlaiyinge/cinematic-video-master (MIT License, Copyright (c) 2026 Mason Mosen & tianlaiyinge)。
func compileDramaKeyframePrompt(project model.DramaProject, shot model.DramaShot, assets map[string]model.DramaAsset, refs []dramaRefEntry) string {
	parts := []string{}
	if len(refs) > 0 {
		mapping := make([]string, 0, len(refs))
		for i, r := range refs {
			mapping = append(mapping, fmt.Sprintf("图片%d为%s", i+1, r.Role))
		}
		parts = append(parts, "参考图映射："+strings.Join(mapping, "；")+"。严格保持参考人物的五官发型服装以及场景建筑结构一致。")
	}
	if scene, ok := assets[shot.SceneAssetID]; ok {
		parts = append(parts, fmt.Sprintf("场景空间：%s（%s）", scene.Name, firstPricingNonEmpty(scene.LockPrompt, scene.Description)))
	}
	if lighting := strings.TrimSpace(shot.LightingNote); lighting != "" {
		parts = append(parts, "当前场次时段与物理光影（强制覆盖场景参考图默认光线）："+lighting)
	}
	if len(shot.CharacterAssetIDs) > 0 {
		chars := []string{}
		for _, cid := range shot.CharacterAssetIDs {
			if c, ok := assets[cid]; ok {
				chars = append(chars, fmt.Sprintf("%s（%s）", c.Name, firstPricingNonEmpty(c.LockPrompt, c.Description)))
			}
		}
		if len(chars) > 0 {
			parts = append(parts, "本帧出镜角色："+strings.Join(chars, "；"))
		}
	} else {
		parts = append(parts, "本帧出镜角色：无人类主角出镜，只呈现画面主体（环境或动物/物件）。")
	}
	// Prefer dedicated static single-frame keyframePrompt so multi-beat camera pans never cause 3-panel comic grids!
	staticDesc := strings.TrimSpace(shot.KeyframePrompt)
	if staticDesc == "" {
		staticDesc = firstStaticMoment(shot.VisualPrompt)
	}
	parts = append(parts, "单幅静态首帧画面（定格在 t=0 起幅瞬间，仅限单一机位与单一景别）："+staticDesc)
	if strings.TrimSpace(project.StylePrompt) != "" {
		parts = append(parts, "画风锁定："+strings.TrimSpace(project.StylePrompt))
	}
	parts = append(parts, "硬性构图约束：必须是整张连续的单一电影剧照画面，只画这一个定格瞬间，严禁多格漫画、严禁上下分屏/左右分屏/画中画、严禁任何边框、字幕、对白气泡或文字水印。")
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

func compileDramaVideoPrompt(project model.DramaProject, shot model.DramaShot, videoModel string, assets map[string]model.DramaAsset, imgRefs []dramaRefEntry, audioRefs []dramaRefEntry, durationSec int, generateAudio bool) string {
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
	camera := strings.TrimSpace(shot.CameraMove)
	lighting := strings.TrimSpace(shot.LightingNote)
	visual := strings.TrimSpace(shot.VisualPrompt)
	if shot.EndState != "" {
		visual += " 收尾定格：" + shot.EndState
	}
	for _, id := range shot.PropAssetIDs {
		if prop, ok := assets[id]; ok && !slices.ContainsFunc(imgRefs, func(ref dramaRefEntry) bool { return ref.StorageKey == prop.ImageStorageKey }) {
			visual += " " + prop.Name + "外观：" + truncateAgentRunes(firstPricingNonEmpty(prop.LockPrompt, prop.Description), 70)
		}
	}
	if isVoiceover {
		visual = dramaVoiceoverRule(shot) + visual
	}
	if firstPricingNonEmpty(shot.AudioMode, project.VoiceMode) == "tts" && dialogue != "" {
		visual = "对白另轨制作，原片只保留拟音与环境声，禁止生成人声台词。" + visual
		dialogue = ""
	} else if generateAudio && dialogue != "" {
		visual = fmt.Sprintf("在第 %.1f 秒开始说话，逐字说完，不得漏句或在结尾截断。", shot.DialogueStartSec) + visual
	}
	style := strings.TrimSpace(project.StylePrompt)

	voiceTag := ""
	if speakerVoiceHint != "" {
		voiceTag = "（声线锁定：" + truncateAgentRunes(speakerVoiceHint, 40) + "）"
	}

	switch family {
	case "seedance":
		lines := []string{}
		if len(imgRefs) > 0 {
			refParts := make([]string, 0, len(imgRefs))
			for i, r := range imgRefs {
				refParts = append(refParts, fmt.Sprintf("@图片%d作为%s", i+1, r.Role))
			}
			lines = append(lines, strings.Join(refParts, "，")+"。")
		}
		if len(audioRefs) > 0 {
			lines = append(lines, fmt.Sprintf("角色说话音色严格参考@音频1（%s）。", audioRefs[0].Name))
		}
		if lighting != "" {
			lines = append(lines, "统一时段光影："+truncateAgentRunes(lighting, 55)+"。")
		}
		action := visual
		if camera != "" && !strings.Contains(action, camera) {
			action = camera + "，" + action
		}
		if generateAudio && dialogue != "" {
			if isVoiceover {
				who := firstPricingNonEmpty(speakerName, "主角")
				lines = append(lines, fmt.Sprintf("{%s%s画外音旁白用中文说（画面中人物不张嘴）：“%s”}", who, voiceTag, dialogue))
			} else if speakerName != "" {
				lines = append(lines, fmt.Sprintf("{%s%s用中文说：“%s”，画面中其余人物闭嘴倾听}", speakerName, voiceTag, dialogue))
			} else {
				lines = append(lines, fmt.Sprintf("{角色用中文说：“%s”}", dialogue))
			}
		}
		// 保住受长度限制的模型中的完整台词，避免先截掉最后半句。
		lines = append(lines, action)
		if style != "" {
			lines = append(lines, "整体画风保持"+truncateAgentRunes(style, 60)+"。")
		}
		lines = append(lines, "单一连续镜头、人物服装与空间光线严格稳定，画面干净无分屏、无字幕叠加、无水印。")
		return truncateAgentRunes(strings.Join(lines, ""), 490)

	case "kling":
		sections := []string{}
		if len(imgRefs) > 0 {
			roles := make([]string, 0, len(imgRefs))
			for i, r := range imgRefs {
				roles = append(roles, fmt.Sprintf("- @Image%d: %s.", i+1, r.Role))
			}
			sections = append(sections, "[Asset Roles]\n"+strings.Join(roles, "\n"))
		}
		overall := fmt.Sprintf("[Overall Settings]\nOne continuous %d-second cinematic shot in %s aspect ratio.", durationSec, firstPricingNonEmpty(project.AspectRatio, "9:16"))
		if lighting != "" {
			overall += " Locked lighting & atmosphere: " + lighting + "."
		}
		if camera != "" {
			overall += " Camera movement: " + camera + "."
		}
		if style != "" {
			overall += " Visual style: " + style + "."
		}
		overall += " Grounded physical motion with natural anticipation and follow-through, strict character face, hair, costume, and scene architecture consistency. Single full-frame image, no split-screen, no subtitles, no on-screen text, no watermark."
		sections = append(sections, overall)
		sections = append(sections, fmt.Sprintf("[Sequence of Events]\n0–%ds: %s", durationSec, visual))
		if generateAudio && dialogue != "" {
			speaker := firstPricingNonEmpty(speakerName, "The narrator")
			if isVoiceover {
				sections = append(sections, fmt.Sprintf("[Audio]\nOff-screen voiceover narration in Chinese by %s%s (characters on screen keep lips closed, no lip movement): \"%s\". Realistic ambient atmosphere and foley matching the action.", speaker, voiceTag, dialogue))
			} else {
				sections = append(sections, fmt.Sprintf("[Audio]\n%s%s speaks naturally in Chinese with synced lip movement: \"%s\". Realistic ambient sound and foley matching the action. Other characters in frame listen silently with lips closed.", speaker, voiceTag, dialogue))
			}
		} else if generateAudio {
			sections = append(sections, "[Audio]\nNatural ambient atmosphere and realistic foley sound effects matching the action. No speech, no narration, no background music.")
		}
		return strings.Join(sections, "\n\n")

	case "muse":
		parts := []string{}
		if len(imgRefs) > 0 {
			refDesc := make([]string, 0, len(imgRefs))
			for i, r := range imgRefs {
				refDesc = append(refDesc, fmt.Sprintf("图%d为%s", i+1, r.Role))
			}
			parts = append(parts, "参考图约束："+strings.Join(refDesc, "，")+"，严格保持人物相貌服装与场景结构一致，绝不把未出镜角色画入画面。")
		}
		if lighting != "" {
			parts = append(parts, "时段与光影锁定（全程严格统一，不得跳变昼夜色温）："+lighting+"。")
		}
		if camera != "" {
			parts = append(parts, "景别与运镜："+camera+"。")
		}
		parts = append(parts, "本镜连续动作推进："+visual)
		parts = append(parts, "表演与物理质感：人物动作遵循起势预备、发力与惯性缓冲，衣褶、发丝及环境同步响应；空间结构与人物站位稳定不瞬移，无分屏或莫名跳切。")
		if generateAudio && dialogue != "" {
			if isVoiceover {
				who := firstPricingNonEmpty(speakerName, "男主")
				parts = append(parts, fmt.Sprintf("画外音旁白与环境声：以%s%s清晰沉稳的中文画外音旁白说出：“%s”，并融合贴合画面的真实环境音与动作拟音。", who, voiceTag, dialogue))
			} else if speakerName != "" {
				parts = append(parts, fmt.Sprintf("现场对白与声音：仅由出镜角色%s%s以自然气息与口型说出中文台词：“%s”，画面中其余人物闭嘴倾听不抢话；同时融合贴合场景的环境底噪与动作拟音。", speakerName, voiceTag, dialogue))
			} else {
				parts = append(parts, fmt.Sprintf("现场对白与声音：自然说出中文台词：“%s”，并融合贴合场景的环境底噪与动作拟音。", dialogue))
			}
		} else if generateAudio {
			parts = append(parts, "现场音效：纯动作无对白镜，仅保留贴合环境的真实底噪、风声、呼吸与动作拟音，不加旁白、不加无关背景音乐。")
		}
		if style != "" {
			parts = append(parts, "画风锁定："+style+"。")
		}
		parts = append(parts, "单幅全屏流畅电影画面，无分屏、无文字、无水印、无自带字幕条。")
		return strings.Join(parts, "\n")

	default:
		parts := []string{}
		if len(imgRefs) > 0 {
			refDesc := make([]string, 0, len(imgRefs))
			for i, r := range imgRefs {
				refDesc = append(refDesc, fmt.Sprintf("图%d(%s)", i+1, r.Role))
			}
			parts = append(parts, "参考素材："+strings.Join(refDesc, "、")+"，严格保持人物与场景一致。")
		}
		if lighting != "" {
			parts = append(parts, "时段光影："+lighting+"。")
		}
		if camera != "" {
			parts = append(parts, "运镜："+camera+"。")
		}
		parts = append(parts, visual)
		if generateAudio && dialogue != "" {
			if isVoiceover {
				parts = append(parts, fmt.Sprintf("画外音旁白（%s%s）：“%s”", firstPricingNonEmpty(speakerName, "旁白"), voiceTag, dialogue))
			} else if speakerName != "" {
				parts = append(parts, fmt.Sprintf("%s%s说：“%s”", speakerName, voiceTag, dialogue))
			} else {
				parts = append(parts, fmt.Sprintf("台词：“%s”", dialogue))
			}
		}
		if style != "" {
			parts = append(parts, "画风："+style)
		}
		parts = append(parts, "动作自然具起势与缓冲，光影稳定连贯，单幅全屏画面干净无分屏无字幕无水印。")
		return strings.Join(parts, "\n")
	}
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
