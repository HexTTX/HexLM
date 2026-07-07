package bootstrap

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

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
