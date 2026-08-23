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
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/middleware"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// checkRateLimit 在限流器未初始化时应 fail-closed（拒绝），
// 而不是 fail-open 放行所有请求。
func TestCheckRateLimitFailClosedWhenUninitialized(t *testing.T) {
	gin.SetMode(gin.TestMode)

	oldLogger := kit.Logger
	old := kit.CurrentRateLimiter()
	t.Cleanup(func() {
		kit.Logger = oldLogger
		kit.SetGlobalRateLimiter(old)
	})

	kit.Logger = zap.NewNop()
	kit.SetGlobalRateLimiter(nil)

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

func TestCheckRateLimitDoesNotBypassEndpointProtectionInPressureTestMode(t *testing.T) {
	t.Setenv("APP_ENV", "pressure_test")
	t.Setenv("PRESSURE_TEST_CLIENT_RATE", "200")

	oldLogger := kit.Logger
	oldLimiter := kit.CurrentRateLimiter()
	t.Cleanup(func() {
		kit.Logger = oldLogger
		kit.SetGlobalRateLimiter(oldLimiter)
	})
	kit.Logger = zap.NewNop()
	kit.SetGlobalRateLimiter(nil)

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)

	allowed, _ := checkRateLimit(c, time.Second, 1)
	require.False(t, allowed, "压测模式不得绕过端点级限流的 fail-closed 保护")
}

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

func TestClientGetAnnouncementsFailClosedWhenRateLimiterUninitialized(t *testing.T) {
	gin.SetMode(gin.TestMode)

	oldDB := core.DB
	oldLogger := kit.Logger
	oldLimiter := kit.CurrentRateLimiter()
	t.Cleanup(func() {
		if core.DB != nil {
			if sqlDB, err := core.DB.DB(); err == nil {
				require.NoError(t, sqlDB.Close())
			}
		}
		core.DB = oldDB
		kit.Logger = oldLogger
		kit.SetGlobalRateLimiter(oldLimiter)
	})

	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.Announcement{}))
	core.DB = db

	kit.Logger = zap.NewNop()
	kit.SetGlobalRateLimiter(nil)

	w := invokeJSONHandler(t, ClientGetAnnouncements, http.MethodGet, "/client/announcements", nil, func(c *gin.Context, _ *http.Request) {
		c.Set("app_db_id", "app-announcements")
	})

	assertBusinessError(t, w, kit.CodeRateLimited, "限流服务未就绪，请稍后再试")
}

// 显式禁用限流器（NewDisabledRateLimiter）时应放行，
// 供测试与显式关闭限流的部署使用。
func TestDisabledRateLimiterAllowsAll(t *testing.T) {
	gin.SetMode(gin.TestMode)

	old := kit.CurrentRateLimiter()
	t.Cleanup(func() { kit.SetGlobalRateLimiter(old) })

	kit.SetGlobalRateLimiter(kit.NewDisabledRateLimiter())

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/", nil)

	allowed, msg := checkRateLimit(c, 0, 0)
	if !allowed {
		t.Fatalf("期望禁用限流器时放行，实际拒绝；msg=%q", msg)
	}
}

func TestCheckRateLimitWithKeySeparatesLoginAccounts(t *testing.T) {
	gin.SetMode(gin.TestMode)

	oldLimiter := kit.CurrentRateLimiter()
	t.Cleanup(func() {
		kit.SetGlobalRateLimiter(oldLimiter)
	})

	kit.SetGlobalRateLimiter(kit.NewRateLimitManager(kit.RateLimitConfig{
		Enabled:   true,
		Algorithm: "token_bucket",
		Capacity:  1,
		Rate:      0.001,
	}))

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/client/login", nil)

	firstKey := clientAccountLoginRateLimitKey("app-rate", "Alice")
	allowed, msg := checkRateLimitWithKey(c, firstKey, time.Hour, 1)
	require.True(t, allowed, msg)

	allowed, msg = checkRateLimitWithKey(c, firstKey, time.Hour, 1)
	require.False(t, allowed, msg)

	secondKey := clientAccountLoginRateLimitKey("app-rate", "Bob")
	allowed, msg = checkRateLimitWithKey(c, secondKey, time.Hour, 1)
	require.True(t, allowed, msg)
}

func TestSessionRateLimitKeyUsesAppUserAndAction(t *testing.T) {
	gin.SetMode(gin.TestMode)

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/client/heartbeat", nil)
	c.Request.RemoteAddr = "203.0.113.9:12345"
	c.Set("app", &models.App{AppID: "app-session-rate"})
	c.Set("user", &models.LicenseUser{UserID: "user-session-rate"})

	require.Equal(t, "app:app-session-rate:user:user-session-rate:action:heartbeat", sessionRateLimitKey(c, "heartbeat"))
}

func TestSessionRateLimitKeyFallsBackToIPWithoutUser(t *testing.T) {
	gin.SetMode(gin.TestMode)

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/client/heartbeat", nil)
	c.Request.RemoteAddr = "203.0.113.9:12345"

	require.Equal(t, "ip:203.0.113.9:action:heartbeat", sessionRateLimitKey(c, "heartbeat"))
}

func TestCheckSessionRateLimitSeparatesUsersBehindSameIP(t *testing.T) {
	gin.SetMode(gin.TestMode)

	oldLimiter := kit.CurrentRateLimiter()
	t.Cleanup(func() {
		kit.SetGlobalRateLimiter(oldLimiter)
	})

	kit.SetGlobalRateLimiter(kit.NewRateLimitManager(kit.RateLimitConfig{
		Enabled:   true,
		Algorithm: "token_bucket",
		Capacity:  1,
		Rate:      0.001,
	}))

	first, _ := gin.CreateTestContext(httptest.NewRecorder())
	first.Request = httptest.NewRequest(http.MethodPost, "/client/heartbeat", nil)
	first.Request.RemoteAddr = "203.0.113.9:12345"
	first.Set("app", &models.App{AppID: "app-session-rate"})
	first.Set("user", &models.LicenseUser{UserID: "user-a"})

	second, _ := gin.CreateTestContext(httptest.NewRecorder())
	second.Request = httptest.NewRequest(http.MethodPost, "/client/heartbeat", nil)
	second.Request.RemoteAddr = "203.0.113.9:12345"
	second.Set("app", &models.App{AppID: "app-session-rate"})
	second.Set("user", &models.LicenseUser{UserID: "user-b"})

	allowed, msg := checkSessionRateLimit(first, "heartbeat", time.Hour, 1)
	require.True(t, allowed, msg)

	allowed, msg = checkSessionRateLimit(first, "heartbeat", time.Hour, 1)
	require.False(t, allowed, msg)

	allowed, msg = checkSessionRateLimit(second, "heartbeat", time.Hour, 1)
	require.True(t, allowed, msg)
}
