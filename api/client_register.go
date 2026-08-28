/******************************************************************************
 *  File: api/client_register.go
 *  Description: HTTP API handlers for client / registration, providing ClientRegisterRequest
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
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/middleware"
	"hexlm/internal/pressuretest"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// ========== 注册 ==========

// ClientRegisterRequest 客户端注册请求
type ClientRegisterRequest struct {
	Username           string `json:"username" binding:"required"`
	Password           string `json:"password" binding:"required"`
	Email              string `json:"email"`
	Phone              string `json:"phone"`
	VerificationMethod string `json:"verification_method"`
	VerificationCode   string `json:"verification_code"`
	DeviceID           string `json:"device_id"`
	DeviceInfo         string `json:"device_info"`
	ClientVersion      string `json:"client_version"`
}

const (
	clientRegisterRateLimitBurst = 1
)

func clientRegisterRateLimitFor(sourceIP string) (time.Duration, int) {
	return pressuretest.LoadConfig().RateLimitFor(sourceIP, time.Minute, clientRegisterRateLimitBurst)
}

func checkRegistrationIPDailyLimit(appID, ip string, now time.Time) (bool, string) {
	limit := getIntConfigValue(models.ConfigRegistrationIPDailyLimit, 0)
	if limit <= 0 || appID == "" || ip == "" {
		return true, ""
	}
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	count, err := serviceProvider().ClientAuth().CountSuccessfulRegistrationsByIP(appID, ip, dayStart)
	if err != nil {
		return false, "注册风控检查失败"
	}
	if count >= int64(limit) {
		return false, "该IP今日注册次数已达上限"
	}
	return true, ""
}

// ClientRegister 客户端用户注册
func ClientRegister(c *gin.Context) {
	app := middleware.GetAppFromContext(c)
	if app == nil {
		kit.AppAuthFailed(c)
		return
	}

	// 检查是否允许注册
	if !app.AllowRegister {
		kit.RegisterDisabled(c)
		return
	}

	// 检查是否允许账密登录（注册）
	if !strings.Contains(app.LoginMode, "account") {
		kit.LoginDisabled(c)
		return
	}

	req, ok := prepareClientRegisterRequest(c, app)
	if !ok || !checkClientRegisterPreflight(c, app, req) {
		return
	}

	registerInput := services.RegisterLicenseUserInput{
		App:      app,
		Username: req.Username,
		Password: req.Password,
		Email:    req.Email,
		Phone:    req.Phone,
		DeviceID: req.DeviceID,
		TrialIP:  c.ClientIP(),
	}
	authService := serviceProvider().ClientAuth()
	if err := authService.CheckRegisterIdentityAvailable(registerInput); err != nil {
		writeClientRegisterServiceError(c, err)
		return
	}

	if err := verifyAppChallengeForScene(app, "register", req.Email, req.Phone, req.VerificationCode, req.VerificationMethod); err != nil {
		kit.BusinessError(c, kit.CodeParamError, err.Error())
		return
	}

	registerResult, err := authService.RegisterLicenseUser(registerInput)
	if err != nil {
		if errors.Is(err, services.ErrTrialLimitReached) {
			kit.BusinessError(c, kit.CodeTrialLimitReached, "试用次数已达上限")
			return
		}
		writeClientRegisterServiceError(c, err)
		return
	}
	user := registerResult.User
	if user == nil {
		kit.SystemError(c)
		return
	}

	// Keep successful registration evidence for per-IP/device risk analysis and audit.
	_ = CreateRegisterLog(services.RegisterLogInput{
		AppID:         app.AppID,
		UserID:        user.UserID,
		Username:      user.Username,
		Email:         req.Email,
		Phone:         req.Phone,
		DeviceID:      req.DeviceID,
		IP:            c.ClientIP(),
		UserAgent:     c.GetHeader(clientUserAgentHeader),
		DeviceInfo:    req.DeviceInfo,
		ClientIP:      c.ClientIP(),
		ClientVersion: req.ClientVersion,
		Status:        "success",
	})
	if err := serviceProvider().SystemWebhook().PublishBusinessEvent(services.NewSystemWebhookBusinessEvent(
		services.SystemWebhookEventUserRegistered, user.UserID, "用户注册成功", "新用户注册已完成",
		map[string]string{"app_id": app.AppID, "user_id": user.UserID, "username": user.Username},
	)); err != nil {
		kit.Logger.Error("注册业务事件入队失败", zap.String("app_id", app.AppID), zap.String("user_id", user.UserID), zap.Error(err))
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    100,
		"message": "注册成功",
		"data": gin.H{
			"username":            user.Username,
			"balance_time":        user.BalanceTime,
			"balance_points":      user.BalancePoints,
			"is_permanent":        user.IsPermanent,
			"is_unlimited_points": user.IsUnlimitedPoints,
		},
	})
}

func prepareClientRegisterRequest(c *gin.Context, app *models.App) (ClientRegisterRequest, bool) {
	var req ClientRegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		kit.BusinessError(c, kit.CodeParamError, "参数错误: "+err.Error())
		return req, false
	}
	if err := kit.ValidateAccountPassword(req.Password); err != nil {
		kit.ParamErrorWithMessage(c, err.Error())
		return req, false
	}
	return req, true
}

func checkClientRegisterPreflight(c *gin.Context, app *models.App, req ClientRegisterRequest) bool {
	rate, burst := clientRegisterRateLimitFor(c.ClientIP())
	allowed, errMsg := checkRateLimit(c, rate, burst)
	if !allowed {
		kit.RateLimitedWithMessage(c, errMsg)
		return false
	}
	if allowed, errMsg := checkRegistrationIPDailyLimit(app.AppID, c.ClientIP(), time.Now()); !allowed {
		kit.RateLimitedWithMessage(c, errMsg)
		return false
	}
	if app.ForceUpdate && req.ClientVersion != "" {
		if err := ValidateClientVersion(app, req.ClientVersion); err != nil {
			kit.BusinessError(c, kit.CodeParamError, err.Error())
			return false
		}
	}
	if req.DeviceID == "" {
		return true
	}
	isBanned, err := CheckDeviceBlacklist(app.AppID, req.DeviceID)
	if err != nil {
		kit.DeviceCheckFailed(c)
		return false
	}
	if isBanned {
		kit.DeviceBanned(c)
		return false
	}
	return true
}

func writeClientRegisterServiceError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrRegisterUsernameExists):
		kit.AccountAlreadyExist(c)
	case errors.Is(err, services.ErrRegisterEmailExists):
		kit.EmailAlreadyRegistered(c)
	case errors.Is(err, services.ErrRegisterPhoneExists):
		kit.PhoneAlreadyRegistered(c)
	default:
		kit.SystemError(c)
	}
}
