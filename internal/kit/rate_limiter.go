/******************************************************************************
 *  File: internal/kit/rate_limiter.go
 *  Description: Shared utilities for rate, providing RateLimiter and related types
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

package kit

import (
	"context"
	"fmt"
	"hash/fnv"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/shirou/gopsutil/v3/mem"
)

const (
	// MaxBuckets 限流器最大桶数量
	MaxBuckets = 100000
	// MaxWindows 滑动窗口最大数量
	MaxWindows = 100000
	// MaxCustomLimiters 自定义限流器最大数量
	MaxCustomLimiters = 1000

	defaultRateLimiterMemoryEntryTTL = 5 * time.Minute
	defaultRateLimiterMemoryShards   = 32
	minRateLimiterMemoryEntries      = 1024
	maxRateLimiterMemoryEntries      = 65536
	fallbackRateLimiterMemoryBytes   = uint64(1 << 30)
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

var redisTokenBucketRefundScript = redis.NewScript(`
local key = KEYS[1]
local now = tonumber(ARGV[1])
local capacity = tonumber(ARGV[2])
local rate = tonumber(ARGV[3])
local ttl = tonumber(ARGV[4])

local state = redis.call('HMGET', key, 'tokens', 'last_refill')
local tokens = tonumber(state[1])
local lastRefill = tonumber(state[2])

if tokens == nil or lastRefill == nil then
	return 0
end

local elapsed = math.max(0, now - lastRefill) / 1000000000
tokens = math.min(capacity, tokens + (elapsed * rate) + 1)

redis.call('HMSET', key, 'tokens', tostring(tokens), 'last_refill', tostring(now))
redis.call('PEXPIRE', key, ttl)

return 1
`)

// RateLimiter 限流器接口
type RateLimiter interface {
	// Allow 检查是否允许请求
	Allow(ctx context.Context, key string) (bool, error)
	// Reset 重置限流器
	Reset(ctx context.Context, key string) error
}

// tokenRefunder returns a single previously reserved token when a multi-window batch rolls back,
// avoiding Reset which would restore the entire burst allowance.
type tokenRefunder interface {
	Refund(ctx context.Context, key string) error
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

func (r *RedisTokenBucketLimiter) Refund(ctx context.Context, key string) error {
	if r == nil || r.client == nil {
		return fmt.Errorf("redis rate limiter unavailable")
	}

	return redisTokenBucketRefundScript.Run(
		ctx,
		r.client,
		[]string{r.redisKey(key)},
		time.Now().UnixNano(),
		r.capacity,
		r.rate,
		calculateTokenBucketTTL(r.capacity, r.rate).Milliseconds(),
	).Err()
}

func (r *RedisTokenBucketLimiter) redisKey(key string) string {
	if r.prefix == "" {
		return rateLimitKeyPrefix + key
	}
	return fmt.Sprintf("%s:%s", r.prefix, key)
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

// rateLimitKeyPrefix starts the keys of token buckets kept in Redis.
const rateLimitKeyPrefix = SharedKeyPrefix + "rl:"

func newTokenBucketRateLimiter(capacity int64, rate float64, prefix string) RateLimiter {
	if capacity <= 0 || rate <= 0 || math.IsNaN(rate) || math.IsInf(rate, 0) {
		return unavailableRateLimiter{}
	}
	return &sharedRateLimiter{capacity: capacity, rate: rate, prefix: prefix, memory: NewTokenBucketLimiter(capacity, rate)}
}

// sharedRateLimiter keeps its buckets wherever the shared backend says: Redis while it serves,
// memory without it, and refuses while the breaker is open rather than counting per instance.
type sharedRateLimiter struct {
	capacity int64
	rate     float64
	prefix   string
	memory   RateLimiter
}

func (s *sharedRateLimiter) Allow(ctx context.Context, key string) (bool, error) {
	backend := Shared()
	client, err := backend.Client()
	if err != nil {
		return false, err
	}
	if client == nil {
		return s.memory.Allow(ctx, key)
	}
	allowed, err := NewRedisTokenBucketLimiter(client, s.capacity, s.rate, s.prefix).Allow(ctx, key)
	if err = backend.Report(err); err != nil {
		return false, err
	}
	return allowed, nil
}

func (s *sharedRateLimiter) Reset(ctx context.Context, key string) error {
	backend := Shared()
	client, err := backend.Client()
	if err != nil {
		return err
	}
	if client == nil {
		return s.memory.Reset(ctx, key)
	}
	return backend.Report(NewRedisTokenBucketLimiter(client, s.capacity, s.rate, s.prefix).Reset(ctx, key))
}

func (s *sharedRateLimiter) Refund(ctx context.Context, key string) error {
	backend := Shared()
	client, err := backend.Client()
	if err != nil {
		return err
	}
	if client == nil {
		if refunder, ok := s.memory.(tokenRefunder); ok {
			return refunder.Refund(ctx, key)
		}
		return s.memory.Reset(ctx, key)
	}
	return backend.Report(NewRedisTokenBucketLimiter(client, s.capacity, s.rate, s.prefix).Refund(ctx, key))
}

type unavailableRateLimiter struct{}

func (unavailableRateLimiter) Allow(context.Context, string) (bool, error) {
	return false, fmt.Errorf("redis rate limiter unavailable")
}

func (unavailableRateLimiter) Reset(context.Context, string) error {
	return fmt.Errorf("redis rate limiter unavailable")
}

// rateLimiterMemorySettings controls the shared in-memory fallback state.
// MaxEntries <= 0 enables automatic sizing from the process memory limit.
type rateLimiterMemorySettings struct {
	MaxEntries          int
	EntryTTL            time.Duration
	Shards              int
	DetectedMemoryBytes uint64
}

type tokenBucketShard struct {
	mu      sync.RWMutex
	buckets map[string]*tokenBucket
}

// tokenBucketStore bounds all token-bucket state across rate-limit rules.
// It is deliberately shared: a proxy-IP attack cannot fill one map per rule.
type tokenBucketStore struct {
	shards           []tokenBucketShard
	maxEntries       int64
	entryTTL         time.Duration
	entryCount       atomic.Int64
	nextCleanupShard atomic.Uint64
}

var (
	globalTokenBucketStore atomic.Pointer[tokenBucketStore]
	tokenBucketScope       atomic.Uint64
)

func deriveRateLimiterMemoryEntries(memoryBytes uint64, configuredMax int) int {
	if configuredMax > 0 {
		return configuredMax
	}
	if memoryBytes == 0 {
		memoryBytes = fallbackRateLimiterMemoryBytes
	}
	entries := int(memoryBytes / (128 * 1024))
	if entries < minRateLimiterMemoryEntries {
		return minRateLimiterMemoryEntries
	}
	if entries > maxRateLimiterMemoryEntries {
		return maxRateLimiterMemoryEntries
	}
	return entries
}

// ConfigureRateLimiterMemoryStore applies the deployment memory policy before
// rate limiters are initialized and returns the effective settings.
func ConfigureRateLimiterMemoryStore(configuredMax, ttlSeconds, shards int) rateLimiterMemorySettings {
	if ttlSeconds <= 0 {
		ttlSeconds = int(defaultRateLimiterMemoryEntryTTL / time.Second)
	}
	if shards <= 0 {
		shards = defaultRateLimiterMemoryShards
	}
	detectedMemoryBytes := detectRateLimiterMemoryLimit()
	settings := rateLimiterMemorySettings{
		MaxEntries:          deriveRateLimiterMemoryEntries(detectedMemoryBytes, configuredMax),
		EntryTTL:            time.Duration(ttlSeconds) * time.Second,
		Shards:              shards,
		DetectedMemoryBytes: detectedMemoryBytes,
	}
	globalTokenBucketStore.Store(newTokenBucketStore(settings, true))
	return settings
}

func defaultTokenBucketStore() *tokenBucketStore {
	if store := globalTokenBucketStore.Load(); store != nil {
		return store
	}
	detectedMemoryBytes := detectRateLimiterMemoryLimit()
	settings := rateLimiterMemorySettings{
		MaxEntries:          deriveRateLimiterMemoryEntries(detectedMemoryBytes, 0),
		EntryTTL:            defaultRateLimiterMemoryEntryTTL,
		Shards:              defaultRateLimiterMemoryShards,
		DetectedMemoryBytes: detectedMemoryBytes,
	}
	store := newTokenBucketStore(settings, true)
	if globalTokenBucketStore.CompareAndSwap(nil, store) {
		return store
	}
	return globalTokenBucketStore.Load()
}

func newTokenBucketStore(settings rateLimiterMemorySettings, startCleanup bool) *tokenBucketStore {
	if settings.MaxEntries <= 0 {
		settings.MaxEntries = minRateLimiterMemoryEntries
	}
	if settings.EntryTTL <= 0 {
		settings.EntryTTL = defaultRateLimiterMemoryEntryTTL
	}
	if settings.Shards <= 0 {
		settings.Shards = defaultRateLimiterMemoryShards
	}
	store := &tokenBucketStore{
		shards:     make([]tokenBucketShard, settings.Shards),
		maxEntries: int64(settings.MaxEntries),
		entryTTL:   settings.EntryTTL,
	}
	for index := range store.shards {
		store.shards[index].buckets = make(map[string]*tokenBucket)
	}
	if startCleanup {
		go store.cleanup()
	}
	return store
}

func (s *tokenBucketStore) bucketKey(limiter *TokenBucketLimiter, key string) string {
	return limiter.scope + "\x00" + key
}

func (s *tokenBucketStore) shardFor(key string) *tokenBucketShard {
	hasher := fnv.New64a()
	_, _ = hasher.Write([]byte(key))
	return &s.shards[hasher.Sum64()%uint64(len(s.shards))]
}

func (s *tokenBucketStore) getOrCreate(limiter *TokenBucketLimiter, key string) *tokenBucket {
	storageKey := s.bucketKey(limiter, key)
	shard := s.shardFor(storageKey)
	shard.mu.RLock()
	bucket, exists := shard.buckets[storageKey]
	shard.mu.RUnlock()
	if exists {
		return bucket
	}

	shard.mu.Lock()
	defer shard.mu.Unlock()
	if bucket, exists = shard.buckets[storageKey]; exists {
		return bucket
	}

	if limiter.bucketCount.Add(1) > int64(limiter.maxBuckets) {
		limiter.bucketCount.Add(-1)
		return nil
	}
	if s.entryCount.Add(1) > s.maxEntries {
		s.entryCount.Add(-1)
		limiter.bucketCount.Add(-1)
		return nil
	}

	now := time.Now()
	bucket = &tokenBucket{
		capacity:   limiter.capacity,
		tokens:     float64(limiter.capacity),
		rate:       limiter.rate,
		lastRefill: now,
		owner:      limiter,
	}
	bucket.lastUsed.Store(now.UnixNano())
	shard.buckets[storageKey] = bucket
	return bucket
}

func (s *tokenBucketStore) delete(limiter *TokenBucketLimiter, key string) {
	storageKey := s.bucketKey(limiter, key)
	shard := s.shardFor(storageKey)
	shard.mu.Lock()
	defer shard.mu.Unlock()
	bucket, exists := shard.buckets[storageKey]
	if !exists || bucket.owner != limiter {
		return
	}
	delete(shard.buckets, storageKey)
	s.entryCount.Add(-1)
	limiter.bucketCount.Add(-1)
}

func (s *tokenBucketStore) cleanupShard(index uint64, now time.Time) {
	shard := &s.shards[index%uint64(len(s.shards))]
	cutoff := now.Add(-s.entryTTL).UnixNano()
	shard.mu.Lock()
	defer shard.mu.Unlock()
	for key, bucket := range shard.buckets {
		if bucket.lastUsed.Load() > cutoff {
			continue
		}
		delete(shard.buckets, key)
		s.entryCount.Add(-1)
		if bucket.owner != nil {
			bucket.owner.bucketCount.Add(-1)
		}
	}
}

func (s *tokenBucketStore) cleanup() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for now := range ticker.C {
		for offset := 0; offset < 4; offset++ {
			index := s.nextCleanupShard.Add(1) - 1
			s.cleanupShard(index, now)
		}
	}
}

func detectRateLimiterMemoryLimit() uint64 {
	if limit := detectCgroupMemoryLimit(); limit > 0 {
		return limit
	}
	if memory, err := mem.VirtualMemory(); err == nil && memory != nil && memory.Total > 0 {
		return memory.Total
	}
	return fallbackRateLimiterMemoryBytes
}

func detectCgroupMemoryLimit() uint64 {
	var limit uint64
	for _, path := range []string{
		"/sys/fs/cgroup/memory.max",
		"/sys/fs/cgroup/memory/memory.limit_in_bytes",
	} {
		raw, err := os.ReadFile(path) // #nosec G304 -- path is one of the fixed cgroup memory limit files
		if err != nil {
			continue
		}
		value := strings.TrimSpace(string(raw))
		if value == "" || value == "max" {
			continue
		}
		parsed, err := strconv.ParseUint(value, 10, 64)
		if err != nil || parsed == 0 || parsed > 1<<60 {
			continue
		}
		if limit == 0 || parsed < limit {
			limit = parsed
		}
	}
	return limit
}

// TokenBucketLimiter uses the shared bounded store for its per-key state.
type TokenBucketLimiter struct {
	capacity    int64
	rate        float64
	store       *tokenBucketStore
	scope       string
	maxBuckets  int
	bucketCount atomic.Int64
}

type tokenBucket struct {
	capacity   int64
	tokens     float64
	rate       float64
	lastRefill time.Time
	lastUsed   atomic.Int64
	owner      *TokenBucketLimiter
	mu         sync.Mutex
}

// NewTokenBucketLimiter creates a limiter backed by the process-wide budget.
func NewTokenBucketLimiter(capacity int64, rate float64) *TokenBucketLimiter {
	return newTokenBucketLimiterWithStore(capacity, rate, MaxBuckets, defaultTokenBucketStore())
}

// NewTokenBucketLimiterWithMax creates a limiter with a per-rule ceiling in
// addition to the process-wide shared state budget.
func NewTokenBucketLimiterWithMax(capacity int64, rate float64, maxBuckets int) *TokenBucketLimiter {
	return newTokenBucketLimiterWithStore(capacity, rate, maxBuckets, defaultTokenBucketStore())
}

func newTokenBucketLimiterWithStore(capacity int64, rate float64, maxBuckets int, store *tokenBucketStore) *TokenBucketLimiter {
	if maxBuckets <= 0 {
		maxBuckets = MaxBuckets
	}
	return &TokenBucketLimiter{
		capacity:   capacity,
		rate:       rate,
		store:      store,
		scope:      strconv.FormatUint(tokenBucketScope.Add(1), 10),
		maxBuckets: maxBuckets,
	}
}

// Allow checks whether a key has a token available.
func (t *TokenBucketLimiter) Allow(ctx context.Context, key string) (bool, error) {
	bucket := t.store.getOrCreate(t, key)
	if bucket == nil {
		return false, nil
	}
	bucket.mu.Lock()
	defer bucket.mu.Unlock()

	now := time.Now()
	bucket.lastUsed.Store(now.UnixNano())
	elapsed := now.Sub(bucket.lastRefill).Seconds()
	if elapsed > 0 {
		bucket.tokens += elapsed * bucket.rate
		if bucket.tokens > float64(bucket.capacity) {
			bucket.tokens = float64(bucket.capacity)
		}
		bucket.lastRefill = now
	}
	if bucket.tokens < 1 {
		return false, nil
	}
	bucket.tokens--
	return true, nil
}

// Reset removes the key from the shared memory budget.
func (t *TokenBucketLimiter) Reset(ctx context.Context, key string) error {
	t.store.delete(t, key)
	return nil
}

// Refund returns one previously consumed token back to the bucket, clamped to capacity.
func (t *TokenBucketLimiter) Refund(ctx context.Context, key string) error {
	bucket := t.store.getOrCreate(t, key)
	if bucket == nil {
		return nil
	}
	bucket.mu.Lock()
	defer bucket.mu.Unlock()

	now := time.Now()
	bucket.lastUsed.Store(now.UnixNano())
	elapsed := now.Sub(bucket.lastRefill).Seconds()
	if elapsed > 0 {
		bucket.tokens += elapsed * bucket.rate
		bucket.lastRefill = now
	}
	bucket.tokens++
	if bucket.tokens > float64(bucket.capacity) {
		bucket.tokens = float64(bucket.capacity)
	}
	return nil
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
	if s.windowSize <= 0 || s.maxCount <= 0 {
		return false, nil
	}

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
	if int64(len(window.requests)) >= window.maxCount {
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

// Refund drops the single most recent request timestamp recorded for key.
func (s *SlidingWindowLimiter) Refund(ctx context.Context, key string) error {
	s.mu.RLock()
	window, exists := s.windows[key]
	s.mu.RUnlock()
	if !exists {
		return nil
	}
	window.mu.Lock()
	defer window.mu.Unlock()
	if len(window.requests) > 0 {
		window.requests = window.requests[:len(window.requests)-1]
	}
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
				maxCount:   0, // 空窗口也会被安全地拒绝，避免按未验证容量分配内存。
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
	for key, window := range s.windows {
		window.mu.Lock()
		if s.windowExpired(window, now) {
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
		s.cleanupLocked()
		s.mu.Unlock()
	}
}

func (s *SlidingWindowLimiter) windowExpired(window *slidingWindow, now time.Time) bool {
	if len(window.requests) == 0 {
		return true
	}
	return !window.requests[len(window.requests)-1].After(now.Add(-s.windowSize))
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
	atomicMu    sync.Mutex
}

// RateLimitWindow describes one custom limit reservation in an atomic batch.
// Callers use this for independent dimensions that must either all reserve or
// leave the previously accepted dimensions unchanged.
type RateLimitWindow struct {
	Scope    string
	Key      string
	Interval time.Duration
	Burst    int
}

// NewRateLimitManager 创建限流管理器
func NewRateLimitManager(config RateLimitConfig) *RateLimitManager {
	if !config.Enabled {
		return &RateLimitManager{
			config: config,
		}
	}

	var ipLimiter, userLimiter RateLimiter
	userCapacity := doubleRateLimitCapacity(config.Capacity)
	userRate := doubleRateLimitRate(config.Rate)

	switch config.Algorithm {
	case "sliding_window":
		ipLimiter = NewSlidingWindowLimiter(config.WindowSize, config.Capacity)
		userLimiter = NewSlidingWindowLimiter(config.WindowSize, userCapacity) // 用户限流更宽松
	default:
		ipLimiter, userLimiter = newTokenBucketLimiters(config.Capacity, config.Rate, userCapacity, userRate)
	}

	return &RateLimitManager{
		ipLimiter:   ipLimiter,
		userLimiter: userLimiter,
		config:      config,
	}
}

func newTokenBucketLimiters(ipCapacity int64, ipRate float64, userCapacity int64, userRate float64) (RateLimiter, RateLimiter) {
	return newTokenBucketRateLimiter(ipCapacity, ipRate, rateLimitKeyPrefix+"ip"),
		newTokenBucketRateLimiter(userCapacity, userRate, rateLimitKeyPrefix+"user")
}

func doubleRateLimitCapacity(capacity int64) int64 {
	switch {
	case capacity > math.MaxInt64/2:
		return math.MaxInt64
	case capacity < math.MinInt64/2:
		return math.MinInt64
	default:
		return capacity * 2
	}
}

func doubleRateLimitRate(rate float64) float64 {
	switch {
	case math.IsNaN(rate):
		return 0
	case rate > math.MaxFloat64/2:
		return math.MaxFloat64
	case rate < -math.MaxFloat64/2:
		return -math.MaxFloat64
	default:
		return rate * 2
	}
}

// AllowByIP 基于IP限流
func (r *RateLimitManager) AllowByIP(ctx context.Context, ip string) (bool, error) {
	if !r.config.Enabled || r.ipLimiter == nil {
		return true, nil
	}
	return r.ipLimiter.Allow(ctx, fmt.Sprintf("ip:%s", NormalizeClientSource(ip)))
}

// customLimiters 存储自定义限流配置的限流器
var (
	customLimiters      sync.Map
	customLimitersMu    sync.Mutex
	customLimitersCount int
)

// init 初始化时启动清理协程
func init() {
	go cleanupCustomLimiters()
}

// cleanupCustomLimiters 定期清理自定义限流器
func cleanupCustomLimiters() {
	ticker := time.NewTicker(10 * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		customLimitersMu.Lock()
		// 如果超过最大数量，清理一半
		if customLimitersCount > MaxCustomLimiters/2 {
			customLimiters.Range(func(key, value interface{}) bool {
				customLimiters.Delete(key)
				customLimitersCount--
				return customLimitersCount > MaxCustomLimiters/4 // 保留1/4
			})
		}
		customLimitersMu.Unlock()
	}
}

// AllowWithLimit 使用自定义限流参数（基于IP）
// rate: 每N秒允许1次请求
// burst: 突发容量
func (r *RateLimitManager) AllowWithLimit(ctx context.Context, ip string, rate time.Duration, burst int) (bool, error) {
	return r.AllowWithScopedLimit(ctx, "", ip, rate, burst)
}

// AllowWithScopedLimit applies a custom rate limit isolated to scope (for example, an HTTP route
// template) so distinct routes with identical (rate, burst) parameters do not share a counter.
// When scope is empty it behaves identically to AllowWithLimit.
func (r *RateLimitManager) AllowWithScopedLimit(ctx context.Context, scope, key string, rate time.Duration, burst int) (bool, error) {
	r.atomicMu.Lock()
	defer r.atomicMu.Unlock()
	return r.allowWithLimit(ctx, scope, key, rate, burst)
}

func (r *RateLimitManager) allowWithLimit(ctx context.Context, scope, ip string, rate time.Duration, burst int) (bool, error) {
	if !r.config.Enabled {
		return true, nil
	}
	if rate <= 0 || burst <= 0 {
		return false, fmt.Errorf("invalid rate limit: rate and burst must be positive")
	}

	limitKey, bucketKey := customRateLimiterKeys(scope, ip, rate, burst)

	// 获取或创建限流器
	value, loaded := customLimiters.Load(limitKey)
	if !loaded {
		customLimitersMu.Lock()
		value, loaded = customLimiters.Load(limitKey)
		if !loaded {
			// 检查是否超过最大数量
			if customLimitersCount >= MaxCustomLimiters {
				customLimitersMu.Unlock()
				if scope != "" && r.ipLimiter != nil {
					return r.ipLimiter.Allow(ctx, bucketKey)
				}
				return r.AllowByIP(ctx, ip)
			}

			ratePerSecond := 1.0 / rate.Seconds()
			newLimiter := newTokenBucketRateLimiter(int64(burst), ratePerSecond, rateLimitKeyPrefix+limitKey)
			value, _ = customLimiters.LoadOrStore(limitKey, newLimiter)
			customLimitersCount++
		}
		customLimitersMu.Unlock()
	}

	limiter := value.(RateLimiter)
	return limiter.Allow(ctx, bucketKey)
}

// AllowAll reserves independent custom windows as one decision. If a later
// reservation is denied, earlier reservations are released before returning.
// The operation is serialized per manager so in-process callers cannot race a
// release with another batch.
func (r *RateLimitManager) AllowAll(ctx context.Context, windows []RateLimitWindow) (bool, error) {
	if len(windows) == 0 {
		return false, fmt.Errorf("rate limit batch must not be empty")
	}
	if !r.config.Enabled {
		return true, nil
	}

	r.atomicMu.Lock()
	defer r.atomicMu.Unlock()

	reserved := make([]RateLimitWindow, 0, len(windows))
	for _, window := range windows {
		allowed, err := r.allowWithLimit(ctx, window.Scope, window.Key, window.Interval, window.Burst)
		if err != nil || !allowed {
			for _, accepted := range reserved {
				if refundErr := r.refundWithLimit(ctx, accepted.Scope, accepted.Key, accepted.Interval, accepted.Burst); refundErr != nil && err == nil {
					err = refundErr
				}
			}
			return allowed, err
		}
		reserved = append(reserved, window)
	}
	return true, nil
}

func (r *RateLimitManager) refundWithLimit(ctx context.Context, scope, ip string, rate time.Duration, burst int) error {
	if rate <= 0 || burst <= 0 {
		return fmt.Errorf("invalid rate limit: rate and burst must be positive")
	}
	limitKey, bucketKey := customRateLimiterKeys(scope, ip, rate, burst)
	var limiter RateLimiter
	if value, ok := customLimiters.Load(limitKey); ok {
		limiter = value.(RateLimiter)
	} else {
		limiter = r.ipLimiter
	}
	if limiter == nil {
		return nil
	}
	if refunder, ok := limiter.(tokenRefunder); ok {
		return refunder.Refund(ctx, bucketKey)
	}
	return limiter.Reset(ctx, bucketKey)
}

func customRateLimiterKeys(scope, key string, rate time.Duration, burst int) (string, string) {
	limitKey := fmt.Sprintf("custom:%d:%d", rate.Milliseconds(), burst)
	if scope != "" {
		return limitKey, fmt.Sprintf("scope:%s:ip:%s", scope, key)
	}
	return limitKey, fmt.Sprintf("ip:%s", key)
}

var globalRateLimiter atomic.Pointer[RateLimitManager]

// CurrentRateLimiter returns the atomically published global limiter.
func CurrentRateLimiter() *RateLimitManager {
	return globalRateLimiter.Load()
}

// SetGlobalRateLimiter atomically replaces the global limiter instance.
func SetGlobalRateLimiter(limiter *RateLimitManager) {
	globalRateLimiter.Store(limiter)
}

// InitRateLimiter 初始化限流器
func InitRateLimiter(enabled bool, algorithm string, capacity int64, rate float64, windowSize time.Duration) {
	config := RateLimitConfig{
		Enabled:    enabled,
		Algorithm:  algorithm,
		Capacity:   capacity,
		Rate:       rate,
		WindowSize: windowSize,
	}
	SetGlobalRateLimiter(NewRateLimitManager(config))
}

// NewDisabledRateLimiter 返回一个显式关闭限流的 RateLimitManager。
// 限流检查（AllowWithLimit/AllowByIP）对它一律放行。
// 用于测试或显式声明“本路由/本部署不限流”的场景；
// 与 CurrentRateLimiter()==nil（未初始化，应 fail-closed）区分开。
func NewDisabledRateLimiter() *RateLimitManager {
	return NewRateLimitManager(RateLimitConfig{Enabled: false})
}
