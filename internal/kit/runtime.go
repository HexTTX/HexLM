/******************************************************************************
 *  File: internal/kit/runtime.go
 *  Description: Runtime cache access boundary
 ******************************************************************************/

package kit

// GlobalCacheManager returns the process-wide cache manager.
//
// GlobalCache remains exported for compatibility with existing integrations
// and tests; production callers should use this accessor.
func GlobalCacheManager() *CacheManager {
	return GlobalCache
}

// SetGlobalCacheManager publishes the process-wide cache manager.
// Cache lifecycle ownership remains with the caller replacing the backend.
func SetGlobalCacheManager(cache *CacheManager) {
	GlobalCache = cache
}
