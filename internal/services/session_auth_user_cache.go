/******************************************************************************
 *  File: internal/services/session_auth_user_cache.go
 *  Description: Business service for session / authentication / user, with helper functions
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-08
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package services

import (
	"errors"
	"sync"

	"hexlm/database/core"
	"hexlm/database/models"

	"gorm.io/gorm"
)

var sessionAuthCacheGenerations struct {
	sync.RWMutex
	values map[string]uint64
}

func init() {
	sessionAuthCacheGenerations.values = make(map[string]uint64)
}

func refreshSessionAuthUserCache(db *gorm.DB, appID, userID string) *models.LicenseUser {
	if core.Cache == nil || appID == "" || userID == "" {
		return nil
	}
	if db == nil {
		db = selectServiceDB()
	}
	if db == nil {
		return nil
	}
	cacheKey := appID + ":" + userID
	sessionAuthCacheGenerations.RLock()
	generation := sessionAuthCacheGenerations.values[cacheKey]
	sessionAuthCacheGenerations.RUnlock()

	var user models.LicenseUser
	if err := db.
		Select("user_id", "app_id", "username", "status", "balance_time", "balance_points", "is_permanent", "is_unlimited_points").
		Where("user_id = ? AND app_id = ?", userID, appID).
		First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			invalidateSessionAuthUserCache(appID, userID)
		}
		return nil
	}

	sessionAuthCacheGenerations.Lock()
	defer sessionAuthCacheGenerations.Unlock()
	if sessionAuthCacheGenerations.values[cacheKey] != generation {
		return nil
	}
	core.SetSessionAuthUserCache(&user)
	return &user
}

func invalidateSessionAuthUserCache(appID, userID string) {
	if appID == "" || userID == "" {
		return
	}
	cacheKey := appID + ":" + userID
	sessionAuthCacheGenerations.Lock()
	sessionAuthCacheGenerations.values[cacheKey]++
	defer sessionAuthCacheGenerations.Unlock()
	core.InvalidateSessionAuthUserCache(appID, userID)
}

func invalidateSessionAuthUserCaches(users []models.LicenseUser) {
	for i := range users {
		invalidateSessionAuthUserCache(users[i].AppID, users[i].UserID)
	}
}
