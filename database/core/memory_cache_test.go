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
