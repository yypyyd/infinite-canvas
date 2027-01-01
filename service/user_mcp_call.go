package service

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/yypyyd/infinite-canvas/model"
)

// openUserMCPSession 按账号保存的配置建立一次带鉴权的 Streamable HTTP MCP 会话。
func openUserMCPSession(ctx context.Context, server model.UserMCPServer) (*mcp.ClientSession, error) {
	endpoint, err := validateUserMCPEndpointWithDNS(ctx, server.Endpoint)
	if err != nil {
		return nil, err
	}
	authType := normalizeUserMCPAuthType(server.AuthType)
	credential := ""
	if authType != "none" {
		decrypted, decryptErr := decryptUserProviderAPIKey(server.UserID, server.CredentialEncrypted)
		if decryptErr != nil {
			return nil, safeMessageError{message: "已保存的 MCP 鉴权凭据无法解密，请重新填写"}
		}
		credential = decrypted
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "infinite-canvas", Version: "1.0.0"}, &mcp.ClientOptions{Capabilities: &mcp.ClientCapabilities{}})
	transport := &mcp.StreamableClientTransport{
		Endpoint:             endpoint,
		HTTPClient:           newUserMCPHTTPClient(buildUserMCPAuthHeaders(authType, server.AuthHeader, credential)),
		DisableStandaloneSSE: true,
	}
	session, err := client.Connect(ctx, transport, nil)
	if err != nil {
		return nil, mcpDiscoveryError(ctx, err, "连接")
	}
	return session, nil
}

func callMCPTool(ctx context.Context, session *mcp.ClientSession, name string, arguments any) (*mcp.CallToolResult, error) {
	params := &mcp.CallToolParams{Name: name}
	if arguments != nil {
		params.Arguments = arguments
	}
	return session.CallTool(ctx, params)
}

// mcpCallResultText 把 MCP 工具结果压缩成模型或云渲染流程可读的文本，优先保留结构化结果。
func mcpStructuredContentEmpty(value any) bool {
	switch item := value.(type) {
	case nil:
		return true
	case map[string]any:
		return len(item) == 0
	case []any:
		return len(item) == 0
	default:
		return false
	}
}

func mcpCallResultText(result *mcp.CallToolResult) string {
	if result == nil {
		return ""
	}
	if result.StructuredContent != nil && !mcpStructuredContentEmpty(result.StructuredContent) {
		if encoded, err := json.Marshal(result.StructuredContent); err == nil && len(encoded) > 0 && string(encoded) != "null" {
			return string(encoded)
		}
	}
	parts := make([]string, 0, len(result.Content))
	for _, content := range result.Content {
		if text, ok := content.(*mcp.TextContent); ok && strings.TrimSpace(text.Text) != "" {
			parts = append(parts, text.Text)
		}
	}
	if len(parts) > 0 {
		return strings.Join(parts, "\n")
	}
	if len(result.Content) > 0 {
		if encoded, err := json.Marshal(result.Content); err == nil {
			return string(encoded)
		}
	}
	return ""
}
