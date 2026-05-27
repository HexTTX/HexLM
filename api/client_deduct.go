package api

import (
	"errors"
	"net/http"
	"time"

	"hexmlm/internal/kit"
	"hexmlm/internal/middleware"
	"hexmlm/internal/services"

	"github.com/gin-gonic/gin"
)

type DeductPointsRequest struct {
	Points int    `json:"points" binding:"required,min=1"`
	Reason string `json:"reason"`
}

// ClientDeductPoints 扣除点数
func ClientDeductPoints(c *gin.Context) {
	app := middleware.GetAppFromContext(c)
	user := middleware.GetUserFromContext(c)
	if app == nil || user == nil {
		kit.UserNotLogin(c)
		return
	}

	var req DeductPointsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		kit.ParamError(c)
		return
	}

	// 限流检查（每1秒1次，突发10次）
	allowed, errMsg := checkRateLimit(c, 1*time.Second, 10)
	if !allowed {
		kit.RateLimitedWithMessage(c, errMsg)
		return
	}

	result, err := serviceProvider().Session().DeductPoints(user, req.Points)
	if err != nil {
		if errors.Is(err, services.ErrSessionInsufficientBalance) {
			kit.InsufficientBalance(c)
			return
		}
		kit.DeductFailed(c)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    100,
		"message": "扣点成功",
		"data": gin.H{
			"deducted":       result.Deducted,
			"balance_points": result.BalancePoints,
		},
	})
}
