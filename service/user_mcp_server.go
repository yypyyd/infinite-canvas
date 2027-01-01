package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/yypyyd/infinite-canvas/model"
	"github.com/yypyyd/infinite-canvas/repository"
)

const (
	userMCPMaxServers       = 10
	userMCPMaxTools         = 200
	userMCPMaxPages         = 10
	userMCPDiscoveryTimeout = 20 * time.Second
)

var (
	userMCPHeaderNamePattern = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)
	userMCPCamelBoundary     = regexp.MustCompile(`([a-z0-9])([A-Z])`)
	userMCPToolSeparator     = regexp.MustCompile(`[^a-z0-9]+`)
	userMCPBlockedHeaders    = map[string]bool{
		"accept":               true,
		"authorization":        true,
		"connection":           true,
		"content-length":       true,
		"content-type":         true,
		"host":                 true,
		"last-event-id":        true,
		"mcp-protocol-version": true,
		"mcp-session-id":       true,
		"transfer-encoding":    true,
	}
)

type SaveUserMCPServerInput struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Endpoint   string `json:"endpoint"`
	AuthType   string `json:"authType"`
	AuthHeader string `json:"authHeader"`
	Credential string `json:"credential"`
	Enabled    *bool  `json:"enabled"`
}

type TestUserMCPServerInput struct {
	ID         string `json:"id"`
	Endpoint   string `json:"endpoint"`
	AuthType   string `json:"authType"`
	AuthHeader string `json:"authHeader"`
	Credential string `json:"credential"`
}

type UserMCPToolToggle struct {
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
}

type UpdateUserMCPToolsInput struct {
	Tools []UserMCPToolToggle `json:"tools"`
}

type MCPDiscoveryResult struct {
	OK              bool                `json:"ok"`
	LatencyMs       int64               `json:"latencyMs"`
	ServerName      string              `json:"serverName"`
	ServerVersion   string              `json:"serverVersion"`
	ProtocolVersion string              `json:"protocolVersion"`
	Tools           []model.UserMCPTool `json:"tools"`
	Message         string              `json:"message"`
}

type mcpHeaderTransport struct {
	base    http.RoundTripper
	headers map[string]string
}

func (t *mcpHeaderTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	cloned := req.Clone(req.Context())
	for key, value := range t.headers {
		cloned.Header.Set(key, value)
	}
	return t.base.RoundTrip(cloned)
}

func normalizeUserMCPAuthType(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "bearer":
		return "bearer"
	case "header":
		return "header"
	default:
		return "none"
	}
}

func normalizeAndValidateUserMCPEndpoint(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", safeMessageError{message: "请填写 MCP 服务地址"}
	}
	if len(trimmed) > 1024 {
		return "", safeMessageError{message: "MCP 服务地址过长"}
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", safeMessageError{message: "MCP 服务地址格式不正确"}
	}
	if !strings.EqualFold(parsed.Scheme, "https") {
		return "", safeMessageError{message: "MCP 服务仅支持 https:// 公网地址"}
	}
	if parsed.User != nil {
		return "", safeMessageError{message: "MCP 服务地址不允许包含账号密码信息"}
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", safeMessageError{message: "MCP 服务地址不允许包含查询参数或锚点"}
	}
	host := strings.ToLower(strings.TrimSpace(parsed.Hostname()))
	if host == "" || len(host) > 255 {
		return "", safeMessageError{message: "MCP 服务地址缺少有效域名或主机"}
	}
	if isForbiddenUserProviderHostname(host) {
		return "", safeMessageError{message: "不允许接入本地、内网或保留域名地址"}
	}
	if ip, err := netip.ParseAddr(host); err == nil && !isPublicAddr(ip) {
		return "", safeMessageError{message: "不允许接入内网、回环或保留 IP 地址"}
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	return parsed.String(), nil
}

func validateUserMCPEndpointWithDNS(ctx context.Context, raw string) (string, error) {
	normalized, err := normalizeAndValidateUserMCPEndpoint(raw)
	if err != nil {
		return "", err
	}
	parsed, _ := url.Parse(normalized)
	lookupCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if _, err := resolvePublicHostIP(lookupCtx, parsed.Hostname()); err != nil {
		return "", err
	}
	return normalized, nil
}

func validateUserMCPAuth(authType, authHeader, credential string) (string, string, string, error) {
	normalizedType := normalizeUserMCPAuthType(authType)
	header := strings.TrimSpace(authHeader)
	credential = strings.TrimSpace(credential)
	if normalizedType == "header" {
		if !userMCPHeaderNamePattern.MatchString(header) {
			return "", "", "", safeMessageError{message: "请填写有效的自定义请求头名称，例如 X-API-Key"}
		}
		canonical := http.CanonicalHeaderKey(header)
		if userMCPBlockedHeaders[strings.ToLower(canonical)] {
			return "", "", "", safeMessageError{message: "该请求头由系统协议使用，不能作为鉴权请求头"}
		}
		header = canonical
	} else {
		header = ""
	}
	if len(credential) > 2048 {
		return "", "", "", safeMessageError{message: "鉴权凭据长度不能超过 2048 个字符"}
	}
	if strings.ContainsAny(credential, "\r\n") {
		return "", "", "", safeMessageError{message: "鉴权凭据不能包含换行或控制字符"}
	}
	return normalizedType, header, credential, nil
}

func buildUserMCPAuthHeaders(authType, authHeader, credential string) map[string]string {
	if authType == "none" || credential == "" {
		return nil
	}
	if authType == "bearer" {
		return map[string]string{"Authorization": "Bearer " + credential}
	}
	if authType == "header" && authHeader != "" {
		return map[string]string{authHeader: credential}
	}
	return nil
}

func userMCPCredentialHint(authType, credential string) string {
	if authType == "none" || credential == "" {
		return ""
	}
	return maskUserProviderAPIKey(credential)
}

func newUserMCPHTTPClient(headers map[string]string) *http.Client {
	client := NewUserTextProviderHTTPClient(0)
	client.CheckRedirect = func(_ *http.Request, _ []*http.Request) error {
		return errors.New("MCP 服务不允许重定向")
	}
	if len(headers) > 0 {
		client.Transport = &mcpHeaderTransport{base: client.Transport, headers: headers}
	}
	return client
}

func normalizeMCPToolSignal(raw string) string {
	spaced := userMCPCamelBoundary.ReplaceAllString(strings.TrimSpace(raw), "$1 $2")
	lowered := strings.ToLower(spaced)
	return strings.Join(userMCPToolSeparator.Split(lowered, -1), " ")
}

func mcpSignalHasMediaGeneration(signal string) bool {
	tokens := strings.Fields(signal)
	isMedia := func(token string) bool {
		switch token {
		case "image", "images", "photo", "photos", "video", "videos", "reel", "reels", "movie", "movies", "film", "films", "animation", "animations", "slideshow", "slideshows", "asset", "assets":
			return true
		default:
			return false
		}
	}
	isAction := func(token string) bool {
		switch token {
		case "generate", "create", "make", "produce":
			return true
		default:
			return false
		}
	}
	nonMediaFollowing := map[string]bool{
		"script": true, "scripts": true, "prompt": true, "prompts": true,
		"storyboard": true, "storyboards": true, "outline": true, "outlines": true,
		"plan": true, "plans": true, "idea": true, "ideas": true, "copy": true,
		"description": true, "concept": true, "lyrics": true, "music": true,
	}
	for i, token := range tokens {
		if isAction(token) {
			j := i + 1
			if j < len(tokens) && (tokens[j] == "a" || tokens[j] == "an" || tokens[j] == "the") {
				j++
			}
			if j < len(tokens) && isMedia(tokens[j]) {
				if j+1 < len(tokens) && nonMediaFollowing[tokens[j+1]] {
					continue
				}
				return true
			}
		}
		if isMedia(token) && i+1 < len(tokens) {
			switch tokens[i+1] {
			case "generate", "create", "generation", "generator":
				return true
			}
		}
		if (token == "text" || token == "image" || token == "images" || token == "photo" || token == "photos") && i+2 < len(tokens) && tokens[i+1] == "to" && isMedia(tokens[i+2]) {
			return true
		}
		if token == "ai" && i+2 < len(tokens) && isMedia(tokens[i+1]) {
			switch tokens[i+2] {
			case "generation", "generator", "generate", "create":
				return true
			}
		}
	}
	return false
}

func mcpToolBlockedReason(name, title, description string) string {
	raw := strings.ToLower(strings.TrimSpace(name + " " + title + " " + description))
	blockedReason := "图片与视频生成仅支持平台内置渠道，该 MCP 工具不能启用"
	for _, phrase := range []string{"生成图片", "生成图像", "生成视频", "生成影片", "生成短片", "生成动画", "生成电影", "文生图", "文生视频", "图生视频", "图片生成", "视频生成", "制作视频", "短片生成", "影片生成", "动画生成", "ai 视频", "ai视频"} {
		offset := 0
		for {
			index := strings.Index(raw[offset:], phrase)
			if index < 0 {
				break
			}
			index += offset
			tail := strings.TrimSpace(raw[index+len(phrase):])
			offset = index + len(phrase)
			if strings.HasPrefix(tail, "脚本") || strings.HasPrefix(tail, "提示词") {
				continue
			}
			return blockedReason
		}
	}
	if mcpSignalHasMediaGeneration(normalizeMCPToolSignal(name + " " + title + " " + description)) {
		return blockedReason
	}
	return ""
}

func truncateMCPText(raw string, limit int) string {
	trimmed := strings.TrimSpace(raw)
	if limit <= 0 || utf8.RuneCountInString(trimmed) <= limit {
		return trimmed
	}
	runes := []rune(trimmed)
	return string(runes[:limit]) + "…"
}

func mcpToolFromSDK(tool *mcp.Tool) (model.UserMCPTool, bool) {
	if tool == nil {
		return model.UserMCPTool{}, false
	}
	name := strings.TrimSpace(tool.Name)
	if name == "" {
		return model.UserMCPTool{}, false
	}
	reason := mcpToolBlockedReason(name, tool.Title, tool.Description)
	item := model.UserMCPTool{
		Name:          truncateMCPText(name, 128),
		Title:         truncateMCPText(tool.Title, 128),
		Description:   truncateMCPText(tool.Description, 2000),
		InputSchema:   normalizeMCPToolInputSchema(tool.InputSchema),
		Enabled:       false,
		Blocked:       reason != "",
		BlockedReason: reason,
	}
	if tool.Annotations != nil {
		item.ReadOnly = tool.Annotations.ReadOnlyHint
		item.Destructive = !item.ReadOnly
		if tool.Annotations.DestructiveHint != nil {
			item.Destructive = *tool.Annotations.DestructiveHint
		}
	} else {
		item.Destructive = true
	}
	return item, true
}

const maxUserMCPToolSchemaBytes = 12000

func sanitizeMCPInputSchemaValue(value any, descriptionLimit int) any {
	switch item := value.(type) {
	case map[string]any:
		return sanitizeMCPInputSchemaNode(item, descriptionLimit)
	case []any:
		out := make([]any, len(item))
		for i := range item {
			out[i] = sanitizeMCPInputSchemaValue(item[i], descriptionLimit)
		}
		return out
	default:
		return value
	}
}

func sanitizeMCPInputSchemaNode(node map[string]any, descriptionLimit int) map[string]any {
	out := make(map[string]any, len(node))
	for key, value := range node {
		switch key {
		case "$schema", "examples", "example", "$comment", "title", "default":
			continue
		case "description":
			if text, ok := value.(string); ok && descriptionLimit > 0 {
				out[key] = truncateMCPText(text, descriptionLimit)
			}
		case "properties", "patternProperties", "$defs", "definitions":
			collection, ok := value.(map[string]any)
			if !ok {
				continue
			}
			cleaned := make(map[string]any, len(collection))
			for name, child := range collection {
				cleaned[name] = sanitizeMCPInputSchemaValue(child, descriptionLimit)
			}
			out[key] = cleaned
		case "enum", "const", "required", "type", "format", "pattern", "minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum",
			"minLength", "maxLength", "minItems", "maxItems", "uniqueItems", "multipleOf", "minProperties", "maxProperties", "readOnly", "writeOnly", "nullable", "deprecated":
			out[key] = value
		default:
			if strings.HasPrefix(key, "x-") {
				continue
			}
			switch value.(type) {
			case map[string]any, []any:
				out[key] = sanitizeMCPInputSchemaValue(value, descriptionLimit)
			default:
				out[key] = value
			}
		}
	}
	return out
}

func summarizeMCPInputSchema(schema map[string]any) map[string]any {
	summary := map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": true}
	if required, ok := schema["required"].([]any); ok && len(required) > 0 {
		summary["required"] = required
	}
	properties, _ := schema["properties"].(map[string]any)
	if len(properties) == 0 {
		return summary
	}
	names := make([]string, 0, len(properties))
	for name := range properties {
		names = append(names, name)
	}
	sort.Strings(names)
	summaryProps := make(map[string]any, len(names))
	for _, name := range names {
		item := map[string]any{}
		node, _ := properties[name].(map[string]any)
		if typ, ok := node["type"].(string); ok && typ != "" {
			item["type"] = typ
			if typ == "object" {
				item["additionalProperties"] = true
			}
		}
		if description, ok := node["description"].(string); ok && strings.TrimSpace(description) != "" {
			text := truncateMCPText(description, 100)
			if children, ok := node["properties"].(map[string]any); ok && len(children) > 0 {
				childNames := make([]string, 0, len(children))
				for childName := range children {
					childNames = append(childNames, childName)
				}
				sort.Strings(childNames)
				text = truncateMCPText(text+"（字段："+strings.Join(childNames, "、")+"）", 200)
			}
			item["description"] = text
		}
		summaryProps[name] = item
	}
	summary["properties"] = summaryProps
	return summary
}

func finalizeMCPInputSchema(schema map[string]any) string {
	if typ, _ := schema["type"].(string); typ == "" {
		schema["type"] = "object"
	}
	if typ, _ := schema["type"].(string); typ != "object" {
		return `{"type":"object","properties":{},"additionalProperties":true}`
	}
	delete(schema, "$schema")
	encoded, err := json.Marshal(schema)
	if err != nil {
		return `{"type":"object","properties":{},"additionalProperties":true}`
	}
	if len(encoded) <= maxUserMCPToolSchemaBytes {
		compacted := sanitizeMCPInputSchemaNode(schema, 180)
		if compactedEncoded, compactErr := json.Marshal(compacted); compactErr == nil && len(compactedEncoded) <= maxUserMCPToolSchemaBytes {
			return string(compactedEncoded)
		}
	}
	compacted := sanitizeMCPInputSchemaNode(schema, 160)
	if compactedEncoded, compactErr := json.Marshal(compacted); compactErr == nil && len(compactedEncoded) <= maxUserMCPToolSchemaBytes {
		return string(compactedEncoded)
	}
	stripped := sanitizeMCPInputSchemaNode(schema, 0)
	if strippedEncoded, stripErr := json.Marshal(stripped); stripErr == nil && len(strippedEncoded) <= maxUserMCPToolSchemaBytes {
		return string(strippedEncoded)
	}
	summary := summarizeMCPInputSchema(schema)
	if summaryEncoded, summaryErr := json.Marshal(summary); summaryErr == nil && len(summaryEncoded) <= maxUserMCPToolSchemaBytes {
		return string(summaryEncoded)
	}
	if compacted, compactErr := json.Marshal(sanitizeMCPInputSchemaNode(summary, 0)); compactErr == nil && len(compacted) <= maxUserMCPToolSchemaBytes {
		return string(compacted)
	}
	return `{"type":"object","properties":{},"additionalProperties":true}`
}

func normalizeMCPToolInputSchema(raw any) string {
	fallback := `{"type":"object","properties":{},"additionalProperties":true}`
	encoded, err := json.Marshal(raw)
	if err != nil {
		return fallback
	}
	var schema map[string]any
	if err := json.Unmarshal(encoded, &schema); err != nil || schema == nil {
		return fallback
	}
	return finalizeMCPInputSchema(schema)
}

func mcpDiscoveryError(ctx context.Context, err error, action string) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		return safeMessageError{message: fmt.Sprintf("MCP 服务%s超时，请检查服务地址和网络连通性", action)}
	}
	if errors.Is(ctx.Err(), context.Canceled) || errors.Is(err, context.Canceled) {
		return safeMessageError{message: "MCP 连接已取消"}
	}
	return safeMessageError{message: fmt.Sprintf("MCP 服务%s失败，请检查服务地址、鉴权配置以及是否支持 Streamable HTTP", action)}
}

func discoverMCPTools(ctx context.Context, endpoint string, httpClient *http.Client) (MCPDiscoveryResult, error) {
	started := time.Now()
	client := mcp.NewClient(&mcp.Implementation{Name: "infinite-canvas", Version: "1.0.0"}, &mcp.ClientOptions{
		Capabilities: &mcp.ClientCapabilities{},
	})
	transport := &mcp.StreamableClientTransport{
		Endpoint:             endpoint,
		HTTPClient:           httpClient,
		MaxRetries:           -1,
		DisableStandaloneSSE: true,
	}
	session, err := client.Connect(ctx, transport, nil)
	if err != nil {
		return MCPDiscoveryResult{}, mcpDiscoveryError(ctx, err, "连接")
	}
	defer session.Close()

	init := session.InitializeResult()
	result := MCPDiscoveryResult{OK: true, Tools: []model.UserMCPTool{}}
	if init != nil {
		result.ProtocolVersion = strings.TrimSpace(init.ProtocolVersion)
		if init.ServerInfo != nil {
			result.ServerName = truncateMCPText(init.ServerInfo.Name, 128)
			result.ServerVersion = truncateMCPText(init.ServerInfo.Version, 64)
		}
	}

	seenNames := map[string]struct{}{}
	seenCursors := map[string]struct{}{}
	cursor := ""
	for page := 0; page < userMCPMaxPages; page++ {
		listed, listErr := session.ListTools(ctx, &mcp.ListToolsParams{Cursor: cursor})
		if listErr != nil {
			return MCPDiscoveryResult{}, mcpDiscoveryError(ctx, listErr, "读取工具列表")
		}
		for _, tool := range listed.Tools {
			item, ok := mcpToolFromSDK(tool)
			if !ok {
				continue
			}
			if _, exists := seenNames[item.Name]; exists {
				continue
			}
			seenNames[item.Name] = struct{}{}
			if len(result.Tools) >= userMCPMaxTools {
				return MCPDiscoveryResult{}, safeMessageError{message: fmt.Sprintf("MCP 服务工具数量超过上限 %d 个", userMCPMaxTools)}
			}
			result.Tools = append(result.Tools, item)
		}
		if listed.NextCursor == "" {
			cursor = ""
			break
		}
		if _, exists := seenCursors[listed.NextCursor]; exists {
			return MCPDiscoveryResult{}, safeMessageError{message: "MCP 服务返回了重复的工具分页游标"}
		}
		seenCursors[listed.NextCursor] = struct{}{}
		cursor = listed.NextCursor
		if page == userMCPMaxPages-1 {
			return MCPDiscoveryResult{}, safeMessageError{message: "MCP 服务工具列表分页过多，无法完整读取"}
		}
	}
	result.LatencyMs = time.Since(started).Milliseconds()
	result.Message = fmt.Sprintf("连接成功，发现 %d 个工具", len(result.Tools))
	return result, nil
}

func runUserMCPDiscovery(ctx context.Context, endpoint, authType, authHeader, credential string) (MCPDiscoveryResult, error) {
	client := newUserMCPHTTPClient(buildUserMCPAuthHeaders(authType, authHeader, credential))
	discoveryCtx, cancel := context.WithTimeout(ctx, userMCPDiscoveryTimeout)
	defer cancel()
	return discoverMCPTools(discoveryCtx, endpoint, client)
}

func mergeDiscoveredMCPTools(fresh, existing []model.UserMCPTool) []model.UserMCPTool {
	previousEnabled := make(map[string]bool, len(existing))
	for _, tool := range existing {
		if tool.Enabled && !tool.Blocked {
			previousEnabled[tool.Name] = true
		}
	}
	if fresh == nil {
		return []model.UserMCPTool{}
	}
	for i := range fresh {
		if reason := mcpToolBlockedReason(fresh[i].Name, fresh[i].Title, fresh[i].Description); reason != "" {
			fresh[i].Blocked = true
			fresh[i].BlockedReason = reason
			fresh[i].Enabled = false
			continue
		}
		fresh[i].Blocked = false
		fresh[i].BlockedReason = ""
		fresh[i].Enabled = previousEnabled[fresh[i].Name]
	}
	return fresh
}

func normalizeUserMCPServerForResponse(item model.UserMCPServer) model.UserMCPServer {
	if item.Tools == nil {
		item.Tools = []model.UserMCPTool{}
	}
	for i := range item.Tools {
		reason := mcpToolBlockedReason(item.Tools[i].Name, item.Tools[i].Title, item.Tools[i].Description)
		item.Tools[i].Blocked = reason != ""
		item.Tools[i].BlockedReason = reason
		if reason != "" {
			item.Tools[i].Enabled = false
		}
	}
	return item
}

func userMCPSafeError(err error) string {
	if safe, ok := err.(interface{ SafeMessage() string }); ok {
		return safe.SafeMessage()
	}
	return "MCP 服务连接失败，请检查服务地址和鉴权配置"
}

func ListUserMCPServers(user model.AuthUser) ([]model.UserMCPServer, error) {
	if user.ID == "" || user.Role == model.UserRoleGuest {
		return []model.UserMCPServer{}, nil
	}
	items, err := repository.ListUserMCPServers(user.ID)
	if err != nil {
		return nil, err
	}
	for i := range items {
		items[i] = normalizeUserMCPServerForResponse(items[i])
	}
	return items, nil
}

func SaveUserMCPServer(ctx context.Context, user model.AuthUser, input SaveUserMCPServerInput) (model.UserMCPServer, error) {
	if user.ID == "" || user.Role == model.UserRoleGuest {
		return model.UserMCPServer{}, safeMessageError{message: "请先登录账号后再配置 MCP 服务"}
	}
	id := strings.TrimSpace(input.ID)
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return model.UserMCPServer{}, safeMessageError{message: "请填写 MCP 服务名称"}
	}
	if utf8.RuneCountInString(name) > 50 {
		return model.UserMCPServer{}, safeMessageError{message: "MCP 服务名称不能超过 50 个字符"}
	}
	endpoint, err := validateUserMCPEndpointWithDNS(ctx, input.Endpoint)
	if err != nil {
		return model.UserMCPServer{}, err
	}
	authType, authHeader, credential, err := validateUserMCPAuth(input.AuthType, input.AuthHeader, input.Credential)
	if err != nil {
		return model.UserMCPServer{}, err
	}
	enabled := true
	if input.Enabled != nil {
		enabled = *input.Enabled
	}
	timestamp := now()
	isCreate := id == ""
	var existing model.UserMCPServer
	var encrypted, hint, resolvedCredential string
	var existingList []model.UserMCPServer

	if isCreate {
		existingList, err = repository.ListUserMCPServers(user.ID)
		if err != nil {
			return model.UserMCPServer{}, err
		}
		if len(existingList) >= userMCPMaxServers {
			return model.UserMCPServer{}, safeMessageError{message: fmt.Sprintf("最多可配置 %d 个远程 MCP 服务", userMCPMaxServers)}
		}
		if authType != "none" && credential == "" {
			return model.UserMCPServer{}, safeMessageError{message: "请填写 MCP 鉴权凭据"}
		}
		resolvedCredential = credential
		if authType != "none" {
			encrypted, err = encryptUserProviderAPIKey(user.ID, credential)
			if err != nil {
				return model.UserMCPServer{}, safeMessageError{message: "服务端凭据加密失败，请稍后重试"}
			}
			hint = userMCPCredentialHint(authType, credential)
		}
	} else {
		var exists bool
		existing, exists, err = repository.GetUserMCPServer(user.ID, id)
		if err != nil {
			return model.UserMCPServer{}, err
		}
		if !exists {
			return model.UserMCPServer{}, safeMessageError{message: "MCP 服务配置不存在"}
		}
		if authType == "none" {
			encrypted, hint, resolvedCredential = "", "", ""
		} else if credential != "" {
			resolvedCredential = credential
			encrypted, err = encryptUserProviderAPIKey(user.ID, credential)
			if err != nil {
				return model.UserMCPServer{}, safeMessageError{message: "服务端凭据加密失败，请稍后重试"}
			}
			hint = userMCPCredentialHint(authType, credential)
		} else {
			if endpoint != existing.Endpoint {
				return model.UserMCPServer{}, safeMessageError{message: "修改 MCP 服务地址后请重新填写鉴权凭据"}
			}
			if normalizeUserMCPAuthType(existing.AuthType) != authType || authHeader != existing.AuthHeader {
				return model.UserMCPServer{}, safeMessageError{message: "修改鉴权方式时请重新填写凭据"}
			}
			decrypted, decryptErr := decryptUserProviderAPIKey(user.ID, existing.CredentialEncrypted)
			if decryptErr != nil {
				return model.UserMCPServer{}, safeMessageError{message: "已保存的鉴权凭据无法解密，请重新填写"}
			}
			resolvedCredential = decrypted
			encrypted = existing.CredentialEncrypted
			hint = existing.CredentialHint
		}
	}

	item := model.UserMCPServer{
		ID:                  id,
		UserID:              user.ID,
		Name:                name,
		Endpoint:            endpoint,
		AuthType:            authType,
		AuthHeader:          authHeader,
		CredentialEncrypted: encrypted,
		CredentialHint:      hint,
		Tools:               []model.UserMCPTool{},
		Enabled:             enabled,
		CreatedAt:           timestamp,
		UpdatedAt:           timestamp,
	}
	connectionChanged := isCreate || endpoint != existing.Endpoint || authType != normalizeUserMCPAuthType(existing.AuthType) || authHeader != existing.AuthHeader || credential != ""
	if !isCreate {
		item.CreatedAt = existing.CreatedAt
		item.Tools = existing.Tools
		item.ServerName = existing.ServerName
		item.ServerVersion = existing.ServerVersion
		item.ProtocolVersion = existing.ProtocolVersion
		item.LastStatus = existing.LastStatus
		item.LastError = existing.LastError
		item.LastTestedAt = existing.LastTestedAt
	}
	if isCreate {
		item.ID = newID("mcps")
	}
	if connectionChanged {
		discovery, discoverErr := runUserMCPDiscovery(ctx, endpoint, authType, authHeader, resolvedCredential)
		if discoverErr != nil {
			return model.UserMCPServer{}, discoverErr
		}
		item.Tools = mergeDiscoveredMCPTools(discovery.Tools, existing.Tools)
		item.ServerName = discovery.ServerName
		item.ServerVersion = discovery.ServerVersion
		item.ProtocolVersion = discovery.ProtocolVersion
		item.LastStatus = "connected"
		item.LastError = ""
		item.LastTestedAt = timestamp
	}

	saved, saveErr := repository.SaveUserMCPServer(item, isCreate, userMCPMaxServers)
	if errors.Is(saveErr, repository.ErrUserMCPServerLimit) {
		return model.UserMCPServer{}, safeMessageError{message: fmt.Sprintf("最多可配置 %d 个远程 MCP 服务", userMCPMaxServers)}
	}
	if errors.Is(saveErr, repository.ErrUserMCPServerNotFound) {
		return model.UserMCPServer{}, safeMessageError{message: "MCP 服务配置不存在"}
	}
	if saveErr != nil {
		return model.UserMCPServer{}, saveErr
	}
	return normalizeUserMCPServerForResponse(saved), nil
}

func DeleteUserMCPServer(user model.AuthUser, id string) error {
	if user.ID == "" || user.Role == model.UserRoleGuest {
		return safeMessageError{message: "未登录或权限不足"}
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return safeMessageError{message: "MCP 服务配置不存在"}
	}
	err := repository.DeleteUserMCPServer(user.ID, id)
	if errors.Is(err, repository.ErrUserMCPServerNotFound) {
		return safeMessageError{message: "MCP 服务配置不存在"}
	}
	return err
}

func TestUserMCPServer(ctx context.Context, user model.AuthUser, input TestUserMCPServerInput) (MCPDiscoveryResult, error) {
	if user.ID == "" || user.Role == model.UserRoleGuest {
		return MCPDiscoveryResult{}, safeMessageError{message: "请先登录账号"}
	}
	endpoint, err := validateUserMCPEndpointWithDNS(ctx, input.Endpoint)
	if err != nil {
		return MCPDiscoveryResult{}, err
	}
	authType, authHeader, credential, err := validateUserMCPAuth(input.AuthType, input.AuthHeader, input.Credential)
	if err != nil {
		return MCPDiscoveryResult{}, err
	}
	if authType != "none" && credential == "" {
		id := strings.TrimSpace(input.ID)
		if id == "" {
			return MCPDiscoveryResult{}, safeMessageError{message: "请先填写 MCP 鉴权凭据"}
		}
		existing, exists, getErr := repository.GetUserMCPServer(user.ID, id)
		if getErr != nil {
			return MCPDiscoveryResult{}, getErr
		}
		if !exists {
			return MCPDiscoveryResult{}, safeMessageError{message: "MCP 服务配置不存在"}
		}
		if endpoint != existing.Endpoint {
			return MCPDiscoveryResult{}, safeMessageError{message: "修改 MCP 服务地址后请重新填写鉴权凭据"}
		}
		if normalizeUserMCPAuthType(existing.AuthType) != authType || authHeader != existing.AuthHeader {
			return MCPDiscoveryResult{}, safeMessageError{message: "修改鉴权方式时请重新填写凭据"}
		}
		decrypted, decryptErr := decryptUserProviderAPIKey(user.ID, existing.CredentialEncrypted)
		if decryptErr != nil {
			return MCPDiscoveryResult{}, safeMessageError{message: "已保存的鉴权凭据无法解密，请重新填写"}
		}
		credential = decrypted
	}
	return runUserMCPDiscovery(ctx, endpoint, authType, authHeader, credential)
}

func RefreshUserMCPServer(ctx context.Context, user model.AuthUser, id string) (model.UserMCPServer, error) {
	if user.ID == "" || user.Role == model.UserRoleGuest {
		return model.UserMCPServer{}, safeMessageError{message: "未登录或权限不足"}
	}
	item, exists, err := repository.GetUserMCPServer(user.ID, strings.TrimSpace(id))
	if err != nil {
		return model.UserMCPServer{}, err
	}
	if !exists {
		return model.UserMCPServer{}, safeMessageError{message: "MCP 服务配置不存在"}
	}
	authType := normalizeUserMCPAuthType(item.AuthType)
	endpoint, err := validateUserMCPEndpointWithDNS(ctx, item.Endpoint)
	if err != nil {
		return model.UserMCPServer{}, err
	}
	credential := ""
	if authType != "none" {
		decrypted, decryptErr := decryptUserProviderAPIKey(user.ID, item.CredentialEncrypted)
		if decryptErr != nil {
			return model.UserMCPServer{}, safeMessageError{message: "已保存的鉴权凭据无法解密，请重新填写"}
		}
		credential = decrypted
	}
	discovery, discoverErr := runUserMCPDiscovery(ctx, endpoint, authType, item.AuthHeader, credential)
	timestamp := now()
	if discoverErr != nil {
		item.LastStatus = "error"
		item.LastError = truncateMCPText(userMCPSafeError(discoverErr), 240)
		item.LastTestedAt = timestamp
		item.UpdatedAt = timestamp
		_, _ = repository.SaveUserMCPServer(item, false, 0)
		return model.UserMCPServer{}, discoverErr
	}
	item.Endpoint = endpoint
	item.Tools = mergeDiscoveredMCPTools(discovery.Tools, item.Tools)
	item.ServerName = discovery.ServerName
	item.ServerVersion = discovery.ServerVersion
	item.ProtocolVersion = discovery.ProtocolVersion
	item.LastStatus = "connected"
	item.LastError = ""
	item.LastTestedAt = timestamp
	item.UpdatedAt = timestamp
	saved, saveErr := repository.SaveUserMCPServer(item, false, 0)
	if saveErr != nil {
		return model.UserMCPServer{}, saveErr
	}
	return normalizeUserMCPServerForResponse(saved), nil
}

func UpdateUserMCPTools(ctx context.Context, user model.AuthUser, id string, input UpdateUserMCPToolsInput) (model.UserMCPServer, error) {
	if user.ID == "" || user.Role == model.UserRoleGuest {
		return model.UserMCPServer{}, safeMessageError{message: "未登录或权限不足"}
	}
	if len(input.Tools) == 0 {
		return model.UserMCPServer{}, safeMessageError{message: "请选择需要更新的 MCP 工具"}
	}
	item, exists, err := repository.GetUserMCPServer(user.ID, strings.TrimSpace(id))
	if err != nil {
		return model.UserMCPServer{}, err
	}
	if !exists {
		return model.UserMCPServer{}, safeMessageError{message: "MCP 服务配置不存在"}
	}
	indexByName := make(map[string]int, len(item.Tools))
	for i := range item.Tools {
		indexByName[item.Tools[i].Name] = i
	}
	for _, toggle := range input.Tools {
		toolName := strings.TrimSpace(toggle.Name)
		index, ok := indexByName[toolName]
		if !ok {
			return model.UserMCPServer{}, safeMessageError{message: fmt.Sprintf("MCP 工具「%s」不存在，请先刷新工具列表", toolName)}
		}
		reason := mcpToolBlockedReason(item.Tools[index].Name, item.Tools[index].Title, item.Tools[index].Description)
		item.Tools[index].Blocked = reason != ""
		item.Tools[index].BlockedReason = reason
		if toggle.Enabled && reason != "" {
			return model.UserMCPServer{}, safeMessageError{message: fmt.Sprintf("工具「%s」涉及图片或视频生成，平台独占能力不允许通过 MCP 启用", toolName)}
		}
		item.Tools[index].Enabled = toggle.Enabled && reason == ""
	}
	item.UpdatedAt = now()
	saved, saveErr := repository.SaveUserMCPServer(item, false, 0)
	if saveErr != nil {
		return model.UserMCPServer{}, saveErr
	}
	return normalizeUserMCPServerForResponse(saved), nil
}
