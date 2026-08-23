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
	"fmt"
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

	deviceBanned := false
	if req.DeviceID != "" {
		isBanned, err := CheckDeviceBlacklist(app.AppID, req.DeviceID)
		if err != nil {
			kit.DeviceCheckFailed(c)
			return
		}
		deviceBanned = isBanned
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

	now := time.Now()
	locked := user.LockedUntil != nil && user.LockedUntil.After(now)
	lockedSeconds := 0
	if locked {
		lockedSeconds = int(user.LockedUntil.Sub(now).Seconds())
	}

	isExpired := accountExpired(app, user)
	deviceMatched := !app.BindDevice || user.DeviceID == "" || req.DeviceID == "" || user.DeviceID == req.DeviceID
	needsDeviceSwitch := app.BindDevice && user.DeviceID != "" && req.DeviceID != "" && user.DeviceID != req.DeviceID
	verificationRequired := appChallengeSceneEnabled(app, "login")
	verificationTarget := pickChallengeTarget(user.Email, user.Phone)

	reason := ""
	message := ""
	canLogin := true
	switch {
	case deviceBanned:
		canLogin = false
		reason = "device_banned"
		message = "设备已被封禁"
	case user.Status == models.UserStatusBanned:
		canLogin = false
		reason = "account_banned"
		message = "账号已被禁用"
	case user.Status == models.UserStatusFrozen:
		canLogin = false
		reason = "account_frozen"
		message = "账号已被冻结"
	case locked:
		canLogin = false
		reason = "account_locked"
		message = "账号已被锁定"
	case isExpired && !app.AllowExpiredLogin:
		canLogin = false
		reason = "account_expired"
		message = "账号已过期"
	case needsDeviceSwitch:
		canLogin = false
		reason = "device_mismatch"
		message = "当前设备未绑定"
	}

	nextAction := "login"
	if !canLogin {
		nextAction = ""
	}
	if reason == "device_mismatch" {
		nextAction = "device_switch"
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 100,
		"data": gin.H{
			"exists":                 true,
			"can_login":              canLogin,
			"reason":                 reason,
			"message":                message,
			"next_action":            nextAction,
			"username":               user.Username,
			"status":                 user.Status,
			"expired":                isExpired,
			"locked":                 locked,
			"locked_seconds":         lockedSeconds,
			"verification_required":  verificationRequired,
			"verification_available": verificationTarget != "",
			"device": gin.H{
				"bind_enabled":     app.BindDevice,
				"bound":            user.DeviceID != "",
				"matched":          deviceMatched,
				"needs_switch":     needsDeviceSwitch,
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
		CreateAuthQueryLog(app.AppID, "account", "", "", c.ClientIP(),
			c.GetHeader("User-Agent"), "", c.ClientIP(), "failed", errMsg, "", "", 0, 0)
		kit.RateLimitedWithMessage(c, errMsg)
		return
	}

	var req QueryAccountRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		// 记录查询日志
		CreateAuthQueryLog(app.AppID, "account", req.Username, req.DeviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, "failed", "参数错误", "", "", 0, 0)
		kit.ParamError(c)
		return
	}

	// 检查版本要求（如果配置了强制更新）
	if app.ForceUpdate && req.ClientVersion != "" {
		if err := ValidateClientVersion(app, req.ClientVersion); err != nil {
			// 记录查询日志
			CreateAuthQueryLog(app.AppID, "account", req.Username, req.DeviceID, c.ClientIP(),
				c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, "failed", err.Error(), "", "", 0, 0)
			kit.ParamErrorWithMessage(c, err.Error())
			return
		}
	}

	// 检查设备黑名单
	if req.DeviceID != "" {
		isBanned, err := CheckDeviceBlacklist(app.AppID, req.DeviceID)
		if err != nil {
			// 记录查询日志
			CreateAuthQueryLog(app.AppID, "account", req.Username, req.DeviceID, c.ClientIP(),
				c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, "failed", "设备检查失败", "", "", 0, 0)
			kit.DeviceCheckFailed(c)
			return
		}
		if isBanned {
			// 记录查询日志
			CreateAuthQueryLog(app.AppID, "account", req.Username, req.DeviceID, c.ClientIP(),
				c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, "failed", "设备已被封禁", "", "", 0, 0)
			kit.DeviceBanned(c)
			return
		}
	}

	// 尝试从缓存获取账号信息
	cacheKey := fmt.Sprintf("account:%s:%s", app.AppID, req.Username)
	var cachedUser models.LicenseUser
	if kit.GlobalCache != nil {
		if err := kit.GlobalCache.Get(c.Request.Context(), cacheKey, &cachedUser); err == nil {
			// 检查账号是否被封禁
			if cachedUser.Status == models.UserStatusBanned {
				// 记录查询日志
				CreateAuthQueryLog(app.AppID, "account", req.Username, req.DeviceID, c.ClientIP(),
					c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, "failed", "账号已被封禁", cachedUser.UserID, cachedUser.Username, cachedUser.BalanceTime, cachedUser.BalancePoints)
				kit.AccountDisabled(c)
				return
			}

			// 记录查询日志
			CreateAuthQueryLog(app.AppID, "account", req.Username, req.DeviceID, c.ClientIP(),
				c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, "success", "", cachedUser.UserID, cachedUser.Username, cachedUser.BalanceTime, cachedUser.BalancePoints)

			c.JSON(http.StatusOK, gin.H{
				"code":    100,
				"message": "查询成功",
				"data": gin.H{
					"username":            cachedUser.Username,
					"status":              cachedUser.Status,
					"is_permanent":        cachedUser.IsPermanent,
					"is_unlimited_points": cachedUser.IsUnlimitedPoints,
				},
			})
			return
		}
	}

	// 查询账号
	user, err := serviceProvider().ClientAuth().FindQueryAccount(app.AppID, req.Username)
	if err != nil {
		// 记录查询日志
		CreateAuthQueryLog(app.AppID, "account", req.Username, req.DeviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, "failed", "账号不存在", "", "", 0, 0)
		kit.AccountNotExist(c)
		return
	}

	// 检查账号是否被封禁
	if user.Status == models.UserStatusBanned {
		// 记录查询日志
		CreateAuthQueryLog(app.AppID, "account", req.Username, req.DeviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, "failed", "账号已被封禁", user.UserID, user.Username, user.BalanceTime, user.BalancePoints)
		kit.AccountDisabled(c)
		return
	}

	// 更新查询时间
	now := time.Now()
	if err := serviceProvider().ClientAuth().TouchAccountQueryAt(user, now); err != nil {
		kit.Logger.Warn("failed to update account query timestamp", zap.Error(err))
	}

	// 将结果存入缓存（5分钟过期）
	if kit.GlobalCache != nil {
		if err := kit.GlobalCache.Set(c.Request.Context(), cacheKey, *user, 5*time.Minute); err != nil {
			kit.Logger.Warn("failed to cache account query result", zap.Error(err))
		}
	}

	// 记录查询日志
	CreateAuthQueryLog(app.AppID, "account", req.Username, req.DeviceID, c.ClientIP(),
		c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, "success", "", user.UserID, user.Username, user.BalanceTime, user.BalancePoints)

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

	deviceBanned := false
	if req.DeviceID != "" {
		isBanned, err := CheckDeviceBlacklist(app.AppID, req.DeviceID)
		if err != nil {
			kit.DeviceCheckFailed(c)
			return
		}
		deviceBanned = isBanned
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
	usable := !deviceBanned && !expired && card.Status == models.CardStatusUnused
	canLogin := !deviceBanned && !expired && card.UsageType == models.CardUsageLogin &&
		(card.Status == models.CardStatusUnused || card.Status == models.CardStatusBound)
	canRecharge := usable && card.UsageType == models.CardUsageRecharge
	canUnbind := usable && card.UsageType == models.CardUsageUnbind

	reason, statusText := cardCheckReason(card, expired, deviceBanned)
	nextAction := ""
	switch {
	case canLogin:
		nextAction = "login"
	case canRecharge:
		nextAction = "recharge"
	case canUnbind:
		nextAction = "device_switch"
	}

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
		CreateAuthQueryLog(app.AppID, "card", "", "", c.ClientIP(),
			c.GetHeader("User-Agent"), "", c.ClientIP(), "failed", errMsg, "", "", 0, 0)
		kit.RateLimitedWithMessage(c, errMsg)
		return
	}

	var req QueryCardRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		// 记录查询日志
		CreateAuthQueryLog(app.AppID, "card", req.CardCode, req.DeviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, "failed", "参数错误", "", "", 0, 0)
		kit.ParamError(c)
		return
	}

	// 检查版本要求（如果配置了强制更新）
	if app.ForceUpdate && req.ClientVersion != "" {
		if err := ValidateClientVersion(app, req.ClientVersion); err != nil {
			// 记录查询日志
			CreateAuthQueryLog(app.AppID, "card", req.CardCode, req.DeviceID, c.ClientIP(),
				c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, "failed", err.Error(), "", "", 0, 0)
			kit.ParamErrorWithMessage(c, err.Error())
			return
		}
	}

	// 检查设备黑名单
	if req.DeviceID != "" {
		isBanned, err := CheckDeviceBlacklist(app.AppID, req.DeviceID)
		if err != nil {
			// 记录查询日志
			CreateAuthQueryLog(app.AppID, "card", req.CardCode, req.DeviceID, c.ClientIP(),
				c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, "failed", "设备检查失败", "", "", 0, 0)
			kit.DeviceCheckFailed(c)
			return
		}
		if isBanned {
			// 记录查询日志
			CreateAuthQueryLog(app.AppID, "card", req.CardCode, req.DeviceID, c.ClientIP(),
				c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, "failed", "设备已被封禁", "", "", 0, 0)
			kit.DeviceBanned(c)
			return
		}
	}

	// 尝试从缓存获取卡密信息
	cacheKey := fmt.Sprintf("card:%s:%s", app.AppID, req.CardCode)
	var cachedCard models.Card
	if kit.GlobalCache != nil {
		if err := kit.GlobalCache.Get(c.Request.Context(), cacheKey, &cachedCard); err == nil {
			// 检查卡密状态
			if cachedCard.Status == models.CardStatusDisabled || cachedCard.Status == models.CardStatusExpired {
				// 记录查询日志
				CreateAuthQueryLog(app.AppID, "card", req.CardCode, req.DeviceID, c.ClientIP(),
					c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, "failed", "卡密已失效", "", "", cachedCard.TimeValue, cachedCard.PointsValue)
				kit.CardExpired(c)
				return
			}

			// 记录查询日志
			CreateAuthQueryLog(app.AppID, "card", req.CardCode, req.DeviceID, c.ClientIP(),
				c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, "success", "", getUsedBy(cachedCard.UsedBy), "", cachedCard.TimeValue, cachedCard.PointsValue)

			c.JSON(http.StatusOK, gin.H{
				"code":    100,
				"message": "查询成功",
				"data": gin.H{
					"code":                maskCardCode(cachedCard.Code),
					"type":                cachedCard.Type,
					"status":              cachedCard.Status,
					"is_permanent":        cachedCard.IsPermanent,
					"is_unlimited_points": cachedCard.IsUnlimitedPoints,
				},
			})
			return
		}
	}

	// 查询卡密
	card, err := serviceProvider().ClientAuth().FindQueryCard(app.AppID, req.CardCode)
	if err != nil {
		// 记录查询日志
		CreateAuthQueryLog(app.AppID, "card", req.CardCode, req.DeviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, "failed", "卡密不存在", "", "", 0, 0)
		kit.CardNotExist(c)
		return
	}

	// 检查卡密状态
	if card.Status == models.CardStatusDisabled || card.Status == models.CardStatusExpired {
		// 记录查询日志
		CreateAuthQueryLog(app.AppID, "card", req.CardCode, req.DeviceID, c.ClientIP(),
			c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, "failed", "卡密已失效", "", "", card.TimeValue, card.PointsValue)
		kit.CardExpired(c)
		return
	}

	// 更新查询时间
	now := time.Now()
	if err := serviceProvider().ClientAuth().TouchCardQueryAt(card, now); err != nil {
		kit.Logger.Warn("failed to update card query timestamp", zap.Error(err))
	}

	// 将结果存入缓存（5分钟过期）
	if kit.GlobalCache != nil {
		if err := kit.GlobalCache.Set(c.Request.Context(), cacheKey, *card, 5*time.Minute); err != nil {
			kit.Logger.Warn("failed to cache card query result", zap.Error(err))
		}
	}

	// 记录查询日志
	CreateAuthQueryLog(app.AppID, "card", req.CardCode, req.DeviceID, c.ClientIP(),
		c.GetHeader("User-Agent"), req.DeviceInfo, req.ClientVersion, "success", "", getUsedBy(card.UsedBy), "", card.TimeValue, card.PointsValue)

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
func CreateAuthQueryLog(appID, queryType, target, deviceID, ip, userAgent, deviceInfo, clientVersion, status, errorMsg string, userID, username string, balanceTime, balancePoints int) {
	if err := serviceProvider().ClientAuth().CreateAuthQueryLog(services.AuthQueryLogInput{
		AppID:         appID,
		QueryType:     queryType,
		Target:        target,
		DeviceID:      deviceID,
		DeviceInfo:    deviceInfo,
		IP:            ip,
		UserAgent:     userAgent,
		ClientVersion: clientVersion,
		Status:        status,
		ErrorMsg:      errorMsg,
		UserID:        userID,
		Username:      username,
		BalanceTime:   balanceTime,
		BalancePoints: balancePoints,
	}); err != nil {
		kit.Logger.Warn("failed to persist client authorization query audit log", zap.Error(err))
	}
}
