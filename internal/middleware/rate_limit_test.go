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
	"fmt"
	"math/rand/v2"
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
	// A slow refill, so a slow runner cannot earn a token back between the two requests.
	router.Use(RateLimitMiddleware(rate.Every(time.Minute), 1))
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
	router.Use(RateLimitMiddleware(rate.Every(time.Minute), 1))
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

func TestGlobalRateLimitMiddlewareWithKeyResolverScopesBucketsByResolvedKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	oldLimiter := kit.CurrentRateLimiter()
	t.Cleanup(func() { kit.SetGlobalRateLimiter(oldLimiter) })
	kit.InitRateLimiter(true, "token_bucket", 100, 100, time.Minute)

	// Custom limiter buckets live for the whole process and refill once an hour here, so each run
	// resolves to keys of its own.
	run := fmt.Sprintf("%x", rand.Uint64())

	router := gin.New()
	router.Use(GlobalRateLimitMiddlewareWithKeyResolver(func(*gin.Context) (time.Duration, int) {
		return time.Hour, 1
	}, func(c *gin.Context) string {
		return "agent:" + c.GetHeader("X-Agent-ID") + ":" + run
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

func TestGlobalRateLimitMiddlewareIsolatesRoutesWithIdenticalLimits(t *testing.T) {
	require.NoError(t, kit.InitLogger("", "error", false))
	gin.SetMode(gin.TestMode)
	oldLimiter := kit.CurrentRateLimiter()
	t.Cleanup(func() { kit.SetGlobalRateLimiter(oldLimiter) })
	kit.InitRateLimiter(true, "token_bucket", 100, 100, time.Minute)

	run := fmt.Sprintf("%x", rand.Uint64())
	pathA := "/api/route-a-" + run
	pathB := "/api/route-b-" + run

	router := gin.New()
	router.POST(pathA, GlobalRateLimitMiddlewareWithHTTPStatus(2*time.Second, 10), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})
	router.POST(pathB, GlobalRateLimitMiddlewareWithHTTPStatus(2*time.Second, 10), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	call := func(path, remoteAddr string) int {
		req := httptest.NewRequest(http.MethodPost, path, nil)
		req.RemoteAddr = remoteAddr
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec.Code
	}

	const client = "198.51.100.77:1234"
	for range 10 {
		require.Equal(t, http.StatusNoContent, call(pathA, client))
	}
	require.Equal(t, http.StatusTooManyRequests, call(pathA, client), "route A must reject past its burst of 10")

	for range 10 {
		require.Equal(t, http.StatusNoContent, call(pathB, client), "route B must keep its own bucket despite identical (2s, 10) limits")
	}
	require.Equal(t, http.StatusTooManyRequests, call(pathB, client))
}

func TestGlobalRateLimitMiddlewareNormalizesIPv6Slash64(t *testing.T) {
	require.NoError(t, kit.InitLogger("", "error", false))
	gin.SetMode(gin.TestMode)
	oldLimiter := kit.CurrentRateLimiter()
	t.Cleanup(func() { kit.SetGlobalRateLimiter(oldLimiter) })
	kit.InitRateLimiter(true, "token_bucket", 100, 100, time.Minute)

	run := fmt.Sprintf("%x", rand.Uint64())
	path := "/api/v6-" + run
	router := gin.New()
	router.GET(path, GlobalRateLimitMiddlewareWithHTTPStatus(time.Hour, 1), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	call := func(remoteAddr string) int {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.RemoteAddr = remoteAddr
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec.Code
	}

	require.Equal(t, http.StatusNoContent, call("[2001:db8:abcd:1::1]:1234"))
	require.Equal(t, http.StatusTooManyRequests, call("[2001:db8:abcd:1::ffff]:5678"), "two IPv6 hosts in the same /64 must share the route bucket")
	require.Equal(t, http.StatusNoContent, call("[2001:db8:abcd:2::1]:1234"), "a different /64 must keep its own bucket")
}

func TestRateLimitMiddlewareIsolatesRoutesAndNormalizesIPv6(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(RateLimitMiddleware(rate.Every(time.Minute), 1))
	router.GET("/alpha", func(c *gin.Context) { c.Status(http.StatusOK) })
	router.GET("/beta", func(c *gin.Context) { c.Status(http.StatusOK) })

	call := func(path, remoteAddr string) int {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.RemoteAddr = remoteAddr
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec.Code
	}

	require.Equal(t, http.StatusOK, call("/alpha", "[2001:db8:abcd:1::1]:1111"))
	require.Equal(t, http.StatusTooManyRequests, call("/alpha", "[2001:db8:abcd:1::2]:2222"))
	require.Equal(t, http.StatusOK, call("/beta", "[2001:db8:abcd:1::1]:1111"), "separate route must not share /alpha's bucket")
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
	}, MultiLevelRateLimitMiddleware(rate.Every(time.Minute), 1, rate.Every(time.Minute), 1), func(c *gin.Context) {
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
