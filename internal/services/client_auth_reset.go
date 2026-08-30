/******************************************************************************
 *  File: internal/services/client_auth_reset.go
 *  Description: Client auth password reset request, code gate, and reserve flow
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
	"errors"
	"fmt"
	"hexlm/database/models"
	"hexlm/internal/biztime"
	"hexlm/internal/kit"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const resetUserAppUsernamePredicate = "app_id = ? AND username = ?"

func (s *ClientAuthService) CheckResetRequest(input ResetRequestCheckInput) (*ResetRequestCheckResult, error) {
	if input.App == nil {
		return nil, gorm.ErrInvalidData
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}

	var user models.LicenseUser
	if err := s.db.Where(resetUserAppUsernamePredicate, input.App.AppID, input.Username).First(&user).Error; err != nil {
		return &ResetRequestCheckResult{Failure: ResetRequestFailureNotFound}, nil
	}

	if user.Status == models.UserStatusBanned {
		return &ResetRequestCheckResult{
			User:    &user,
			Failure: ResetRequestFailureBanned,
		}, nil
	}

	if user.LockedUntil != nil && user.LockedUntil.After(now) {
		return &ResetRequestCheckResult{
			User:                   &user,
			Failure:                ResetRequestFailureLocked,
			LockedRemainingMinutes: int(user.LockedUntil.Sub(now).Minutes()),
		}, nil
	}

	today := biztime.GetBizDayStart(now)
	if user.LastLoginAt != nil && user.LastLoginAt.After(today) && user.LoginCount >= input.App.ResetDailyLimit {
		return &ResetRequestCheckResult{
			User:    &user,
			Failure: ResetRequestFailureDailyLimit,
		}, nil
	}

	return &ResetRequestCheckResult{User: &user}, nil
}

// CheckResetCodeGate 完成客户端重置验证码发送前的用户查询和频控门禁检查。
func (s *ClientAuthService) CheckResetCodeGate(input ResetCodeGateInput) (*ResetCodeGateResult, error) {
	if input.App == nil {
		return nil, gorm.ErrInvalidData
	}
	if !resetVerificationMethodEnabled(input.App, input.Method) {
		return &ResetCodeGateResult{Failure: ResetCodeGateFailureMethodDisabled}, nil
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}

	var user models.LicenseUser
	if err := s.db.Where(resetUserAppUsernamePredicate, input.App.AppID, input.Username).First(&user).Error; err != nil {
		return &ResetCodeGateResult{Failure: ResetCodeGateFailureNotFound}, nil
	}

	if user.Status == models.UserStatusBanned {
		return &ResetCodeGateResult{
			User:    &user,
			Failure: ResetCodeGateFailureBanned,
		}, nil
	}

	if user.LockedUntil != nil && user.LockedUntil.After(now) {
		return &ResetCodeGateResult{
			User:    &user,
			Failure: ResetCodeGateFailureLocked,
		}, nil
	}
	if err := expireStaleResetCodeLogs(s.db, user.UserID, input.App.AppID, input.Method, now); err != nil {
		return nil, err
	}

	cooldownOK, remaining, err := s.checkResetCodeSendCooldown(user.UserID, input.App.AppID, input.Method, input.App.ResetCodeCooldown, now)
	if err != nil {
		return nil, err
	}
	if !cooldownOK {
		return &ResetCodeGateResult{
			User:              &user,
			Failure:           ResetCodeGateFailureCooldown,
			CooldownRemaining: remaining,
		}, nil
	}

	limitOK, err := s.checkResetCodeDailyLimit(user.UserID, input.App.AppID, input.Method, input.App.ResetCodeDailyLimit, now)
	if err != nil {
		return nil, err
	}
	if !limitOK {
		return &ResetCodeGateResult{
			User:    &user,
			Failure: ResetCodeGateFailureDailyLimit,
		}, nil
	}

	return &ResetCodeGateResult{User: &user}, nil
}

// ReserveResetCodeSend 在数据库事务中检查重置验证码门禁并创建待发送记录。
// 外部邮件和短信提供商必须在本方法返回后调用，避免网络请求持有数据库锁。
func (s *ClientAuthService) ReserveResetCodeSend(input ReserveResetCodeInput) (*ReserveResetCodeResult, error) {
	if input.App == nil || input.Code == "" {
		return nil, gorm.ErrInvalidData
	}
	if !resetCodeSendMethodSupported(input.Method) {
		return &ReserveResetCodeResult{Failure: ResetCodeGateFailureUnsupportedMethod}, nil
	}
	if !resetVerificationMethodEnabled(input.App, input.Method) {
		return &ReserveResetCodeResult{Failure: ResetCodeGateFailureMethodDisabled}, nil
	}

	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}
	expiresAt := input.ExpiresAt
	if expiresAt.IsZero() {
		expiresAt = now.Add(10 * time.Minute)
	}

	result := &ReserveResetCodeResult{}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		return s.reserveResetCodeSendInTransaction(tx, input, now, expiresAt, result)
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *ClientAuthService) reserveResetCodeSendInTransaction(tx *gorm.DB, input ReserveResetCodeInput, now, expiresAt time.Time, result *ReserveResetCodeResult) error {
	var user models.LicenseUser
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where(resetUserAppUsernamePredicate, input.App.AppID, input.Username).
		First(&user).Error; err != nil {
		result.Failure = ResetCodeGateFailureNotFound
		return nil
	}
	result.User = &user

	failure, remaining, err := s.checkResetCodeReservationGate(tx, input, &user, now)
	if err != nil {
		return err
	}
	if failure != ResetCodeGateFailureNone {
		result.Failure = failure
		result.CooldownRemaining = remaining
		return nil
	}

	return createResetCodeLog(tx, input, &user, now, expiresAt, result)
}

func (s *ClientAuthService) checkResetCodeReservationGate(tx *gorm.DB, input ReserveResetCodeInput, user *models.LicenseUser, now time.Time) (ResetCodeGateFailure, int, error) {
	if user.Status == models.UserStatusBanned {
		return ResetCodeGateFailureBanned, 0, nil
	}
	if user.LockedUntil != nil && user.LockedUntil.After(now) {
		return ResetCodeGateFailureLocked, 0, nil
	}
	if err := expireStaleResetCodeLogs(tx, user.UserID, input.App.AppID, input.Method, now); err != nil {
		return ResetCodeGateFailureNone, 0, err
	}

	cooldownOK, remaining, err := checkResetCodeSendCooldownWithDB(tx, user.UserID, input.App.AppID, input.Method, input.App.ResetCodeCooldown, now)
	if err != nil {
		return ResetCodeGateFailureNone, 0, err
	}
	if !cooldownOK {
		return ResetCodeGateFailureCooldown, remaining, nil
	}

	limitOK, err := checkResetCodeDailyLimitWithDB(tx, user.UserID, input.App.AppID, input.Method, input.App.ResetCodeDailyLimit, now)
	if err != nil {
		return ResetCodeGateFailureNone, 0, err
	}
	if !limitOK {
		return ResetCodeGateFailureDailyLimit, 0, nil
	}
	return ResetCodeGateFailureNone, 0, nil
}

func createResetCodeLog(tx *gorm.DB, input ReserveResetCodeInput, user *models.LicenseUser, now, expiresAt time.Time, result *ReserveResetCodeResult) error {
	codeSalt := models.GenerateSalt()
	codeHash := models.HashAnswer(input.Code, codeSalt)
	switch input.Method {
	case "email":
		if user.Email == "" {
			result.Failure = ResetCodeGateFailureContactMissing
			return nil
		}
		emailLog := &models.EmailLog{
			AppID:               input.App.AppID,
			ToUserID:            user.UserID,
			ToUsername:          user.Username,
			ToEmail:             user.Email,
			Subject:             input.App.Name + " - 验证码",
			Content:             "密码重置验证码已生成，10分钟内有效。请勿泄露给他人。",
			Template:            "password_reset",
			VerifyCode:          codeHash,
			VerifyCodeSalt:      codeSalt,
			VerifyCodeExpiresAt: &expiresAt,
			Status:              models.EmailStatusPending,
			Provider:            "smtp",
			CreatedAt:           now,
		}
		if err := tx.Create(emailLog).Error; err != nil {
			return err
		}
		result.EmailLog = emailLog
	case "sms":
		if user.Phone == "" {
			result.Failure = ResetCodeGateFailureContactMissing
			return nil
		}
		smsLog := &models.SMSLog{
			AppID:               input.App.AppID,
			ToUserID:            user.UserID,
			ToUsername:          user.Username,
			ToPhone:             user.Phone,
			Content:             input.App.Name + "密码重置验证码已生成，10分钟内有效。请勿泄露给他人。",
			Template:            "password_reset",
			VerifyCode:          codeHash,
			VerifyCodeSalt:      codeSalt,
			VerifyCodeExpiresAt: &expiresAt,
			Status:              models.SMSStatusPending,
			Provider:            input.Provider,
			CreatedAt:           now,
		}
		if err := tx.Create(smsLog).Error; err != nil {
			return err
		}
		result.SMSLog = smsLog
	}
	return nil
}

// expireStaleResetCodeLogs releases reservations left pending/in-flight after
// their verification window. It is deliberately scoped to one user, app and
// delivery method so a retry cannot consume another account's quota.
func expireStaleResetCodeLogs(db *gorm.DB, userID, appID, method string, now time.Time) error {
	if db == nil || userID == "" || appID == "" {
		return gorm.ErrInvalidData
	}
	if now.IsZero() {
		now = time.Now()
	}
	switch method {
	case "email":
		return db.Model(&models.EmailLog{}).
			Where("to_user_id = ? AND app_id = ? AND status IN ? AND verify_code_expires_at IS NOT NULL AND verify_code_expires_at <= ?",
				userID, appID, []string{models.EmailStatusPending, models.EmailStatusSending}, now).
			Updates(map[string]interface{}{"status": models.EmailStatusExpired}).Error
	case "sms":
		return db.Model(&models.SMSLog{}).
			Where("to_user_id = ? AND app_id = ? AND status IN ? AND verify_code_expires_at IS NOT NULL AND verify_code_expires_at <= ?",
				userID, appID, []string{models.SMSStatusPending, models.SMSStatusSending}, now).
			Updates(map[string]interface{}{"status": models.SMSStatusExpired}).Error
	default:
		return nil
	}
}

// CheckResetVerifyGate 完成客户端重置身份验证前的用户查询和门禁检查。
func (s *ClientAuthService) CheckResetVerifyGate(input ResetVerifyGateInput) (*ResetVerifyGateResult, error) {
	if input.App == nil {
		return nil, gorm.ErrInvalidData
	}
	if !resetVerificationMethodEnabled(input.App, input.Method) {
		return &ResetVerifyGateResult{Failure: ResetVerifyGateFailureMethodDisabled}, nil
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}

	var user models.LicenseUser
	if err := s.db.Where(resetUserAppUsernamePredicate, input.App.AppID, input.Username).First(&user).Error; err != nil {
		return &ResetVerifyGateResult{Failure: ResetVerifyGateFailureNotFound}, nil
	}

	if user.Status == models.UserStatusBanned {
		return &ResetVerifyGateResult{
			User:    &user,
			Failure: ResetVerifyGateFailureBanned,
		}, nil
	}

	if user.ResetLockedUntil != nil && user.ResetLockedUntil.After(now) {
		return &ResetVerifyGateResult{
			User:    &user,
			Failure: ResetVerifyGateFailureLocked,
		}, nil
	}

	return &ResetVerifyGateResult{User: &user}, nil
}

// VerifyManualResetCode verifies a stored manual reset credential without
// exposing or reconstructing its plaintext value.
func (s *ClientAuthService) VerifyManualResetCode(user *models.LicenseUser, code string) bool {
	if user == nil {
		return false
	}
	return kit.VerifyEncodedCredential(user.PendingVerifyCode, "MANUAL", code)
}

func resetVerificationMethodEnabled(app *models.App, method string) bool {
	if app == nil || !resetVerificationMethodSupported(method) {
		return false
	}
	for _, configuredMethod := range strings.Split(app.AuthMethods, ",") {
		if strings.TrimSpace(configuredMethod) == method {
			return true
		}
	}
	return false
}

// resetCodeSendMethodSupported 判定方法是否可发送验证码（仅 email/sms 有发送动作）。
func resetCodeSendMethodSupported(method string) bool {
	return method == "email" || method == "sms"
}

// resetVerificationMethodSupported 判定验证方法是否为系统支持的合法方法。
// 与 ClientVerifyReset 的 switch 分支保持一致：email/sms 可发送验证码，
// manual/card/security/device 为纯验证型方法。
func resetVerificationMethodSupported(method string) bool {
	return method == "email" || method == "sms" || method == "manual" || method == "card" || method == "security" || method == "device"
}

// ValidateResetVerifyCard 校验重置身份验证卡密是否属于当前用户。
func (s *ClientAuthService) ValidateResetVerifyCard(appID, cardCode, userID string) error {
	var card models.Card
	if err := s.db.Where("app_id = ? AND code = ? AND used_by = ?", appID, cardCode, userID).First(&card).Error; err != nil {
		return ErrResetVerifyCardInvalid
	}
	return nil
}

// RecordResetVerifyFailure 记录客户端重置身份验证失败次数，并在达到阈值后锁定。
func (s *ClientAuthService) RecordResetVerifyFailure(app *models.App, user *models.LicenseUser, now time.Time) error {
	if app == nil || user == nil {
		return gorm.ErrInvalidData
	}
	if now.IsZero() {
		now = time.Now()
	}

	var finalFailCount int
	var finalLockedUntil *time.Time
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		var err error
		finalFailCount, finalLockedUntil, err = recordResetVerifyFailureInTransaction(tx, app, user, now)
		return err
	}); err != nil {
		return err
	}

	user.ResetFailCount = finalFailCount
	user.ResetLockedUntil = finalLockedUntil
	return nil
}

func recordResetVerifyFailureInTransaction(tx *gorm.DB, app *models.App, user *models.LicenseUser, now time.Time) (int, *time.Time, error) {
	var current models.LicenseUser
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("user_id = ? AND app_id = ?", user.UserID, app.AppID).
		First(&current).Error; err != nil {
		return 0, nil, err
	}
	if current.ResetLockedUntil != nil && current.ResetLockedUntil.After(now) {
		lockedUntil := *current.ResetLockedUntil
		return current.ResetFailCount, &lockedUntil, nil
	}

	failCount := current.ResetFailCount + 1
	updates := map[string]interface{}{"reset_fail_count": failCount}
	if failCount >= app.ResetFailMaxAttempts {
		lockUntil := now.Add(time.Duration(app.ResetFailLockMinutes) * time.Minute)
		updates["reset_locked_until"] = lockUntil
		updates["reset_fail_count"] = 0
	}
	if err := tx.Model(&current).Updates(updates).Error; err != nil {
		return 0, nil, err
	}
	var finalLockedUntil *time.Time
	if current.ResetLockedUntil != nil {
		lockedUntil := *current.ResetLockedUntil
		finalLockedUntil = &lockedUntil
	}
	if lockUntil, ok := updates["reset_locked_until"].(time.Time); ok {
		finalLockedUntil = &lockUntil
		return 0, finalLockedUntil, nil
	}
	return failCount, finalLockedUntil, nil
}

// StoreResetToken 写入客户端重置身份验证成功后的 reset token。
func (s *ClientAuthService) StoreResetToken(input StoreResetTokenInput) error {
	if input.User == nil {
		return gorm.ErrInvalidData
	}

	pendingCode, err := kit.EncodeCredentialVerifier("RESET", input.Token)
	if err != nil {
		return err
	}
	if err := s.db.Model(input.User).Updates(map[string]interface{}{
		"pending_verify_code":    pendingCode,
		"pending_verify_expires": input.ExpiresAt,
		"reset_fail_count":       0,
	}).Error; err != nil {
		return err
	}

	input.User.PendingVerifyCode = pendingCode
	input.User.PendingVerifyExpires = &input.ExpiresAt
	input.User.ResetFailCount = 0
	return nil
}

// CheckResetPassword 完成客户端正式重置密码前的用户查询和 reset token 校验。
func (s *ClientAuthService) CheckResetPassword(input ResetPasswordCheckInput) (*ResetPasswordCheckResult, error) {
	if input.App == nil {
		return nil, gorm.ErrInvalidData
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}

	var user models.LicenseUser
	if err := s.db.Where(resetUserAppUsernamePredicate, input.App.AppID, input.Username).First(&user).Error; err != nil {
		return &ResetPasswordCheckResult{Failure: ResetPasswordFailureNotFound}, nil
	}

	if !kit.VerifyEncodedCredential(user.PendingVerifyCode, "RESET", input.ResetToken) {
		return &ResetPasswordCheckResult{
			User:    &user,
			Failure: ResetPasswordFailureTokenInvalid,
		}, nil
	}
	if user.PendingVerifyExpires == nil || user.PendingVerifyExpires.Before(now) {
		return &ResetPasswordCheckResult{
			User:    &user,
			Failure: ResetPasswordFailureTokenExpired,
		}, nil
	}

	return &ResetPasswordCheckResult{User: &user}, nil
}

// CommitResetPassword 提交客户端正式重置密码，并下线该用户当前应用下的 session。
func (s *ClientAuthService) CommitResetPassword(input ResetPasswordCommitInput) error {
	if input.App == nil || input.User == nil {
		return gorm.ErrInvalidData
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}

	hashedPassword, err := kit.HashPassword(input.NewPassword)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrResetPasswordHashFailed, err)
	}

	var sessionTokens []string
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		var err error
		sessionTokens, err = commitResetPasswordInTransaction(tx, input.App, input.User, hashedPassword, now)
		return err
	}); err != nil {
		return err
	}

	deleteSessionTokenCaches(sessionTokens)
	input.User.PasswordHash = hashedPassword
	input.User.PendingVerifyCode = ""
	input.User.PendingVerifyExpires = nil
	input.User.ResetFailCount = 0
	input.User.ResetLockedUntil = nil
	input.User.LastResetAt = &now
	return nil
}

// ResetPassword 在同一个服务事务中校验并消费 reset token、更新密码及下线 session。
func (s *ClientAuthService) ResetPassword(input ResetPasswordInput) (*ResetPasswordResult, error) {
	if input.App == nil {
		return nil, gorm.ErrInvalidData
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}

	result := &ResetPasswordResult{}
	var sessionTokens []string
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var err error
		sessionTokens, err = resetPasswordInTransaction(tx, input, now, result)
		return err
	})
	if err != nil {
		return nil, err
	}
	if result.Failure == ResetPasswordFailureNone {
		deleteSessionTokenCaches(sessionTokens)
	}
	return result, nil
}

func resetPasswordInTransaction(tx *gorm.DB, input ResetPasswordInput, now time.Time, result *ResetPasswordResult) ([]string, error) {
	var user models.LicenseUser
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where(resetUserAppUsernamePredicate, input.App.AppID, input.Username).
		First(&user).Error; err != nil {
		result.Failure = ResetPasswordFailureNotFound
		return nil, nil
	}

	if failure := validateResetPasswordToken(&user, input.ResetToken, now); failure != ResetPasswordFailureNone {
		result.Failure = failure
		return nil, nil
	}
	if err := kit.ValidateAccountPassword(input.NewPassword); err != nil {
		result.PasswordValidationError = err.Error()
		return nil, nil
	}

	hashedPassword, err := kit.HashPassword(input.NewPassword)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrResetPasswordHashFailed, err)
	}
	sessionTokens, err := commitResetPasswordInTransaction(tx, input.App, &user, hashedPassword, now)
	if errors.Is(err, ErrResetPasswordCredentialConsumed) {
		result.Failure = ResetPasswordFailureTokenInvalid
		return nil, nil
	}
	return sessionTokens, err
}

func validateResetPasswordToken(user *models.LicenseUser, resetToken string, now time.Time) ResetPasswordFailure {
	if !kit.VerifyEncodedCredential(user.PendingVerifyCode, "RESET", resetToken) {
		return ResetPasswordFailureTokenInvalid
	}
	if user.PendingVerifyExpires == nil || user.PendingVerifyExpires.Before(now) {
		return ResetPasswordFailureTokenExpired
	}
	return ResetPasswordFailureNone
}

func commitResetPasswordInTransaction(tx *gorm.DB, app *models.App, user *models.LicenseUser, passwordHash string, now time.Time) ([]string, error) {
	if tx == nil || app == nil || user == nil {
		return nil, gorm.ErrInvalidData
	}

	result := tx.Model(&models.LicenseUser{}).
		Where("user_id = ? AND app_id = ? AND pending_verify_code = ? AND pending_verify_expires >= ?",
			user.UserID, app.AppID, user.PendingVerifyCode, now).
		Updates(map[string]interface{}{
			"password_hash":          passwordHash,
			"pending_verify_code":    "",
			"pending_verify_expires": nil,
			"reset_fail_count":       0,
			"reset_locked_until":     nil,
			"last_reset_at":          now,
		})
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected != 1 {
		return nil, ErrResetPasswordCredentialConsumed
	}

	var sessionTokens []string
	if err := tx.Model(&models.Session{}).
		Where("app_id = ? AND user_id = ?", app.AppID, user.UserID).
		Pluck("session_token", &sessionTokens).Error; err != nil {
		return nil, err
	}
	if err := tx.Model(&models.Session{}).
		Where("app_id = ? AND user_id = ?", app.AppID, user.UserID).
		Update("status", models.SessionStatusOffline).Error; err != nil {
		return nil, err
	}
	return sessionTokens, nil
}

// CheckVerificationCodeGate 完成通用验证码发送前的冷却和日限门禁检查。
