/******************************************************************************
 *  File: api/rate_limit_failclosed_test.go
 *  Description: Unit tests for rate_limit_failclosed module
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

// GlobalRateLimitMiddleware 在限流器未初始化时应 fail-closed。
func TestGlobalRateLimitMiddlewareFailClosedWhenUninitialized(t *testing.T) {
	gin.SetMode(gin.TestMode)

	oldLogger := kit.Logger
	old := kit.CurrentRateLimiter()
	t.Cleanup(func() {
		kit.Logger = oldLogger
		kit.SetGlobalRateLimiter(old)
	})

	kit.Logger = zap.NewNop()
	kit.SetGlobalRateLimiter(nil)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/", nil)

	middleware.GlobalRateLimitMiddleware(time.Second, 1)(c)

	if !c.IsAborted() {
		t.Fatalf("期望限流器未初始化时中止请求，实际继续放行")
	}
}
