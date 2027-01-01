package service

import (
	"context"
	"encoding/json"
	"fmt"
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
		clipStarts:     []float64{1, 0},
		voiceDurations: []float64{0, 1.5},
		clipDurations:  []float64{3, 4},
		bgmURL:         "https://cdn.example.com/bgm.mp3",
		bgmDuration:    3.0,
	}
	movie, err := buildJSON2VideoMovie(spec, media, 720, 1280)
	if err != nil {
		t.Fatalf("build JSON2Video movie: %v", err)
	}
	if movie["resolution"] != "custom" || movie["width"] != 720 || movie["height"] != 1280 || movie["fps"] != 30 {
		t.Fatalf("unexpected JSON2Video output settings: %#v", movie)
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
	if _, exists := firstVisual["volume"]; exists {
		t.Fatalf("muted original clip must not pass volume: %#v", firstVisual)
	}
	if firstVisual["fade-out"] != 0.22 {
		t.Fatalf("expected local-equivalent fade-out on first clip: %#v", firstVisual)
	}
	if _, exists := firstVisual["fade-in"]; exists {
		t.Fatalf("first clip should not fade in: %#v", firstVisual)
	}
	if _, ok := scenes[0]["transition"]; ok || func() bool { _, ok := scenes[1]["transition"]; return ok }() {
		t.Fatalf("JSON2Video scenes must not use transition: %#v", scenes)
	}
	secondElements := scenes[1]["elements"].([]map[string]any)
	if secondElements[0]["type"] != "image" || secondElements[0]["zoom"] != 1 || secondElements[0]["fade-in"] != 0.22 {
		t.Fatalf("unexpected image visual element: %#v", secondElements[0])
	}
	if secondElements[1]["type"] != "audio" || secondElements[1]["start"] != 0.4 || secondElements[1]["duration"] != 1.5 {
		t.Fatalf("unexpected voice element: %#v", secondElements[1])
	}
	subtitleEl := secondElements[2]
	if subtitleEl["type"] != "text" || subtitleEl["text"] != "第二镜" || subtitleEl["style"] != "001" || subtitleEl["position"] != "custom" {
		t.Fatalf("unexpected subtitle element: %#v", subtitleEl)
	}
	if subtitleEl["start"] != 0.2 || subtitleEl["duration"] != 1.6 {
		t.Fatalf("unexpected subtitle timing: %#v", subtitleEl)
	}
	settings := subtitleEl["settings"].(map[string]any)
	if settings["font-family"] != "Noto Sans SC" || settings["margin"] != "0px" || settings["line-height"] != "1.32" {
		t.Fatalf("unexpected subtitle style settings: %#v", settings)
	}
	if _, exists := settings["white-space"]; exists {
		t.Fatalf("unsupported/ambiguous CSS property should not be sent: %#v", settings)
	}
	bgmElements := movie["elements"].([]map[string]any)
	if bgmElements[0]["loop"] != -1 || bgmElements[0]["duration"] != -2 || bgmElements[0]["volume"] != 0.2 || bgmElements[0]["fade-in"] != 0.4 {
		t.Fatalf("unexpected JSON2Video bgm element: %#v", bgmElements[0])
	}

	edit, err := buildShotstackEdit(spec, media, 720, 1280)
	if err != nil {
		t.Fatalf("build Shotstack edit: %v", err)
	}
	if len(edit) != 2 || edit["timeline"] == nil || edit["output"] == nil {
		t.Fatalf("Shotstack render_video expects top-level timeline/output only: %#v", edit)
	}
	output := edit["output"].(map[string]any)
	size := output["size"].(map[string]any)
	if output["format"] != "mp4" || output["fps"] != 30 || size["width"] != 720 || size["height"] != 1280 {
		t.Fatalf("unexpected Shotstack output: %#v", output)
	}
	timeline := edit["timeline"].(map[string]any)
	if timeline["background"] != "#000000" {
		t.Fatalf("expected explicit black background for fade transitions: %#v", timeline)
	}
	tracks := timeline["tracks"].([]map[string]any)
	if len(tracks) != 4 {
		t.Fatalf("expected subtitle/voice/bgm/visual tracks, got %d", len(tracks))
	}
	subtitleClips := tracks[0]["clips"].([]map[string]any)
	if len(subtitleClips) != 2 {
		t.Fatalf("expected two subtitle clips, got %#v", subtitleClips)
	}
	firstSubtitle := subtitleClips[0]
	if firstSubtitle["position"] != "bottom" || firstSubtitle["offset"].(map[string]any)["y"] != cloudComposePortraitMargin {
		t.Fatalf("unexpected first subtitle placement: %#v", firstSubtitle)
	}
	asset := firstSubtitle["asset"].(map[string]any)
	if asset["type"] != "rich-text" || asset["align"].(map[string]any)["vertical"] != "bottom" {
		t.Fatalf("unexpected rich-text subtitle asset: %#v", asset)
	}
	font := asset["font"].(map[string]any)
	if font["family"] != cloudShotstackFontFamily || font["color"] != "#ffffff" {
		t.Fatalf("unexpected Shotstack subtitle font: %#v", font)
	}
	if asset["style"].(map[string]any)["lineHeight"] != 1.32 {
		t.Fatalf("unexpected Shotstack subtitle style: %#v", asset["style"])
	}
	if asset["stroke"].(map[string]any)["color"] != "#000000" || asset["shadow"].(map[string]any)["blur"] != 6 {
		t.Fatalf("unexpected Shotstack subtitle stroke/shadow: %#v", asset)
	}
	if _, exists := asset["width"]; exists {
		t.Fatalf("Shotstack rich-text width/height must be clip-level, not asset-level: %#v", asset)
	}
	if firstSubtitle["width"].(int) <= 0 || firstSubtitle["height"].(int) <= 0 {
		t.Fatalf("Shotstack subtitle clip needs bounding box dimensions: %#v", firstSubtitle)
	}
	fonts, ok := timeline["fonts"].([]map[string]any)
	if !ok || len(fonts) != 1 || fonts[0]["src"] != cloudShotstackFontSource {
		t.Fatalf("expected timeline.fonts to register Noto Sans SC: %#v", timeline["fonts"])
	}

	voiceClips := tracks[1]["clips"].([]map[string]any)
	if len(voiceClips) != 1 || voiceClips[0]["start"] != 3.4 || voiceClips[0]["length"] != 1.5 {
		t.Fatalf("unexpected Shotstack voice track: %#v", voiceClips)
	}
	bgmClips := tracks[2]["clips"].([]map[string]any)
	if len(bgmClips) != 3 {
		t.Fatalf("expected looped BGM clips for short source, got %#v", bgmClips)
	}
	if bgmClips[0]["asset"].(map[string]any)["effect"] != "fadeIn" || bgmClips[1]["asset"].(map[string]any)["effect"] != nil || bgmClips[2]["asset"].(map[string]any)["effect"] != "fadeOut" {
		t.Fatalf("unexpected looped BGM effects: %#v", bgmClips)
	}
	if bgmClips[0]["length"] != 3.0 || bgmClips[2]["length"] != 1.0 {
		t.Fatalf("unexpected looped BGM lengths: %#v", bgmClips)
	}
	visualClips := tracks[3]["clips"].([]map[string]any)
	firstVisualClip := visualClips[0]
	if firstVisualClip["fit"] != "crop" {
		t.Fatalf("Shotstack fit must be crop (cover stretches media): %#v", firstVisualClip)
	}
	firstClipAsset := firstVisualClip["asset"].(map[string]any)
	if firstClipAsset["trim"] != 1.0 || firstClipAsset["volume"] != 0.0 {
		t.Fatalf("unexpected Shotstack video clip: %#v", firstVisualClip)
	}
	firstTransition := firstVisualClip["transition"].(map[string]any)
	if firstTransition["out"] != "fade" || firstTransition["in"] != nil {
		t.Fatalf("unexpected first Shotstack transition: %#v", firstTransition)
	}
	secondVisual := visualClips[1]
	if secondVisual["effect"] != "zoomIn" || secondVisual["length"] != 4.0 {
		t.Fatalf("unexpected Shotstack image clip: %#v", secondVisual)
	}
	if _, exists := secondVisual["asset"].(map[string]any)["effect"]; exists {
		t.Fatalf("Shotstack effect must be clip-level: %#v", secondVisual)
	}
	if secondVisual["transition"].(map[string]any)["in"] != "fade" || secondVisual["transition"].(map[string]any)["out"] != nil {
		t.Fatalf("unexpected last Shotstack transition: %#v", secondVisual["transition"])
	}
}

func TestJSON2VideoSubtitleEscapingAndRangeSafety(t *testing.T) {
	clip := CanvasComposeClip{
		NodeID:   "v1",
		Subtitle: "<3 & 引用\"不改样\"",
	}
	elements := json2VideoSubtitleElements(clip, 3, 0, 720, 1280)
	if len(elements) != 1 {
		t.Fatalf("expected one subtitle element, got %#v", elements)
	}
	text := elements[0]["text"].(string)
	if !strings.Contains(text, "&lt;3 &amp;") || strings.Contains(text, "<3") {
		t.Fatalf("subtitle text should be HTML-escaped for JSON2Video: %q", text)
	}
	settings := elements[0]["settings"].(map[string]any)
	if elements[0]["style"] != "001" || settings["font-family"] != "Noto Sans SC" || settings["margin"] != "0px" {
		t.Fatalf("unexpected subtitle element defaults: %#v", elements[0])
	}
	height := elements[0]["height"].(int)
	y := elements[0]["y"].(int)
	if height <= 0 || y < 0 || y+height > 1280 {
		t.Fatalf("subtitle box out of portrait frame: y=%d height=%d", y, height)
	}
}

func TestBuildShotstackEditSingleBGMAndCropMotion(t *testing.T) {
	spec := CanvasComposeSpec{
		Transition: "fade",
		Clips: []CanvasComposeClip{
			{NodeID: "i1", Kind: "image", StorageKey: "image/a.jpg", DurationSec: floatPtr(1.2), Motion: "pan_left", Subtitle: "字幕"},
		},
	}
	media := cloudComposeMedia{
		clipURLs:      []string{"https://cdn.example.com/a.jpg"},
		voiceURLs:     []string{""},
		clipStarts:    []float64{0},
		clipDurations: []float64{1.2},
		bgmURL:        "https://cdn.example.com/bgm.mp3",
		bgmDuration:   10,
	}
	edit, err := buildShotstackEdit(spec, media, 1280, 720)
	if err != nil {
		t.Fatalf("build Shotstack edit: %v", err)
	}
	tracks := edit["timeline"].(map[string]any)["tracks"].([]map[string]any)
	if len(tracks) != 3 {
		t.Fatalf("expected subtitle/bgm/visual tracks without voice, got %d", len(tracks))
	}
	bgm := tracks[1]["clips"].([]map[string]any)
	if len(bgm) != 1 || bgm[0]["asset"].(map[string]any)["effect"] != "fadeInFadeOut" {
		t.Fatalf("unexpected single long BGM clip: %#v", bgm)
	}
	visual := tracks[2]["clips"].([]map[string]any)[0]
	if visual["effect"] != "slideLeft" || visual["transition"] != nil || visual["fit"] != "crop" {
		t.Fatalf("short single clip should not use 1s Shotstack fade transition: %#v", visual)
	}
	if bgm[0]["length"] != 1.2 {
		t.Fatalf("unexpected BGM length: %#v", bgm[0])
	}
}

func TestParseCloudRenderState(t *testing.T) {
	j2v := parseCloudRenderState(`{"success":true,"project":"proj_123","message":"Submitted. Use check_status to poll."}`)
	if j2v.ID != "proj_123" || j2v.Error != "" || cloudRenderFinished(j2v.Status) {
		t.Fatalf("unexpected JSON2Video submitted state: %#v", j2v)
	}
	j2vPending := parseCloudRenderState(`{"success":true,"project":"proj_123","status":"pending"}`)
	if j2vPending.ID != "proj_123" || j2vPending.Status != "pending" {
		t.Fatalf("unexpected JSON2Video pending state: %#v", j2vPending)
	}
	j2vDone := parseCloudRenderState("工具返回：\n```json\n{\"success\":true,\"project\":\"proj_123\",\"status\":\"done\",\"url\":\"https://cdn.example.com/out.mp4\",\"duration\":12.5}\n```")
	if j2vDone.URL != "https://cdn.example.com/out.mp4" || j2vDone.DurationSec != 12.5 || !cloudRenderFinished(j2vDone.Status) {
		t.Fatalf("unexpected JSON2Video done state: %#v", j2vDone)
	}
	j2vError := parseCloudRenderState(`{"success":true,"project":"proj_123","status":"error","message":"Scene 1 asset failed to download"}`)
	if j2vError.Status != "error" || j2vError.Error != "Scene 1 asset failed to download" {
		t.Fatalf("unexpected JSON2Video error state: %#v", j2vError)
	}
	j2vValidation := parseCloudRenderState(`{"success":false,"error":"VALIDATION_ERROR","message":"Not rendered: some values are out of range.","errors":[{"path":"$.scenes[0].elements[0].zoom","message":"too large"}]}`)
	if j2vValidation.Status != "failed" || !strings.Contains(j2vValidation.Error, "Not rendered") || !strings.Contains(j2vValidation.Error, "too large") {
		t.Fatalf("expected validation message and details in error: %#v", j2vValidation)
	}

	shotstack := parseCloudRenderState(`{"success":true,"message":"Render queued successfully","response":{"success":true,"message":"Created","response":{"id":"render_9","status":"queued"}}}`)
	if shotstack.ID != "render_9" || shotstack.Status != "queued" || shotstack.Error != "" {
		t.Fatalf("unexpected nested Shotstack queued state: %#v", shotstack)
	}
	shotstackDone := parseCloudRenderState(`{"success":true,"response":{"success":true,"message":"OK","response":{"id":"render_9","status":"done","url":"https://cdn.example.com/s.mp4","duration":8}}}`)
	if shotstackDone.URL != "https://cdn.example.com/s.mp4" || !cloudRenderFinished(shotstackDone.Status) || shotstackDone.Error != "" {
		t.Fatalf("unexpected nested Shotstack done state: %#v", shotstackDone)
	}
	failed := parseCloudRenderState(`{"success":false,"response":{"status":"failed","error":{"message":"quota exhausted"}}}`)
	if !cloudRenderFailed(failed.Status) || failed.Error != "quota exhausted" {
		t.Fatalf("unexpected failed state: %#v", failed)
	}
	durationMS := parseCloudRenderState(`{"success":true,"response":{"id":"r","status":"done","url":"https://cdn.example.com/x.mp4","duration_ms":4200}}`)
	if durationMS.DurationSec != 4.2 {
		t.Fatalf("expected duration_ms converted to seconds: %#v", durationMS)
	}
}

func TestCloudComposeProviderAndToolGates(t *testing.T) {
	if got := cloudComposeProvider("https://mcp.json2video.com/mcp"); got != "json2video" {
		t.Fatalf("unexpected JSON2Video provider: %q", got)
	}
	if got := cloudComposeProvider("https://mcp.shotstack.io/"); got != "shotstack" {
		t.Fatalf("unexpected Shotstack provider: %q", got)
	}
	if got := cloudComposeProvider("https://example.com/mcp"); got != "" {
		t.Fatalf("unexpected unknown provider: %q", got)
	}
	if cloudComposeStatusTool("json2video") != "check_status" || cloudComposeStatusTool("shotstack") != "get_render_status" {
		t.Fatal("unexpected cloud compose status tool names")
	}
	disabledTool := model.UserMCPServer{
		ID: "s1", Name: "JSON2Video", Enabled: true, Endpoint: "https://mcp.json2video.com/mcp",
		Tools: []model.UserMCPTool{
			{Name: "render_video", Enabled: false},
			{Name: "check_status", Enabled: true},
		},
	}
	if supportsCloudComposeServer(disabledTool) {
		t.Fatal("render_video disabled must not be considered available")
	}
	disabledStatus := disabledTool
	disabledStatus.Tools = []model.UserMCPTool{{Name: "render_video", Enabled: true}, {Name: "check_status", Enabled: true, Blocked: true}}
	if supportsCloudComposeServer(disabledStatus) {
		t.Fatal("blocked status tool must not be considered available")
	}
	valid := disabledTool
	valid.Tools = []model.UserMCPTool{{Name: "render_video", Enabled: true}, {Name: "check_status", Enabled: true}}
	if !supportsCloudComposeServer(valid) {
		t.Fatal("expected enabled render_video and status tool to be supported")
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

func TestMCPLargeInputSchemaStaysUnderBudgetAndKeepsTopLevelFields(t *testing.T) {
	properties := map[string]any{}
	for i := 0; i < 180; i++ {
		name := fmt.Sprintf("timeline_field_%03d", i)
		properties[name] = map[string]any{
			"type":        "string",
			"title":       strings.Repeat("标题", 40),
			"description": strings.Repeat("很长的参数说明", 120) + fmt.Sprintf(" #%d", i),
			"examples":    []any{strings.Repeat("example", 80)},
			"default":     strings.Repeat("default", 30),
		}
	}
	raw := map[string]any{
		"$schema":              "https://json-schema.org/draft/2020-12/schema",
		"type":                 "object",
		"properties":           properties,
		"required":             []string{"timeline_field_000", "timeline_field_179"},
		"additionalProperties": false,
		"description":          strings.Repeat("顶层描述", 600),
	}
	encodedRaw, err := json.Marshal(raw)
	if err != nil {
		t.Fatalf("marshal schema: %v", err)
	}
	if len(encodedRaw) <= maxUserMCPToolSchemaBytes {
		t.Fatalf("test schema should exceed budget, got %d bytes", len(encodedRaw))
	}
	compactedRaw := finalizeMCPInputSchema(raw)
	if len(compactedRaw) > maxUserMCPToolSchemaBytes {
		t.Fatalf("compacted schema exceeds budget: %d bytes", len(compactedRaw))
	}
	var compacted map[string]any
	if err := json.Unmarshal([]byte(compactedRaw), &compacted); err != nil {
		t.Fatalf("unmarshal compacted schema: %v", err)
	}
	if compacted["type"] != "object" {
		t.Fatalf("compacted schema lost top-level type: %#v", compacted)
	}
	if _, ok := compacted["properties"].(map[string]any); !ok {
		t.Fatalf("compacted schema lost properties: %#v", compacted)
	}
	if req, ok := compacted["required"].([]any); !ok || len(req) != 2 {
		t.Fatalf("compacted schema lost required fields: %#v", compacted["required"])
	}
	if additional, ok := compacted["additionalProperties"].(bool); !ok || additional {
		t.Fatalf("compacted schema should preserve additionalProperties=false: %#v", compacted["additionalProperties"])
	}
	schema := mcpToolSchemaObject(string(encodedRaw))
	if schema["type"] != "object" {
		t.Fatalf("agent schema object invalid: %#v", schema)
	}
	if props, ok := schema["properties"].(map[string]any); !ok || len(props) == 0 {
		t.Fatalf("agent schema object lost top-level properties: %#v", schema)
	}
	if _, exists := schema["$schema"]; exists {
		t.Fatalf("agent schema object should strip $schema: %#v", schema)
	}
}

func TestMCPCallResultFallbackForEmptyStructuredContent(t *testing.T) {
	result := &mcp.CallToolResult{
		StructuredContent: map[string]any{},
		Content:           []mcp.Content{&mcp.TextContent{Text: "done: ok"}},
	}
	if text := mcpCallResultText(result); text != "done: ok" {
		t.Fatalf("expected empty structured content to fall back to text content, got %q", text)
	}
	result.Content = []mcp.Content{&mcp.TextContent{Text: "plain"}}
	if text := mcpCallResultText(result); text != "plain" {
		t.Fatalf("unexpected fallback text: %q", text)
	}
	result.StructuredContent = map[string]any{"renderId": "r1"}
	if text := mcpCallResultText(result); !strings.Contains(text, "r1") {
		t.Fatalf("expected structured content to be preferred, got %q", text)
	}
}

func TestAgentAudioGenerateKindDecoding(t *testing.T) {
	arguments, _, err := decodeAgentToolArguments("audio.generate", `{"text":"一段旁白"}`, agentNodeAuthorization{})
	if err != nil {
		t.Fatalf("audio.generate without kind should decode: %v", err)
	}
	input, ok := arguments.(audioGenerateArguments)
	if !ok || input.Kind != "" || input.Text != "一段旁白" {
		t.Fatalf("empty kind must be preserved for default canvas audio kind: %#v", arguments)
	}
	arguments, _, err = decodeAgentToolArguments("audio.generate", `{"text":"轻快配乐","kind":"MUSIC"}`, agentNodeAuthorization{})
	if err != nil {
		t.Fatalf("audio.generate with music kind should decode: %v", err)
	}
	input = arguments.(audioGenerateArguments)
	if input.Kind != "music" {
		t.Fatalf("expected normalized music kind, got %q", input.Kind)
	}
	if _, _, err := decodeAgentToolArguments("audio.generate", `{"text":"x","kind":"video"}`, agentNodeAuthorization{}); err == nil {
		t.Fatal("expected invalid audio kind to be rejected")
	}
}

func TestCanvasComposeJobRepositoryLifecycle(t *testing.T) {
	previous := config.Cfg
	t.Cleanup(func() { config.Cfg = previous })
	config.Cfg = config.Config{
		StorageDriver: "sqlite",
		DatabaseDSN:   "file:canvas_compose_job_test?mode=memory&cache=shared",
		JWTSecret:     "test-secret-0123456789abcdef0123456789",
	}
	if _, err := repository.DB(); err != nil {
		t.Fatalf("open db: %v", err)
	}
	suffix := time.Now().Format("150405.000000000")
	userID := "test-job-user-" + suffix
	user := model.AuthUser{ID: userID, Role: model.UserRoleUser}
	timestamp := now()
	running := model.CanvasComposeJob{ID: "ccj_running_" + suffix, UserID: userID, OrganizationID: "org_test", Status: "running", CreatedAt: timestamp, UpdatedAt: timestamp}
	if err := repository.CreateCanvasComposeJob(running); err != nil {
		t.Fatalf("create job: %v", err)
	}
	state, err := GetCanvasComposeJob(user, running.ID)
	if err != nil || state.Status != "running" {
		t.Fatalf("expected running state, got %#v err=%v", state, err)
	}
	if _, err := GetCanvasComposeJob(model.AuthUser{ID: "other-user-" + suffix, Role: model.UserRoleUser}, running.ID); err == nil {
		t.Fatal("expected other users to be unable to read the job")
	}
	encoded, _ := json.Marshal(CanvasComposeResult{StorageKey: "video/out.mp4", DurationMS: 4200, Width: 720, Height: 1280})
	if err := repository.SucceedCanvasComposeJob(running.ID, string(encoded), now()); err != nil {
		t.Fatalf("mark success: %v", err)
	}
	state, err = GetCanvasComposeJob(user, running.ID)
	if err != nil || state.Status != "success" || state.Result == nil || state.Result.StorageKey != "video/out.mp4" {
		t.Fatalf("unexpected success state: %#v err=%v", state, err)
	}
	failedJob := model.CanvasComposeJob{ID: "ccj_failed_" + suffix, UserID: userID, OrganizationID: "org_test", Status: "running", CreatedAt: timestamp, UpdatedAt: timestamp}
	if err := repository.CreateCanvasComposeJob(failedJob); err != nil {
		t.Fatalf("create failed job: %v", err)
	}
	if count, err := repository.CountRunningCanvasComposeJobs(userID); err != nil || count != 1 {
		t.Fatalf("expected 1 running job, got %d err=%v", count, err)
	}
	if count, err := repository.CountUserCanvasComposeJobsSince(userID, "1999-01-01T00:00:00Z"); err != nil || count != 2 {
		t.Fatalf("expected 2 recent user jobs, got %d err=%v", count, err)
	}
	StartCanvasComposeJobRecovery()
	state, err = GetCanvasComposeJob(user, failedJob.ID)
	if err != nil || state.Status != "failed" || !strings.Contains(state.Error, "服务重启") {
		t.Fatalf("expected interrupted job to be failed on recovery: %#v err=%v", state, err)
	}
	expired := model.CanvasComposeJob{ID: "ccj_expired_" + suffix, UserID: userID, OrganizationID: "org_test", Status: "failed", ErrorMessage: "old", CreatedAt: "2000-01-01T00:00:00Z", UpdatedAt: "2000-01-01T00:00:00Z"}
	if err := repository.CreateCanvasComposeJob(expired); err != nil {
		t.Fatalf("create expired job: %v", err)
	}
	if err := repository.PruneUserCanvasComposeJobs(userID, "2020-01-01T00:00:00Z"); err != nil {
		t.Fatalf("prune jobs: %v", err)
	}
	if _, exists, err := repository.GetCanvasComposeJob(userID, expired.ID); err != nil || exists {
		t.Fatalf("expected expired job to be pruned: exists=%v err=%v", exists, err)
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
