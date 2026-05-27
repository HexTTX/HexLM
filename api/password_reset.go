package api

import (
	"hexmlm/database/models"
	"time"
)

// ========== 密保问题相关函数 ==========

// getUserSecurityQuestions 获取用户的密保问题
func getUserSecurityQuestions(userID, appID string) ([]models.UserSecurityQuestion, error) {
	return serviceProvider().PasswordResetSupport().GetUserSecurityQuestions(userID, appID)
}

// verifySecurityAnswer 验证密保答案
func verifySecurityAnswer(userID, appID string, answers map[int]string) (bool, error) {
	return serviceProvider().PasswordResetSupport().VerifySecurityAnswer(userID, appID, answers)
}

// logSecurityQuestionUse 记录密保问题使用日志
func logSecurityQuestionUse(userID, appID, action string, questionID int, success bool, ip, userAgent string) {
	_ = serviceProvider().PasswordResetSupport().LogSecurityQuestionUse(userID, appID, action, questionID, success, ip, userAgent)
}

// ========== 验证码相关函数 ==========

// sendEmailCodeRecord 记录并发送邮件验证码
func sendEmailCodeRecord(app *models.App, user *models.LicenseUser, code string) error {
	expiresAt := time.Now().Add(10 * time.Minute)
	resetService := serviceProvider().PasswordResetSupport()
	emailLog, err := resetService.CreateEmailCodeLog(app, user, code, expiresAt)
	if err != nil {
		return err
	}

	if err := sendEmailCode(user.Email, code, app.Name); err != nil {
		_ = resetService.MarkEmailCodeLogFailed(emailLog, err)
		return err
	}

	if err := resetService.MarkEmailCodeLogSent(emailLog, time.Now()); err != nil {
		return err
	}

	return nil
}

// sendSMSCodeRecord 记录并发送短信验证码
func sendSMSCodeRecord(app *models.App, user *models.LicenseUser, code string) error {
	expiresAt := time.Now().Add(10 * time.Minute)
	resetService := serviceProvider().PasswordResetSupport()
	smsLog, err := resetService.CreateSMSCodeLog(app, user, code, GetConfigValue(models.ConfigSMSProvider), expiresAt)
	if err != nil {
		return err
	}

	configs := getConfigsByCategory("sms")
	var messageID string
	var sendErr error
	messageID, sendErr = sendSMSWithMessageID(configs, user.Phone, code)

	if sendErr != nil {
		_ = resetService.MarkSMSCodeLogFailed(smsLog, sendErr)
		return sendErr
	}

	if err := resetService.MarkSMSCodeLogSent(smsLog, time.Now(), messageID); err != nil {
		return err
	}

	return nil
}

// verifyEmailCode 验证邮件验证码
func verifyEmailCode(userID, email, code string) (bool, error) {
	return serviceProvider().PasswordResetSupport().VerifyEmailCode(userID, email, code, time.Now())
}

// verifySMSCode 验证短信验证码
func verifySMSCode(userID, phone, code string) (bool, error) {
	return serviceProvider().PasswordResetSupport().VerifySMSCode(userID, phone, code, time.Now())
}

// checkSendCooldown 检查发送冷却时间
func checkSendCooldown(userID, appID string, method string, cooldown int) (bool, int, error) {
	return serviceProvider().PasswordResetSupport().CheckSendCooldown(userID, appID, method, cooldown, time.Now())
}

// checkDailyLimit 检查今日发送次数限制
func checkDailyLimit(userID, appID string, method string, limit int) (bool, int, error) {
	return serviceProvider().PasswordResetSupport().CheckDailyLimit(userID, appID, method, limit, time.Now())
}
