/******************************************************************************
 *  File: internal/services/password_reset_support_service_test.go
 *  Description: Unit tests for password_reset_support_service module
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

package services

import (
	"errors"
	"strings"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupPasswordResetSupportServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.UserSecurityQuestion{},
		&models.SecurityQuestionLog{},
		&models.EmailLog{},
		&models.SMSLog{},
	))
	return db
}

func TestPasswordResetSupportServiceVerifySecurityAnswerAndLogsUse(t *testing.T) {
	db := setupPasswordResetSupportServiceTestDB(t)
	service := NewPasswordResetSupportService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	salt := "salt"
	questions := []models.UserSecurityQuestion{
		{UserID: "user-1", AppID: "app-1", QuestionID: 1, Question: "Q1", Salt: salt, AnswerHash: models.HashAnswer("answer-1", salt), CreatedAt: now},
		{UserID: "user-1", AppID: "app-1", QuestionID: 2, Question: "Q2", Salt: salt, AnswerHash: models.HashAnswer("answer-2", salt), CreatedAt: now.Add(time.Minute)},
	}
	require.NoError(t, db.Create(&questions).Error)

	ok, err := service.VerifySecurityAnswer("user-1", "app-1", map[int]string{1: "answer-1", 2: "answer-2"})
	require.NoError(t, err)
	require.True(t, ok)
	var migrated []models.UserSecurityQuestion
	require.NoError(t, db.Where("user_id = ? AND app_id = ?", "user-1", "app-1").Order("question_id").Find(&migrated).Error)
	require.Len(t, migrated, 2)
	for _, question := range migrated {
		require.True(t, strings.HasPrefix(question.AnswerHash, models.SecurityAnswerHashPrefix))
		require.Empty(t, question.Salt)
	}

	ok, err = service.VerifySecurityAnswer("user-1", "app-1", map[int]string{1: "answer-1"})
	require.NoError(t, err)
	require.False(t, ok)

	emptyService := NewPasswordResetSupportService(setupPasswordResetSupportServiceTestDB(t))
	ok, err = emptyService.VerifySecurityAnswer("user-without-questions", "app-1", map[int]string{1: "answer"})
	require.NoError(t, err)
	require.False(t, ok, "未配置密保问题不能默认验证成功")

	require.NoError(t, service.LogSecurityQuestionUse("user-1", "app-1", models.SecurityQuestionActionVerify, 1, true, "127.0.0.1", "ua"))

	var log models.SecurityQuestionLog
	require.NoError(t, db.Where("user_id = ? AND app_id = ?", "user-1", "app-1").First(&log).Error)
	require.Equal(t, models.SecurityQuestionActionVerify, log.Action)
	require.True(t, log.Success)
	require.Equal(t, "127.0.0.1", log.IP)
}

func TestPasswordResetSupportServiceRejectsUnknownSecurityAnswerVersion(t *testing.T) {
	db := setupPasswordResetSupportServiceTestDB(t)
	service := NewPasswordResetSupportService(db)
	require.NoError(t, db.Create(&models.UserSecurityQuestion{
		UserID: "user-version", AppID: "app-version", QuestionID: 1,
		Question: "Q", AnswerHash: "argon2-v9$hash", Salt: "salt",
	}).Error)
	ok, err := service.VerifySecurityAnswer("user-version", "app-version", map[int]string{1: "answer"})
	require.NoError(t, err)
	require.False(t, ok)
}

func TestPasswordResetSupportServiceEmailCodeLogLifecycle(t *testing.T) {
	db := setupPasswordResetSupportServiceTestDB(t)
	service := NewPasswordResetSupportService(db)
	app := &models.App{AppID: "app-email", Name: "Email App"}
	user := &models.LicenseUser{UserID: "user-email", Username: "email_user", Email: "user@example.com"}
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)

	emailLog, err := service.CreateEmailCodeLog(app, user, "123456", now.Add(10*time.Minute))
	require.NoError(t, err)
	require.NotContains(t, emailLog.Content, "123456")
	require.Equal(t, models.EmailStatusPending, emailLog.Status)
	require.Equal(t, "password_reset", emailLog.Template)

	require.NoError(t, service.MarkEmailCodeLogSent(emailLog, now))
	var stored models.EmailLog
	require.NoError(t, db.Where("log_id = ?", emailLog.LogID).First(&stored).Error)
	require.Equal(t, models.EmailStatusSuccess, stored.Status)
	require.Equal(t, "SMTP-"+emailLog.LogID, stored.MessageID)
	require.NotNil(t, stored.SentAt)

	failedLog, err := service.CreateEmailCodeLog(app, user, "654321", now.Add(10*time.Minute))
	require.NoError(t, err)
	sendErr := errors.New("smtp failed")
	require.NoError(t, service.MarkEmailCodeLogFailed(failedLog, sendErr))
	var failedStored models.EmailLog
	require.NoError(t, db.Where("log_id = ?", failedLog.LogID).First(&failedStored).Error)
	require.Equal(t, models.EmailStatusFailed, failedStored.Status)
	require.Equal(t, sendErr.Error(), failedStored.ErrorMessage)
}

func TestPasswordResetSupportServiceEmailDeliveryTransitionIsRetryable(t *testing.T) {
	db := setupPasswordResetSupportServiceTestDB(t)
	service := NewPasswordResetSupportService(db)
	app := &models.App{AppID: "app-email-transition", Name: "Email App"}
	user := &models.LicenseUser{UserID: "user-email-transition", Username: "email_user", Email: "transition@example.com"}
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)

	emailLog, err := service.CreateEmailCodeLog(app, user, "123456", now.Add(10*time.Minute))
	require.NoError(t, err)
	require.NoError(t, service.MarkEmailCodeLogSending(emailLog, now))

	failOnce := true
	callbackName := "test:fail-email-delivery-transition-once"
	require.NoError(t, db.Callback().Update().Before("gorm:update").Register(callbackName, func(tx *gorm.DB) {
		if failOnce && tx.Statement.Table == emailLog.TableName() {
			failOnce = false
			_ = tx.AddError(errors.New("temporary database failure"))
		}
	}))
	t.Cleanup(func() { require.NoError(t, db.Callback().Update().Remove(callbackName)) })

	require.Error(t, service.MarkEmailCodeLogSent(emailLog, now))
	var pending models.EmailLog
	require.NoError(t, db.First(&pending, "log_id = ?", emailLog.LogID).Error)
	require.Equal(t, models.EmailStatusSending, pending.Status)

	require.NoError(t, service.MarkEmailCodeLogSent(&pending, now.Add(time.Second)))
	require.NoError(t, service.MarkEmailCodeLogFailed(&pending, errors.New("late provider failure")))
	var stored models.EmailLog
	require.NoError(t, db.First(&stored, "log_id = ?", emailLog.LogID).Error)
	require.Equal(t, models.EmailStatusSuccess, stored.Status)
}

func TestPasswordResetSupportServiceSMSCodeLogLifecycle(t *testing.T) {
	db := setupPasswordResetSupportServiceTestDB(t)
	service := NewPasswordResetSupportService(db)
	app := &models.App{AppID: "app-sms", Name: "SMS App"}
	user := &models.LicenseUser{UserID: "user-sms", Username: "sms_user", Phone: "13800138000"}
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)

	smsLog, err := service.CreateSMSCodeLog(app, user, "123456", models.SMSProviderAliyun, now.Add(10*time.Minute))
	require.NoError(t, err)
	require.NotContains(t, smsLog.Content, "123456")
	require.Equal(t, models.SMSStatusPending, smsLog.Status)
	require.Equal(t, models.SMSProviderAliyun, smsLog.Provider)

	require.NoError(t, service.MarkSMSCodeLogSent(smsLog, now, "provider-message-id"))
	var stored models.SMSLog
	require.NoError(t, db.Where("log_id = ?", smsLog.LogID).First(&stored).Error)
	require.Equal(t, models.SMSStatusSuccess, stored.Status)
	require.Equal(t, "provider-message-id", stored.MessageID)
	require.NotNil(t, stored.SentAt)

	failedLog, err := service.CreateSMSCodeLog(app, user, "654321", models.SMSProviderTencent, now.Add(10*time.Minute))
	require.NoError(t, err)
	sendErr := errors.New("sms failed")
	require.NoError(t, service.MarkSMSCodeLogFailed(failedLog, sendErr))
	var failedStored models.SMSLog
	require.NoError(t, db.Where("log_id = ?", failedLog.LogID).First(&failedStored).Error)
	require.Equal(t, models.SMSStatusFailed, failedStored.Status)
	require.Equal(t, sendErr.Error(), failedStored.ErrorMessage)
}

func TestPasswordResetSupportServiceSMSDeliveryTransitionRequiresPendingReservation(t *testing.T) {
	db := setupPasswordResetSupportServiceTestDB(t)
	service := NewPasswordResetSupportService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	smsLog := &models.SMSLog{
		AppID: "app-sms-transition", ToUserID: "user-sms-transition", ToPhone: "13800138000",
		Content: "content", Status: models.SMSStatusSuccess, VerifyCodeExpiresAt: timePtr(now.Add(10 * time.Minute)),
	}
	require.NoError(t, db.Create(smsLog).Error)
	require.ErrorIs(t, service.MarkSMSCodeLogSending(smsLog, now), ErrPasswordResetDeliveryNotPending)
	require.NoError(t, service.MarkSMSCodeLogFailed(smsLog, errors.New("must not downgrade")))
	var stored models.SMSLog
	require.NoError(t, db.First(&stored, "log_id = ?", smsLog.LogID).Error)
	require.Equal(t, models.SMSStatusSuccess, stored.Status)
}

func TestPasswordResetSupportServiceVerifyCodeMarksUsed(t *testing.T) {
	db := setupPasswordResetSupportServiceTestDB(t)
	service := NewPasswordResetSupportService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	expiresAt := now.Add(10 * time.Minute)
	emailSalt := models.GenerateSalt()
	smsSalt := models.GenerateSalt()
	emailLog := models.EmailLog{
		AppID:               "app-verify",
		ToUserID:            "user-verify",
		ToEmail:             "user@example.com",
		Subject:             "subject",
		VerifyCode:          models.HashAnswer("111111", emailSalt),
		VerifyCodeSalt:      emailSalt,
		VerifyCodeExpiresAt: &expiresAt,
		Status:              models.EmailStatusSuccess,
		CreatedAt:           now,
	}
	smsLog := models.SMSLog{
		AppID:               "app-verify",
		ToUserID:            "user-verify",
		ToPhone:             "13800138000",
		Content:             "content",
		VerifyCode:          models.HashAnswer("222222", smsSalt),
		VerifyCodeSalt:      smsSalt,
		VerifyCodeExpiresAt: &expiresAt,
		Status:              models.SMSStatusSuccess,
		CreatedAt:           now,
	}
	require.NoError(t, db.Create(&emailLog).Error)
	require.NoError(t, db.Create(&smsLog).Error)

	ok, err := service.VerifyEmailCode("user-verify", "user@example.com", "111111", now)
	require.NoError(t, err)
	require.True(t, ok)
	require.NoError(t, db.Where("log_id = ?", emailLog.LogID).First(&emailLog).Error)
	require.Empty(t, emailLog.VerifyCode)
	require.Empty(t, emailLog.VerifyCodeSalt)

	ok, err = service.VerifySMSCode("user-verify", "13800138000", "222222", now)
	require.NoError(t, err)
	require.True(t, ok)
	require.NoError(t, db.Where("log_id = ?", smsLog.LogID).First(&smsLog).Error)
	require.Empty(t, smsLog.VerifyCode)
	require.Empty(t, smsLog.VerifyCodeSalt)
}

func TestPasswordResetSupportServiceVerifyCodeRejectsCompetingCredentialClaim(t *testing.T) {
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	expiresAt := now.Add(10 * time.Minute)

	t.Run("email", func(t *testing.T) {
		db := setupPasswordResetSupportServiceTestDB(t)
		service := NewPasswordResetSupportService(db)
		salt := models.GenerateSalt()
		emailLog := models.EmailLog{
			AppID:               "app-verify-race-email",
			ToUserID:            "user-verify-race-email",
			ToEmail:             "race@example.com",
			Subject:             "subject",
			VerifyCode:          models.HashAnswer("111111", salt),
			VerifyCodeSalt:      salt,
			VerifyCodeExpiresAt: &expiresAt,
			Status:              models.EmailStatusSuccess,
			CreatedAt:           now,
		}
		require.NoError(t, db.Create(&emailLog).Error)

		claimed := false
		var claimErr error
		callbackName := "test:claim_email_verification_code"
		require.NoError(t, db.Callback().Update().Before("gorm:update").Register(callbackName, func(tx *gorm.DB) {
			if claimed || tx.Statement.Table != emailLog.TableName() {
				return
			}
			claimed = true
			claimErr = tx.Session(&gorm.Session{NewDB: true}).Exec("UPDATE email_logs SET verify_code = '', verify_code_salt = '' WHERE log_id = ?", emailLog.LogID).Error
		}))
		t.Cleanup(func() {
			require.NoError(t, db.Callback().Update().Remove(callbackName))
		})

		ok, err := service.VerifyEmailCode(emailLog.ToUserID, emailLog.ToEmail, "111111", now)
		require.NoError(t, claimErr)
		require.NoError(t, err)
		require.True(t, claimed)
		require.False(t, ok)
	})

	t.Run("sms", func(t *testing.T) {
		db := setupPasswordResetSupportServiceTestDB(t)
		service := NewPasswordResetSupportService(db)
		salt := models.GenerateSalt()
		smsLog := models.SMSLog{
			AppID:               "app-verify-race-sms",
			ToUserID:            "user-verify-race-sms",
			ToPhone:             "13800138001",
			Content:             "content",
			VerifyCode:          models.HashAnswer("222222", salt),
			VerifyCodeSalt:      salt,
			VerifyCodeExpiresAt: &expiresAt,
			Status:              models.SMSStatusSuccess,
			CreatedAt:           now,
		}
		require.NoError(t, db.Create(&smsLog).Error)

		claimed := false
		var claimErr error
		callbackName := "test:claim_sms_verification_code"
		require.NoError(t, db.Callback().Update().Before("gorm:update").Register(callbackName, func(tx *gorm.DB) {
			if claimed || tx.Statement.Table != smsLog.TableName() {
				return
			}
			claimed = true
			claimErr = tx.Session(&gorm.Session{NewDB: true}).Exec("UPDATE sms_logs SET verify_code = '', verify_code_salt = '' WHERE log_id = ?", smsLog.LogID).Error
		}))
		t.Cleanup(func() {
			require.NoError(t, db.Callback().Update().Remove(callbackName))
		})

		ok, err := service.VerifySMSCode(smsLog.ToUserID, smsLog.ToPhone, "222222", now)
		require.NoError(t, claimErr)
		require.NoError(t, err)
		require.True(t, claimed)
		require.False(t, ok)
	})
}

// TestPasswordResetSupportServiceStoresVerifyCodeHashed 验证验证码不得以明文存储：
// 入库后 verify_code 字段应为加盐哈希，且通过服务层创建的记录可被正确校验、
// 错误验证码应被拒绝。
func TestPasswordResetSupportServiceStoresVerifyCodeHashed(t *testing.T) {
	db := setupPasswordResetSupportServiceTestDB(t)
	service := NewPasswordResetSupportService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	expiresAt := now.Add(10 * time.Minute)
	app := &models.App{AppID: "app-hash", Name: "Hash App"}

	t.Run("email code stored hashed and verifiable", func(t *testing.T) {
		user := &models.LicenseUser{UserID: "user-email-hash", Username: "u", Email: "hash@example.com"}
		emailLog, err := service.CreateEmailCodeLog(app, user, "987654", expiresAt)
		require.NoError(t, err)
		require.NoError(t, service.MarkEmailCodeLogSent(emailLog, now))

		var stored models.EmailLog
		require.NoError(t, db.Where("log_id = ?", emailLog.LogID).First(&stored).Error)
		require.NotEqual(t, "987654", stored.VerifyCode, "verify_code must not be stored as plaintext")
		require.Len(t, stored.VerifyCode, 64, "verify_code should be a 64-char SHA-256 hex")
		require.NotEmpty(t, stored.VerifyCodeSalt)

		ok, err := service.VerifyEmailCode("user-email-hash", "hash@example.com", "987654", now)
		require.NoError(t, err)
		require.True(t, ok)

		// 校验成功后应清空哈希与盐
		require.NoError(t, db.Where("log_id = ?", emailLog.LogID).First(&stored).Error)
		require.Empty(t, stored.VerifyCode)
		require.Empty(t, stored.VerifyCodeSalt)
	})

	t.Run("sms code stored hashed and wrong code rejected", func(t *testing.T) {
		user := &models.LicenseUser{UserID: "user-sms-hash", Username: "u", Phone: "13800138888"}
		smsLog, err := service.CreateSMSCodeLog(app, user, "444555", models.SMSProviderAliyun, expiresAt)
		require.NoError(t, err)
		require.NoError(t, service.MarkSMSCodeLogSent(smsLog, now, "msg-id"))

		var stored models.SMSLog
		require.NoError(t, db.Where("log_id = ?", smsLog.LogID).First(&stored).Error)
		require.NotEqual(t, "444555", stored.VerifyCode)
		require.Len(t, stored.VerifyCode, 64)
		require.NotEmpty(t, stored.VerifyCodeSalt)

		ok, err := service.VerifySMSCode("user-sms-hash", "13800138888", "000000", now)
		require.NoError(t, err)
		require.False(t, ok, "wrong code must be rejected")

		// 错误码不应清空记录，正确的码仍可用
		ok, err = service.VerifySMSCode("user-sms-hash", "13800138888", "444555", now)
		require.NoError(t, err)
		require.True(t, ok)
	})
}

func TestPasswordResetSupportServiceCooldownAndDailyLimit(t *testing.T) {
	db := setupPasswordResetSupportServiceTestDB(t)
	service := NewPasswordResetSupportService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	expiresAt := now.Add(10 * time.Minute)
	emailLogs := []models.EmailLog{
		{AppID: "app-limit", ToUserID: "user-limit", ToEmail: "user@example.com", Subject: "subject", VerifyCode: "111111", VerifyCodeExpiresAt: &expiresAt, Status: models.EmailStatusSuccess, CreatedAt: now.Add(-30 * time.Second)},
		{AppID: "app-limit", ToUserID: "user-limit", ToEmail: "user@example.com", Subject: "subject", VerifyCode: "222222", VerifyCodeExpiresAt: &expiresAt, Status: models.EmailStatusFailed, CreatedAt: now.Add(-20 * time.Second)},
		{AppID: "app-limit", ToUserID: "user-limit", ToEmail: "user@example.com", Subject: "subject", VerifyCode: "333333", VerifyCodeExpiresAt: &expiresAt, Status: models.EmailStatusSuccess, CreatedAt: now.Add(-2 * time.Hour)},
		{AppID: "app-limit", ToUserID: "other-user", ToEmail: "other@example.com", Subject: "subject", VerifyCode: "444444", VerifyCodeExpiresAt: &expiresAt, Status: models.EmailStatusSuccess, CreatedAt: now},
	}
	require.NoError(t, db.Create(&emailLogs).Error)

	allowed, remaining, err := service.CheckSendCooldown("user-limit", "app-limit", "email", 60, now)
	require.NoError(t, err)
	require.False(t, allowed)
	require.Equal(t, 30, remaining)

	allowed, remaining, err = service.CheckSendCooldown("user-limit", "app-limit", "email", 20, now)
	require.NoError(t, err)
	require.True(t, allowed)
	require.Equal(t, 0, remaining)

	allowed, count, err := service.CheckDailyLimit("user-limit", "app-limit", "email", 3, now)
	require.NoError(t, err)
	require.False(t, allowed)
	require.Equal(t, 3, count)

	allowed, count, err = service.CheckDailyLimit("user-limit", "app-limit", "email", 4, now)
	require.NoError(t, err)
	require.True(t, allowed)
	require.Equal(t, 3, count)
}

func TestPasswordResetSupportServiceCooldownPreservesDatabaseErrors(t *testing.T) {
	db := setupPasswordResetSupportServiceTestDB(t)
	service := NewPasswordResetSupportService(db)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	allowed, remaining, err := service.CheckSendCooldown("user", "app", "email", 60, time.Now())
	require.Error(t, err)
	require.False(t, allowed)
	require.Zero(t, remaining)
}
