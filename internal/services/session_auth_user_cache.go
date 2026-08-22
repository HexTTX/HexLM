package services

import (
	"errors"

	"hexlm/database/core"
	"hexlm/database/models"

	"gorm.io/gorm"
)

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

	var user models.LicenseUser
	if err := db.
		Select("user_id", "app_id", "username", "status", "balance_time", "balance_points", "is_permanent", "is_unlimited_points").
		Where("user_id = ? AND app_id = ?", userID, appID).
		First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			core.InvalidateSessionAuthUserCache(appID, userID)
		}
		return nil
	}

	core.SetSessionAuthUserCache(&user)
	return &user
}

func invalidateSessionAuthUserCache(appID, userID string) {
	core.InvalidateSessionAuthUserCache(appID, userID)
}

func invalidateSessionAuthUserCaches(users []models.LicenseUser) {
	for i := range users {
		invalidateSessionAuthUserCache(users[i].AppID, users[i].UserID)
	}
}
