/******************************************************************************
 *  File: database/core/session_cache.go
 *  Description: Core database for session, exposing GetSessionByToken, UpdateSessionCache, DeleteSessionCache
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package core

const (
	SessionCachePrefix = "session:token:"
)

// DeleteSessionCache 删除会话缓存（登出时调用）
func DeleteSessionCache(token string) {
	if Cache != nil {
		cacheDeleteBestEffort(SessionCachePrefix+token, "session")
	}
}
