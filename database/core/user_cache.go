/******************************************************************************
 *  File: database/core/user_cache.go
 *  Description: Core database for user, exposing GetUserInfoBatch, GetSessionAuthUser, SetSessionAuthUserCache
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

	"hexlm/database/models"
)

const (
	UserCachePrefix            = "user:info:"
	UserCacheTTL               = 2 * time.Minute
	SessionAuthUserCachePrefix = "session:user:"
	SessionAuthUserCacheTTL    = 2 * time.Minute
	AdminCachePrefix           = "admin:info:"
	AdminCacheTTL              = 5 * time.Minute
	AgentCachePrefix           = "agent:info:"
	AgentCacheTTL              = 5 * time.Minute
)

var ErrAdminSessionInvalid = errors.New("admin session invalid")

// GetUserInfoBatch 批量获取用户信息（带缓存）
func GetUserInfoBatch(userIDs []string) (map[string]*models.LicenseUser, error) {
	result := make(map[string]*models.LicenseUser)
	missingIDs := []string{}

	// 1. 尝试从缓存批量获取
	if Cache != nil {
		for _, userID := range userIDs {
			cacheKey := UserCachePrefix + userID
			cached, err := Cache.Get(cacheKey)
			if err == nil && cached != "" {
				var user models.LicenseUser
				if err := json.Unmarshal([]byte(cached), &user); err == nil {
					result[userID] = &user
					continue
				}
			}
			missingIDs = append(missingIDs, userID)
		}
	} else {
		missingIDs = userIDs
	}

	// 2. 缓存未命中的批量查询数据库
	if len(missingIDs) > 0 {
		var users []models.LicenseUser
		if err := DB.Where("user_id IN ?", missingIDs).Find(&users).Error; err != nil {
			return nil, err
		}

		// 3. 填充结果并写入缓存
		for i := range users {
			result[users[i].UserID] = &users[i]

			// 写入缓存
			if Cache != nil {
				cacheKey := UserCachePrefix + users[i].UserID
				if data, err := json.Marshal(users[i]); err == nil {
					cacheSetBestEffort(cacheKey, string(data), "user", UserCacheTTL)
				}
			}
		}
	}

	return result, nil
}

// GetSessionAuthUser 获取会话认证所需的运行时用户字段（带缓存）。
func GetSessionAuthUser(appID, userID string) (*models.LicenseUser, error) {
	cacheKey := sessionAuthUserCacheKey(appID, userID)

	if Cache != nil {
		cached, err := Cache.Get(cacheKey)
		if err == nil && cached != "" {
			var user models.LicenseUser
			if err := json.Unmarshal([]byte(cached), &user); err == nil {
				return &user, nil
			}
			_ = Cache.Delete(cacheKey)
		}
	}

	var user models.LicenseUser
	if err := DB.
		Select("user_id", "app_id", "username", "status", "balance_time", "balance_points", "is_permanent", "is_unlimited_points").
		Where("user_id = ? AND app_id = ?", userID, appID).
		First(&user).Error; err != nil {
		return nil, err
	}

	SetSessionAuthUserCache(&user)
	return &user, nil
}

// SetSessionAuthUserCache 写入会话认证用户缓存。
func SetSessionAuthUserCache(user *models.LicenseUser) {
	if Cache == nil || user == nil || user.AppID == "" || user.UserID == "" {
		return
	}
	if data, err := json.Marshal(user); err == nil {
		_ = Cache.Set(sessionAuthUserCacheKey(user.AppID, user.UserID), string(data), SessionAuthUserCacheTTL)
	}
}

// InvalidateSessionAuthUserCache 删除会话认证用户缓存。
func InvalidateSessionAuthUserCache(appID, userID string) {
	if Cache == nil || appID == "" || userID == "" {
		return
	}
	_ = Cache.Delete(sessionAuthUserCacheKey(appID, userID))
}

func sessionAuthUserCacheKey(appID, userID string) string {
	return SessionAuthUserCachePrefix + appID + ":" + userID
}

// GetAdminInfo 获取管理员信息（带缓存）
func GetAdminInfo(userID string) (*models.User, error) {
	cacheKey := AdminCachePrefix + userID

	// 1. 尝试从缓存获取
	if Cache != nil {
		cached, err := Cache.Get(cacheKey)
		if err == nil && cached != "" {
			var user models.User
			if err := json.Unmarshal([]byte(cached), &user); err == nil {
				return &user, nil
			}
		}
	}

	// 2. 从数据库查询
	var user models.User
	if err := DB.Where("user_id = ?", userID).First(&user).Error; err != nil {
		return nil, err
	}

	// 3. 写入缓存
	if Cache != nil {
		if data, err := json.Marshal(user); err == nil {
			cacheSetBestEffort(cacheKey, string(data), "admin", AdminCacheTTL)
		}
	}

	return &user, nil
}

// EnsureAdminSessionActive verifies that an admin access token is bound to an online admin console session.
func EnsureAdminSessionActive(userID, sessionID string) error {
	userID = strings.TrimSpace(userID)
	if userID == "" || DB == nil {
		return ErrAdminSessionInvalid
	}

	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return ErrAdminSessionInvalid
	}

	result := DB.Model(&models.Session{}).
		Where("app_id = ? AND user_id = ? AND session_token = ? AND status = ?",
			models.AdminConsoleAppID, userID, sessionID, models.SessionStatusOnline).
		Update("last_heartbeat_at", time.Now())
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrAdminSessionInvalid
	}
	return nil
}

// RefreshAdminCache 刷新管理员缓存
func RefreshAdminCache(userID string) {
	if Cache != nil {
		cacheDeleteBestEffort(AdminCachePrefix+userID, "admin")
	}
}

// GetAgentInfo 获取代理商信息（带缓存）
func GetAgentInfo(agentID string) (*models.Agent, error) {
	cacheKey := AgentCachePrefix + agentID

	// 1. 尝试从缓存获取
	if Cache != nil {
		cached, err := Cache.Get(cacheKey)
		if err == nil && cached != "" {
			var agent models.Agent
			if err := json.Unmarshal([]byte(cached), &agent); err == nil {
				return &agent, nil
			}
		}
	}

	// 2. 从数据库查询
	var agent models.Agent
	if err := DB.Where("agent_id = ?", agentID).First(&agent).Error; err != nil {
		return nil, err
	}

	// 3. 写入缓存
	if Cache != nil {
		if data, err := json.Marshal(agent); err == nil {
			cacheSetBestEffort(cacheKey, string(data), "agent", AgentCacheTTL)
		}
	}

	return &agent, nil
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
