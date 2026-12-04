package kit

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestCompareAndDeleteHonorsLockOwnerToken(t *testing.T) {
	ctx := context.Background()

	t.Run("memory", func(t *testing.T) {
		cache := NewMemoryCache()
		tokenA := NewLockToken()
		tokenB := NewLockToken()
		require.NotEqual(t, tokenA, tokenB)

		ok, err := cache.SetNX(ctx, "lock:1", tokenA, time.Minute)
		require.NoError(t, err)
		require.True(t, ok)

		// Wrong token must leave the lock intact.
		deleted, err := cache.CompareAndDelete(ctx, "lock:1", tokenB)
		require.NoError(t, err)
		require.False(t, deleted)
		exists, err := cache.Exists(ctx, "lock:1")
		require.NoError(t, err)
		require.True(t, exists)

		// Matching token releases the lock.
		ReleaseLock(ctx, cache, "lock:1", tokenA)
		exists, err = cache.Exists(ctx, "lock:1")
		require.NoError(t, err)
		require.False(t, exists)
	})

	t.Run("redis", func(t *testing.T) {
		mr := miniredis.RunT(t)
		client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
		t.Cleanup(func() { _ = client.Close() })
		cache := &RedisCache{client: client}

		tokenA := NewLockToken()
		tokenB := NewLockToken()

		ok, err := cache.SetNX(ctx, "lock:redis", tokenA, time.Minute)
		require.NoError(t, err)
		require.True(t, ok)

		// Mismatched owner token must not delete the lock in Redis.
		deleted, err := cache.CompareAndDelete(ctx, "lock:redis", tokenB)
		require.NoError(t, err)
		require.False(t, deleted)
		exists, err := cache.Exists(ctx, "lock:redis")
		require.NoError(t, err)
		require.True(t, exists)

		// Matching owner token atomically deletes the lock.
		deleted, err = cache.CompareAndDelete(ctx, "lock:redis", tokenA)
		require.NoError(t, err)
		require.True(t, deleted)
		exists, err = cache.Exists(ctx, "lock:redis")
		require.NoError(t, err)
		require.False(t, exists)
	})
}
