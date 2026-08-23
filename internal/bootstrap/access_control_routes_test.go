/******************************************************************************
 *  File: internal/bootstrap/access_control_routes_test.go
 *  Description: Unit tests for access_control_routes module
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

package bootstrap

import (
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"github.com/zeebo/blake3"
	"gorm.io/gorm"
)

func setupAccessBoundaryRouteTest(t *testing.T) {
	t.Helper()

	gin.SetMode(gin.TestMode)
	oldConfig := config.ConfigData
	oldSecret := kit.SecretKey
	oldLimiter := kit.CurrentRateLimiter()

	config.ConfigData = config.DefaultConfig()
	config.ConfigData.JWT.Secret = "test-access-boundary-secret-32-bytes"
	config.ConfigData.JWT.Version = 1
	config.ConfigData.JWT.AccessTokenExpire = 3600
	kit.SecretKey = []byte(config.ConfigData.JWT.Secret)
	require.NoError(t, kit.InitLogger("", "error", false))

	t.Cleanup(func() {
		config.ConfigData = oldConfig
		kit.SecretKey = oldSecret
		kit.SetGlobalRateLimiter(oldLimiter)
	})
	kit.InitRateLimiter(true, "token_bucket", 1000, 1000, time.Minute)
}

func performRouteBoundaryRequest(router http.Handler, method, path, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestAdminRoutesRejectMissingAndCrossRoleCredentialsBeforeHandlers(t *testing.T) {
	setupAccessBoundaryRouteTest(t)

	agentToken, err := kit.GenerateToken("agent-route-boundary", "agent", models.UserRoleAgent)
	require.NoError(t, err)

	router := gin.New()
	registerAdminRoutes(router)

	for _, tc := range []struct {
		name   string
		method string
		path   string
	}{
		{name: "create app", method: http.MethodPost, path: "/api/v1/apps"},
		{name: "delete app", method: http.MethodDelete, path: "/api/v1/apps/app-1"},
		{name: "create payment channel", method: http.MethodPost, path: "/api/v1/payment/channels"},
		{name: "agent recharge", method: http.MethodPost, path: "/api/v1/agents/agent-1/recharge"},
		{name: "system security update", method: http.MethodPut, path: "/api/v1/system/security"},
		{name: "app key reencrypt", method: http.MethodPost, path: "/api/v1/system/security/app-keys/reencrypt"},
	} {
		t.Run(tc.name+"/missing token", func(t *testing.T) {
			rec := performRouteBoundaryRequest(router, tc.method, tc.path, "")
			require.Equal(t, http.StatusUnauthorized, rec.Code)
		})

		t.Run(tc.name+"/agent token", func(t *testing.T) {
			rec := performRouteBoundaryRequest(router, tc.method, tc.path, agentToken)
			require.Equal(t, http.StatusForbidden, rec.Code)
			require.Contains(t, rec.Body.String(), "无权访问此接口")
		})
	}
}

func TestAgentRoutesRejectMissingAndAdminCredentialsBeforeHandlers(t *testing.T) {
	setupAccessBoundaryRouteTest(t)

	adminToken, err := kit.GenerateToken("admin-route-boundary", "admin", models.UserRoleAdmin)
	require.NoError(t, err)

	router := gin.New()
	registerAgentRoutes(router)

	for _, tc := range []struct {
		name   string
		method string
		path   string
	}{
		{name: "create agent user", method: http.MethodPost, path: "/api/v1/agent/license/users"},
		{name: "batch create cards", method: http.MethodPost, path: "/api/v1/agent/cards/batch"},
		{name: "delete card", method: http.MethodDelete, path: "/api/v1/agent/cards/card-1"},
		{name: "create supply order", method: http.MethodPost, path: "/api/v1/agent/supply/orders"},
	} {
		t.Run(tc.name+"/missing token", func(t *testing.T) {
			rec := performRouteBoundaryRequest(router, tc.method, tc.path, "")
			require.Equal(t, http.StatusUnauthorized, rec.Code)
		})

		t.Run(tc.name+"/admin token", func(t *testing.T) {
			rec := performRouteBoundaryRequest(router, tc.method, tc.path, adminToken)
			require.Equal(t, http.StatusForbidden, rec.Code)
			require.Contains(t, rec.Body.String(), "无权访问此接口")
		})
	}
}

func TestClientSessionRoutesRequireSessionAfterClientAppAuth(t *testing.T) {
	setupAccessBoundaryRouteTest(t)

	oldDB := core.DB
	oldCache := core.Cache
	core.Cache = nil

	db, err := gorm.Open(sqlite.Open("file:"+strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}))
	require.NoError(t, db.Create(&models.App{
		AppID:          "app-client-boundary",
		UserID:         "owner-client-boundary",
		Name:           "Client Boundary",
		Status:         "active",
		EncryptionMode: "plain",
		SignKey:        "client-boundary-sign-key",
	}).Error)
	core.DB = db

	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		core.DB = oldDB
		core.Cache = oldCache
	})

	router := gin.New()
	registerClientRoutes(router)

	for _, tc := range []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{name: "user info", method: http.MethodGet, path: "/client/user"},
		{name: "access decision", method: http.MethodPost, path: "/client/access/decision", body: `{"action":"run"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			timestamp := strconv.FormatInt(time.Now().Unix(), 10)
			nonce := "client-session-boundary-" + strings.ReplaceAll(tc.name, " ", "-")
			signData := []byte(tc.path + tc.body + timestamp + nonce + "client-boundary-sign-key")
			hasher := blake3.New()
			_, _ = hasher.Write(signData)
			sign := hex.EncodeToString(hasher.Sum(nil))

			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			req.Header.Set("X-App-ID", "app-client-boundary")
			req.Header.Set("X-Timestamp", timestamp)
			req.Header.Set("X-Nonce", nonce)
			req.Header.Set("X-Sign", sign)
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			require.Equal(t, http.StatusUnauthorized, rec.Code)
			require.Contains(t, rec.Body.String(), "未登录")
		})
	}
}

func TestPublicBoundaryRoutesAreExplicitlyRegistered(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	registerPublicRoutes(router)

	routes := registeredRouteSet(router)
	for _, route := range []string{
		http.MethodGet + " /api/shop/products",
		http.MethodPost + " /api/shop/channels",
		http.MethodGet + " /api/shop/promotions",
		http.MethodGet + " /api/shop/announcement",
		http.MethodGet + " /api/shop/announcement/asset/:app_id/:filename",
		http.MethodPost + " /api/shop/orders",
		http.MethodGet + " /api/shop/orders/:order_no",
		http.MethodPost + " /payment/callback/alipay/:channel_code",
		http.MethodPost + " /payment/callback/wxpay/:channel_code",
		http.MethodGet + " /api/docs/api",
		http.MethodGet + " /health",
		http.MethodGet + " /ready",
	} {
		require.True(t, routes[route], "public boundary route must be explicitly registered: %s", route)
	}
}

func TestAgentRateLimitUsesAgentScopedBuckets(t *testing.T) {
	gin.SetMode(gin.TestMode)
	oldLimiter := kit.CurrentRateLimiter()
	t.Cleanup(func() { kit.SetGlobalRateLimiter(oldLimiter) })
	kit.InitRateLimiter(true, "token_bucket", 100, 100, time.Minute)

	router := gin.New()
	router.GET("/limited/:agent", func(c *gin.Context) {
		c.Set("agent_id", c.Param("agent"))
	}, agentRateLimit(time.Hour, 1, "agent.test"), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	request := func(agentID, remoteAddr string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/limited/"+agentID, nil)
		req.RemoteAddr = remoteAddr
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)
		return recorder
	}

	require.Equal(t, http.StatusNoContent, request("agent-a", "203.0.113.1:1234").Code)
	require.NotEqual(t, http.StatusNoContent, request("agent-a", "203.0.113.2:1234").Code)
	require.Equal(t, http.StatusNoContent, request("agent-b", "203.0.113.2:1234").Code)
}
