/******************************************************************************
 *  File: database/core/memory_cache_test.go
 *  Description: Unit tests for memory_cache module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-29
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package core

import (
	"container/list"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestMemoryCacheDeleteByPatternSupportsWildcardSuffix(t *testing.T) {
	memoryCache = &MemoryCache{
		items:   make(map[string]*list.Element),
		lruList: list.New(),
		maxSize: 32,
	}

	require.NoError(t, MemoryCacheSet("products:app-1::all::1:20", map[string]any{"total": 1}, time.Minute))
	require.NoError(t, MemoryCacheSet("products:app-1:active::1:20", map[string]any{"total": 2}, time.Minute))
	require.NoError(t, MemoryCacheSet("products:app-2::all::1:20", map[string]any{"total": 3}, time.Minute))

	require.NoError(t, MemoryCacheDeleteByPattern("products:app-1:*"))

	exists, err := MemoryCacheExists("products:app-1::all::1:20")
	require.NoError(t, err)
	require.False(t, exists)

	exists, err = MemoryCacheExists("products:app-1:active::1:20")
	require.NoError(t, err)
	require.False(t, exists)

	exists, err = MemoryCacheExists("products:app-2::all::1:20")
	require.NoError(t, err)
	require.True(t, exists)
}

func TestMemoryCacheCleanupIntervalFallsBackForNonPositiveValues(t *testing.T) {
	for _, configured := range []time.Duration{0, -time.Second} {
		require.Equal(t, defaultMemoryCacheCleanupInterval, normalizeMemoryCacheCleanupInterval(configured))
	}
}

func TestMemoryCacheEvictsLeastRecentlyUsedItemWhenFull(t *testing.T) {
	memoryCache = &MemoryCache{
		items:   make(map[string]*list.Element),
		lruList: list.New(),
		maxSize: 2,
	}

	require.NoError(t, MemoryCacheSet("cache:a", map[string]any{"value": "a"}, time.Minute))
	require.NoError(t, MemoryCacheSet("cache:b", map[string]any{"value": "b"}, time.Minute))

	var loaded map[string]any
	require.NoError(t, MemoryCacheGet("cache:a", &loaded), "读取 cache:a 后它应成为最近使用项")

	require.NotPanics(t, func() {
		require.NoError(t, MemoryCacheSet("cache:c", map[string]any{"value": "c"}, time.Minute))
	})

	exists, err := MemoryCacheExists("cache:a")
	require.NoError(t, err)
	require.True(t, exists)

	exists, err = MemoryCacheExists("cache:b")
	require.NoError(t, err)
	require.False(t, exists)

	exists, err = MemoryCacheExists("cache:c")
	require.NoError(t, err)
	require.True(t, exists)
}

func TestMemoryCachePressureStatsCountsRuntimePrefixes(t *testing.T) {
	memoryCache = &MemoryCache{
		items:   make(map[string]*list.Element),
		lruList: list.New(),
		maxSize: 10,
	}

	require.NoError(t, MemoryCacheSet(SessionCachePrefix+"token-a", "session-a", time.Minute))
	require.NoError(t, MemoryCacheSet(SessionCachePrefix+"token-b", "session-b", time.Minute))
	require.NoError(t, MemoryCacheSet(SessionAuthUserCachePrefix+"app:user", "user", time.Minute))
	require.NoError(t, MemoryCacheSet(AppCachePrefix+"app", "app", time.Minute))
	require.NoError(t, MemoryCacheSet("other:key", "other", time.Minute))

	stats := GetMemoryCachePressureStats(
		SessionCachePrefix,
		SessionAuthUserCachePrefix,
		AppCachePrefix,
	)

	require.True(t, stats.Enabled)
	require.Equal(t, 5, stats.TotalItems)
	require.Equal(t, 5, stats.ActiveItems)
	require.Equal(t, 10, stats.MaxSize)
	require.Equal(t, 2, stats.PrefixCounts[SessionCachePrefix])
	require.Equal(t, 1, stats.PrefixCounts[SessionAuthUserCachePrefix])
	require.Equal(t, 1, stats.PrefixCounts[AppCachePrefix])
}

func BenchmarkMemoryCacheInterfaceRoundTrip(b *testing.B) {
	memoryCache = &MemoryCache{
		items:   make(map[string]*list.Element),
		lruList: list.New(),
		maxSize: 1,
	}
	cache := &MemoryCacheInterface{cache: memoryCache}
	value := `{"name":"cached","count":2}`
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := cache.Set("benchmark-key", value, time.Minute); err != nil {
			b.Fatal(err)
		}
		if _, err := cache.Get("benchmark-key"); err != nil {
			b.Fatal(err)
		}
	}
}
