/******************************************************************************
 *  File: internal/services/client_auth_verification.go
 *  Description: Client auth verification-code gate, reservation, and creation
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
	"hexlm/database/models"
	"hexlm/internal/biztime"
	"hexlm/internal/kit"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (s *ClientAuthService) CheckVerificationCodeGate(input VerificationCodeGateInput) (*VerificationCodeGateResult, error) {
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}
	return checkVerificationCodeGateWithDB(s.db, input, now)
}

func checkVerificationCodeGateWithDB(db *gorm.DB, input VerificationCodeGateInput, now time.Time) (*VerificationCodeGateResult, error) {

	var recentCount int64
	cooldownTime := now.Add(-time.Duration(input.Cooldown) * time.Second)
	if err := db.Model(&models.VerificationCode{}).
		Where("app_id = ? AND target = ? AND type = ? AND (((status = ? OR status IS NULL) AND created_at > ?) OR (status = ? AND expires_at >= ?))",
			input.AppID, input.Target, input.CodeType, models.VerificationCodeStatusSuccess, cooldownTime, models.VerificationCodeStatusPending, now).
		Count(&recentCount).Error; err != nil {
		return nil, err
	}
	if recentCount > 0 {
		return &VerificationCodeGateResult{Failure: VerificationCodeGateFailureCooldown}, nil
	}

	var dailyCount int64
	todayStart := biztime.GetBizDayStart(now).In(now.Location())
	if err := db.Model(&models.VerificationCode{}).
		Where("app_id = ? AND target = ? AND type = ? AND created_at >= ? AND (status = ? OR status IS NULL)",
			input.AppID, input.Target, input.CodeType, todayStart, models.VerificationCodeStatusSuccess).
		Count(&dailyCount).Error; err != nil {
		return nil, err
	}
	if dailyCount >= int64(input.DailyLimit) {
		return &VerificationCodeGateResult{Failure: VerificationCodeGateFailureDailyLimit}, nil
	}

	return &VerificationCodeGateResult{}, nil
}

// ReserveVerificationCode checks the delivery gate and writes a pending code while holding the target lock.
func (s *ClientAuthService) ReserveVerificationCode(input ReserveVerificationCodeInput) (*ReserveVerificationCodeResult, error) {
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}
	result := &ReserveVerificationCodeResult{}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := lockVerificationCodeDeliveryTarget(tx, input.AppID, input.CodeType, input.Target); err != nil {
			return err
		}
		gate, err := checkVerificationCodeGateWithDB(tx, VerificationCodeGateInput{
			AppID: input.AppID, CodeType: input.CodeType, Target: input.Target,
			Cooldown: input.Cooldown, DailyLimit: input.DailyLimit, Now: now,
		}, now)
		if err != nil {
			return err
		}
		if gate.Failure != VerificationCodeGateFailureNone {
			result.Failure = gate.Failure
			return nil
		}
		verificationCode, err := createVerificationCodeWithDB(tx, CreateVerificationCodeInput{
			AppID: input.AppID, CodeType: input.CodeType, Target: input.Target, Code: input.Code,
			ExpiresAt: input.ExpiresAt, IP: input.IP, Pending: true,
		})
		if err != nil {
			return err
		}
		result.VerificationCode = verificationCode
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// CreateVerificationCode 创建通用验证码记录。
func (s *ClientAuthService) CreateVerificationCode(input CreateVerificationCodeInput) (*models.VerificationCode, error) {
	return createVerificationCodeWithDB(s.db, input)
}

func createVerificationCodeWithDB(db *gorm.DB, input CreateVerificationCodeInput) (*models.VerificationCode, error) {
	salt, verifier, err := kit.NewCredentialVerifier(input.Code)
	if err != nil {
		return nil, err
	}

	verificationCode := &models.VerificationCode{
		AppID:       input.AppID,
		Code:        verifier,
		CodeSalt:    salt,
		CodeVersion: kit.CredentialVerifierVersion,
		Type:        input.CodeType,
		Target:      input.Target,
		Used:        false,
		ExpiresAt:   input.ExpiresAt,
		IP:          input.IP,
		Status:      models.VerificationCodeStatusSuccess,
	}
	if input.Pending {
		verificationCode.Status = models.VerificationCodeStatusPending
	}
	if err := db.Create(verificationCode).Error; err != nil {
		return nil, err
	}
	return verificationCode, nil
}

const verificationCodePendingPredicate = "id = ? AND status = ?"

// PublishVerificationCode makes a delivered code eligible for verification.
func (s *ClientAuthService) PublishVerificationCode(input PublishVerificationCodeInput) error {
	if input.ID == 0 {
		return ErrVerificationCodeInvalid
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		var verificationCode models.VerificationCode
		if err := tx.Where(verificationCodePendingPredicate, input.ID, models.VerificationCodeStatusPending).First(&verificationCode).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrVerificationCodeInvalid
			}
			return err
		}
		if err := lockVerificationCodeDeliveryTarget(tx, verificationCode.AppID, verificationCode.Type, verificationCode.Target); err != nil {
			return err
		}
		if err := tx.Model(&models.VerificationCode{}).
			Where("app_id = ? AND type = ? AND target = ? AND id <> ? AND used = ? AND expires_at >= ? AND (status = ? OR status IS NULL)",
				verificationCode.AppID, verificationCode.Type, verificationCode.Target, verificationCode.ID, false, now, models.VerificationCodeStatusSuccess).
			Updates(map[string]interface{}{"used": true, "used_at": &now, "updated_at": now}).Error; err != nil {
			return err
		}
		result := tx.Model(&models.VerificationCode{}).
			Where(verificationCodePendingPredicate, input.ID, models.VerificationCodeStatusPending).
			Updates(map[string]interface{}{"status": models.VerificationCodeStatusSuccess, "delivery_error": "", "updated_at": now})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrVerificationCodeInvalid
		}
		return nil
	})
}

// FailVerificationCode records provider failure without making the code usable.
func (s *ClientAuthService) FailVerificationCode(input FailVerificationCodeInput) error {
	if input.ID == 0 {
		return ErrVerificationCodeInvalid
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}
	errorMessage := "delivery failed"
	if input.Error != nil {
		errorMessage = strings.TrimSpace(input.Error.Error())
	}
	if len(errorMessage) > 512 {
		errorMessage = errorMessage[:512]
	}
	result := s.db.Model(&models.VerificationCode{}).
		Where(verificationCodePendingPredicate, input.ID, models.VerificationCodeStatusPending).
		Updates(map[string]interface{}{"status": models.VerificationCodeStatusFailed, "delivery_error": errorMessage, "updated_at": now})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrVerificationCodeInvalid
	}
	return nil
}

func lockVerificationCodeDeliveryTarget(tx *gorm.DB, appID, codeType, target string) error {
	if tx == nil || appID == "" || codeType == "" || target == "" {
		return ErrVerificationCodeInvalid
	}
	lock := models.VerificationCodeDeliveryLock{AppID: appID, CodeType: codeType, Target: target}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&lock).Error; err != nil {
		return err
	}
	return tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("app_id = ? AND type = ? AND target = ?", appID, codeType, target).
		First(&lock).Error
}

// ConsumeVerificationCode 校验并标记通用验证码为已使用。
func (s *ClientAuthService) ConsumeVerificationCode(input ConsumeVerificationCodeInput) error {
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		return consumeVerificationCodeInTransaction(tx, input, now)
	})
}

func consumeVerificationCodeInTransaction(tx *gorm.DB, input ConsumeVerificationCodeInput, now time.Time) error {
	if tx == nil || input.AppID == "" || input.CodeType == "" || input.Target == "" || input.Code == "" {
		return ErrVerificationCodeInvalid
	}

	var verificationCodes []models.VerificationCode
	if err := tx.Where("app_id = ? AND type = ? AND target = ? AND (status = ? OR status IS NULL)",
		input.AppID, input.CodeType, input.Target, models.VerificationCodeStatusSuccess).
		Order("created_at desc").
		Find(&verificationCodes).Error; err != nil {
		return ErrVerificationCodeInvalid
	}

	var verificationCode *models.VerificationCode
	for i := range verificationCodes {
		if kit.VerifyCredentialVerifierVersioned(input.Code, verificationCodes[i].CodeSalt, verificationCodes[i].Code, verificationCodes[i].CodeVersion) {
			verificationCode = &verificationCodes[i]
			break
		}
	}
	if verificationCode == nil {
		return ErrVerificationCodeInvalid
	}
	if verificationCode.Used {
		return ErrVerificationCodeUsed
	}
	if verificationCode.ExpiresAt.Before(now) {
		return ErrVerificationCodeExpired
	}

	result := tx.Model(&models.VerificationCode{}).
		Where("id = ? AND used = ? AND expires_at >= ?", verificationCode.ID, false, now).
		Updates(map[string]interface{}{
			"used":    true,
			"used_at": &now,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 1 {
		return nil
	}

	var current models.VerificationCode
	if err := tx.Select("used", "expires_at").Where("id = ?", verificationCode.ID).First(&current).Error; err != nil {
		return ErrVerificationCodeInvalid
	}
	if current.ExpiresAt.Before(now) {
		return ErrVerificationCodeExpired
	}
	return ErrVerificationCodeUsed
}

func (s *ClientAuthService) checkResetCodeSendCooldown(userID, appID, method string, cooldown int, now time.Time) (bool, int, error) {
	return checkResetCodeSendCooldownWithDB(s.db, userID, appID, method, cooldown, now)
}

func checkResetCodeSendCooldownWithDB(db *gorm.DB, userID, appID, method string, cooldown int, now time.Time) (bool, int, error) {
	var lastSentAt time.Time
	var err error
	countedStatuses := []string{models.EmailStatusPending, models.EmailStatusSending, models.EmailStatusSuccess}

	switch method {
	case "email":
		err = db.Model(&models.EmailLog{}).
			Where("to_user_id = ? AND app_id = ? AND status IN ?", userID, appID, countedStatuses).
			Order("created_at DESC").
			Pluck("created_at", &lastSentAt).Error
	case "sms":
		err = db.Model(&models.SMSLog{}).
			Where("to_user_id = ? AND app_id = ? AND status IN ?", userID, appID, countedStatuses).
			Order("created_at DESC").
			Pluck("created_at", &lastSentAt).Error
	default:
		return true, 0, nil
	}
	if err != nil {
		return false, 0, err
	}

	elapsed := now.Sub(lastSentAt).Seconds()
	if elapsed < float64(cooldown) {
		return false, cooldown - int(elapsed), nil
	}
	return true, 0, nil
}

func (s *ClientAuthService) checkResetCodeDailyLimit(userID, appID, method string, limit int, now time.Time) (bool, error) {
	return checkResetCodeDailyLimitWithDB(s.db, userID, appID, method, limit, now)
}

func checkResetCodeDailyLimitWithDB(db *gorm.DB, userID, appID, method string, limit int, now time.Time) (bool, error) {
	today := biztime.GetBizDayStart(now)
	var count int64
	var err error
	countedStatuses := []string{models.EmailStatusPending, models.EmailStatusSending, models.EmailStatusSuccess}

	switch method {
	case "email":
		err = db.Model(&models.EmailLog{}).
			Where("to_user_id = ? AND app_id = ? AND created_at >= ? AND status IN ?", userID, appID, today, countedStatuses).
			Count(&count).Error
	case "sms":
		err = db.Model(&models.SMSLog{}).
			Where("to_user_id = ? AND app_id = ? AND created_at >= ? AND status IN ?", userID, appID, today, countedStatuses).
			Count(&count).Error
	default:
		return true, nil
	}
	if err != nil {
		return false, err
	}
	if limit <= 0 {
		return true, nil
	}
	return count < int64(limit), nil
}

// RegisterLicenseUser 完成客户端注册中的用户查重、密码 hash 和 LicenseUser 创建。
