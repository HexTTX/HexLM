/******************************************************************************
 *  File: api/client_device.go
 *  Description: HTTP API handlers for client, exposing ClientUnbindDevice, ClientDeviceSwitchCheck, ClientDeviceSwitch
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
)

// ========== 解绑设备 ==========

// ClientUnbindDevice 解绑设备
func ClientUnbindDevice(c *gin.Context) {
	app := middleware.GetAppFromContext(c)
	user := middleware.GetUserFromContext(c)
	if app == nil || user == nil {
		kit.UserNotLogin(c)
		return
	}

	// 限流检查（每10秒1次，突发3次）
	allowed, errMsg := checkSessionRateLimit(c, "unbind", 10*time.Second, 3)
	if !allowed {
		kit.RateLimitedWithMessage(c, errMsg)
		return
	}

	if user.DeviceID == "" {
		kit.DeviceNotBound(c)
		return
	}

	if err := serviceProvider().Session().UnbindDevice(app, user, time.Now()); err != nil {
		switch {
		case errors.Is(err, services.ErrSessionUnbindQuotaExhausted):
			kit.UnbindQuotaExhausted(c)
		case errors.Is(err, services.ErrSessionInsufficientBalance):
			kit.InsufficientBalance(c)
		default:
			kit.UnbindFailed(c)
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    100,
		"message": "解绑成功",
	})
}

// ========== 扣点 ==========

// DeductPointsRequest 扣点请求
func ClientDeviceSwitchCheck(c *gin.Context) {
	app := middleware.GetAppFromContext(c)
	if app == nil {
		kit.AppAuthFailed(c)
		return
	}

	var req ClientDeviceSwitchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		kit.ParamError(c)
		return
	}

	allowed, errMsg := checkRateLimit(c, 3*time.Second, 10)
	if !allowed {
		kit.RateLimitedWithMessage(c, errMsg)
		return
	}

	sessionService := serviceProvider().Session()
	user, err := sessionService.FindDeviceSwitchUser(app, req.AuthCode, req.Password)
	if err != nil {
		kit.BusinessError(c, kit.CodeUsernameOrPasswordError, err.Error())
		return
	}

	state, err := sessionService.BuildDeviceSwitchState(app, user, req.DeviceID, req.UnbindCard, time.Now())
	if err != nil {
		kit.BusinessError(c, kit.CodeForbidden, err.Error())
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 100,
		"data": deviceSwitchStateResponse(state),
	})
}

func ClientDeviceSwitch(c *gin.Context) {
	app := middleware.GetAppFromContext(c)
	if app == nil {
		kit.AppAuthFailed(c)
		return
	}

	var req ClientDeviceSwitchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		kit.ParamError(c)
		return
	}

	allowed, errMsg := checkRateLimit(c, 5*time.Second, 6)
	if !allowed {
		kit.RateLimitedWithMessage(c, errMsg)
		return
	}

	if app.ForceUpdate && req.ClientVersion != "" {
		if err := ValidateClientVersion(app, req.ClientVersion); err != nil {
			kit.BusinessError(c, kit.CodeParamError, err.Error())
			return
		}
	}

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

	sessionService := serviceProvider().Session()
	user, err := sessionService.FindDeviceSwitchUser(app, req.AuthCode, req.Password)
	if err != nil {
		kit.BusinessError(c, kit.CodeUsernameOrPasswordError, err.Error())
		return
	}

	result, err := sessionService.SwitchUserDevice(app, user, req.DeviceID, req.UnbindCard, c.ClientIP(), time.Now())
	if err != nil {
		kit.BusinessError(c, kit.CodeForbidden, err.Error())
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    100,
		"message": "设备换绑成功",
		"data":    deviceSwitchResultResponse(result),
	})
}
func deviceSwitchStateResponse(state *services.DeviceSwitchState) gin.H {
	data := gin.H{
		"can_switch": state.CanSwitch,
		"method":     state.Method,
	}
	if state.Message != "" {
		data["message"] = state.Message
	}
	if state.IncludeBalances {
		data["need_unbind_card"] = state.NeedUnbindCard
		data["daily_limited"] = state.DailyLimited
		data["free_quota"] = state.FreeQuota
		data["cost_time"] = state.CostTime
		data["cost_points"] = state.CostPoints
		data["balance_time"] = state.BalanceTime
		data["balance_points"] = state.BalancePoints
	}
	return data
}

func deviceSwitchResultResponse(result *services.DeviceSwitchResult) gin.H {
	data := gin.H{
		"method": result.Method,
	}
	if result.DeviceID != "" {
		data["device_id"] = result.DeviceID
	}
	if result.IncludeBalances {
		data["free_quota"] = result.FreeQuota
		data["balance_time"] = result.BalanceTime
		data["balance_points"] = result.BalancePoints
	}
	return data
}
