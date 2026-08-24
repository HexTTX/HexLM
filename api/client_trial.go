/******************************************************************************
 *  File: api/client_trial.go
 *  Description: HTTP API handlers for client, providing ClientTrialLoginRequest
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
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
)

const trialLoginStatusFailed = "failed"

// ClientTrialLoginRequest 客户端试用登录请求
type ClientTrialLoginRequest struct {
	DeviceID      string `json:"device_id"`
	DeviceInfo    string `json:"device_info"`
	ClientVersion string `json:"client_version"`
}

// ClientTrialLogin 客户端试用登录
func ClientTrialLogin(c *gin.Context) {
	app := middleware.GetAppFromContext(c)
	if app == nil {
		kit.AppAuthFailed(c)
		return
	}

	if !app.AllowTrial {
		kit.BusinessError(c, kit.CodeForbidden, "当前应用未开启试用")
		return
	}

	var req ClientTrialLoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		kit.ParamError(c)
		return
	}

	allowed, errMsg := checkRateLimit(c, 5*time.Second, 5)
	if !allowed {
		CreateLoginLogWithAdmission(services.LoginLogInput{AppID: app.AppID, DeviceID: req.DeviceID, IP: c.ClientIP(), UserAgent: c.GetHeader(clientUserAgentHeader), DeviceInfo: req.DeviceInfo, ClientIP: c.ClientIP(), ClientVersion: req.ClientVersion, LoginMethod: "trial", Status: trialLoginStatusFailed, ErrorMsg: errMsg})
		kit.RateLimitedWithMessage(c, errMsg)
		return
	}

	if err := validateForcedTrialClientVersion(app, req.ClientVersion); err != nil {
		CreateLoginLogWithAdmission(services.LoginLogInput{AppID: app.AppID, DeviceID: req.DeviceID, IP: c.ClientIP(), UserAgent: c.GetHeader(clientUserAgentHeader), DeviceInfo: req.DeviceInfo, ClientIP: c.ClientIP(), ClientVersion: req.ClientVersion, LoginMethod: "trial", Status: trialLoginStatusFailed, ErrorMsg: err.Error()})
		kit.BusinessError(c, kit.CodeParamError, err.Error())
		return
	}

	if req.DeviceID != "" {
		isBanned, err := CheckDeviceBlacklist(app.AppID, req.DeviceID)
		if err != nil {
			CreateLoginLogWithAdmission(services.LoginLogInput{AppID: app.AppID, DeviceID: req.DeviceID, IP: c.ClientIP(), UserAgent: c.GetHeader(clientUserAgentHeader), DeviceInfo: req.DeviceInfo, ClientIP: c.ClientIP(), ClientVersion: req.ClientVersion, LoginMethod: "trial", Status: trialLoginStatusFailed, ErrorMsg: "设备检查失败"})
			kit.DeviceCheckFailed(c)
			return
		}
		if isBanned {
			CreateLoginLogWithAdmission(services.LoginLogInput{AppID: app.AppID, DeviceID: req.DeviceID, IP: c.ClientIP(), UserAgent: c.GetHeader(clientUserAgentHeader), DeviceInfo: req.DeviceInfo, ClientIP: c.ClientIP(), ClientVersion: req.ClientVersion, LoginMethod: "trial", Status: trialLoginStatusFailed, ErrorMsg: "设备已被封禁"})
			kit.DeviceBanned(c)
			return
		}
	}

	result, err := serviceProvider().ClientAuth().CreateTrialLoginSession(services.CreateTrialLoginSessionInput{
		App:        app,
		DeviceID:   req.DeviceID,
		DeviceInfo: req.DeviceInfo,
		IP:         c.ClientIP(),
		UserAgent:  c.GetHeader(clientUserAgentHeader),
		Now:        time.Now(),
	})
	if err != nil {
		if errors.Is(err, services.ErrTrialLimitReached) {
			errMessage := "试用次数已达上限"
			CreateLoginLogWithAdmission(services.LoginLogInput{AppID: app.AppID, DeviceID: req.DeviceID, IP: c.ClientIP(), UserAgent: c.GetHeader(clientUserAgentHeader), DeviceInfo: req.DeviceInfo, ClientIP: c.ClientIP(), ClientVersion: req.ClientVersion, LoginMethod: "trial", Status: trialLoginStatusFailed, ErrorMsg: errMessage})
			kit.BusinessError(c, kit.CodeTrialLimitReached, errMessage)
			return
		}
		username := ""
		userID := ""
		if result != nil {
			username = result.Username
			if result.User != nil {
				userID = result.User.UserID
				username = result.User.Username
			}
		}
		errMessage := trialLoginErrorMessage(err)
		CreateLoginLogWithAdmission(services.LoginLogInput{AppID: app.AppID, UserID: userID, Username: username, DeviceID: req.DeviceID, IP: c.ClientIP(), UserAgent: c.GetHeader(clientUserAgentHeader), DeviceInfo: req.DeviceInfo, ClientIP: c.ClientIP(), ClientVersion: req.ClientVersion, LoginMethod: "trial", Status: trialLoginStatusFailed, ErrorMsg: errMessage})
		kit.SystemError(c)
		return
	}
	user, ok := resolveTrialLoginUser(c, result)
	if !ok {
		CreateLoginLogWithAdmission(services.LoginLogInput{AppID: app.AppID, DeviceID: req.DeviceID, IP: c.ClientIP(), UserAgent: c.GetHeader(clientUserAgentHeader), DeviceInfo: req.DeviceInfo, ClientIP: c.ClientIP(), ClientVersion: req.ClientVersion, LoginMethod: "trial", Status: trialLoginStatusFailed, ErrorMsg: "用户信息获取失败"})
		return
	}

	CreateLoginLogWithAdmission(services.LoginLogInput{AppID: app.AppID, UserID: user.UserID, Username: user.Username, DeviceID: req.DeviceID, IP: c.ClientIP(), UserAgent: c.GetHeader(clientUserAgentHeader), DeviceInfo: req.DeviceInfo, ClientIP: c.ClientIP(), ClientVersion: req.ClientVersion, LoginMethod: "trial", Status: "success"})

	c.JSON(http.StatusOK, gin.H{
		"code":    100,
		"message": "试用登录成功",
		"data": gin.H{
			"token":               result.SessionToken,
			"user_id":             user.UserID,
			"username":            user.Username,
			"vip_level":           user.VipLevel,
			"balance_time":        user.BalanceTime,
			"balance_points":      user.BalancePoints,
			"is_permanent":        user.IsPermanent,
			"is_unlimited_points": user.IsUnlimitedPoints,
			"heartbeat_interval":  app.HeartbeatInterval,
			"announcements":       getLoginAnnouncements(c.Request.Context(), app.AppID),
			"trial_user":          true,
		},
	})
}

func validateForcedTrialClientVersion(app *models.App, clientVersion string) error {
	if app == nil {
		return errors.New("应用配置不能为空")
	}
	if !app.ForceUpdate || strings.TrimSpace(app.MinVersion) == "" {
		return nil
	}
	if strings.TrimSpace(clientVersion) == "" {
		return errors.New("客户端版本不能为空")
	}
	return ValidateClientVersion(app, clientVersion)
}

// resolveTrialLoginUser rejects successful service results that cannot produce a valid session response.
func resolveTrialLoginUser(c *gin.Context, result *services.CreateTrialLoginSessionResult) (*models.LicenseUser, bool) {
	if result == nil || result.User == nil {
		kit.SystemError(c)
		return nil, false
	}
	return result.User, true
}

func trialLoginErrorMessage(err error) string {
	switch {
	case errors.Is(err, services.ErrTrialUsernameGenerate):
		return "生成试用账号失败"
	case errors.Is(err, services.ErrTrialUserCreate):
		return "创建试用账号失败"
	case errors.Is(err, services.ErrTrialSessionCreate):
		return "会话创建失败"
	case errors.Is(err, services.ErrTrialLoginMetadataUpdate):
		return "更新登录信息失败"
	case errors.Is(err, services.ErrTrialRecordCreate):
		return "创建试用记录失败"
	default:
		return "创建试用账号失败"
	}
}
