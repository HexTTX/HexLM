/******************************************************************************
 *  File: internal/services/client_auth_login.go
 *  Description: Client auth account login check, failure recording, and finalization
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
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"sync"
	"time"

	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (s *ClientAuthService) CheckAccountLogin(input AccountLoginCheckInput) (*AccountLoginCheckResult, error) {
	if input.App == nil {
		return nil, gorm.ErrInvalidData
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}

	var user models.LicenseUser
	if err := s.db.
		Select(accountLoginUserSelectColumns).
		Where("app_id = ? AND username = ?", input.App.AppID, input.Username).
		First(&user).Error; err != nil {
		return &AccountLoginCheckResult{Failure: AccountLoginCheckFailureInvalidCredentials}, nil
	}

	if user.LockedUntil != nil && user.LockedUntil.After(now) {
		return &AccountLoginCheckResult{
			User:    &user,
			Failure: AccountLoginCheckFailureLocked,
		}, nil
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(input.Password)); err != nil {
		if err := s.recordAccountLoginFailure(input.App, &user, now); err != nil {
			return nil, err
		}
		if user.LockedUntil != nil {
			return &AccountLoginCheckResult{
				User:    &user,
				Failure: AccountLoginCheckFailureLockedByFailures,
			}, nil
		}

		return &AccountLoginCheckResult{
			User:    &user,
			Failure: AccountLoginCheckFailureInvalidCredentials,
		}, nil
	}

	if user.Status == models.UserStatusBanned {
		return &AccountLoginCheckResult{
			User:    &user,
			Failure: AccountLoginCheckFailureBanned,
		}, nil
	}

	return &AccountLoginCheckResult{
		User:      &user,
		IsExpired: s.isUserExpired(&user, input.App),
	}, nil
}

func (s *ClientAuthService) recordAccountLoginFailure(app *models.App, user *models.LicenseUser, now time.Time) error {
	if app == nil || user == nil {
		return gorm.ErrInvalidData
	}

	release, acquired := kit.TryAcquireSQLiteWriteAdmissionFor(kit.SQLiteWriteAdmissionOperationClientAccountLoginFailed)
	if !acquired {
		return ErrSQLiteWriteAdmissionBusy
	}
	defer release()

	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.LicenseUser{}).
			Where(clientAuthUserAppPredicate, user.UserID, user.AppID).
			Update("login_fail_count", gorm.Expr("login_fail_count + 1")).Error; err != nil {
			return err
		}

		var latest models.LicenseUser
		if err := tx.Model(&models.LicenseUser{}).
			Select("login_fail_count").
			Where(clientAuthUserAppPredicate, user.UserID, user.AppID).
			First(&latest).Error; err != nil {
			return err
		}
		user.LoginFailCount = latest.LoginFailCount

		if user.LoginFailCount < app.ResetFailMaxAttempts {
			return nil
		}

		lockedUntil := now.Add(time.Duration(app.ResetFailLockMinutes) * time.Minute)
		if err := tx.Model(&models.LicenseUser{}).
			Where(clientAuthUserAppPredicate, user.UserID, user.AppID).
			Update("locked_until", lockedUntil).Error; err != nil {
			return err
		}
		user.LockedUntil = &lockedUntil
		return nil
	})
}

// CheckChangePassword 完成客户端改密前的用户查询和旧密码双重校验。

func (s *ClientAuthService) FinalizeAccountLogin(input AccountLoginFinalizeInput) (*AccountLoginFinalizeResult, error) {
	if input.App == nil || input.User == nil {
		return nil, gorm.ErrInvalidData
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}

	releaseAdmission, acquired := kit.TryAcquireSQLiteWriteAdmissionFor(kit.SQLiteWriteAdmissionOperationClientAccountFinalize)
	if !acquired {
		return nil, ErrSQLiteWriteAdmissionBusy
	}
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(releaseAdmission) }
	defer release()

	var result *AccountLoginFinalizeResult
	var committedUser models.LicenseUser
	var cleanupTokens []string
	shouldInvalidateSessionAuthUserCache := false
	transactionStartedAt := time.Now()
	transactionErr := s.db.Transaction(func(tx *gorm.DB) error {
		transactionResult, err := s.finalizeAccountLoginTransaction(tx, input, now)
		if err != nil {
			return err
		}
		result = transactionResult.result
		committedUser = transactionResult.user
		cleanupTokens = transactionResult.cleanupTokens
		shouldInvalidateSessionAuthUserCache = transactionResult.shouldInvalidateSessionAuthUserCache
		return nil
	})
	kit.RecordSQLiteWriteAdmissionTransaction(kit.SQLiteWriteAdmissionOperationClientAccountFinalize, time.Since(transactionStartedAt))
	if transactionErr != nil {
		return nil, transactionErr
	}
	release()

	*input.User = committedUser
	deleteSessionTokenCaches(cleanupTokens)
	if shouldInvalidateSessionAuthUserCache {
		invalidateSessionAuthUserCache(input.App.AppID, input.User.UserID)
	}
	if err := core.UpdateSessionCache(result.Session); err != nil {
		kit.Logger.Warn("更新账密登录会话缓存失败",
			zap.String("app_id", input.App.AppID),
			zap.Error(err),
		)
	}
	return result, nil
}

type accountLoginFinalizeTransactionResult struct {
	result                               *AccountLoginFinalizeResult
	user                                 models.LicenseUser
	cleanupTokens                        []string
	shouldInvalidateSessionAuthUserCache bool
}

func (s *ClientAuthService) finalizeAccountLoginTransaction(tx *gorm.DB, input AccountLoginFinalizeInput, now time.Time) (*accountLoginFinalizeTransactionResult, error) {
	tx = tx.Session(&gorm.Session{SkipDefaultTransaction: true})
	user, err := s.loadAccountLoginFinalizeUser(tx, input, now)
	if err != nil {
		return nil, err
	}
	cleanupTokens, shouldInvalidate, err := s.applyAccountLoginDeviceBinding(tx, input, user, now)
	if err != nil {
		return nil, err
	}
	result, sessionCleanupTokens, err := s.finalizeAccountLoginSession(tx, input, user, now)
	if err != nil {
		return nil, err
	}
	cleanupTokens = append(cleanupTokens, sessionCleanupTokens...)
	return &accountLoginFinalizeTransactionResult{
		result:                               result,
		user:                                 *user,
		cleanupTokens:                        cleanupTokens,
		shouldInvalidateSessionAuthUserCache: shouldInvalidate,
	}, nil
}

func (s *ClientAuthService) loadAccountLoginFinalizeUser(tx *gorm.DB, input AccountLoginFinalizeInput, now time.Time) (*models.LicenseUser, error) {
	user := *input.User
	if err := s.lockLoginSessionUser(tx, input.App.AppID, user.UserID, &user); err != nil {
		return nil, err
	}
	if err := validateAccountLoginFinalizeState(s, &user, input.App, now); err != nil {
		return nil, err
	}
	if input.Challenge == nil {
		return &user, nil
	}
	challenge := *input.Challenge
	if challenge.AppID != input.App.AppID || challenge.CodeType != "login" {
		return nil, ErrVerificationCodeInvalid
	}
	if err := consumeVerificationCodeInTransaction(tx, challenge, now); err != nil {
		return nil, err
	}
	return &user, nil
}

func validateAccountLoginFinalizeState(s *ClientAuthService, user *models.LicenseUser, app *models.App, now time.Time) error {
	if user.Status == models.UserStatusBanned {
		return ErrAccountLoginFinalizeUserBanned
	}
	if user.LockedUntil != nil && user.LockedUntil.After(now) {
		return ErrAccountLoginFinalizeUserLocked
	}
	if s.isUserExpired(user, app) && !app.AllowExpiredLogin {
		return ErrAccountLoginFinalizeUserExpired
	}
	return nil
}

func (s *ClientAuthService) applyAccountLoginDeviceBinding(tx *gorm.DB, input AccountLoginFinalizeInput, user *models.LicenseUser, now time.Time) ([]string, bool, error) {
	if input.App.BindDevice && user.DeviceID != "" && input.DeviceID != "" && user.DeviceID != input.DeviceID {
		allowed, err := checkDeviceUnbindLimit(tx, DeviceUnbindLimitInput{App: input.App, UserID: user.UserID, Now: now})
		if err != nil {
			if errors.Is(err, errDeviceUnbindLimitReached) {
				return nil, false, ErrAccountLoginFinalizeDeviceRebindLimit
			}
			return nil, false, err
		}
		if !allowed {
			return nil, false, ErrAccountLoginFinalizeDeviceRebindLimit
		}
		rebindTokens, err := applyDeviceUnbindInTransaction(tx, DeviceUnbindInput{
			App:         input.App,
			User:        user,
			NewDeviceID: input.DeviceID,
			UnbindType:  "auto",
		}, now)
		return rebindTokens, true, err
	}
	if input.App.BindDevice && user.DeviceID == "" && input.DeviceID != "" {
		if err := tx.Model(&models.LicenseUser{}).
			Where(clientAuthUserAppPredicate, user.UserID, user.AppID).
			Update("device_id", input.DeviceID).Error; err != nil {
			return nil, false, err
		}
		user.DeviceID = input.DeviceID
	}
	return nil, false, nil
}

func (s *ClientAuthService) finalizeAccountLoginSession(tx *gorm.DB, input AccountLoginFinalizeInput, user *models.LicenseUser, now time.Time) (*AccountLoginFinalizeResult, []string, error) {
	session, err := s.findReusableAccountLoginSession(tx, input.App, user, input.DeviceID, now)
	if err != nil {
		return nil, nil, err
	}
	if session != nil {
		session.LastHeartbeatAt = now
		session.IP = input.IP
		session.UserAgent = input.UserAgent
		session.DeviceInfo = input.DeviceInfo
		if err := s.persistAccountLoginStats(tx, input.App.AppID, user, input.IP, now); err != nil {
			return nil, nil, err
		}
		return &AccountLoginFinalizeResult{Session: session, SessionToken: session.SessionToken}, nil, nil
	}
	sessionCleanupTokens, err := s.controlLoginSessionsInTransaction(tx, input.App, user, input.DeviceID)
	if err != nil {
		return nil, nil, err
	}
	session, sessionToken, err := newAccountLoginSession(user, input, now)
	if err != nil {
		return nil, nil, err
	}
	if err := tx.Create(session).Error; err != nil {
		return nil, nil, err
	}
	if err := s.persistAccountLoginStats(tx, input.App.AppID, user, input.IP, now); err != nil {
		return nil, nil, err
	}
	return &AccountLoginFinalizeResult{Session: session, SessionToken: sessionToken}, sessionCleanupTokens, nil
}

func newAccountLoginSession(user *models.LicenseUser, input AccountLoginFinalizeInput, now time.Time) (*models.Session, string, error) {
	sessionToken, err := generateAccountSessionToken()
	if err != nil {
		return nil, "", err
	}
	return &models.Session{
		AppID:           input.App.AppID,
		UserID:          user.UserID,
		SessionToken:    sessionToken,
		DeviceID:        input.DeviceID,
		DeviceInfo:      input.DeviceInfo,
		IP:              input.IP,
		UserAgent:       input.UserAgent,
		LastHeartbeatAt: now,
		Status:          models.SessionStatusOnline,
	}, sessionToken, nil
}

func (s *ClientAuthService) findReusableAccountLoginSession(db *gorm.DB, app *models.App, user *models.LicenseUser, deviceID string, now time.Time) (*models.Session, error) {
	if app == nil || user == nil || deviceID == "" {
		return nil, nil
	}
	cutoff := sessionOnlineCutoff(app.HeartbeatInterval, now)
	var session models.Session
	err := db.
		Select("session_id, created_at, app_id, user_id, session_token, device_id, device_info, ip, last_heartbeat_at, last_settled_at, status").
		Where("app_id = ? AND user_id = ? AND device_id = ? AND status = ? AND last_heartbeat_at > ?",
			app.AppID, user.UserID, deviceID, models.SessionStatusOnline, cutoff).
		Order("last_heartbeat_at DESC").
		First(&session).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &session, nil
}

func (s *ClientAuthService) lockLoginSessionUser(tx *gorm.DB, appID, userID string, user *models.LicenseUser) error {
	if tx == nil || user == nil || appID == "" || userID == "" {
		return gorm.ErrInvalidData
	}
	if tx.Name() == "sqlite" {
		// SQLite has no row-level FOR UPDATE; the existing write-admission gate serializes production login mutations.
		return tx.Raw("SELECT "+accountLoginFinalizeStateSelectColumns+" FROM license_users WHERE user_id = ? AND app_id = ? AND deleted_at IS NULL LIMIT 1", userID, appID).
			Row().Scan(
			&user.Status,
			&user.LockedUntil,
			&user.DeviceID,
			&user.UnbindQuota,
			&user.UnbindCountToday,
			&user.LastUnbindAt,
			&user.AdminUnbindCount,
			&user.BalanceTime,
			&user.BalancePoints,
			&user.IsPermanent,
			&user.IsUnlimitedPoints,
			&user.LoginCount,
			&user.LoginFailCount,
			&user.LastLoginAt,
			&user.LastLoginIP,
		)
	}

	return tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Select(accountLoginFinalizeStateSelectColumns).
		Where("user_id = ? AND app_id = ? AND deleted_at IS NULL", userID, appID).
		First(user).Error
}

func (s *ClientAuthService) persistAccountLoginStats(db *gorm.DB, appID string, user *models.LicenseUser, ip string, now time.Time) error {
	if shouldPersistAccountLoginStats(user, ip, now) {
		nextLoginCount := user.LoginCount + 1
		if err := db.Model(&models.LicenseUser{}).
			Where("user_id = ? AND app_id = ?", user.UserID, user.AppID).
			Updates(map[string]interface{}{
				"login_count":      nextLoginCount,
				"login_fail_count": 0,
				"last_login_at":    now,
				"last_login_ip":    ip,
			}).Error; err != nil {
			return fmt.Errorf("persist account login stats for app %s: %w", appID, err)
		}
		user.LoginCount = nextLoginCount
		user.LoginFailCount = 0
		user.LastLoginAt = &now
		user.LastLoginIP = ip
	}
	return nil
}

func shouldPersistAccountLoginStats(user *models.LicenseUser, ip string, now time.Time) bool {
	if user == nil || user.LastLoginAt == nil || user.LastLoginAt.IsZero() {
		return true
	}
	if user.LoginFailCount > 0 {
		return true
	}
	if user.LastLoginIP != ip {
		return true
	}
	elapsed := now.Sub(*user.LastLoginAt)
	if elapsed < 0 {
		return true
	}
	return elapsed >= AccountLoginStatsPersistInterval
}

func (s *ClientAuthService) controlLoginSessions(app *models.App, user *models.LicenseUser, deviceID string) {
	if !app.AllowMultiInstance && deviceID != "" {
		s.cleanupLoginSessionsByDevice(app, user, deviceID)
	}

	if app.AllowMultiInstance && app.MaxInstances > 0 {
		s.cleanupExcessLoginInstances(app, user)
	}

	if app.AllowMultiDevice && app.MaxDevices > 0 && deviceID != "" {
		s.cleanupExcessLoginDevices(app, user, deviceID)
	}

	if !app.AllowMultiInstance && !app.AllowMultiDevice {
		s.cleanupAllLoginSessions(app, user)
	}
}

const (
	loginSessionOnlinePredicate      = "app_id = ? AND user_id = ? AND status = ?"
	loginSessionDevicePredicate      = "app_id = ? AND user_id = ? AND device_id = ? AND status = ?"
	loginSessionOtherDevicePredicate = "app_id = ? AND user_id = ? AND status = ? AND device_id != ?"
	loginSessionHeartbeatOrder       = "last_heartbeat_at ASC"
)

func (s *ClientAuthService) cleanupLoginSessionsByDevice(app *models.App, user *models.LicenseUser, deviceID string) {
	targets, err := s.collectLoginSessionCleanupTargets(s.db.Model(&models.Session{}).
		Where(loginSessionDevicePredicate, app.AppID, user.UserID, deviceID, models.SessionStatusOnline))
	if err == nil {
		s.markLoginSessionTargetsOffline(targets)
	}
}

func (s *ClientAuthService) cleanupExcessLoginInstances(app *models.App, user *models.LicenseUser) {
	var currentOnlineCount int64
	s.db.Model(&models.Session{}).
		Where(loginSessionOnlinePredicate, app.AppID, user.UserID, models.SessionStatusOnline).
		Count(&currentOnlineCount)
	sessionsToKick := int(currentOnlineCount) - (app.MaxInstances - 1)
	if sessionsToKick <= 0 {
		return
	}
	targets, err := s.collectLoginSessionCleanupTargets(s.db.Model(&models.Session{}).
		Where(loginSessionOnlinePredicate, app.AppID, user.UserID, models.SessionStatusOnline).
		Order(loginSessionHeartbeatOrder).
		Limit(sessionsToKick))
	if err == nil {
		s.markLoginSessionTargetsOffline(targets)
	}
}

func (s *ClientAuthService) cleanupExcessLoginDevices(app *models.App, user *models.LicenseUser, deviceID string) {
	var currentDeviceCount int64
	s.db.Model(&models.Session{}).
		Where(loginSessionOtherDevicePredicate, app.AppID, user.UserID, models.SessionStatusOnline, deviceID).
		Distinct("device_id").
		Count(&currentDeviceCount)
	if int(currentDeviceCount) < app.MaxDevices {
		return
	}
	var oldestDeviceIDs []string
	s.db.Model(&models.Session{}).
		Where(loginSessionOtherDevicePredicate, app.AppID, user.UserID, models.SessionStatusOnline, deviceID).
		Order(loginSessionHeartbeatOrder).
		Limit(1).
		Pluck("device_id", &oldestDeviceIDs)
	if len(oldestDeviceIDs) == 0 || oldestDeviceIDs[0] == "" {
		return
	}
	s.cleanupLoginSessionsByDevice(app, user, oldestDeviceIDs[0])
}

func (s *ClientAuthService) cleanupAllLoginSessions(app *models.App, user *models.LicenseUser) {
	targets, err := s.collectLoginSessionCleanupTargets(s.db.Model(&models.Session{}).
		Where(loginSessionOnlinePredicate, app.AppID, user.UserID, models.SessionStatusOnline))
	if err == nil {
		s.markLoginSessionTargetsOffline(targets)
	}
}

func (s *ClientAuthService) controlLoginSessionsInTransaction(tx *gorm.DB, app *models.App, user *models.LicenseUser, deviceID string) ([]string, error) {
	if tx == nil || app == nil || user == nil {
		return nil, gorm.ErrInvalidData
	}

	cleanupOperations := make([]func() ([]string, error), 0, 4)
	if !app.AllowMultiInstance && deviceID != "" {
		cleanupOperations = append(cleanupOperations, func() ([]string, error) {
			return s.cleanupLoginSessionsByDeviceInTransaction(tx, app, user, deviceID)
		})
	}

	if app.AllowMultiInstance && app.MaxInstances > 0 {
		cleanupOperations = append(cleanupOperations, func() ([]string, error) {
			return s.cleanupExcessLoginInstancesInTransaction(tx, app, user)
		})
	}

	if app.AllowMultiDevice && app.MaxDevices > 0 && deviceID != "" {
		cleanupOperations = append(cleanupOperations, func() ([]string, error) {
			return s.cleanupExcessLoginDevicesInTransaction(tx, app, user, deviceID)
		})
	}

	if !app.AllowMultiInstance && !app.AllowMultiDevice {
		cleanupOperations = append(cleanupOperations, func() ([]string, error) {
			return s.cleanupAllLoginSessionsInTransaction(tx, app, user)
		})
	}

	cleanupTokens := make([]string, 0)
	for _, cleanup := range cleanupOperations {
		tokens, err := cleanup()
		if err != nil {
			return nil, err
		}
		cleanupTokens = append(cleanupTokens, tokens...)
	}

	return cleanupTokens, nil
}

func (s *ClientAuthService) cleanupLoginSessionsByDeviceInTransaction(tx *gorm.DB, app *models.App, user *models.LicenseUser, deviceID string) ([]string, error) {
	targets, err := s.collectLoginSessionCleanupTargets(tx.Model(&models.Session{}).
		Where(loginSessionDevicePredicate, app.AppID, user.UserID, deviceID, models.SessionStatusOnline))
	if err != nil {
		return nil, err
	}
	return markLoginSessionTargetsOfflineInTransaction(tx, targets)
}

func (s *ClientAuthService) cleanupExcessLoginInstancesInTransaction(tx *gorm.DB, app *models.App, user *models.LicenseUser) ([]string, error) {
	var currentOnlineCount int64
	if err := tx.Model(&models.Session{}).
		Where(loginSessionOnlinePredicate, app.AppID, user.UserID, models.SessionStatusOnline).
		Count(&currentOnlineCount).Error; err != nil {
		return nil, err
	}
	sessionsToKick := int(currentOnlineCount) - (app.MaxInstances - 1)
	if sessionsToKick <= 0 {
		return nil, nil
	}
	targets, err := s.collectLoginSessionCleanupTargets(tx.Model(&models.Session{}).
		Where(loginSessionOnlinePredicate, app.AppID, user.UserID, models.SessionStatusOnline).
		Order(loginSessionHeartbeatOrder).
		Limit(sessionsToKick))
	if err != nil {
		return nil, err
	}
	return markLoginSessionTargetsOfflineInTransaction(tx, targets)
}

func (s *ClientAuthService) cleanupExcessLoginDevicesInTransaction(tx *gorm.DB, app *models.App, user *models.LicenseUser, deviceID string) ([]string, error) {
	var currentDeviceCount int64
	if err := tx.Model(&models.Session{}).
		Where(loginSessionOtherDevicePredicate, app.AppID, user.UserID, models.SessionStatusOnline, deviceID).
		Distinct("device_id").
		Count(&currentDeviceCount).Error; err != nil {
		return nil, err
	}
	if int(currentDeviceCount) < app.MaxDevices {
		return nil, nil
	}
	var oldestDeviceIDs []string
	if err := tx.Model(&models.Session{}).
		Where(loginSessionOtherDevicePredicate, app.AppID, user.UserID, models.SessionStatusOnline, deviceID).
		Order(loginSessionHeartbeatOrder).
		Limit(1).
		Pluck("device_id", &oldestDeviceIDs).Error; err != nil {
		return nil, err
	}
	if len(oldestDeviceIDs) == 0 || oldestDeviceIDs[0] == "" {
		return nil, nil
	}
	return s.cleanupLoginSessionsByDeviceInTransaction(tx, app, user, oldestDeviceIDs[0])
}

func (s *ClientAuthService) cleanupAllLoginSessionsInTransaction(tx *gorm.DB, app *models.App, user *models.LicenseUser) ([]string, error) {
	targets, err := s.collectLoginSessionCleanupTargets(tx.Model(&models.Session{}).
		Where(loginSessionOnlinePredicate, app.AppID, user.UserID, models.SessionStatusOnline))
	if err != nil {
		return nil, err
	}
	return markLoginSessionTargetsOfflineInTransaction(tx, targets)
}

func (s *ClientAuthService) collectLoginSessionCleanupTargets(query *gorm.DB) ([]loginSessionCleanupTarget, error) {
	var targets []loginSessionCleanupTarget
	if err := query.Select("session_id, session_token").Scan(&targets).Error; err != nil {
		return nil, err
	}
	return targets, nil
}

func (s *ClientAuthService) markLoginSessionTargetsOffline(targets []loginSessionCleanupTarget) {
	if len(targets) == 0 {
		return
	}
	sessionIDs := make([]string, 0, len(targets))
	sessionTokens := make([]string, 0, len(targets))
	for _, target := range targets {
		if target.SessionID != "" {
			sessionIDs = append(sessionIDs, target.SessionID)
		}
		if target.SessionToken != "" {
			sessionTokens = append(sessionTokens, target.SessionToken)
		}
	}
	if len(sessionIDs) == 0 {
		return
	}
	if err := s.db.Model(&models.Session{}).Where("session_id IN ?", sessionIDs).Update("status", models.SessionStatusOffline).Error; err != nil {
		return
	}
	deleteSessionTokenCaches(sessionTokens)
}

func markLoginSessionTargetsOfflineInTransaction(tx *gorm.DB, targets []loginSessionCleanupTarget) ([]string, error) {
	if len(targets) == 0 {
		return nil, nil
	}
	sessionIDs := make([]string, 0, len(targets))
	sessionTokens := make([]string, 0, len(targets))
	for _, target := range targets {
		if target.SessionID != "" {
			sessionIDs = append(sessionIDs, target.SessionID)
		}
		if target.SessionToken != "" {
			sessionTokens = append(sessionTokens, target.SessionToken)
		}
	}
	if len(sessionIDs) == 0 {
		return sessionTokens, nil
	}
	if err := tx.Model(&models.Session{}).Where("session_id IN ?", sessionIDs).Update("status", models.SessionStatusOffline).Error; err != nil {
		return nil, err
	}
	return sessionTokens, nil
}

func generateAccountSessionToken() (string, error) {
	bytes := make([]byte, 32)
	// 必须检查 rand.Read 错误：失败时 buffer 全 0 → 可预测 token
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}
