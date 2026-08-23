/******************************************************************************
 *  File: internal/bootstrap/routes_agent.go
 *  Description: Startup bootstrap for agent, with helper functions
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

package bootstrap

import (
	"hexlm/api"
	"hexlm/internal/kit"
	"hexlm/internal/middleware"
	"time"

	"github.com/gin-gonic/gin"
)

// registerAgentRoutes 注册代理商门户 /api/v1/agent/* 路由（代理商认证中间件）
func registerAgentRoutes(r *gin.Engine) {
	agentAPI := r.Group("/api/v1/agent")
	agentAPI.Use(middleware.AgentAuthMiddleware(), agentReadRateLimit())

	agentAPI.GET("/apps", api.GetAgentApps)
	agentAPI.GET("/dashboard/stats", api.GetAgentDashboardStats)
	agentAPI.GET("/dashboard/trends", api.GetAgentStatsTrends)
	agentAPI.GET("/dashboard/region-distribution", api.GetAgentRegionDistribution)
	agentAPI.GET("/dashboard/user-stats", api.GetAgentUserStats)
	agentAPI.GET("/dashboard/geo-map", agentRateLimit(10*time.Second, 6, "agent.dashboard.geo_map"), api.GetDashboardGeoMap)

	// 用户管理
	agentAPI.GET("/license/users", api.GetAgentLicenseUsers)
	agentAPI.POST("/license/users", agentWriteRateLimit("agent.user.create"), api.CreateAgentLicenseUser)
	agentAPI.POST("/license/users/batch", agentWriteRateLimit("agent.user.batch_update"), api.BatchUpdateAgentLicenseUsers)
	agentAPI.GET("/license/users/:id", api.GetAgentLicenseUser)
	agentAPI.PUT("/license/users/:id", agentWriteRateLimit("agent.user.update"), api.UpdateAgentLicenseUser)
	agentAPI.DELETE("/license/users/:id", agentWriteRateLimit("agent.user.delete"), api.DeleteAgentLicenseUser)
	agentAPI.POST("/license/users/:id/unbind", agentWriteRateLimit("agent.user.unbind"), api.UnbindAgentLicenseUser)
	agentAPI.POST("/license/users/:id/reset-password", agentWriteRateLimit("agent.user.reset_password"), api.ResetAgentLicenseUserPassword)
	agentAPI.POST("/license/users/:id/generate-reset-code", agentWriteRateLimit("agent.user.generate_reset_code"), api.GenerateAgentLicenseUserResetCode)

	// 卡密管理
	agentAPI.GET("/cards", api.GetAgentCards)
	agentAPI.GET("/cards/stats", api.GetAgentCardStats)
	agentAPI.POST("/cards", agentWriteRateLimit("agent.card.create"), api.CreateAgentCard)
	agentAPI.POST("/cards/batch", agentWriteRateLimit("agent.card.batch_create"), api.BatchCreateAgentCards)
	agentAPI.DELETE("/cards/:id", agentWriteRateLimit("agent.card.delete"), api.DeleteAgentCard)
	agentAPI.PUT("/cards/:id/status", agentWriteRateLimit("agent.card.update_status"), api.UpdateAgentCardStatus)

	// 产品和订单
	agentAPI.GET("/products", api.GetAgentProducts)
	agentAPI.GET("/products/stats", api.GetAgentProductStats)
	agentAPI.GET("/supply/orders", api.GetAgentSupplyOrders)
	agentAPI.GET("/supply/orders/stats", api.GetAgentSupplyOrderStats)
	agentAPI.POST("/supply/orders", agentWriteRateLimit("agent.supply_order.create"), api.CreateAgentSupplyOrder)

	// 审计
	agentAPI.GET("/audit/records", api.GetAgentAuditRecordsPortal)
	agentAPI.GET("/audit/records/stats", api.GetAgentAuditStatsPortal)

	// 销售和财务
	agentAPI.GET("/sales/stats", api.GetAgentSalesStats)
	agentAPI.GET("/sales/records", api.GetAgentSalesRecords)
	agentAPI.GET("/balance/stats", api.GetAgentBalanceStats)
	agentAPI.GET("/balance/records", api.GetAgentBalanceRecords)

	// 代理诊断仅暴露门户可用性，并以独立限流器保护枚举边界。
	agentSystem := agentAPI.Group("/system")
	agentSystem.Use(middleware.GlobalRateLimitMiddlewareWithHTTPStatus(10*time.Second, 6))
	agentSystem.GET("/status", api.GetAgentSystemStatus)
	agentSystem.GET("/metrics", api.GetAgentSystemMetrics)
	agentSystem.GET("/services", api.GetAgentSystemServices)
}

func agentWriteRateLimit(rateLimitKey string) gin.HandlerFunc {
	limit, ok := kit.AgentWriteRateLimitFor(rateLimitKey)
	if !ok {
		panic("missing agent write rate-limit policy: " + rateLimitKey)
	}
	return agentRateLimit(limit.Interval, limit.Burst, rateLimitKey)
}

func agentReadRateLimit() gin.HandlerFunc {
	return middleware.GlobalRateLimitMiddlewareWithKeyResolverAndHTTPStatus(func(*gin.Context) (time.Duration, int) {
		return time.Second, 60
	}, func(c *gin.Context) string {
		return agentRateLimitBucketKey(c, "agent.read")
	})
}

func agentRateLimit(interval time.Duration, burst int, rateLimitKey string) gin.HandlerFunc {
	return middleware.GlobalRateLimitMiddlewareWithKeyResolver(func(*gin.Context) (time.Duration, int) {
		return interval, burst
	}, func(c *gin.Context) string {
		return agentRateLimitBucketKey(c, rateLimitKey)
	})
}

func agentRateLimitBucketKey(c *gin.Context, rateLimitKey string) string {
	if agentID, exists := c.Get("agent_id"); exists {
		if id, ok := agentID.(string); ok && id != "" {
			return "agent:" + id + ":" + rateLimitKey
		}
	}
	return "agent:missing:" + rateLimitKey
}
