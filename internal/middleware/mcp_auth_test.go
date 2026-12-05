/******************************************************************************
 *  File: internal/middleware/mcp_auth_test.go
 *  Description: Unit tests for mcp_auth module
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

package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/mcp"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupMCPAuthMiddlewareTestDB(t *testing.T) *gorm.DB {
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

func createMCPAuthToken(t *testing.T, db *gorm.DB, userID string) services.IssuedMCPToken {
	t.Helper()
	require.NoError(t, db.Create(&models.User{
		UserID:       userID,
		Username:     userID,
		PasswordHash: "hash",
		Role:         models.UserRoleAdmin,
		Status:       models.AdminAccountStatusEnabled,
	}).Error)
	issued, err := services.NewMCPTokenService(db).Issue(services.MCPTokenIssueInput{
		OwnerUserID:     userID,
		Name:            "MCP integration",
		PermissionLevel: models.MCPTokenPermissionReadOnly,
		ExpiresAt:       time.Now().Add(time.Hour),
	})
	require.NoError(t, err)
	return issued
}

func createMCPAuthAgentToken(t *testing.T, db *gorm.DB, agentID string) services.IssuedMCPToken {
	t.Helper()
	require.NoError(t, db.Create(&models.Agent{
		AgentID:        agentID,
		Name:           "MCP agent " + agentID,
		UserID:         "admin-owner",
		Username:       agentID,
		PasswordHash:   "hash",
		Status:         models.AgentStatusActive,
		AuthorizedApps: models.StringArray{"app-a", "app-b"},
	}).Error)
	issued, err := services.NewMCPTokenService(db).Issue(services.MCPTokenIssueInput{
		OwnerType:       models.MCPTokenOwnerTypeAgent,
		OwnerUserID:     agentID,
		Name:            "MCP agent integration",
		PermissionLevel: models.MCPTokenPermissionReadOnly,
		ExpiresAt:       time.Now().Add(time.Hour),
	})
	require.NoError(t, err)
	return issued
}

func mcpAuthTestRouter(db *gorm.DB) *gin.Engine {
	router := gin.New()
	router.GET("/mcp", MCPAuthMiddleware(db), func(c *gin.Context) {
		principal, ok := MCPPrincipalFromContext(c)
		requestPrincipal, requestOK := mcp.PrincipalFromContext(c.Request.Context())
		requestUserAgent, userAgentOK := mcp.ClientUserAgentFromContext(c.Request.Context())
		if !ok || !requestOK || !userAgentOK {
			c.Status(http.StatusInternalServerError)
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"token_id":                    principal.TokenID,
			"request_token_id":            requestPrincipal.TokenID,
			"user_id":                     principal.UserID,
			"owner_type":                  principal.OwnerType,
			"role":                        principal.Role,
			"agent_id":                    principal.AgentID,
			"agent_owner_user_id":         principal.AgentOwnerUserID,
			"authorized_app_ids":          principal.AuthorizedAppIDs,
			"request_agent_id":            requestPrincipal.AgentID,
			"request_agent_owner_user_id": requestPrincipal.AgentOwnerUserID,
			"request_user_agent":          requestUserAgent,
		})
	})
	return router
}

func callMCPAuthEndpoint(router *gin.Engine, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/mcp", nil)
	req.Header.Set("User-Agent", "HexLM MCP auth test")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestMCPAuthMiddlewareRejectsMissingMalformedAndBrowserJWTs(t *testing.T) {
	db := setupMCPAuthMiddlewareTestDB(t)
	router := mcpAuthTestRouter(db)

	oldSecret := kit.GetSecretKey()
	kit.SetSecretKey("test-mcp-browser-jwt-secret-32-bytes")
	t.Cleanup(func() { kit.SetSecretKeyBytes(oldSecret) })
	accessToken, refreshToken, err := kit.GenerateTokenPair("browser-user", "browser", models.UserRoleAdmin)
	require.NoError(t, err)

	for name, token := range map[string]string{
		"missing":     "",
		"malformed":   "not-an-mcp-token",
		"access JWT":  accessToken,
		"refresh JWT": refreshToken,
	} {
		t.Run(name, func(t *testing.T) {
			rec := callMCPAuthEndpoint(router, token)
			require.Equal(t, http.StatusUnauthorized, rec.Code)
			require.Equal(t, "Bearer", rec.Header().Get("WWW-Authenticate"))
			if token != "" {
				require.NotContains(t, rec.Body.String(), token)
			}
		})
	}
}

func TestMCPAuthMiddlewareInjectsPrincipalAndTouchesUsage(t *testing.T) {
	db := setupMCPAuthMiddlewareTestDB(t)
	issued := createMCPAuthToken(t, db, "mcp-active-user")

	rec := callMCPAuthEndpoint(mcpAuthTestRouter(db), issued.Plaintext)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), issued.Token.ID)
	require.NotContains(t, rec.Body.String(), issued.Plaintext)

	var stored models.MCPToken
	require.NoError(t, db.Where("token_id = ?", issued.Token.ID).First(&stored).Error)
	require.NotNil(t, stored.LastUsedAt)
}

func TestMCPAuthMiddlewareStopsCancelledRequestBeforeAuthenticationCompletes(t *testing.T) {
	db := setupMCPAuthMiddlewareTestDB(t)
	issued := createMCPAuthToken(t, db, "mcp-cancelled-user")
	router := mcpAuthTestRouter(db)

	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	require.NoError(t, db.Callback().Query().Before("gorm:query").Register("mcp-auth-context", func(*gorm.DB) {
		entered <- struct{}{}
		<-release
	}))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req := httptest.NewRequest(http.MethodGet, "/mcp", nil).WithContext(ctx)
	req.Header.Set("Authorization", "Bearer "+issued.Plaintext)
	completed := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		completed <- rec
	}()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("authentication did not reach the database query")
	}
	cancel()
	close(release)
	var rec *httptest.ResponseRecorder
	select {
	case rec = <-completed:
	case <-time.After(time.Second):
		t.Fatal("authentication did not stop after context cancellation")
	}

	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
}

func TestMCPAuthMiddlewareRechecksTokenAndAccountState(t *testing.T) {
	testCases := []struct {
		name   string
		mutate func(t *testing.T, db *gorm.DB, issued services.IssuedMCPToken)
		status int
	}{
		{
			name: "revoked token",
			mutate: func(t *testing.T, db *gorm.DB, issued services.IssuedMCPToken) {
				_, err := services.NewMCPTokenService(db).Revoke(issued.Token.OwnerUserID, issued.Token.ID)
				require.NoError(t, err)
			},
			status: http.StatusUnauthorized,
		},
		{
			name: "expired token",
			mutate: func(t *testing.T, db *gorm.DB, issued services.IssuedMCPToken) {
				require.NoError(t, db.Model(&models.MCPToken{}).Where("token_id = ?", issued.Token.ID).Update("expires_at", time.Now().Add(-time.Second)).Error)
			},
			status: http.StatusUnauthorized,
		},
		{
			name: "disabled account",
			mutate: func(t *testing.T, db *gorm.DB, issued services.IssuedMCPToken) {
				require.NoError(t, db.Model(&models.User{}).Where("user_id = ?", issued.Token.OwnerUserID).Update("status", models.AdminAccountStatusDisabled).Error)
			},
			status: http.StatusForbidden,
		},
		{
			name: "ineligible role",
			mutate: func(t *testing.T, db *gorm.DB, issued services.IssuedMCPToken) {
				require.NoError(t, db.Model(&models.User{}).Where("user_id = ?", issued.Token.OwnerUserID).Update("role", models.UserRoleReadonlyOps).Error)
			},
			status: http.StatusForbidden,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			db := setupMCPAuthMiddlewareTestDB(t)
			issued := createMCPAuthToken(t, db, "mcp-runtime-user")
			testCase.mutate(t, db, issued)

			rec := callMCPAuthEndpoint(mcpAuthTestRouter(db), issued.Plaintext)
			require.Equal(t, testCase.status, rec.Code)
			require.NotContains(t, rec.Body.String(), issued.Plaintext)
		})
	}
}

func TestMCPAuthMiddlewareInjectsAgentScopeAndRechecksAgentStatus(t *testing.T) {
	db := setupMCPAuthMiddlewareTestDB(t)
	issued := createMCPAuthAgentToken(t, db, "mcp-agent")
	router := mcpAuthTestRouter(db)

	rec := callMCPAuthEndpoint(router, issued.Plaintext)
	require.Equal(t, http.StatusOK, rec.Code)
	require.JSONEq(t, `{
		"token_id":"`+issued.Token.ID+`",
		"request_token_id":"`+issued.Token.ID+`",
		"user_id":"mcp-agent",
		"owner_type":"agent",
		"role":"agent",
		"agent_id":"mcp-agent",
		"agent_owner_user_id":"admin-owner",
		"authorized_app_ids":["app-a","app-b"],
		"request_agent_id":"mcp-agent",
		"request_agent_owner_user_id":"admin-owner",
		"request_user_agent":"HexLM MCP auth test"
	}`, rec.Body.String())

	require.NoError(t, db.Model(&models.Agent{}).
		Where("agent_id = ?", "mcp-agent").
		Update("status", models.AgentStatusInactive).Error)
	rec = callMCPAuthEndpoint(router, issued.Plaintext)
	require.Equal(t, http.StatusForbidden, rec.Code)
	require.NotContains(t, rec.Body.String(), issued.Plaintext)
}

func TestMCPAuthMiddlewareResolvesActiveDBDynamicallyAfterInstall(t *testing.T) {
	oldDB := core.DB
	core.DB = nil
	t.Cleanup(func() { core.DB = oldDB })

	// Registered before DB initialization (as in web install mode).
	router := mcpAuthTestRouter(nil)

	// Before install completes, a well-formed MCP token returns 503 instead of panicking.
	rec := callMCPAuthEndpoint(router, services.MCPTokenSecretPrefix+"not-installed-yet")
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)

	// Once installation initializes core.DB, the same registered route works without restart.
	db := setupMCPAuthMiddlewareTestDB(t)
	core.DB = db
	issued := createMCPAuthToken(t, db, "mcp-post-install-user")

	rec = callMCPAuthEndpoint(router, issued.Plaintext)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), issued.Token.ID)
}
