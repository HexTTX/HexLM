/******************************************************************************
 *  File: api/client_password_forget.go
 *  Description: HTTP API handlers for client / password, providing ForgetPasswordRequest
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
	"net/http"
	"time"

	"hexlm/internal/kit"
	"hexlm/internal/middleware"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type ForgetPasswordRequest struct {
	Username           string `json:"username" binding:"required"`
	EmailOrPhone       string `json:"email_or_phone" binding:"required"`
	VerificationMethod string `json:"verification_method"`
	NewPassword        string `json:"new_password" binding:"required"`
	VerificationCode   string `json:"verification_code"`
	DeviceID           string `json:"device_id"`
	DeviceInfo         string `json:"device_info"`
	ClientVersion      string `json:"client_version"`
}

// ClientForgetPassword 账号忘密
func ClientForgetPassword(c *gin.Context) {
	app := middleware.GetAppFromContext(c)
	if app == nil {
		kit.AppAuthFailed(c)
		return
	}

	// IP 限流检查（每分钟 3 次，突发 5 次）
	allowed, errMsg := checkRateLimit(c, 20*time.Second, 5)
	if !allowed {
		// 记录忘密日志
		CreateForgetPasswordLog(app.AppID, "", "", "", c.ClientIP(),
			c.GetHeader("User-Agent"), "", "", false, errMsg)
		kit.RateLimitedWithMessage(c, errMsg)
		return
	}

	var req ForgetPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		// 记录忘密日志
		CreateForgetPasswordLog(app.AppID, req.Username, req.EmailOrPhone, req.DeviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, false, "参数错误")
		kit.ParamError(c)
		return
	}

	// 检查版本要求（如果配置了强制更新）
	if app.ForceUpdate && req.ClientVersion != "" {
		if err := ValidateClientVersion(app, req.ClientVersion); err != nil {
			// 记录忘密日志
			CreateForgetPasswordLog(app.AppID, req.Username, req.EmailOrPhone, req.DeviceID, c.ClientIP(),
				c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, false, err.Error())
			kit.ParamErrorWithMessage(c, err.Error())
			return
		}
	}

	// 传输后端：数据二次校检（防止客户端被篡改）
	// 检查数据是否为空（防止客户端被篡改后发送空数据）
	if req.Username == "" || req.EmailOrPhone == "" || req.NewPassword == "" {
		// 记录忘密日志
		CreateForgetPasswordLog(app.AppID, req.Username, req.EmailOrPhone, req.DeviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, false, "二次校检不通过")
		kit.SystemInitFailed(c)
		return
	}
	if err := kit.ValidateAccountPassword(req.NewPassword); err != nil {
		CreateForgetPasswordLog(app.AppID, req.Username, req.EmailOrPhone, req.DeviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, false, err.Error())
		kit.ParamErrorWithMessage(c, err.Error())
		return
	}

	authService := serviceProvider().ClientAuth()
	checkResult, err := authService.CheckForgetPassword(services.ForgetPasswordCheckInput{
		App:      app,
		Username: req.Username,
	})
	if errors.Is(err, services.ErrForgetPasswordAccountNotFound) {
		// 记录忘密日志
		CreateForgetPasswordLog(app.AppID, req.Username, req.EmailOrPhone, req.DeviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, false, "账号名称不存在")
		kit.AccountNameNotExist(c)
		return
	}
	if err != nil {
		// 记录忘密日志
		CreateForgetPasswordLog(app.AppID, req.Username, req.EmailOrPhone, req.DeviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, false, "用户信息获取失败")
		kit.SystemError(c)
		return
	}
	if checkResult == nil || checkResult.User == nil {
		// 记录忘密日志
		CreateForgetPasswordLog(app.AppID, req.Username, req.EmailOrPhone, req.DeviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, false, "用户信息获取失败")
		kit.SystemError(c)
		return
	}
	user := *checkResult.User

	if err := verifyAppChallengeForScene(app, "reset_pwd", ternaryEmail(req.EmailOrPhone), ternaryPhone(req.EmailOrPhone), req.VerificationCode, req.VerificationMethod); err != nil {
		CreateForgetPasswordLog(app.AppID, req.Username, req.EmailOrPhone, req.DeviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, false, err.Error())
		kit.VerifyFailed(c)
		return
	}

	// 传输后端：邮箱手机是否存在
	if err := authService.ValidateForgetPasswordContact(services.ForgetPasswordContactInput{
		User:         &user,
		EmailOrPhone: req.EmailOrPhone,
	}); errors.Is(err, services.ErrForgetPasswordContactNotMatch) {
		// 记录忘密日志
		CreateForgetPasswordLog(app.AppID, req.Username, req.EmailOrPhone, req.DeviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, false, "邮箱/手机不存在")
		kit.EmailPhoneNotExist(c)
		return
	} else if err != nil {
		// 记录忘密日志
		CreateForgetPasswordLog(app.AppID, req.Username, req.EmailOrPhone, req.DeviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, false, "用户信息获取失败")
		kit.SystemError(c)
		return
	}

	// 传输后端：机器指纹是否封禁
	if req.DeviceID != "" {
		isBanned, err := CheckDeviceBlacklist(app.AppID, req.DeviceID)
		if err != nil {
			// 记录忘密日志
			CreateForgetPasswordLog(app.AppID, req.Username, req.EmailOrPhone, req.DeviceID, c.ClientIP(),
				c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, false, "设备检查失败")
			kit.DeviceCheckFailed(c)
			return
		}
		if isBanned {
			// 记录忘密日志
			CreateForgetPasswordLog(app.AppID, req.Username, req.EmailOrPhone, req.DeviceID, c.ClientIP(),
				c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, false, "机器指纹被封禁")
			kit.DeviceBanned(c)
			return
		}
	}

	// 更新密码
	if err := authService.UpdateForgetPassword(services.ForgetPasswordUpdateInput{
		User:        &user,
		NewPassword: req.NewPassword,
	}); err != nil {
		if errors.Is(err, services.ErrForgetPasswordHashFailed) {
			// 记录忘密日志
			CreateForgetPasswordLog(app.AppID, req.Username, req.EmailOrPhone, req.DeviceID, c.ClientIP(),
				c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, false, "密码加密失败")
			kit.SystemError(c)
			return
		}
		// 记录忘密日志
		CreateForgetPasswordLog(app.AppID, req.Username, req.EmailOrPhone, req.DeviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, false, "密码更新失败")
		kit.SystemError(c)
		return
	}

	// 记录忘密日志
	CreateForgetPasswordLog(app.AppID, req.Username, req.EmailOrPhone, req.DeviceID, c.ClientIP(),
		c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, true, "")

	c.JSON(http.StatusOK, gin.H{
		"code":    100,
		"message": "忘密成功",
	})
}

// CreateForgetPasswordLog records password-reset auditing without changing
// the reset response when audit persistence is unavailable.
func CreateForgetPasswordLog(appID, username, emailOrPhone, deviceID, ip, userAgent, deviceInfo, clientVersion string, success bool, failReason string) {
	if err := serviceProvider().ClientAuth().CreateForgetPasswordLog(services.ForgetPasswordLogInput{
		AppID:         appID,
		Username:      username,
		EmailOrPhone:  emailOrPhone,
		DeviceID:      deviceID,
		IP:            ip,
		UserAgent:     userAgent,
		DeviceInfo:    deviceInfo,
		ClientVersion: clientVersion,
		Success:       success,
		FailReason:    failReason,
	}); err != nil {
		kit.Logger.Warn("failed to persist client password reset audit log", zap.Error(err))
	}
}
