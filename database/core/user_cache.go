/******************************************************************************
 *  File: database/core/user_cache.go
 *  Description: Core database for admin and agent caches, exposing GetAdminInfo, EnsureAdminSessionActive, GetAgentInfo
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
	"strings"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"gorm.io/gorm"
)

const (
	AdminCachePrefix              = "admin:info:"
	AdminCacheTTL                 = 5 * time.Minute
	AgentCachePrefix              = "agent:info:"
	AgentCacheTTL                 = 5 * time.Minute
	AdminSessionHeartbeatThrottle = time.Minute
	userCacheTTLJitterFraction    = 0.10
)

var (
	ErrAdminSessionInvalid = errors.New("admin session invalid")
	adminInfoFlight        kit.Singleflight[models.User]
	agentInfoFlight        kit.Singleflight[models.Agent]
)

// GetAdminInfo 获取管理员信息（带缓存与单飞抑制）
func GetAdminInfo(userID string) (*models.User, error) {
	cacheKey := AdminCachePrefix + userID

	// 1. 尝试从缓存获取
	if Cache != nil {
		if user, ok := loadCachedModel[models.User](cacheKey); ok {
			return user, nil
		}
	}

	// 2. 并发回源走 singleflight，避免缓存失效瞬间同一账号重复击穿 DB
	user, err := adminInfoFlight.Do(userID, func() (models.User, error) {
		if Cache != nil {
			if cached, ok := loadCachedModel[models.User](cacheKey); ok {
				return *cached, nil
			}
		}
		var loaded models.User
		if err := DB.Where("user_id = ?", userID).First(&loaded).Error; err != nil {
			return models.User{}, err
		}
		cacheModel(cacheKey, &loaded, "admin", kit.JitterDuration(AdminCacheTTL, userCacheTTLJitterFraction))
		return loaded, nil
	})
	if err != nil {
		return nil, err
	}
	copied := user
	return &copied, nil
}

// EnsureAdminSessionActive verifies that an admin access token is bound to an online admin console session.
// Heartbeat writes are throttled so read-only GET traffic does not contend on SQLite's single writer.
func EnsureAdminSessionActive(userID, sessionID string) error {
	userID = strings.TrimSpace(userID)
	if userID == "" || DB == nil {
		return ErrAdminSessionInvalid
	}

	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return ErrAdminSessionInvalid
	}

	now := time.Now()
	ttl := config.GetJWTRefreshTokenExpire()
	if ttl <= 0 {
		ttl = 7 * 24 * time.Hour
	}

	var session models.Session
	err := DB.Select("session_id", "last_heartbeat_at").
		Where("app_id = ? AND user_id = ? AND session_token = ? AND status = ? AND last_heartbeat_at >= ?",
			models.AdminConsoleAppID, userID, sessionID, models.SessionStatusOnline, now.Add(-ttl)).
		First(&session).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrAdminSessionInvalid
		}
		return err
	}

	if now.Sub(session.LastHeartbeatAt) >= AdminSessionHeartbeatThrottle {
		_ = DB.Model(&models.Session{}).
			Where("session_id = ? AND status = ? AND last_heartbeat_at <= ?",
				session.SessionID, models.SessionStatusOnline, now.Add(-AdminSessionHeartbeatThrottle)).
			Update("last_heartbeat_at", now).Error
	}
	return nil
}

// RefreshAdminCache 刷新管理员缓存
func RefreshAdminCache(userID string) {
	if Cache != nil {
		cacheDeleteBestEffort(AdminCachePrefix+userID, "admin")
	}
}

// GetAgentInfo 获取代理商信息（带缓存与单飞抑制）
func GetAgentInfo(agentID string) (*models.Agent, error) {
	cacheKey := AgentCachePrefix + agentID

	// 1. 尝试从缓存获取
	if Cache != nil {
		if agent, ok := loadCachedModel[models.Agent](cacheKey); ok {
			return agent, nil
		}
	}

	// 2. 并发回源走 singleflight，写入带抖动 TTL 避免同批过期
	agent, err := agentInfoFlight.Do(agentID, func() (models.Agent, error) {
		if Cache != nil {
			if cached, ok := loadCachedModel[models.Agent](cacheKey); ok {
				return *cached, nil
			}
		}
		var loaded models.Agent
		if err := DB.Where("agent_id = ?", agentID).First(&loaded).Error; err != nil {
			return models.Agent{}, err
		}
		cacheModel(cacheKey, &loaded, "agent", kit.JitterDuration(AgentCacheTTL, userCacheTTLJitterFraction))
		return loaded, nil
	})
	if err != nil {
		return nil, err
	}
	copied := agent
	return &copied, nil
}

// GetAgentInfoFresh loads the agent from the authoritative store without using
// the best-effort cache. Authorization middleware uses this path so revocations
// and ownership changes take effect on the next request.
func GetAgentInfoFresh(agentID string) (*models.Agent, error) {
	var agent models.Agent
	if err := DB.Where("agent_id = ?", agentID).First(&agent).Error; err != nil {
		return nil, err
	}
	return &agent, nil
}

// RefreshAgentCache 刷新代理商缓存
func RefreshAgentCache(agentID string) {
	if Cache != nil {
		cacheDeleteBestEffort(AgentCachePrefix+agentID, "agent")
	}
}

func loadCachedModel[T any](cacheKey string) (*T, bool) {
	if Cache == nil {
		return nil, false
	}
	cached, err := Cache.Get(cacheKey)
	if err != nil || cached == "" {
		return nil, false
	}
	var value T
	if err := json.Unmarshal([]byte(cached), &value); err != nil {
		return nil, false
	}
	return &value, true
}

func cacheModel[T any](cacheKey string, value *T, category string, ttl time.Duration) {
	if Cache == nil || value == nil {
		return
	}
	if data, err := json.Marshal(value); err == nil {
		cacheSetBestEffort(cacheKey, string(data), category, ttl)
	}
}
