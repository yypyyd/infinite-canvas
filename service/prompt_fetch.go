package service

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/yypyyd/infinite-canvas/model"
	"github.com/yypyyd/infinite-canvas/repository"
)

const (
	awesomeGptImageRawBase            = "https://raw.githubusercontent.com/ZeroLu/awesome-gpt-image/main"
	awesomeGpt4oImagePromptsBase      = "https://raw.githubusercontent.com/ImgEdify/Awesome-GPT4o-Image-Prompts/main"
	youMindGptImage2RawBase           = "https://raw.githubusercontent.com/YouMind-OpenLab/awesome-gpt-image-2/main"
	youMindNanoBananaProRawBase       = "https://raw.githubusercontent.com/YouMind-OpenLab/awesome-nano-banana-pro-prompts/main"
	davidWuGptImage2RawBase           = "https://raw.githubusercontent.com/davidwuw0811-boop/awesome-gpt-image2-prompts/main"
	freestyleGptImage2RawBase         = "https://raw.githubusercontent.com/freestylefly/awesome-gpt-image-2/main"
	seedanceRawBase                   = "https://raw.githubusercontent.com/ZeroLu/awesome-seedance/main"
	wuyoscarGptImage2RawBase          = "https://raw.githubusercontent.com/wuyoscar/GPT-Image2-Skill/main"
	jeremyProductPhotographyRawBase   = "https://raw.githubusercontent.com/JeremyGDM/awesome-ai-product-photography-prompts/master"
	joesaiCommercialPromptsRepo       = "a245800347-max/awesome-gpt-image-2-commercial-prompts"
	joesaiCommercialPromptsRawBase    = "https://raw.githubusercontent.com/" + joesaiCommercialPromptsRepo + "/main"
	joesaiCommercialPromptsLegacyRepo = "JoeSai/awesome-gpt-image-2-commercial-prompts"
	awesomeMusePromptsRawBase         = "https://raw.githubusercontent.com/museaigen/awesome-muse-prompts/main"
)

var jeremyProductPhotographyFiles = []string{"prompts/product-photography.md", "prompts/food-and-drink.md", "prompts/poster-design.md"}

type davidWuGptImage2Prompt struct {
	ID         int    `json:"id"`
	TitleEN    string `json:"title_en"`
	TitleCN    string `json:"title_cn"`
	Category   string `json:"category"`
	CategoryCN string `json:"category_cn"`
	Prompt     string `json:"prompt"`
	Note       string `json:"note"`
	Author     string `json:"author"`
	Source     string `json:"source"`
	NeedsRef   bool   `json:"needs_ref"`
	Image      string `json:"image"`
}

type freestyleGptImage2Data struct {
	Cases []struct {
		ID        int      `json:"id"`
		Title     string   `json:"title"`
		Image     string   `json:"image"`
		Prompt    string   `json:"prompt"`
		Category  string   `json:"category"`
		Styles    []string `json:"styles"`
		Scenes    []string `json:"scenes"`
		GithubURL string   `json:"githubUrl"`
	} `json:"cases"`
}

type joesaiCommercialPrompt struct {
	Slug         string `json:"slug"`
	Category     string `json:"category"`
	Title        string `json:"title"`
	TitleZH      string `json:"title_zh"`
	UseCase      string `json:"use_case"`
	AssetType    string `json:"asset_type"`
	ExampleImage string `json:"example_image"`
}

type awesomeMusePromptsData struct {
	Topics []struct {
		Slug    string `json:"slug"`
		TitleEn string `json:"titleEn"`
		TitleZh string `json:"titleZh"`
	} `json:"topics"`
	Prompts []struct {
		Slug       string   `json:"slug"`
		TopicSlug  string   `json:"topicSlug"`
		Kind       string   `json:"kind"`
		ModelName  string   `json:"modelName"`
		TagsZh     []string `json:"tagsZh"`
		TagsEn     []string `json:"tagsEn"`
		Ratio      string   `json:"ratio"`
		TitleEn    string   `json:"titleEn"`
		TitleZh    string   `json:"titleZh"`
		PromptEn   string   `json:"promptEn"`
		PromptZh   string   `json:"promptZh"`
		CoverURL   string   `json:"coverUrl"`
		LocalThumb string   `json:"localThumb"`
		ResultURL  string   `json:"resultUrl"`
		UpdatedAt  string   `json:"updatedAt"`
	} `json:"prompts"`
}

func SyncPromptCategory(category string) ([]model.PromptCategory, error) {
	for _, item := range repository.PromptCategories() {
		if item.Category != category {
			continue
		}
		items, err := buildPromptCategory(item.Category)
		if err != nil {
			return nil, err
		}
		if err := repository.ReplacePromptCategory(item, items); err != nil {
			return nil, err
		}
		return repository.ListPromptCategories()
	}
	return nil, errors.New("未知提示词分类")
}

func buildPromptCategory(category string) ([]model.Prompt, error) {
	switch category {
	case "jeremy-product-photography":
		return buildJeremyProductPhotographyPrompts()
	case "joesai-commercial-prompts":
		return buildJoeSaiCommercialPrompts()
	case "awesome-muse-prompts":
		return buildAwesomeMusePrompts()
	case "gpt-image-2-prompts":
		return buildFreestyleGptImage2Prompts()
	case "awesome-gpt-image":
		return buildAwesomeGptImagePrompts()
	case "awesome-gpt4o-image-prompts":
		return buildAwesomeGpt4oImagePrompts()
	case "youmind-gpt-image-2":
		return buildYouMindGptImage2Prompts()
	case "youmind-nano-banana-pro":
		return buildYouMindNanoBananaProPrompts()
	case "davidwu-gpt-image2-prompts":
		return buildDavidWuGptImage2Prompts()
	case "freestyle-gpt-image-2":
		return buildFreestyleGptImage2Prompts()
	case "awesome-seedance":
		return buildSeedancePrompts()
	case "wuyoscar-gpt-image2-skill":
		return buildWuyoscarGptImage2Prompts()
	}
	return nil, errors.New("未知提示词分类")
}

func fetchText(baseURL, file string) (string, error) {
	request, _ := http.NewRequest(http.MethodGet, baseURL+"/"+file, nil)
	client := http.Client{Timeout: 60 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "", errors.New(file + " 拉取失败")
	}
	data, err := io.ReadAll(response.Body)
	return string(data), err
}

func buildJeremyProductPhotographyPrompts() ([]model.Prompt, error) {
	items := []model.Prompt{}
	for _, file := range jeremyProductPhotographyFiles {
		markdown, err := fetchText(jeremyProductPhotographyRawBase, file)
		if err != nil {
			continue
		}
		fileTag := "商品摄影"
		if strings.Contains(file, "food") {
			fileTag = "食品饮料"
		} else if strings.Contains(file, "poster") {
			fileTag = "营销海报"
		}
		for _, block := range splitBeforeHeading(markdown, "## ") {
			heading := strings.TrimSpace(firstMatch(block, `(?m)^##\s+(.+)$`))
			prompt := firstMarkdownCodeBlock(block)
			if heading == "" || prompt == "" || strings.HasPrefix(heading, "[") {
				continue
			}
			title := strings.TrimSpace(regexp.MustCompile(`^\d+\.\s*`).ReplaceAllString(heading, ""))
			images := extractMarkdownImages(jeremyProductPhotographyRawBase, block)
			tags := []string{"商品", fileTag}
			if strings.Contains(file, "product") {
				tags = append(tags, "主图", "场景图")
			}
			items = append(items, model.Prompt{ID: "jeremy-product-photography-" + leftPad(len(items)+1), Title: title, CoverURL: firstImage(images), Prompt: prompt, Tags: tags, Preview: markdownPreview(images)})
		}
	}
	if len(items) == 0 {
		return nil, errors.New("商品摄影灵感库未找到提示词")
	}
	return items, nil
}

func buildJoeSaiCommercialPrompts() ([]model.Prompt, error) {
	raw, err := fetchText(joesaiCommercialPromptsRawBase, "data/prompts.json")
	if err != nil {
		return nil, err
	}
	data := []joesaiCommercialPrompt{}
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		return nil, err
	}
	items := []model.Prompt{}
	for _, item := range data {
		if strings.TrimSpace(item.Slug) == "" || strings.TrimSpace(item.Category) == "" {
			continue
		}
		markdown, err := fetchText(joesaiCommercialPromptsRawBase, "prompts/"+item.Category+"/"+item.Slug+".md")
		if err != nil {
			continue
		}
		title := strings.TrimSpace(item.TitleZH)
		if title == "" {
			title = strings.TrimSpace(item.Title)
		}
		prompt := extractJoeSaiPrompt(markdown)
		if title == "" || prompt == "" {
			continue
		}
		image := absoluteImage(joesaiCommercialPromptsRawBase, item.ExampleImage)
		tags := []string{"商品", "电商", strings.ToLower(strings.TrimSpace(item.Category))}
		if item.AssetType != "" {
			tags = append(tags, strings.ToLower(strings.TrimSpace(item.AssetType)))
		}
		preview := strings.TrimSpace(strings.Join([]string{item.UseCase, item.AssetType}, " · "))
		if image != "" {
			preview = strings.TrimSpace(preview + "\n\n" + markdownPreview([]string{image}))
		}
		items = append(items, model.Prompt{ID: "joesai-commercial-prompts-" + item.Slug, Title: title, CoverURL: image, Prompt: prompt, Tags: tags, Preview: preview})
	}
	if len(items) == 0 {
		return nil, errors.New("商业商品图提示词库未找到提示词")
	}
	return items, nil
}

func buildAwesomeMusePrompts() ([]model.Prompt, error) {
	raw, err := fetchText(awesomeMusePromptsRawBase, "data/prompts.json")
	if err != nil {
		return nil, err
	}
	var data awesomeMusePromptsData
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		return nil, err
	}
	topicTitles := make(map[string]string, len(data.Topics))
	for _, topic := range data.Topics {
		title := strings.TrimSpace(topic.TitleZh)
		if title == "" {
			title = strings.TrimSpace(topic.TitleEn)
		}
		if slug := strings.TrimSpace(topic.Slug); slug != "" && title != "" {
			topicTitles[slug] = title
		}
	}
	now := time.Now().Format(time.RFC3339)
	items := make([]model.Prompt, 0, len(data.Prompts))
	for _, item := range data.Prompts {
		title := strings.TrimSpace(item.TitleZh)
		if title == "" {
			title = strings.TrimSpace(item.TitleEn)
		}
		prompt := strings.TrimSpace(item.PromptZh)
		if prompt == "" {
			prompt = strings.TrimSpace(item.PromptEn)
		}
		if title == "" || prompt == "" {
			continue
		}
		slug := strings.TrimSpace(item.Slug)
		if slug == "" {
			slug = leftPad(len(items) + 1)
		}
		cover := absoluteImage(awesomeMusePromptsRawBase, strings.TrimSpace(item.LocalThumb))
		if cover == "" {
			cover = strings.TrimSpace(item.CoverURL)
		}
		isVideo := strings.EqualFold(strings.TrimSpace(item.Kind), "video")
		videoURL := ""
		if isVideo {
			videoURL = strings.TrimSpace(item.ResultURL)
		}
		topicTitle := topicTitles[strings.TrimSpace(item.TopicSlug)]
		rawTags := []string{"图片"}
		if isVideo {
			rawTags[0] = "视频"
		}
		if topicTitle != "" {
			rawTags = append(rawTags, topicTitle)
		}
		if len(item.TagsZh) > 0 {
			rawTags = append(rawTags, item.TagsZh...)
		} else {
			rawTags = append(rawTags, item.TagsEn...)
		}
		if ratio := strings.TrimSpace(item.Ratio); ratio != "" {
			rawTags = append(rawTags, ratio)
		}
		tags, seen := make([]string, 0, len(rawTags)), map[string]bool{}
		for _, tag := range rawTags {
			if tag = strings.TrimSpace(tag); tag != "" && !seen[tag] {
				seen[tag] = true
				tags = append(tags, tag)
			}
		}
		metaParts := []string{}
		for _, part := range []string{strings.TrimSpace(item.ModelName), strings.TrimSpace(item.Ratio), topicTitle} {
			if part != "" {
				metaParts = append(metaParts, part)
			}
		}
		updatedAt := strings.TrimSpace(item.UpdatedAt)
		if updatedAt == "" {
			updatedAt = now
		}
		items = append(items, model.Prompt{
			ID:        "awesome-muse-prompts-" + slug,
			Title:     title,
			CoverURL:  cover,
			VideoURL:  videoURL,
			Prompt:    prompt,
			Tags:      tags,
			Preview:   strings.Join(metaParts, " · "),
			CreatedAt: updatedAt,
			UpdatedAt: updatedAt,
		})
	}
	if len(items) == 0 {
		return nil, errors.New("Muse 灵感库未找到提示词")
	}
	return items, nil
}

func rewriteJoeSaiPromptURLs(item *model.Prompt) {
	legacyRaw := "https://raw.githubusercontent.com/" + joesaiCommercialPromptsLegacyRepo
	currentRaw := "https://raw.githubusercontent.com/" + joesaiCommercialPromptsRepo
	item.CoverURL = strings.ReplaceAll(item.CoverURL, legacyRaw, currentRaw)
	item.Preview = strings.ReplaceAll(item.Preview, legacyRaw, currentRaw)
	item.GithubURL = strings.ReplaceAll(item.GithubURL, "https://github.com/"+joesaiCommercialPromptsLegacyRepo, "https://github.com/"+joesaiCommercialPromptsRepo)
}

func extractJoeSaiPrompt(markdown string) string {
	for _, heading := range []string{"提示词（中文）", "Prompt (EN)"} {
		section := firstMatch(markdown, "(?s)(?:^|\\n)##\\s+"+regexp.QuoteMeta(heading)+"\\s*\\r?\\n(.*?)(?:\\r?\\n##\\s+|$)")
		if prompt := firstMarkdownCodeBlock(section); prompt != "" {
			return prompt
		}
	}
	return firstMarkdownCodeBlock(markdown)
}

func firstMarkdownCodeBlock(value string) string {
	return strings.TrimSpace(firstMatch(value, "(?s)```[^\\r\\n]*\\r?\\n(.*?)\\r?\\n```"))
}

func firstImage(images []string) string {
	if len(images) == 0 {
		return ""
	}
	return images[0]
}

func buildAwesomeGptImagePrompts() ([]model.Prompt, error) {
	markdown, err := fetchText(awesomeGptImageRawBase, "README.zh-CN.md")
	if err != nil {
		return nil, err
	}
	items := []model.Prompt{}
	for _, section := range splitBeforeHeading(markdown, "## ") {
		tags := tagsFromHeading(firstMatch(section, `(?m)^##\s+(.+)$`))
		for _, block := range splitBeforeHeading(section, "### ") {
			title := strings.TrimSpace(regexp.MustCompile(`\[([^\]]+)]\([^)]+\)`).ReplaceAllString(firstMatch(block, `(?m)^###\s+(.+)$`), "$1"))
			prompt := strings.TrimSpace(firstMatch(block, "(?s)\\*\\*提示词:\\*\\*\\s*\\r?\\n\\s*```[\\w-]*\\r?\\n(.*?)\\r?\\n```"))
			if title == "" || prompt == "" {
				continue
			}
			images := extractMarkdownImages(awesomeGptImageRawBase, block)
			cover := ""
			if len(images) > 0 {
				cover = images[0]
			}
			items = append(items, model.Prompt{ID: "awesome-gpt-image-" + leftPad(len(items)+1), Title: title, CoverURL: cover, Prompt: prompt, Tags: tags, Preview: markdownPreview(images)})
		}
	}
	return items, nil
}

func buildAwesomeGpt4oImagePrompts() ([]model.Prompt, error) {
	markdown, err := fetchText(awesomeGpt4oImagePromptsBase, "README.zh-CN.md")
	if err != nil {
		return nil, err
	}
	items := []model.Prompt{}
	for _, block := range splitBeforeHeading(markdown, "### ") {
		title := strings.TrimSpace(firstMatch(block, `(?m)^###\s+(.+)$`))
		prompt := strings.TrimSpace(firstMatch(block, "(?s)- \\*\\*提示词文本：\\*\\*\\s*`(.*?)`"))
		if title == "" || prompt == "" {
			continue
		}
		images := extractMarkdownImages(awesomeGpt4oImagePromptsBase, block)
		cover := ""
		if len(images) > 0 {
			cover = images[0]
		}
		items = append(items, model.Prompt{ID: "awesome-gpt4o-image-prompts-" + leftPad(len(items)+1), Title: title, CoverURL: cover, Prompt: prompt, Tags: []string{"gpt4o"}, Preview: markdownPreview(images)})
	}
	return items, nil
}

func buildYouMindGptImage2Prompts() ([]model.Prompt, error) {
	return buildYouMindPrompts(youMindGptImage2RawBase, "youmind-gpt-image-2", "gpt-image-2")
}

func buildYouMindNanoBananaProPrompts() ([]model.Prompt, error) {
	return buildYouMindPrompts(youMindNanoBananaProRawBase, "youmind-nano-banana-pro", "nano-banana-pro")
}

func buildDavidWuGptImage2Prompts() ([]model.Prompt, error) {
	raw, err := fetchText(davidWuGptImage2RawBase, "prompts.json")
	if err != nil {
		return nil, err
	}
	data := []davidWuGptImage2Prompt{}
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		return nil, err
	}
	items := []model.Prompt{}
	for _, item := range data {
		title := strings.TrimSpace(item.TitleCN)
		if title == "" {
			title = strings.TrimSpace(item.TitleEN)
		}
		prompt := strings.TrimSpace(item.Prompt)
		if title == "" || prompt == "" {
			continue
		}
		image := absoluteImage(davidWuGptImage2RawBase, item.Image)
		items = append(items, model.Prompt{ID: "davidwu-gpt-image2-prompts-" + leftPad(item.ID), Title: title, CoverURL: image, Prompt: prompt, Tags: davidWuGptImage2Tags(item), Preview: davidWuGptImage2Preview(item, image)})
	}
	return items, nil
}

func buildFreestyleGptImage2Prompts() ([]model.Prompt, error) {
	raw, err := fetchText(freestyleGptImage2RawBase, "data/cases.json")
	if err != nil {
		return nil, err
	}
	data := freestyleGptImage2Data{}
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		return nil, err
	}
	items := make([]model.Prompt, 0, len(data.Cases))
	for _, item := range data.Cases {
		title, prompt := strings.TrimSpace(item.Title), strings.TrimSpace(item.Prompt)
		if title == "" || prompt == "" {
			continue
		}
		tags := append([]string{}, splitTags(item.Category, `\s*&\s*`)...)
		tags = append(tags, item.Styles...)
		tags = append(tags, item.Scenes...)
		image := absoluteImage(freestyleGptImage2RawBase+"/data", item.Image)
		items = append(items, model.Prompt{ID: "freestyle-gpt-image-2-" + leftPad(item.ID), Title: title, CoverURL: image, Prompt: prompt, Tags: tags, Category: "freestyle-gpt-image-2", GithubURL: item.GithubURL, Preview: markdownPreview([]string{image})})
	}
	return items, nil
}

func buildSeedancePrompts() ([]model.Prompt, error) {
	markdown, err := fetchText(seedanceRawBase, "README-zh.md")
	if err != nil {
		return nil, err
	}
	items := []model.Prompt{}
	codeBlock := regexp.MustCompile("(?s)```(?:\\w+)?\\r?\\n(.*?)\\r?\\n```")
	for _, section := range splitBeforeHeading(markdown, "### ") {
		heading := strings.TrimSpace(firstMatch(section, `(?m)^###\s+(.+)$`))
		if heading == "" || strings.HasPrefix(heading, "赞助") {
			continue
		}
		blocks := codeBlock.FindAllStringSubmatch(section, -1)
		for index, match := range blocks {
			prompt := strings.TrimSpace(match[1])
			if prompt == "" {
				continue
			}
			title := heading
			if len(blocks) > 1 {
				title += " - " + strconv.Itoa(index+1)
			}
			items = append(items, model.Prompt{ID: "awesome-seedance-" + leftPad(len(items)+1), Title: title, Prompt: prompt, Tags: []string{"seedance", "video"}, Category: "awesome-seedance", GithubURL: "https://github.com/ZeroLu/awesome-seedance"})
		}
	}
	return items, nil
}

func buildWuyoscarGptImage2Prompts() ([]model.Prompt, error) {
	index, err := fetchText(wuyoscarGptImage2RawBase, "skills/gpt-image/references/gallery.md")
	if err != nil {
		return nil, err
	}
	files, seen := []string{}, map[string]bool{}
	for _, match := range regexp.MustCompile(`\((gallery-[^)]+\.md)\)`).FindAllStringSubmatch(index, -1) {
		if !seen[match[1]] {
			seen[match[1]] = true
			files = append(files, match[1])
		}
	}
	items := []model.Prompt{}
	for _, file := range files {
		markdown, err := fetchText(wuyoscarGptImage2RawBase, "skills/gpt-image/references/"+file)
		if err != nil {
			return nil, err
		}
		items = append(items, collectWuyoscarGptImage2Prompts(markdown)...)
	}
	if len(items) == 0 {
		return nil, errors.New("GPT Image 2 Skill Gallery 未找到提示词")
	}
	return items, nil
}

func collectWuyoscarGptImage2Prompts(markdown string) []model.Prompt {
	items := []model.Prompt{}
	for _, section := range splitBeforeHeading(markdown, "### No.") {
		heading := regexp.MustCompile(`(?m)^### No\.\s*(\d+)\s*[·-]\s*(.+)$`).FindStringSubmatch(section)
		if len(heading) < 3 {
			continue
		}
		number, err := strconv.Atoi(heading[1])
		if err != nil {
			continue
		}
		title := strings.TrimSpace(heading[2])
		prompt := strings.TrimSpace(firstMatch(section, "(?s)```[^\\r\\n]*\\r?\\n(.*?)\\r?\\n```"))
		if title == "" || prompt == "" {
			continue
		}
		images := []string{}
		for _, match := range regexp.MustCompile("`(docs/[^`]+)`").FindAllStringSubmatch(section, -1) {
			images = append(images, absoluteImage(wuyoscarGptImage2RawBase, strings.TrimSpace(match[1])))
		}
		cover := ""
		if len(images) > 0 {
			cover = images[len(images)-1]
		}
		metadata := strings.TrimSpace(firstMatch(section, `(?m)^- Metadata:\s*(.+)$`))
		tags := []string{"gpt-image-2"}
		if category := strings.TrimSpace(strings.Split(metadata, "·")[0]); category != "" {
			tags = append(tags, tagsFromHeading(category)...)
		}
		if format := strings.TrimSpace(firstMatch(metadata, "`([^`]+)`")); format != "" {
			tags = append(tags, strings.ToLower(format))
		}
		preview := markdownPreview(images)
		if metadata != "" {
			preview = strings.TrimSpace(metadata + "\n\n" + preview)
		}
		items = append(items, model.Prompt{ID: "wuyoscar-gpt-image2-skill-" + leftPad(number), Title: title, CoverURL: cover, Prompt: prompt, Tags: tags, Preview: preview})
	}
	return items
}

func buildYouMindPrompts(baseURL, idPrefix, modelTag string) ([]model.Prompt, error) {
	markdown, err := fetchText(baseURL, "README_zh.md")
	if err != nil {
		return nil, err
	}
	items := []model.Prompt{}
	for _, block := range splitBeforeHeading(markdown, "### ") {
		title := strings.TrimSpace(firstMatch(block, `(?m)^###\s+No\.\s*\d+:\s*(.+)$`))
		prompt := strings.TrimSpace(firstMatch(block, "(?s)#### .*?提示词\\s*\\r?\\n\\s*```[\\w-]*\\r?\\n(.*?)\\r?\\n```"))
		if title == "" || prompt == "" {
			continue
		}
		images := extractMarkdownImages(baseURL, block)
		cover := ""
		if len(images) > 0 {
			cover = images[0]
		}
		items = append(items, model.Prompt{ID: idPrefix + "-" + leftPad(len(items)+1), Title: title, CoverURL: cover, Prompt: prompt, Tags: youMindTags(title, modelTag), Preview: markdownPreview(images)})
	}
	return items, nil
}

func splitBeforeHeading(markdown string, prefix string) []string {
	blocks := []string{}
	lines := strings.Split(markdown, "\n")
	current := []string{}
	for _, line := range lines {
		if strings.HasPrefix(line, prefix) && len(current) > 0 {
			blocks = append(blocks, strings.Join(current, "\n"))
			current = []string{}
		}
		current = append(current, line)
	}
	return append(blocks, strings.Join(current, "\n"))
}

func firstMatch(value string, pattern string) string {
	match := regexp.MustCompile(pattern).FindStringSubmatch(value)
	if len(match) > 1 {
		return match[1]
	}
	return ""
}

func tagsFromHeading(heading string) []string {
	return splitTags(regexp.MustCompile(`[^\p{L}\p{N}/&、与 ]`).ReplaceAllString(heading, ""), `\s*(/|&|、|与)\s*`)
}

func youMindTags(title, modelTag string) []string {
	tags := []string{modelTag}
	parts := strings.SplitN(title, " - ", 2)
	if len(parts) > 1 {
		tags = append(tags, tagsFromHeading(parts[0])...)
	}
	return tags
}

func davidWuGptImage2Tags(item davidWuGptImage2Prompt) []string {
	tags := splitTags(strings.Join([]string{item.CategoryCN, item.Category, item.Author, item.Source}, "/"), `/`)
	if item.NeedsRef {
		tags = append(tags, "需要参考图")
	}
	return tags
}

func davidWuGptImage2Preview(item davidWuGptImage2Prompt, image string) string {
	lines := []string{}
	if item.TitleEN != "" {
		lines = append(lines, item.TitleEN)
	}
	if item.Note != "" {
		lines = append(lines, item.Note)
	}
	if image != "" {
		lines = append(lines, "![]("+image+")")
	}
	return strings.Join(lines, "\n\n")
}

func splitTags(value string, pattern string) []string {
	tags := []string{}
	for _, tag := range regexp.MustCompile(pattern).Split(value, -1) {
		if tag = strings.ToLower(strings.TrimSpace(tag)); tag != "" {
			tags = append(tags, tag)
		}
	}
	return tags
}

func markdownPreview(images []string) string {
	lines := []string{}
	for _, image := range images {
		if image != "" {
			lines = append(lines, "![]("+image+")")
		}
	}
	return strings.Join(lines, "\n\n")
}

func extractMarkdownImages(baseURL string, block string) []string {
	seen := map[string]bool{}
	images := []string{}
	for _, pattern := range []string{`<img[^>]+src="([^"]+)"`, `!\[[^\]]*]\(([^)]+)\)`} {
		for _, match := range regexp.MustCompile(pattern).FindAllStringSubmatch(block, -1) {
			image := absoluteImage(baseURL, match[1])
			if image != "" && !seen[image] {
				seen[image] = true
				images = append(images, image)
			}
		}
	}
	return images
}

func absoluteImage(baseURL, image string) string {
	if image == "" || strings.HasPrefix(image, "http://") || strings.HasPrefix(image, "https://") {
		return image
	}
	return baseURL + "/" + strings.TrimLeft(strings.TrimPrefix(image, "."), "/")
}

func leftPad(value int) string {
	if value >= 1000 {
		return strconv.Itoa(value)
	}
	text := "000" + strconv.Itoa(value)
	return text[len(text)-3:]
}
