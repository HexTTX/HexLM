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

	"hexlm/database/models"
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

	req, ok := prepareChangePasswordRequest(c, app)
	if !ok {
		return
	}

	authService := serviceProvider().ClientAuth()
	checkResult, err := authService.CheckChangePassword(services.ChangePasswordCheckInput{
		App:         app,
		Username:    req.Username,
		OldPassword: req.OldPassword,
	})
	if handleChangePasswordCheckError(c, app, req, err) {
		return
	}
	if checkResult == nil || checkResult.User == nil {
		logChangePassword(c, app.AppID, req, false, "用户信息获取失败")
		kit.SystemError(c)
		return
	}
	user := *checkResult.User

	if err := verifyAppChallengeForScene(app, "reset_pwd", ternaryEmail(req.EmailOrPhone), ternaryPhone(req.EmailOrPhone), req.VerificationCode, req.VerificationMethod); err != nil {
		logChangePassword(c, app.AppID, req, false, err.Error())
		kit.VerifyFailed(c)
		return
	}

	if req.EmailOrPhone != "" && user.Email != req.EmailOrPhone && user.Phone != req.EmailOrPhone {
		logChangePassword(c, app.AppID, req, false, "邮箱/手机不存在")
		kit.EmailPhoneNotExist(c)
		return
	}

	if !checkChangePasswordDevice(c, app, req) {
		return
	}

	if err := authService.UpdateChangePassword(services.ChangePasswordUpdateInput{
		User:        &user,
		NewPassword: req.NewPassword,
	}); err != nil {
		if errors.Is(err, services.ErrChangePasswordHashFailed) {
			logChangePassword(c, app.AppID, req, false, "密码加密失败")
			kit.SystemError(c)
			return
		}
		logChangePassword(c, app.AppID, req, false, "密码更新失败")
		kit.SystemError(c)
		return
	}

	logChangePassword(c, app.AppID, req, true, "")

	c.JSON(http.StatusOK, gin.H{
		"code":    100,
		"message": "改密成功",
	})
}

func prepareChangePasswordRequest(c *gin.Context, app *models.App) (ChangePasswordRequest, bool) {
	var req ChangePasswordRequest
	allowed, errMsg := checkRateLimit(c, 12*time.Second, 10)
	if !allowed {
		logChangePassword(c, app.AppID, req, false, errMsg)
		kit.RateLimitedWithMessage(c, errMsg)
		return req, false
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		logChangePassword(c, app.AppID, req, false, "参数错误")
		kit.ParamError(c)
		return req, false
	}
	if app.ForceUpdate && req.ClientVersion != "" {
		if err := ValidateClientVersion(app, req.ClientVersion); err != nil {
			logChangePassword(c, app.AppID, req, false, err.Error())
			kit.ParamErrorWithMessage(c, err.Error())
			return req, false
		}
	}
	if req.Username == "" || req.OldPassword == "" || req.NewPassword == "" {
		logChangePassword(c, app.AppID, req, false, "二次校检不通过")
		kit.SystemInitFailed(c)
		return req, false
	}
	if err := kit.ValidateAccountPassword(req.NewPassword); err != nil {
		logChangePassword(c, app.AppID, req, false, err.Error())
		kit.ParamErrorWithMessage(c, err.Error())
		return req, false
	}
	return req, true
}

func handleChangePasswordCheckError(c *gin.Context, app *models.App, req ChangePasswordRequest, err error) bool {
	switch {
	case errors.Is(err, services.ErrChangePasswordAccountNotFound):
		logChangePassword(c, app.AppID, req, false, "账号名称不存在")
		kit.AccountNameNotExist(c)
	case errors.Is(err, services.ErrChangePasswordOldPasswordIncorrect):
		logChangePassword(c, app.AppID, req, false, "旧的密码不正确")
		kit.OldPasswordIncorrect(c)
	case err != nil:
		logChangePassword(c, app.AppID, req, false, "用户信息获取失败")
		kit.SystemError(c)
	default:
		return false
	}
	return true
}

func checkChangePasswordDevice(c *gin.Context, app *models.App, req ChangePasswordRequest) bool {
	if req.DeviceID == "" {
		return true
	}
	isBanned, err := CheckDeviceBlacklist(app.AppID, req.DeviceID)
	if err != nil {
		logChangePassword(c, app.AppID, req, false, "设备检查失败")
		kit.DeviceCheckFailed(c)
		return false
	}
	if isBanned {
		logChangePassword(c, app.AppID, req, false, "机器指纹被封禁")
		kit.DeviceBanned(c)
		return false
	}
	return true
}

// CreateChangePasswordLog records password-change auditing without changing
// the password operation response when audit persistence is unavailable.
func logChangePassword(c *gin.Context, appID string, req ChangePasswordRequest, success bool, failReason string) {
	CreateChangePasswordLog(services.ChangePasswordLogInput{
		AppID:         appID,
		Username:      req.Username,
		EmailOrPhone:  req.EmailOrPhone,
		DeviceID:      req.DeviceID,
		IP:            c.ClientIP(),
		UserAgent:     c.GetHeader(clientUserAgentHeader),
		DeviceInfo:    req.DeviceInfo,
		ClientVersion: req.ClientVersion,
		Success:       success,
		FailReason:    failReason,
	})
}

func CreateChangePasswordLog(input services.ChangePasswordLogInput) {
	if err := serviceProvider().ClientAuth().CreateChangePasswordLog(input); err != nil {
		kit.Logger.Warn("failed to persist client password change audit log", zap.Error(err))
	}
}

// ========== 忘密 ==========
