package service

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"
	"github.com/yypyyd/infinite-canvas/model"
	"github.com/yypyyd/infinite-canvas/repository"
	"golang.org/x/net/html"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/unicode"
	"golang.org/x/text/transform"
)

const (
	dramaImportMaxBytes     = 20 << 20 // 20 MB
	dramaImportPreviewTTL   = 25 * time.Minute
	dramaDefaultVolChapters = 10
	dramaDefaultVolWords    = 28000
)

type DramaBookImportAsset struct {
	Kind              model.DramaAssetKind `json:"kind"`
	Name              string               `json:"name"`
	Description       string               `json:"description"`
	LockPrompt        string               `json:"lockPrompt"`
	VoiceID           string               `json:"voiceId,omitempty"`
	VoiceInstructions string               `json:"voiceInstructions,omitempty"`
}

type DramaBookImportChapter struct {
	ChapterNo int    `json:"chapterNo"`
	Title     string `json:"title"`
	Content   string `json:"content,omitempty"`
	Excerpt   string `json:"excerpt,omitempty"`
	WordCount int    `json:"wordCount"`
}

type DramaBookImportVolume struct {
	VolumeNo   int                      `json:"volumeNo"`
	Title      string                   `json:"title"`
	Outline    string                   `json:"outline"`
	Highlights string                   `json:"highlights"`
	WordCount  int                      `json:"wordCount"`
	Chapters   []DramaBookImportChapter `json:"chapters"`
}

type DramaBookImportPlan struct {
	PreviewID     string                  `json:"previewId"`
	SourceType    string                  `json:"sourceType"`
	Title         string                  `json:"title"`
	WorldSummary  string                  `json:"worldSummary"`
	Assets        []DramaBookImportAsset  `json:"assets"`
	Volumes       []DramaBookImportVolume `json:"volumes"`
	TotalChapters int                     `json:"totalChapters"`
	TotalWords    int                     `json:"totalWords"`
	Warnings      []string                `json:"warnings,omitempty"`
}

type CommitDramaBookImportInput struct {
	PreviewID       string `json:"previewId"`
	ProjectID       string `json:"projectId"`
	Title           string `json:"title"`
	AspectRatio     string `json:"aspectRatio"`
	Resolution      string `json:"resolution"`
	StyleKey        string `json:"styleKey"`
	StylePrompt     string `json:"stylePrompt"`
	VoiceMode       string `json:"voiceMode"`
	TextModel       string `json:"textModel"`
	ImageModel      string `json:"imageModel"`
	VideoModel      string `json:"videoModel"`
	AudioModel      string `json:"audioModel"`
	WorldSummary    string `json:"worldSummary"`
	ReplaceExisting bool   `json:"replaceExisting"`
	ImportAssets    *bool  `json:"importAssets"`
}

type cachedDramaBookPreview struct {
	OrganizationID string
	UserID         string
	ExpiresAt      time.Time
	Plan           DramaBookImportPlan
}

var (
	dramaImportCacheMu sync.Mutex
	dramaImportCache   = map[string]cachedDramaBookPreview{}
)

func putDramaBookPreview(orgID, userID string, plan DramaBookImportPlan) string {
	id := newID("drimp")
	plan.PreviewID = id
	nowTime := time.Now()
	dramaImportCacheMu.Lock()
	for k, v := range dramaImportCache {
		if nowTime.After(v.ExpiresAt) {
			delete(dramaImportCache, k)
		}
	}
	dramaImportCache[id] = cachedDramaBookPreview{
		OrganizationID: orgID,
		UserID:         userID,
		ExpiresAt:      nowTime.Add(dramaImportPreviewTTL),
		Plan:           plan,
	}
	dramaImportCacheMu.Unlock()
	return id
}

func getDramaBookPreview(orgID, userID, previewID string) (DramaBookImportPlan, bool) {
	dramaImportCacheMu.Lock()
	defer dramaImportCacheMu.Unlock()
	entry, ok := dramaImportCache[strings.TrimSpace(previewID)]
	if !ok || time.Now().After(entry.ExpiresAt) {
		delete(dramaImportCache, strings.TrimSpace(previewID))
		return DramaBookImportPlan{}, false
	}
	if entry.OrganizationID != orgID || entry.UserID != userID {
		return DramaBookImportPlan{}, false
	}
	return entry.Plan, true
}

func summarizePlanForResponse(plan DramaBookImportPlan) DramaBookImportPlan {
	out := plan
	out.Volumes = make([]DramaBookImportVolume, len(plan.Volumes))
	for i, v := range plan.Volumes {
		vc := v
		vc.Chapters = make([]DramaBookImportChapter, len(v.Chapters))
		for j, ch := range v.Chapters {
			vc.Chapters[j] = DramaBookImportChapter{
				ChapterNo: ch.ChapterNo,
				Title:     ch.Title,
				Excerpt:   truncateAgentRunes(strings.ReplaceAll(strings.TrimSpace(ch.Content), "\n", " "), 120),
				WordCount: ch.WordCount,
			}
		}
		out.Volumes[i] = vc
	}
	return out
}

var googleSheetURLPattern = regexp.MustCompile(`^https://docs\.google\.com/spreadsheets/(?:u/\d+/)?d/([a-zA-Z0-9_-]+)`)

// PreviewDramaBookImport 解析上传的电子书（TXT/EPUB/DOCX/MD）、表格（XLSX/CSV）或公开 Google 表格链接，返回结构化体检预览。
func PreviewDramaBookImport(ctx context.Context, user model.AuthUser, projectID, filename string, fileBytes []byte, sourceURL string, chaptersPerVol int) (DramaBookImportPlan, error) {
	if err := RequireOrganizationWrite(user); err != nil {
		return DramaBookImportPlan{}, err
	}
	if chaptersPerVol <= 0 {
		chaptersPerVol = dramaDefaultVolChapters
	}
	if chaptersPerVol > 50 {
		chaptersPerVol = 50
	}

	var project model.DramaProject
	if pid := strings.TrimSpace(projectID); pid != "" {
		if p, ok, _ := repository.GetDramaProject(user.OrganizationID, pid); ok {
			project = p
		}
	}
	models, _ := resolveDramaModels(user, project)

	var sourceType string
	var data []byte
	var displayName string

	if u := strings.TrimSpace(sourceURL); u != "" {
		var err error
		data, displayName, err = fetchPublicGoogleSheetXLSX(ctx, u)
		if err != nil {
			return DramaBookImportPlan{}, err
		}
		sourceType = "google_sheet"
	} else {
		if len(fileBytes) == 0 {
			return DramaBookImportPlan{}, safeMessageError{message: "请上传电子书/表格文件，或粘贴公开 Google 表格链接"}
		}
		if len(fileBytes) > dramaImportMaxBytes {
			return DramaBookImportPlan{}, safeMessageError{message: "导入文件过大，请控制在 20 MB 以内"}
		}
		data = fileBytes
		displayName = strings.TrimSpace(filename)
		ext := strings.ToLower(filepath.Ext(displayName))
		switch ext {
		case ".txt":
			sourceType = "txt"
		case ".md", ".markdown":
			sourceType = "md"
		case ".epub":
			sourceType = "epub"
		case ".docx":
			sourceType = "docx"
		case ".xlsx":
			sourceType = "xlsx"
		case ".csv":
			sourceType = "csv"
		case ".pdf":
			return DramaBookImportPlan{}, safeMessageError{message: "PDF 容易包含双栏或扫描图片导致乱码，建议先另存为 TXT / DOCX / EPUB 后导入"}
		default:
			sourceType = "txt"
		}
	}

	baseTitle := strings.TrimSuffix(filepath.Base(displayName), filepath.Ext(displayName))
	if baseTitle == "" || baseTitle == "." {
		baseTitle = "导入小说"
	}

	var plan DramaBookImportPlan
	var err error
	switch sourceType {
	case "xlsx", "google_sheet":
		plan, err = parseDramaXLSXWorkbook(ctx, user, models.TextModel, data, baseTitle, sourceType, chaptersPerVol)
	case "csv":
		plan, err = parseDramaCSVWorkbook(ctx, user, models.TextModel, data, baseTitle, chaptersPerVol)
	case "epub":
		plan, err = parseDramaEPUBBook(data, baseTitle, chaptersPerVol)
	case "docx":
		plan, err = parseDramaDOCXBook(data, baseTitle, chaptersPerVol)
	default:
		text := decodeChineseOrUTFText(data)
		plan = parseDramaLinearText(text, baseTitle, sourceType, chaptersPerVol)
	}
	if err != nil {
		return DramaBookImportPlan{}, err
	}
	if len(plan.Volumes) == 0 || plan.TotalChapters == 0 {
		return DramaBookImportPlan{}, safeMessageError{message: "未能从文件中识别出有效正文章节，请检查文件内容后重试"}
	}
	if strings.TrimSpace(plan.Title) == "" {
		plan.Title = baseTitle
	}
	plan.PreviewID = putDramaBookPreview(user.OrganizationID, user.ID, plan)
	return summarizePlanForResponse(plan), nil
}

// CommitDramaBookImport 将预览确认后的分卷、章节、世界观与设定集写入剧目（可新建剧目或导入已有剧目）。
func CommitDramaBookImport(user model.AuthUser, input CommitDramaBookImportInput) (model.DramaProjectDetail, error) {
	if err := RequireOrganizationWrite(user); err != nil {
		return model.DramaProjectDetail{}, err
	}
	plan, ok := getDramaBookPreview(user.OrganizationID, user.ID, input.PreviewID)
	if !ok {
		return model.DramaProjectDetail{}, safeMessageError{message: "导入预览已过期，请重新解析文件后再确认导入"}
	}

	timestamp := now()
	var project model.DramaProject
	createdNewProject := false

	if pid := strings.TrimSpace(input.ProjectID); pid != "" {
		existing, found, err := repository.GetDramaProject(user.OrganizationID, pid)
		if err != nil {
			return model.DramaProjectDetail{}, err
		}
		if !found {
			return model.DramaProjectDetail{}, safeMessageError{message: "目标剧目不存在"}
		}
		project = existing
	} else {
		title := firstPricingNonEmpty(strings.TrimSpace(input.Title), strings.TrimSpace(plan.Title), "导入小说剧目")
		world := firstPricingNonEmpty(strings.TrimSpace(input.WorldSummary), strings.TrimSpace(plan.WorldSummary))
		aspectRatio := normalizeDramaAspectRatio(input.AspectRatio)
		resolution := normalizeDramaResolution(input.Resolution)
		styleKey, stylePrompt := resolveDramaStylePrompt(input.StyleKey, input.StylePrompt)
		voiceMode := normalizeDramaVoiceMode(input.VoiceMode)
		project = model.DramaProject{
			ID:             newID("drp"),
			OrganizationID: user.OrganizationID,
			UserID:         user.ID,
			Title:          truncateAgentRunes(title, 80),
			Description:    truncateAgentRunes(fmt.Sprintf("由原著导入（%d 卷 · %d 章 · %d 字）", len(plan.Volumes), plan.TotalChapters, plan.TotalWords), 500),
			AspectRatio:    aspectRatio,
			Resolution:     resolution,
			StyleKey:       styleKey,
			StylePrompt:    truncateAgentRunes(stylePrompt, 2000),
			WorldSummary:   truncateAgentRunes(world, 4000),
			VoiceMode:      voiceMode,
			TextModel:      strings.TrimSpace(input.TextModel),
			ImageModel:     strings.TrimSpace(input.ImageModel),
			VideoModel:     strings.TrimSpace(input.VideoModel),
			AudioModel:     strings.TrimSpace(input.AudioModel),
			CreatedAt:      timestamp,
			UpdatedAt:      timestamp,
		}
		if err := repository.SaveDramaProject(project); err != nil {
			return model.DramaProjectDetail{}, err
		}
		createdNewProject = true
	}

	// Update WorldSummary on existing project if provided or if project's WorldSummary was empty
	if !createdNewProject {
		nextWorld := strings.TrimSpace(input.WorldSummary)
		if nextWorld == "" && strings.TrimSpace(project.WorldSummary) == "" {
			nextWorld = strings.TrimSpace(plan.WorldSummary)
		}
		if nextWorld != "" {
			project.WorldSummary = truncateAgentRunes(nextWorld, 4000)
			project.UpdatedAt = timestamp
			_ = repository.SaveDramaProject(project)
		}
	}

	// Import core assets (deduplicating against existing project assets by normalized name)
	shouldImportAssets := input.ImportAssets == nil || *input.ImportAssets
	if shouldImportAssets && len(plan.Assets) > 0 {
		existingAssets, _ := repository.ListDramaAssets(user.OrganizationID, project.ID)
		seenNames := map[string]bool{}
		for _, a := range existingAssets {
			seenNames[strings.ToLower(strings.TrimSpace(a.Name))] = true
		}
		for _, na := range plan.Assets {
			name := strings.TrimSpace(na.Name)
			if name == "" || seenNames[strings.ToLower(name)] {
				continue
			}
			kind := na.Kind
			if kind != model.DramaAssetKindCharacter && kind != model.DramaAssetKindScene && kind != model.DramaAssetKindProp {
				kind = model.DramaAssetKindCharacter
			}
			cleanLock := dramaCleanVisualLock(na.LockPrompt, kind, na.Description)
			voiceID, voiceIns := "", ""
			if kind == model.DramaAssetKindCharacter {
				voiceID = strings.TrimSpace(na.VoiceID)
				voiceIns = truncateAgentRunes(strings.TrimSpace(na.VoiceInstructions), 500)
			}
			item := model.DramaAsset{
				ID:                newID("dra"),
				OrganizationID:    user.OrganizationID,
				ProjectID:         project.ID,
				Kind:              kind,
				Name:              truncateAgentRunes(name, 60),
				Description:       truncateAgentRunes(strings.TrimSpace(na.Description), 1000),
				LockPrompt:        truncateAgentRunes(cleanLock, 2000),
				VoiceID:           voiceID,
				VoiceInstructions: voiceIns,
				Status:            "idle",
				CreatedAt:         timestamp,
				UpdatedAt:         timestamp,
			}
			if err := repository.SaveDramaAsset(item, timestamp); err == nil {
				seenNames[strings.ToLower(name)] = true
			}
		}
		if savedAssets, listErr := repository.ListDramaAssets(user.OrganizationID, project.ID); listErr == nil {
			cast := applyDramaVoiceCastToSlice(savedAssets, "")
			for i := range cast {
				if cast[i] != savedAssets[i] {
					_ = repository.SaveDramaAsset(cast[i], timestamp)
				}
			}
		}
	}

	if input.ReplaceExisting {
		_ = repository.DeleteProjectVolumesAndChapters(user.OrganizationID, project.ID)
	}
	existingVols, _ := repository.ListDramaVolumes(user.OrganizationID, project.ID)
	volOffset := len(existingVols)

	for _, v := range plan.Volumes {
		volNo := volOffset + v.VolumeNo
		if volNo <= 0 {
			volNo = volOffset + 1
		}
		vol := model.DramaVolume{
			ID:             newID("drv"),
			OrganizationID: user.OrganizationID,
			ProjectID:      project.ID,
			VolumeNo:       volNo,
			Title:          truncateAgentRunes(firstPricingNonEmpty(strings.TrimSpace(v.Title), fmt.Sprintf("第 %d 卷", volNo)), 100),
			Outline:        truncateAgentRunes(strings.TrimSpace(v.Outline), 4000),
			Highlights:     truncateAgentRunes(strings.TrimSpace(v.Highlights), 6000),
			PaceMode:       "fast",
			Status:         "raw",
			CreatedAt:      timestamp,
			UpdatedAt:      timestamp,
		}
		if err := repository.SaveDramaVolume(vol); err != nil {
			return model.DramaProjectDetail{}, err
		}
		chapters := make([]model.DramaSourceChapter, 0, len(v.Chapters))
		for idx, ch := range v.Chapters {
			content := strings.TrimSpace(ch.Content)
			if content == "" {
				continue
			}
			chNo := ch.ChapterNo
			if chNo <= 0 {
				chNo = idx + 1
			}
			chapters = append(chapters, model.DramaSourceChapter{
				ID:             newID("drc"),
				OrganizationID: user.OrganizationID,
				ProjectID:      project.ID,
				VolumeID:       vol.ID,
				ChapterNo:      chNo,
				Title:          truncateAgentRunes(firstPricingNonEmpty(strings.TrimSpace(ch.Title), fmt.Sprintf("第 %d 章", chNo)), 120),
				Content:        content,
				WordCount:      countDramaWords(content),
				CreatedAt:      timestamp,
				UpdatedAt:      timestamp,
			})
		}
		if err := repository.SaveDramaSourceChapters(chapters); err != nil {
			return model.DramaProjectDetail{}, err
		}
	}

	return GetDramaProjectDetail(user, project.ID)
}

func fetchPublicGoogleSheetXLSX(ctx context.Context, rawURL string) ([]byte, string, error) {
	m := googleSheetURLPattern.FindStringSubmatch(strings.TrimSpace(rawURL))
	if len(m) < 2 {
		return nil, "", safeMessageError{message: "请粘贴有效的 Google 表格链接（格式如 https://docs.google.com/spreadsheets/d/...）"}
	}
	exportURL := fmt.Sprintf("https://docs.google.com/spreadsheets/d/%s/export?format=xlsx", m[1])
	reqCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, exportURL, nil)
	if err != nil {
		return nil, "", safeMessageError{message: "Google 表格链接构造失败"}
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; HuantuDramaImporter/1.0)")
	client := &http.Client{Timeout: 25 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", safeMessageError{message: "无法连接到 Google 表格导出服务，建议在表格中点「文件 → 下载 → .xlsx」后直接上传导入"}
	}
	defer resp.Body.Close()

	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden || strings.Contains(ct, "text/html") {
		return nil, "", safeMessageError{message: "该 Google 表格未开启公开只读权限：请在表格右上角「共享」设为「知道链接的任何人均可查看」，或点「文件 → 下载 → .xlsx」后直接拖入上传"}
	}
	if resp.StatusCode != http.StatusOK {
		return nil, "", safeMessageError{message: fmt.Sprintf("读取 Google 表格失败（HTTP %d），请稍后重试或下载 .xlsx 后上传", resp.StatusCode)}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, dramaImportMaxBytes+1))
	if err != nil {
		return nil, "", safeMessageError{message: "读取 Google 表格数据失败"}
	}
	if len(body) > dramaImportMaxBytes {
		return nil, "", safeMessageError{message: "表格文件超过 20 MB 上限，请分卷导出后导入"}
	}
	if len(body) < 4 || body[0] != 'P' || body[1] != 'K' {
		return nil, "", safeMessageError{message: "该 Google 表格未返回有效 Excel 文件（可能需要登录权限），请设为公开只读或下载 .xlsx 上传"}
	}
	name := "Google表格导入"
	if cd := resp.Header.Get("Content-Disposition"); cd != "" {
		if idx := strings.Index(cd, "filename*=UTF-8''"); idx >= 0 {
			rawName := cd[idx+len("filename*=UTF-8''"):]
			if semi := strings.Index(rawName, ";"); semi >= 0 {
				rawName = rawName[:semi]
			}
			if decoded := strings.TrimSpace(rawName); decoded != "" {
				name = decoded
			}
		}
	}
	return body, name, nil
}

// --- Encoding & Text Helpers ---

func decodeChineseOrUTFText(data []byte) string {
	// UTF-8 BOM
	if bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}) {
		return normalizeBookNewlines(string(data[3:]))
	}
	// UTF-16 LE/BE BOM
	if bytes.HasPrefix(data, []byte{0xFF, 0xFE}) || bytes.HasPrefix(data, []byte{0xFE, 0xFF}) {
		dec := unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewDecoder()
		if out, _, err := transform.Bytes(dec, data); err == nil {
			return normalizeBookNewlines(string(out))
		}
	}
	if utf8.Valid(data) {
		return normalizeBookNewlines(string(data))
	}
	// GB18030 is a strict superset of GBK & GB2312
	dec := simplifiedchinese.GB18030.NewDecoder()
	if out, _, err := transform.Bytes(dec, data); err == nil {
		return normalizeBookNewlines(string(out))
	}
	return normalizeBookNewlines(string(data))
}

func normalizeBookNewlines(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return s
}

func countDramaWords(s string) int {
	n := 0
	for _, r := range s {
		if r > ' ' && r != '\u3000' {
			n++
		}
	}
	return n
}

// --- Layer 1 & 2: Multi-Sheet Workbook Parser (XLSX / CSV / Google Sheets) ---

type workbookSubTable struct {
	BlockID      string
	SheetName    string
	SectionTitle string
	Headers      []string
	Rows         [][]string
	IsKeyValue   bool
}

type workbookRecipeBlock struct {
	BlockID      string `json:"blockId"`
	Role         string `json:"role"` // world | volumes | assets | highlights | chapters | ignore
	AssetKind    string `json:"assetKind"`
	VolumeCol    int    `json:"volumeCol"`
	ChapterNoCol int    `json:"chapterNoCol"`
	TitleCol     int    `json:"titleCol"`
	ContentCol   int    `json:"contentCol"`
	NameCol      int    `json:"nameCol"`
	DescCols     []int  `json:"descCols"`
}

type workbookRecipe struct {
	BookTitle string                `json:"bookTitle"`
	Blocks    []workbookRecipeBlock `json:"blocks"`
}

func parseDramaXLSXWorkbook(ctx context.Context, user model.AuthUser, textModel string, data []byte, fallbackTitle, sourceType string, chaptersPerVol int) (DramaBookImportPlan, error) {
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		return DramaBookImportPlan{}, safeMessageError{message: "无法解析 Excel 文件，请确认为标准 .xlsx 格式"}
	}
	defer func() { _ = f.Close() }()

	var allBlocks []workbookSubTable
	sheetNames := f.GetSheetList()
	for sIdx, sheet := range sheetNames {
		rows, rErr := f.GetRows(sheet)
		if rErr != nil || len(rows) == 0 {
			continue
		}
		blocks := splitSheetIntoSubTables(sheet, sIdx, rows)
		allBlocks = append(allBlocks, blocks...)
	}
	if len(allBlocks) == 0 {
		return DramaBookImportPlan{}, safeMessageError{message: "表格中未找到有效数据行"}
	}
	return assembleWorkbookPlan(ctx, user, textModel, allBlocks, fallbackTitle, sourceType, chaptersPerVol)
}

func parseDramaCSVWorkbook(ctx context.Context, user model.AuthUser, textModel string, data []byte, fallbackTitle string, chaptersPerVol int) (DramaBookImportPlan, error) {
	text := decodeChineseOrUTFText(data)
	reader := csv.NewReader(strings.NewReader(text))
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	rows, err := reader.ReadAll()
	if err != nil || len(rows) == 0 {
		return DramaBookImportPlan{}, safeMessageError{message: "无法解析 CSV 文件或文件为空"}
	}
	blocks := splitSheetIntoSubTables(fallbackTitle, 0, rows)
	return assembleWorkbookPlan(ctx, user, textModel, blocks, fallbackTitle, "csv", chaptersPerVol)
}

func trimSheetRow(row []string) []string {
	end := len(row)
	for end > 0 && strings.TrimSpace(row[end-1]) == "" {
		end--
	}
	out := make([]string, end)
	for i := 0; i < end; i++ {
		out[i] = strings.TrimSpace(row[i])
	}
	return out
}

func nonEmptyCellCount(row []string) int {
	n := 0
	for _, c := range row {
		if strings.TrimSpace(c) != "" {
			n++
		}
	}
	return n
}

func looksLikeSummaryMetricRow(row []string) bool {
	if len(row) < 4 {
		return false
	}
	joined := strings.Join(row, " ")
	if containsAny(joined, "更新说明", "总字数", "已归档", "总章数", "预估总字数", "待写作") {
		for _, c := range row {
			if _, err := strconv.Atoi(strings.TrimSpace(c)); err == nil {
				return true
			}
			if strings.Contains(c, "完成") && strings.Contains(c, "%") {
				return true
			}
		}
	}
	return false
}

// splitSheetIntoSubTables 将单个工作表按空行和分组标题拆成独立的逻辑子表，跳过顶部标题横幅与统计摘要行。
func splitSheetIntoSubTables(sheetName string, sheetIdx int, rawRows [][]string) []workbookSubTable {
	var chunks [][][]string
	var cur [][]string
	for _, raw := range rawRows {
		row := trimSheetRow(raw)
		if nonEmptyCellCount(row) == 0 {
			if len(cur) > 0 {
				chunks = append(chunks, cur)
				cur = nil
			}
			continue
		}
		cur = append(cur, row)
	}
	if len(cur) > 0 {
		chunks = append(chunks, cur)
	}

	var tables []workbookSubTable
	pendingTitle := ""
	blockCounter := 0
	for _, chunk := range chunks {
		// Strip leading banner / section heading rows (single non-empty cell)
		start := 0
		for start < len(chunk) && nonEmptyCellCount(chunk[start]) == 1 {
			cell := ""
			for _, c := range chunk[start] {
				if c != "" {
					cell = c
					break
				}
			}
			if pendingTitle == "" {
				pendingTitle = cell
			} else if len([]rune(cell)) <= 40 {
				pendingTitle = cell
			}
			start++
		}
		if start >= len(chunk) {
			continue
		}
		rest := chunk[start:]
		// Skip standalone stats bar (e.g. 已归档章数 | 10 | 总字数统计 | 15545)
		if len(rest) == 1 && looksLikeSummaryMetricRow(rest[0]) {
			continue
		}
		if len(rest) >= 2 && looksLikeSummaryMetricRow(rest[0]) {
			rest = rest[1:]
		}
		if len(rest) == 0 {
			continue
		}

		// Detect whether this block is a key-value sheet (mostly 2 cols, or header has long prose / key-value pair)
		isKV := false
		header := rest[0]
		dataRows := rest[1:]
		if len(dataRows) == 0 {
			isKV = true
			dataRows = rest
			header = nil
		} else if vals := nonEmptyCells(header); len(vals) <= 2 {
			firstCol := ""
			secondCol := ""
			if len(vals) > 0 {
				firstCol = vals[0]
			}
			if len(vals) > 1 {
				secondCol = vals[1]
			}
			// Check if row 0 is already a real KV pair (e.g. "书名 | 《野猪突刺》") rather than column headers
			if len([]rune(firstCol)) > 14 || len([]rune(secondCol)) > 16 || containsAny(firstCol, "书名", "作品", "定位", "体量", "简介", "核心", "世界观") || strings.Contains(secondCol, "《") {
				isKV = true
				dataRows = rest
				header = nil
			}
		}

		blockCounter++
		tables = append(tables, workbookSubTable{
			BlockID:      fmt.Sprintf("s%d_b%d", sheetIdx, blockCounter),
			SheetName:    sheetName,
			SectionTitle: pendingTitle,
			Headers:      header,
			Rows:         dataRows,
			IsKeyValue:   isKV,
		})
		pendingTitle = ""
	}
	return tables
}

func assembleWorkbookPlan(ctx context.Context, user model.AuthUser, textModel string, blocks []workbookSubTable, fallbackTitle, sourceType string, chaptersPerVol int) (DramaBookImportPlan, error) {
	// Route blocks via lightweight AI sample classifier (falls back cleanly to deterministic heuristics)
	recipe := inferWorkbookRecipeHeuristic(blocks, fallbackTitle)
	if textModel != "" {
		if aiRecipe, err := inferWorkbookRecipeWithLLM(ctx, user, textModel, blocks); err == nil && len(aiRecipe.Blocks) > 0 {
			recipe = mergeWorkbookRecipes(aiRecipe, recipe)
		}
	}

	plan := DramaBookImportPlan{
		SourceType: sourceType,
		Title:      firstPricingNonEmpty(strings.TrimSpace(recipe.BookTitle), fallbackTitle),
	}

	recipeByID := make(map[string]workbookRecipeBlock, len(recipe.Blocks))
	for _, rb := range recipe.Blocks {
		recipeByID[rb.BlockID] = rb
	}

	// Guard against misclassifying short chapter-outline ("细纲"/"分章大纲") sheets as prose chapters
	hasProseChapterBlock := false
	for _, blk := range blocks {
		if rb, ok := recipeByID[blk.BlockID]; ok && rb.Role == "chapters" {
			if avgColumnRunes(blk.Rows, rb.ContentCol) >= 250 {
				hasProseChapterBlock = true
				break
			}
		}
	}
	for _, blk := range blocks {
		rb, ok := recipeByID[blk.BlockID]
		if !ok || rb.Role != "chapters" {
			continue
		}
		sheetSectionLower := strings.ToLower(blk.SheetName + " " + blk.SectionTitle)
		headersLower := strings.ToLower(strings.Join(blk.Headers, " "))
		avgContent := avgColumnRunes(blk.Rows, rb.ContentCol)
		isOutlineSheet := containsAny(sheetSectionLower, "细纲", "分章大纲", "章节大纲", "剧情大纲", "章节规划", "目录规划") && !containsAny(headersLower, "正文", "全文")
		if isOutlineSheet || (hasProseChapterBlock && avgContent < 180) {
			rb.Role = "highlights"
			recipeByID[blk.BlockID] = rb
		}
	}

	// Guard against mixing active prose sheets with legacy/draft/backup sheets in the same workbook
	hasPrimaryChapterBlock := false
	for _, blk := range blocks {
		rb, ok := recipeByID[blk.BlockID]
		if !ok || rb.Role != "chapters" {
			continue
		}
		if !looksLikeLegacyDraftSheet(blk.SheetName + " " + blk.SectionTitle) {
			hasPrimaryChapterBlock = true
			break
		}
	}
	if hasPrimaryChapterBlock {
		skippedDrafts := map[string]bool{}
		for _, blk := range blocks {
			rb, ok := recipeByID[blk.BlockID]
			if !ok || rb.Role != "chapters" {
				continue
			}
			if looksLikeLegacyDraftSheet(blk.SheetName + " " + blk.SectionTitle) {
				rb.Role = "ignore"
				recipeByID[blk.BlockID] = rb
				if !skippedDrafts[blk.SheetName] {
					skippedDrafts[blk.SheetName] = true
					plan.Warnings = append(plan.Warnings, fmt.Sprintf("检测到正式正文表与旧版/草稿表「%s」并存，已自动跳过旧版草稿表避免章节重复与时间线冲突", blk.SheetName))
				}
			}
		}
	}

	var worldParts []string
	var highlightRows []struct {
		volRef string
		text   string
	}
	type rawChapterRow struct {
		volRef    string
		chapterNo int
		title     string
		content   string
	}
	var chapterRows []rawChapterRow
	seenAssets := map[string]bool{}

	// Pass 1: World, Volumes, Assets, Highlights, Chapters extraction using exact column indices
	for _, blk := range blocks {
		rb, ok := recipeByID[blk.BlockID]
		if !ok || rb.Role == "ignore" {
			continue
		}
		switch rb.Role {
		case "world":
			var lines []string
			if blk.SectionTitle != "" {
				lines = append(lines, "【"+blk.SectionTitle+"】")
			} else if blk.SheetName != "" {
				lines = append(lines, "【"+blk.SheetName+"】")
			}
			for _, row := range blk.Rows {
				if blk.IsKeyValue || len(blk.Headers) == 0 {
					vals := nonEmptyCells(row)
					if len(vals) >= 2 {
						if strings.Contains(vals[0], "书名") && plan.Title == fallbackTitle {
							plan.Title = strings.Trim(vals[1], "《》「」 ")
						}
						lines = append(lines, vals[0]+"："+strings.Join(vals[1:], " | "))
					} else if len(vals) == 1 {
						lines = append(lines, vals[0])
					}
				} else {
					var pairs []string
					for ci, val := range row {
						if val == "" {
							continue
						}
						h := ""
						if ci < len(blk.Headers) {
							h = blk.Headers[ci]
						}
						if h != "" {
							pairs = append(pairs, h+"="+val)
						} else {
							pairs = append(pairs, val)
						}
					}
					if len(pairs) > 0 {
						lines = append(lines, "- "+strings.Join(pairs, "；"))
					}
				}
			}
			if len(lines) > 0 {
				worldParts = append(worldParts, strings.Join(lines, "\n"))
			}

		case "volumes":
			for rIdx, row := range blk.Rows {
				volLabel := cellAt(row, rb.VolumeCol)
				title := cellAt(row, rb.TitleCol)
				if volLabel == "" && title == "" {
					continue
				}
				fullTitle := title
				if volLabel != "" && title != "" && !strings.Contains(title, volLabel) {
					fullTitle = volLabel + " · " + title
				} else if fullTitle == "" {
					fullTitle = volLabel
				}
				var outlineParts []string
				descCols := rb.DescCols
				if len(descCols) == 0 {
					for ci := range row {
						if ci != rb.VolumeCol && ci != rb.TitleCol {
							descCols = append(descCols, ci)
						}
					}
				}
				for _, ci := range descCols {
					val := cellAt(row, ci)
					if val == "" {
						continue
					}
					if ci < len(blk.Headers) && blk.Headers[ci] != "" {
						outlineParts = append(outlineParts, blk.Headers[ci]+"："+val)
					} else {
						outlineParts = append(outlineParts, val)
					}
				}
				volNo := parseOrdinalInt(volLabel)
				if volNo <= 0 {
					volNo = rIdx + 1
				}
				plan.Volumes = append(plan.Volumes, DramaBookImportVolume{
					VolumeNo: volNo,
					Title:    fullTitle,
					Outline:  strings.Join(outlineParts, "\n"),
				})
			}

		case "assets":
			kind := model.DramaAssetKind(strings.ToLower(strings.TrimSpace(rb.AssetKind)))
			if kind != model.DramaAssetKindCharacter && kind != model.DramaAssetKindScene && kind != model.DramaAssetKindProp {
				kind = model.DramaAssetKindCharacter
			}
			for _, row := range blk.Rows {
				name := cellAt(row, rb.NameCol)
				if name == "" {
					continue
				}
				key := strings.ToLower(name)
				if seenAssets[key] {
					continue
				}
				seenAssets[key] = true
				var descParts []string
				descCols := rb.DescCols
				if len(descCols) == 0 {
					for ci := range row {
						if ci != rb.NameCol {
							descCols = append(descCols, ci)
						}
					}
				}
				for _, ci := range descCols {
					val := cellAt(row, ci)
					if val == "" {
						continue
					}
					if ci < len(blk.Headers) && blk.Headers[ci] != "" {
						descParts = append(descParts, blk.Headers[ci]+"："+val)
					} else {
						descParts = append(descParts, val)
					}
				}
				desc := strings.Join(descParts, "；")
				plan.Assets = append(plan.Assets, DramaBookImportAsset{
					Kind:        kind,
					Name:        truncateAgentRunes(name, 60),
					Description: truncateAgentRunes(desc, 1000),
					LockPrompt:  truncateAgentRunes(dramaCleanVisualLock(desc, kind, desc), 1000),
				})
			}

		case "highlights":
			fallbackVolRef := strings.TrimSpace(blk.SheetName + " " + blk.SectionTitle)
			for _, row := range blk.Rows {
				volRef := cellAt(row, rb.VolumeCol)
				if volRef == "" {
					volRef = fallbackVolRef
				}
				title := cellAt(row, rb.TitleCol)
				var parts []string
				if title != "" {
					parts = append(parts, "【"+title+"】")
				}
				descCols := rb.DescCols
				if len(descCols) == 0 {
					for ci := range row {
						if ci != rb.VolumeCol && ci != rb.TitleCol && ci != rb.ChapterNoCol {
							descCols = append(descCols, ci)
						}
					}
				}
				for _, ci := range descCols {
					val := cellAt(row, ci)
					if val == "" {
						continue
					}
					if ci < len(blk.Headers) && blk.Headers[ci] != "" {
						parts = append(parts, blk.Headers[ci]+"："+val)
					} else {
						parts = append(parts, val)
					}
				}
				if len(parts) > 0 {
					highlightRows = append(highlightRows, struct {
						volRef string
						text   string
					}{volRef: volRef, text: strings.Join(parts, " | ")})
				}
			}

		case "chapters":
			for idx, row := range blk.Rows {
				content := cellAt(row, rb.ContentCol)
				if countDramaWords(content) < 30 {
					continue // Skip empty template/placeholder chapter rows
				}
				volRef := cellAt(row, rb.VolumeCol)
				chNoStr := cellAt(row, rb.ChapterNoCol)
				title := cellAt(row, rb.TitleCol)
				chNo := parseOrdinalInt(chNoStr)
				if chNo <= 0 {
					chNo = idx + 1
				}
				if title == "" {
					title = firstPricingNonEmpty(chNoStr, fmt.Sprintf("第 %d 章", chNo))
				}
				chapterRows = append(chapterRows, rawChapterRow{
					volRef:    volRef,
					chapterNo: chNo,
					title:     title,
					content:   content,
				})
			}
		}
	}

	plan.WorldSummary = truncateAgentRunes(strings.Join(worldParts, "\n\n"), 4000)

	// Attach chapters to matching volumes (fuzzy matching by volumeNo OR title substring)
	if len(plan.Volumes) == 0 && len(chapterRows) > 0 {
		// Group chapters by volRef if present, otherwise auto-chunk by chaptersPerVol
		hasVolRefs := false
		for _, ch := range chapterRows {
			if ch.volRef != "" {
				hasVolRefs = true
				break
			}
		}
		if hasVolRefs {
			volIdxByRef := map[string]int{}
			for _, ch := range chapterRows {
				ref := firstPricingNonEmpty(ch.volRef, "第一卷")
				vi, exists := volIdxByRef[ref]
				if !exists {
					vi = len(plan.Volumes)
					volIdxByRef[ref] = vi
					plan.Volumes = append(plan.Volumes, DramaBookImportVolume{
						VolumeNo: vi + 1,
						Title:    ref,
					})
				}
				plan.Volumes[vi].Chapters = append(plan.Volumes[vi].Chapters, DramaBookImportChapter{
					ChapterNo: ch.chapterNo,
					Title:     ch.title,
					Content:   ch.content,
					WordCount: countDramaWords(ch.content),
				})
			}
		} else {
			chapters := make([]DramaBookImportChapter, 0, len(chapterRows))
			for _, ch := range chapterRows {
				chapters = append(chapters, DramaBookImportChapter{
					ChapterNo: ch.chapterNo,
					Title:     ch.title,
					Content:   ch.content,
					WordCount: countDramaWords(ch.content),
				})
			}
			plan.Volumes = groupChaptersIntoVolumes(chapters, chaptersPerVol)
		}
	} else {
		for _, ch := range chapterRows {
			vi := matchVolumeIndex(plan.Volumes, ch.volRef)
			if vi < 0 {
				if ch.volRef != "" {
					vi = len(plan.Volumes)
					plan.Volumes = append(plan.Volumes, DramaBookImportVolume{
						VolumeNo: vi + 1,
						Title:    ch.volRef,
					})
				} else if len(plan.Volumes) > 0 {
					vi = len(plan.Volumes) - 1
				} else {
					vi = 0
					plan.Volumes = append(plan.Volumes, DramaBookImportVolume{VolumeNo: 1, Title: "第一卷"})
				}
			}
			plan.Volumes[vi].Chapters = append(plan.Volumes[vi].Chapters, DramaBookImportChapter{
				ChapterNo: ch.chapterNo,
				Title:     ch.title,
				Content:   ch.content,
				WordCount: countDramaWords(ch.content),
			})
		}
	}

	// Attach highlights to matching volumes
	for _, hl := range highlightRows {
		vi := matchVolumeIndex(plan.Volumes, hl.volRef)
		if vi < 0 && len(plan.Volumes) > 0 {
			vi = 0
		}
		if vi >= 0 {
			if plan.Volumes[vi].Highlights != "" {
				plan.Volumes[vi].Highlights += "\n"
			}
			plan.Volumes[vi].Highlights += "- " + hl.text
		}
	}

	// Recompute counts, deduplicate duplicate chapters inside each volume, and filter empty volumes
	totalChapters := 0
	totalWords := 0
	dedupDropped := 0
	kept := make([]DramaBookImportVolume, 0, len(plan.Volumes))
	for _, v := range plan.Volumes {
		if len(v.Chapters) == 0 && strings.TrimSpace(v.Outline) == "" {
			continue
		}
		deduped, dropped := deduplicateImportedChapters(v.Chapters)
		v.Chapters = deduped
		dedupDropped += dropped
		vw := 0
		for _, ch := range v.Chapters {
			vw += ch.WordCount
		}
		v.WordCount = vw
		v.VolumeNo = len(kept) + 1
		kept = append(kept, v)
		totalChapters += len(v.Chapters)
		totalWords += vw
	}
	if dedupDropped > 0 {
		plan.Warnings = append(plan.Warnings, fmt.Sprintf("已自动合并去重 %d 个重复章号/同名章节（优先保留字数更完整的正文版本）", dedupDropped))
	}
	plan.Volumes = kept
	plan.TotalChapters = totalChapters
	plan.TotalWords = totalWords
	if textModel != "" && len(plan.Assets) > 0 {
		plan.Assets = enrichImportedAssetsVisualLocks(ctx, user, textModel, plan.Title, plan.WorldSummary, plan.Assets)
	}
	return plan, nil
}

func inferWorkbookRecipeWithLLM(ctx context.Context, user model.AuthUser, textModel string, blocks []workbookSubTable) (workbookRecipe, error) {
	var sampleLines []string
	for _, blk := range blocks {
		if len(sampleLines) >= 16 {
			break
		}
		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("blockId=%s | sheet=%s | section=%s | rows=%d | isKV=%v\n", blk.BlockID, blk.SheetName, blk.SectionTitle, len(blk.Rows), blk.IsKeyValue))
		if len(blk.Headers) > 0 {
			hdrs := make([]string, len(blk.Headers))
			for i, h := range blk.Headers {
				hdrs[i] = fmt.Sprintf("[%d]%s", i, truncateAgentRunes(h, 24))
			}
			sb.WriteString("headers: " + strings.Join(hdrs, ", ") + "\n")
		}
		limit := min(2, len(blk.Rows))
		for r := 0; r < limit; r++ {
			cells := make([]string, len(blk.Rows[r]))
			for ci, c := range blk.Rows[r] {
				cells[ci] = fmt.Sprintf("[%d]%s", ci, truncateAgentRunes(strings.ReplaceAll(c, "\n", " "), 45))
			}
			sb.WriteString(fmt.Sprintf("row%d: %s\n", r+1, strings.Join(cells, " | ")))
		}
		sampleLines = append(sampleLines, sb.String())
	}

	sysPrompt := `你是小说与短剧工作簿结构识别助手。根据各工作表子表的表名、表头与前 2 行样本，输出精确的列索引映射 JSON 配方。

角色 role 仅允许以下 6 种：
- "world"：作品总览、世界观、修炼/进阶体系、势力架构说明
- "volumes"：分卷大纲/卷纲规划（每行一卷）
- "assets"：具体角色、场景或道具清单（每行一个可定妆的具体人物/场景/道具；注意宏大势力架构放 world 不要放 assets）
- "highlights"：名场面、重点戏份参考、分卷细纲 / 章节大纲（每行仅几十字剧情梗概与钩子，不含完整正文）
- "chapters"：小说完整正文章节库或完整分集剧本文本（每行含数百至数千字大段正文，通常有「正文/全文/剧本」列；切勿把「细纲」「大纲」「规划表」标为 chapters）
- "ignore"：统计说明或无用杂表

列索引从 0 开始，不存在的列填 -1。只输出合法 JSON，不要 Markdown 代码块。

JSON 结构：
{
  "bookTitle": "提取出的纯书名（不带书名号）",
  "blocks": [
    {
      "blockId": "s0_b1",
      "role": "world|volumes|assets|highlights|chapters|ignore",
      "assetKind": "character|scene|prop",
      "volumeCol": -1,
      "chapterNoCol": -1,
      "titleCol": -1,
      "contentCol": -1,
      "nameCol": -1,
      "descCols": []
    }
  ]
}`

	raw, err := callDramaTextLLM(ctx, user, textModel, sysPrompt, strings.Join(sampleLines, "\n---\n"), "drama-wb:"+newID("wb"))
	if err != nil {
		return workbookRecipe{}, err
	}
	start, end := strings.Index(raw, "{"), strings.LastIndex(raw, "}")
	if start < 0 || end <= start {
		return workbookRecipe{}, fmt.Errorf("invalid workbook recipe json")
	}
	var out workbookRecipe
	if err := json.Unmarshal([]byte(raw[start:end+1]), &out); err != nil {
		return workbookRecipe{}, err
	}
	return out, nil
}

func mergeWorkbookRecipes(primary, fallback workbookRecipe) workbookRecipe {
	fbMap := make(map[string]workbookRecipeBlock, len(fallback.Blocks))
	for _, b := range fallback.Blocks {
		fbMap[b.BlockID] = b
	}
	seen := map[string]bool{}
	merged := workbookRecipe{
		BookTitle: firstPricingNonEmpty(strings.TrimSpace(primary.BookTitle), fallback.BookTitle),
	}
	for _, b := range primary.Blocks {
		seen[b.BlockID] = true
		if b.Role == "" {
			if fb, ok := fbMap[b.BlockID]; ok {
				b = fb
			}
		}
		merged.Blocks = append(merged.Blocks, b)
	}
	for _, fb := range fallback.Blocks {
		if !seen[fb.BlockID] {
			merged.Blocks = append(merged.Blocks, fb)
		}
	}
	return merged
}

func inferWorkbookRecipeHeuristic(blocks []workbookSubTable, fallbackTitle string) workbookRecipe {
	recipe := workbookRecipe{BookTitle: fallbackTitle}
	for _, blk := range blocks {
		label := strings.ToLower(blk.SheetName + " " + blk.SectionTitle + " " + strings.Join(blk.Headers, " "))
		rb := workbookRecipeBlock{
			BlockID:      blk.BlockID,
			Role:         "ignore",
			VolumeCol:    -1,
			ChapterNoCol: -1,
			TitleCol:     -1,
			ContentCol:   -1,
			NameCol:      -1,
		}
		headersLabel := strings.ToLower(strings.Join(blk.Headers, " "))
		hasProseHeader := containsAny(headersLabel, "正文", "全文", "剧本内容", "故事文本")
		switch {
		case containsAny(label, "细纲", "分章大纲", "章节大纲", "剧情大纲", "章节规划", "目录规划") && !hasProseHeader:
			rb.Role = "highlights"
			rb.VolumeCol = findHeaderCol(blk.Headers, "卷", "volume")
			rb.TitleCol = findHeaderCol(blk.Headers, "暂定名", "标题", "章名", "名称")
			rb.ChapterNoCol = findHeaderCol(blk.Headers, "章号", "编号", "序号")
		case containsAny(label, "正文", "章节", "content", "chapter", "剧本内容", "故事文本") && !containsAny(label, "名场面", "细纲", "大纲"):
			rb.Role = "chapters"
			rb.VolumeCol = findHeaderCol(blk.Headers, "卷", "volume")
			rb.ChapterNoCol = findHeaderCol(blk.Headers, "章号", "序号", "编号", "集号", "chapter")
			rb.TitleCol = findHeaderCol(blk.Headers, "标题", "章名", "title", "名称")
			rb.ContentCol = findHeaderCol(blk.Headers, "正文", "内容", "剧本", "text", "content", "故事")
			if rb.ContentCol < 0 {
				rb.ContentCol = widestColumnIndex(blk.Rows)
			}
		case containsAny(label, "名场面", "高光", "重点场"):
			rb.Role = "highlights"
			rb.VolumeCol = findHeaderCol(blk.Headers, "卷", "volume")
			rb.TitleCol = findHeaderCol(blk.Headers, "名称", "标题", "场面")
			rb.ChapterNoCol = findHeaderCol(blk.Headers, "编号", "序号")
		case containsAny(label, "卷纲", "分卷", "大纲规划"):
			rb.Role = "volumes"
			rb.VolumeCol = findHeaderCol(blk.Headers, "卷序", "卷号", "序号")
			rb.TitleCol = findHeaderCol(blk.Headers, "卷名", "标题", "名称")
			if rb.VolumeCol < 0 && len(blk.Headers) > 0 {
				rb.VolumeCol = 0
			}
			if rb.TitleCol < 0 && len(blk.Headers) > 1 {
				rb.TitleCol = 1
			}
		case containsAny(label, "势力", "反派架构", "总览", "世界观", "体系", "背景") && !containsAny(label, "主角与主要配角"):
			rb.Role = "world"
		case containsAny(label, "角色", "人物", "配角", "场景", "道具"):
			rb.Role = "assets"
			if containsAny(label, "场景") && !containsAny(label, "角色", "人物") {
				rb.AssetKind = "scene"
			} else if containsAny(label, "道具") && !containsAny(label, "角色", "人物") {
				rb.AssetKind = "prop"
			} else {
				rb.AssetKind = "character"
			}
			rb.NameCol = findHeaderCol(blk.Headers, "角色", "人物", "名称", "姓名", "name")
			if rb.NameCol < 0 {
				rb.NameCol = 0
			}
		case blk.IsKeyValue:
			rb.Role = "world"
		default:
			// Fallback: if any column has long text (> 300 runes avg), treat as chapters!
			widest := widestColumnIndex(blk.Rows)
			if widest >= 0 && avgColumnRunes(blk.Rows, widest) >= 200 {
				rb.Role = "chapters"
				rb.ContentCol = widest
				if widest > 0 {
					rb.TitleCol = widest - 1
				}
			} else {
				rb.Role = "world"
			}
		}
		recipe.Blocks = append(recipe.Blocks, rb)
	}
	return recipe
}

// --- Layer 1 & 2: EPUB / DOCX / TXT / MD Linear Parsers ---

func parseDramaEPUBBook(data []byte, fallbackTitle string, chaptersPerVol int) (DramaBookImportPlan, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return DramaBookImportPlan{}, safeMessageError{message: "无法打开 EPUB 文件，请确认文件完整未加密"}
	}
	files := map[string]*zip.File{}
	for _, f := range zr.File {
		files[strings.TrimPrefix(path.Clean(f.Name), "/")] = f
	}
	readZip := func(p string) ([]byte, error) {
		f, ok := files[strings.TrimPrefix(path.Clean(p), "/")]
		if !ok {
			return nil, fmt.Errorf("missing %s", p)
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		return io.ReadAll(io.LimitReader(rc, dramaImportMaxBytes))
	}

	containerXML, err := readZip("META-INF/container.xml")
	if err != nil {
		return DramaBookImportPlan{}, safeMessageError{message: "EPUB 缺少 container.xml 元信息"}
	}
	var container struct {
		Rootfiles []struct {
			FullPath string `xml:"full-path,attr"`
		} `xml:"rootfiles>rootfile"`
	}
	if err := xml.Unmarshal(containerXML, &container); err != nil || len(container.Rootfiles) == 0 {
		return DramaBookImportPlan{}, safeMessageError{message: "EPUB 目录结构解析失败"}
	}
	opfPath := container.Rootfiles[0].FullPath
	opfDir := path.Dir(opfPath)
	opfXML, err := readZip(opfPath)
	if err != nil {
		return DramaBookImportPlan{}, safeMessageError{message: "EPUB 缺少 OPF 清单文件"}
	}

	var opf struct {
		Title    string `xml:"metadata>title"`
		Manifest []struct {
			ID        string `xml:"id,attr"`
			Href      string `xml:"href,attr"`
			MediaType string `xml:"media-type,attr"`
		} `xml:"manifest>item"`
		Spine []struct {
			IDRef string `xml:"idref,attr"`
		} `xml:"spine>itemref"`
	}
	if err := xml.Unmarshal(opfXML, &opf); err != nil {
		return DramaBookImportPlan{}, safeMessageError{message: "EPUB 清单 XML 解析失败"}
	}
	bookTitle := firstPricingNonEmpty(strings.TrimSpace(opf.Title), fallbackTitle)
	hrefByID := map[string]string{}
	for _, m := range opf.Manifest {
		hrefByID[m.ID] = m.Href
	}

	var sections []DramaBookImportChapter
	var combinedText strings.Builder
	for _, itemRef := range opf.Spine {
		href := hrefByID[itemRef.IDRef]
		if href == "" {
			continue
		}
		fullPath := href
		if opfDir != "." && opfDir != "" {
			fullPath = path.Join(opfDir, href)
		}
		rawHTML, rErr := readZip(fullPath)
		if rErr != nil {
			continue
		}
		heading, body := extractHTMLHeadingAndText(rawHTML)
		if countDramaWords(body) < 80 {
			continue
		}
		if heading != "" {
			combinedText.WriteString(heading + "\n")
		}
		combinedText.WriteString(body + "\n\n")
		sections = append(sections, DramaBookImportChapter{
			ChapterNo: len(sections) + 1,
			Title:     firstPricingNonEmpty(heading, fmt.Sprintf("第 %d 章", len(sections)+1)),
			Content:   body,
			WordCount: countDramaWords(body),
		})
	}

	// If EPUB had clean multi-chapter spine files, use them directly; otherwise run regex/soft-chunk on combined text
	if len(sections) >= 2 && !hasOversizedSection(sections, 18000) {
		vols := groupChaptersIntoVolumes(sections, chaptersPerVol)
		return finalizeLinearPlan(bookTitle, "epub", vols), nil
	}
	return parseDramaLinearText(combinedText.String(), bookTitle, "epub", chaptersPerVol), nil
}

func extractHTMLHeadingAndText(raw []byte) (string, string) {
	doc, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		return "", ""
	}
	var heading string
	var paragraphs []string
	var cur strings.Builder
	flush := func() {
		t := strings.TrimSpace(cur.String())
		if t != "" {
			paragraphs = append(paragraphs, t)
		}
		cur.Reset()
	}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch strings.ToLower(n.Data) {
			case "script", "style", "head", "nav":
				return
			case "h1", "h2", "h3":
				flush()
				var hb strings.Builder
				var collect func(*html.Node)
				collect = func(c *html.Node) {
					if c.Type == html.TextNode {
						hb.WriteString(c.Data)
					}
					for ch := c.FirstChild; ch != nil; ch = ch.NextSibling {
						collect(ch)
					}
				}
				collect(n)
				ht := strings.TrimSpace(hb.String())
				if ht != "" {
					if heading == "" {
						heading = ht
					} else {
						paragraphs = append(paragraphs, ht)
					}
				}
				return
			case "p", "div", "li", "br", "blockquote":
				flush()
			}
		}
		if n.Type == html.TextNode {
			cur.WriteString(n.Data)
		}
		for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
			walk(ch)
		}
		if n.Type == html.ElementNode {
			switch strings.ToLower(n.Data) {
			case "p", "div", "li", "blockquote":
				flush()
			}
		}
	}
	walk(doc)
	flush()
	return heading, strings.Join(paragraphs, "\n")
}

func parseDramaDOCXBook(data []byte, fallbackTitle string, chaptersPerVol int) (DramaBookImportPlan, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return DramaBookImportPlan{}, safeMessageError{message: "无法打开 DOCX 文件，请确认为标准 Word (.docx) 格式"}
	}
	var docFile *zip.File
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			docFile = f
			break
		}
	}
	if docFile == nil {
		return DramaBookImportPlan{}, safeMessageError{message: "DOCX 缺少正文内容（word/document.xml）"}
	}
	rc, err := docFile.Open()
	if err != nil {
		return DramaBookImportPlan{}, safeMessageError{message: "读取 DOCX 正文失败"}
	}
	defer rc.Close()

	decoder := xml.NewDecoder(io.LimitReader(rc, dramaImportMaxBytes))
	var lines []string
	var curPara strings.Builder
	isHeading := false
	inParagraph := false

	for {
		tok, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "p":
				inParagraph = true
				isHeading = false
				curPara.Reset()
			case "pStyle":
				for _, attr := range t.Attr {
					if attr.Name.Local == "val" {
						v := strings.ToLower(attr.Value)
						if strings.Contains(v, "heading") || strings.Contains(v, "title") || v == "1" || v == "2" {
							isHeading = true
						}
					}
				}
			case "t":
				if inParagraph {
					var text string
					if err := decoder.DecodeElement(&text, &t); err == nil {
						curPara.WriteString(text)
					}
				}
			case "br":
				if inParagraph {
					curPara.WriteString("\n")
				}
			}
		case xml.EndElement:
			if t.Name.Local == "p" && inParagraph {
				inParagraph = false
				line := strings.TrimSpace(curPara.String())
				if line != "" {
					if isHeading && !strings.HasPrefix(line, "#") && len([]rune(line)) <= 60 {
						lines = append(lines, "## "+line)
					} else {
						lines = append(lines, line)
					}
				}
			}
		}
	}
	return parseDramaLinearText(strings.Join(lines, "\n"), fallbackTitle, "docx", chaptersPerVol), nil
}

var (
	volumeHeadingRegex = regexp.MustCompile(`^(?:#{1,2}\s*)?(?:第[零一二三四五六七八九十百千万0-9]+[卷部篇辑]|卷[零一二三四五六七八九十百0-9]+|Volume\s+\d+|Book\s+\d+)(?:[\s:：·\-—]+.*)?$`)
	chapterHeadingList = []*regexp.Regexp{
		regexp.MustCompile(`^(?:#{1,3}\s*)?(?:第[零一二三四五六七八九十百千万0-9]+[章回节话集])(?:[\s:：·\-—]+.*)?$`),
		regexp.MustCompile(`^(?:#{1,3}\s*)?(?:Chapter\s+\d+)(?:[\s:：·\-—]+.*)?$`),
		regexp.MustCompile(`^(?:#{1,3}\s*)?[一二三四五六七八九十百]+[、.．]\s*\S+.*$`),
		regexp.MustCompile(`^#{1,3}\s+\S+.*$`),
		regexp.MustCompile(`^\d{1,4}[\s、.．]+\S+.*$`),
	}
)

func matchChapterHeading(line string) (string, bool) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || len([]rune(trimmed)) > 64 {
		return "", false
	}
	// Reject normal dialogue or sentence punctuation lines
	if strings.HasPrefix(trimmed, "“") || strings.HasPrefix(trimmed, "\"") || strings.HasSuffix(trimmed, "。") || strings.HasSuffix(trimmed, "！") || strings.HasSuffix(trimmed, "？") {
		return "", false
	}
	for _, re := range chapterHeadingList {
		if re.MatchString(trimmed) {
			return strings.TrimSpace(strings.TrimLeft(trimmed, "# ")), true
		}
	}
	return "", false
}

// parseDramaLinearText 三级兜底线性文本切卷/切章：优先识别原书卷+章标题，无章标题时按自然段每 ~3000 字自动软切块。
func parseDramaLinearText(text, title, sourceType string, chaptersPerVol int) DramaBookImportPlan {
	lines := strings.Split(normalizeBookNewlines(text), "\n")
	type rawVol struct {
		title    string
		chapters []DramaBookImportChapter
	}
	var vols []rawVol
	curVolTitle := ""
	curChapTitle := ""
	var curBody []string
	totalChapNo := 0

	flushChapter := func() {
		body := strings.TrimSpace(strings.Join(curBody, "\n"))
		curBody = nil
		if countDramaWords(body) < 40 {
			return
		}
		totalChapNo++
		if len(vols) == 0 || (curVolTitle != "" && vols[len(vols)-1].title != curVolTitle) {
			vols = append(vols, rawVol{title: curVolTitle})
		}
		chTitle := curChapTitle
		if chTitle == "" {
			chTitle = fmt.Sprintf("第 %d 章", totalChapNo)
		}
		vols[len(vols)-1].chapters = append(vols[len(vols)-1].chapters, DramaBookImportChapter{
			ChapterNo: totalChapNo,
			Title:     chTitle,
			Content:   body,
			WordCount: countDramaWords(body),
		})
	}

	for _, rawLine := range lines {
		trimmed := strings.TrimSpace(rawLine)
		if trimmed == "" {
			continue
		}
		if len([]rune(trimmed)) <= 50 && volumeHeadingRegex.MatchString(trimmed) && !strings.HasSuffix(trimmed, "。") {
			flushChapter()
			curVolTitle = strings.TrimSpace(strings.TrimLeft(trimmed, "# "))
			curChapTitle = ""
			continue
		}
		if heading, ok := matchChapterHeading(trimmed); ok {
			flushChapter()
			curChapTitle = heading
			continue
		}
		curBody = append(curBody, trimmed)
	}
	flushChapter()

	// Flatten chapters if no explicit volumes were found
	var allChapters []DramaBookImportChapter
	explicitVols := 0
	for _, v := range vols {
		if v.title != "" {
			explicitVols++
		}
		allChapters = append(allChapters, v.chapters...)
	}

	// Tier 3 fallback: if no chapters or a single giant blob (> 4500 words), split cleanly along paragraph boundaries!
	if len(allChapters) == 0 || (len(allChapters) == 1 && allChapters[0].WordCount > 4500) {
		rawText := strings.TrimSpace(text)
		if len(allChapters) == 1 {
			rawText = allChapters[0].Content
		}
		soft := softSplitProseIntoChapters(rawText, 3000)
		return finalizeLinearPlan(title, sourceType, groupChaptersIntoVolumes(soft, chaptersPerVol))
	}

	if explicitVols >= 2 {
		outVols := make([]DramaBookImportVolume, 0, len(vols))
		for _, v := range vols {
			if len(v.chapters) == 0 {
				continue
			}
			outVols = append(outVols, DramaBookImportVolume{
				VolumeNo: len(outVols) + 1,
				Title:    firstPricingNonEmpty(v.title, fmt.Sprintf("第 %d 卷", len(outVols)+1)),
				Chapters: v.chapters,
			})
		}
		return finalizeLinearPlan(title, sourceType, outVols)
	}
	return finalizeLinearPlan(title, sourceType, groupChaptersIntoVolumes(allChapters, chaptersPerVol))
}

func softSplitProseIntoChapters(text string, targetWords int) []DramaBookImportChapter {
	paras := strings.Split(normalizeBookNewlines(text), "\n")
	var out []DramaBookImportChapter
	var buf []string
	bufWords := 0
	flush := func() {
		body := strings.TrimSpace(strings.Join(buf, "\n"))
		buf = nil
		bufWords = 0
		if countDramaWords(body) == 0 {
			return
		}
		n := len(out) + 1
		out = append(out, DramaBookImportChapter{
			ChapterNo: n,
			Title:     fmt.Sprintf("第 %d 节", n),
			Content:   body,
			WordCount: countDramaWords(body),
		})
	}
	for _, p := range paras {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		w := countDramaWords(p)
		if bufWords > 0 && bufWords+w > targetWords && bufWords >= targetWords/2 {
			flush()
		}
		buf = append(buf, p)
		bufWords += w
	}
	flush()
	return out
}

func groupChaptersIntoVolumes(chapters []DramaBookImportChapter, chaptersPerVol int) []DramaBookImportVolume {
	if len(chapters) == 0 {
		return nil
	}
	if chaptersPerVol <= 0 {
		chaptersPerVol = dramaDefaultVolChapters
	}
	var out []DramaBookImportVolume
	var cur []DramaBookImportChapter
	curWords := 0
	flush := func() {
		if len(cur) == 0 {
			return
		}
		volNo := len(out) + 1
		firstCh := cur[0].ChapterNo
		lastCh := cur[len(cur)-1].ChapterNo
		out = append(out, DramaBookImportVolume{
			VolumeNo:  volNo,
			Title:     fmt.Sprintf("第 %d 卷（第 %d–%d 章）", volNo, firstCh, lastCh),
			WordCount: curWords,
			Chapters:  cur,
		})
		cur = nil
		curWords = 0
	}
	for _, ch := range chapters {
		if len(cur) > 0 && (len(cur) >= chaptersPerVol || (curWords+ch.WordCount > dramaDefaultVolWords && len(cur) >= 3)) {
			flush()
		}
		cur = append(cur, ch)
		curWords += ch.WordCount
	}
	flush()
	return out
}

func finalizeLinearPlan(title, sourceType string, vols []DramaBookImportVolume) DramaBookImportPlan {
	totalCh := 0
	totalWords := 0
	for i := range vols {
		vw := 0
		for _, ch := range vols[i].Chapters {
			vw += ch.WordCount
		}
		vols[i].WordCount = vw
		vols[i].VolumeNo = i + 1
		totalCh += len(vols[i].Chapters)
		totalWords += vw
	}
	return DramaBookImportPlan{
		SourceType:    sourceType,
		Title:         title,
		Volumes:       vols,
		TotalChapters: totalCh,
		TotalWords:    totalWords,
	}
}

func hasOversizedSection(sections []DramaBookImportChapter, maxWords int) bool {
	for _, s := range sections {
		if s.WordCount > maxWords {
			return true
		}
	}
	return false
}

// --- Small Workbook Utilities ---

func cellAt(row []string, idx int) string {
	if idx < 0 || idx >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[idx])
}

func nonEmptyCells(row []string) []string {
	var out []string
	for _, c := range row {
		if t := strings.TrimSpace(c); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func containsAny(haystack string, needles ...string) bool {
	for _, n := range needles {
		if strings.Contains(haystack, n) {
			return true
		}
	}
	return false
}

func findHeaderCol(headers []string, keywords ...string) int {
	for i, h := range headers {
		lh := strings.ToLower(strings.TrimSpace(h))
		for _, kw := range keywords {
			if strings.Contains(lh, kw) {
				return i
			}
		}
	}
	return -1
}

func widestColumnIndex(rows [][]string) int {
	maxCols := 0
	for _, r := range rows {
		if len(r) > maxCols {
			maxCols = len(r)
		}
	}
	bestCol := -1
	bestAvg := 0
	for c := 0; c < maxCols; c++ {
		avg := avgColumnRunes(rows, c)
		if avg > bestAvg {
			bestAvg = avg
			bestCol = c
		}
	}
	return bestCol
}

func avgColumnRunes(rows [][]string, col int) int {
	if col < 0 {
		return 0
	}
	total := 0
	cnt := 0
	for _, r := range rows {
		if col < len(r) && strings.TrimSpace(r[col]) != "" {
			total += len([]rune(r[col]))
			cnt++
		}
	}
	if cnt == 0 {
		return 0
	}
	return total / cnt
}

func parseOrdinalInt(s string) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	digits := regexp.MustCompile(`\d+`).FindString(s)
	if digits != "" {
		if n, err := strconv.Atoi(digits); err == nil && n > 0 {
			return n
		}
	}
	cnMap := map[rune]int{'零': 0, '一': 1, '二': 2, '两': 2, '三': 3, '四': 4, '五': 5, '六': 6, '七': 7, '八': 8, '九': 9}
	total, cur := 0, 0
	matched := false
	for _, r := range s {
		if v, ok := cnMap[r]; ok {
			cur = v
			matched = true
		} else if r == '十' {
			if cur == 0 {
				cur = 1
			}
			total += cur * 10
			cur = 0
			matched = true
		} else if r == '百' {
			if cur == 0 {
				cur = 1
			}
			total += cur * 100
			cur = 0
			matched = true
		} else if r == '千' {
			if cur == 0 {
				cur = 1
			}
			total += cur * 1000
			cur = 0
			matched = true
		}
	}
	if matched {
		return total + cur
	}
	return 0
}

func normalizeVolTitleCore(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = regexp.MustCompile(`^第[零一二三四五六七八九十百0-9]+[卷部篇]\s*[:：·\-—]*\s*`).ReplaceAllString(s, "")
	if idx := strings.IndexAny(s, "（("); idx > 0 {
		s = s[:idx]
	}
	return strings.TrimSpace(s)
}

func matchVolumeIndex(vols []DramaBookImportVolume, ref string) int {
	ref = strings.TrimSpace(ref)
	if ref == "" || len(vols) == 0 {
		return -1
	}
	volNoMatch := regexp.MustCompile(`第[零一二三四五六七八九十百0-9]+[卷部篇]`).FindString(ref)
	refNo := parseOrdinalInt(firstPricingNonEmpty(volNoMatch, ref))
	refCore := normalizeVolTitleCore(ref)
	// First try title core substring match (handles "天地不过一堵墙" matching "第五卷 · 天地不过一堵墙（...）"!)
	if refCore != "" {
		for i, v := range vols {
			vc := normalizeVolTitleCore(v.Title)
			if vc != "" && (vc == refCore || strings.Contains(vc, refCore) || strings.Contains(refCore, vc)) {
				return i
			}
		}
	}
	// Next match by volume ordinal number
	if refNo > 0 {
		for i, v := range vols {
			if v.VolumeNo == refNo {
				return i
			}
		}
	}
	// Exact/substring raw title match
	lref := strings.ToLower(ref)
	for i, v := range vols {
		lv := strings.ToLower(v.Title)
		if strings.Contains(lv, lref) || strings.Contains(lref, lv) {
			return i
		}
	}
	return -1
}

func looksLikeLegacyDraftSheet(label string) bool {
	l := strings.ToLower(strings.TrimSpace(label))
	return containsAny(l, "旧版", "老版", "草稿", "废稿", "备份", "废弃", "历史版本", "legacy", "draft", "backup", "deprecated", "old ")
}

func deduplicateImportedChapters(chapters []DramaBookImportChapter) ([]DramaBookImportChapter, int) {
	if len(chapters) <= 1 {
		return chapters, 0
	}
	out := make([]DramaBookImportChapter, 0, len(chapters))
	idxByNo := map[int]int{}
	idxByTitle := map[string]int{}
	dropped := 0
	for _, ch := range chapters {
		normTitle := strings.ToLower(strings.TrimSpace(ch.Title))
		dupIdx := -1
		if ch.ChapterNo > 0 {
			if idx, ok := idxByNo[ch.ChapterNo]; ok {
				dupIdx = idx
			}
		}
		if dupIdx < 0 && normTitle != "" {
			if idx, ok := idxByTitle[normTitle]; ok {
				dupIdx = idx
			}
		}
		if dupIdx >= 0 {
			dropped++
			if ch.WordCount > out[dupIdx].WordCount {
				out[dupIdx] = ch
			}
			continue
		}
		pos := len(out)
		out = append(out, ch)
		if ch.ChapterNo > 0 {
			idxByNo[ch.ChapterNo] = pos
		}
		if normTitle != "" {
			idxByTitle[normTitle] = pos
		}
	}
	return out, dropped
}

// enrichImportedAssetsVisualLocks 将策划表里的文字性格/弧光摘要转化为可直接定妆的纯视觉外貌锁词与配音音色提示。
func enrichImportedAssetsVisualLocks(ctx context.Context, user model.AuthUser, textModel, bookTitle, worldSummary string, assets []DramaBookImportAsset) []DramaBookImportAsset {
	if len(assets) == 0 {
		return assets
	}
	if strings.TrimSpace(textModel) == "" {
		// 未配置文本模型时也要在本地清洗视觉锁词并完成声线性别/年龄分配，避免导入资产全部裸声线
		for i := range assets {
			cleaned := dramaCleanVisualLock(assets[i].LockPrompt, assets[i].Kind, assets[i].Description)
			if assets[i].Kind == model.DramaAssetKindCharacter {
				if !dramaHasVisualDetails(assets[i].LockPrompt) && cleaned != "" {
					assets[i].LockPrompt = cleaned
				}
			} else if cleaned != "" {
				assets[i].LockPrompt = cleaned
			}
		}
		return applyDramaVoiceCastToImportAssets(assets)
	}
	needIdx := []int{}
	for i, a := range assets {
		needLock := false
		if a.Kind == model.DramaAssetKindCharacter {
			needLock = !dramaHasVisualDetails(a.LockPrompt)
		} else {
			needLock = strings.TrimSpace(dramaCleanVisualLock(a.LockPrompt, a.Kind, a.Description)) == ""
		}
		if needLock || (a.Kind == model.DramaAssetKindCharacter && strings.TrimSpace(a.VoiceInstructions) == "") {
			needIdx = append(needIdx, i)
		}
	}
	if len(needIdx) == 0 {
		return applyDramaVoiceCastToImportAssets(assets)
	}
	batches := [][]int{}
	for start := 0; start < len(needIdx); start += 6 {
		batches = append(batches, needIdx[start:min(start+6, len(needIdx))])
	}

	type enrichedItem struct {
		LockPrompt        string
		VoiceID           string
		VoiceInstructions string
	}
	results := make([]enrichedItem, len(assets))
	var resMu sync.Mutex

	const sys = `你是影视剧概念美术总监。请把策划表中的人物/生物/场景/道具文字设定，提炼为可直接喂给生图模型的【纯视觉定妆锁词】与【固定本嗓提示】。

严格规则：
1. lockPrompt 只写肉眼可见的视觉特征，严禁出现“身份与定位”“性格反差”“人物弧光”“核心作用”“喜剧担当”“成长弧线”等文学剧情标签！
2. 人类角色写 55–110 字：大致年龄、体型肤色、脸型轮廓、眉眼神态特征、发型发色、固定服装材质与主配色、随身标志物。同一批里的多个角色必须在脸型、眉形、发型轮廓、年龄感或体态上**两两一眼能区分**（不能只靠换不同颜色衣服区分！）。
3. 非人动物/坐骑/灵兽：在 lockPrompt 开头写「四足自然野兽/动物，单体外形，绝不拟人化、不穿任何人类衣物、不直立行走」，并写明单只体长/肩高与人的比例、毛色花纹、獠牙/角、伤疤（**不要写“三头/一群”数量词**，数量由具体镜头文字决定）。
4. 道具写 30–80 字：**首句必须先写决定形状识别的硬指标**——全长/尺寸、钝头未开刃还是锋利尖头/开刃、杆身材质与缠绳颜色、锈蚀程度（例如：全长约四尺的粗重短矛，矛头是未开刃的黑铁钝圆头而非尖枪，灰黑粗麻绳缠绕深褐硬木杆）；比例要符合常理（人手持武器不超过人身比例）。
5. 场景写 45–90 字：关键建筑结构（如方形青石擂台、四角雕纹石柱、台阶方位）、地面材质、纵深空间与固定陈设；**禁止写死晴天/烈日/浓绿树荫/黄昏/黑夜天气色温**（留给具体分镜叠光），可写地貌（山崖/庭院/擂台）本身。
6. 人类角色给 voiceId：男角色从 alloy|echo|onyx|fable 选，女角色从 nova|coral|sage|shimmer 选（**女声绝对禁止用 alloy/echo/onyx/fable 男声**）与 voiceInstructions（只写年龄感、音域高低、嗓音厚薄/沙哑、常态语速，不写单场喜怒哀惧情绪词）。非人类角色和场景道具 voiceId/voiceInstructions 留空字符串。
7. 只输出合法 JSON，禁止 Markdown 代码块。
JSON 结构：{"assets":[{"name":"与输入完全一致的名称","lockPrompt":"纯视觉锁词","voiceId":"onyx","voiceInstructions":"固定本嗓特征"}]}`

	_ = runBoundedParallel(ctx, 3, batches, func(bctx context.Context, batch []int) error {
		buildPrompt := func() string {
			var sb strings.Builder
			sb.WriteString(fmt.Sprintf("作品：《%s》\n", bookTitle))
			if strings.TrimSpace(worldSummary) != "" {
				sb.WriteString("世界观背景：" + truncateAgentRunes(worldSummary, 350) + "\n")
			}
			sb.WriteString("待提炼视觉锁词的设定清单（只输出下列这几项的 name，不要遗漏）：\n")
			for _, idx := range batch {
				a := assets[idx]
				sb.WriteString(fmt.Sprintf("- kind=%s | name=%s | 原始设定=%s\n", a.Kind, a.Name, truncateAgentRunes(firstPricingNonEmpty(a.Description, a.LockPrompt), 320)))
			}
			return sb.String()
		}
		userPrompt := buildPrompt()

		merged := false
		for attempt := 0; attempt < 2 && !merged; attempt++ {
			bctx2, cancel := context.WithTimeout(bctx, 95*time.Second)
			raw, err := callDramaTextLLM(bctx2, user, textModel, sys, userPrompt, "drama-asset-vis:"+newID("av"))
			cancel()
			if err != nil {
				logWorkerError("drama_ebook", "visual_lock_enrich_call_failed", err, "attempt", attempt+1)
				continue
			}
			var parsed struct {
				Assets []struct {
					Name              string `json:"name"`
					LockPrompt        string `json:"lockPrompt"`
					VoiceID           string `json:"voiceId"`
					VoiceInstructions string `json:"voiceInstructions"`
				} `json:"assets"`
			}
			start, end := strings.Index(raw, "{"), strings.LastIndex(raw, "}")
			if start < 0 || end <= start || json.Unmarshal([]byte(raw[start:end+1]), &parsed) != nil {
				logWorkerError("drama_ebook", "visual_lock_enrich_json_failed", nil, "attempt", attempt+1)
				continue
			}
			byName := map[string]struct {
				lock, voice, ins string
			}{}
			for _, item := range parsed.Assets {
				byName[strings.ToLower(strings.TrimSpace(item.Name))] = struct{ lock, voice, ins string }{
					strings.TrimSpace(item.LockPrompt), strings.TrimSpace(item.VoiceID), strings.TrimSpace(item.VoiceInstructions),
				}
			}
			resMu.Lock()
			matchedAny := false
			for _, idx := range batch {
				v, ok := byName[strings.ToLower(strings.TrimSpace(assets[idx].Name))]
				if !ok {
					continue
				}
				cleaned := dramaCleanVisualLock(v.lock, assets[idx].Kind, assets[idx].Description)
				if assets[idx].Kind == model.DramaAssetKindCharacter {
					if dramaHasVisualDetails(cleaned) {
						results[idx].LockPrompt = truncateAgentRunes(cleaned, 900)
						matchedAny = true
					}
					if v.voice != "" {
						results[idx].VoiceID = v.voice
					}
					if v.ins != "" {
						results[idx].VoiceInstructions = truncateAgentRunes(v.ins, 300)
						matchedAny = true
					}
				} else if cleaned != "" {
					results[idx].LockPrompt = truncateAgentRunes(cleaned, 900)
					matchedAny = true
				}
			}
			resMu.Unlock()
			if matchedAny {
				merged = true
			}
		}
		return nil
	})

	for i := range assets {
		if results[i].LockPrompt != "" {
			assets[i].LockPrompt = results[i].LockPrompt
		}
		if assets[i].Kind == model.DramaAssetKindCharacter {
			if results[i].VoiceID != "" {
				assets[i].VoiceID = results[i].VoiceID
			}
			if results[i].VoiceInstructions != "" {
				assets[i].VoiceInstructions = results[i].VoiceInstructions
			}
		} else {
			assets[i].VoiceID = ""
			assets[i].VoiceInstructions = ""
		}
		if strings.TrimSpace(assets[i].LockPrompt) == "" || (assets[i].Kind == model.DramaAssetKindCharacter && !dramaHasVisualDetails(assets[i].LockPrompt)) {
			if localClean := dramaCleanVisualLock(assets[i].Description, assets[i].Kind, assets[i].Description); localClean != "" {
				assets[i].LockPrompt = localClean
			}
		}
	}
	return applyDramaVoiceCastToImportAssets(assets)
}

func applyDramaVoiceCastToImportAssets(items []DramaBookImportAsset) []DramaBookImportAsset {
	modelsList := make([]model.DramaAsset, len(items))
	for i, a := range items {
		modelsList[i] = model.DramaAsset{ID: a.Name, Name: a.Name, Kind: a.Kind, Description: a.Description, LockPrompt: a.LockPrompt, VoiceID: a.VoiceID, VoiceInstructions: a.VoiceInstructions}
	}
	cast := applyDramaVoiceCastToSlice(modelsList, "")
	out := append([]DramaBookImportAsset(nil), items...)
	for i := range out {
		out[i].VoiceID = cast[i].VoiceID
		out[i].VoiceInstructions = cast[i].VoiceInstructions
	}
	return out
}
