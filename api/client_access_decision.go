/******************************************************************************
 *  File: api/client_access_decision.go
 *  Description: HTTP API handlers for client, providing ClientAccessDecisionRequest
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-06-24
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

	"hexlm/internal/kit"
	"hexlm/internal/middleware"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
)

type ClientAccessDecisionRequest struct {
	Action      services.AccessDecisionAction `json:"action"`
	FeatureCode string                        `json:"feature_code"`
	Quantity    int                           `json:"quantity"`
	Reason      string                        `json:"reason"`
}

func ClientAccessDecision(c *gin.Context) {
	app := middleware.GetAppFromContext(c)
	user := middleware.GetUserFromContext(c)
	session := middleware.GetSessionFromContext(c)
	if app == nil || user == nil || session == nil {
		kit.UserNotLogin(c)
		return
	}

	allowed, errMsg := checkSessionRateLimit(c, "access_decision", 100*time.Millisecond, 20)
	if !allowed {
		kit.RateLimitedWithMessage(c, errMsg)
		return
	}

	var req ClientAccessDecisionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		kit.ParamError(c)
		return
	}
	if req.Action != "" && req.Action != services.AccessDecisionActionRun && req.Action != services.AccessDecisionActionFeature {
		kit.ParamError(c)
		return
	}

	decision, err := serviceProvider().AccessDecision().Evaluate(services.AccessDecisionContext{
		App:     app,
		User:    user,
		Session: session,
	}, services.AccessDecisionRequest{
		Action:      req.Action,
		FeatureCode: req.FeatureCode,
		Quantity:    req.Quantity,
		Reason:      req.Reason,
	}, time.Now())
	if err != nil {
		kit.SystemError(c)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    100,
		"message": "ok",
		"data": gin.H{
			"allowed":             decision.Allowed,
			"reason":              decision.Reason,
			"message":             decision.Message,
			"action":              decision.Action,
			"billing_mode":        decision.BillingMode,
			"balance_time":        decision.BalanceTime,
			"balance_points":      decision.BalancePoints,
			"is_permanent":        decision.IsPermanent,
			"is_unlimited_points": decision.IsUnlimitedPoints,
			"session_status":      decision.SessionStatus,
			"feature_code":        decision.FeatureCode,
			"quantity":            decision.Quantity,
			"server_time":         decision.ServerTime,
		},
	})
}
