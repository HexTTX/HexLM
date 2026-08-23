/******************************************************************************
 *  File: api/client_password_change.go
 *  Description: HTTP API handlers for client / password, providing ChangePasswordRequest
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

// ========== 改密 ==========

// ChangePasswordRequest 账号改密请求
type ChangePasswordRequest struct {
	Username           string `json:"username" binding:"required"`
	EmailOrPhone       string `json:"email_or_phone"`
	VerificationMethod string `json:"verification_method"`
	OldPassword        string `json:"old_password" binding:"required"`
	NewPassword        string `json:"new_password" binding:"required"`
	VerificationCode   string `json:"verification_code"`
	DeviceID           string `json:"device_id"`
	DeviceInfo         string `json:"device_info"`
	ClientVersion      string `json:"client_version"`
}

// ClientChangePassword 账号改密
func ClientChangePassword(c *gin.Context) {
	app := middleware.GetAppFromContext(c)
	if app == nil {
		kit.AppAuthFailed(c)
		return
	}

	// IP 限流检查（每分钟 5 次，突发 10 次）
	allowed, errMsg := checkRateLimit(c, 12*time.Second, 10)
	if !allowed {
		// 记录改密日志
		CreateChangePasswordLog(app.AppID, "", "", "", c.ClientIP(),
			c.GetHeader("User-Agent"), "", "", false, errMsg)
		kit.RateLimitedWithMessage(c, errMsg)
		return
	}

	var req ChangePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		// 记录改密日志
		CreateChangePasswordLog(app.AppID, req.Username, req.EmailOrPhone, req.DeviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, false, "参数错误")
		kit.ParamError(c)
		return
	}

	// 检查版本要求（如果配置了强制更新）
	if app.ForceUpdate && req.ClientVersion != "" {
		if err := ValidateClientVersion(app, req.ClientVersion); err != nil {
			// 记录改密日志
			CreateChangePasswordLog(app.AppID, req.Username, req.EmailOrPhone, req.DeviceID, c.ClientIP(),
				c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, false, err.Error())
			kit.ParamErrorWithMessage(c, err.Error())
			return
		}
	}

	// 传输后端：数据二次校检（防止客户端被篡改）
	// 检查数据是否为空（防止客户端被篡改后发送空数据）
	if req.Username == "" || req.OldPassword == "" || req.NewPassword == "" {
		// 记录改密日志
		CreateChangePasswordLog(app.AppID, req.Username, req.EmailOrPhone, req.DeviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, false, "二次校检不通过")
		kit.SystemInitFailed(c)
		return
	}
	if err := kit.ValidateAccountPassword(req.NewPassword); err != nil {
		CreateChangePasswordLog(app.AppID, req.Username, req.EmailOrPhone, req.DeviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, false, err.Error())
		kit.ParamErrorWithMessage(c, err.Error())
		return
	}

	authService := serviceProvider().ClientAuth()
	checkResult, err := authService.CheckChangePassword(services.ChangePasswordCheckInput{
		App:         app,
		Username:    req.Username,
		OldPassword: req.OldPassword,
	})
	if errors.Is(err, services.ErrChangePasswordAccountNotFound) {
		// 记录改密日志
		CreateChangePasswordLog(app.AppID, req.Username, req.EmailOrPhone, req.DeviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, false, "账号名称不存在")
		kit.AccountNameNotExist(c)
		return
	}
	if errors.Is(err, services.ErrChangePasswordOldPasswordIncorrect) {
		// 记录改密日志
		CreateChangePasswordLog(app.AppID, req.Username, req.EmailOrPhone, req.DeviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, false, "旧的密码不正确")
		kit.OldPasswordIncorrect(c)
		return
	}
	if err != nil {
		// 记录改密日志
		CreateChangePasswordLog(app.AppID, req.Username, req.EmailOrPhone, req.DeviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, false, "用户信息获取失败")
		kit.SystemError(c)
		return
	}
	if checkResult == nil || checkResult.User == nil {
		// 记录改密日志
		CreateChangePasswordLog(app.AppID, req.Username, req.EmailOrPhone, req.DeviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, false, "用户信息获取失败")
		kit.SystemError(c)
		return
	}
	user := *checkResult.User

	if err := verifyAppChallengeForScene(app, "reset_pwd", ternaryEmail(req.EmailOrPhone), ternaryPhone(req.EmailOrPhone), req.VerificationCode, req.VerificationMethod); err != nil {
		CreateChangePasswordLog(app.AppID, req.Username, req.EmailOrPhone, req.DeviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, false, err.Error())
		kit.VerifyFailed(c)
		return
	}

	// 传输后端：邮箱手机是否存在
	if req.EmailOrPhone != "" && user.Email != req.EmailOrPhone && user.Phone != req.EmailOrPhone {
		// 记录改密日志
		CreateChangePasswordLog(app.AppID, req.Username, req.EmailOrPhone, req.DeviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, false, "邮箱/手机不存在")
		kit.EmailPhoneNotExist(c)
		return
	}

	// 传输后端：机器指纹是否封禁
	if req.DeviceID != "" {
		isBanned, err := CheckDeviceBlacklist(app.AppID, req.DeviceID)
		if err != nil {
			// 记录改密日志
			CreateChangePasswordLog(app.AppID, req.Username, req.EmailOrPhone, req.DeviceID, c.ClientIP(),
				c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, false, "设备检查失败")
			kit.DeviceCheckFailed(c)
			return
		}
		if isBanned {
			// 记录改密日志
			CreateChangePasswordLog(app.AppID, req.Username, req.EmailOrPhone, req.DeviceID, c.ClientIP(),
				c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, false, "机器指纹被封禁")
			kit.DeviceBanned(c)
			return
		}
	}

	// 更新密码
	if err := authService.UpdateChangePassword(services.ChangePasswordUpdateInput{
		User:        &user,
		NewPassword: req.NewPassword,
	}); err != nil {
		if errors.Is(err, services.ErrChangePasswordHashFailed) {
			// 记录改密日志
			CreateChangePasswordLog(app.AppID, req.Username, req.EmailOrPhone, req.DeviceID, c.ClientIP(),
				c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, false, "密码加密失败")
			kit.SystemError(c)
			return
		}
		// 记录改密日志
		CreateChangePasswordLog(app.AppID, req.Username, req.EmailOrPhone, req.DeviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, false, "密码更新失败")
		kit.SystemError(c)
		return
	}

	// 记录改密日志
	CreateChangePasswordLog(app.AppID, req.Username, req.EmailOrPhone, req.DeviceID, c.ClientIP(),
		c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, true, "")

	c.JSON(http.StatusOK, gin.H{
		"code":    100,
		"message": "改密成功",
	})
}

// CreateChangePasswordLog records password-change auditing without changing
// the password operation response when audit persistence is unavailable.
func CreateChangePasswordLog(appID, username, emailOrPhone, deviceID, ip, userAgent, deviceInfo, clientVersion string, success bool, failReason string) {
	if err := serviceProvider().ClientAuth().CreateChangePasswordLog(services.ChangePasswordLogInput{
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
		kit.Logger.Warn("failed to persist client password change audit log", zap.Error(err))
	}
}

// ========== 忘密 ==========
