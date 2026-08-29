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

	"hexlm/database/models"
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

const forgetPasswordUserInfoError = "用户信息获取失败" // #nosec G101 -- user-facing error text, not a credential

func prepareForgetPasswordRequest(c *gin.Context, app *models.App) (ForgetPasswordRequest, bool) {
	var req ForgetPasswordRequest
	allowed, errMsg := checkRateLimit(c, 20*time.Second, 5)
	if !allowed {
		logForgetPassword(c, app.AppID, req, false, errMsg)
		kit.RateLimitedWithMessage(c, errMsg)
		return req, false
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		logForgetPassword(c, app.AppID, req, false, "参数错误")
		kit.ParamError(c)
		return req, false
	}
	if app.ForceUpdate && req.ClientVersion != "" {
		if err := ValidateClientVersion(app, req.ClientVersion); err != nil {
			logForgetPassword(c, app.AppID, req, false, err.Error())
			kit.ParamErrorWithMessage(c, err.Error())
			return req, false
		}
	}
	if req.Username == "" || req.EmailOrPhone == "" || req.NewPassword == "" {
		logForgetPassword(c, app.AppID, req, false, "二次校检不通过")
		kit.SystemInitFailed(c)
		return req, false
	}
	if err := kit.ValidateAccountPassword(req.NewPassword); err != nil {
		logForgetPassword(c, app.AppID, req, false, err.Error())
		kit.ParamErrorWithMessage(c, err.Error())
		return req, false
	}
	return req, true
}

func handleForgetPasswordCheckError(c *gin.Context, app *models.App, req ForgetPasswordRequest, err error) bool {
	if errors.Is(err, services.ErrForgetPasswordAccountNotFound) {
		logForgetPassword(c, app.AppID, req, false, "账号名称不存在")
		kit.AccountNameNotExist(c)
		return true
	}
	if err != nil {
		logForgetPassword(c, app.AppID, req, false, forgetPasswordUserInfoError)
		kit.SystemError(c)
		return true
	}
	return false
}

func checkForgetPasswordDevice(c *gin.Context, app *models.App, req ForgetPasswordRequest) bool {
	if req.DeviceID == "" {
		return true
	}
	isBanned, err := CheckDeviceBlacklist(app.AppID, req.DeviceID)
	if err != nil {
		logForgetPassword(c, app.AppID, req, false, "设备检查失败")
		kit.DeviceCheckFailed(c)
		return false
	}
	if isBanned {
		logForgetPassword(c, app.AppID, req, false, "机器指纹被封禁")
		kit.DeviceBanned(c)
		return false
	}
	return true
}

// ClientForgetPassword 账号忘密
func ClientForgetPassword(c *gin.Context) {
	app := middleware.GetAppFromContext(c)
	if app == nil {
		kit.AppAuthFailed(c)
		return
	}

	req, ok := prepareForgetPasswordRequest(c, app)
	if !ok {
		return
	}

	authService := serviceProvider().ClientAuth()
	checkResult, err := authService.CheckForgetPassword(services.ForgetPasswordCheckInput{
		App:      app,
		Username: req.Username,
	})
	if handleForgetPasswordCheckError(c, app, req, err) {
		return
	}
	if checkResult == nil || checkResult.User == nil {
		logForgetPassword(c, app.AppID, req, false, forgetPasswordUserInfoError)
		kit.SystemError(c)
		return
	}
	user := *checkResult.User

	if err := verifyAppChallengeForScene(app, "reset_pwd", ternaryEmail(req.EmailOrPhone), ternaryPhone(req.EmailOrPhone), req.VerificationCode, req.VerificationMethod); err != nil {
		logForgetPassword(c, app.AppID, req, false, err.Error())
		kit.VerifyFailed(c)
		return
	}

	if err := authService.ValidateForgetPasswordContact(services.ForgetPasswordContactInput{
		User:         &user,
		EmailOrPhone: req.EmailOrPhone,
	}); errors.Is(err, services.ErrForgetPasswordContactNotMatch) {
		logForgetPassword(c, app.AppID, req, false, "邮箱/手机不存在")
		kit.EmailPhoneNotExist(c)
		return
	} else if err != nil {
		logForgetPassword(c, app.AppID, req, false, forgetPasswordUserInfoError)
		kit.SystemError(c)
		return
	}

	if !checkForgetPasswordDevice(c, app, req) {
		return
	}

	if err := authService.UpdateForgetPassword(services.ForgetPasswordUpdateInput{
		User:        &user,
		NewPassword: req.NewPassword,
	}); err != nil {
		if errors.Is(err, services.ErrForgetPasswordHashFailed) {
			logForgetPassword(c, app.AppID, req, false, "密码加密失败")
			kit.SystemError(c)
			return
		}
		logForgetPassword(c, app.AppID, req, false, "密码更新失败")
		kit.SystemError(c)
		return
	}

	logForgetPassword(c, app.AppID, req, true, "")

	c.JSON(http.StatusOK, gin.H{
		"code":    100,
		"message": "忘密成功",
	})
}

// CreateForgetPasswordLog records password-reset auditing without changing
// the reset response when audit persistence is unavailable.
func logForgetPassword(c *gin.Context, appID string, req ForgetPasswordRequest, success bool, failReason string) {
	CreateForgetPasswordLog(services.ForgetPasswordLogInput{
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

func CreateForgetPasswordLog(input services.ForgetPasswordLogInput) {
	if err := serviceProvider().ClientAuth().CreateForgetPasswordLog(input); err != nil {
		kit.Logger.Warn("failed to persist client password reset audit log", zap.Error(err))
	}
}
