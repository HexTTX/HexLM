/******************************************************************************
 *  File: internal/kit/runtime_test.go
 *  Description: Unit tests for runtime helpers
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-30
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
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGlobalCacheManagerAccessorPublishesRuntimeHandle(t *testing.T) {
	previous := GlobalCache
	t.Cleanup(func() { GlobalCache = previous })

	cache := NewCacheManager(NewMemoryCache(), nil)
	SetGlobalCacheManager(cache)

	require.Same(t, cache, GlobalCacheManager())
	SetGlobalCacheManager(nil)
	require.Nil(t, GlobalCacheManager())
	_ = cache.Close()
}
