/******************************************************************************
 *  File: internal/bootstrap/routes_mcp_test.go
 *  Description: Unit tests for routes_mcp module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-20
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package bootstrap

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"hexlm/database/core"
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
	require.NoError(t, db.AutoMigrate(&models.User{}, &models.Agent{}, &models.MCPToken{}))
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

func issueMCPRouteOperationsToken(t *testing.T, db *gorm.DB) services.IssuedMCPToken {
	t.Helper()
	require.NoError(t, db.Create(&models.User{
		UserID:       "mcp-route-operations-user",
		Username:     "mcp-route-operations-user",
		PasswordHash: "hash",
		Role:         models.UserRoleAdmin,
		Status:       models.AdminAccountStatusEnabled,
	}).Error)
	issued, err := services.NewMCPTokenService(db).Issue(services.MCPTokenIssueInput{
		OwnerUserID:     "mcp-route-operations-user",
		Name:            "MCP operations route test",
		PermissionLevel: models.MCPTokenPermissionOperations,
		ExpiresAt:       time.Now().Add(time.Hour),
	})
	require.NoError(t, err)
	return issued
}

func issueMCPRouteAgentToken(t *testing.T, db *gorm.DB, permissionLevel string) services.IssuedMCPToken {
	t.Helper()
	require.NoError(t, db.Create(&models.Agent{
		AgentID:        "mcp-route-agent",
		Name:           "MCP route agent",
		UserID:         "admin-owner",
		Username:       "mcp-route-agent",
		PasswordHash:   "hash",
		Status:         models.AgentStatusActive,
		AuthorizedApps: models.StringArray{"app-a"},
	}).Error)
	issued, err := services.NewMCPTokenService(db).Issue(services.MCPTokenIssueInput{
		OwnerType:       models.MCPTokenOwnerTypeAgent,
		OwnerUserID:     "mcp-route-agent",
		Name:            "MCP agent route test",
		PermissionLevel: permissionLevel,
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

func listMCPRouteToolNames(t *testing.T, router *gin.Engine, token string) []string {
	t.Helper()
	rec := callMCPRoute(t, router, token, `{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`)
	require.Equal(t, http.StatusOK, rec.Code)

	var body struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	names := make([]string, 0, len(body.Result.Tools))
	for _, tool := range body.Result.Tools {
		names = append(names, tool.Name)
	}
	sort.Strings(names)
	return names
}

func TestMCPRouteRequiresDedicatedToken(t *testing.T) {
	db := setupMCPRouteTestDB(t)
	router := gin.New()
	registerMCPRoutesWithDatabase(router, db)

	rec := callMCPRoute(t, router, "browser.jwt.token", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25"}}`)
	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.NotContains(t, rec.Body.String(), "browser.jwt.token")
}

func TestMCPRouteInitializesAndListsReadOnlyAdminTools(t *testing.T) {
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

	require.Equal(t, []string{
		"card_stats",
		"dashboard_stats",
		"get_user",
		"list_card_batches",
		"list_users",
		"query_card",
		"search_user",
		"system_status",
	}, listMCPRouteToolNames(t, router, issued.Plaintext))
}

func TestMCPRouteToolCatalogRespectsRoleAndPermission(t *testing.T) {
	testCases := []struct {
		name     string
		issue    func(t *testing.T, db *gorm.DB) services.IssuedMCPToken
		includes []string
		excludes []string
	}{
		{
			name:     "admin read only",
			issue:    issueMCPRouteTestToken,
			includes: []string{"dashboard_stats", "list_users", "list_card_batches"},
			excludes: []string{"create_user", "issue_trial_cards", "agent_dashboard_stats"},
		},
		{
			name:     "admin operations",
			issue:    issueMCPRouteOperationsToken,
			includes: []string{"dashboard_stats", "create_user", "issue_trial_cards", "hold_user", "release_user", "reset_password"},
			excludes: []string{"agent_dashboard_stats", "list_apps", "create_card", "grant_trial", "refund_order", "rotate_app_keys", "reconcile_payment", "cancel_order"},
		},
		{
			name: "agent read only",
			issue: func(t *testing.T, db *gorm.DB) services.IssuedMCPToken {
				return issueMCPRouteAgentToken(t, db, models.MCPTokenPermissionReadOnly)
			},
			includes: []string{"agent_dashboard_stats", "list_apps", "list_users", "query_card"},
			excludes: []string{"dashboard_stats", "issue_trial_cards", "reset_password", "list_products", "create_supply_order"},
		},
		{
			name: "agent operations",
			issue: func(t *testing.T, db *gorm.DB) services.IssuedMCPToken {
				return issueMCPRouteAgentToken(t, db, models.MCPTokenPermissionOperations)
			},
			includes: []string{"agent_dashboard_stats", "reset_password", "issue_trial_cards"},
			excludes: []string{"create_user", "hold_user", "update_user", "delete_card", "unbind_device", "create_supply_order"},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			db := setupMCPRouteTestDB(t)
			router := gin.New()
			registerMCPRoutesWithDatabase(router, db)
			names := listMCPRouteToolNames(t, router, testCase.issue(t, db).Plaintext)
			for _, name := range testCase.includes {
				require.Contains(t, names, name)
			}
			for _, name := range testCase.excludes {
				require.NotContains(t, names, name)
			}
		})
	}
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

func TestMCPRouteRejectsToolHiddenByReadOnlyPermission(t *testing.T) {
	db := setupMCPRouteTestDB(t)
	issued := issueMCPRouteTestToken(t, db)
	router := gin.New()
	registerMCPRoutesWithDatabase(router, db)

	rec := callMCPRoute(t, router, issued.Plaintext, `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"create_user","arguments":{}}}`)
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

func TestRegisterMCPRoutesSurvivesPreInstallNilDBAndWorksPostInstall(t *testing.T) {
	oldDB := core.DB
	core.DB = nil
	t.Cleanup(func() { core.DB = oldDB })

	router := gin.New()
	registerMCPRoutes(router)

	preInstall := callMCPRoute(t, router, services.MCPTokenSecretPrefix+"before-install", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25"}}`)
	require.Equal(t, http.StatusServiceUnavailable, preInstall.Code)

	db := setupMCPRouteTestDB(t)
	core.DB = db
	issued := issueMCPRouteTestToken(t, db)

	postInstall := callMCPRoute(t, router, issued.Plaintext, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"test-client","version":"1.0.0"}}}`)
	require.Equal(t, http.StatusOK, postInstall.Code)
}
