/******************************************************************************
 *  File: internal/services/password_reset_support_service.go
 *  Description: Business service for password / reset / service, providing PasswordResetSupportService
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
	"crypto/subtle"
	"errors"
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
)

// PasswordResetSupportService 管理客户端密码重置辅助数据访问。
type PasswordResetSupportService struct {
	db *gorm.DB
}

const (
	verificationMethodEmail = "email"
	verificationMethodSMS   = "sms"
)

var (
	// ErrPasswordResetDeliveryNotPending indicates that a reservation cannot be
	// moved into the requested delivery state anymore.
	ErrPasswordResetDeliveryNotPending = errors.New("password reset delivery is no longer pending")
	// ErrPasswordResetDeliveryExpired indicates that the verification code
	// expired before delivery was durably recorded.
	ErrPasswordResetDeliveryExpired = errors.New("password reset delivery expired")
)

// NewPasswordResetSupportService 创建密码重置辅助服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewPasswordResetSupportService(db ...*gorm.DB) *PasswordResetSupportService {
	selectedDB := selectServiceDB(db...)
	return &PasswordResetSupportService{db: selectedDB}
}

// GetUserSecurityQuestions 获取用户密保问题。
func (s *PasswordResetSupportService) GetUserSecurityQuestions(userID, appID string) ([]models.UserSecurityQuestion, error) {
	var questions []models.UserSecurityQuestion
	err := s.db.Where("user_id = ? AND app_id = ?", userID, appID).
		Order("created_at ASC").
		Find(&questions).Error
	return questions, err
}

// VerifySecurityAnswer 验证用户密保答案。
func (s *PasswordResetSupportService) VerifySecurityAnswer(userID, appID string, answers map[int]string) (bool, error) {
	questions, err := s.GetUserSecurityQuestions(userID, appID)
	if err != nil {
		return false, err
	}
	if len(questions) == 0 {
		return false, nil
	}

	for _, question := range questions {
		answer, exists := answers[question.QuestionID]
		if !exists {
			return false, nil
		}
		valid, legacy := models.VerifySecurityAnswer(answer, question.Salt, question.AnswerHash)
		if !valid {
			return false, nil
		}
		if legacy {
			if migrated, migrateErr := models.HashSecurityAnswer(answer); migrateErr == nil {
				// Conditional replacement prevents a concurrent answer update from
				// being overwritten by this best-effort legacy migration.
				_ = s.db.Model(&models.UserSecurityQuestion{}).
					Where("id = ? AND answer_hash = ? AND salt = ?", question.ID, question.AnswerHash, question.Salt).
					Updates(map[string]interface{}{"answer_hash": migrated, "salt": ""}).Error
			}
		}
	}

	return true, nil
}

// LogSecurityQuestionUse 记录密保问题使用日志。
func (s *PasswordResetSupportService) LogSecurityQuestionUse(userID, appID, action string, questionID int, success bool, ip, userAgent string) error {
	log := models.SecurityQuestionLog{
		UserID:     userID,
		AppID:      appID,
		Action:     action,
		QuestionID: questionID,
		Success:    success,
		IP:         ip,
		UserAgent:  userAgent,
	}
	return s.db.Create(&log).Error
}

// hashVerifyCode 对验证码进行加盐 SHA-256 哈希，返回 (hash, salt)。
// 验证码不得以明文落库：即使数据库泄露，攻击者也无法直接读出有效验证码。
func hashVerifyCode(code string) (hash, salt string) {
	salt = models.GenerateSalt()
	hash = models.HashAnswer(code, salt)
	return hash, salt
}

// verifyVerifyCode 常量时间校验验证码，避免时序侧信道泄露哈希前缀。
func verifyVerifyCode(code, salt, hash string) bool {
	if salt == "" || hash == "" {
		return false
	}
	computed := models.HashAnswer(code, salt)
	return subtle.ConstantTimeCompare([]byte(computed), []byte(hash)) == 1
}

// CreateEmailCodeLog 创建邮件验证码发送记录。
func (s *PasswordResetSupportService) CreateEmailCodeLog(app *models.App, user *models.LicenseUser, code string, expiresAt time.Time) (*models.EmailLog, error) {
	codeHash, codeSalt := hashVerifyCode(code)
	emailLog := &models.EmailLog{
		AppID:               app.AppID,
		ToUserID:            user.UserID,
		ToUsername:          user.Username,
		ToEmail:             user.Email,
		Subject:             app.Name + " - 验证码",
		Content:             "密码重置验证码已生成，10分钟内有效。请勿泄露给他人。",
		Template:            "password_reset",
		VerifyCode:          codeHash,
		VerifyCodeSalt:      codeSalt,
		VerifyCodeExpiresAt: &expiresAt,
		Status:              models.EmailStatusPending,
		Provider:            "smtp",
	}
	if err := s.db.Create(emailLog).Error; err != nil {
		return nil, err
	}
	return emailLog, nil
}

// MarkEmailCodeLogSending moves an email reservation into the in-flight state.
// The conditional update prevents a second caller from sending the same code.
func (s *PasswordResetSupportService) MarkEmailCodeLogSending(emailLog *models.EmailLog, now time.Time) error {
	if emailLog == nil || emailLog.LogID == "" {
		return gorm.ErrInvalidData
	}
	if now.IsZero() {
		now = time.Now()
	}
	result := s.db.Model(&models.EmailLog{}).
		Where("log_id = ? AND status = ? AND (verify_code_expires_at IS NULL OR verify_code_expires_at > ?)", emailLog.LogID, models.EmailStatusPending, now).
		Updates(map[string]interface{}{"status": models.EmailStatusSending})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrPasswordResetDeliveryNotPending
	}
	emailLog.Status = models.EmailStatusSending
	return nil
}

// MarkEmailCodeLogFailed 标记邮件验证码发送失败。
func (s *PasswordResetSupportService) MarkEmailCodeLogFailed(emailLog *models.EmailLog, sendErr error) error {
	if emailLog == nil || emailLog.LogID == "" {
		return gorm.ErrInvalidData
	}
	errorMessage := ""
	if sendErr != nil {
		errorMessage = sendErr.Error()
	}
	result := s.db.Model(&models.EmailLog{}).
		Where("log_id = ? AND status IN ?", emailLog.LogID, []string{models.EmailStatusPending, models.EmailStatusSending}).
		Updates(map[string]interface{}{
			"status":        models.EmailStatusFailed,
			"error_message": errorMessage,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		if emailLog.Status == models.EmailStatusFailed || emailLog.Status == models.EmailStatusExpired || emailLog.Status == models.EmailStatusSuccess {
			return nil
		}
		return ErrPasswordResetDeliveryNotPending
	}
	if result.RowsAffected == 1 {
		emailLog.Status = models.EmailStatusFailed
		emailLog.ErrorMessage = errorMessage
	}
	return nil
}

// MarkEmailCodeLogSent 标记邮件验证码发送成功。
func (s *PasswordResetSupportService) MarkEmailCodeLogSent(emailLog *models.EmailLog, sentAt time.Time) error {
	if emailLog == nil || emailLog.LogID == "" {
		return gorm.ErrInvalidData
	}
	if sentAt.IsZero() {
		sentAt = time.Now()
	}
	messageID := "SMTP-" + emailLog.LogID
	result := s.db.Model(&models.EmailLog{}).
		Where("log_id = ? AND status IN ? AND (verify_code_expires_at IS NULL OR verify_code_expires_at > ?)", emailLog.LogID, []string{models.EmailStatusPending, models.EmailStatusSending}, sentAt).
		Updates(map[string]interface{}{
			"status":     models.EmailStatusSuccess,
			"sent_at":    sentAt,
			"message_id": messageID,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		if emailLog.Status == models.EmailStatusSuccess {
			return nil
		}
		return ErrPasswordResetDeliveryExpired
	}
	if result.RowsAffected == 1 {
		emailLog.Status = models.EmailStatusSuccess
		emailLog.SentAt = &sentAt
		emailLog.MessageID = messageID
	}
	return nil
}

// CreateSMSCodeLog 创建短信验证码发送记录。
func (s *PasswordResetSupportService) CreateSMSCodeLog(app *models.App, user *models.LicenseUser, code, provider string, expiresAt time.Time) (*models.SMSLog, error) {
	codeHash, codeSalt := hashVerifyCode(code)
	smsLog := &models.SMSLog{
		AppID:               app.AppID,
		ToUserID:            user.UserID,
		ToUsername:          user.Username,
		ToPhone:             user.Phone,
		Content:             app.Name + "密码重置验证码已生成，10分钟内有效。请勿泄露给他人。",
		Template:            "password_reset",
		VerifyCode:          codeHash,
		VerifyCodeSalt:      codeSalt,
		VerifyCodeExpiresAt: &expiresAt,
		Status:              models.SMSStatusPending,
		Provider:            provider,
	}
	if err := s.db.Create(smsLog).Error; err != nil {
		return nil, err
	}
	return smsLog, nil
}

// MarkSMSCodeLogSending moves an SMS reservation into the in-flight state.
func (s *PasswordResetSupportService) MarkSMSCodeLogSending(smsLog *models.SMSLog, now time.Time) error {
	if smsLog == nil || smsLog.LogID == "" {
		return gorm.ErrInvalidData
	}
	if now.IsZero() {
		now = time.Now()
	}
	result := s.db.Model(&models.SMSLog{}).
		Where("log_id = ? AND status = ? AND (verify_code_expires_at IS NULL OR verify_code_expires_at > ?)", smsLog.LogID, models.SMSStatusPending, now).
		Updates(map[string]interface{}{"status": models.SMSStatusSending})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrPasswordResetDeliveryNotPending
	}
	smsLog.Status = models.SMSStatusSending
	return nil
}

// MarkSMSCodeLogFailed 标记短信验证码发送失败。
func (s *PasswordResetSupportService) MarkSMSCodeLogFailed(smsLog *models.SMSLog, sendErr error) error {
	if smsLog == nil || smsLog.LogID == "" {
		return gorm.ErrInvalidData
	}
	errorMessage := ""
	if sendErr != nil {
		errorMessage = sendErr.Error()
	}
	result := s.db.Model(&models.SMSLog{}).
		Where("log_id = ? AND status IN ?", smsLog.LogID, []string{models.SMSStatusPending, models.SMSStatusSending}).
		Updates(map[string]interface{}{
			"status":        models.SMSStatusFailed,
			"error_message": errorMessage,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		if smsLog.Status == models.SMSStatusFailed || smsLog.Status == models.SMSStatusExpired || smsLog.Status == models.SMSStatusSuccess {
			return nil
		}
		return ErrPasswordResetDeliveryNotPending
	}
	if result.RowsAffected == 1 {
		smsLog.Status = models.SMSStatusFailed
		smsLog.ErrorMessage = errorMessage
	}
	return nil
}

// MarkSMSCodeLogSent 标记短信验证码发送成功。
func (s *PasswordResetSupportService) MarkSMSCodeLogSent(smsLog *models.SMSLog, sentAt time.Time, messageID string) error {
	if smsLog == nil || smsLog.LogID == "" {
		return gorm.ErrInvalidData
	}
	if sentAt.IsZero() {
		sentAt = time.Now()
	}
	if messageID == "" {
		messageID = "SMS-" + smsLog.LogID
	}
	result := s.db.Model(&models.SMSLog{}).
		Where("log_id = ? AND status IN ? AND (verify_code_expires_at IS NULL OR verify_code_expires_at > ?)", smsLog.LogID, []string{models.SMSStatusPending, models.SMSStatusSending}, sentAt).
		Updates(map[string]interface{}{
			"status":     models.SMSStatusSuccess,
			"sent_at":    sentAt,
			"message_id": messageID,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		if smsLog.Status == models.SMSStatusSuccess {
			return nil
		}
		return ErrPasswordResetDeliveryExpired
	}
	if result.RowsAffected == 1 {
		smsLog.Status = models.SMSStatusSuccess
		smsLog.SentAt = &sentAt
		smsLog.MessageID = messageID
	}
	return nil
}

// VerifyEmailCode 验证邮件验证码，成功后清空哈希与盐。
// 不再以明文 verify_code 做 SQL 等值匹配：先按身份+状态+有效期取最新记录，
// 再用常量时间比较校验哈希，避免将验证码作为查询条件暴露存在性。
func (s *PasswordResetSupportService) VerifyEmailCode(userID, email, code string, now time.Time) (bool, error) {
	var emailLog models.EmailLog
	err := s.db.Where("to_user_id = ? AND to_email = ? AND status = ? AND verify_code_expires_at > ?",
		userID, email, models.EmailStatusSuccess, now).
		Order(serviceCreatedAtDescOrder).
		First(&emailLog).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		return false, err
	}
	if !verifyVerifyCode(code, emailLog.VerifyCodeSalt, emailLog.VerifyCode) {
		return false, nil
	}
	result := s.db.Model(&models.EmailLog{}).
		Where("log_id = ? AND verify_code = ? AND verify_code_salt = ? AND status = ? AND verify_code_expires_at > ?",
			emailLog.LogID, emailLog.VerifyCode, emailLog.VerifyCodeSalt, models.EmailStatusSuccess, now).
		Updates(map[string]interface{}{
			"verify_code":      "",
			"verify_code_salt": "",
		})
	if result.Error != nil {
		return false, result.Error
	}
	if result.RowsAffected != 1 {
		return false, nil
	}
	return true, nil
}

// VerifySMSCode 验证短信验证码，成功后清空哈希与盐。
func (s *PasswordResetSupportService) VerifySMSCode(userID, phone, code string, now time.Time) (bool, error) {
	var smsLog models.SMSLog
	err := s.db.Where("to_user_id = ? AND to_phone = ? AND status = ? AND verify_code_expires_at > ?",
		userID, phone, models.SMSStatusSuccess, now).
		Order(serviceCreatedAtDescOrder).
		First(&smsLog).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		return false, err
	}
	if !verifyVerifyCode(code, smsLog.VerifyCodeSalt, smsLog.VerifyCode) {
		return false, nil
	}
	result := s.db.Model(&models.SMSLog{}).
		Where("log_id = ? AND verify_code = ? AND verify_code_salt = ? AND status = ? AND verify_code_expires_at > ?",
			smsLog.LogID, smsLog.VerifyCode, smsLog.VerifyCodeSalt, models.SMSStatusSuccess, now).
		Updates(map[string]interface{}{
			"verify_code":      "",
			"verify_code_salt": "",
		})
	if result.Error != nil {
		return false, result.Error
	}
	if result.RowsAffected != 1 {
		return false, nil
	}
	return true, nil
}

// CheckSendCooldown 检查验证码发送冷却。
func (s *PasswordResetSupportService) CheckSendCooldown(userID, appID, method string, cooldown int, now time.Time) (bool, int, error) {
	var err error
	var lastSentAt time.Time

	lastSentAt, err = s.latestCodeCreatedAt(userID, appID, method)
	if method != verificationMethodEmail && method != verificationMethodSMS {
		return true, 0, nil
	}

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return true, 0, nil
		}
		return false, 0, err
	}
	if lastSentAt.IsZero() {
		return true, 0, nil
	}

	elapsed := now.Sub(lastSentAt).Seconds()
	if elapsed < float64(cooldown) {
		return false, cooldown - int(elapsed), nil
	}

	return true, 0, nil
}

// CheckDailyLimit 检查验证码发送日限。
func (s *PasswordResetSupportService) CheckDailyLimit(userID, appID, method string, limit int, now time.Time) (bool, int, error) {
	today := now.Truncate(24 * time.Hour)
	var count int64
	var err error

	count, err = s.countDailyCodeLogs(userID, appID, method, today)
	if method != verificationMethodEmail && method != verificationMethodSMS {
		return true, 0, nil
	}

	if err != nil {
		return false, 0, err
	}
	if count >= int64(limit) {
		return false, int(count), nil
	}
	return true, int(count), nil
}

func (s *PasswordResetSupportService) latestCodeCreatedAt(userID, appID, method string) (time.Time, error) {
	switch method {
	case verificationMethodEmail:
		var log models.EmailLog
		err := s.db.Select("created_at").
			Where("to_user_id = ? AND app_id = ? AND status = ?", userID, appID, models.EmailStatusSuccess).
			Order(serviceCreatedAtDescOrder).First(&log).Error
		return log.CreatedAt, err
	case verificationMethodSMS:
		var log models.SMSLog
		err := s.db.Select("created_at").
			Where("to_user_id = ? AND app_id = ? AND status = ?", userID, appID, models.SMSStatusSuccess).
			Order(serviceCreatedAtDescOrder).First(&log).Error
		return log.CreatedAt, err
	default:
		return time.Time{}, nil
	}
}

func (s *PasswordResetSupportService) countDailyCodeLogs(userID, appID, method string, since time.Time) (int64, error) {
	var count int64
	var err error
	switch method {
	case verificationMethodEmail:
		err = s.db.Model(&models.EmailLog{}).
			Where("to_user_id = ? AND app_id = ? AND created_at >= ?", userID, appID, since).
			Count(&count).Error
	case verificationMethodSMS:
		err = s.db.Model(&models.SMSLog{}).
			Where("to_user_id = ? AND app_id = ? AND created_at >= ?", userID, appID, since).
			Count(&count).Error
	}
	return count, err
}
