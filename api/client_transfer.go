/******************************************************************************
 *  File: api/client_transfer.go
 *  Description: HTTP API handlers for client, providing TransferAccountRequest and related types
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

func transferContext(c *gin.Context, deviceID, deviceInfo, clientVersion string) services.TransferRequestContext {
	return services.TransferRequestContext{
		DeviceID:      deviceID,
		IP:            c.ClientIP(),
		UserAgent:     c.GetHeader("User-Agent"),
		DeviceInfo:    deviceInfo,
		ClientVersion: clientVersion,
	}
}

func writeTransferError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrTransferTargetNotExist):
		kit.TransferTargetNotExist(c)
	case errors.Is(err, services.ErrTransferTargetBanned):
		kit.TransferTargetBanned(c)
	case errors.Is(err, services.ErrTransferInsufficient):
		kit.InsufficientBalance(c)
	case errors.Is(err, services.ErrTransferCardNotExist):
		kit.CardNotExist(c)
	case errors.Is(err, services.ErrTransferCardForbidden):
		kit.BusinessError(c, kit.CodeForbidden, "无权操作此卡密")
	case errors.Is(err, services.ErrTransferCardAlreadyUsed):
		kit.CardAlreadyUsed(c)
	case errors.Is(err, services.ErrTransferCardExpired):
		kit.CardExpired(c)
	default:
		kit.TransferFailed(c)
	}
}

// ========== 余额转赠 ==========

// TransferAccountRequest 账号转赠请求
type TransferAccountRequest struct {
	Username      string `json:"username" binding:"required"`
	ToUsername    string `json:"to_username" binding:"required"`
	DeviceID      string `json:"device_id"`
	DeviceInfo    string `json:"device_info"`
	ClientVersion string `json:"client_version"`
}

// ClientTransferAccount 账号转赠（需要登录）
func ClientTransferAccount(c *gin.Context) {
	app := middleware.GetAppFromContext(c)
	user := middleware.GetUserFromContext(c)
	if app == nil || user == nil {
		kit.UserNotLogin(c)
		return
	}
	transferService := serviceProvider().Transfer()

	var req TransferAccountRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		transferService.CreateTransferLog(app.AppID, "account", user.Username, req.ToUsername, "", transferContext(c, req.DeviceID, req.DeviceInfo, req.ClientVersion), "failed", "参数错误", user.UserID, user.Username, "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		kit.ParamError(c)
		return
	}

	// 限流检查（每10秒1次，突发5次）
	allowed, errMsg := checkRateLimit(c, 10*time.Second, 5)
	if !allowed {
		kit.RateLimitedWithMessage(c, errMsg)
		return
	}

	// 检查版本要求（如果配置了强制更新）
	if app.ForceUpdate && req.ClientVersion != "" {
		if err := ValidateClientVersion(app, req.ClientVersion); err != nil {
			transferService.CreateTransferLog(app.AppID, "account", user.Username, req.ToUsername, "", transferContext(c, req.DeviceID, req.DeviceInfo, req.ClientVersion), "failed", err.Error(), user.UserID, user.Username, "", "", 0, 0, 0, 0, 0, 0, 0, 0)
			kit.ParamErrorWithMessage(c, err.Error())
			return
		}
	}

	// 检查设备黑名单
	if req.DeviceID != "" {
		isBanned, err := CheckDeviceBlacklist(app.AppID, req.DeviceID)
		if err != nil {
			transferService.CreateTransferLog(app.AppID, "account", user.Username, req.ToUsername, "", transferContext(c, req.DeviceID, req.DeviceInfo, req.ClientVersion), "failed", "设备检查失败", user.UserID, user.Username, "", "", 0, 0, 0, 0, 0, 0, 0, 0)
			kit.DeviceCheckFailed(c)
			return
		}
		if isBanned {
			transferService.CreateTransferLog(app.AppID, "account", user.Username, req.ToUsername, "", transferContext(c, req.DeviceID, req.DeviceInfo, req.ClientVersion), "failed", "设备已被封禁", user.UserID, user.Username, "", "", 0, 0, 0, 0, 0, 0, 0, 0)
			kit.DeviceBanned(c)
			return
		}
	}

	// 不能转赠给自己
	if req.ToUsername == user.Username {
		transferService.CreateTransferLog(app.AppID, "account", user.Username, req.ToUsername, "", transferContext(c, req.DeviceID, req.DeviceInfo, req.ClientVersion), "failed", "不能转赠给自己", user.UserID, user.Username, "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		kit.CannotTransferToSelf(c)
		return
	}

	result, err := transferService.TransferAccount(app, user, req.ToUsername, transferContext(c, req.DeviceID, req.DeviceInfo, req.ClientVersion))
	if err != nil {
		writeTransferError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    100,
		"message": "转赠成功",
		"data": gin.H{
			"from_username":       result.FromUsername,
			"to_username":         result.ToUsername,
			"transferred_time":    result.TransferredTime,
			"transferred_points":  result.TransferredPoints,
			"from_balance_time":   result.FromBalanceTime,
			"from_balance_points": result.FromBalancePoints,
			"to_balance_time":     result.ToBalanceTime,
			"to_balance_points":   result.ToBalancePoints,
		},
	})
}

// TransferCardRequest 卡密转赠请求
type TransferCardRequest struct {
	CardCode      string `json:"card_code" binding:"required"`
	ToCardCode    string `json:"to_card_code" binding:"required"`
	DeviceID      string `json:"device_id"`
	DeviceInfo    string `json:"device_info"`
	ClientVersion string `json:"client_version"`
}

// ClientTransferCard 卡密转赠（需要登录）
func ClientTransferCard(c *gin.Context) {
	app := middleware.GetAppFromContext(c)
	user := middleware.GetUserFromContext(c)
	if app == nil || user == nil {
		kit.UserNotLogin(c)
		return
	}
	transferService := serviceProvider().Transfer()

	var req TransferCardRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		transferService.CreateTransferLog(app.AppID, "card", req.CardCode, req.ToCardCode, req.CardCode, transferContext(c, req.DeviceID, req.DeviceInfo, req.ClientVersion), "failed", "参数错误", "", "", "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		kit.ParamError(c)
		return
	}

	// 限流检查（每10秒1次，突发5次）
	allowed, errMsg := checkRateLimit(c, 10*time.Second, 5)
	if !allowed {
		kit.RateLimitedWithMessage(c, errMsg)
		return
	}

	// 检查版本要求（如果配置了强制更新）
	if app.ForceUpdate && req.ClientVersion != "" {
		if err := ValidateClientVersion(app, req.ClientVersion); err != nil {
			transferService.CreateTransferLog(app.AppID, "card", req.CardCode, req.ToCardCode, req.CardCode, transferContext(c, req.DeviceID, req.DeviceInfo, req.ClientVersion), "failed", err.Error(), "", "", "", "", 0, 0, 0, 0, 0, 0, 0, 0)
			kit.ParamErrorWithMessage(c, err.Error())
			return
		}
	}

	// 检查设备黑名单
	if req.DeviceID != "" {
		isBanned, err := CheckDeviceBlacklist(app.AppID, req.DeviceID)
		if err != nil {
			transferService.CreateTransferLog(app.AppID, "card", req.CardCode, req.ToCardCode, req.CardCode, transferContext(c, req.DeviceID, req.DeviceInfo, req.ClientVersion), "failed", "设备检查失败", "", "", "", "", 0, 0, 0, 0, 0, 0, 0, 0)
			kit.DeviceCheckFailed(c)
			return
		}
		if isBanned {
			transferService.CreateTransferLog(app.AppID, "card", req.CardCode, req.ToCardCode, req.CardCode, transferContext(c, req.DeviceID, req.DeviceInfo, req.ClientVersion), "failed", "设备已被封禁", "", "", "", "", 0, 0, 0, 0, 0, 0, 0, 0)
			kit.DeviceBanned(c)
			return
		}
	}

	// 不能转赠给自己
	if req.ToCardCode == req.CardCode {
		transferService.CreateTransferLog(app.AppID, "card", req.CardCode, req.ToCardCode, req.CardCode, transferContext(c, req.DeviceID, req.DeviceInfo, req.ClientVersion), "failed", "不能转赠给自己", "", "", "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		kit.CannotTransferToSelf(c)
		return
	}

	result, err := transferService.TransferCard(app, user, req.CardCode, req.ToCardCode, transferContext(c, req.DeviceID, req.DeviceInfo, req.ClientVersion), time.Now())
	if err != nil {
		writeTransferError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    100,
		"message": "转赠成功",
		"data": gin.H{
			"from_card_code":      maskCardCode(result.FromCardCode),
			"to_card_code":        maskCardCode(result.ToCardCode),
			"transferred_time":    result.TransferredTime,
			"transferred_points":  result.TransferredPoints,
			"from_balance_time":   result.FromBalanceTime,
			"from_balance_points": result.FromBalancePoints,
			"to_balance_time":     result.ToBalanceTime,
			"to_balance_points":   result.ToBalancePoints,
		},
	})
}
