/******************************************************************************
 *  File: internal/bootstrap/routes_client_ratelimit_test.go
 *  Description: Unit tests for routes_client_ratelimit module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-06-30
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
	"testing"
	"time"

	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestClientRouteRateLimitsApplyCapacityOverrideOnlyToTheAllowedSource(t *testing.T) {
	t.Setenv("APP_ENV", "pressure_test")
	t.Setenv("PRESSURE_TEST_MODE", "capacity")
	t.Setenv("PRESSURE_TEST_ENABLED", "true")
	t.Setenv("PRESSURE_TEST_ALLOWED_IPS", "203.0.113.9")
	t.Setenv("PRESSURE_TEST_CLIENT_RATE", "200")
	t.Setenv("PRESSURE_TEST_CLIENT_BURST", "400")
	t.Setenv("PRESSURE_TEST_RUN_ID", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")

	authRate, authBurst := clientAuthRateLimitFor("203.0.113.9")
	require.Equal(t, 5*time.Millisecond, authRate)
	require.Equal(t, 400, authBurst)

	publicRate, publicBurst := clientPublicRateLimitFor("203.0.113.10")
	require.Equal(t, time.Second, publicRate)
	require.Equal(t, 60, publicBurst)
}

// clientPublic 组应在应用认证之前应用 GlobalRateLimitMiddleware。
// 当限流器未初始化（fail-closed）时，对公开端点的请求应被限流中间件拦截，
// 而不是落到 ClientAuth 返回 401。
func TestClientPublicGroupAppliesRateLimitBeforeAppAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)

	oldLimiter := kit.CurrentRateLimiter()
	oldLogger := kit.Logger
	t.Cleanup(func() {
		kit.SetGlobalRateLimiter(oldLimiter)
		kit.Logger = oldLogger
	})
	kit.SetGlobalRateLimiter(nil)
	kit.Logger = zap.NewNop()

	router := gin.New()
	registerClientRoutes(router)

	req := httptest.NewRequest(http.MethodGet, "/client/captcha-config", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	// fail-closed 时返回业务错误（HTTP 200 + 限流码），而非 401 应用认证失败
	require.NotEqual(t, http.StatusUnauthorized, rec.Code, "请求不应走到应用认证层")
	require.Contains(t, rec.Body.String(), "限流", "应返回限流相关提示")
}

func TestClientSessionGroupAppliesRateLimitBeforeAppAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)

	oldLimiter := kit.CurrentRateLimiter()
	oldLogger := kit.Logger
	t.Cleanup(func() {
		kit.SetGlobalRateLimiter(oldLimiter)
		kit.Logger = oldLogger
	})
	kit.SetGlobalRateLimiter(nil)
	kit.Logger = zap.NewNop()

	router := gin.New()
	registerClientRoutes(router)

	req := httptest.NewRequest(http.MethodPost, "/client/heartbeat", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.NotEqual(t, http.StatusUnauthorized, rec.Code, "请求不应走到应用认证层")
	require.Contains(t, rec.Body.String(), "限流", "会话组应先执行组级限流")
}
