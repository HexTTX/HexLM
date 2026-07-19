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

// RateLimiter 限流器
type RateLimiter struct {
	limiters map[string]*rate.Limiter
	mu       sync.RWMutex
	r        rate.Limit
	b        int
}

// LimiterInfo 限流器信息
type LimiterInfo struct {
	Limiter  *rate.Limiter
	LastUsed time.Time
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

		// 检查管理员
		if adminID, exists := c.Get("admin_id"); exists {
			userID = fmt.Sprintf("admin:%v", adminID)
			isUser = true
		}

		// 检查代理商
		if agentID, exists := c.Get("agent_id"); exists {
			userID = fmt.Sprintf("agent:%v", agentID)
			isUser = true
		}

		// 如果没有用户ID，使用IP限流
		if !isUser {
			ip := c.ClientIP()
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
	defer mrl.mu.Unlock()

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
		if isUser {
			limiter = rate.NewLimiter(mrl.userRate, mrl.userBurst)
		} else {
			limiter = rate.NewLimiter(mrl.ipRate, mrl.ipBurst)
		}
		info = &LimiterInfo{
			Limiter:  limiter,
			LastUsed: time.Now(),
		}
		limiters[key] = info
	} else {
		limiter = info.Limiter
		info.LastUsed = time.Now()
	}

	// 检查是否允许请求
	allowed := limiter.Allow()

	// 如果被限流，记录告警
	if !allowed && mrl.alertEnabled {
		mrl.logRateLimitAlert(key, isUser)
	}

	return allowed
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

// CleanupExpiredLimiters 清理过期的限流器
func (mrl *MultiLevelRateLimiter) CleanupExpiredLimiters() {
	mrl.mu.Lock()
	defer mrl.mu.Unlock()

	now := time.Now()
	expiryTime := 10 * time.Minute // 10分钟未使用则清理

	// 清理IP限流器
	for key, info := range mrl.ipLimiters {
		if now.Sub(info.LastUsed) > expiryTime {
			delete(mrl.ipLimiters, key)
		}
	}

	// 清理用户限流器
	for key, info := range mrl.userLimiters {
		if now.Sub(info.LastUsed) > expiryTime {
			delete(mrl.userLimiters, key)
		}
	}
}

// StartCleanupTask 启动清理任务
func (mrl *MultiLevelRateLimiter) StartCleanupTask() {
	go func() {
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()

		for range ticker.C {
			mrl.CleanupExpiredLimiters()
		}
	}()
}

// RateLimitMiddleware 限流中间件（基于IP地址，已废弃）
// 建议使用 MultiLevelRateLimitMiddleware
func RateLimitMiddleware(r rate.Limit, b int) gin.HandlerFunc {
	limiter := NewRateLimiter(r, b)

	return func(c *gin.Context) {
		// 获取客户端IP
		ip := c.ClientIP()
		key := fmt.Sprintf("ip:%s", ip)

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
// 优先复用 kit.GlobalRateLimiter，以便统一使用 Redis/内存双模式
func GlobalRateLimitMiddleware(interval time.Duration, burst int) gin.HandlerFunc {
	return GlobalRateLimitMiddlewareWithResolver(func(*gin.Context) (time.Duration, int) {
		return interval, burst
	})
}

// GlobalRateLimitMiddlewareWithHTTPStatus uses the global limiter but returns HTTP 429 when it rejects a request.
func GlobalRateLimitMiddlewareWithHTTPStatus(interval time.Duration, burst int) gin.HandlerFunc {
	return globalRateLimitMiddleware(func(*gin.Context) (time.Duration, int) {
		return interval, burst
	}, kit.RateLimitedWithHTTPStatus)
}

// GlobalRateLimitMiddlewareWithResolver applies a request-specific rate limit
// while preserving the global limiter's fail-closed behavior.
func GlobalRateLimitMiddlewareWithResolver(resolve func(*gin.Context) (time.Duration, int)) gin.HandlerFunc {
	return globalRateLimitMiddleware(resolve, kit.RateLimitedWithMessage)
}

func globalRateLimitMiddleware(resolve func(*gin.Context) (time.Duration, int), reject func(*gin.Context, string)) gin.HandlerFunc {
	return func(c *gin.Context) {
		interval, burst := resolve(c)
		// 路由显式声明不限流（参数无效）时放行
		if interval <= 0 || burst <= 0 {
			c.Next()
			return
		}

		// 限流器未初始化属于异常状态，fail-closed 拒绝，避免限流被绕过
		if kit.GlobalRateLimiter == nil {
			kit.Logger.Error("全局限流器未初始化，拒绝请求",
				zap.String("path", c.FullPath()),
				zap.String("ip", c.ClientIP()))
			reject(c, "限流服务未就绪")
			c.Abort()
			return
		}

		allowed, err := kit.GlobalRateLimiter.AllowWithLimit(c.Request.Context(), c.ClientIP(), interval, burst)
		if err != nil {
			kit.Logger.Error("全局限流检查失败",
				zap.String("path", c.FullPath()),
				zap.String("ip", c.ClientIP()),
				zap.Error(err))
			reject(c, "限流检查失败")
			c.Abort()
			return
		}

		if !allowed {
			ip := c.ClientIP()
			alertKey := "rate_limited:global:" + ip
			if userID, exists := c.Get("user_id"); exists {
				if id, ok := userID.(string); ok {
					alertKey = "rate_limited:global:user:" + id
				}
			}
			alert.SendEvent("system.rate_limited", alert.LevelWarning,
				alertKey,
				"触发限流阈值",
				"全局限流器触发，请求被拒绝",
				alert.Field{Key: "ip", Value: ip},
				alert.Field{Key: "path", Value: c.FullPath()},
			)
			reject(c, kit.GetErrorMessage(kit.CodeRateLimited))
			c.Abort()
			return
		}

		c.Next()
	}
}

// UserRateLimitMiddleware 基于用户的限流中间件（已废弃）
// 需要认证中间件支持
// 建议使用 MultiLevelRateLimitMiddleware
func UserRateLimitMiddleware(r rate.Limit, b int) gin.HandlerFunc {
	limiter := NewRateLimiter(r, b)

	return func(c *gin.Context) {
		// 从上下文获取用户ID（需要认证中间件设置）
		userID, exists := c.Get("user_id")
		if !exists {
			// 如果没有用户ID，使用IP限流
			ip := c.ClientIP()
			userID = fmt.Sprintf("ip:%s", ip)
		}

		key := fmt.Sprintf("user:%v", userID)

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

// CleanupExpiredLimiters 清理过期的限流器（定期调用）
func (rl *RateLimiter) CleanupExpiredLimiters() {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	// 简单实现：清空所有限流器
	// 更好的实现是记录每个限流器的最后使用时间，定期清理
	// 这里为了简单，每5分钟清空一次
	rl.limiters = make(map[string]*rate.Limiter)
}

// StartCleanupTask 启动清理任务
func (rl *RateLimiter) StartCleanupTask() {
	go func() {
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()

		for range ticker.C {
			rl.CleanupExpiredLimiters()
		}
	}()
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
