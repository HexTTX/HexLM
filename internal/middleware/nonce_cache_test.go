package middleware

import (
	"context"
	"testing"
	"time"

	"hexlm/internal/kit"

	"github.com/stretchr/testify/require"
)

// TestCheckAndSetNonceUsesSharedCache 验证 nonce 防重放接入共享缓存后的行为：
//   - kit.GlobalCache 可用时，走 SetNX 原子路径（跨实例防重放的基础）；
//   - 同一 (appID, nonce) 第二次调用必须返回 false；
//   - nonce 落在 kit.GlobalCache，而非进程内 globalNonceCache（证明走了共享路径）。
func TestCheckAndSetNonceUsesSharedCache(t *testing.T) {
	// 保存并替换全局缓存为全新内存实例
	oldCache := kit.GlobalCache
	kit.GlobalCache = kit.NewCacheManager(kit.NewMemoryCache(), nil)
	t.Cleanup(func() { kit.GlobalCache = oldCache })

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

	// 共享缓存中应存在该 nonce
	exists, err := kit.GlobalCache.Exists(ctx, nonceCacheKeyPrefix+appID+":"+nonce)
	require.NoError(t, err)
	require.True(t, exists, "nonce 应已写入共享缓存")

	// 进程内兜底缓存不应包含该 nonce（证明走了共享路径而非回退）
	globalNonceCache.mu.RLock()
	_, inFallback := globalNonceCache.nonces[appID+":"+nonce]
	globalNonceCache.mu.RUnlock()
	require.False(t, inFallback, "不应回退到进程内缓存")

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
