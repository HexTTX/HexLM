/******************************************************************************
 *  File: api/client_password_verification.go
 *  Description: HTTP API handlers for client / password / verification, exposing SendVerificationCode, VerifyVerificationCode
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
	cryptoRand "crypto/rand"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/middleware"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
)

// ========== 验证码发送和验证 ==========

// SendVerificationCode 发送验证码
func SendVerificationCode(c *gin.Context) {
	app := middleware.GetAppFromContext(c)
	if app == nil {
		kit.AppAuthFailed(c)
		return
	}

	allowed, errMsg := checkRateLimit(c, 20*time.Second, 5)
	if !allowed {
		kit.RateLimitedWithMessage(c, errMsg)
		return
	}

	var req struct {
		Type   string `json:"type" binding:"required"`   // register, reset_pwd, login, recharge
		Target string `json:"target" binding:"required"` // 邮箱或手机号
		Method string `json:"method"`                    // email 或 sms
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		kit.ParamError(c)
		return
	}

	if !appChallengeSceneEnabled(app, req.Type) {
		kit.VerificationSceneDisabled(c)
		return
	}

	req.Target = strings.TrimSpace(req.Target)
	isEmail := strings.Contains(req.Target, "@")
	method := strings.ToLower(strings.TrimSpace(req.Method))
	if method == "" {
		if isEmail {
			method = "email"
		} else {
			method = "sms"
		}
	}
	if (method == "email") != isEmail {
		kit.ParamErrorWithMessage(c, "验证方式与目标类型不匹配")
		return
	}
	if method != "email" && method != "sms" {
		kit.ParamErrorWithMessage(c, "验证方式必须为 email 或 sms")
		return
	}
	if isEmail {
		regex := regexp.MustCompile(`^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}$`)
		if !regex.MatchString(req.Target) {
			kit.EmailFormatError(c)
			return
		}
		if GetConfigValue(models.ConfigEmailEnabled) != "true" {
			kit.EmailVerifyDisabled(c)
			return
		}
	} else {
		regex := regexp.MustCompile(`^1[3-9]\d{9}$`)
		if !regex.MatchString(req.Target) {
			kit.PhoneFormatError(c)
			return
		}
		if GetConfigValue(models.ConfigSMSEnabled) != "true" {
			kit.SmsVerifyDisabled(c)
			return
		}
	}

	b := make([]byte, 3)
	_, err := cryptoRand.Read(b)
	if err != nil {
		kit.SystemError(c)
		return
	}
	code := fmt.Sprintf("%06d", int(b[0])*10000+int(b[1])*100+int(b[2]))
	expiresAt := time.Now().Add(10 * time.Minute)

	reserveResult, err := serviceProvider().ClientAuth().ReserveVerificationCode(services.ReserveVerificationCodeInput{
		AppID: app.AppID, CodeType: req.Type, Target: req.Target, Code: code, ExpiresAt: expiresAt, IP: c.ClientIP(),
		Cooldown: app.ResetCodeCooldown, DailyLimit: app.ResetCodeDailyLimit,
	})
	if err != nil {
		kit.SystemError(c)
		return
	}
	switch reserveResult.Failure {
	case services.VerificationCodeGateFailureCooldown:
		c.JSON(http.StatusTooManyRequests, gin.H{"code": kit.CodeRateLimited, "error": fmt.Sprintf("验证码发送过于频繁，请%d秒后再试", app.ResetCodeCooldown), "data": gin.H{"cooldown": app.ResetCodeCooldown}})
		return
	case services.VerificationCodeGateFailureDailyLimit:
		c.JSON(http.StatusTooManyRequests, gin.H{"code": kit.CodeVerificationDailyLimit, "error": fmt.Sprintf("今日验证码发送次数已达上限（%d次）", app.ResetCodeDailyLimit), "data": gin.H{"daily_limit": app.ResetCodeDailyLimit}})
		return
	}
	if reserveResult.VerificationCode == nil {
		kit.SystemError(c)
		return
	}
	verificationCode := reserveResult.VerificationCode
	authService := serviceProvider().ClientAuth()

	var sendErr error
	if isEmail {
		sendErr = sendEmailCode(req.Target, code, app.Name)
	} else {
		sendErr = sendSMSCode(req.Target, code)
	}

	if sendErr != nil {
		_ = authService.FailVerificationCode(services.FailVerificationCodeInput{ID: verificationCode.ID, Error: sendErr})
		kit.SendFailedWithError(c, sendErr)
		return
	}
	if err := authService.PublishVerificationCode(services.PublishVerificationCodeInput{ID: verificationCode.ID}); err != nil {
		kit.SystemError(c)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    100,
		"message": "验证码已发送",
		"data": gin.H{
			"expires_in": 600,
		},
	})
}

// VerifyVerificationCode 验证验证码
func VerifyVerificationCode(appID, codeType, target, code string) (bool, error) {
	if err := serviceProvider().ClientAuth().ConsumeVerificationCode(services.ConsumeVerificationCodeInput{
		AppID:    appID,
		CodeType: codeType,
		Target:   target,
		Code:     code,
	}); err != nil {
		return false, err
	}
	return true, nil
}
