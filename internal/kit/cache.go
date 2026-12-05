/******************************************************************************
 *  File: internal/kit/cache.go
 *  Description: Shared utilities for cache, providing Cache and related types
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
	"container/list"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// Cache 缓存接口
type Cache interface {
	// Set 设置缓存
	Set(ctx context.Context, key string, value interface{}, expiration time.Duration) error
	// Get 获取缓存
	Get(ctx context.Context, key string, dest interface{}) error
	// Delete 删除缓存
	Delete(ctx context.Context, key string) error
	// DeleteByPattern 按 glob 模式删除缓存。
	DeleteByPattern(ctx context.Context, pattern string) error
	// Exists 检查缓存是否存在
	Exists(ctx context.Context, key string) (bool, error)
	// SetNX 仅当 key 不存在时设置（原子操作，用于防重放等场景）
	// 返回 true 表示写入成功（key 之前不存在），false 表示 key 已存在（未写入）。
	SetNX(ctx context.Context, key string, value interface{}, expiration time.Duration) (bool, error)
	// Clear 清空所有缓存
	Clear(ctx context.Context) error
	// Close 关闭缓存连接
	Close() error
}

// CompareAndDeleter deletes a key only when its stored value still matches expected,
// preventing a slow lock holder from releasing another owner's lock after TTL expiry.
type CompareAndDeleter interface {
	CompareAndDelete(ctx context.Context, key string, expected interface{}) (bool, error)
}

// NewLockToken returns a random opaque token for identifying a distributed lock holder.
func NewLockToken() string {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return fmt.Sprintf("lock-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(raw[:])
}

// ReleaseLock releases a SetNX lock only when its stored value still matches token.
func ReleaseLock(ctx context.Context, cache interface{}, key, token string) {
	if cache == nil || key == "" || token == "" {
		return
	}
	if cas, ok := cache.(CompareAndDeleter); ok {
		_, _ = cas.CompareAndDelete(ctx, key, token)
		return
	}
	type getDeleter interface {
		Get(ctx context.Context, key string, dest interface{}) error
		Delete(ctx context.Context, key string) error
	}
	if gd, ok := cache.(getDeleter); ok {
		var current string
		if err := gd.Get(ctx, key, &current); err == nil && current == token {
			_ = gd.Delete(ctx, key)
		}
	}
}

// ErrCacheMiss identifies an expired or missing cache entry.
var ErrCacheMiss = errors.New("cache miss")

// IsCacheMiss reports whether an error means that a cache entry is absent.
// Redis uses redis.Nil while the in-memory implementation wraps ErrCacheMiss.
func IsCacheMiss(err error) bool {
	return errors.Is(err, ErrCacheMiss) || errors.Is(err, redis.Nil)
}

// MemoryCacheMaxItems 内存缓存最大条目数
const MemoryCacheMaxItems = 10000

// MemoryCache 内存缓存实现
type MemoryCache struct {
	data        map[string]*cacheItem
	lruList     *list.List // front = most recently used, back = least recently used
	mu          sync.RWMutex
	maxSize     int // 最大条目数
	stopCleanup chan struct{}
	cleanupDone chan struct{}
	closeOnce   sync.Once
}

type cacheItem struct {
	key        string
	value      interface{}
	expiration int64 // 过期时间戳（纳秒）
	elem       *list.Element
}

// MemoryCacheStats summarizes occupancy of a MemoryCache instance.
type MemoryCacheStats struct {
	TotalItems   int
	ExpiredItems int
	ActiveItems  int
	MaxSize      int
	UsagePercent float64
	PrefixCounts map[string]int
}

const redisCachePrefix = SharedKeyPrefix + "kit:"

func redisCacheKey(key string) string {
	return redisCachePrefix + key
}

// NewMemoryCache 创建内存缓存
func NewMemoryCache() *MemoryCache {
	return NewMemoryCacheWithMax(MemoryCacheMaxItems)
}

// NewMemoryCacheWithMax 创建内存缓存（带自定义最大容量）
func NewMemoryCacheWithMax(maxSize int) *MemoryCache {
	if maxSize <= 0 {
		maxSize = MemoryCacheMaxItems
	}
	cache := &MemoryCache{
		data:        make(map[string]*cacheItem),
		lruList:     list.New(),
		maxSize:     maxSize,
		stopCleanup: make(chan struct{}),
		cleanupDone: make(chan struct{}),
	}
	// 启动清理过期缓存的协程
	go cache.cleanupExpired()
	return cache
}

// removeLocked deletes a key from both map and LRU list; caller holds mu.Lock.
func (m *MemoryCache) removeLocked(key string) {
	item, ok := m.data[key]
	if !ok {
		return
	}
	delete(m.data, key)
	if item.elem != nil {
		m.lruList.Remove(item.elem)
		item.elem = nil
	}
}

// putLocked inserts or updates a key at the front of the LRU list; caller holds mu.Lock.
func (m *MemoryCache) putLocked(key string, value interface{}, expiration time.Duration, now int64) {
	var exp int64
	if expiration > 0 {
		exp = now + int64(expiration)
	}
	if existing, ok := m.data[key]; ok {
		existing.value = cloneCacheValue(value)
		existing.expiration = exp
		m.lruList.MoveToFront(existing.elem)
		return
	}
	if len(m.data) >= m.maxSize {
		m.evictLRU(now)
	}
	item := &cacheItem{
		key:        key,
		value:      cloneCacheValue(value),
		expiration: exp,
	}
	item.elem = m.lruList.PushFront(item)
	m.data[key] = item
}

// Set 设置缓存
func (m *MemoryCache) Set(ctx context.Context, key string, value interface{}, expiration time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.putLocked(key, value, expiration, time.Now().UnixNano())
	return nil
}

// evictLRU evicts expired tail entries within a small bounded probe or drops the LRU tail in O(1).
func (m *MemoryCache) evictLRU(now int64) {
	const tailProbeLimit = 8
	probed := 0
	for elem := m.lruList.Back(); elem != nil && probed < tailProbeLimit; {
		prev := elem.Prev()
		item := elem.Value.(*cacheItem)
		if item.expiration > 0 && now > item.expiration {
			m.removeLocked(item.key)
		}
		probed++
		elem = prev
	}
	for len(m.data) >= m.maxSize {
		tail := m.lruList.Back()
		if tail == nil {
			break
		}
		item := tail.Value.(*cacheItem)
		m.removeLocked(item.key)
	}
}

// Get 获取缓存
func (m *MemoryCache) Get(ctx context.Context, key string, dest interface{}) error {
	m.mu.Lock()
	item, ok := m.data[key]
	if !ok {
		m.mu.Unlock()
		return fmt.Errorf("%w: key not found", ErrCacheMiss)
	}

	if item.expiration > 0 && time.Now().UnixNano() > item.expiration {
		m.removeLocked(key)
		m.mu.Unlock()
		return fmt.Errorf("%w: key expired", ErrCacheMiss)
	}

	m.lruList.MoveToFront(item.elem)
	val := cloneCacheValue(item.value)
	m.mu.Unlock()

	// Decode outside the lock so JSON serialization never blocks other cache callers.
	switch v := dest.(type) {
	case *string:
		if str, ok := val.(string); ok {
			*v = str
		} else {
			return errors.New("type mismatch")
		}
	case *[]byte:
		if bytes, ok := val.([]byte); ok {
			*v = append((*v)[:0], bytes...)
		} else {
			return errors.New("type mismatch")
		}
	default:
		data, err := json.Marshal(val)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(data, dest); err != nil {
			return err
		}
	}

	return nil
}

// Delete 删除缓存
func (m *MemoryCache) Delete(ctx context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.removeLocked(key)
	return nil
}

func (m *MemoryCache) DeleteByPattern(ctx context.Context, pattern string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	for key := range m.data {
		matched, err := matchCachePattern(pattern, key)
		if err != nil {
			return err
		}
		if matched {
			m.removeLocked(key)
		}
	}
	return nil
}

// matchCachePattern mirrors Redis glob behavior: '*' and '?' also match '/'.
// Replace slash with a non-separator sentinel before using path.Match so its
// character-class and escaping validation remains available for memory cache.
func matchCachePattern(pattern, key string) (bool, error) {
	const separator = "\x00"
	return path.Match(strings.ReplaceAll(pattern, "/", separator), strings.ReplaceAll(key, "/", separator))
}

// Exists 检查缓存是否存在
func (m *MemoryCache) Exists(ctx context.Context, key string) (bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	item, ok := m.data[key]
	if !ok {
		return false, nil
	}

	// 检查是否过期
	if item.expiration > 0 && time.Now().UnixNano() > item.expiration {
		return false, nil
	}

	return true, nil
}

// SetNX 仅当 key 不存在（或已过期）时设置，原子操作。
// 用于防重放：并发/重复请求同一 key 时只有第一次写入成功。
func (m *MemoryCache) SetNX(ctx context.Context, key string, value interface{}, expiration time.Duration) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now().UnixNano()
	// key 存在且未过期 -> 拒绝（重放）
	if item, ok := m.data[key]; ok {
		if item.expiration == 0 || now <= item.expiration {
			return false, nil
		}
		// 已过期，允许覆盖
	}

	m.putLocked(key, value, expiration, now)
	return true, nil
}

// CompareAndDelete deletes key atomically only when its current value matches expected.
func (m *MemoryCache) CompareAndDelete(ctx context.Context, key string, expected interface{}) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	item, ok := m.data[key]
	if !ok {
		return false, nil
	}
	if item.expiration > 0 && time.Now().UnixNano() > item.expiration {
		m.removeLocked(key)
		return false, nil
	}
	if !reflect.DeepEqual(item.value, expected) {
		return false, nil
	}
	m.removeLocked(key)
	return true, nil
}

// PressureStats snapshots occupancy and optional key prefix counts for capacity guardrails.
func (m *MemoryCache) PressureStats(prefixes ...string) MemoryCacheStats {
	m.mu.RLock()
	defer m.mu.RUnlock()

	now := time.Now().UnixNano()
	total := len(m.data)
	expired := 0
	prefixCounts := make(map[string]int, len(prefixes))
	for _, prefix := range prefixes {
		prefixCounts[prefix] = 0
	}
	for key, item := range m.data {
		if item.expiration > 0 && now > item.expiration {
			expired++
			continue
		}
		for _, prefix := range prefixes {
			if strings.HasPrefix(key, prefix) {
				prefixCounts[prefix]++
			}
		}
	}
	usagePercent := 0.0
	if m.maxSize > 0 {
		usagePercent = float64(total) / float64(m.maxSize) * 100
	}
	return MemoryCacheStats{
		TotalItems:   total,
		ExpiredItems: expired,
		ActiveItems:  total - expired,
		MaxSize:      m.maxSize,
		UsagePercent: usagePercent,
		PrefixCounts: prefixCounts,
	}
}

// Clear 清空所有缓存
func (m *MemoryCache) Clear(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.data = make(map[string]*cacheItem)
	m.lruList.Init()
	return nil
}

// Close 关闭缓存连接
func (m *MemoryCache) Close() error {
	m.closeOnce.Do(func() {
		close(m.stopCleanup)
		<-m.cleanupDone
		m.mu.Lock()
		m.data = make(map[string]*cacheItem)
		m.lruList.Init()
		m.mu.Unlock()
	})
	return nil
}

// cleanupExpired 定期清理过期缓存
func (m *MemoryCache) cleanupExpired() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	defer close(m.cleanupDone)

	for {
		select {
		case <-ticker.C:
			m.mu.Lock()
			now := time.Now().UnixNano()
			for key, item := range m.data {
				if item.expiration > 0 && now > item.expiration {
					m.removeLocked(key)
				}
			}
			m.mu.Unlock()
		case <-m.stopCleanup:
			return
		}
	}
}

func cloneCacheValue(value interface{}) interface{} {
	if bytes, ok := value.([]byte); ok {
		return append([]byte(nil), bytes...)
	}
	return value
}

type RedisCache struct {
	client *redis.Client
	owned  bool
}

const redisCacheDeleteBatchSize = 100

func newRedisCache(client *redis.Client, owned bool) *RedisCache {
	return &RedisCache{client: client, owned: owned}
}

func (r *RedisCache) Set(ctx context.Context, key string, value interface{}, expiration time.Duration) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return r.client.Set(ctx, redisCacheKey(key), data, expiration).Err()
}

func (r *RedisCache) Get(ctx context.Context, key string, dest interface{}) error {
	data, err := r.client.Get(ctx, redisCacheKey(key)).Bytes()
	if err != nil {
		return err
	}
	return json.Unmarshal(data, dest)
}

func (r *RedisCache) Delete(ctx context.Context, key string) error {
	return r.client.Del(ctx, redisCacheKey(key)).Err()
}

func (r *RedisCache) DeleteByPattern(ctx context.Context, pattern string) error {
	iter := r.client.Scan(ctx, 0, redisCachePrefix+pattern, 100).Iterator()
	keys := make([]string, 0, redisCacheDeleteBatchSize)
	for iter.Next(ctx) {
		keys = append(keys, iter.Val())
		if len(keys) == redisCacheDeleteBatchSize {
			if err := r.client.Del(ctx, keys...).Err(); err != nil {
				return err
			}
			keys = keys[:0]
		}
	}
	if err := iter.Err(); err != nil {
		return err
	}
	if len(keys) == 0 {
		return nil
	}
	return r.client.Del(ctx, keys...).Err()
}

func (r *RedisCache) Exists(ctx context.Context, key string) (bool, error) {
	count, err := r.client.Exists(ctx, redisCacheKey(key)).Result()
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

var redisCompareAndDeleteScript = redis.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] then
	return redis.call("DEL", KEYS[1])
end
return 0
`)

func (r *RedisCache) SetNX(ctx context.Context, key string, value interface{}, expiration time.Duration) (bool, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return false, err
	}
	return r.client.SetNX(ctx, redisCacheKey(key), data, expiration).Result()
}

// CompareAndDelete atomically deletes key in Redis only when its JSON-encoded value matches expected.
func (r *RedisCache) CompareAndDelete(ctx context.Context, key string, expected interface{}) (bool, error) {
	data, err := json.Marshal(expected)
	if err != nil {
		return false, err
	}
	removed, err := redisCompareAndDeleteScript.Run(ctx, r.client, []string{redisCacheKey(key)}, data).Int64()
	if err != nil {
		return false, err
	}
	return removed > 0, nil
}

func (r *RedisCache) Clear(ctx context.Context) error {
	iter := r.client.Scan(ctx, 0, redisCachePrefix+"*", 100).Iterator()
	keys := make([]string, 0, redisCacheDeleteBatchSize)
	for iter.Next(ctx) {
		keys = append(keys, iter.Val())
		if len(keys) == redisCacheDeleteBatchSize {
			if err := r.client.Del(ctx, keys...).Err(); err != nil {
				return err
			}
			keys = keys[:0]
		}
	}
	if err := iter.Err(); err != nil {
		return err
	}
	if len(keys) == 0 {
		return nil
	}
	return r.client.Del(ctx, keys...).Err()
}

func (r *RedisCache) Close() error {
	if !r.owned || r.client == nil {
		return nil
	}
	return r.client.Close()
}

// CacheManager 缓存管理器（支持降级）. One built on a shared backend follows its breaker instead of
// falling back call by call.
type CacheManager struct {
	primary   Cache
	secondary Cache
	shared    *SharedBackend
}

// NewSharedCacheManager builds the cache on a shared backend: Redis while it serves, memory without
// it or after a single server's fallback, and ErrSharedUnavailable while the breaker is open.
func NewSharedCacheManager(backend *SharedBackend) *CacheManager {
	return &CacheManager{shared: backend}
}

// sharedCache picks what serves this call; redis reports whether the result must be reported.
func (cm *CacheManager) sharedCache() (cache Cache, redisServes bool, err error) {
	client, err := cm.shared.Client()
	if err != nil {
		return nil, false, err
	}
	if client != nil {
		return newRedisCache(client, false), true, nil
	}
	return cm.shared.Memory(), false, nil
}

func (cm *CacheManager) sharedDo(do func(Cache) error) error {
	cache, redisServes, err := cm.sharedCache()
	if err != nil {
		return err
	}
	err = do(cache)
	if redisServes {
		return cm.shared.Report(err)
	}
	return err
}

// NewCacheManager 创建缓存管理器
func NewCacheManager(primary Cache, secondary Cache) *CacheManager {
	return &CacheManager{
		primary:   primary,
		secondary: secondary,
	}
}

// Set 设置缓存（优先使用主缓存）
func (cm *CacheManager) Set(ctx context.Context, key string, value interface{}, expiration time.Duration) error {
	if cm.shared != nil {
		return cm.sharedDo(func(cache Cache) error { return cache.Set(ctx, key, value, expiration) })
	}
	// 优先使用主缓存
	if cm.primary != nil {
		if err := cm.primary.Set(ctx, key, value, expiration); err == nil {
			return nil
		}
	}

	// 主缓存失败，降级到二级缓存
	if cm.secondary != nil {
		return cm.secondary.Set(ctx, key, value, expiration)
	}

	return errors.New("no cache available")
}

// Get 获取缓存（优先使用主缓存）
func (cm *CacheManager) Get(ctx context.Context, key string, dest interface{}) error {
	if cm.shared != nil {
		return cm.sharedDo(func(cache Cache) error { return cache.Get(ctx, key, dest) })
	}
	// 优先使用主缓存
	if cm.primary != nil {
		err := cm.primary.Get(ctx, key, dest)
		if err == nil {
			return nil
		}
		// Redis 明确返回 key 不存在时，不读取本机二级缓存，避免其他实例
		// 已删除主缓存后，本实例仍从内存二级缓存返回陈旧值。
		if errors.Is(err, redis.Nil) {
			return err
		}
		if cm.secondary == nil {
			return err
		}
	}

	// 主缓存失败，降级到二级缓存
	if cm.secondary != nil {
		return cm.secondary.Get(ctx, key, dest)
	}

	return errors.New("no cache available")
}

// Delete 删除缓存
func (cm *CacheManager) Delete(ctx context.Context, key string) error {
	if cm.shared != nil {
		return cm.sharedDo(func(cache Cache) error { return cache.Delete(ctx, key) })
	}
	// 同时删除主缓存和二级缓存
	var errs []error

	if cm.primary != nil {
		if err := cm.primary.Delete(ctx, key); err != nil {
			errs = append(errs, err)
		}
	}

	if cm.secondary != nil {
		if err := cm.secondary.Delete(ctx, key); err != nil {
			errs = append(errs, err)
		}
	}

	if len(errs) > 0 {
		return errs[0]
	}

	return nil
}

func (cm *CacheManager) DeleteByPattern(ctx context.Context, pattern string) error {
	if cm.shared != nil {
		return cm.sharedDo(func(cache Cache) error { return cache.DeleteByPattern(ctx, pattern) })
	}
	var errs []error
	if cm.primary != nil {
		if err := cm.primary.DeleteByPattern(ctx, pattern); err != nil {
			errs = append(errs, err)
		}
	}
	if cm.secondary != nil {
		if err := cm.secondary.DeleteByPattern(ctx, pattern); err != nil {
			errs = append(errs, err)
		}
	}
	if len(errs) > 0 {
		return errs[0]
	}
	return nil
}

// Exists 检查缓存是否存在
func (cm *CacheManager) Exists(ctx context.Context, key string) (bool, error) {
	if cm.shared != nil {
		var exists bool
		err := cm.sharedDo(func(cache Cache) (err error) {
			exists, err = cache.Exists(ctx, key)
			return err
		})
		return exists, err
	}
	// 优先使用主缓存
	if cm.primary != nil {
		if exists, err := cm.primary.Exists(ctx, key); err == nil {
			return exists, nil
		}
	}

	// 主缓存失败，降级到二级缓存
	if cm.secondary != nil {
		return cm.secondary.Exists(ctx, key)
	}

	return false, errors.New("no cache available")
}

// SetNX 仅当 key 不存在时设置（原子操作）。
// 主缓存命中即决定结果：主缓存返回 false（key 已存在）则直接判定为重放，
// 不再尝试二级缓存。主缓存写入成功时，尽力同步到二级缓存（忽略错误），
// 以保证主缓存不可用时二级缓存仍能承接后续请求。
func (cm *CacheManager) SetNX(ctx context.Context, key string, value interface{}, expiration time.Duration) (bool, error) {
	if cm.shared != nil {
		var ok bool
		err := cm.sharedDo(func(cache Cache) (err error) {
			ok, err = cache.SetNX(ctx, key, value, expiration)
			return err
		})
		return ok, err
	}
	if cm.primary != nil {
		ok, err := cm.primary.SetNX(ctx, key, value, expiration)
		if err == nil {
			if ok && cm.secondary != nil {
				// 主缓存写入成功，尽力同步到二级缓存（非原子，降级兜底用）
				_ = cm.secondary.Set(ctx, key, value, expiration)
			}
			return ok, nil
		}
	}

	// 主缓存不可用，降级到二级缓存的原子 SetNX
	if cm.secondary != nil {
		return cm.secondary.SetNX(ctx, key, value, expiration)
	}

	return false, errors.New("no cache available")
}

// CompareAndDelete deletes key only when its stored value matches expected.
func (cm *CacheManager) CompareAndDelete(ctx context.Context, key string, expected interface{}) (bool, error) {
	if cm.shared != nil {
		var deleted bool
		err := cm.sharedDo(func(cache Cache) (err error) {
			cas, ok := cache.(CompareAndDeleter)
			if !ok {
				return errors.New("cache backend does not support CompareAndDelete")
			}
			deleted, err = cas.CompareAndDelete(ctx, key, expected)
			return err
		})
		return deleted, err
	}
	var deleted bool
	if cas, ok := cm.primary.(CompareAndDeleter); ok {
		var err error
		deleted, err = cas.CompareAndDelete(ctx, key, expected)
		if err == nil {
			if sec, ok := cm.secondary.(CompareAndDeleter); ok {
				_, _ = sec.CompareAndDelete(ctx, key, expected)
			}
			return deleted, nil
		}
	}
	if sec, ok := cm.secondary.(CompareAndDeleter); ok {
		return sec.CompareAndDelete(ctx, key, expected)
	}
	return false, errors.New("no cache available")
}

// Clear 清空所有缓存
func (cm *CacheManager) Clear(ctx context.Context) error {
	if cm.shared != nil {
		return cm.sharedDo(func(cache Cache) error { return cache.Clear(ctx) })
	}
	var errs []error

	if cm.primary != nil {
		if err := cm.primary.Clear(ctx); err != nil {
			errs = append(errs, err)
		}
	}

	if cm.secondary != nil {
		if err := cm.secondary.Clear(ctx); err != nil {
			errs = append(errs, err)
		}
	}

	if len(errs) > 0 {
		return errs[0]
	}

	return nil
}

// Close 关闭缓存连接
func (cm *CacheManager) Close() error {
	if cm.shared != nil {
		return nil
	}
	var errs []error

	if cm.primary != nil {
		if err := cm.primary.Close(); err != nil {
			errs = append(errs, err)
		}
	}

	if cm.secondary != nil {
		if err := cm.secondary.Close(); err != nil {
			errs = append(errs, err)
		}
	}

	if len(errs) > 0 {
		return errs[0]
	}

	return nil
}

// 全局缓存管理器实例
var GlobalCache *CacheManager

// InitCache 初始化全局缓存。Redis 可用时使用 Redis 一级缓存，失败时降级到内存缓存。
func InitCache(redisAddr, redisPassword string, redisDB int) error {
	memoryCache := NewMemoryCache()
	if redisAddr == "" {
		GlobalCache = NewCacheManager(memoryCache, nil)
		return nil
	}

	client := redis.NewClient(&redis.Options{
		Addr:     redisAddr,
		Password: redisPassword,
		DB:       redisDB,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		GlobalCache = NewCacheManager(memoryCache, nil)
		return nil
	}

	GlobalCache = NewCacheManager(newRedisCache(client, true), memoryCache)
	return nil
}

// InitCacheWithRedisClient 使用外部已初始化 Redis 客户端初始化全局缓存。
// enabled=false、client=nil 或 Ping 失败时自动降级到内存缓存。
func InitCacheWithRedisClient(client *redis.Client, enabled bool) error {
	return InitCacheWithRedisClientPolicy(client, enabled, false)
}

// InitSharedCache makes the global cache follow the shared backend.
func InitSharedCache(backend *SharedBackend) {
	GlobalCache = NewSharedCacheManager(backend)
}

// InitCacheWithRedisClientPolicy initializes the shared cache with an explicit
// fallback policy. required=true keeps Redis as the only backend so callers can
// fail closed instead of silently losing cross-instance consistency.
func InitCacheWithRedisClientPolicy(client *redis.Client, enabled, required bool) error {
	memoryCache := NewMemoryCache()
	if !enabled || client == nil {
		if required {
			GlobalCache = NewCacheManager(nil, nil)
			return errors.New("required Redis cache is not configured")
		}
		GlobalCache = NewCacheManager(memoryCache, nil)
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		if required {
			GlobalCache = NewCacheManager(nil, nil)
			return fmt.Errorf("required Redis cache is unavailable: %w", err)
		}
		GlobalCache = NewCacheManager(memoryCache, nil)
		return nil
	}

	if required {
		GlobalCache = NewCacheManager(newRedisCache(client, false), nil)
		return nil
	}
	GlobalCache = NewCacheManager(newRedisCache(client, false), memoryCache)
	return nil
}
