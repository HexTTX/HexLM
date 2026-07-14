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

func TestClientAuthRateLimit(t *testing.T) {
	t.Run("uses the production default without pressure test settings", func(t *testing.T) {
		t.Setenv("APP_ENV", "production")
		t.Setenv("PRESSURE_TEST_CLIENT_RATE", "")
		t.Setenv("PRESSURE_TEST_CLIENT_BURST", "")

		rate, burst := clientAuthRateLimit()
		require.Equal(t, 500*time.Millisecond, rate)
		require.Equal(t, 20, burst)
	})

	t.Run("keeps the public client group production default", func(t *testing.T) {
		t.Setenv("APP_ENV", "production")
		t.Setenv("PRESSURE_TEST_CLIENT_RATE", "200")

		rate, burst := clientPublicRateLimit()
		require.Equal(t, time.Second, rate)
		require.Equal(t, 60, burst)
	})

	t.Run("uses explicit pressure test settings", func(t *testing.T) {
		t.Setenv("APP_ENV", "pressure_test")
		t.Setenv("PRESSURE_TEST_CLIENT_RATE", "200")
		t.Setenv("PRESSURE_TEST_CLIENT_BURST", "400")

		rate, burst := clientAuthRateLimit()
		require.Equal(t, 5*time.Millisecond, rate)
		require.Equal(t, 400, burst)
	})

	t.Run("falls back for invalid settings", func(t *testing.T) {
		t.Setenv("APP_ENV", "pressure_test")
		t.Setenv("PRESSURE_TEST_CLIENT_RATE", "not-a-rate")
		t.Setenv("PRESSURE_TEST_CLIENT_BURST", "-1")

		rate, burst := clientAuthRateLimit()
		require.Equal(t, 500*time.Millisecond, rate)
		require.Equal(t, 20, burst)
	})

	t.Run("ignores pressure test settings outside pressure test mode", func(t *testing.T) {
		t.Setenv("APP_ENV", "production")
		t.Setenv("PRESSURE_TEST_CLIENT_RATE", "200")
		t.Setenv("PRESSURE_TEST_CLIENT_BURST", "400")

		rate, burst := clientAuthRateLimit()
		require.Equal(t, 500*time.Millisecond, rate)
		require.Equal(t, 20, burst)
	})
}

// clientPublic 组应在应用认证之前应用 GlobalRateLimitMiddleware。
// 当限流器未初始化（fail-closed）时，对公开端点的请求应被限流中间件拦截，
// 而不是落到 ClientAuth 返回 401。
func TestClientPublicGroupAppliesRateLimitBeforeAppAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)

	oldLimiter := kit.GlobalRateLimiter
	oldLogger := kit.Logger
	t.Cleanup(func() {
		kit.GlobalRateLimiter = oldLimiter
		kit.Logger = oldLogger
	})
	kit.GlobalRateLimiter = nil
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

	oldLimiter := kit.GlobalRateLimiter
	oldLogger := kit.Logger
	t.Cleanup(func() {
		kit.GlobalRateLimiter = oldLimiter
		kit.Logger = oldLogger
	})
	kit.GlobalRateLimiter = nil
	kit.Logger = zap.NewNop()

	router := gin.New()
	registerClientRoutes(router)

	req := httptest.NewRequest(http.MethodPost, "/client/heartbeat", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.NotEqual(t, http.StatusUnauthorized, rec.Code, "请求不应走到应用认证层")
	require.Contains(t, rec.Body.String(), "限流", "会话组应先执行组级限流")
}
