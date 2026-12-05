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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func setupAccessBoundaryRouteTest(t *testing.T) {
	t.Helper()

	gin.SetMode(gin.TestMode)
	oldConfig := config.ConfigData
	oldSecret := kit.GetSecretKey()
	oldLimiter := kit.CurrentRateLimiter()

	config.ConfigData = config.DefaultConfig()
	config.ConfigData.JWT.Secret = "test-access-boundary-secret-32-bytes"
	config.ConfigData.JWT.Version = 1
	config.ConfigData.JWT.AccessTokenExpire = 3600
	kit.SetSecretKey(config.ConfigData.JWT.Secret)
	require.NoError(t, kit.InitLogger("", "error", false))

	t.Cleanup(func() {
		config.ConfigData = oldConfig
		kit.SetSecretKeyBytes(oldSecret)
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
		{name: "create merchant config", method: http.MethodPost, path: "/api/v1/system/merchant-configs"},
		{name: "agent status update", method: http.MethodPut, path: "/api/v1/agents/agent-1/status"},
		{name: "system security update", method: http.MethodPut, path: "/api/v1/system/security"},
		{name: "create enterprise", method: http.MethodPost, path: "/api/v1/license/enterprises"},
		{name: "grant enterprise machine", method: http.MethodPost, path: "/api/v1/license/enterprises/org-1/devices/chain-1/grant"},
		// The developer docs are for console accounts only.
		{name: "read api docs", method: http.MethodGet, path: "/api/v1/docs/api"},
		{name: "read sdk docs", method: http.MethodGet, path: "/api/v1/docs/sdk"},
		{name: "read integration guide", method: http.MethodGet, path: "/api/v1/docs/guide"},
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
		{name: "list agent customers", method: http.MethodGet, path: "/api/v1/agent/license/users"},
		{name: "reset customer password", method: http.MethodPost, path: "/api/v1/agent/license/users/user-1/reset-password"},
		{name: "report customer dog lost", method: http.MethodPost, path: "/api/v1/agent/license/users/user-1/report-lost-dog"},
		{name: "issue trial cards", method: http.MethodPost, path: "/api/v1/agent/license/cards/trial"},
		{name: "look up a card", method: http.MethodPost, path: "/api/v1/agent/license/cards/lookup"},
		{name: "swap customer dog", method: http.MethodPost, path: "/api/v1/agent/license/users/user-1/swap-dog"},
		{name: "list card batch cards", method: http.MethodGet, path: "/api/v1/agent/license/cards/batch-1/cards"},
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

func TestOrgRoutesRejectMissingAdminAndAgentCredentialsBeforeHandlers(t *testing.T) {
	setupAccessBoundaryRouteTest(t)

	adminToken, err := kit.GenerateToken("admin-route-boundary", "admin", models.UserRoleAdmin)
	require.NoError(t, err)
	agentToken, err := kit.GenerateToken("agent-route-boundary", "agent", models.UserRoleAgent)
	require.NoError(t, err)

	router := gin.New()
	registerOrgRoutes(router)

	for _, tc := range []struct {
		name   string
		method string
		path   string
	}{
		{name: "read own organization", method: http.MethodGet, path: "/api/v1/org/enterprise"},
		{name: "reset shared password", method: http.MethodPost, path: "/api/v1/org/enterprise/credentials/user-1/reset-password"},
		{name: "grant machine", method: http.MethodPost, path: "/api/v1/org/enterprise/devices/chain-1/grant"},
		{name: "drop machine", method: http.MethodDelete, path: "/api/v1/org/enterprise/devices/chain-1"},
	} {
		t.Run(tc.name+"/missing token", func(t *testing.T) {
			rec := performRouteBoundaryRequest(router, tc.method, tc.path, "")
			require.Equal(t, http.StatusUnauthorized, rec.Code)
		})
		for _, token := range []string{adminToken, agentToken} {
			t.Run(tc.name+"/other role", func(t *testing.T) {
				rec := performRouteBoundaryRequest(router, tc.method, tc.path, token)
				require.Equal(t, http.StatusForbidden, rec.Code)
				require.Contains(t, rec.Body.String(), "无权访问此接口")
			})
		}
	}
}

func TestPublicBoundaryRoutesAreExplicitlyRegistered(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	registerPublicRoutes(router)

	routes := registeredRouteSet(router)
	for _, route := range []string{
		http.MethodPost + " /term",
		http.MethodPost + " /pay/notify/:merchant_config_id",
		http.MethodGet + " /store/:storeId",
		http.MethodGet + " /order/:purchaseId",
		http.MethodGet + " /pay/back/:ticket",
		http.MethodGet + " /api/store/:storeId",
		http.MethodGet + " /api/store/:storeId/notice",
		http.MethodGet + " /api/store/notice-image/:name",
		http.MethodPost + " /api/store/:storeId/orders",
		http.MethodGet + " /api/order/:purchaseId",
		http.MethodPost + " /api/order/:purchaseId/pay",
		http.MethodGet + " /health",
		http.MethodGet + " /ready",
	} {
		require.True(t, routes[route], "public boundary route must be explicitly registered: %s", route)
	}
	// The old store and its payment callbacks left with the commerce model; the new store answers
	// under /api/store and /api/order, its notice pictures included, and payments call back on
	// /pay/notify. The developer docs moved behind the console login under /api/v1/docs.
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
		http.MethodGet + " /api/docs/sdk",
		http.MethodGet + " /api/docs/guide",
	} {
		require.False(t, routes[route], "removed public route is still registered: %s", route)
	}
	for route := range routes {
		require.NotContains(t, route, " /api/shop/", "no old shop route is left")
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

func TestWebCaptchaRoutesAreRegistered(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)

	router := gin.New()
	registerInstallAndAuthRoutes(router)

	routes := registeredRouteSet(router)
	require.True(t, routes[http.MethodGet+" /auth/captcha-config"], "网页登录验证码配置路由应保持注册")
	require.True(t, routes[http.MethodGet+" /auth/captcha"], "网页登录验证码图片路由应保持注册")
}

func registeredRouteSet(router *gin.Engine) map[string]bool {
	routes := make(map[string]bool)
	for _, route := range router.Routes() {
		routes[route.Method+" "+route.Path] = true
	}
	return routes
}
