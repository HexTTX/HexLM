package core

import (
	"encoding/json"
	"time"

	"hexlm/database/models"
)

const (
	CloudConfigCachePrefix = "cloud:config:"
	CloudConfigCacheTTL    = 10 * time.Minute
)

// GetCloudConfigs 获取云配置（带缓存）
func GetCloudConfigs(appID string) ([]models.CloudConfig, error) {
	cacheKey := CloudConfigCachePrefix + appID

	// 1. 尝试从缓存获取
	if Cache != nil {
		cached, err := Cache.Get(cacheKey)
		if err == nil && cached != "" {
			var configs []models.CloudConfig
			if err := json.Unmarshal([]byte(cached), &configs); err == nil {
				return configs, nil
			}
		}
	}

	// 2. 缓存未命中，从数据库查询
	var configs []models.CloudConfig
	if err := DB.Where("app_id = ? AND client_visible_key IS NOT NULL", appID).
		Order("client_visible_key ASC, id ASC").
		Find(&configs).Error; err != nil {
		return nil, err
	}

	// 3. 写入缓存
	if Cache != nil {
		if data, err := json.Marshal(configs); err == nil {
			cacheSetBestEffort(cacheKey, string(data), "cloud_config", CloudConfigCacheTTL)
		}
	}

	return configs, nil
}

// InvalidateCloudConfigs 使云配置缓存失效
func InvalidateCloudConfigs(appID string) {
	if Cache != nil {
		cacheDeleteBestEffort(CloudConfigCachePrefix+appID, "cloud_config")
	}
}
