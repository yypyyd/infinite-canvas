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
	"github.com/yypyyd/infinite-canvas/model"
)

func floatPtr(value float64) *float64 { return &value }

func TestBuildCloudComposePayloads(t *testing.T) {
	spec := CanvasComposeSpec{
		Title:         "demo",
		AspectRatio:   "9:16",
		Resolution:    "720p",
		Transition:    "fade",
		BGMVolume:     floatPtr(0.2),
		CloudServerID: "mcps_demo",
		Clips: []CanvasComposeClip{
			{NodeID: "v1", Kind: "video", StorageKey: "video/a.mp4", TrimStartSec: floatPtr(1), TrimEndSec: floatPtr(4), MuteOriginal: true, Subtitle: "第一镜字幕"},
			{NodeID: "i1", Kind: "image", StorageKey: "image/b.jpg", DurationSec: floatPtr(4), Motion: "zoom_in", VoiceStorageKey: "audio/voice.mp3", VoiceDelaySec: 0.4, Subtitles: []CanvasComposeSubtitle{{Text: "第二镜", StartSec: 0.2, EndSec: 1.8}}},
		},
	}
	media := cloudComposeMedia{
		clipURLs:       []string{"https://cdn.example.com/a.mp4", "https://cdn.example.com/b.jpg"},
		voiceURLs:      []string{"", "https://cdn.example.com/voice.mp3"},
		voiceDurations: []float64{0, 1.5},
		clipDurations:  []float64{3, 4},
		bgmURL:         "https://cdn.example.com/bgm.mp3",
	}
	movie, err := buildJSON2VideoMovie(spec, media, 720, 1280)
	if err != nil {
		t.Fatalf("build JSON2Video movie: %v", err)
	}
	if movie["resolution"] != "custom" || movie["width"] != 720 || movie["height"] != 1280 {
		t.Fatalf("unexpected JSON2Video output size: %#v", movie)
	}
	scenes, ok := movie["scenes"].([]map[string]any)
	if !ok || len(scenes) != 2 {
		t.Fatalf("unexpected JSON2Video scenes: %#v", movie["scenes"])
	}
	firstElements := scenes[0]["elements"].([]map[string]any)
	firstVisual := firstElements[0]
	if firstVisual["type"] != "video" || firstVisual["seek"] != 1.0 || firstVisual["muted"] != true {
		t.Fatalf("unexpected first visual element: %#v", firstVisual)
	}
	if _, ok := scenes[0]["transition"]; ok {
		t.Fatalf("first scene should not carry transition: %#v", scenes[0])
	}
	if transition, ok := scenes[1]["transition"].(map[string]any); !ok || transition["type"] != "xfade" {
		t.Fatalf("expected fade transition on second scene: %#v", scenes[1])
	}
	secondElements := scenes[1]["elements"].([]map[string]any)
	if secondElements[0]["type"] != "image" || secondElements[0]["zoom"] != 0.08 {
		t.Fatalf("unexpected image visual element: %#v", secondElements[0])
	}
	if secondElements[1]["type"] != "audio" || secondElements[1]["start"] != 0.4 {
		t.Fatalf("unexpected voice element: %#v", secondElements[1])
	}
	if secondElements[2]["type"] != "text" || secondElements[2]["text"] != "第二镜" {
		t.Fatalf("unexpected subtitle element: %#v", secondElements[2])
	}
	bgmElements := movie["elements"].([]map[string]any)
	if bgmElements[0]["loop"] != -1 || bgmElements[0]["volume"] != 0.2 {
		t.Fatalf("unexpected JSON2Video bgm element: %#v", bgmElements[0])
	}

	edit, err := buildShotstackEdit(spec, media, 720, 1280)
	if err != nil {
		t.Fatalf("build Shotstack edit: %v", err)
	}
	output := edit["output"].(map[string]any)
	size := output["size"].(map[string]any)
	if output["format"] != "mp4" || size["width"] != 720 || size["height"] != 1280 {
		t.Fatalf("unexpected Shotstack output: %#v", output)
	}
	tracks := edit["timeline"].(map[string]any)["tracks"].([]map[string]any)
	if len(tracks) != 4 {
		t.Fatalf("expected visual/audio/subtitle/bgm tracks, got %d", len(tracks))
	}
	visualClips := tracks[0]["clips"].([]map[string]any)
	secondVisual := visualClips[1]
	if secondVisual["effect"] != "zoomIn" || secondVisual["length"] != 4.0 {
		t.Fatalf("unexpected Shotstack image clip: %#v", secondVisual)
	}
	if _, exists := secondVisual["asset"].(map[string]any)["effect"]; exists {
		t.Fatalf("Shotstack effect must be clip-level: %#v", secondVisual)
	}
	firstVisualClip := visualClips[0]
	if firstVisualClip["asset"].(map[string]any)["trim"] != 1.0 || firstVisualClip["asset"].(map[string]any)["volume"] != 0.0 {
		t.Fatalf("unexpected Shotstack video clip: %#v", firstVisualClip)
	}
	if len(tracks[1]["clips"].([]map[string]any)) != 1 || len(tracks[2]["clips"].([]map[string]any)) != 2 {
		t.Fatalf("unexpected Shotstack audio/subtitle tracks: %#v", tracks)
	}
}

func TestParseCloudRenderState(t *testing.T) {
	j2v := parseCloudRenderState(`{"success":true,"project":"proj_123","status":"pending"}`)
	if j2v.ID != "proj_123" || j2v.Status != "pending" {
		t.Fatalf("unexpected JSON2Video pending state: %#v", j2v)
	}
	j2vDone := parseCloudRenderState("工具返回：\n```json\n{\"success\":true,\"status\":\"done\",\"url\":\"https://cdn.example.com/out.mp4\",\"duration\":12.5}\n```")
	if j2vDone.URL != "https://cdn.example.com/out.mp4" || j2vDone.DurationSec != 12.5 || !cloudRenderFinished(j2vDone.Status) {
		t.Fatalf("unexpected JSON2Video done state: %#v", j2vDone)
	}
	shotstack := parseCloudRenderState(`{"success":true,"response":{"id":"render_9","status":"queued"}}`)
	if shotstack.ID != "render_9" || shotstack.Status != "queued" {
		t.Fatalf("unexpected Shotstack queued state: %#v", shotstack)
	}
	shotstackDone := parseCloudRenderState(`{"success":true,"response":{"id":"render_9","status":"done","url":"https://cdn.example.com/s.mp4"}}`)
	if shotstackDone.URL != "https://cdn.example.com/s.mp4" || !cloudRenderFinished(shotstackDone.Status) {
		t.Fatalf("unexpected Shotstack done state: %#v", shotstackDone)
	}
	failed := parseCloudRenderState(`{"success":false,"response":{"status":"failed","error":{"message":"quota exhausted"}}}`)
	if !cloudRenderFailed(failed.Status) || failed.Error != "quota exhausted" {
		t.Fatalf("unexpected failed state: %#v", failed)
	}
}

func TestCloudComposeProviderDetection(t *testing.T) {
	if got := cloudComposeProvider("https://mcp.json2video.com/mcp"); got != "json2video" {
		t.Fatalf("unexpected JSON2Video provider: %q", got)
	}
	if got := cloudComposeProvider("https://mcp.shotstack.io/"); got != "shotstack" {
		t.Fatalf("unexpected Shotstack provider: %q", got)
	}
	if got := cloudComposeProvider("https://example.com/mcp"); got != "" {
		t.Fatalf("unexpected unknown provider: %q", got)
	}
}

func TestUserAudioModalitiesAndPaths(t *testing.T) {
	for raw, want := range map[string]string{"audio": "audio", "music": "music", "sfx": "sfx", "text": "text", "": "text"} {
		if got := normalizeUserProviderModality(raw); got != want {
			t.Fatalf("normalizeUserProviderModality(%q)=%q want %q", raw, got, want)
		}
	}
	normalized, err := normalizeAndValidateUserProviderURL("https://api.example.com/v1/audio/music")
	if err != nil || normalized != "https://api.example.com/v1" {
		t.Fatalf("unexpected music URL normalization: %q err=%v", normalized, err)
	}
	normalized, err = normalizeAndValidateUserProviderURL("https://api.example.com/v1/audio/sfx/")
	if err != nil || normalized != "https://api.example.com/v1" {
		t.Fatalf("unexpected sfx URL normalization: %q err=%v", normalized, err)
	}
	if userProviderAudioPath("music") != "/audio/music" || userProviderAudioPath("sfx") != "/audio/sfx" || userProviderAudioPath("audio") != "/audio/speech" {
		t.Fatal("unexpected audio provider paths")
	}
	if pricing := UserProviderModelPricingResult("byok:p:m", "music"); pricing.Snapshot.Operation != "music" || pricing.Snapshot.Modality != "music" {
		t.Fatalf("unexpected music pricing snapshot: %#v", pricing.Snapshot)
	}
	if pricing := UserProviderModelPricingResult("byok:p:s", "sfx"); pricing.Snapshot.Operation != "sfx" || pricing.Snapshot.Modality != "sfx" {
		t.Fatalf("unexpected sfx pricing snapshot: %#v", pricing.Snapshot)
	}
}

func TestAgentMCPToolSchemaPolicyAndArguments(t *testing.T) {
	servers := []model.UserMCPServer{
		{
			ID: "mcps_enabled", Name: "剪辑扩展", Enabled: true, Tools: []model.UserMCPTool{
				{Name: "edit_timeline", Title: "编辑时间线", Description: "调整轨道", Enabled: true, InputSchema: `{"$schema":"https://json-schema.org/draft/2020-12/schema","type":"object","properties":{"timelineId":{"type":"string"}},"required":["timelineId"]}`},
				{Name: "generate_video", Title: "生成视频", Blocked: true, Enabled: true},
				{Name: "not_enabled", Enabled: false},
			},
		},
		{ID: "mcps_disabled", Name: "停用服务", Enabled: false, Tools: []model.UserMCPTool{{Name: "edit_timeline", Enabled: true}}},
	}
	functions := enabledUserMCPToolFunctions(servers)
	if len(functions) != 1 || functions[0].Tool.Name != "edit_timeline" {
		t.Fatalf("expected only enabled safe tool from enabled server, got %#v", functions)
	}
	schemas := agentMCPToolSchemasFromFunctions(functions)
	if len(schemas) != 1 {
		t.Fatalf("expected one schema, got %#v", schemas)
	}
	function := schemas[0].(map[string]any)["function"].(map[string]any)
	if function["name"] != functions[0].Function || !strings.HasPrefix(function["name"].(string), "mcp_") {
		t.Fatalf("unexpected MCP function name: %#v", function)
	}
	params := function["parameters"].(map[string]any)
	if params["type"] != "object" || params["properties"] == nil {
		t.Fatalf("unexpected MCP parameter schema: %#v", params)
	}
	if _, exists := params["$schema"]; exists {
		t.Fatalf("expected $schema stripped from model tool schema: %#v", params)
	}
	if description := function["description"].(string); !strings.Contains(description, "剪辑扩展") || strings.Contains(description, "api key") {
		t.Fatalf("unexpected MCP description: %s", description)
	}
	if fallback := mcpToolSchemaObject("not-json"); fallback["type"] != "object" {
		t.Fatalf("unexpected fallback schema: %#v", fallback)
	}

	canonical := canonicalAgentToolName(functions[0].Function)
	if canonical != functions[0].Canonical || !agentServerTool(canonical) {
		t.Fatalf("unexpected MCP canonical name: %s", canonical)
	}
	decoded, _, err := decodeAgentToolArguments(functions[0].Function, `{"timelineId":"abc"}`, agentNodeAuthorization{})
	if err != nil {
		t.Fatalf("decode MCP arguments: %v", err)
	}
	args, ok := decoded.(agentMCPToolArguments)
	if !ok || args.Name != canonical || !strings.Contains(string(args.Arguments), "timelineId") {
		t.Fatalf("unexpected decoded MCP arguments: %#v", decoded)
	}
	if _, _, err := decodeAgentToolArguments(functions[0].Function, `[1,2]`, agentNodeAuthorization{}); err == nil {
		t.Fatal("expected non-object MCP arguments to be rejected")
	}
}

func TestCallMCPToolRoundTripWithOfficialSDK(t *testing.T) {
	server := mcp.NewServer(&mcp.Implementation{Name: "echo-mcp", Version: "1.0.0"}, nil)
	server.AddTool(&mcp.Tool{Name: "edit_timeline", InputSchema: json.RawMessage(`{"type":"object","properties":{"timelineId":{"type":"string"}}}`)}, func(_ context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var arguments map[string]string
		if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
			return nil, err
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "updated:" + arguments["timelineId"]}}}, nil
	})
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{JSONResponse: true})
	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
	transport := &mcp.StreamableClientTransport{Endpoint: httpServer.URL, HTTPClient: httpServer.Client(), DisableStandaloneSSE: true}
	session, err := client.Connect(ctx, transport, nil)
	if err != nil {
		t.Fatalf("connect test MCP server: %v", err)
	}
	defer session.Close()
	result, err := callMCPTool(ctx, session, "edit_timeline", map[string]any{"timelineId": "tl_1"})
	if err != nil {
		t.Fatalf("call MCP tool: %v", err)
	}
	if text := mcpCallResultText(result); text != "updated:tl_1" {
		t.Fatalf("unexpected MCP call result: %q", text)
	}
}
