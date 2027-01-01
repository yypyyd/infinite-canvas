package router

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/yypyyd/infinite-canvas/config"
	"github.com/yypyyd/infinite-canvas/model"
	"github.com/yypyyd/infinite-canvas/repository"
	"github.com/yypyyd/infinite-canvas/service"
)

func TestUserMCPServerRoutesKeepCredentialsPrivateAndEnforceToolPolicy(t *testing.T) {
	previous := config.Cfg
	t.Cleanup(func() { config.Cfg = previous })
	config.Cfg = config.Config{StorageDriver: "sqlite", DatabaseDSN: "file:router_mcp_test?mode=memory&cache=shared", JWTExpireHours: 168, JWTSecret: strings.Repeat("m", 32)}
	db, err := repository.DB()
	if err != nil {
		t.Fatal(err)
	}
	user := model.User{ID: "mcp-router-user-" + time.Now().Format("150405.000000000"), Username: "mcp_router_user", AffCode: "MCP" + time.Now().Format("150405000000000"), Role: model.UserRoleUser, Status: model.UserStatusActive, TokenVersion: 1}
	if err := db.Save(&user).Error; err != nil {
		t.Fatal(err)
	}
	server := model.UserMCPServer{
		ID:                  "mcps-router-test",
		UserID:              user.ID,
		Name:                "Shotstack 测试",
		Endpoint:            "https://mcp.example.com/mcp",
		AuthType:            "header",
		AuthHeader:          "X-Api-Key",
		CredentialEncrypted: "encrypted-secret-value",
		CredentialHint:      "secr...alue",
		Tools:               []model.UserMCPTool{{Name: "render_video", Title: "渲染剪辑"}, {Name: "generate_video", Title: "生成视频"}},
		Enabled:             true,
		LastStatus:          "connected",
		CreatedAt:           time.Now().Format(time.RFC3339),
		UpdatedAt:           time.Now().Format(time.RFC3339),
	}
	if _, err := repository.SaveUserMCPServer(server, true, 10); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repository.DeleteUserMCPServer(user.ID, server.ID) })

	claims := service.TokenClaims{UserID: user.ID, Role: user.Role, TokenVersion: 1, RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))}}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(config.Cfg.JWTSecret))
	if err != nil {
		t.Fatal(err)
	}
	router := New()
	request := func(method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "https://example.test"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: "infinite_canvas_session", Value: token})
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)
		return recorder
	}

	listRes := request(http.MethodGet, "/api/user/mcp-servers", "")
	if listRes.Code != http.StatusOK || listRes.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("unexpected list response: status=%d body=%s", listRes.Code, listRes.Body.String())
	}
	if strings.Contains(listRes.Body.String(), "encrypted-secret-value") || strings.Contains(listRes.Body.String(), "credentialEncrypted") {
		t.Fatalf("list response leaked encrypted credential: %s", listRes.Body.String())
	}
	var listResp struct {
		Code int                   `json:"code"`
		Data []model.UserMCPServer `json:"data"`
	}
	if err := json.Unmarshal(listRes.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode list response: %v", err)
	}
	if len(listResp.Data) != 1 || len(listResp.Data[0].Tools) != 2 || !listResp.Data[0].Tools[1].Blocked || listResp.Data[0].Tools[1].Enabled {
		t.Fatalf("unexpected listed MCP server: %#v", listResp.Data)
	}

	enableRes := request(http.MethodPost, "/api/user/mcp-servers/"+server.ID+"/tools", `{"tools":[{"name":"render_video","enabled":true}]}`)
	if enableRes.Code != http.StatusOK || !strings.Contains(enableRes.Body.String(), `"name":"render_video"`) || !strings.Contains(enableRes.Body.String(), `"enabled":true`) {
		t.Fatalf("unexpected enable response: status=%d body=%s", enableRes.Code, enableRes.Body.String())
	}
	blockedRes := request(http.MethodPost, "/api/user/mcp-servers/"+server.ID+"/tools", `{"tools":[{"name":"generate_video","enabled":true}]}`)
	var blockedResp struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.Unmarshal(blockedRes.Body.Bytes(), &blockedResp); err != nil {
		t.Fatalf("decode blocked tool response: %v body=%s", err, blockedRes.Body.String())
	}
	if blockedResp.Code == 0 || !strings.Contains(blockedResp.Msg, "平台独占") {
		t.Fatalf("expected blocked tool enablement to fail: status=%d body=%s", blockedRes.Code, blockedRes.Body.String())
	}
	deleteRes := request(http.MethodDelete, "/api/user/mcp-servers/"+server.ID, "")
	if deleteRes.Code != http.StatusOK {
		t.Fatalf("unexpected delete response: status=%d body=%s", deleteRes.Code, deleteRes.Body.String())
	}
	afterDelete := request(http.MethodGet, "/api/user/mcp-servers", "")
	if strings.Contains(afterDelete.Body.String(), server.ID) {
		t.Fatalf("expected deleted server to disappear: %s", afterDelete.Body.String())
	}
}
