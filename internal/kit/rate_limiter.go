package kit

import (
	"context"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	// MaxBuckets 限流器最大桶数量
	MaxBuckets = 100000
	// MaxWindows 滑动窗口最大数量
	MaxWindows = 100000
	// MaxCustomLimiters 自定义限流器最大数量
	MaxCustomLimiters = 1000
)

var redisTokenBucketAllowScript = redis.NewScript(`
local key = KEYS[1]
local now = tonumber(ARGV[1])
local capacity = tonumber(ARGV[2])
local rate = tonumber(ARGV[3])
local ttl = tonumber(ARGV[4])

local state = redis.call('HMGET', key, 'tokens', 'last_refill')
local tokens = tonumber(state[1])
local lastRefill = tonumber(state[2])

if tokens == nil then
	tokens = capacity
end

if lastRefill == nil then
	lastRefill = now
end

local elapsed = math.max(0, now - lastRefill) / 1000000000
tokens = math.min(capacity, tokens + (elapsed * rate))

local allowed = 0
if tokens >= 1 then
	tokens = tokens - 1
	allowed = 1
end

redis.call('HMSET', key, 'tokens', tostring(tokens), 'last_refill', tostring(now))
redis.call('PEXPIRE', key, ttl)

return allowed
`)

var (
	rateLimiterRedisClient *redis.Client
	rateLimiterRedisMu     sync.RWMutex
)

// RateLimiter 限流器接口
type RateLimiter interface {
	// Allow 检查是否允许请求
	Allow(ctx context.Context, key string) (bool, error)
	// Reset 重置限流器
	Reset(ctx context.Context, key string) error
}

// FallbackRateLimiter Redis 不可用或执行失败时回退到内存限流
type FallbackRateLimiter struct {
	primary   RateLimiter
	secondary RateLimiter
}

func (f *FallbackRateLimiter) Allow(ctx context.Context, key string) (bool, error) {
	var firstErr error

	if f.primary != nil {
		allowed, err := f.primary.Allow(ctx, key)
		if err == nil {
			return allowed, nil
		}
		firstErr = err
	}

	if f.secondary != nil {
		allowed, err := f.secondary.Allow(ctx, key)
		if err == nil {
			return allowed, nil
		}
		if firstErr == nil {
			firstErr = err
		}
	}

	if firstErr != nil {
		return false, firstErr
	}

	return true, nil
}

func (f *FallbackRateLimiter) Reset(ctx context.Context, key string) error {
	var firstErr error
	var succeeded bool

	if f.primary != nil {
		if err := f.primary.Reset(ctx, key); err != nil {
			firstErr = err
		} else {
			succeeded = true
		}
	}

	if f.secondary != nil {
		if err := f.secondary.Reset(ctx, key); err != nil {
			if firstErr == nil {
				firstErr = err
			}
		} else {
			succeeded = true
		}
	}

	if succeeded || (f.primary == nil && f.secondary == nil) {
		return nil
	}

	return firstErr
}

// RedisTokenBucketLimiter 使用 Redis 存储令牌桶状态
type RedisTokenBucketLimiter struct {
	client   *redis.Client
	capacity int64
	rate     float64
	prefix   string
}

func NewRedisTokenBucketLimiter(client *redis.Client, capacity int64, rate float64, prefix string) *RedisTokenBucketLimiter {
	return &RedisTokenBucketLimiter{
		client:   client,
		capacity: capacity,
		rate:     rate,
		prefix:   prefix,
	}
}

func (r *RedisTokenBucketLimiter) Allow(ctx context.Context, key string) (bool, error) {
	if r == nil || r.client == nil {
		return false, fmt.Errorf("redis rate limiter unavailable")
	}

	result, err := redisTokenBucketAllowScript.Run(
		ctx,
		r.client,
		[]string{r.redisKey(key)},
		time.Now().UnixNano(),
		r.capacity,
		r.rate,
		calculateTokenBucketTTL(r.capacity, r.rate).Milliseconds(),
	).Int()
	if err != nil {
		return false, err
	}

	return result == 1, nil
}

func (r *RedisTokenBucketLimiter) Reset(ctx context.Context, key string) error {
	if r == nil || r.client == nil {
		return fmt.Errorf("redis rate limiter unavailable")
	}

	return r.client.Del(ctx, r.redisKey(key)).Err()
}

func (r *RedisTokenBucketLimiter) redisKey(key string) string {
	if r.prefix == "" {
		return fmt.Sprintf("ratelimit:tb:%s", key)
	}
	return fmt.Sprintf("%s:%s", r.prefix, key)
}

// SetRateLimiterRedisClient 设置限流器使用的 Redis 客户端
func SetRateLimiterRedisClient(client *redis.Client, enabled bool) {
	rateLimiterRedisMu.Lock()
	defer rateLimiterRedisMu.Unlock()

	if enabled && client != nil {
		rateLimiterRedisClient = client
		return
	}

	rateLimiterRedisClient = nil
}

func getRateLimiterRedisClient() *redis.Client {
	rateLimiterRedisMu.RLock()
	defer rateLimiterRedisMu.RUnlock()
	return rateLimiterRedisClient
}

func calculateTokenBucketTTL(capacity int64, rate float64) time.Duration {
	if capacity <= 0 {
		return 5 * time.Minute
	}
	if rate <= 0 {
		return time.Hour
	}

	refillSeconds := float64(capacity) / rate
	ttl := time.Duration(math.Ceil(refillSeconds*1000)) * time.Millisecond * 2
	if ttl < 5*time.Minute {
		return 5 * time.Minute
	}
	if ttl > 24*time.Hour {
		return 24 * time.Hour
	}
	return ttl
}

func newTokenBucketRateLimiter(capacity int64, rate float64, prefix string) RateLimiter {
	memoryLimiter := NewTokenBucketLimiter(capacity, rate)
	redisClient := getRateLimiterRedisClient()
	if redisClient == nil {
		return memoryLimiter
	}

	return &FallbackRateLimiter{
		primary:   NewRedisTokenBucketLimiter(redisClient, capacity, rate, prefix),
		secondary: memoryLimiter,
	}
}

// TokenBucketLimiter 令牌桶限流器
type TokenBucketLimiter struct {
	capacity    int64   // 桶容量
	rate        float64 // 令牌生成速率（令牌/秒）
	buckets     map[string]*tokenBucket
	mu          sync.RWMutex
	cleanupTime time.Time
	maxBuckets  int // 最大桶数量
}

type tokenBucket struct {
	capacity   int64
	tokens     float64
	rate       float64
	lastRefill time.Time
	mu         sync.Mutex
}

// NewTokenBucketLimiter 创建令牌桶限流器
func NewTokenBucketLimiter(capacity int64, rate float64) *TokenBucketLimiter {
	limiter := &TokenBucketLimiter{
		capacity:    capacity,
		rate:        rate,
		buckets:     make(map[string]*tokenBucket),
		cleanupTime: time.Now(),
		maxBuckets:  MaxBuckets,
	}
	// 启动定期清理过期桶的协程
	go limiter.cleanup()
	return limiter
}

// NewTokenBucketLimiterWithMax 创建令牌桶限流器（带自定义最大容量）
func NewTokenBucketLimiterWithMax(capacity int64, rate float64, maxBuckets int) *TokenBucketLimiter {
	if maxBuckets <= 0 {
		maxBuckets = MaxBuckets
	}
	limiter := &TokenBucketLimiter{
		capacity:    capacity,
		rate:        rate,
		buckets:     make(map[string]*tokenBucket),
		cleanupTime: time.Now(),
		maxBuckets:  maxBuckets,
	}
	// 启动定期清理过期桶的协程
	go limiter.cleanup()
	return limiter
}

// Allow 检查是否允许请求
func (t *TokenBucketLimiter) Allow(ctx context.Context, key string) (bool, error) {
	bucket := t.getOrCreateBucket(key)

	bucket.mu.Lock()
	defer bucket.mu.Unlock()

	// 补充令牌
	now := time.Now()
	elapsed := now.Sub(bucket.lastRefill).Seconds()
	if elapsed > 0 {
		tokensToAdd := elapsed * bucket.rate
		bucket.tokens += tokensToAdd
		if bucket.tokens > float64(bucket.capacity) {
			bucket.tokens = float64(bucket.capacity)
		}
		bucket.lastRefill = now
	}

	// 检查是否有足够的令牌
	if bucket.tokens >= 1 {
		bucket.tokens -= 1
		return true, nil
	}

	return false, nil
}

// Reset 重置限流器
func (t *TokenBucketLimiter) Reset(ctx context.Context, key string) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	delete(t.buckets, key)
	return nil
}

// getOrCreateBucket 获取或创建令牌桶
func (t *TokenBucketLimiter) getOrCreateBucket(key string) *tokenBucket {
	t.mu.RLock()
	bucket, exists := t.buckets[key]
	t.mu.RUnlock()

	if exists {
		return bucket
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	// 双重检查
	if bucket, exists := t.buckets[key]; exists {
		return bucket
	}

	// 检查是否超过最大容量
	if len(t.buckets) >= t.maxBuckets {
		// 触发强制清理
		t.cleanupLocked()
		// 如果清理后仍然超过容量，拒绝创建新桶
		if len(t.buckets) >= t.maxBuckets {
			// 返回一个共享的默认桶（拒绝策略）
			return &tokenBucket{
				capacity:   t.capacity,
				tokens:     0, // 没有令牌，请求将被拒绝
				rate:       t.rate,
				lastRefill: time.Now(),
			}
		}
	}

	bucket = &tokenBucket{
		capacity:   t.capacity,
		tokens:     float64(t.capacity),
		rate:       t.rate,
		lastRefill: time.Now(),
	}
	t.buckets[key] = bucket
	return bucket
}

// cleanupLocked 清理过期的令牌桶（需要持有锁）
func (t *TokenBucketLimiter) cleanupLocked() {
	now := time.Now()
	// 清理超过30分钟未使用的桶
	for key, bucket := range t.buckets {
		bucket.mu.Lock()
		if now.Sub(bucket.lastRefill) > 30*time.Minute {
			delete(t.buckets, key)
		}
		bucket.mu.Unlock()
	}
}

// cleanup 定期清理过期的令牌桶
func (t *TokenBucketLimiter) cleanup() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		t.mu.Lock()
		now := time.Now()
		// 清理超过1小时未使用的桶
		for key, bucket := range t.buckets {
			bucket.mu.Lock()
			if now.Sub(bucket.lastRefill) > time.Hour {
				delete(t.buckets, key)
			}
			bucket.mu.Unlock()
		}
		t.mu.Unlock()
	}
}

// SlidingWindowLimiter 滑动窗口限流器
type SlidingWindowLimiter struct {
	windowSize  time.Duration // 窗口大小
	maxCount    int64         // 最大请求数
	windows     map[string]*slidingWindow
	mu          sync.RWMutex
	cleanupTime time.Time
	maxWindows  int // 最大窗口数量
}

type slidingWindow struct {
	windowSize time.Duration
	maxCount   int64
	requests   []time.Time
	mu         sync.Mutex
}

// NewSlidingWindowLimiter 创建滑动窗口限流器
func NewSlidingWindowLimiter(windowSize time.Duration, maxCount int64) *SlidingWindowLimiter {
	limiter := &SlidingWindowLimiter{
		windowSize:  windowSize,
		maxCount:    maxCount,
		windows:     make(map[string]*slidingWindow),
		cleanupTime: time.Now(),
		maxWindows:  MaxWindows,
	}
	// 启动定期清理过期窗口的协程
	go limiter.cleanup()
	return limiter
}

// Allow 检查是否允许请求
func (s *SlidingWindowLimiter) Allow(ctx context.Context, key string) (bool, error) {
	window := s.getOrCreateWindow(key)

	window.mu.Lock()
	defer window.mu.Unlock()

	now := time.Now()
	windowStart := now.Add(-s.windowSize)

	// 移除窗口外的请求
	var validRequests []time.Time
	for _, req := range window.requests {
		if req.After(windowStart) {
			validRequests = append(validRequests, req)
		}
	}
	window.requests = validRequests

	// 检查是否超过最大请求数
	if int64(len(window.requests)) >= s.maxCount {
		return false, nil
	}

	// 添加当前请求
	window.requests = append(window.requests, now)
	return true, nil
}

// Reset 重置限流器
func (s *SlidingWindowLimiter) Reset(ctx context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.windows, key)
	return nil
}

// getOrCreateWindow 获取或创建滑动窗口
func (s *SlidingWindowLimiter) getOrCreateWindow(key string) *slidingWindow {
	s.mu.RLock()
	window, exists := s.windows[key]
	s.mu.RUnlock()

	if exists {
		return window
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	// 双重检查
	if window, exists := s.windows[key]; exists {
		return window
	}

	// 检查是否超过最大容量
	if len(s.windows) >= s.maxWindows {
		// 触发强制清理
		s.cleanupLocked()
		// 如果清理后仍然超过容量，拒绝创建新窗口
		if len(s.windows) >= s.maxWindows {
			// 返回一个共享的默认窗口（拒绝策略）
			return &slidingWindow{
				windowSize: s.windowSize,
				maxCount:   s.maxCount,
				requests:   make([]time.Time, s.maxCount), // 满的，请求将被拒绝
			}
		}
	}

	window = &slidingWindow{
		windowSize: s.windowSize,
		maxCount:   s.maxCount,
		requests:   make([]time.Time, 0),
	}
	s.windows[key] = window
	return window
}

// cleanupLocked 清理过期的滑动窗口（需要持有锁）
func (s *SlidingWindowLimiter) cleanupLocked() {
	now := time.Now()
	// 清理超过30分钟未使用的窗口
	for key, window := range s.windows {
		window.mu.Lock()
		if len(window.requests) > 0 && now.Sub(window.requests[len(window.requests)-1]) > 30*time.Minute {
			delete(s.windows, key)
		} else if len(window.requests) == 0 {
			delete(s.windows, key)
		}
		window.mu.Unlock()
	}
}

// cleanup 定期清理过期的滑动窗口
func (s *SlidingWindowLimiter) cleanup() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		s.mu.Lock()
		now := time.Now()
		// 清理超过1小时未使用的窗口
		for key, window := range s.windows {
			window.mu.Lock()
			if len(window.requests) > 0 && now.Sub(window.requests[len(window.requests)-1]) > time.Hour {
				delete(s.windows, key)
			}
			window.mu.Unlock()
		}
		s.mu.Unlock()
	}
}

// RateLimitConfig 限流配置
type RateLimitConfig struct {
	Enabled    bool
	Algorithm  string        // "token_bucket" 或 "sliding_window"
	Capacity   int64         // 令牌桶容量或窗口最大请求数
	Rate       float64       // 令牌生成速率（令牌/秒）
	WindowSize time.Duration // 滑动窗口大小
}

// RateLimitManager 限流管理器
type RateLimitManager struct {
	ipLimiter   RateLimiter
	userLimiter RateLimiter
	config      RateLimitConfig
}

// NewRateLimitManager 创建限流管理器
func NewRateLimitManager(config RateLimitConfig) *RateLimitManager {
	if !config.Enabled {
		return &RateLimitManager{
			config: config,
		}
	}

	var ipLimiter, userLimiter RateLimiter

	switch config.Algorithm {
	case "token_bucket":
		ipLimiter = newTokenBucketRateLimiter(config.Capacity, config.Rate, "ratelimit:tb:ip")
		userLimiter = newTokenBucketRateLimiter(config.Capacity*2, config.Rate*2, "ratelimit:tb:user")
	case "sliding_window":
		ipLimiter = NewSlidingWindowLimiter(config.WindowSize, config.Capacity)
		userLimiter = NewSlidingWindowLimiter(config.WindowSize, config.Capacity*2) // 用户限流更宽松
	default:
		// 默认使用令牌桶
		ipLimiter = newTokenBucketRateLimiter(config.Capacity, config.Rate, "ratelimit:tb:ip")
		userLimiter = newTokenBucketRateLimiter(config.Capacity*2, config.Rate*2, "ratelimit:tb:user")
	}

	return &RateLimitManager{
		ipLimiter:   ipLimiter,
		userLimiter: userLimiter,
		config:      config,
	}
}

// AllowByIP 基于IP限流
func (r *RateLimitManager) AllowByIP(ctx context.Context, ip string) (bool, error) {
	if !r.config.Enabled || r.ipLimiter == nil {
		return true, nil
	}
	return r.ipLimiter.Allow(ctx, fmt.Sprintf("ip:%s", ip))
}

// AllowByUserID 基于用户ID限流
func (r *RateLimitManager) AllowByUserID(ctx context.Context, userID string) (bool, error) {
	if !r.config.Enabled || r.userLimiter == nil {
		return true, nil
	}
	return r.userLimiter.Allow(ctx, fmt.Sprintf("user:%s", userID))
}

// AllowByAppID 基于应用ID限流
func (r *RateLimitManager) AllowByAppID(ctx context.Context, appID string) (bool, error) {
	if !r.config.Enabled || r.ipLimiter == nil {
		return true, nil
	}
	return r.ipLimiter.Allow(ctx, fmt.Sprintf("app:%s", appID))
}

// customLimiters 存储自定义限流配置的限流器
var customLimiters sync.Map
var customLimitersCount int64

// init 初始化时启动清理协程
func init() {
	go cleanupCustomLimiters()
}

// cleanupCustomLimiters 定期清理自定义限流器
func cleanupCustomLimiters() {
	ticker := time.NewTicker(10 * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		// 如果超过最大数量，清理一半
		if customLimitersCount > MaxCustomLimiters/2 {
			customLimiters.Range(func(key, value interface{}) bool {
				customLimiters.Delete(key)
				customLimitersCount--
				return customLimitersCount > MaxCustomLimiters/4 // 保留1/4
			})
		}
	}
}

// AllowWithLimit 使用自定义限流参数（基于IP）
// rate: 每N秒允许1次请求
// burst: 突发容量
func (r *RateLimitManager) AllowWithLimit(ctx context.Context, ip string, rate time.Duration, burst int) (bool, error) {
	if !r.config.Enabled {
		return true, nil
	}

	// 生成限流器键
	limitKey := fmt.Sprintf("custom:%d:%d", rate.Milliseconds(), burst)
	ipKey := fmt.Sprintf("ip:%s", ip)

	// 获取或创建限流器
	value, loaded := customLimiters.Load(limitKey)
	if !loaded {
		// 检查是否超过最大数量
		if customLimitersCount >= MaxCustomLimiters {
			// 使用默认限流器
			return r.AllowByIP(ctx, ip)
		}

		ratePerSecond := 1.0 / rate.Seconds()
		newLimiter := newTokenBucketRateLimiter(int64(burst), ratePerSecond, fmt.Sprintf("ratelimit:tb:%s", limitKey))
		var actualLoaded bool
		value, actualLoaded = customLimiters.LoadOrStore(limitKey, newLimiter)
		if !actualLoaded {
			customLimitersCount++
		}
	}

	limiter := value.(RateLimiter)
	return limiter.Allow(ctx, ipKey)
}

// ResetIP 重置IP限流
func (r *RateLimitManager) ResetIP(ctx context.Context, ip string) error {
	if r.ipLimiter == nil {
		return nil
	}
	return r.ipLimiter.Reset(ctx, fmt.Sprintf("ip:%s", ip))
}

// ResetUserID 重置用户ID限流
func (r *RateLimitManager) ResetUserID(ctx context.Context, userID string) error {
	if r.userLimiter == nil {
		return nil
	}
	return r.userLimiter.Reset(ctx, fmt.Sprintf("user:%s", userID))
}

// ResetAppID 重置应用ID限流
func (r *RateLimitManager) ResetAppID(ctx context.Context, appID string) error {
	if r.ipLimiter == nil {
		return nil
	}
	return r.ipLimiter.Reset(ctx, fmt.Sprintf("app:%s", appID))
}

// 全局限流管理器
var GlobalRateLimiter *RateLimitManager

// InitRateLimiter 初始化限流器
func InitRateLimiter(enabled bool, algorithm string, capacity int64, rate float64, windowSize time.Duration) {
	config := RateLimitConfig{
		Enabled:    enabled,
		Algorithm:  algorithm,
		Capacity:   capacity,
		Rate:       rate,
		WindowSize: windowSize,
	}
	GlobalRateLimiter = NewRateLimitManager(config)
}

// NewDisabledRateLimiter 返回一个显式关闭限流的 RateLimitManager。
// 限流检查（AllowWithLimit/AllowByIP）对它一律放行。
// 用于测试或显式声明“本路由/本部署不限流”的场景；
// 与 GlobalRateLimiter==nil（未初始化，应 fail-closed）区分开。
func NewDisabledRateLimiter() *RateLimitManager {
	return NewRateLimitManager(RateLimitConfig{Enabled: false})
}
