/******************************************************************************
 *  File: internal/kit/cache_test.go
 *  Description: Unit tests for cache module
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

package kit

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestCacheMissClassificationIsConsistentAcrossBackends(t *testing.T) {
	cache := NewMemoryCache()
	t.Cleanup(func() { _ = cache.Close() })

	err := cache.Get(context.Background(), "missing", new(string))
	require.True(t, IsCacheMiss(err))
	require.True(t, IsCacheMiss(redis.Nil))
	require.False(t, IsCacheMiss(errors.New("cache backend unavailable")))
}

func TestMemoryCacheSetNXAtomic(t *testing.T) {
	cache := NewMemoryCache()
	ctx := context.Background()

	// 首次写入应成功（key 不存在）
	ok, err := cache.SetNX(ctx, "nonce:app1:n1", "1", time.Minute)
	require.NoError(t, err)
	require.True(t, ok, "首次 SetNX 应返回 true")

	// 同一 key 再次写入应失败（重放）
	ok, err = cache.SetNX(ctx, "nonce:app1:n1", "1", time.Minute)
	require.NoError(t, err)
	require.False(t, ok, "重复 SetNX 应返回 false（防重放）")

	// 不同 key 仍可写入
	ok, err = cache.SetNX(ctx, "nonce:app1:n2", "1", time.Minute)
	require.NoError(t, err)
	require.True(t, ok)
}

func TestMemoryCacheSetNXExpiresAndAllowsReentry(t *testing.T) {
	cache := NewMemoryCacheWithMax(1000)
	t.Cleanup(func() { _ = cache.Close() })
	ctx := context.Background()

	// 用极短 TTL 验证过期后可重新写入
	ok, err := cache.SetNX(ctx, "nonce:app2:exp", "1", 50*time.Millisecond)
	require.NoError(t, err)
	require.True(t, ok)

	// 未过期时拒绝
	ok, err = cache.SetNX(ctx, "nonce:app2:exp", "1", 50*time.Millisecond)
	require.NoError(t, err)
	require.False(t, ok)

	// 过期后允许重新写入
	time.Sleep(80 * time.Millisecond)
	ok, err = cache.SetNX(ctx, "nonce:app2:exp", "1", 50*time.Millisecond)
	require.NoError(t, err)
	require.True(t, ok, "过期后 SetNX 应再次返回 true")
}

func TestMemoryCacheCopiesByteValuesAndStopsCleanupOnClose(t *testing.T) {
	cache := NewMemoryCache()
	value := []byte("original")
	require.NoError(t, cache.Set(context.Background(), "bytes", value, time.Minute))
	value[0] = 'X'

	var got []byte
	require.NoError(t, cache.Get(context.Background(), "bytes", &got))
	require.Equal(t, []byte("original"), got)
	got[0] = 'Y'

	var reread []byte
	require.NoError(t, cache.Get(context.Background(), "bytes", &reread))
	require.Equal(t, []byte("original"), reread)
	require.NoError(t, cache.Close())
	require.NoError(t, cache.Close())
}

func TestMemoryCacheDeleteByPatternMatchesRedisGlobSeparators(t *testing.T) {
	cache := NewMemoryCache()
	t.Cleanup(func() { _ = cache.Close() })
	ctx := context.Background()
	require.NoError(t, cache.Set(ctx, "user:a/b", "nested", time.Minute))
	require.NoError(t, cache.Set(ctx, "user:other", "plain", time.Minute))

	require.NoError(t, cache.DeleteByPattern(ctx, "user:*"))
	err := cache.Get(ctx, "user:a/b", new(string))
	require.Error(t, err)
	err = cache.Get(ctx, "user:other", new(string))
	require.Error(t, err)
}

func TestCacheManagerSetNXDelegatesToPrimary(t *testing.T) {
	primary := NewMemoryCache()
	cm := NewCacheManager(primary, nil)
	ctx := context.Background()

	ok, err := cm.SetNX(ctx, "nonce:cm:n1", "1", time.Minute)
	require.NoError(t, err)
	require.True(t, ok)

	// 经由 CacheManager 的第二次 SetNX 应感知到 primary 已存在该 key
	ok, err = cm.SetNX(ctx, "nonce:cm:n1", "1", time.Minute)
	require.NoError(t, err)
	require.False(t, ok, "CacheManager 应转发原子语义，拒绝重放")
}

func TestInitCacheUsesRedisWhenAvailable(t *testing.T) {
	server := miniredis.RunT(t)
	oldCache := GlobalCache
	t.Cleanup(func() {
		if GlobalCache != nil {
			_ = GlobalCache.Close()
		}
		GlobalCache = oldCache
	})

	require.NoError(t, InitCache(server.Addr(), "", 0))
	require.NotNil(t, GlobalCache)

	ctx := context.Background()
	ok, err := GlobalCache.SetNX(ctx, "nonce:redis:n1", "1", time.Minute)
	require.NoError(t, err)
	require.True(t, ok)
	require.True(t, server.Exists(redisCacheKey("nonce:redis:n1")), "SetNX 应写入 Redis 一级缓存")

	ok, err = GlobalCache.SetNX(ctx, "nonce:redis:n1", "1", time.Minute)
	require.NoError(t, err)
	require.False(t, ok, "Redis SetNX 应跨进程拒绝重复 nonce")
}

func TestInitCacheFallsBackToMemoryWhenRedisUnavailable(t *testing.T) {
	oldCache := GlobalCache
	t.Cleanup(func() {
		if GlobalCache != nil {
			_ = GlobalCache.Close()
		}
		GlobalCache = oldCache
	})

	require.NoError(t, InitCache("127.0.0.1:1", "", 0))
	require.NotNil(t, GlobalCache)

	ctx := context.Background()
	ok, err := GlobalCache.SetNX(ctx, "nonce:fallback:n1", "1", time.Minute)
	require.NoError(t, err)
	require.True(t, ok)

	ok, err = GlobalCache.SetNX(ctx, "nonce:fallback:n1", "1", time.Minute)
	require.NoError(t, err)
	require.False(t, ok)
}

func TestInitCacheWithRedisClientUsesSharedClient(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })

	oldCache := GlobalCache
	t.Cleanup(func() {
		if GlobalCache != nil {
			_ = GlobalCache.Close()
		}
		GlobalCache = oldCache
	})

	require.NoError(t, InitCacheWithRedisClient(client, true))
	require.NotNil(t, GlobalCache)

	ctx := context.Background()
	require.NoError(t, GlobalCache.Set(ctx, "shared:key", map[string]string{"source": "redis"}, time.Minute))
	require.True(t, server.Exists(redisCacheKey("shared:key")))

	var cached map[string]string
	require.NoError(t, GlobalCache.Get(ctx, "shared:key", &cached))
	require.Equal(t, "redis", cached["source"])
}

func TestInitCacheWithRedisClientPolicyRequiredFailureIsObservable(t *testing.T) {
	old := GlobalCache
	t.Cleanup(func() { GlobalCache = old })
	require.Error(t, InitCacheWithRedisClientPolicy(nil, false, true))
	var value string
	require.Error(t, GlobalCache.Get(context.Background(), "required", &value))
}

func TestCacheManagerGetDoesNotReturnSecondaryValueWhenRedisMisses(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })

	ctx := context.Background()
	secondary := NewMemoryCache()
	require.NoError(t, secondary.Set(ctx, "shared:deleted", map[string]string{"source": "stale-memory"}, time.Minute))
	manager := NewCacheManager(newRedisCache(client, false), secondary)

	var cached map[string]string
	err := manager.Get(ctx, "shared:deleted", &cached)
	require.Error(t, err)
	require.Empty(t, cached)
}

func TestRedisCacheClearOnlyDeletesKitKeys(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })

	cache := newRedisCache(client, false)
	ctx := context.Background()
	require.NoError(t, client.Set(ctx, "ratelimit:keep", "1", time.Minute).Err())
	require.NoError(t, cache.Set(ctx, "nonce:clear", "1", time.Minute))

	require.NoError(t, cache.Clear(ctx))

	require.False(t, server.Exists(redisCacheKey("nonce:clear")))
	require.True(t, server.Exists("ratelimit:keep"))
}

func TestRedisCacheDeleteByPatternDeletesInBoundedBatches(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })

	cache := newRedisCache(client, false)
	ctx := context.Background()
	for i := 0; i < redisCacheDeleteBatchSize*2+1; i++ {
		require.NoError(t, cache.Set(ctx, "pattern:"+string(rune('a'+i%26))+":"+string(rune(i)), "value", time.Minute))
	}
	require.NoError(t, cache.DeleteByPattern(ctx, "pattern:*"))

	keys, err := client.Keys(ctx, redisCachePrefix+"pattern:*").Result()
	require.NoError(t, err)
	require.Empty(t, keys)
}

func TestMemoryCacheEvictsLRUAndReportsPressureStats(t *testing.T) {
	cache := NewMemoryCacheWithMax(2)
	t.Cleanup(func() { _ = cache.Close() })
	ctx := context.Background()

	require.NoError(t, cache.Set(ctx, "a:1", "v1", time.Minute))
	require.NoError(t, cache.Set(ctx, "b:1", "v2", time.Minute))

	// Touching a:1 promotes it so b:1 becomes the LRU tail to evict next.
	var got string
	require.NoError(t, cache.Get(ctx, "a:1", &got))
	require.Equal(t, "v1", got)

	require.NoError(t, cache.Set(ctx, "a:2", "v3", time.Minute))

	okA1, err := cache.Exists(ctx, "a:1")
	require.NoError(t, err)
	require.True(t, okA1)
	okB1, err := cache.Exists(ctx, "b:1")
	require.NoError(t, err)
	require.False(t, okB1)

	stats := cache.PressureStats("a:", "b:")
	require.Equal(t, 2, stats.TotalItems)
	require.Equal(t, 2, stats.ActiveItems)
	require.Equal(t, 2, stats.MaxSize)
	require.Equal(t, float64(100), stats.UsagePercent)
	require.Equal(t, 2, stats.PrefixCounts["a:"])
	require.Equal(t, 0, stats.PrefixCounts["b:"])
}

func TestRedisCacheDeleteByPatternAndClearHandleZeroAndExactBatchMultiples(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })

	cache := newRedisCache(client, false)
	ctx := context.Background()

	// Zero matching keys must succeed without sending a 0-argument DEL command.
	require.NoError(t, cache.DeleteByPattern(ctx, "absent:*"))
	require.NoError(t, cache.Clear(ctx))

	// Exact batch multiple (100 keys) leaves keys slice empty after loop flush.
	for i := 0; i < redisCacheDeleteBatchSize; i++ {
		require.NoError(t, cache.Set(ctx, "exact:"+string(rune('a'+i%26))+":"+string(rune(i+33)), "v", time.Minute))
	}
	require.NoError(t, cache.DeleteByPattern(ctx, "exact:*"))
	keys, err := client.Keys(ctx, redisCachePrefix+"exact:*").Result()
	require.NoError(t, err)
	require.Empty(t, keys)

	for i := 0; i < redisCacheDeleteBatchSize; i++ {
		require.NoError(t, cache.Set(ctx, "clear:"+string(rune('a'+i%26))+":"+string(rune(i+33)), "v", time.Minute))
	}
	require.NoError(t, cache.Clear(ctx))
	keys, err = client.Keys(ctx, redisCachePrefix+"*").Result()
	require.NoError(t, err)
	require.Empty(t, keys)
}
