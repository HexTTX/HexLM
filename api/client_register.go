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

	var req ClientRegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		kit.BusinessError(c, kit.CodeParamError, "参数错误: "+err.Error())
		return
	}
	if err := kit.ValidateAccountPassword(req.Password); err != nil {
		kit.ParamErrorWithMessage(c, err.Error())
		return
	}

	// 注册是高成本写路径：同一 IP 每分钟只能提交一次，且不允许突发。
	rate, burst := clientRegisterRateLimitFor(c.ClientIP())
	allowed, errMsg := checkRateLimit(c, rate, burst)
	if !allowed {
		kit.RateLimitedWithMessage(c, errMsg)
		return
	}
	if allowed, errMsg := checkRegistrationIPDailyLimit(app.AppID, c.ClientIP(), time.Now()); !allowed {
		kit.RateLimitedWithMessage(c, errMsg)
		return
	}

	// 传输后端：数据二次校检（防止客户端被篡改）
	// 检查版本要求（如果配置了强制更新）
	if app.ForceUpdate && req.ClientVersion != "" {
		if err := ValidateClientVersion(app, req.ClientVersion); err != nil {
			kit.BusinessError(c, kit.CodeParamError, err.Error())
			return
		}
	}

	// 检查机器指纹是否封禁（防止被封禁的设备二次注册）
	if req.DeviceID != "" {
		isBanned, err := CheckDeviceBlacklist(app.AppID, req.DeviceID)
		if err != nil {
			kit.DeviceCheckFailed(c)
			return
		}
		if isBanned {
			kit.DeviceBanned(c)
			return
		}
	}

	registerInput := services.RegisterLicenseUserInput{
		App:      app,
		Username: req.Username,
		Password: req.Password,
		Email:    req.Email,
		Phone:    req.Phone,
		DeviceID: req.DeviceID,
	}
	authService := serviceProvider().ClientAuth()
	if err := authService.CheckRegisterIdentityAvailable(registerInput); err != nil {
		writeClientRegisterServiceError(c, err)
		return
	}

	// 检查试用限制（如果启用试用功能）
	if app.AllowTrial && app.TrialLimitEnabled {
		allowed, err := CheckTrialLimit(app, req.DeviceID, c.ClientIP())
		if err != nil || !allowed {
			kit.BusinessError(c, kit.CodeParamError, err.Error())
			return
		}
	}

	if err := verifyAppChallengeForScene(app, "register", req.Email, req.Phone, req.VerificationCode, req.VerificationMethod); err != nil {
		kit.BusinessError(c, kit.CodeParamError, err.Error())
		return
	}

	registerResult, err := authService.RegisterLicenseUser(registerInput)
	if err != nil {
		writeClientRegisterServiceError(c, err)
		return
	}
	user := registerResult.User
	if user == nil {
		kit.SystemError(c)
		return
	}

	// 创建试用记录（如果启用了试用功能）
	if app.AllowTrial && app.TrialLimitEnabled {
		if err := CreateTrialRecord(app.AppID, req.DeviceID, c.ClientIP(), req.Username, req.Email, req.Phone); err != nil {
			kit.Logger.Warn("创建试用记录失败",
				zap.String("app_id", app.AppID),
				zap.String("user_id", user.UserID),
				zap.Error(err),
			)
		}
	}

	// Keep successful registration evidence for per-IP/device risk analysis and audit.
	_ = CreateRegisterLog(app.AppID, user.UserID, user.Username, req.Email, req.Phone,
		req.DeviceID, c.ClientIP(), c.GetHeader("User-Agent"), req.DeviceInfo,
		c.ClientIP(), req.ClientVersion, "success", "")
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
