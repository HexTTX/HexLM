/******************************************************************************
 *  File: internal/middleware/agent_auth_test.go
 *  Description: Unit tests for agent_auth module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-30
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
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupAgentAuthMiddlewareTest(t *testing.T) *gorm.DB {
	t.Helper()

	gin.SetMode(gin.TestMode)

	oldDB := core.DB
	oldCache := core.Cache
	oldConfig := config.ConfigData
	oldSecret := kit.SecretKey

	config.ConfigData = config.DefaultConfig()
	config.ConfigData.JWT.Secret = "test-agent-auth-secret-32-bytes-long"
	config.ConfigData.JWT.Version = 1
	config.ConfigData.JWT.AccessTokenExpire = 3600
	kit.SecretKey = []byte(config.ConfigData.JWT.Secret)
	core.Cache = nil

	require.NoError(t, kit.InitLogger("", "error", false))

	db, err := gorm.Open(sqlite.Open("file:"+strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.Agent{}))
	core.DB = db

	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		core.DB = oldDB
		core.Cache = oldCache
		config.ConfigData = oldConfig
		kit.SecretKey = oldSecret
	})

	return db
}

func agentAuthTestRouter() *gin.Engine {
	router := gin.New()
	router.GET("/agent", AgentAuthMiddleware(), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"agent_id": c.GetString("agent_id"),
			"user_id":  c.GetString("user_id"),
			"username": c.GetString("username"),
			"role":     c.GetString("role"),
		})
	})
	return router
}

func TestAgentAuthMiddlewareAllowsActiveAgent(t *testing.T) {
	db := setupAgentAuthMiddlewareTest(t)
	require.NoError(t, db.Create(&models.Agent{
		AgentID:  "agent-active",
		UserID:   "owner-1",
		Name:     "Active Agent",
		Username: "agent_user",
		Status:   models.AgentStatusActive,
	}).Error)

	token, err := kit.GenerateToken("agent-active", "agent_user", models.UserRoleAgent)
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodGet, "/agent", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()

	agentAuthTestRouter().ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)

	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, "agent-active", body["agent_id"])
	require.Equal(t, "agent-active", body["user_id"])
	require.Equal(t, "agent_user", body["username"])
	require.Equal(t, models.UserRoleAgent, body["role"])
}

func TestAgentAuthMiddlewareRejectsMissingOrInvalidToken(t *testing.T) {
	_ = setupAgentAuthMiddlewareTest(t)

	for _, tc := range []struct {
		name   string
		header string
	}{
		{name: "missing", header: ""},
		{name: "invalid", header: "Bearer not-a-token"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/agent", nil)
			if tc.header != "" {
				req.Header.Set("Authorization", tc.header)
			}
			rec := httptest.NewRecorder()

			agentAuthTestRouter().ServeHTTP(rec, req)

			require.Equal(t, http.StatusUnauthorized, rec.Code)
			require.Contains(t, rec.Body.String(), "登录已过期，请重新登录")
		})
	}
}

func TestAgentAuthMiddlewareRejectsNonAgentRole(t *testing.T) {
	_ = setupAgentAuthMiddlewareTest(t)

	token, err := kit.GenerateToken("admin-1", "admin", models.UserRoleAdmin)
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodGet, "/agent", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()

	agentAuthTestRouter().ServeHTTP(rec, req)

	require.Equal(t, http.StatusForbidden, rec.Code)
	require.Contains(t, rec.Body.String(), "无权访问此接口")
}

func TestAgentAuthMiddlewareRejectsMissingAgentRecord(t *testing.T) {
	_ = setupAgentAuthMiddlewareTest(t)

	token, err := kit.GenerateToken("agent-missing", "ghost", models.UserRoleAgent)
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodGet, "/agent", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()

	agentAuthTestRouter().ServeHTTP(rec, req)

	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Contains(t, rec.Body.String(), "代理商不存在，请检查后重试")
}

func TestAgentAuthMiddlewareReturnsServiceUnavailableOnDatabaseFailure(t *testing.T) {
	db := setupAgentAuthMiddlewareTest(t)
	token, err := kit.GenerateToken("agent-db-failure", "agent", models.UserRoleAgent)
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	req := httptest.NewRequest(http.MethodGet, "/agent", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()

	agentAuthTestRouter().ServeHTTP(rec, req)

	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	require.Contains(t, rec.Body.String(), "代理商认证服务暂不可用")
	require.NotContains(t, rec.Body.String(), "database is closed")
}

func TestAgentAuthMiddlewareRejectsInactiveAgent(t *testing.T) {
	db := setupAgentAuthMiddlewareTest(t)
	require.NoError(t, db.Create(&models.Agent{
		AgentID:  "agent-inactive",
		UserID:   "owner-1",
		Name:     "Inactive Agent",
		Username: "inactive_agent",
		Status:   models.AgentStatusInactive,
	}).Error)

	token, err := kit.GenerateToken("agent-inactive", "inactive_agent", models.UserRoleAgent)
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodGet, "/agent", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()

	agentAuthTestRouter().ServeHTTP(rec, req)

	require.Equal(t, http.StatusForbidden, rec.Code)
	require.Contains(t, rec.Body.String(), "您的账户未激活，请联系管理员")
}
