package bootstrap

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupMCPRouteTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open("file:"+strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.User{}, &models.MCPToken{}))
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func issueMCPRouteTestToken(t *testing.T, db *gorm.DB) services.IssuedMCPToken {
	t.Helper()
	require.NoError(t, db.Create(&models.User{
		UserID:       "mcp-route-user",
		Username:     "mcp-route-user",
		PasswordHash: "hash",
		Role:         models.UserRoleAdmin,
		Status:       models.AdminAccountStatusEnabled,
	}).Error)
	issued, err := services.NewMCPTokenService(db).Issue(services.MCPTokenIssueInput{
		OwnerUserID:     "mcp-route-user",
		Name:            "MCP route test",
		PermissionLevel: models.MCPTokenPermissionReadOnly,
		ExpiresAt:       time.Now().Add(time.Hour),
	})
	require.NoError(t, err)
	return issued
}

func callMCPRoute(t *testing.T, router *gin.Engine, token string, payload string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, mcpRoutePath, bytes.NewBufferString(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestMCPRouteRequiresDedicatedToken(t *testing.T) {
	db := setupMCPRouteTestDB(t)
	router := gin.New()
	registerMCPRoutesWithDatabase(router, db)

	rec := callMCPRoute(t, router, "browser.jwt.token", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25"}}`)
	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.NotContains(t, rec.Body.String(), "browser.jwt.token")
}

func TestMCPRouteInitializesAndListsNoTools(t *testing.T) {
	db := setupMCPRouteTestDB(t)
	issued := issueMCPRouteTestToken(t, db)
	router := gin.New()
	registerMCPRoutesWithDatabase(router, db)

	initialize := callMCPRoute(t, router, issued.Plaintext, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"test-client","version":"1.0.0"}}}`)
	require.Equal(t, http.StatusOK, initialize.Code)
	require.Contains(t, initialize.Header().Get("Content-Type"), "application/json")

	var initializeBody map[string]any
	require.NoError(t, json.Unmarshal(initialize.Body.Bytes(), &initializeBody))
	result, ok := initializeBody["result"].(map[string]any)
	require.True(t, ok)
	serverInfo, ok := result["serverInfo"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "hexlm", serverInfo["name"])

	tools := callMCPRoute(t, router, issued.Plaintext, `{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`)
	require.Equal(t, http.StatusOK, tools.Code)

	var toolsBody struct {
		Result struct {
			Tools []any `json:"tools"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(tools.Body.Bytes(), &toolsBody))
	require.Empty(t, toolsBody.Result.Tools)
}

func TestMCPRouteRejectsUnknownToolThroughProtocol(t *testing.T) {
	db := setupMCPRouteTestDB(t)
	issued := issueMCPRouteTestToken(t, db)
	router := gin.New()
	registerMCPRoutesWithDatabase(router, db)

	rec := callMCPRoute(t, router, issued.Plaintext, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"does_not_exist","arguments":{}}}`)
	require.Equal(t, http.StatusOK, rec.Code)

	var body struct {
		Error struct {
			Code    float64 `json:"code"`
			Message string  `json:"message"`
		} `json:"error"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, float64(-32602), body.Error.Code)
	require.Contains(t, body.Error.Message, "unknown tool")
}
