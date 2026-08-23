/******************************************************************************
 *  File: internal/middleware/rate_limit_test.go
 *  Description: Unit tests for rate_limit module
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
	"sync"
	"testing"
	"time"

	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"golang.org/x/time/rate"
)

type rateLimitAlertCapture struct {
	mu       sync.Mutex
	payloads []alert.Payload
}

func (capture *rateLimitAlertCapture) Send(payload alert.Payload) error {
	capture.mu.Lock()
	defer capture.mu.Unlock()
	capture.payloads = append(capture.payloads, payload)
	return nil
}

func (capture *rateLimitAlertCapture) count() int {
	capture.mu.Lock()
	defer capture.mu.Unlock()
	return len(capture.payloads)
}

type blockingRateLimitLogCore struct {
	zapcore.Core
	started chan struct{}
	release <-chan struct{}
}

func (*blockingRateLimitLogCore) Enabled(zapcore.Level) bool {
	return true
}

func (core *blockingRateLimitLogCore) With(fields []zapcore.Field) zapcore.Core {
	return &blockingRateLimitLogCore{
		Core:    core.Core.With(fields),
		started: core.started,
		release: core.release,
	}
}

func (core *blockingRateLimitLogCore) Check(entry zapcore.Entry, checked *zapcore.CheckedEntry) *zapcore.CheckedEntry {
	if !core.Enabled(entry.Level) {
		return checked
	}
	return checked.AddCore(entry, core)
}

func (core *blockingRateLimitLogCore) Write(entry zapcore.Entry, fields []zapcore.Field) error {
	select {
	case core.started <- struct{}{}:
	default:
	}
	<-core.release
	return core.Core.Write(entry, fields)
}

func TestRateLimitMiddlewareAllowsRequestsWithinLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(RateLimitMiddleware(rate.Limit(1000), 2))
	router.GET("/limited", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	req := httptest.NewRequest(http.MethodGet, "/limited", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
}

func TestRateLimitMiddlewareRejectsRequestsOverLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(RateLimitMiddleware(rate.Limit(1000), 1))
	router.GET("/limited", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	req1 := httptest.NewRequest(http.MethodGet, "/limited", nil)
	rec1 := httptest.NewRecorder()
	router.ServeHTTP(rec1, req1)
	require.Equal(t, http.StatusOK, rec1.Code)

	req2 := httptest.NewRequest(http.MethodGet, "/limited", nil)
	rec2 := httptest.NewRecorder()
	router.ServeHTTP(rec2, req2)

	require.Equal(t, http.StatusTooManyRequests, rec2.Code)

	var body map[string]any
	require.NoError(t, json.Unmarshal(rec2.Body.Bytes(), &body))
	require.Equal(t, "请求过于频繁，请稍后再试", body["error"])
	require.Equal(t, "Rate limit exceeded", body["message"])
}

func TestRateLimitMiddlewareSeparatesClientIPCounters(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(RateLimitMiddleware(rate.Limit(1000), 1))
	router.GET("/limited", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	req1 := httptest.NewRequest(http.MethodGet, "/limited", nil)
	req1.RemoteAddr = "192.0.2.1:1234"
	rec1 := httptest.NewRecorder()
	router.ServeHTTP(rec1, req1)
	require.Equal(t, http.StatusOK, rec1.Code)

	req2 := httptest.NewRequest(http.MethodGet, "/limited", nil)
	req2.RemoteAddr = "192.0.2.2:1234"
	rec2 := httptest.NewRecorder()
	router.ServeHTTP(rec2, req2)

	require.Equal(t, http.StatusOK, rec2.Code)
}

func TestGlobalRateLimitMiddlewareWithResolverUsesTheRequestClientIP(t *testing.T) {
	gin.SetMode(gin.TestMode)
	oldLimiter := kit.CurrentRateLimiter()
	t.Cleanup(func() { kit.SetGlobalRateLimiter(oldLimiter) })
	kit.InitRateLimiter(true, "token_bucket", 100, 100, time.Minute)

	type resolvedLimit struct {
		ip       string
		interval time.Duration
		burst    int
	}
	resolved := make(chan resolvedLimit, 2)
	router := gin.New()
	router.Use(GlobalRateLimitMiddlewareWithResolver(func(c *gin.Context) (time.Duration, int) {
		if c.ClientIP() == "203.0.113.9" {
			resolved <- resolvedLimit{ip: c.ClientIP(), interval: time.Nanosecond, burst: 2}
			return time.Nanosecond, 2
		}
		resolved <- resolvedLimit{ip: c.ClientIP(), interval: time.Hour, burst: 1}
		return time.Hour, 1
	}))
	router.GET("/limited", func(c *gin.Context) { c.Status(http.StatusOK) })

	allowed := httptest.NewRequest(http.MethodGet, "/limited", nil)
	allowed.RemoteAddr = "203.0.113.9:1234"
	allowedRecorder := httptest.NewRecorder()
	router.ServeHTTP(allowedRecorder, allowed)
	require.Equal(t, http.StatusOK, allowedRecorder.Code)

	defaulted := httptest.NewRequest(http.MethodGet, "/limited", nil)
	defaulted.RemoteAddr = "203.0.113.10:1234"
	defaultedRecorder := httptest.NewRecorder()
	router.ServeHTTP(defaultedRecorder, defaulted)
	require.Equal(t, http.StatusOK, defaultedRecorder.Code)

	require.Equal(t, resolvedLimit{ip: "203.0.113.9", interval: time.Nanosecond, burst: 2}, <-resolved)
	require.Equal(t, resolvedLimit{ip: "203.0.113.10", interval: time.Hour, burst: 1}, <-resolved)
}

func TestGlobalRateLimitMiddlewareWithKeyResolverScopesBucketsByResolvedKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	oldLimiter := kit.CurrentRateLimiter()
	t.Cleanup(func() { kit.SetGlobalRateLimiter(oldLimiter) })
	kit.InitRateLimiter(true, "token_bucket", 100, 100, time.Minute)

	// kit 的自定义限流器桶按 (interval_ms, burst) 进程级共享且 refill 极慢（1/3600 per s），
	// 跨 -count/跨测试复用会让"满桶首请求"假设失效（首请求被拒返 200）。
	// 用每进程唯一的间隔构造新桶，保证首请求确为满桶。
	interval := time.Hour + time.Duration(time.Now().UnixNano()%int64(time.Hour))

	router := gin.New()
	router.Use(GlobalRateLimitMiddlewareWithKeyResolver(func(*gin.Context) (time.Duration, int) {
		return interval, 1
	}, func(c *gin.Context) string {
		return "agent:" + c.GetHeader("X-Agent-ID")
	}))
	router.GET("/limited", func(c *gin.Context) { c.Status(http.StatusNoContent) })

	request := func(agentID, remoteAddr string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/limited", nil)
		req.Header.Set("X-Agent-ID", agentID)
		req.RemoteAddr = remoteAddr
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)
		return recorder
	}

	require.Equal(t, http.StatusNoContent, request("agent-a", "203.0.113.1:1234").Code)
	require.NotEqual(t, http.StatusNoContent, request("agent-a", "203.0.113.2:1234").Code)
	require.Equal(t, http.StatusNoContent, request("agent-b", "203.0.113.2:1234").Code)
}

func TestMultiLevelRateLimiterAlertsAtThresholdAndResetsAfterSuccess(t *testing.T) {
	require.NoError(t, kit.InitLogger("", "error", false))
	alert.ResetForTest()
	capture := &rateLimitAlertCapture{}
	restoreSender := alert.SetSenderForTest(capture)
	t.Cleanup(func() {
		restoreSender()
		alert.ResetForTest()
	})

	limiter := NewMultiLevelRateLimiter(rate.Limit(0), 1, rate.Limit(0), 1, 3)
	require.True(t, limiter.Allow("agent-a", true))
	require.False(t, limiter.Allow("agent-a", true))
	require.False(t, limiter.Allow("agent-a", true))
	require.Eventually(t, func() bool { return capture.count() == 0 }, time.Second, 10*time.Millisecond)
	require.False(t, limiter.Allow("agent-a", true))
	require.Eventually(t, func() bool { return capture.count() == 1 }, time.Second, 10*time.Millisecond)
	require.False(t, limiter.Allow("agent-a", true))
	require.Eventually(t, func() bool { return capture.count() == 1 }, time.Second, 10*time.Millisecond)

	limiter.mu.Lock()
	limiter.userLimiters["agent-a"].Limiter.SetLimit(rate.Inf)
	limiter.userLimiters["agent-a"].Limiter.SetBurst(1)
	limiter.mu.Unlock()
	require.True(t, limiter.Allow("agent-a", true))

	// 重建限流器而非 SetLimit(0)：x/time/rate 从 rate.Inf 切换到有限 limit 时
	// 会在时钟粒度边缘遗留/丢弃 token（elapsed*Inf 的浮点边界未定义），
	// 高分辨率时钟(如 CI Linux)下 SetLimit(0) 后首次 Allow 偶发返回 true。
	// NewLimiter 初始 token 即满（burst=1），先消费掉首个 token 使后续全拒。
	limiter.mu.Lock()
	limiter.userLimiters["agent-a"].Limiter = rate.NewLimiter(rate.Limit(0), 1)
	limiter.mu.Unlock()
	require.True(t, limiter.Allow("agent-a", true))
	require.False(t, limiter.Allow("agent-a", true))
	require.False(t, limiter.Allow("agent-a", true))
	require.False(t, limiter.Allow("agent-a", true))
	require.Equal(t, 3, limiter.userLimiters["agent-a"].ConsecutiveRejections)
	require.Equal(t, 1, capture.count(), "alert-level deduplication suppresses repeated external delivery for the same key")
}

func TestMultiLevelRateLimiterReclaimsExpiredEntriesBeforeApplyingTheCap(t *testing.T) {
	limiter := NewMultiLevelRateLimiter(rate.Inf, 1, rate.Inf, 1, 0)
	now := time.Now()
	limiter.mu.Lock()
	limiter.entryTTL = time.Second
	limiter.maxEntries = 1
	limiter.lastCleanup = now.Add(-multiLevelLimiterCleanupInterval)
	limiter.ipLimiters["expired"] = &LimiterInfo{Limiter: rate.NewLimiter(rate.Inf, 1), LastUsed: now.Add(-2 * time.Second)}
	limiter.mu.Unlock()

	require.True(t, limiter.Allow("fresh", false))
	limiter.mu.RLock()
	_, expiredExists := limiter.ipLimiters["expired"]
	_, freshExists := limiter.ipLimiters["fresh"]
	limiter.mu.RUnlock()
	require.False(t, expiredExists)
	require.True(t, freshExists)
}

func TestMultiLevelRateLimiterRejectsNewKeysWhenTheCapIsFull(t *testing.T) {
	limiter := NewMultiLevelRateLimiter(rate.Inf, 1, rate.Inf, 1, 0)
	limiter.maxEntries = 1
	limiter.entryTTL = time.Hour

	require.True(t, limiter.Allow("ip:198.51.100.91", false))
	require.False(t, limiter.Allow("ip:198.51.100.92", false))
	limiter.mu.RLock()
	require.Len(t, limiter.ipLimiters, 1)
	limiter.mu.RUnlock()
}

func TestMultiLevelRateLimiterDoesNotHoldItsLockWhileLoggingAlerts(t *testing.T) {
	oldLogger := kit.Logger
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	kit.Logger = zap.New(&blockingRateLimitLogCore{Core: zapcore.NewNopCore(), started: started, release: release})
	alert.ResetForTest()
	t.Cleanup(func() {
		unblock()
		kit.Logger = oldLogger
		alert.ResetForTest()
	})

	limiter := NewMultiLevelRateLimiter(rate.Limit(0), 1, rate.Limit(0), 1, 1)
	require.True(t, limiter.Allow("ip:198.51.100.93", false))

	firstDone := make(chan bool, 1)
	go func() { firstDone <- limiter.Allow("ip:198.51.100.93", false) }()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("rate-limit alert did not reach the blocking logger")
	}

	otherDone := make(chan bool, 1)
	go func() { otherDone <- limiter.Allow("ip:198.51.100.94", false) }()
	select {
	case allowed := <-otherDone:
		require.True(t, allowed)
	case <-time.After(100 * time.Millisecond):
		t.Fatal("another limiter key was blocked by alert logging")
	}

	unblock()
	require.False(t, <-firstDone)
}

func TestMultiLevelRateLimitMiddlewareSeparatesUserCounters(t *testing.T) {
	require.NoError(t, kit.InitLogger("", "error", false))
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.GET("/limited/:user", func(c *gin.Context) {
		c.Set("agent_id", c.Param("user"))
	}, MultiLevelRateLimitMiddleware(rate.Limit(1000), 1, rate.Limit(1000), 1), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	first := httptest.NewRequest(http.MethodGet, "/limited/agent-a", nil)
	first.RemoteAddr = "192.0.2.10:1234"
	firstRec := httptest.NewRecorder()
	router.ServeHTTP(firstRec, first)
	require.Equal(t, http.StatusOK, firstRec.Code)

	sameUser := httptest.NewRequest(http.MethodGet, "/limited/agent-a", nil)
	sameUser.RemoteAddr = "192.0.2.10:1234"
	sameUserRec := httptest.NewRecorder()
	router.ServeHTTP(sameUserRec, sameUser)
	require.Equal(t, http.StatusTooManyRequests, sameUserRec.Code)

	otherUser := httptest.NewRequest(http.MethodGet, "/limited/agent-b", nil)
	otherUser.RemoteAddr = "192.0.2.10:1234"
	otherUserRec := httptest.NewRecorder()
	router.ServeHTTP(otherUserRec, otherUser)
	require.Equal(t, http.StatusOK, otherUserRec.Code)
}

func TestMultiLevelRateLimitMiddlewareRejectsConflictingPrincipals(t *testing.T) {
	require.NoError(t, kit.InitLogger("", "error", false))
	gin.SetMode(gin.TestMode)

	router := gin.New()
	handlerCalled := false
	router.GET("/mixed/:admin", func(c *gin.Context) {
		c.Set("admin_id", c.Param("admin"))
		c.Set("agent_id", "shared-agent")
	}, MultiLevelRateLimitMiddleware(rate.Limit(1000), 1, rate.Limit(1000), 1), func(c *gin.Context) {
		handlerCalled = true
		c.Status(http.StatusOK)
	})

	first := httptest.NewRecorder()
	router.ServeHTTP(first, httptest.NewRequest(http.MethodGet, "/mixed/admin-a", nil))
	require.Equal(t, http.StatusForbidden, first.Code)
	require.Contains(t, first.Body.String(), "认证身份冲突")
	require.False(t, handlerCalled)
}
