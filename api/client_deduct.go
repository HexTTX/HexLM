/******************************************************************************
 *  File: api/client_deduct.go
 *  Description: HTTP API handlers for client / usage deduction, providing DeductPointsRequest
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
	"go.uber.org/zap"
)

type DeductPointsRequest struct {
	Points         int    `json:"points" binding:"required,min=1"`
	Reason         string `json:"reason"`
	IdempotencyKey string `json:"idempotency_key"`
}

// ClientDeductPoints 扣除点数
func ClientDeductPoints(c *gin.Context) {
	app := middleware.GetAppFromContext(c)
	user := middleware.GetUserFromContext(c)
	session := middleware.GetSessionFromContext(c)
	if app == nil || user == nil || session == nil {
		kit.UserNotLogin(c)
		return
	}

	var req DeductPointsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		kit.ParamError(c)
		return
	}

	// 限流检查（每1秒1次，突发10次）
	allowed, errMsg := checkSessionRateLimit(c, "deduct", 1*time.Second, 10)
	if !allowed {
		kit.RateLimitedWithMessage(c, errMsg)
		return
	}

	result, err := serviceProvider().Session().DeductPointsIdempotent(user, req.Points, req.IdempotencyKey)
	if err != nil {
		fields := append(kit.LogRequestFields(c, session.SessionID),
			zap.String(kit.LogFieldAppID, app.AppID),
			zap.String(kit.LogFieldUserID, user.UserID),
			zap.String(kit.LogFieldSessionID, session.SessionID),
			zap.Int("points", req.Points),
			zap.Error(err),
		)
		if errors.Is(err, services.ErrSessionInsufficientBalance) {
			fields = append(fields, kit.LogErrorCode(kit.CodeInsufficientBalance))
			if kit.Logger != nil {
				kit.Logger.Warn("client deduct points failed", fields...)
			}
			kit.InsufficientBalance(c)
			return
		}
		fields = append(fields, kit.LogErrorCode(kit.CodeDeductFailed))
		if kit.Logger != nil {
			kit.Logger.Error("client deduct points failed", fields...)
		}
		kit.DeductFailed(c)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    100,
		"message": "扣点成功",
		"data": gin.H{
			"deducted":            result.Deducted,
			"balance_time":        user.BalanceTime,
			"balance_points":      result.BalancePoints,
			"is_permanent":        user.IsPermanent,
			"is_unlimited_points": user.IsUnlimitedPoints,
			"heartbeat_interval":  app.HeartbeatInterval,
		},
	})
}
