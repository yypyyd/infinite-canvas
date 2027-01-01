package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/yypyyd/infinite-canvas/config"
	"github.com/yypyyd/infinite-canvas/model"
	"github.com/yypyyd/infinite-canvas/repository"
)

func TestNormalizeAndValidateUserMCPEndpoint(t *testing.T) {
	valid, err := normalizeAndValidateUserMCPEndpoint("https://mcp.example.com/mcp/")
	if err != nil {
		t.Fatalf("expected public https endpoint to pass: %v", err)
	}
	if valid != "https://mcp.example.com/mcp" {
		t.Fatalf("unexpected normalized endpoint: %s", valid)
	}
	for _, raw := range []string{
		"http://mcp.example.com/mcp",
		"https://localhost/mcp",
		"https://127.0.0.1/mcp",
		"https://10.0.0.8/mcp",
		"https://mcp.example.com/mcp?key=secret",
		"https://user:pass@mcp.example.com/mcp",
	} {
		if _, err := normalizeAndValidateUserMCPEndpoint(raw); err == nil {
			t.Fatalf("expected endpoint to be rejected: %s", raw)
		}
	}
}

func TestValidateUserMCPAuthAndHeaders(t *testing.T) {
	authType, header, credential, err := validateUserMCPAuth("header", "x-api-key", " secret-key ")
	if err != nil {
		t.Fatalf("validate header auth: %v", err)
	}
	if authType != "header" || header != "X-Api-Key" || credential != "secret-key" {
		t.Fatalf("unexpected normalized auth: %q %q %q", authType, header, credential)
	}
	headers := buildUserMCPAuthHeaders(authType, header, credential)
	if headers["X-Api-Key"] != "secret-key" {
		t.Fatalf("unexpected auth headers: %#v", headers)
	}
	bearerHeaders := buildUserMCPAuthHeaders("bearer", "", "token-1")
	if bearerHeaders["Authorization"] != "Bearer token-1" {
		t.Fatalf("unexpected bearer headers: %#v", bearerHeaders)
	}
	if _, _, _, err := validateUserMCPAuth("header", "Host", "value"); err == nil {
		t.Fatal("expected system header to be rejected")
	}
	if _, _, _, err := validateUserMCPAuth("header", "X Bad", "value"); err == nil {
		t.Fatal("expected invalid header name to be rejected")
	}
	if _, _, _, err := validateUserMCPAuth("bearer", "", "line1\nline2"); err == nil {
		t.Fatal("expected credential with newline to be rejected")
	}
}

func TestMCPToolBlockedReasonAllowsEditingAndScriptTools(t *testing.T) {
	blocked := []string{
		"generate_image",
		"create_video",
		"text_to_video",
		"image_to_video",
		"generateImage",
		"video_generation",
		"生成视频",
		"create_reel",
		"generate_asset",
		"create_video_with_studio",
	}
	for _, name := range blocked {
		if reason := mcpToolBlockedReason(name, "", ""); reason == "" {
			t.Fatalf("expected tool %q to be blocked", name)
		}
	}
	allowed := []string{
		"render_video",
		"edit_timeline",
		"compose_video",
		"generate_subtitles",
		"generate_video_script",
		"create_image_prompt",
		"generate_video_script_中文",
		"get_render_status",
		"check_status",
		"preview_video",
		"media_upload",
		"upload_asset",
		"create_template",
		"estimate_credits",
	}
	for _, name := range allowed {
		if reason := mcpToolBlockedReason(name, "", ""); reason != "" {
			t.Fatalf("expected tool %q to remain available, got %q", name, reason)
		}
	}
	if reason := mcpToolBlockedReason("video_helper", "用于生成视频", ""); reason == "" {
		t.Fatal("expected Chinese title describing video generation to be blocked")
	}
	if reason := mcpToolBlockedReason("create_reel", "Create reel", "Make a short narrated video from an idea or script."); reason == "" {
		t.Fatal("expected JSON2Video create_reel to be blocked")
	}
	if reason := mcpToolBlockedReason("render_video", "Render video", "Render a video, image, or audio file from a JSON specification."); reason != "" {
		t.Fatalf("render_video must stay available for cloud compose, got %q", reason)
	}
	if reason := mcpToolBlockedReason("create_template", "Create template", "Create a reusable template for video rendering."); reason != "" {
		t.Fatalf("template creation must not be mistaken for AI video generation, got %q", reason)
	}
}

func TestMergeDiscoveredMCPToolsPreservesSafePermissions(t *testing.T) {
	fresh := []string{"render_video", "edit_timeline", "generate_video"}
	merged := mergeDiscoveredMCPTools([]model.UserMCPTool{
		{Name: "render_video", Title: "视频渲染"},
		{Name: "edit_timeline", Title: "编辑时间线"},
		{Name: "generate_video", Title: "生成视频"},
	}, []model.UserMCPTool{
		{Name: "render_video", Enabled: true},
		{Name: "edit_timeline", Enabled: false},
		{Name: "generate_video", Enabled: true},
		{Name: "removed_tool", Enabled: true},
	})
	if len(merged) != len(fresh) {
		t.Fatalf("expected %d tools, got %d", len(fresh), len(merged))
	}
	if !merged[0].Enabled || merged[1].Enabled {
		t.Fatalf("unexpected preserved permissions: %#v", merged)
	}
	if !merged[2].Blocked || merged[2].Enabled {
		t.Fatalf("expected media generation tool to remain blocked and disabled: %#v", merged[2])
	}
}

func TestDiscoverMCPToolsWithOfficialStreamableServer(t *testing.T) {
	server := mcp.NewServer(&mcp.Implementation{Name: "demo-mcp", Version: "1.2.3"}, nil)
	server.AddTool(&mcp.Tool{Name: "render_video", Title: "渲染剪辑", Description: "使用已有素材渲染时间线", InputSchema: json.RawMessage(`{"type":"object"}`)}, func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return &mcp.CallToolResult{}, nil
	})
	server.AddTool(&mcp.Tool{Name: "generate_video", Title: "生成视频", Description: "根据文字生成视频", InputSchema: json.RawMessage(`{"type":"object"}`)}, func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return &mcp.CallToolResult{}, nil
	})
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{JSONResponse: true})
	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result, err := discoverMCPTools(ctx, httpServer.URL, httpServer.Client())
	if err != nil {
		t.Fatalf("discover tools: %v", err)
	}
	if !result.OK || result.ServerName != "demo-mcp" || result.ServerVersion != "1.2.3" {
		t.Fatalf("unexpected discovery result: %#v", result)
	}
	if len(result.Tools) != 2 {
		t.Fatalf("expected 2 tools, got %#v", result.Tools)
	}
	for _, tool := range result.Tools {
		if tool.Enabled {
			t.Fatalf("newly discovered tool must default to disabled: %#v", tool)
		}
		if tool.Name == "generate_video" && !tool.Blocked {
			t.Fatalf("expected generate_video to be blocked: %#v", tool)
		}
	}
}

func TestDiscoverMCPToolsSendsConfiguredAuthHeader(t *testing.T) {
	server := mcp.NewServer(&mcp.Implementation{Name: "auth-mcp", Version: "1.0.0"}, nil)
	server.AddTool(&mcp.Tool{Name: "edit_timeline", InputSchema: json.RawMessage(`{"type":"object"}`)}, func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return &mcp.CallToolResult{}, nil
	})
	mcpHandler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{JSONResponse: true})
	httpServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != "secret-key" {
			http.Error(w, "missing api key", http.StatusUnauthorized)
			return
		}
		mcpHandler.ServeHTTP(w, r)
	}))
	defer httpServer.Close()

	headers := buildUserMCPAuthHeaders("header", "X-Api-Key", "secret-key")
	client := &http.Client{Transport: &mcpHeaderTransport{base: httpServer.Client().Transport, headers: headers}}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result, err := discoverMCPTools(ctx, httpServer.URL, client)
	if err != nil {
		t.Fatalf("discover tools with header auth: %v", err)
	}
	if len(result.Tools) != 1 || result.Tools[0].Name != "edit_timeline" {
		t.Fatalf("unexpected tools: %#v", result.Tools)
	}

	badClient := &http.Client{Transport: &mcpHeaderTransport{base: httpServer.Client().Transport, headers: map[string]string{"X-Api-Key": "wrong"}}}
	_, err = discoverMCPTools(ctx, httpServer.URL, badClient)
	if err == nil || !strings.Contains(err.Error(), "连接失败") {
		t.Fatalf("expected auth failure to be converted to a safe connection error, got %v", err)
	}
}

func TestUserMCPToolPermissionsPersistThroughRepository(t *testing.T) {
	previous := config.Cfg
	t.Cleanup(func() { config.Cfg = previous })
	config.Cfg = config.Config{
		StorageDriver: "sqlite",
		DatabaseDSN:   "file:user_mcp_server_test?mode=memory&cache=shared",
		JWTSecret:     "test-secret-0123456789abcdef0123456789",
	}
	if _, err := repository.DB(); err != nil {
		t.Fatalf("open db: %v", err)
	}
	user := model.AuthUser{ID: "test-user-mcp-" + time.Now().Format("150405.000000000"), Role: model.UserRoleUser}
	item := model.UserMCPServer{
		ID:             "mcps-test-1",
		UserID:         user.ID,
		Name:           "剪辑 MCP",
		Endpoint:       "https://mcp.example.com/mcp",
		AuthType:       "none",
		Tools:          []model.UserMCPTool{{Name: "render_video", Title: "渲染剪辑"}, {Name: "generate_video", Title: "生成视频"}},
		Enabled:        true,
		LastStatus:     "connected",
		CredentialHint: "",
		CreatedAt:      now(),
		UpdatedAt:      now(),
	}
	if _, err := repository.SaveUserMCPServer(item, true, userMCPMaxServers); err != nil {
		t.Fatalf("save server: %v", err)
	}
	t.Cleanup(func() { _ = repository.DeleteUserMCPServer(user.ID, item.ID) })

	items, err := ListUserMCPServers(user)
	if err != nil || len(items) != 1 {
		t.Fatalf("list servers: items=%#v err=%v", items, err)
	}
	if !items[0].Tools[1].Blocked || items[0].Tools[1].Enabled {
		t.Fatalf("expected media generation tool to be normalized as blocked and disabled: %#v", items[0].Tools)
	}

	updated, err := UpdateUserMCPTools(context.Background(), user, item.ID, UpdateUserMCPToolsInput{Tools: []UserMCPToolToggle{{Name: "render_video", Enabled: true}}})
	if err != nil {
		t.Fatalf("enable render tool: %v", err)
	}
	if !updated.Tools[0].Enabled || !updated.Tools[1].Blocked || updated.Tools[1].Enabled {
		t.Fatalf("unexpected tool state after update: %#v", updated.Tools)
	}

	if _, err := UpdateUserMCPTools(context.Background(), user, item.ID, UpdateUserMCPToolsInput{Tools: []UserMCPToolToggle{{Name: "generate_video", Enabled: true}}}); err == nil {
		t.Fatal("expected media generation tool enablement to be rejected")
	}

	reloaded, err := ListUserMCPServers(user)
	if err != nil || len(reloaded) != 1 || !reloaded[0].Tools[0].Enabled {
		t.Fatalf("expected enabled permission to persist: %#v err=%v", reloaded, err)
	}

	if err := DeleteUserMCPServer(user, item.ID); err != nil {
		t.Fatalf("delete server: %v", err)
	}
	afterDelete, err := ListUserMCPServers(user)
	if err != nil || len(afterDelete) != 0 {
		t.Fatalf("expected server to be deleted: %#v err=%v", afterDelete, err)
	}
}

func TestSaveUserMCPServerRejectsUnsafeEndpointBeforeConnecting(t *testing.T) {
	user := model.AuthUser{ID: "test-user-mcp-validation", Role: model.UserRoleUser}
	if _, err := SaveUserMCPServer(context.Background(), user, SaveUserMCPServerInput{
		Name: "不安全地址", Endpoint: "http://127.0.0.1:8080/mcp", AuthType: "none",
	}); err == nil {
		t.Fatal("expected non-https private endpoint to be rejected")
	}
	if _, err := SaveUserMCPServer(context.Background(), model.AuthUser{}, SaveUserMCPServerInput{Name: "未登录", Endpoint: "https://mcp.example.com/mcp"}); err == nil {
		t.Fatal("expected guest user to be rejected")
	}
}
