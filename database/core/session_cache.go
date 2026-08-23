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

import (
	"encoding/json"
	"errors"
	"time"

	"hexlm/database/models"
)

const (
	SessionCachePrefix = "session:token:"
	SessionCacheTTL    = 2 * time.Minute // 心跳间隔的2倍
)

const sessionRuntimeSelectColumns = "session_id, created_at, app_id, user_id, session_token, device_id, device_info, ip, last_heartbeat_at, last_settled_at, status"

// GetSessionByToken 通过令牌获取会话（带缓存）
func GetSessionByToken(token string) (*models.Session, error) {
	cacheKey := SessionCachePrefix + token

	// 1. 尝试从缓存获取
	if Cache != nil {
		cached, err := Cache.Get(cacheKey)
		if err == nil && cached != "" {
			var session models.Session
			if err := json.Unmarshal([]byte(cached), &session); err == nil {
				return &session, nil
			}
		}
	}

	// 2. 缓存未命中，从数据库查询
	var session models.Session
	if err := DB.
		Select(sessionRuntimeSelectColumns).
		Where("session_token = ?", token).
		First(&session).Error; err != nil {
		return nil, err
	}

	// 3. 写入缓存
	if Cache != nil {
		if data, err := json.Marshal(session); err == nil {
			cacheSetBestEffort(cacheKey, string(data), "session", SessionCacheTTL)
		}
	}

	return &session, nil
}

// UpdateSessionCache 更新会话缓存（心跳时调用）。
func UpdateSessionCache(session *models.Session) error {
	if session == nil {
		return errors.New("session is required")
	}
	if Cache == nil {
		return nil
	}

	data, err := json.Marshal(session)
	if err != nil {
		return err
	}
	return Cache.Set(SessionCachePrefix+session.SessionToken, string(data), SessionCacheTTL)
}

// DeleteSessionCache 删除会话缓存（登出时调用）
func DeleteSessionCache(token string) {
	if Cache != nil {
		cacheDeleteBestEffort(SessionCachePrefix+token, "session")
	}
}
