package api

import (
	"net/http/httptest"
	"testing"
	"time"

	"hexlm/internal/kit"
	"hexlm/internal/middleware"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// checkRateLimit 在限流器未初始化时应 fail-closed（拒绝），
// 而不是 fail-open 放行所有请求。
func TestCheckRateLimitFailClosedWhenUninitialized(t *testing.T) {
	gin.SetMode(gin.TestMode)

	oldLogger := kit.Logger
	old := kit.GlobalRateLimiter
	t.Cleanup(func() {
		kit.Logger = oldLogger
		kit.GlobalRateLimiter = old
	})

	kit.Logger = zap.NewNop()
	kit.GlobalRateLimiter = nil

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/", nil)

	allowed, msg := checkRateLimit(c, 0, 0)
	if allowed {
		t.Fatalf("期望限流器未初始化时拒绝请求，实际放行；msg=%q", msg)
	}
	if msg == "" {
		t.Fatalf("期望返回非空拒绝原因")
	}
}

// GlobalRateLimitMiddleware 在限流器未初始化时应 fail-closed。
func TestGlobalRateLimitMiddlewareFailClosedWhenUninitialized(t *testing.T) {
	gin.SetMode(gin.TestMode)

	oldLogger := kit.Logger
	old := kit.GlobalRateLimiter
	t.Cleanup(func() {
		kit.Logger = oldLogger
		kit.GlobalRateLimiter = old
	})

	kit.Logger = zap.NewNop()
	kit.GlobalRateLimiter = nil

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/", nil)

	middleware.GlobalRateLimitMiddleware(time.Second, 1)(c)

	if !c.IsAborted() {
		t.Fatalf("期望限流器未初始化时中止请求，实际继续放行")
	}
}

// 显式禁用限流器（NewDisabledRateLimiter）时应放行，
// 供测试与显式关闭限流的部署使用。
func TestDisabledRateLimiterAllowsAll(t *testing.T) {
	gin.SetMode(gin.TestMode)

	old := kit.GlobalRateLimiter
	t.Cleanup(func() { kit.GlobalRateLimiter = old })

	kit.GlobalRateLimiter = kit.NewDisabledRateLimiter()

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/", nil)

	allowed, msg := checkRateLimit(c, 0, 0)
	if !allowed {
		t.Fatalf("期望禁用限流器时放行，实际拒绝；msg=%q", msg)
	}
}
