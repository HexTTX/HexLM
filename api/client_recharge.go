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

// ========== 用户充值 ==========

// RechargeAccountRequest 账号充值请求
// RechargeRequest 充值请求
type RechargeRequest struct {
	CardCode      string `json:"cardCode" binding:"required"` // 卡密
	DeviceID      string `json:"device_id"`
	DeviceInfo    string `json:"device_info"`
	ClientVersion string `json:"client_version"`
}

func ClientRechargePreview(c *gin.Context) {
	app := middleware.GetAppFromContext(c)
	user := middleware.GetUserFromContext(c)
	if app == nil || user == nil {
		kit.UserNotLogin(c)
		return
	}

	var req RechargeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		kit.ParamError(c)
		return
	}

	allowed, errMsg := checkSessionRateLimit(c, "recharge_preview", 200*time.Millisecond, 20)
	if !allowed {
		kit.RateLimitedWithMessage(c, errMsg)
		return
	}

	if app.ForceUpdate && req.ClientVersion != "" {
		if err := ValidateClientVersion(app, req.ClientVersion); err != nil {
			kit.ParamErrorWithMessage(c, err.Error())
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

	result, err := serviceProvider().Recharge().Preview(app, user, req.CardCode, time.Now())
	if err != nil {
		writeRechargeError(c, err)
		return
	}
	card := result.Card

	c.JSON(http.StatusOK, gin.H{
		"code": 100,
		"data": gin.H{
			"can_recharge":        result.CanRecharge,
			"reason":              result.Reason,
			"message":             result.Message,
			"card_id":             card.CardID,
			"code":                maskCardCode(card.Code),
			"type":                card.Type,
			"usage_type":          card.UsageType,
			"status":              card.Status,
			"added_time":          card.TimeValue,
			"added_points":        card.PointsValue,
			"is_permanent":        result.IsPermanent,
			"is_unlimited_points": result.IsUnlimitedPoints,
			"before_time":         result.BeforeTime,
			"before_points":       result.BeforePoints,
			"after_time":          result.AfterTime,
			"after_points":        result.AfterPoints,
			"expires_at":          card.ExpiresAt,
			"confirm_api":         "/client/recharge",
		},
	})
}

// ClientRecharge 卡密充值（需登录）
func ClientRecharge(c *gin.Context) {
	app := middleware.GetAppFromContext(c)
	user := middleware.GetUserFromContext(c)
	if app == nil || user == nil {
		kit.UserNotLogin(c)
		return
	}

	var req RechargeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		kit.ParamError(c)
		return
	}

	// 限流检查
	allowed, errMsg := checkSessionRateLimit(c, "recharge", 200*time.Millisecond, 10)
	if !allowed {
		kit.RateLimitedWithMessage(c, errMsg)
		return
	}

	// 检查版本要求
	if app.ForceUpdate && req.ClientVersion != "" {
		if err := ValidateClientVersion(app, req.ClientVersion); err != nil {
			kit.ParamErrorWithMessage(c, err.Error())
			return
		}
	}

	// 检查设备黑名单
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

	result, err := serviceProvider().Recharge().Recharge(app, user, req.CardCode, services.RechargeRequestContext{
		DeviceID:      req.DeviceID,
		IP:            c.ClientIP(),
		UserAgent:     c.GetHeader("User-Agent"),
		DeviceInfo:    req.DeviceInfo,
		ClientVersion: req.ClientVersion,
	}, time.Now())
	if err != nil {
		writeRechargeError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    100,
		"message": "充值成功",
		"data": gin.H{
			"added_time":          result.AddedTime,
			"added_points":        result.AddedPoints,
			"balance_time":        result.BalanceTime,
			"balance_points":      result.BalancePoints,
			"is_permanent":        result.IsPermanent,
			"is_unlimited_points": result.IsUnlimitedPoints,
		},
	})
}

func writeRechargeError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrRechargeCardNotExist):
		kit.CardNotExist(c)
	case errors.Is(err, services.ErrRechargeCardNotForRecharge):
		kit.CardNotForRecharge(c)
	case errors.Is(err, services.ErrRechargeCardAlreadyUsed):
		kit.CardAlreadyUsed(c)
	case errors.Is(err, services.ErrRechargeCardExpired):
		kit.CardExpired(c)
	case errors.Is(err, services.ErrRechargeAccountDisabled):
		kit.AccountDisabled(c)
	default:
		kit.RechargeFailed(c)
	}
}

// CreateRechargeLog 创建充值日志
func CreateRechargeLog(appID, rechargeType, target, cardCode, deviceID, ip, userAgent, deviceInfo, clientVersion, status, errorMsg string, userID, username string, addedTime, addedPoints, beforeTime, beforePoints, afterTime, afterPoints int) error {
	return serviceProvider().Recharge().CreateRechargeLog(appID, rechargeType, target, cardCode, services.RechargeRequestContext{
		DeviceID:      deviceID,
		IP:            ip,
		UserAgent:     userAgent,
		DeviceInfo:    deviceInfo,
		ClientVersion: clientVersion,
	}, status, errorMsg, userID, username, addedTime, addedPoints, beforeTime, beforePoints, afterTime, afterPoints)
}
