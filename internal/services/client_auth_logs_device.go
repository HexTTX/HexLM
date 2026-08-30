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
	"encoding/json"
	"fmt"
	"hexlm/database/models"
	"hexlm/internal/biztime"
	"hexlm/internal/kit"
	"hexlm/internal/kit/queue"
	"strings"
	"time"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

func (s *ClientAuthService) CreateRegisterLog(input RegisterLogInput) error {
	registerLog := models.RegisterLog{
		AppID:         input.AppID,
		UserID:        input.UserID,
		Username:      input.Username,
		Email:         input.Email,
		Phone:         input.Phone,
		DeviceID:      input.DeviceID,
		IP:            input.IP,
		UserAgent:     input.UserAgent,
		DeviceInfo:    input.DeviceInfo,
		ClientIP:      input.ClientIP,
		ClientVersion: input.ClientVersion,
		Status:        input.Status,
		ErrorMsg:      input.ErrorMsg,
	}

	return s.db.Create(&registerLog).Error
}

// CountSuccessfulRegistrationsByIP counts successful registrations since the
// supplied boundary for one application and client IP.
func (s *ClientAuthService) CountSuccessfulRegistrationsByIP(appID, ip string, since time.Time) (int64, error) {
	var count int64
	err := s.db.Model(&models.RegisterLog{}).
		Where("app_id = ? AND ip = ? AND status = ? AND created_at >= ?", appID, ip, "success", since).
		Count(&count).Error
	return count, err
}

// CreateLoginLog 创建客户端登录日志。
func (s *ClientAuthService) CreateLoginLog(input LoginLogInput) error {
	queued, err := enqueueClientLoginLogTask(input)
	if queued && err == nil {
		return nil
	}
	if err != nil {
		kit.Logger.Warn("客户端登录日志入队失败，回退同步写入",
			zap.String("app_id", input.AppID),
			zap.String("user_id", input.UserID),
			zap.Error(err))
	}
	return s.createLoginLogWithSQLiteWriteAdmission(input)
}

// CreateLoginLogWithSQLiteWriteAdmissionHeld writes a login audit entry while
// the caller owns the shared SQLite permit for the enclosing mutation.
func (s *ClientAuthService) CreateLoginLogWithSQLiteWriteAdmissionHeld(input LoginLogInput) error {
	if !kit.SQLiteWriteAdmissionHeld() {
		return ErrSQLiteWriteAdmissionNotHeld
	}
	return s.persistLoginLog(input)
}

func (s *ClientAuthService) createLoginLogWithSQLiteWriteAdmission(input LoginLogInput) error {
	release, acquired := kit.TryAcquireSQLiteWriteAdmissionFor(kit.SQLiteWriteAdmissionOperationClientLoginAudit)
	if !acquired {
		return ErrSQLiteWriteAdmissionBusy
	}
	defer release()
	return s.persistLoginLog(input)
}

func (s *ClientAuthService) persistLoginLog(input LoginLogInput) error {
	loginLog := models.LoginLog{
		AppID:         input.AppID,
		UserID:        input.UserID,
		Username:      input.Username,
		DeviceID:      input.DeviceID,
		IP:            input.IP,
		UserAgent:     input.UserAgent,
		DeviceInfo:    input.DeviceInfo,
		ClientIP:      input.ClientIP,
		ClientVersion: input.ClientVersion,
		LoginMethod:   input.LoginMethod,
		Status:        input.Status,
		ErrorMsg:      input.ErrorMsg,
	}

	startedAt := time.Now()
	err := s.db.Create(&loginLog).Error
	kit.RecordSQLiteWriteAdmissionTransaction(kit.SQLiteWriteAdmissionOperationClientLoginAudit, time.Since(startedAt))
	return err
}

// RegisterClientLoginLogQueueHandler registers the client login-log queue handler.
func RegisterClientLoginLogQueueHandler() error {
	return queue.RegisterHandler(ClientLoginLogTaskType, handleClientLoginLogTask)
}

func handleClientLoginLogTask(task queue.Task) error {
	var input LoginLogInput
	if err := json.Unmarshal(task.Payload, &input); err != nil {
		return err
	}
	return NewClientAuthService(selectServiceDB()).createLoginLogWithSQLiteWriteAdmission(input)
}

// CreateAuthQueryLog 创建客户端授权查询日志。
func (s *ClientAuthService) CreateAuthQueryLog(input AuthQueryLogInput) error {
	target := input.Target
	if input.QueryType == "card" {
		target = kit.MaskCardCredential(target)
	}

	queryLog := models.AuthQueryLog{
		AppID:         input.AppID,
		QueryType:     input.QueryType,
		Target:        target,
		DeviceID:      input.DeviceID,
		DeviceInfo:    input.DeviceInfo,
		IP:            input.IP,
		UserAgent:     input.UserAgent,
		ClientVersion: input.ClientVersion,
		Status:        input.Status,
		ErrorMsg:      input.ErrorMsg,
		UserID:        input.UserID,
		Username:      input.Username,
		BalanceTime:   input.BalanceTime,
		BalancePoints: input.BalancePoints,
	}

	return s.db.Create(&queryLog).Error
}

// FindQueryAccount 查询客户端授权查询使用的账号。
func (s *ClientAuthService) FindQueryAccount(appID, username string) (*models.LicenseUser, error) {
	var user models.LicenseUser
	if err := s.db.Where("app_id = ? AND username = ?", appID, username).First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

// TouchAccountQueryAt 更新账号最后查询时间。
func (s *ClientAuthService) TouchAccountQueryAt(user *models.LicenseUser, now time.Time) error {
	if user == nil {
		return gorm.ErrInvalidData
	}
	if now.IsZero() {
		now = time.Now()
	}
	return s.db.Model(user).Update("last_query_at", now).Error
}

// FindQueryCard 查询客户端授权查询使用的卡密。
func (s *ClientAuthService) FindQueryCard(appID, code string) (*models.Card, error) {
	var card models.Card
	if err := s.db.Where("app_id = ? AND code = ?", appID, code).First(&card).Error; err != nil {
		return nil, err
	}
	return &card, nil
}

// TouchCardQueryAt 更新卡密最后查询时间。
func (s *ClientAuthService) TouchCardQueryAt(card *models.Card, now time.Time) error {
	if card == nil {
		return gorm.ErrInvalidData
	}
	if now.IsZero() {
		now = time.Now()
	}
	return s.db.Model(card).Update("last_query_at", now).Error
}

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

// CheckDeviceUnbindLimit 检查客户端设备转绑当日次数限制。
func (s *ClientAuthService) CheckDeviceUnbindLimit(input DeviceUnbindLimitInput) (bool, error) {
	return checkDeviceUnbindLimit(s.db, input)
}

func checkDeviceUnbindLimit(db *gorm.DB, input DeviceUnbindLimitInput) (bool, error) {
	if db == nil || input.App == nil {
		return false, gorm.ErrInvalidData
	}
	if input.App.MaxUnbindsDaily <= 0 {
		return true, nil
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}

	todayStart := biztime.GetBizDayStart(now)
	var count int64
	if err := db.Model(&models.UnbindLog{}).
		Where("license_user_id = ? AND created_at >= ?", input.UserID, todayStart).
		Count(&count).Error; err != nil {
		return false, err
	}
	if count >= int64(input.App.MaxUnbindsDaily) {
		return false, deviceUnbindLimitReachedError{maxDaily: input.App.MaxUnbindsDaily}
	}

	return true, nil
}

// isUserExpired 检查用户是否过期
func (s *ClientAuthService) isUserExpired(user *models.LicenseUser, app *models.App) bool {
	if user.Status == models.UserStatusExpired &&
		(app.BillingMode != "points" || !user.IsUnlimitedPoints) &&
		(app.BillingMode == "points" || !user.IsPermanent) {
		return true
	}

	switch app.BillingMode {
	case "points":
		return !user.IsUnlimitedPoints && user.BalancePoints <= 0
	default:
		return !user.IsPermanent && user.BalanceTime <= 0
	}
}

// FinalizeAccountLogin 完成账密登录成功后的 DB 写入：首次设备绑定、会话控制、创建 session 和登录元数据更新。
