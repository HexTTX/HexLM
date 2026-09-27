/******************************************************************************
 *  File: api/client_query.go
 *  Description: HTTP API handlers for client / query, providing QueryAccountRequest and related types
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
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/middleware"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// ========== 授权查询 ==========

const (
	authQueryTypeAccount  = "account"
	authQueryTypeCard     = "card"
	authQueryStatusFailed = "failed"
	authQueryActionLogin  = "login"
	clientUserAgentHeader = "User-Agent"
)

func clientDeviceIsBanned(appID, deviceID string) (bool, error) {
	if deviceID == "" {
		return false, nil
	}
	return CheckDeviceBlacklist(appID, deviceID)
}

type clientQueryFailureInput struct {
	AppID, QueryType, Target, DeviceID, DeviceInfo, ClientVersion, Message string
	UserID, Username                                                       string
	BalanceTime, BalancePoints                                             int
}

type clientQueryFailureRequest struct {
	Target, QueryType, DeviceID, DeviceInfo, ClientVersion, Message string
}

func logClientQueryFailure(c *gin.Context, input clientQueryFailureInput) {
	CreateAuthQueryLog(services.AuthQueryLogInput{
		AppID: input.AppID, QueryType: input.QueryType, Target: input.Target, DeviceID: input.DeviceID,
		IP: c.ClientIP(), UserAgent: c.GetHeader(clientUserAgentHeader), DeviceInfo: input.DeviceInfo,
		ClientVersion: input.ClientVersion, Status: authQueryStatusFailed, ErrorMsg: input.Message,
		UserID: input.UserID, Username: input.Username, BalanceTime: input.BalanceTime, BalancePoints: input.BalancePoints,
	})
}

func clientQueryFailure(request clientQueryFailureRequest) clientQueryFailureInput {
	return clientQueryFailureInput{QueryType: request.QueryType, Target: request.Target, DeviceID: request.DeviceID, DeviceInfo: request.DeviceInfo, ClientVersion: request.ClientVersion, Message: request.Message}
}

func validateClientQueryAccess(c *gin.Context, app *models.App, input clientQueryFailureInput) bool {
	input.AppID = app.AppID
	if app.ForceUpdate && input.ClientVersion != "" {
		if err := ValidateClientVersion(app, input.ClientVersion); err != nil {
			input.Message = err.Error()
			logClientQueryFailure(c, input)
			kit.ParamErrorWithMessage(c, err.Error())
			return false
		}
	}
	if input.DeviceID == "" {
		return true
	}
	isBanned, err := CheckDeviceBlacklist(app.AppID, input.DeviceID)
	if err != nil {
		input.Message = "设备检查失败"
		logClientQueryFailure(c, input)
		kit.DeviceCheckFailed(c)
		return false
	}
	if isBanned {
		input.Message = "设备已被封禁"
		logClientQueryFailure(c, input)
		kit.DeviceBanned(c)
		return false
	}
	return true
}

type accountCheckDecision struct {
	CanLogin, Expired, Locked, VerificationRequired, VerificationAvailable bool
	Reason, Message, NextAction                                            string
	LockedSeconds                                                          int
	DeviceMatched, NeedsDeviceSwitch                                       bool
}

func evaluateAccountCheck(app *models.App, user *models.LicenseUser, deviceBanned, deviceMatched bool, now time.Time) accountCheckDecision {
	decision := accountCheckDecision{
		CanLogin: true, VerificationRequired: appChallengeSceneEnabled(app, authQueryActionLogin),
		VerificationAvailable: challengeTargetAvailable(app.UserID, user.Email, user.Phone), DeviceMatched: deviceMatched,
		Expired: accountExpired(app, user), NeedsDeviceSwitch: app.BindDevice && user.DeviceID != "" && !deviceMatched,
	}
	decision.Locked = user.LockedUntil != nil && user.LockedUntil.After(now)
	if decision.Locked {
		decision.LockedSeconds = int(user.LockedUntil.Sub(now).Seconds())
	}
	switch {
	case deviceBanned:
		decision.Reason, decision.Message = "device_banned", "设备已被封禁"
	case user.Status == models.UserStatusBanned:
		decision.Reason, decision.Message = "account_banned", "账号已被禁用"
	case user.Status == models.UserStatusFrozen:
		decision.Reason, decision.Message = "account_frozen", "账号已被冻结"
	case decision.Locked:
		decision.Reason, decision.Message = "account_locked", "账号已被锁定"
	case decision.Expired && !app.AllowExpiredLogin:
		decision.Reason, decision.Message = "account_expired", "账号已过期"
	case decision.NeedsDeviceSwitch:
		decision.Reason, decision.Message = "device_mismatch", "当前设备未绑定"
	default:
		return setAccountCheckNextAction(decision)
	}
	decision.CanLogin = false
	return setAccountCheckNextAction(decision)
}

func setAccountCheckNextAction(decision accountCheckDecision) accountCheckDecision {
	decision.NextAction = authQueryActionLogin
	if !decision.CanLogin {
		decision.NextAction = ""
	}
	if decision.Reason == "device_mismatch" {
		decision.NextAction = "device_switch"
	}
	return decision
}

func evaluateCardCheck(card *models.Card, expired, deviceBanned bool) (usable, canLogin, canRecharge, canUnbind bool, reason, statusText, nextAction string) {
	usable = !deviceBanned && !expired && card.Status == models.CardStatusUnused
	canLogin = !deviceBanned && !expired && card.UsageType == models.CardUsageLogin &&
		(card.Status == models.CardStatusUnused || card.Status == models.CardStatusBound)
	canRecharge = usable && card.UsageType == models.CardUsageRecharge
	canUnbind = usable && card.UsageType == models.CardUsageUnbind
	reason, statusText = cardCheckReason(card, expired, deviceBanned)
	switch {
	case canLogin:
		nextAction = authQueryActionLogin
	case canRecharge:
		nextAction = "recharge"
	case canUnbind:
		nextAction = "device_switch"
	}
	return
}

// QueryAccountRequest 账号查询请求
type QueryAccountRequest struct {
	Username      string `json:"username" binding:"required"`
	DeviceID      string `json:"device_id"`
	DeviceInfo    string `json:"device_info"`
	ClientVersion string `json:"client_version"`
}

type ClientAccountCheckRequest struct {
	Username      string `json:"username" binding:"required"`
	DeviceID      string `json:"device_id"`
	DeviceInfo    string `json:"device_info"`
	ClientVersion string `json:"client_version"`
}

func ClientAccountCheck(c *gin.Context) {
	app := middleware.GetAppFromContext(c)
	if app == nil {
		kit.AppAuthFailed(c)
		return
	}

	allowed, errMsg := checkRateLimit(c, 200*time.Millisecond, 20)
	if !allowed {
		kit.RateLimitedWithMessage(c, errMsg)
		return
	}

	var req ClientAccountCheckRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		kit.ParamError(c)
		return
	}

	if app.ForceUpdate && req.ClientVersion != "" {
		if err := ValidateClientVersion(app, req.ClientVersion); err != nil {
			kit.ParamErrorWithMessage(c, err.Error())
			return
		}
	}

	deviceBanned, err := clientDeviceIsBanned(app.AppID, req.DeviceID)
	if err != nil {
		kit.DeviceCheckFailed(c)
		return
	}

	user, err := serviceProvider().ClientAuth().FindQueryAccount(app.AppID, req.Username)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"code": 100,
			"data": gin.H{
				"exists":    false,
				"can_login": false,
				"reason":    "account_not_exist",
				"message":   "账号不存在",
			},
		})
		return
	}

	deviceMatched := !app.BindDevice || user.DeviceID == "" || req.DeviceID == "" || user.DeviceID == req.DeviceID
	decision := evaluateAccountCheck(app, user, deviceBanned, deviceMatched, time.Now())

	c.JSON(http.StatusOK, gin.H{
		"code": 100,
		"data": gin.H{
			"exists":                 true,
			"can_login":              decision.CanLogin,
			"reason":                 decision.Reason,
			"message":                decision.Message,
			"next_action":            decision.NextAction,
			"username":               user.Username,
			"status":                 user.Status,
			"expired":                decision.Expired,
			"locked":                 decision.Locked,
			"locked_seconds":         decision.LockedSeconds,
			"verification_required":  decision.VerificationRequired,
			"verification_available": decision.VerificationAvailable,
			"device": gin.H{
				"bind_enabled":     app.BindDevice,
				"bound":            user.DeviceID != "",
				"matched":          deviceMatched,
				"needs_switch":     decision.NeedsDeviceSwitch,
				"switch_check_api": "/client/device/switch/check",
				"switch_api":       "/client/device/switch",
			},
		},
	})
}

// ClientQueryAccount 查询账号授权状态（公开接口）
func ClientQueryAccount(c *gin.Context) {
	app := middleware.GetAppFromContext(c)
	if app == nil {
		kit.AppAuthFailed(c)
		return
	}

	// IP 限流检查（每秒 10 次，突发 20 次）
	allowed, errMsg := checkRateLimit(c, 100*time.Millisecond, 20)
	if !allowed {
		// 记录查询日志
		CreateAuthQueryLog(services.AuthQueryLogInput{
			AppID: app.AppID, QueryType: authQueryTypeAccount, IP: c.ClientIP(),
			UserAgent: c.GetHeader(clientUserAgentHeader), Status: authQueryStatusFailed, ErrorMsg: errMsg,
		})
		kit.RateLimitedWithMessage(c, errMsg)
		return
	}

	var req QueryAccountRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		input := clientQueryFailure(clientQueryFailureRequest{Target: req.Username, QueryType: authQueryTypeAccount, DeviceID: req.DeviceID, DeviceInfo: req.DeviceInfo, ClientVersion: req.ClientVersion, Message: "参数错误"})
		input.AppID = app.AppID
		logClientQueryFailure(c, input)
		kit.ParamError(c)
		return
	}

	// 检查版本要求（如果配置了强制更新）
	if !validateClientQueryAccess(c, app, clientQueryFailure(clientQueryFailureRequest{Target: req.Username, QueryType: authQueryTypeAccount, DeviceID: req.DeviceID, DeviceInfo: req.DeviceInfo, ClientVersion: req.ClientVersion})) {
		return
	}

	// 查询账号
	user, err := serviceProvider().ClientAuth().FindQueryAccount(app.AppID, req.Username)
	if err != nil {
		input := clientQueryFailure(clientQueryFailureRequest{Target: req.Username, QueryType: authQueryTypeAccount, DeviceID: req.DeviceID, DeviceInfo: req.DeviceInfo, ClientVersion: req.ClientVersion, Message: "账号不存在"})
		input.AppID = app.AppID
		logClientQueryFailure(c, input)
		kit.AccountNotExist(c)
		return
	}

	// 检查账号是否被封禁
	if user.Status == models.UserStatusBanned {
		input := clientQueryFailure(clientQueryFailureRequest{Target: req.Username, QueryType: authQueryTypeAccount, DeviceID: req.DeviceID, DeviceInfo: req.DeviceInfo, ClientVersion: req.ClientVersion, Message: "账号已被封禁"})
		input.AppID, input.UserID, input.Username, input.BalanceTime, input.BalancePoints = app.AppID, user.UserID, user.Username, user.BalanceTime, user.BalancePoints
		logClientQueryFailure(c, input)
		kit.AccountDisabled(c)
		return
	}

	// 更新查询时间
	now := time.Now()
	if err := serviceProvider().ClientAuth().TouchAccountQueryAt(user, now); err != nil {
		kit.Logger.Warn("failed to update account query timestamp", zap.Error(err))
	}

	// 记录查询日志
	CreateAuthQueryLog(services.AuthQueryLogInput{
		AppID: app.AppID, QueryType: authQueryTypeAccount, Target: req.Username, DeviceID: req.DeviceID,
		IP: c.ClientIP(), UserAgent: c.GetHeader(clientUserAgentHeader), DeviceInfo: req.DeviceInfo,
		ClientVersion: req.ClientVersion, Status: "success", UserID: user.UserID, Username: user.Username,
		BalanceTime: user.BalanceTime, BalancePoints: user.BalancePoints,
	})

	c.JSON(http.StatusOK, gin.H{
		"code":    100,
		"message": "查询成功",
		"data": gin.H{
			"username":            user.Username,
			"status":              user.Status,
			"is_permanent":        user.IsPermanent,
			"is_unlimited_points": user.IsUnlimitedPoints,
		},
	})
}

// QueryCardRequest 卡密查询请求
type QueryCardRequest struct {
	CardCode      string `json:"card_code" binding:"required"`
	DeviceID      string `json:"device_id"`
	DeviceInfo    string `json:"device_info"`
	ClientVersion string `json:"client_version"`
}

type ClientCardCheckRequest struct {
	CardCode      string `json:"card_code" binding:"required"`
	DeviceID      string `json:"device_id"`
	DeviceInfo    string `json:"device_info"`
	ClientVersion string `json:"client_version"`
}

func ClientCardCheck(c *gin.Context) {
	app := middleware.GetAppFromContext(c)
	if app == nil {
		kit.AppAuthFailed(c)
		return
	}

	allowed, errMsg := checkRateLimit(c, 200*time.Millisecond, 20)
	if !allowed {
		kit.RateLimitedWithMessage(c, errMsg)
		return
	}

	var req ClientCardCheckRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		kit.ParamError(c)
		return
	}

	if app.ForceUpdate && req.ClientVersion != "" {
		if err := ValidateClientVersion(app, req.ClientVersion); err != nil {
			kit.ParamErrorWithMessage(c, err.Error())
			return
		}
	}

	deviceBanned, err := clientDeviceIsBanned(app.AppID, req.DeviceID)
	if err != nil {
		kit.DeviceCheckFailed(c)
		return
	}

	card, err := serviceProvider().ClientAuth().FindQueryCard(app.AppID, req.CardCode)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"code": 100,
			"data": gin.H{
				"exists":      false,
				"usable":      false,
				"reason":      "card_not_exist",
				"status_text": "卡密不存在",
			},
		})
		return
	}

	expired := card.ExpiresAt != nil && card.ExpiresAt.Before(time.Now())
	usable, canLogin, canRecharge, canUnbind, reason, statusText, nextAction := evaluateCardCheck(card, expired, deviceBanned)

	c.JSON(http.StatusOK, gin.H{
		"code": 100,
		"data": gin.H{
			"exists":              true,
			"usable":              usable || canLogin,
			"reason":              reason,
			"status_text":         statusText,
			"next_action":         nextAction,
			"code":                maskCardCode(card.Code),
			"type":                card.Type,
			"usage_type":          card.UsageType,
			"status":              card.Status,
			"is_permanent":        card.IsPermanent,
			"is_unlimited_points": card.IsUnlimitedPoints,
			"can_login":           canLogin,
			"can_recharge":        canRecharge,
			"can_unbind":          canUnbind,
			"bound_user":          card.UsedBy != nil && *card.UsedBy != "",
		},
	})
}

// ClientQueryCard 查询卡密授权状态（公开接口）
func ClientQueryCard(c *gin.Context) {
	app := middleware.GetAppFromContext(c)
	if app == nil {
		kit.AppAuthFailed(c)
		return
	}

	// IP 限流检查（每秒 10 次，突发 20 次）
	allowed, errMsg := checkRateLimit(c, 100*time.Millisecond, 20)
	if !allowed {
		// 记录查询日志
		CreateAuthQueryLog(services.AuthQueryLogInput{
			AppID: app.AppID, QueryType: authQueryTypeCard, IP: c.ClientIP(),
			UserAgent: c.GetHeader(clientUserAgentHeader), Status: authQueryStatusFailed, ErrorMsg: errMsg,
		})
		kit.RateLimitedWithMessage(c, errMsg)
		return
	}

	var req QueryCardRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		input := clientQueryFailure(clientQueryFailureRequest{Target: req.CardCode, QueryType: authQueryTypeCard, DeviceID: req.DeviceID, DeviceInfo: req.DeviceInfo, ClientVersion: req.ClientVersion, Message: "参数错误"})
		input.AppID = app.AppID
		logClientQueryFailure(c, input)
		kit.ParamError(c)
		return
	}

	// 检查版本要求（如果配置了强制更新）
	if !validateClientQueryAccess(c, app, clientQueryFailure(clientQueryFailureRequest{Target: req.CardCode, QueryType: authQueryTypeCard, DeviceID: req.DeviceID, DeviceInfo: req.DeviceInfo, ClientVersion: req.ClientVersion})) {
		return
	}

	// 查询卡密
	card, err := serviceProvider().ClientAuth().FindQueryCard(app.AppID, req.CardCode)
	if err != nil {
		input := clientQueryFailure(clientQueryFailureRequest{Target: req.CardCode, QueryType: authQueryTypeCard, DeviceID: req.DeviceID, DeviceInfo: req.DeviceInfo, ClientVersion: req.ClientVersion, Message: "卡密不存在"})
		input.AppID = app.AppID
		logClientQueryFailure(c, input)
		kit.CardNotExist(c)
		return
	}

	// 检查卡密状态
	if card.Status == models.CardStatusDisabled || card.Status == models.CardStatusExpired ||
		(card.ExpiresAt != nil && !card.ExpiresAt.After(time.Now())) {
		input := clientQueryFailure(clientQueryFailureRequest{Target: req.CardCode, QueryType: authQueryTypeCard, DeviceID: req.DeviceID, DeviceInfo: req.DeviceInfo, ClientVersion: req.ClientVersion, Message: "卡密已失效"})
		input.AppID, input.BalanceTime, input.BalancePoints = app.AppID, card.TimeValue, card.PointsValue
		logClientQueryFailure(c, input)
		kit.CardExpired(c)
		return
	}

	// 更新查询时间
	now := time.Now()
	if err := serviceProvider().ClientAuth().TouchCardQueryAt(card, now); err != nil {
		kit.Logger.Warn("failed to update card query timestamp", zap.Error(err))
	}

	// 记录查询日志
	CreateAuthQueryLog(services.AuthQueryLogInput{
		AppID: app.AppID, QueryType: authQueryTypeCard, Target: req.CardCode, DeviceID: req.DeviceID,
		IP: c.ClientIP(), UserAgent: c.GetHeader(clientUserAgentHeader), DeviceInfo: req.DeviceInfo,
		ClientVersion: req.ClientVersion, Status: "success", UserID: getUsedBy(card.UsedBy),
		BalanceTime: card.TimeValue, BalancePoints: card.PointsValue,
	})

	c.JSON(http.StatusOK, gin.H{
		"code":    100,
		"message": "查询成功",
		"data": gin.H{
			"code":                maskCardCode(card.Code),
			"type":                card.Type,
			"status":              card.Status,
			"is_permanent":        card.IsPermanent,
			"is_unlimited_points": card.IsUnlimitedPoints,
		},
	})
}

// CreateAuthQueryLog records a query audit event without changing the query
// response when audit persistence is temporarily unavailable.
func CreateAuthQueryLog(input services.AuthQueryLogInput) {
	if err := serviceProvider().ClientAuth().CreateAuthQueryLog(input); err != nil {
		kit.Logger.Warn("failed to persist client authorization query audit log", zap.Error(err))
	}
}
