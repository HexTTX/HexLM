package core

import (
	"encoding/json"
	"time"

	"hexmlm/database/models"
)

const (
	UserCachePrefix  = "user:info:"
	UserCacheTTL     = 2 * time.Minute
	AdminCachePrefix = "admin:info:"
	AdminCacheTTL    = 5 * time.Minute
	AgentCachePrefix = "agent:info:"
	AgentCacheTTL    = 5 * time.Minute
)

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
					Cache.Set(cacheKey, string(data), UserCacheTTL)
				}
			}
		}
	}

	return result, nil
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
			Cache.Set(cacheKey, string(data), AdminCacheTTL)
		}
	}

	return &user, nil
}

// RefreshAdminCache 刷新管理员缓存
func RefreshAdminCache(userID string) {
	if Cache != nil {
		Cache.Delete(AdminCachePrefix + userID)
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
			Cache.Set(cacheKey, string(data), AgentCacheTTL)
		}
	}

	return &agent, nil
}

// RefreshAgentCache 刷新代理商缓存
func RefreshAgentCache(agentID string) {
	if Cache != nil {
		Cache.Delete(AgentCachePrefix + agentID)
	}
}
