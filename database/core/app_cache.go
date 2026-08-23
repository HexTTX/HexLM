/******************************************************************************
 *  File: database/core/app_cache.go
 *  Description: Core database for application, providing appConfigCacheEntry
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
	"time"

	"hexlm/database/models"
)

const (
	AppCachePrefix = "app:config:"
	AppCacheTTL    = 5 * time.Minute
)

type appConfigCacheEntry struct {
	models.App

	// models.App intentionally hides private keys from public JSON responses.
	// This cache is internal to ClientAuth, so it must carry the decrypted
	// private key required by static/dynamic request decryption.
	X25519PrivateKey string `json:"x25519_private_key,omitempty"`
}

// GetAppConfig 获取应用配置（带缓存）
func GetAppConfig(appID string) (*models.App, error) {
	cacheKey := AppCachePrefix + appID

	// 1. 尝试从缓存获取
	if Cache != nil {
		cached, err := Cache.Get(cacheKey)
		if err == nil && cached != "" {
			if app, ok := decodeCachedAppConfig(cached); ok {
				if appConfigCacheUsable(app) {
					return app, nil
				}
				_ = Cache.Delete(cacheKey)
			}
		}
	}

	// 2. 缓存未命中，从数据库查询
	var app models.App
	if err := DB.Where("app_id = ?", appID).First(&app).Error; err != nil {
		return nil, err
	}

	// 3. 写入缓存
	if Cache != nil {
		if data, err := encodeAppConfigCacheEntry(&app); err == nil {
			cacheSetBestEffort(cacheKey, string(data), "app_config", AppCacheTTL)
		}
	}

	return &app, nil
}

func encodeAppConfigCacheEntry(app *models.App) ([]byte, error) {
	return json.Marshal(appConfigCacheEntry{
		App:              *app,
		X25519PrivateKey: app.X25519PrivateKey,
	})
}

func decodeCachedAppConfig(cached string) (*models.App, bool) {
	var entry appConfigCacheEntry
	if err := json.Unmarshal([]byte(cached), &entry); err != nil {
		return nil, false
	}
	entry.App.X25519PrivateKey = entry.X25519PrivateKey
	return &entry.App, true
}

func appConfigCacheUsable(app *models.App) bool {
	if app == nil {
		return false
	}
	if (app.EncryptionMode == "static" || app.EncryptionMode == "dynamic") && app.X25519PrivateKey == "" {
		return false
	}
	return true
}

// InvalidateAppConfig 使应用配置缓存失效
func InvalidateAppConfig(appID string) {
	if Cache != nil {
		cacheDeleteBestEffort(AppCachePrefix+appID, "app_config")
	}
}
