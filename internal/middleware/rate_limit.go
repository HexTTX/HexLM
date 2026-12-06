/******************************************************************************
 *  File: internal/middleware/rate_limit.go
 *  Description: HTTP middleware for rate / rate limit, providing RateLimiter and related types
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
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
	"fmt"
	"net/http"
	"sync"
	"time"

	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"golang.org/x/time/rate"
)

const (
	multiLevelLimiterEntryTTL        = 30 * time.Minute
	multiLevelLimiterCleanupInterval = 5 * time.Minute
	maxMultiLevelLimiters            = 100000
)

// RateLimiter 限流器
type RateLimiter struct {
	limiters map[string]*rate.Limiter
	mu       sync.RWMutex
	r        rate.Limit
	b        int
}

// LimiterInfo 限流器信息
type LimiterInfo struct {
	Limiter               *rate.Limiter
	LastUsed              time.Time
	ConsecutiveRejections int
}

// MultiLevelRateLimiter 多层级限流器
type MultiLevelRateLimiter struct {
	ipLimiters     map[string]*LimiterInfo
	userLimiters   map[string]*LimiterInfo
	mu             sync.RWMutex
	ipRate         rate.Limit
	ipBurst        int
	userRate       rate.Limit
	userBurst      int
	alertEnabled   bool
	alertThreshold int // 触发告警的连续限流次数
	entryTTL       time.Duration
	maxEntries     int
	lastCleanup    time.Time
}

// NewRateLimiter 创建限流器
// r: 每秒生成的令牌数（请求速率）
// b: 桶容量（突发请求数）
func NewRateLimiter(r rate.Limit, b int) *RateLimiter {
	return &RateLimiter{
		limiters: make(map[string]*rate.Limiter),
		r:        r,
		b:        b,
	}
}

// GetLimiter 获取限流器
func (rl *RateLimiter) GetLimiter(key string) *rate.Limiter {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	limiter, exists := rl.limiters[key]
	if !exists {
		limiter = rate.NewLimiter(rl.r, rl.b)
		rl.limiters[key] = limiter
	}

	return limiter
}

// NewMultiLevelRateLimiter 创建多层级限流器
// ipRate: IP限流速率
// ipBurst: IP突发容量
// userRate: 用户限流速率
// userBurst: 用户突发容量
// alertThreshold: 触发告警的连续限流次数
func NewMultiLevelRateLimiter(ipRate rate.Limit, ipBurst int, userRate rate.Limit, userBurst int, alertThreshold int) *MultiLevelRateLimiter {
	return &MultiLevelRateLimiter{
		ipLimiters:     make(map[string]*LimiterInfo),
		userLimiters:   make(map[string]*LimiterInfo),
		ipRate:         ipRate,
		ipBurst:        ipBurst,
		userRate:       userRate,
		userBurst:      userBurst,
		alertEnabled:   true,
		alertThreshold: alertThreshold,
		entryTTL:       multiLevelLimiterEntryTTL,
		maxEntries:     maxMultiLevelLimiters,
		lastCleanup:    time.Now(),
	}
}

// MultiLevelRateLimitMiddleware 多层级限流中间件
// 优先使用用户限流，如果用户未认证则使用IP限流
func MultiLevelRateLimitMiddleware(ipRate rate.Limit, ipBurst int, userRate rate.Limit, userBurst int) gin.HandlerFunc {
	limiter := NewMultiLevelRateLimiter(ipRate, ipBurst, userRate, userBurst, 5)

	return func(c *gin.Context) {
		// 尝试从上下文获取用户ID
		var userID string
		var isUser bool

		adminID, hasAdminIdentity := c.Get("admin_id")
		agentID, hasAgentIdentity := c.Get("agent_id")
		if hasAdminIdentity && hasAgentIdentity {
			c.JSON(http.StatusForbidden, gin.H{
				"error":   "认证身份冲突",
				"message": "Conflicting authenticated principals",
			})
			c.Abort()
			return
		}

		// 检查管理员
		if hasAdminIdentity {
			userID = fmt.Sprintf("admin:%v", adminID)
			isUser = true
		}

		// 仅有代理商身份时使用代理商限流桶。
		if hasAgentIdentity {
			userID = fmt.Sprintf("agent:%v", agentID)
			isUser = true
		}

		// 如果没有用户ID，使用IP限流
		if !isUser {
			ip := kit.NormalizeClientSource(c.ClientIP())
			userID = fmt.Sprintf("ip:%s", ip)
		}

		// 检查是否允许请求
		allowed := limiter.Allow(userID, isUser)
		if !allowed {
			c.JSON(http.StatusTooManyRequests, gin.H{
				"error":   "请求过于频繁，请稍后再试",
				"message": "Rate limit exceeded",
			})
			c.Abort()
			return
		}

		c.Next()
	}
}

// Allow 检查是否允许请求
func (mrl *MultiLevelRateLimiter) Allow(key string, isUser bool) bool {
	mrl.mu.Lock()
	now := time.Now()
	mrl.cleanupExpiredLocked(now, false)

	var limiter *rate.Limiter
	var limiters map[string]*LimiterInfo

	if isUser {
		limiters = mrl.userLimiters
	} else {
		limiters = mrl.ipLimiters
	}

	// 获取或创建限流器
	info, exists := limiters[key]
	if !exists {
		if len(mrl.ipLimiters)+len(mrl.userLimiters) >= mrl.maxEntries {
			mrl.cleanupExpiredLocked(now, true)
			if len(mrl.ipLimiters)+len(mrl.userLimiters) >= mrl.maxEntries {
				mrl.mu.Unlock()
				return false
			}
		}
		if isUser {
			limiter = rate.NewLimiter(mrl.userRate, mrl.userBurst)
		} else {
			limiter = rate.NewLimiter(mrl.ipRate, mrl.ipBurst)
		}
		info = &LimiterInfo{
			Limiter:  limiter,
			LastUsed: now,
		}
		limiters[key] = info
	} else {
		limiter = info.Limiter
		info.LastUsed = now
	}

	// 检查是否允许请求
	allowed := limiter.Allow()

	if allowed {
		info.ConsecutiveRejections = 0
		mrl.mu.Unlock()
		return true
	}

	info.ConsecutiveRejections++
	shouldAlert := mrl.alertEnabled && mrl.alertThreshold > 0 && info.ConsecutiveRejections == mrl.alertThreshold
	mrl.mu.Unlock()
	if shouldAlert {
		mrl.logRateLimitAlert(key, isUser)
	}

	return false
}

func (mrl *MultiLevelRateLimiter) cleanupExpiredLocked(now time.Time, force bool) {
	if !force && now.Sub(mrl.lastCleanup) < multiLevelLimiterCleanupInterval {
		return
	}

	entryTTL := mrl.entryTTL
	if entryTTL <= 0 {
		entryTTL = multiLevelLimiterEntryTTL
	}
	cutoff := now.Add(-entryTTL)
	for key, info := range mrl.ipLimiters {
		if !info.LastUsed.After(cutoff) {
			delete(mrl.ipLimiters, key)
		}
	}
	for key, info := range mrl.userLimiters {
		if !info.LastUsed.After(cutoff) {
			delete(mrl.userLimiters, key)
		}
	}
	mrl.lastCleanup = now
}

// logRateLimitAlert 记录限流告警
func (mrl *MultiLevelRateLimiter) logRateLimitAlert(key string, isUser bool) {
	label := "ip"
	field := alert.Field{Key: "ip", Value: key}
	if isUser {
		label = "user"
		field = alert.Field{Key: "user_id", Value: key}
	}
	alert.SendEvent("system.rate_limited", alert.LevelWarning,
		"rate_limited:"+label+":"+key,
		"触发限流阈值",
		"请求被限流，请检查是否有异常流量",
		field,
		alert.Field{Key: "type", Value: label},
	)
	kit.Logger.Warn("请求被限流",
		zap.String(label+"_id", key),
		zap.String("type", label),
		zap.Time("time", time.Now()))
}

// routeRateLimitScope returns a stable per-route scope key so distinct endpoints with
// identical (interval, burst) limits do not share a single counter bucket.
func routeRateLimitScope(c *gin.Context) string {
	if c == nil {
		return ""
	}
	path := c.FullPath()
	if path == "" && c.Request != nil && c.Request.URL != nil {
		path = c.Request.URL.Path
	}
	method := ""
	if c.Request != nil {
		method = c.Request.Method
	}
	if method == "" {
		return path
	}
	if path == "" {
		return method
	}
	return method + ":" + path
}

// RateLimitMiddleware 限流中间件（基于IP地址，已废弃）
// 建议使用 MultiLevelRateLimitMiddleware
func RateLimitMiddleware(r rate.Limit, b int) gin.HandlerFunc {
	limiter := NewRateLimiter(r, b)

	return func(c *gin.Context) {
		source := kit.NormalizeClientSource(c.ClientIP())
		scope := routeRateLimitScope(c)
		key := fmt.Sprintf("ip:%s", source)
		if scope != "" {
			key = fmt.Sprintf("scope:%s:ip:%s", scope, source)
		}

		// 获取限流器
		l := limiter.GetLimiter(key)

		// 检查是否允许请求
		if !l.Allow() {
			c.JSON(http.StatusTooManyRequests, gin.H{
				"error":   "请求过于频繁，请稍后再试",
				"message": "Rate limit exceeded",
			})
			c.Abort()
			return
		}

		c.Next()
	}
}

// GlobalRateLimitMiddleware 基于全局限流器的限流中间件
// 优先复用 kit.CurrentRateLimiter，以便统一使用 Redis/内存双模式
func GlobalRateLimitMiddleware(interval time.Duration, burst int) gin.HandlerFunc {
	return globalRateLimitMiddleware(func(*gin.Context) (time.Duration, int) {
		return interval, burst
	}, nil, kit.RateLimitedWithMessage)
}

// GlobalRateLimitMiddlewareWithHTTPStatus uses the global limiter but returns HTTP 429 when it rejects a request.
func GlobalRateLimitMiddlewareWithHTTPStatus(interval time.Duration, burst int) gin.HandlerFunc {
	return globalRateLimitMiddleware(func(*gin.Context) (time.Duration, int) {
		return interval, burst
	}, nil, kit.RateLimitedWithHTTPStatus)
}

// GlobalRateLimitMiddlewareWithKeyResolver applies a request-specific rate limit
// with a caller-selected bucket key.
func GlobalRateLimitMiddlewareWithKeyResolver(resolve func(*gin.Context) (time.Duration, int), resolveKey func(*gin.Context) string) gin.HandlerFunc {
	return globalRateLimitMiddleware(resolve, resolveKey, kit.RateLimitedWithMessage)
}

// GlobalRateLimitMiddlewareWithKeyResolverAndHTTPStatus applies a custom-key
// rate limit and returns HTTP 429 when the request is rejected.
func GlobalRateLimitMiddlewareWithKeyResolverAndHTTPStatus(resolve func(*gin.Context) (time.Duration, int), resolveKey func(*gin.Context) string) gin.HandlerFunc {
	return globalRateLimitMiddleware(resolve, resolveKey, kit.RateLimitedWithHTTPStatus)
}

// GlobalRateLimitMiddlewareWithRejection applies a custom-key rate limit and lets reject answer
// the requests it turns away, for surfaces with an error shape of their own.
func GlobalRateLimitMiddlewareWithRejection(resolve func(*gin.Context) (time.Duration, int), resolveKey func(*gin.Context) string, reject func(*gin.Context, string)) gin.HandlerFunc {
	return globalRateLimitMiddleware(resolve, resolveKey, reject)
}

func globalRateLimitMiddleware(resolve func(*gin.Context) (time.Duration, int), resolveKey func(*gin.Context) string, reject func(*gin.Context, string)) gin.HandlerFunc {
	return func(c *gin.Context) {
		interval, burst := resolve(c)
		// 路由显式声明不限流（参数无效）时放行
		if interval <= 0 || burst <= 0 {
			c.Next()
			return
		}

		// 限流器未初始化属于异常状态，fail-closed 拒绝，避免限流被绕过
		limiter := kit.CurrentRateLimiter()
		if limiter == nil {
			kit.Logger.Error("全局限流器未初始化，拒绝请求",
				zap.String("path", c.FullPath()),
				zap.String("ip", c.ClientIP()))
			reject(c, "限流服务未就绪")
			c.Abort()
			return
		}

		var (
			scope   string
			key     string
			allowed bool
			err     error
		)
		if resolveKey != nil {
			key = resolveKey(c)
			allowed, err = limiter.AllowWithLimit(c.Request.Context(), key, interval, burst)
		} else {
			scope = routeRateLimitScope(c)
			key = kit.NormalizeClientSource(c.ClientIP())
			allowed, err = limiter.AllowWithScopedLimit(c.Request.Context(), scope, key, interval, burst)
		}
		if err != nil {
			kit.Logger.Error("全局限流检查失败",
				zap.String("path", c.FullPath()),
				zap.String("ip", c.ClientIP()),
				zap.String("rate_limit_key", key),
				zap.Error(err))
			reject(c, "限流检查失败")
			c.Abort()
			return
		}

		if !allowed {
			ip := c.ClientIP()
			alertKey := "rate_limited:global:" + key
			if scope != "" {
				alertKey = "rate_limited:global:" + scope + ":" + key
			}
			alert.SendEvent("system.rate_limited", alert.LevelWarning,
				alertKey,
				"触发限流阈值",
				"全局限流器触发，请求被拒绝",
				alert.Field{Key: "ip", Value: ip},
				alert.Field{Key: "path", Value: c.FullPath()},
				alert.Field{Key: "rate_limit_key", Value: key},
			)
			reject(c, kit.GetErrorMessage(kit.CodeRateLimited))
			c.Abort()
			return
		}

		c.Next()
	}
}

// 预定义的限流器
var (
	// 登录限流：每分钟5次，突发10次
	LoginRateLimiter = NewRateLimiter(rate.Every(12*time.Second), 10)

	// API限流：每秒100次，突发200次
	APIRateLimiter = NewRateLimiter(rate.Every(10*time.Millisecond), 200)

	// 客户端API限流：每秒10次，突发20次
	ClientAPIRateLimiter = NewRateLimiter(rate.Every(100*time.Millisecond), 20)
)
