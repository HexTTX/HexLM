package api

import (
	"net/http"
	"time"

	"hexmlm/database/models"
	"hexmlm/internal/kit"
	"hexmlm/internal/middleware"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

func getCurrentAgent(c *gin.Context) (*models.Agent, bool) {
	agent := middleware.GetAgentFromContext(c)
	if agent == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "代理商未登录，请重新登录"})
		return nil, false
	}
	return agent, true
}

func parseAgentCardExpiresAt(value *string) *time.Time {
	if value == nil || *value == "" {
		return nil
	}
	if t, err := time.Parse("2006-01-02", *value); err == nil {
		t = t.Add(23*time.Hour + 59*time.Minute + 59*time.Second)
		return &t
	}
	if t, err := time.Parse(time.RFC3339, *value); err == nil {
		return &t
	}
	return nil
}

func getAgentAuthorizedApps(agent *models.Agent) ([]models.App, error) {
	return serviceProvider().AgentPortal().ListAuthorizedApps(agent)
}

func getAuthorizedAgentApp(agent *models.Agent, appID string) (*models.App, bool) {
	return serviceProvider().AgentPortal().GetAuthorizedApp(agent, appID)
}

func GetAgentApps(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}

	apps, err := getAgentAuthorizedApps(agent)
	if err != nil {
		kit.Logger.Error("获取代理应用列表失败",
			zap.String("agent_id", agent.AgentID),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "加载应用列表失败，请稍后再试"})
		return
	}

	result := serviceProvider().AgentPortal().BuildAppSummaries(agent, apps, time.Now())
	c.JSON(http.StatusOK, result)
}

// GetAgentDashboardStats 获取代理仪表盘统计数据
func GetAgentDashboardStats(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}

	// 获取授权应用
	allowedApps, err := getAgentAuthorizedApps(agent)
	if err != nil {
		kit.Logger.Error("获取代理授权应用失败",
			zap.String("agent_id", agent.AgentID),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "加载统计数据失败"})
		return
	}

	allowedAppIDs := make([]string, 0, len(allowedApps))
	for _, app := range allowedApps {
		allowedAppIDs = append(allowedAppIDs, app.AppID)
	}

	stats := serviceProvider().AgentPortal().GetDashboardStats(agent, allowedAppIDs, time.Now())

	c.JSON(http.StatusOK, gin.H{
		// 代理商基础信息
		"name":            agent.Name,
		"level":           agent.Level,
		"balance":         agent.Balance,
		"total_sales":     agent.TotalSales,
		"commission_rate": agent.CommissionRate,
		"discount_rate":   agent.DiscountRate,

		// 业务统计
		"total_orders":     stats.TotalOrders,
		"pending_orders":   stats.PendingOrders,
		"completed_orders": stats.CompletedOrders,
		"month_sales":      stats.MonthSales,
		"user_count":       stats.UserCount,
		"card_count":       stats.CardCount,
		"app_count":        stats.AppCount,

		// 近期订单
		"recent_orders": stats.RecentOrders,
	})
}
