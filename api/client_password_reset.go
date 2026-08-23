/******************************************************************************
 *  File: api/client_password_reset.go
 *  Description: HTTP API handlers for client / password / reset, providing ResetRequestRequest and related types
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
	"net/http"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/middleware"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
)

// ========== 密码重置流程 ==========

// ResetRequestRequest 重置请求（第一步：查询用户）
type ResetRequestRequest struct {
	Username string `json:"username" binding:"required"`
}

// ClientResetRequest 开始重置密码流程
func ClientResetRequest(c *gin.Context) {
	app := middleware.GetAppFromContext(c)
	if app == nil {
		kit.AppAuthFailed(c)
		return
	}

	// IP 限流检查（每分钟 3 次，突发 5 次）
	allowed, errMsg := checkRateLimit(c, 20*time.Second, 5)
	if !allowed {
		kit.RateLimitedWithMessage(c, errMsg)
		return
	}

	var req ResetRequestRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		kit.ParamError(c)
		return
	}

	authService := serviceProvider().ClientAuth()
	resetCheck, err := authService.CheckResetRequest(services.ResetRequestCheckInput{
		App:      app,
		Username: req.Username,
		Now:      time.Now(),
	})
	if err != nil {
		kit.SystemError(c)
		return
	}
	if resetCheck == nil {
		kit.UserNotExist(c)
		return
	}
	if resetCheck.Failure == services.ResetRequestFailureNotFound {
		kit.UserNotExist(c)
		return
	}
	if resetCheck.Failure == services.ResetRequestFailureBanned {
		kit.AccountDisabled(c)
		return
	}
	if resetCheck.Failure == services.ResetRequestFailureLocked {
		c.JSON(http.StatusForbidden, gin.H{
			"code":  kit.CodeTooFrequent,
			"error": "操作过于频繁，请稍后再试",
			"data":  gin.H{"locked_minutes": resetCheck.LockedRemainingMinutes},
		})
		return
	}
	if resetCheck.Failure == services.ResetRequestFailureDailyLimit {
		kit.ResetDailyLimit(c)
		return
	}
	if resetCheck.User == nil {
		kit.UserNotExist(c)
		return
	}
	user := *resetCheck.User

	// 返回用户可用的验证方式
	methods := strings.Split(app.AuthMethods, ",")
	available := []gin.H{}

	for _, m := range methods {
		m = strings.TrimSpace(m)
		switch m {
		case "email":
			if user.Email != "" && GetConfigValue("email_enabled") == "true" {
				// 脱敏邮箱
				email := maskEmail(user.Email)
				available = append(available, gin.H{"method": "email", "hint": email})
			}
		case "sms":
			if user.Phone != "" && GetConfigValue("sms_enabled") == "true" {
				// 脱敏手机号
				phone := maskPhone(user.Phone)
				available = append(available, gin.H{"method": "sms", "hint": phone})
			}
		case "security":
			// 密保问题验证
			questions, err := getUserSecurityQuestions(user.UserID, app.AppID)
			if err == nil && len(questions) > 0 {
				questionTexts := make([]string, len(questions))
				for i, q := range questions {
					questionTexts[i] = q.Question
				}
				available = append(available, gin.H{
					"method":    "security",
					"questions": questionTexts,
				})
			}
		case "device":
			if user.DeviceID != "" {
				available = append(available, gin.H{"method": "device"})
			}
		case "card":
			available = append(available, gin.H{"method": "card"})
		case "manual":
			available = append(available, gin.H{"method": "manual"})
		}
	}

	if len(available) == 0 {
		kit.NoVerificationMethod(c)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 100,
		"data": gin.H{
			"user_id":  user.UserID,
			"username": user.Username,
			"methods":  available,
		},
	})
}

// SendCodeRequest 发送验证码请求
type SendCodeRequest struct {
	Username string `json:"username" binding:"required"`
	Method   string `json:"method"` // email 或 sms
}

// ClientSendResetCode 发送验证码
func ClientSendResetCode(c *gin.Context) {
	app := middleware.GetAppFromContext(c)
	if app == nil {
		kit.AppAuthFailed(c)
		return
	}

	// IP 限流检查（每分钟 3 次，突发 5 次）
	allowed, errMsg := checkRateLimit(c, 20*time.Second, 5)
	if !allowed {
		kit.RateLimitedWithMessage(c, errMsg)
		return
	}

	var req SendCodeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		kit.ParamError(c)
		return
	}

	now := time.Now()
	code := generateVerifyCode()
	provider := ""
	if req.Method == "sms" {
		provider = GetConfigValue(models.ConfigSMSProvider)
	}

	authService := serviceProvider().ClientAuth()
	codeGate, err := authService.ReserveResetCodeSend(services.ReserveResetCodeInput{
		App:       app,
		Username:  req.Username,
		Method:    req.Method,
		Code:      code,
		Provider:  provider,
		ExpiresAt: now.Add(10 * time.Minute),
		Now:       now,
	})
	if err != nil {
		kit.SystemError(c)
		return
	}
	if codeGate == nil {
		kit.UserNotExist(c)
		return
	}
	if codeGate.Failure == services.ResetCodeGateFailureMethodDisabled {
		kit.UnsupportedVerification(c)
		return
	}
	if codeGate.Failure == services.ResetCodeGateFailureUnsupportedMethod {
		kit.UnsupportedVerification(c)
		return
	}
	if codeGate.Failure == services.ResetCodeGateFailureNotFound {
		kit.UserNotExist(c)
		return
	}
	if codeGate.Failure == services.ResetCodeGateFailureBanned {
		kit.AccountDisabled(c)
		return
	}
	if codeGate.Failure == services.ResetCodeGateFailureLocked {
		kit.TooFrequent(c)
		return
	}
	if codeGate.Failure == services.ResetCodeGateFailureCooldown {
		c.JSON(http.StatusTooManyRequests, gin.H{
			"code":  kit.CodeRateLimited,
			"error": "请求过于频繁",
			"data":  gin.H{"cooldown": codeGate.CooldownRemaining},
		})
		return
	}
	if codeGate.Failure == services.ResetCodeGateFailureDailyLimit {
		kit.VerificationDailyLimit(c)
		return
	}
	if codeGate.User == nil {
		kit.UserNotExist(c)
		return
	}
	user := *codeGate.User

	// 发送验证码
	var sendErr error
	switch req.Method {
	case "email":
		if user.Email == "" {
			kit.EmailNotBound(c)
			return
		}
		if codeGate.EmailLog == nil {
			kit.SystemError(c)
			return
		}
		sendErr = sendReservedEmailCode(app, &user, code, codeGate.EmailLog)
	case "sms":
		if user.Phone == "" {
			kit.PhoneNotBound(c)
			return
		}
		if codeGate.SMSLog == nil {
			kit.SystemError(c)
			return
		}
		sendErr = sendReservedSMSCode(app, &user, code, codeGate.SMSLog)
	default:
		kit.UnsupportedVerification(c)
		return
	}

	if sendErr != nil {
		kit.SendFailedWithError(c, sendErr)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    100,
		"message": "验证码已发送",
		"data": gin.H{
			"expires_in": 600, // 10分钟有效
		},
	})
}

// VerifyResetRequest 验证身份请求
type VerifyResetRequest struct {
	Username string `json:"username" binding:"required"`
	Method   string `json:"method"`    // email, sms, security, device, card, manual
	Code     string `json:"code"`      // 验证码（email/sms/manual）
	Answer1  string `json:"answer1"`   // 密保答案1
	Answer2  string `json:"answer2"`   // 密保答案2
	DeviceID string `json:"device_id"` // 设备ID
	CardCode string `json:"card_code"` // 卡密
}

// resolveResetVerifyGate maps service gate outcomes to stable API responses
// before the handler uses the returned user.
func resolveResetVerifyGate(c *gin.Context, gateResult *services.ResetVerifyGateResult) (*models.LicenseUser, bool) {
	if gateResult == nil {
		kit.SystemError(c)
		return nil, false
	}

	switch gateResult.Failure {
	case services.ResetVerifyGateFailureMethodDisabled, services.ResetVerifyGateFailureUnsupportedMethod:
		kit.UnsupportedVerification(c)
		return nil, false
	case services.ResetVerifyGateFailureNotFound:
		kit.UserNotExist(c)
		return nil, false
	case services.ResetVerifyGateFailureBanned:
		kit.AccountDisabled(c)
		return nil, false
	case services.ResetVerifyGateFailureLocked:
		kit.TooFrequent(c)
		return nil, false
	}

	if gateResult.Failure != services.ResetVerifyGateFailureNone || gateResult.User == nil {
		kit.UnsupportedVerification(c)
		return nil, false
	}
	return gateResult.User, true
}

// ClientVerifyReset 验证身份
func ClientVerifyReset(c *gin.Context) {
	app := middleware.GetAppFromContext(c)
	if app == nil {
		kit.AppAuthFailed(c)
		return
	}

	// IP 限流检查（每分钟 5 次，突发 10 次）
	allowed, errMsg := checkRateLimit(c, 12*time.Second, 10)
	if !allowed {
		kit.RateLimitedWithMessage(c, errMsg)
		return
	}

	var req VerifyResetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		kit.ParamError(c)
		return
	}

	authService := serviceProvider().ClientAuth()
	gateResult, err := authService.CheckResetVerifyGate(services.ResetVerifyGateInput{
		App:      app,
		Username: req.Username,
		Method:   req.Method,
	})
	if err != nil {
		kit.SystemError(c)
		return
	}
	userRecord, ok := resolveResetVerifyGate(c, gateResult)
	if !ok {
		return
	}
	user := *userRecord

	// 验证身份
	verified := false
	switch req.Method {
	case "email", "sms":
		// 验证码验证
		var valid bool
		var err error
		if req.Method == "email" {
			valid, err = verifyEmailCode(user.UserID, user.Email, req.Code)
		} else {
			valid, err = verifySMSCode(user.UserID, user.Phone, req.Code)
		}

		if err != nil || !valid {
			handleVerifyFail(app, &user)
			kit.VerifyCodeInvalid(c)
			return
		}
		verified = true

	case "security":
		// 密保问题验证
		if len(req.Answer1) == 0 {
			kit.SecurityAnswerRequired(c)
			return
		}

		// 构建答案映射
		answers := make(map[int]string)
		answers[1] = req.Answer1
		if req.Answer2 != "" {
			answers[2] = req.Answer2
		}

		valid, err := verifySecurityAnswer(user.UserID, app.AppID, answers)
		if err != nil || !valid {
			// 记录验证失败日志
			logSecurityQuestionUse(user.UserID, app.AppID, models.SecurityQuestionActionVerify, 0, false, c.ClientIP(), c.Request.UserAgent())
			handleVerifyFail(app, &user)
			kit.SecurityAnswerWrong(c)
			return
		}

		// 记录验证成功日志
		logSecurityQuestionUse(user.UserID, app.AppID, models.SecurityQuestionActionVerify, 0, true, c.ClientIP(), c.Request.UserAgent())
		verified = true

	case "device":
		// 设备验证
		if user.DeviceID == "" {
			kit.DeviceNotBound(c)
			return
		}
		if user.DeviceID != req.DeviceID {
			handleVerifyFail(app, &user)
			kit.DeviceMismatch(c)
			return
		}
		verified = true

	case "card":
		// 卡密验证
		if err := authService.ValidateResetVerifyCard(app.AppID, req.CardCode, user.UserID); err != nil {
			handleVerifyFail(app, &user)
			kit.CardInvalidForUser(c)
			return
		}
		verified = true

	case "manual":
		// 人工重置码验证
		if req.Code == "" {
			kit.ResetCodeInvalid(c)
			return
		}
		if !authService.VerifyManualResetCode(&user, req.Code) || user.PendingVerifyExpires == nil || user.PendingVerifyExpires.Before(time.Now()) {
			handleVerifyFail(app, &user)
			kit.ResetCodeInvalid(c)
			return
		}
		verified = true

	default:
		kit.UnsupportedVerification(c)
		return
	}

	if !verified {
		kit.VerifyFailed(c)
		return
	}

	// 验证成功，生成重置令牌
	resetToken := generateResetToken()
	tokenExpire := time.Now().Add(15 * time.Minute)

	// 存储重置令牌（复用 pending_verify_code 字段）
	if err := authService.StoreResetToken(services.StoreResetTokenInput{
		User:      &user,
		Token:     resetToken,
		ExpiresAt: tokenExpire,
	}); err != nil {
		kit.SystemError(c)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    100,
		"message": "验证成功",
		"data": gin.H{
			"reset_token": resetToken,
			"expires_in":  900, // 15分钟有效
		},
	})
}

// ResetPasswordRequest 重置密码请求
type ResetPasswordRequest struct {
	Username    string `json:"username" binding:"required"`
	ResetToken  string `json:"reset_token" binding:"required"`
	NewPassword string `json:"new_password" binding:"required"`
}

// ClientResetPassword 重置密码
func ClientResetPassword(c *gin.Context) {
	app := middleware.GetAppFromContext(c)
	if app == nil {
		kit.AppAuthFailed(c)
		return
	}

	// IP 限流检查（每分钟 3 次，突发 5 次）
	allowed, errMsg := checkRateLimit(c, 20*time.Second, 5)
	if !allowed {
		kit.RateLimitedWithMessage(c, errMsg)
		return
	}

	var req ResetPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		kit.ParamError(c)
		return
	}

	authService := serviceProvider().ClientAuth()
	resetResult, err := authService.ResetPassword(services.ResetPasswordInput{
		App:         app,
		Username:    req.Username,
		ResetToken:  req.ResetToken,
		NewPassword: req.NewPassword,
	})
	if err != nil {
		kit.SystemError(c)
		return
	}
	switch resetResult.Failure {
	case services.ResetPasswordFailureNotFound:
		kit.UserNotExist(c)
		return
	case services.ResetPasswordFailureTokenInvalid:
		kit.ResetTokenInvalid(c)
		return
	case services.ResetPasswordFailureTokenExpired:
		kit.ResetTokenExpired(c)
		return
	}
	if resetResult.PasswordValidationError != "" {
		kit.ParamErrorWithMessage(c, resetResult.PasswordValidationError)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    100,
		"message": "密码重置成功，请重新登录",
	})
}
