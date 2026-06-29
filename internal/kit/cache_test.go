package kit

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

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
