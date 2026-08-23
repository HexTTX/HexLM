/******************************************************************************
 *  File: api/client_session.go
 *  Description: HTTP API handlers for client / session, providing HeartbeatRequest and related types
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

// HeartbeatRequest 心跳请求
type HeartbeatRequest struct {
	// 可选附带信息
}

type heartbeatProcessor interface {
	ProcessHeartbeat(*models.App, *models.Session, *models.LicenseUser, string, time.Time) (*services.HeartbeatResult, error)
}

type defaultHeartbeatProcessor struct{}

func (defaultHeartbeatProcessor) ProcessHeartbeat(app *models.App, session *models.Session, user *models.LicenseUser, clientIP string, now time.Time) (*services.HeartbeatResult, error) {
	return serviceProvider().Session().ProcessHeartbeat(app, session, user, clientIP, now)
}

var clientHeartbeatProcessor heartbeatProcessor = defaultHeartbeatProcessor{}

// ClientHeartbeat 客户端心跳
func ClientHeartbeat(c *gin.Context) {
	app := middleware.GetAppFromContext(c)
	session := middleware.GetSessionFromContext(c)
	user := middleware.GetUserFromContext(c)
	if app == nil || session == nil || user == nil {
		kit.UserNotLogin(c)
		return
	}

	allowed, errMsg := checkSessionRateLimit(c, "heartbeat", 500*time.Millisecond, 5)
	if !allowed {
		kit.RecordHeartbeatDiagnostic(kit.HeartbeatDiagnosticStageHandler, kit.HeartbeatDiagnosticReasonHandlerRateLimited)
		kit.RateLimitedWithMessage(c, errMsg)
		return
	}

	heartbeat, err := clientHeartbeatProcessor.ProcessHeartbeat(app, session, user, c.ClientIP(), time.Now())
	if err != nil {
		if errors.Is(err, services.ErrHeartbeatPersistenceBackpressure) {
			kit.Error(c, http.StatusServiceUnavailable, "SQLite 写入繁忙，请稍后重试")
			return
		}
		kit.SystemError(c)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    100,
		"message": "ok",
		"data": gin.H{
			"server_time":          heartbeat.ServerTime,
			"session_status":       heartbeat.SessionStatus,
			"next_heartbeat":       heartbeat.NextHeartbeat,
			"verify_interval":      heartbeat.VerifyInterval,
			"access_decision_mode": heartbeat.AccessDecisionMode,
		},
	})
}

// ========== 授权验证 ==========

// ClientVerify 验证授权状态
func ClientVerify(c *gin.Context) {
	app := middleware.GetAppFromContext(c)
	user := middleware.GetUserFromContext(c)
	if app == nil || user == nil {
		kit.UserNotLogin(c)
		return
	}

	allowed, errMsg := checkSessionRateLimit(c, "verify", 200*time.Millisecond, 20)
	if !allowed {
		kit.RateLimitedWithMessage(c, errMsg)
		return
	}

	// 检查用户状态
	if user.Status == models.UserStatusBanned {
		c.JSON(http.StatusForbidden, gin.H{"code": kit.CodeAccountDisabled, "message": kit.GetErrorMessage(kit.CodeAccountDisabled), "authorized": false})
		return
	}

	// 检查余额
	authorized := !accountExpired(app, user)

	if !authorized && !app.AllowExpiredLogin {
		c.JSON(http.StatusForbidden, gin.H{
			"code":       kit.CodeAccountExpired,
			"error":      kit.GetErrorMessage(kit.CodeAccountExpired),
			"authorized": false,
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":       100,
		"authorized": true,
		"data": gin.H{
			"user_id":             user.UserID,
			"username":            user.Username,
			"vip_level":           user.VipLevel,
			"balance_time":        user.BalanceTime,
			"balance_points":      user.BalancePoints,
			"is_permanent":        user.IsPermanent,
			"is_unlimited_points": user.IsUnlimitedPoints,
			"status":              user.Status,
		},
	})
}

// ========== 用户信息 ==========

// ClientGetUserInfo 获取用户信息
func ClientGetUserInfo(c *gin.Context) {
	user := middleware.GetUserFromContext(c)
	if user == nil {
		kit.UserNotLogin(c)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 100,
		"data": gin.H{
			"user_id":             user.UserID,
			"username":            user.Username,
			"email":               user.Email,
			"vip_level":           user.VipLevel,
			"balance_time":        user.BalanceTime,
			"balance_points":      user.BalancePoints,
			"is_permanent":        user.IsPermanent,
			"is_unlimited_points": user.IsUnlimitedPoints,
			"status":              user.Status,
			"device_id":           user.DeviceID,
			"login_count":         user.LoginCount,
			"last_login_at":       user.LastLoginAt,
			"created_at":          user.CreatedAt,
		},
	})
}

func ClientLicenseStatus(c *gin.Context) {
	app := middleware.GetAppFromContext(c)
	user := middleware.GetUserFromContext(c)
	session := middleware.GetSessionFromContext(c)
	if app == nil || user == nil {
		kit.UserNotLogin(c)
		return
	}

	resetDailyUnbindCount(user)
	expired := accountExpired(app, user)
	authorized := user.Status == models.UserStatusActive || (user.Status == models.UserStatusExpired && app.AllowExpiredLogin)
	if expired && !app.AllowExpiredLogin {
		authorized = false
	}
	if user.Status == models.UserStatusBanned || user.Status == models.UserStatusFrozen {
		authorized = false
	}

	onlineSessions := int64(0)
	sessionService := serviceProvider().Session()
	if count, err := sessionService.CountUserOnlineSessions(app.AppID, user.UserID); err == nil {
		onlineSessions = count
	} else {
		kit.Logger.Error("统计在线会话数失败",
			zap.String("app_id", app.AppID),
			zap.String("user_id", user.UserID),
			zap.Error(err))
	}

	currentSession := gin.H{}
	if session != nil {
		currentSession = gin.H{
			"session_id":        session.SessionID,
			"device_id":         session.DeviceID,
			"device_info":       session.DeviceInfo,
			"ip":                session.IP,
			"status":            session.Status,
			"last_heartbeat_at": session.LastHeartbeatAt,
			"is_online":         session.IsOnline(app.HeartbeatInterval),
		}
	}

	renewRecommended := false
	if app.BillingMode == "points" {
		renewRecommended = user.BalancePoints <= app.UnbindCost
	} else {
		renewRecommended = user.BalanceTime <= app.HeartbeatInterval*60
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 100,
		"data": gin.H{
			"authorized": authorized,
			"expired":    expired,
			"user": gin.H{
				"user_id":             user.UserID,
				"username":            user.Username,
				"email":               user.Email,
				"phone":               user.Phone,
				"vip_level":           user.VipLevel,
				"status":              user.Status,
				"created_at":          user.CreatedAt,
				"last_login_at":       user.LastLoginAt,
				"last_login_ip":       user.LastLoginIP,
				"login_count":         user.LoginCount,
				"is_permanent":        user.IsPermanent,
				"is_unlimited_points": user.IsUnlimitedPoints,
			},
			"balance": gin.H{
				"billing_mode":        app.BillingMode,
				"balance_time":        user.BalanceTime,
				"balance_points":      user.BalancePoints,
				"is_permanent":        user.IsPermanent,
				"is_unlimited_points": user.IsUnlimitedPoints,
				"allow_expired_login": app.AllowExpiredLogin,
				"renew_recommended":   renewRecommended,
			},
			"device": gin.H{
				"bind_enabled":         app.BindDevice,
				"device_id":            user.DeviceID,
				"unbind_quota":         user.UnbindQuota,
				"unbind_count_today":   user.UnbindCountToday,
				"max_unbinds_daily":    app.MaxUnbindsDaily,
				"last_unbind_at":       user.LastUnbindAt,
				"allow_multi_instance": app.AllowMultiInstance,
				"allow_multi_device":   app.AllowMultiDevice,
				"max_instances":        app.MaxInstances,
				"max_devices":          app.MaxDevices,
			},
			"unbind": gin.H{
				"free_quota_available": user.UnbindQuota > 0,
				"balance_available":    deviceSwitchBalanceEnough(app, user),
				"card_available":       true,
				"cost_time":            app.UnbindCostTime,
				"cost_points":          app.UnbindCost,
			},
			"session": gin.H{
				"current":            currentSession,
				"online_count":       onlineSessions,
				"heartbeat_interval": app.HeartbeatInterval,
			},
			"server_time": time.Now().Unix(),
		},
	})
}

// ========== 登出 ==========

var clientLogoutWithSettlement = func(app *models.App, session *models.Session, user *models.LicenseUser, now time.Time) (*services.UsageSettlementResult, error) {
	return serviceProvider().Session().LogoutSessionWithSettlement(app, session, user, now)
}

// ClientLogout 客户端登出
func ClientLogout(c *gin.Context) {
	app := middleware.GetAppFromContext(c)
	session := middleware.GetSessionFromContext(c)
	user := middleware.GetUserFromContext(c)
	if session == nil {
		c.JSON(http.StatusOK, gin.H{"code": kit.CodeSuccess, "message": "已登出"})
		return
	}

	if _, err := clientLogoutWithSettlement(app, session, user, time.Now()); err != nil {
		fields := append(kit.LogRequestFields(c, session.SessionID),
			kit.LogErrorCode(kit.CodeSystemError),
		)
		fields = append(fields,
			zap.String("session_id", session.SessionID),
			zap.String("user_id", session.UserID),
			zap.String("app_id", session.AppID),
			zap.Error(err),
		)
		if kit.Logger != nil {
			kit.Logger.Error("client logout session update failed", fields...)
		}
		kit.Error(c, http.StatusServiceUnavailable, "结算失败，请稍后重试")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    100,
		"message": "登出成功",
	})
}
