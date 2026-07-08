package services

import (
	"context"
	"testing"
	"time"

	"hexlm/internal/kit"

	"github.com/stretchr/testify/require"
)

func useClientQueryMemoryCache(t *testing.T) {
	t.Helper()

	oldGlobalCache := kit.GlobalCache
	kit.GlobalCache = kit.NewCacheManager(kit.NewMemoryCache(), nil)
	t.Cleanup(func() {
		if kit.GlobalCache != nil {
			_ = kit.GlobalCache.Close()
		}
		kit.GlobalCache = oldGlobalCache
	})
}

func seedClientQueryCache(t *testing.T, key string, value any) {
	t.Helper()

	require.NotNil(t, kit.GlobalCache)
	require.NoError(t, kit.GlobalCache.Set(context.Background(), key, value, time.Minute))
}

func requireClientQueryCacheMissing(t *testing.T, key string) {
	t.Helper()

	require.NotNil(t, kit.GlobalCache)
	exists, err := kit.GlobalCache.Exists(context.Background(), key)
	require.NoError(t, err)
	require.False(t, exists)
}
