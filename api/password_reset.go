/******************************************************************************
 *  File: api/password_reset.go
 *  Description: HTTP API handlers for password / reset, with helper functions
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

package api

import (
	"errors"
	"fmt"
	"hexlm/database/models"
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

// sendReservedEmailCode 发送已经预约的邮件验证码并更新交付结果。
func sendReservedEmailCode(app *models.App, user *models.LicenseUser, code string, emailLog *models.EmailLog) error {
	resetService := serviceProvider().PasswordResetSupport()
	if err := resetService.MarkEmailCodeLogSending(emailLog, time.Now()); err != nil {
		return err
	}

	if err := sendEmailCode(app.UserID, user.Email, code, app.Name); err != nil {
		if markErr := resetService.MarkEmailCodeLogFailed(emailLog, err); markErr != nil {
			return errors.Join(err, fmt.Errorf("record email delivery failure: %w", markErr))
		}
		return err
	}

	if err := resetService.MarkEmailCodeLogSent(emailLog, time.Now()); err != nil {
		return fmt.Errorf("email delivered but failed to record delivery: %w", err)
	}

	return nil
}

// sendReservedSMSCode 发送已经预约的短信验证码并更新交付结果。
func sendReservedSMSCode(app *models.App, user *models.LicenseUser, code string, smsLog *models.SMSLog) error {
	resetService := serviceProvider().PasswordResetSupport()
	if err := resetService.MarkSMSCodeLogSending(smsLog, time.Now()); err != nil {
		return err
	}

	var messageID string
	sendErr := errSMSConfigIncomplete
	if configs := ownerDeliveryConfigs(app.UserID, models.SenderChannelSMS); len(configs) > 0 {
		messageID, sendErr = sendSMSWithMessageID(configs, user.Phone, code)
	}

	if sendErr != nil {
		if markErr := resetService.MarkSMSCodeLogFailed(smsLog, sendErr); markErr != nil {
			return errors.Join(sendErr, fmt.Errorf("record SMS delivery failure: %w", markErr))
		}
		return sendErr
	}

	if err := resetService.MarkSMSCodeLogSent(smsLog, time.Now(), messageID); err != nil {
		return fmt.Errorf("SMS delivered but failed to record delivery: %w", err)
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
