/******************************************************************************
 *  File: internal/middleware/nonce_cache_test.go
 *  Description: Unit tests for nonce_cache module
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

package middleware

import (
	"context"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/internal/kit"

	"github.com/stretchr/testify/require"
)

// TestCheckAndSetNonceUsesDedicatedStoreWhenRedisDisabled 验证 Redis 未启用时，
// nonce 防重放不消耗 kit.GlobalCache 的通用内存容量：
//   - kit.GlobalCache 可用但只是内存降级时，走专用 nonce store；
//   - 同一 (appID, nonce) 第二次调用必须返回 false；
//   - nonce 不落在 kit.GlobalCache，避免挤占 session/user/app cache。
func TestCheckAndSetNonceUsesDedicatedStoreWhenRedisDisabled(t *testing.T) {
	// 保存并替换全局缓存为全新内存实例
	oldCache := kit.GlobalCache
	oldRedisEnabled := core.RedisEnabled
	kit.GlobalCache = kit.NewCacheManager(kit.NewMemoryCache(), nil)
	core.RedisEnabled = false
	t.Cleanup(func() {
		kit.GlobalCache = oldCache
		core.RedisEnabled = oldRedisEnabled
	})

	// 清空进程内兜底缓存，确保它不会干扰断言
	globalNonceCache.mu.Lock()
	globalNonceCache.nonces = make(map[string]int64)
	globalNonceCache.mu.Unlock()

	ctx := context.Background()
	appID := "app-shared"
	nonce := "nonce-shared-" + t.Name()

	// 首次：新 nonce，应通过
	ok := checkAndSetNonce(ctx, appID, nonce)
	require.True(t, ok, "首次记录 nonce 应返回 true")

	exists, err := kit.GlobalCache.Exists(ctx, nonceCacheKeyPrefix+appID+":"+nonce)
	require.NoError(t, err)
	require.False(t, exists, "nonce 不应写入通用内存缓存")

	globalNonceCache.mu.RLock()
	_, inDedicatedStore := globalNonceCache.nonces[appID+":"+nonce]
	globalNonceCache.mu.RUnlock()
	require.True(t, inDedicatedStore, "nonce 应写入专用 nonce store")

	// 第二次：重放，应拒绝
	ok = checkAndSetNonce(ctx, appID, nonce)
	require.False(t, ok, "重复 nonce 应返回 false（防重放）")
}

// TestCheckAndSetNonceFallsBackWhenGlobalCacheNil 验证共享缓存未初始化时，
// 回退到进程内 nonceCache，仍提供单实例防重放（与既有行为一致）。
func TestCheckAndSetNonceFallsBackWhenGlobalCacheNil(t *testing.T) {
	oldCache := kit.GlobalCache
	kit.GlobalCache = nil
	t.Cleanup(func() { kit.GlobalCache = oldCache })

	globalNonceCache.mu.Lock()
	globalNonceCache.nonces = make(map[string]int64)
	globalNonceCache.mu.Unlock()

	appID := "app-fallback"
	nonce := "nonce-fallback-" + t.Name()

	require.True(t, checkAndSetNonce(context.Background(), appID, nonce), "首次应通过")
	require.False(t, checkAndSetNonce(context.Background(), appID, nonce), "重放应拒绝")

	// 回退路径下 nonce 应落在进程内缓存
	globalNonceCache.mu.RLock()
	_, ok := globalNonceCache.nonces[appID+":"+nonce]
	globalNonceCache.mu.RUnlock()
	require.True(t, ok, "回退路径应写入进程内 nonceCache")
}

// TestCheckAndSetNonceDistinctKeysIndependent 验证不同 appID/nonce 互不影响。
func TestCheckAndSetNonceDistinctKeysIndependent(t *testing.T) {
	oldCache := kit.GlobalCache
	kit.GlobalCache = kit.NewCacheManager(kit.NewMemoryCache(), nil)
	t.Cleanup(func() { kit.GlobalCache = oldCache })

	ctx := context.Background()
	require.True(t, checkAndSetNonce(ctx, "app-a", "n-1"))
	require.True(t, checkAndSetNonce(ctx, "app-a", "n-2"), "不同 nonce 应独立通过")
	require.True(t, checkAndSetNonce(ctx, "app-b", "n-1"), "不同 appID 应独立通过")
	require.False(t, checkAndSetNonce(ctx, "app-a", "n-1"), "原 nonce 重放应拒绝")
}

// TestCheckAndSetNonceSharedCacheExpiryAllowsReentry 验证共享缓存 TTL 过期后可重新记录。
func TestCheckAndSetNonceSharedCacheExpiryAllowsReentry(t *testing.T) {
	// 用极短 TTL 的独立缓存实例，避免改动全局 NonceCacheExpiry 常量
	cache := kit.NewMemoryCache()
	cm := kit.NewCacheManager(cache, nil)
	oldCache := kit.GlobalCache
	kit.GlobalCache = cm
	t.Cleanup(func() { kit.GlobalCache = oldCache })

	ctx := context.Background()
	key := nonceCacheKeyPrefix + "app-exp:n"
	// 直接通过短 TTL SetNX 验证过期语义（checkAndSetNonce 使用固定 NonceCacheExpiry，
	// 这里仅验证底层共享缓存的过期-重入行为，作为防重放窗口正确性的回归保障）
	ok, err := cm.SetNX(ctx, key, "1", 50*time.Millisecond)
	require.NoError(t, err)
	require.True(t, ok)

	ok, err = cm.SetNX(ctx, key, "1", 50*time.Millisecond)
	require.NoError(t, err)
	require.False(t, ok)

	time.Sleep(80 * time.Millisecond)

	ok, err = cm.SetNX(ctx, key, "1", 50*time.Millisecond)
	require.NoError(t, err)
	require.True(t, ok, "过期后应可重新记录")
}

func TestNonceCacheStatsReportsUsageAndCapacity(t *testing.T) {
	cache := newNonceCache(3)
	now := time.Now().Unix()

	require.True(t, cache.CheckAndSet("app:n1", now+60))
	require.True(t, cache.CheckAndSet("app:n2", now+60))

	stats := cache.Stats()
	require.Equal(t, 2, stats.Active)
	require.Equal(t, 3, stats.MaxSize)
	require.InDelta(t, 66.6, stats.UsagePercent, 1.0)
}

func TestNonceCacheCapacityDoesNotEvictActiveNonce(t *testing.T) {
	cache := newNonceCache(1)
	now := time.Now().Unix()

	require.True(t, cache.CheckAndSet("active", now+60))
	require.False(t, cache.CheckAndSet("new", now+60))
	require.False(t, cache.CheckAndSet("active", now+60), "容量拒绝不能让有效 nonce 变得可重放")

	cache.mu.RLock()
	_, activePresent := cache.nonces["active"]
	_, newPresent := cache.nonces["new"]
	cache.mu.RUnlock()
	require.True(t, activePresent)
	require.False(t, newPresent)
}

func TestDefaultNonceStoreCapacityGuardrail(t *testing.T) {
	require.GreaterOrEqual(t, DefaultNonceStoreMaxEntries, 100000)
}

func TestGetNonceStoreStatsReportsGlobalStore(t *testing.T) {
	oldStore := globalNonceCache
	globalNonceCache = newNonceCache(5)
	t.Cleanup(func() { globalNonceCache = oldStore })

	require.True(t, globalNonceCache.CheckAndSet("app:n1", time.Now().Unix()+60))

	stats := GetNonceStoreStats()
	require.Equal(t, 1, stats.Active)
	require.Equal(t, 5, stats.MaxSize)
}

func TestNonceCacheCleanupLifecycleIsRestartable(t *testing.T) {
	cache := newNonceCache(10)
	t.Cleanup(func() {
		cache.stopCleanupTask()
		_ = cache.waitCleanupTask(context.Background())
	})

	cache.startCleanupTask()
	cache.lifecycleMu.Lock()
	firstTicker := cache.ticker
	cache.lifecycleMu.Unlock()
	require.NotNil(t, firstTicker)

	cache.startCleanupTask()
	cache.lifecycleMu.Lock()
	require.Same(t, firstTicker, cache.ticker, "repeated start must retain one worker")
	cache.lifecycleMu.Unlock()

	cache.stopCleanupTask()
	cache.stopCleanupTask()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	require.NoError(t, cache.waitCleanupTask(ctx))
	cancel()

	cache.startCleanupTask()
	cache.lifecycleMu.Lock()
	secondTicker := cache.ticker
	cache.lifecycleMu.Unlock()
	require.NotNil(t, secondTicker)
	require.NotSame(t, firstTicker, secondTicker, "a stopped worker must be replaceable")

	cache.stopCleanupTask()
	ctx, cancel = context.WithTimeout(context.Background(), time.Second)
	require.NoError(t, cache.waitCleanupTask(ctx))
	cancel()
}

func TestWaitNonceCleanupTaskNormalizesNilContext(t *testing.T) {
	cache := newNonceCache(10)
	t.Cleanup(func() {
		cache.stopCleanupTask()
		_ = cache.waitCleanupTask(context.Background())
	})
	cache.startCleanupTask()
	cache.stopCleanupTask()
	require.NoError(t, cache.waitCleanupTask(nil)) //nolint:staticcheck // verifies nil context normalization
}
