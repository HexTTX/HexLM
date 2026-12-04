/******************************************************************************
 *  File: api/system_config.go
 *  Description: HTTP API handlers for system / configuration, providing GetSystemConfigs and GetConfigValue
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

package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"hexlm/database/models"
)

const systemConfigSendFailureFormat = "发送失败: %v"

// GetSystemConfigs 获取系统配置（按类别）
func GetSystemConfigs(c *gin.Context) {
	category := c.Query("category") // email, sms, general

	configs, err := serviceProvider().SystemConfig().ListByCategory(category)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取配置失败"})
		return
	}

	// 转换为 map 格式方便前端使用
	result := make(map[string]interface{})
	for _, cfg := range configs {
		// 敏感字段脱敏
		value := cfg.Value
		if cfg.Encrypted || models.IsSensitiveSystemConfigKey(cfg.Key) {
			value = maskSystemConfigValue(value)
		}
		result[cfg.Key] = gin.H{
			"value":     value,
			"category":  cfg.Category,
			"encrypted": cfg.Encrypted,
		}
	}

	c.JSON(http.StatusOK, result)
}

func maskSystemConfigValue(value string) string {
	if value == "" {
		return ""
	}
	return "****"
}

// GetConfigValue 获取单个配置值（内部使用）
func GetConfigValue(key string) string {
	return serviceProvider().SystemConfig().GetValue(key)
}

// GetConfigValues 批量获取配置值（内部使用，走缓存与批量回源）
func GetConfigValues(keys ...string) map[string]string {
	return serviceProvider().SystemConfig().GetValues(keys...)
}
