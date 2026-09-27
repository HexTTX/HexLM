/******************************************************************************
 *  File: internal/services/client_auth_logs_device.go
 *  Description: Client auth register/login log creation and per-IP success counting
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-27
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
	"fmt"
	"hexlm/database/models"
	"strings"
	"time"

	"gorm.io/gorm"
)

const clientAuthUserAppPredicate = "user_id = ? AND app_id = ?"

// UnbindDeviceInternal 提交客户端设备转绑，包含设备、次数、配额和扣费更新。
func (s *ClientAuthService) UnbindDeviceInternal(input DeviceUnbindInput) error {
	if input.User == nil {
		return gorm.ErrInvalidData
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}

	var sessionTokens []string
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		var err error
		sessionTokens, err = applyDeviceUnbindInTransaction(tx, input, now)
		return err
	}); err != nil {
		return err
	}
	deleteSessionTokenCaches(sessionTokens)
	invalidateSessionAuthUserCache(input.User.AppID, input.User.UserID)
	return nil
}

func applyDeviceUnbindInTransaction(tx *gorm.DB, input DeviceUnbindInput, now time.Time) ([]string, error) {
	if tx == nil || input.User == nil {
		return nil, gorm.ErrInvalidData
	}

	isAdminUnbind := input.UnbindType == "admin"
	if isAdminUnbind && strings.TrimSpace(input.User.DeviceID) == "" {
		return nil, ErrClientAuthUnbindDeviceNotBound
	}

	input.User.DeviceID = input.NewDeviceID
	if isAdminUnbind {
		input.User.AdminUnbindCount++
	} else {
		input.User.UnbindCountToday++
		input.User.LastUnbindAt = &now
		if err := applyDeviceUnbindCost(input.User, input.App); err != nil {
			return nil, err
		}
	}

	updates := map[string]interface{}{"device_id": input.User.DeviceID}
	if isAdminUnbind {
		updates["admin_unbind_count"] = input.User.AdminUnbindCount
	} else {
		updates["unbind_count_today"] = input.User.UnbindCountToday
		updates["last_unbind_at"] = input.User.LastUnbindAt
		updates["unbind_quota"] = input.User.UnbindQuota
		updates["balance_time"] = input.User.BalanceTime
		updates["balance_points"] = input.User.BalancePoints
	}

	if err := tx.Model(&models.LicenseUser{}).
		Where(clientAuthUserAppPredicate, input.User.UserID, input.User.AppID).
		Updates(updates).Error; err != nil {
		return nil, err
	}

	var sessionTokens []string
	if err := tx.Model(&models.Session{}).
		Where("app_id = ? AND user_id = ? AND status = ?", input.User.AppID, input.User.UserID, models.SessionStatusOnline).
		Pluck("session_token", &sessionTokens).Error; err != nil {
		return nil, err
	}
	if err := tx.Model(&models.Session{}).
		Where("app_id = ? AND user_id = ? AND status = ?", input.User.AppID, input.User.UserID, models.SessionStatusOnline).
		Update("status", models.SessionStatusOffline).Error; err != nil {
		return nil, err
	}
	return sessionTokens, nil
}

func applyDeviceUnbindCost(user *models.LicenseUser, app *models.App) error {
	if user.UnbindQuota > 0 {
		user.UnbindQuota--
		return nil
	}
	if app == nil {
		return nil
	}
	if app.UnbindCostTime > 0 {
		if user.BalanceTime < app.UnbindCostTime {
			return fmt.Errorf("时长不足，需要 %d 分钟", app.UnbindCostTime)
		}
		user.BalanceTime -= app.UnbindCostTime
	}
	if app.UnbindCost > 0 && !user.IsUnlimitedPoints {
		if user.BalancePoints < app.UnbindCost {
			return fmt.Errorf("点数不足，需要 %d 点", app.UnbindCost)
		}
		user.BalancePoints -= app.UnbindCost
	}
	return nil
}
