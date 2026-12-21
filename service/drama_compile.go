package service

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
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
	TextModel  string
	ImageModel string
	VideoModel string
	AudioModel string
	AudioVoice string
	Settings   model.PublicSetting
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
			if item.Enabled && item.Modality == modality {
				return item.ID
			}
		}
		return ""
	}
	res := resolvedDramaModels{
		TextModel:  firstPricingNonEmpty(strings.TrimSpace(project.TextModel), strings.TrimSpace(prefAI["textModel"]), firstPublic("text"), FirstEnabledUserProviderModel(user.ID, "text")),
		ImageModel: firstPricingNonEmpty(strings.TrimSpace(project.ImageModel), strings.TrimSpace(prefAI["imageModel"]), strings.TrimSpace(prefAI["model"]), firstPublic("image")),
		VideoModel: firstPricingNonEmpty(strings.TrimSpace(project.VideoModel), strings.TrimSpace(prefAI["videoModel"]), firstPublic("video")),
		AudioModel: firstPricingNonEmpty(strings.TrimSpace(project.AudioModel), strings.TrimSpace(prefAI["audioModel"]), firstPublic("audio"), FirstEnabledUserProviderModel(user.ID, "audio")),
		AudioVoice: firstPricingNonEmpty(strings.TrimSpace(prefAI["audioVoice"]), "alloy"),
		Settings:   settings,
	}
	return res, nil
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

func compileDramaAssetImagePrompt(project model.DramaProject, asset model.DramaAsset) string {
	style := strings.TrimSpace(project.StylePrompt)
	lock := strings.TrimSpace(firstPricingNonEmpty(asset.LockPrompt, asset.Description, asset.Name))
	switch asset.Kind {
	case model.DramaAssetKindCharacter:
		return strings.TrimSpace(fmt.Sprintf(
			"角色视觉定妆设定图，人物：%s。外貌与服装锁定：%s。构图：纯色简洁柔和背景，正面半身至全身清晰人像，五官端正、服装结构与配饰清晰完整，自然均匀布光，便于后续影视分镜多角度保持角色一致。画风：%s。画面干净，禁止出现任何文字、标签、编号、边框或水印。",
			asset.Name, lock, style,
		))
	case model.DramaAssetKindScene:
		return strings.TrimSpace(fmt.Sprintf(
			"影视级场景空镜锚点图，场景：%s。环境与氛围锁定：%s。构图：开阔清晰的空间结构、建筑/陈设布局与光线层次，画面中不出现无关主角人物，便于后续分镜保持同一空间一致。画风：%s。画面干净，禁止出现文字、边框或水印。",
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
	// Character mother sheets first to prevent face/outfit drift
	for _, cid := range shot.CharacterAssetIDs {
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
		parts = append(parts, "参考图映射："+strings.Join(mapping, "；")+"。严格保持参考人物的五官发型服装以及场景布局一致。")
	}
	if scene, ok := assets[shot.SceneAssetID]; ok {
		parts = append(parts, fmt.Sprintf("场景：%s（%s）", scene.Name, firstPricingNonEmpty(scene.LockPrompt, scene.Description)))
	}
	if len(shot.CharacterAssetIDs) > 0 {
		chars := []string{}
		for _, cid := range shot.CharacterAssetIDs {
			if c, ok := assets[cid]; ok {
				chars = append(chars, fmt.Sprintf("%s（%s）", c.Name, firstPricingNonEmpty(c.LockPrompt, c.Description)))
			}
		}
		if len(chars) > 0 {
			parts = append(parts, "出场角色："+strings.Join(chars, "；"))
		}
	}
	parts = append(parts, "分镜画面："+strings.TrimSpace(shot.VisualPrompt))
	if strings.TrimSpace(shot.CameraMove) != "" {
		parts = append(parts, "景别构图："+strings.TrimSpace(shot.CameraMove))
	}
	if strings.TrimSpace(project.StylePrompt) != "" {
		parts = append(parts, "画风锁定："+strings.TrimSpace(project.StylePrompt))
	}
	parts = append(parts, "摄影与光影：明确物理主光方向与前景/主体/背景空间纵深，定格在人物动作起势或情绪停顿的真实瞬间，表情肢体自然克制；严格服从所选画风，单幅全屏分镜画面，不要宫格分屏、不要边框、不要任何字幕、对白气泡或文字水印。")
	return strings.Join(parts, "\n")
}

func compileDramaVideoPrompt(project model.DramaProject, shot model.DramaShot, videoModel string, assets map[string]model.DramaAsset, imgRefs []dramaRefEntry, audioRefs []dramaRefEntry, durationSec int, generateAudio bool) string {
	family := dramaVideoModelFamily(videoModel)
	speakerName := ""
	if sp, ok := assets[shot.SpeakerAssetID]; ok {
		speakerName = sp.Name
	} else if len(shot.CharacterAssetIDs) > 0 {
		if sp, ok := assets[shot.CharacterAssetIDs[0]]; ok {
			speakerName = sp.Name
		}
	}
	dialogue := cleanDramaDialogueText(shot.Dialogue)
	camera := strings.TrimSpace(shot.CameraMove)
	visual := strings.TrimSpace(shot.VisualPrompt)
	style := strings.TrimSpace(project.StylePrompt)

	switch family {
	case "seedance":
		// 严格遵循 seedance-2.0.md：中文自然语言、500字以内、@图片N / @音频N 点名、{角色用中文说：“台词”}、无字幕叠加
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
		action := visual
		if camera != "" && !strings.Contains(action, camera) {
			action = camera + "，" + action
		}
		lines = append(lines, action)
		if generateAudio && dialogue != "" {
			if speakerName != "" {
				lines = append(lines, fmt.Sprintf("{%s用中文说：“%s”}", speakerName, dialogue))
			} else {
				lines = append(lines, fmt.Sprintf("{角色用中文说：“%s”}", dialogue))
			}
		}
		if style != "" {
			lines = append(lines, "整体画风保持"+truncateAgentRunes(style, 60)+"。")
		}
		lines = append(lines, "表演克制自然，动作具起势与惯性缓冲，物理光影统一，画面连贯无字幕叠加、无画面文字、无水印。")
		return truncateAgentRunes(strings.Join(lines, ""), 490)

	case "kling":
		// 遵循 kling-4.0.md：四段结构 + @ImageN + No subtitles, no background music.
		sections := []string{}
		if len(imgRefs) > 0 {
			roles := make([]string, 0, len(imgRefs))
			for i, r := range imgRefs {
				roles = append(roles, fmt.Sprintf("- @Image%d: %s.", i+1, r.Role))
			}
			sections = append(sections, "[Asset Roles]\n"+strings.Join(roles, "\n"))
		}
		overall := fmt.Sprintf("[Overall Settings]\nOne continuous %d-second cinematic shot in %s aspect ratio.", durationSec, firstPricingNonEmpty(project.AspectRatio, "9:16"))
		if camera != "" {
			overall += " Camera movement: " + camera + "."
		}
		if style != "" {
			overall += " Visual style: " + style + "."
		}
		overall += " Grounded physical motion with natural anticipation, pauses, follow-through, subtle micro-expressions, coherent physical lighting, and motivated camera pacing. Maintain strict character face, hair, costume, and scene architecture consistency. No subtitles, no on-screen text, no watermark, no background music."
		sections = append(sections, overall)
		sections = append(sections, fmt.Sprintf("[Sequence of Events]\n0–%ds: %s", durationSec, visual))
		if generateAudio && dialogue != "" {
			speaker := firstPricingNonEmpty(speakerName, "The main character")
			sections = append(sections, fmt.Sprintf("[Audio]\n%s speaks naturally in Chinese: \"%s\". Subtle realistic ambient sound and foley matching the action. Other characters in frame listen silently with lips closed.", speaker, dialogue))
		} else if generateAudio {
			sections = append(sections, "[Audio]\nNatural ambient atmosphere and realistic foley sound effects matching the action. No speech, no background music.")
		}
		return strings.Join(sections, "\n\n")

	case "muse":
		// 遵循 muse-video.md 与导演内核：主体锚定 + 表演动机与动作预备/缓冲 + 有动机运镜 + 现场声音/台词 + 严禁文字水印
		parts := []string{}
		if len(imgRefs) > 0 {
			refDesc := make([]string, 0, len(imgRefs))
			for i, r := range imgRefs {
				refDesc = append(refDesc, fmt.Sprintf("图%d为%s", i+1, r.Role))
			}
			parts = append(parts, "参考图约束："+strings.Join(refDesc, "，")+"，严格保持人物相貌服装与场景结构一致。")
		}
		if camera != "" {
			parts = append(parts, "景别与运镜："+camera+"。")
		}
		parts = append(parts, "连续表演与动作推进："+visual)
		parts = append(parts, "导演与物理质感：人物动作遵循起势预备、重心发力与惯性缓冲，保留真实停顿呼吸与细腻微表情，衣褶、发丝及周围环境同步做出物理反应；光影服从场景真实主光源与纵深层次，运镜克制有动机，不无故晃动或跳切。")
		if generateAudio && dialogue != "" {
			if speakerName != "" {
				parts = append(parts, fmt.Sprintf("现场对白与声音：%s以自然气息与口型说出中文台词：“%s”，并融合贴合场景的环境底噪与脚步/器物拟音。", speakerName, dialogue))
			} else {
				parts = append(parts, fmt.Sprintf("现场对白与声音：自然说出中文台词：“%s”，并融合贴合场景的环境底噪与动作拟音。", dialogue))
			}
		} else if generateAudio {
			parts = append(parts, "现场音效：仅保留贴合环境的真实底噪、风声、呼吸与动作拟音，不加无关背景音乐，不出现旁白。")
		}
		if style != "" {
			parts = append(parts, "画风锁定："+style+"。")
		}
		parts = append(parts, "画面干净流畅，无文字、无水印、无自带字幕条。")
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
		if camera != "" {
			parts = append(parts, "运镜："+camera+"。")
		}
		parts = append(parts, visual)
		if generateAudio && dialogue != "" {
			if speakerName != "" {
				parts = append(parts, fmt.Sprintf("%s说：“%s”", speakerName, dialogue))
			} else {
				parts = append(parts, fmt.Sprintf("台词：“%s”", dialogue))
			}
		}
		if style != "" {
			parts = append(parts, "画风："+style)
		}
		parts = append(parts, "动作自然具起势与缓冲，光影稳定连贯，画面干净无字幕无水印。")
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
		if line != "" {
			cleaned = append(cleaned, line)
		}
	}
	return strings.Join(cleaned, "。")
}

type dramaTimeRange struct {
	Start float64
	End   float64
}

func parseDramaSpeechSegments(segments []string, durationSec float64) []dramaTimeRange {
	out := make([]dramaTimeRange, 0, len(segments))
	for _, seg := range segments {
		clean := strings.TrimSuffix(strings.TrimSpace(seg), "s")
		parts := strings.Split(clean, "–")
		if len(parts) != 2 {
			parts = strings.Split(clean, "-")
		}
		if len(parts) != 2 {
			continue
		}
		s, err1 := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
		e, err2 := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
		if err1 == nil && err2 == nil && e > s+0.15 {
			if durationSec > 0 && e > durationSec {
				e = durationSec
			}
			out = append(out, dramaTimeRange{Start: s, End: e})
		}
	}
	return out
}

// buildDramaShotSubtitles 将台词切分为不超过 24 字的分时字幕，优先贴合 silencedetect 探测到的发声区间。
func buildDramaShotSubtitles(dialogue string, durationSec float64, speechRanges []dramaTimeRange) []model.DramaSubtitleLine {
	clean := cleanDramaDialogueText(dialogue)
	if clean == "" || durationSec <= 0.3 {
		return []model.DramaSubtitleLine{}
	}
	rawParts := dramaSentenceSplitPattern.Split(clean, -1)
	chunks := make([]string, 0, len(rawParts))
	for _, p := range rawParts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		runes := []rune(p)
		for len(runes) > 22 {
			cut := 22
			for i := 20; i >= 12; i-- {
				if runes[i] == '，' || runes[i] == ',' || runes[i] == '、' || runes[i] == ' ' {
					cut = i
					break
				}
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
	if len(chunks) == 0 {
		return []model.DramaSubtitleLine{}
	}
	if len(chunks) > 12 {
		chunks = chunks[:12]
	}
	// If speech segments match chunk count cleanly, align directly
	if len(speechRanges) == len(chunks) {
		lines := make([]model.DramaSubtitleLine, len(chunks))
		for i, text := range chunks {
			lines[i] = model.DramaSubtitleLine{
				Text:     text,
				StartSec: roundTenths(speechRanges[i].Start),
				EndSec:   roundTenths(min(durationSec, speechRanges[i].End+0.15)),
			}
		}
		return lines
	}
	// Otherwise distribute across the overall active speech span (or 0.25s..dur-0.2s)
	winStart, winEnd := 0.2, max(0.6, durationSec-0.2)
	if len(speechRanges) > 0 {
		winStart = speechRanges[0].Start
		winEnd = min(durationSec, speechRanges[len(speechRanges)-1].End+0.15)
		if winEnd <= winStart+0.4 {
			winStart, winEnd = 0.2, max(0.6, durationSec-0.2)
		}
	}
	totalRunes := 0
	for _, c := range chunks {
		totalRunes += max(1, len([]rune(c)))
	}
	span := winEnd - winStart
	cursor := winStart
	lines := make([]model.DramaSubtitleLine, 0, len(chunks))
	for i, text := range chunks {
		weight := float64(max(1, len([]rune(text)))) / float64(totalRunes)
		end := cursor + span*weight
		if i == len(chunks)-1 {
			end = winEnd
		}
		lines = append(lines, model.DramaSubtitleLine{
			Text:     text,
			StartSec: roundTenths(cursor),
			EndSec:   roundTenths(max(cursor+0.3, min(durationSec, end))),
		})
		cursor = end
	}
	return lines
}

func roundTenths(v float64) float64 {
	return math.Round(v*10) / 10
}
