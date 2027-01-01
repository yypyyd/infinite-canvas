package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/yypyyd/infinite-canvas/model"
	"github.com/yypyyd/infinite-canvas/repository"
)

type agentMCPToolFunction struct {
	Server    model.UserMCPServer
	Tool      model.UserMCPTool
	Canonical string
	Function  string
}

type agentMCPToolArguments struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

func userMCPToolFunctionName(serverID, toolName string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(serverID) + "\x00" + strings.TrimSpace(toolName)))
	return "mcp_" + hex.EncodeToString(sum[:8])
}

func normalizeAgentMCPToolName(name string) string {
	trimmed := strings.ToLower(strings.TrimSpace(name))
	if strings.HasPrefix(trimmed, "mcp_") && len(trimmed) > 4 {
		return "mcp." + strings.TrimPrefix(trimmed, "mcp_")
	}
	return trimmed
}

func enabledUserMCPToolFunctions(servers []model.UserMCPServer) []agentMCPToolFunction {
	out := make([]agentMCPToolFunction, 0, 8)
	for _, server := range servers {
		if !server.Enabled {
			continue
		}
		for _, tool := range server.Tools {
			if !tool.Enabled || tool.Blocked || mcpToolBlockedReason(tool.Name, tool.Title, tool.Description) != "" {
				continue
			}
			function := userMCPToolFunctionName(server.ID, tool.Name)
			out = append(out, agentMCPToolFunction{
				Server:    server,
				Tool:      tool,
				Canonical: "mcp." + strings.TrimPrefix(function, "mcp_"),
				Function:  function,
			})
		}
	}
	return out
}

func activeUserMCPToolFunctions(userID string) []agentMCPToolFunction {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil
	}
	servers, err := repository.ListUserMCPServers(userID)
	if err != nil {
		return nil
	}
	return enabledUserMCPToolFunctions(servers)
}

func mcpToolSchemaObject(raw string) map[string]any {
	fallback := map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": true}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback
	}
	var schema map[string]any
	if err := json.Unmarshal([]byte(raw), &schema); err != nil || schema == nil {
		return fallback
	}
	if typ, _ := schema["type"].(string); typ == "" {
		schema["type"] = "object"
	}
	if typ, _ := schema["type"].(string); typ != "object" {
		return fallback
	}
	if len(raw) > maxUserMCPToolSchemaBytes {
		var compacted map[string]any
		if err := json.Unmarshal([]byte(finalizeMCPInputSchema(schema)), &compacted); err != nil || compacted == nil {
			return fallback
		}
		schema = compacted
	}
	delete(schema, "$schema")
	if properties, ok := schema["properties"].(map[string]any); !ok || len(properties) == 0 {
		schema["properties"] = map[string]any{}
		schema["additionalProperties"] = true
	}
	return schema
}

func agentMCPToolDescription(serverName string, tool model.UserMCPTool) string {
	title := strings.TrimSpace(tool.Title)
	if title == "" {
		title = tool.Name
	}
	description := strings.TrimSpace(tool.Description)
	if description == "" {
		description = "无补充说明"
	}
	text := "远程 MCP「" + strings.TrimSpace(serverName) + "」已授权工具：" + title + "。"
	text += description + "。请仅在用户请求匹配时调用，不得用它绕过平台生成图片或视频，也不得向用户展示鉴权凭据。"
	return truncateAgentRunes(text, 900)
}

func agentMCPToolSchemasFromFunctions(functions []agentMCPToolFunction) []any {
	schemas := make([]any, 0, len(functions))
	for _, item := range functions {
		schemas = append(schemas, map[string]any{
			"type": "function",
			"function": map[string]any{
				"name":        item.Function,
				"description": agentMCPToolDescription(item.Server.Name, item.Tool),
				"parameters":  mcpToolSchemaObject(item.Tool.InputSchema),
			},
		})
	}
	return schemas
}

func agentMCPToolSchemas(userID string) []any {
	return agentMCPToolSchemasFromFunctions(activeUserMCPToolFunctions(userID))
}

func agentToolSchemasForUser(userID string) []any {
	schemas := agentToolSchemas()
	return append(schemas, agentMCPToolSchemas(userID)...)
}

func findAgentMCPTool(userID, canonicalName string) (agentMCPToolFunction, bool) {
	for _, item := range activeUserMCPToolFunctions(userID) {
		if item.Canonical == canonicalName {
			return item, true
		}
	}
	return agentMCPToolFunction{}, false
}

func agentMCPFailedResult(callID, message string) SubmitAgentToolResultRequest {
	return SubmitAgentToolResultRequest{
		CallID: callID,
		Status: "failed",
		Error:  truncateAgentRunes(strings.TrimSpace(message), 240),
	}
}

func executeUserMCPAgentTool(run model.AgentRun, call *agentToolCall) SubmitAgentToolResultRequest {
	input, ok := call.Arguments.(agentMCPToolArguments)
	if !ok {
		return agentMCPFailedResult(call.ID, "MCP 工具参数无效")
	}
	item, exists := findAgentMCPTool(run.UserID, input.Name)
	if !exists {
		return agentMCPFailedResult(call.ID, "MCP 工具不存在、已停用或未授权")
	}
	var arguments map[string]any
	if len(input.Arguments) == 0 || json.Unmarshal(input.Arguments, &arguments) != nil || arguments == nil {
		return agentMCPFailedResult(call.ID, "MCP 工具参数必须是 JSON 对象")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	session, err := openUserMCPSession(ctx, item.Server)
	if err != nil {
		return agentMCPFailedResult(call.ID, "连接 MCP 服务失败："+err.Error())
	}
	defer session.Close()
	result, err := callMCPTool(ctx, session, item.Tool.Name, arguments)
	if err != nil {
		return agentMCPFailedResult(call.ID, "调用 MCP 工具失败："+mcpDiscoveryError(ctx, err, "调用").Error())
	}
	text := mcpCallResultText(result)
	if result != nil && result.IsError {
		if strings.TrimSpace(text) == "" {
			text = "MCP 工具返回错误"
		}
		return agentMCPFailedResult(call.ID, text)
	}
	displayName := strings.TrimSpace(item.Server.Name) + " / " + strings.TrimSpace(item.Tool.Name)
	if title := strings.TrimSpace(item.Tool.Title); title != "" {
		displayName = strings.TrimSpace(item.Server.Name) + " / " + title
	}
	return SubmitAgentToolResultRequest{
		CallID: call.ID,
		Status: "success",
		MCPResult: &AgentToolMCPResult{
			Tool: displayName,
			Text: truncateAgentRunes(strings.TrimSpace(text), 6000),
		},
	}
}

func validateAgentMCPArguments(raw string) (agentMCPToolArguments, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > 64<<10 || !utf8.ValidString(trimmed) {
		return agentMCPToolArguments{}, errors.New("mcp arguments invalid")
	}
	var object map[string]any
	if err := json.Unmarshal([]byte(trimmed), &object); err != nil || object == nil {
		return agentMCPToolArguments{}, errors.New("mcp arguments invalid")
	}
	return agentMCPToolArguments{Arguments: json.RawMessage(trimmed)}, nil
}
