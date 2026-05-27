package core

import (
	"encoding/json"
	"time"

	"hexmlm/database/models"
)

const (
	SessionCachePrefix = "session:token:"
	SessionCacheTTL    = 2 * time.Minute // 心跳间隔的2倍
)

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
	if err := DB.Where("session_token = ?", token).First(&session).Error; err != nil {
		return nil, err
	}

	// 3. 写入缓存
	if Cache != nil {
		if data, err := json.Marshal(session); err == nil {
			Cache.Set(cacheKey, string(data), SessionCacheTTL)
		}
	}

	return &session, nil
}

// UpdateSessionCache 更新会话缓存（心跳时调用）
func UpdateSessionCache(session *models.Session) {
	if Cache != nil {
		cacheKey := SessionCachePrefix + session.SessionToken
		if data, err := json.Marshal(session); err == nil {
			Cache.Set(cacheKey, string(data), SessionCacheTTL)
		}
	}
}

// DeleteSessionCache 删除会话缓存（登出时调用）
func DeleteSessionCache(token string) {
	if Cache != nil {
		Cache.Delete(SessionCachePrefix + token)
	}
}
