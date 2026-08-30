/******************************************************************************
 *  File: api/agent/routes.go
 *  Description: Route registration for the agent portal API (agent license users, write rate limiting)
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-27
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

// Package agent owns registration of the agent portal API routes.
// Handler implementations remain in the parent api package during the
// incremental domain extraction.
package agent

import (
	"time"

	"hexlm/api"
	"hexlm/internal/kit"
	"hexlm/internal/middleware"

	"github.com/gin-gonic/gin"
)

const agentLicenseUserIDPath = "/license/users/:id"

// RegisterRoutes registers the agent portal routes and their authentication,
// read, write, and diagnostics rate-limit boundaries.
func RegisterRoutes(r *gin.Engine) {
	agentAPI := r.Group("/api/v1/agent")
	agentAPI.Use(middleware.AgentAuthMiddleware(), AgentReadRateLimit())

	agentAPI.GET("/apps", api.GetAgentApps)
	agentAPI.GET("/dashboard/stats", api.GetAgentDashboardStats)
	agentAPI.GET("/dashboard/trends", api.GetAgentStatsTrends)
	agentAPI.GET("/dashboard/region-distribution", api.GetAgentRegionDistribution)
	agentAPI.GET("/dashboard/user-stats", api.GetAgentUserStats)
	agentAPI.GET("/dashboard/geo-map", AgentRateLimit(10*time.Second, 6, "agent.dashboard.geo_map"), api.GetDashboardGeoMap)

	agentAPI.GET("/license/users", api.GetAgentLicenseUsers)
	agentAPI.POST("/license/users", AgentWriteRateLimit("agent.user.create"), api.CreateAgentLicenseUser)
	agentAPI.POST("/license/users/batch", AgentWriteRateLimit("agent.user.batch_update"), api.BatchUpdateAgentLicenseUsers)
	agentAPI.GET(agentLicenseUserIDPath, api.GetAgentLicenseUser)
	agentAPI.PUT(agentLicenseUserIDPath, AgentWriteRateLimit("agent.user.update"), api.UpdateAgentLicenseUser)
	agentAPI.DELETE(agentLicenseUserIDPath, AgentWriteRateLimit("agent.user.delete"), api.DeleteAgentLicenseUser)
	agentAPI.POST("/license/users/:id/unbind", AgentWriteRateLimit("agent.user.unbind"), api.UnbindAgentLicenseUser)
	agentAPI.POST("/license/users/:id/reset-password", AgentWriteRateLimit("agent.user.reset_password"), api.ResetAgentLicenseUserPassword)
	agentAPI.POST("/license/users/:id/generate-reset-code", AgentWriteRateLimit("agent.user.generate_reset_code"), api.GenerateAgentLicenseUserResetCode)

	agentAPI.GET("/cards", api.GetAgentCards)
	agentAPI.GET("/cards/stats", api.GetAgentCardStats)
	agentAPI.POST("/cards", AgentWriteRateLimit("agent.card.create"), api.CreateAgentCard)
	agentAPI.POST("/cards/batch", AgentWriteRateLimit("agent.card.batch_create"), api.BatchCreateAgentCards)
	agentAPI.DELETE("/cards/:id", AgentWriteRateLimit("agent.card.delete"), api.DeleteAgentCard)
	agentAPI.PUT("/cards/:id/status", AgentWriteRateLimit("agent.card.update_status"), api.UpdateAgentCardStatus)

	agentAPI.GET("/products", api.GetAgentProducts)
	agentAPI.GET("/products/stats", api.GetAgentProductStats)
	agentAPI.GET("/supply/orders", api.GetAgentSupplyOrders)
	agentAPI.GET("/supply/orders/stats", api.GetAgentSupplyOrderStats)
	agentAPI.POST("/supply/orders", AgentWriteRateLimit("agent.supply_order.create"), api.CreateAgentSupplyOrder)

	agentAPI.GET("/audit/records", api.GetAgentAuditRecordsPortal)
	agentAPI.GET("/audit/records/stats", api.GetAgentAuditStatsPortal)

	agentAPI.GET("/sales/stats", api.GetAgentSalesStats)
	agentAPI.GET("/sales/records", api.GetAgentSalesRecords)
	agentAPI.GET("/balance/stats", api.GetAgentBalanceStats)
	agentAPI.GET("/balance/records", api.GetAgentBalanceRecords)

	agentSystem := agentAPI.Group("/system")
	agentSystem.Use(middleware.GlobalRateLimitMiddlewareWithHTTPStatus(10*time.Second, 6))
	agentSystem.GET("/status", api.GetAgentSystemStatus)
	agentSystem.GET("/metrics", api.GetAgentSystemMetrics)
	agentSystem.GET("/services", api.GetAgentSystemServices)
}

// AgentWriteRateLimit returns the configured limiter for an agent write action.
func AgentWriteRateLimit(rateLimitKey string) gin.HandlerFunc {
	limit, ok := kit.AgentWriteRateLimitFor(rateLimitKey)
	if !ok {
		panic("missing agent write rate-limit policy: " + rateLimitKey)
	}
	return AgentRateLimit(limit.Interval, limit.Burst, rateLimitKey)
}

// AgentReadRateLimit returns the shared limiter for agent read endpoints.
func AgentReadRateLimit() gin.HandlerFunc {
	return middleware.GlobalRateLimitMiddlewareWithKeyResolverAndHTTPStatus(func(*gin.Context) (time.Duration, int) {
		return time.Second, 60
	}, func(c *gin.Context) string {
		return AgentRateLimitBucketKey(c, "agent.read")
	})
}

// AgentRateLimit creates a per-agent limiter for one route boundary.
func AgentRateLimit(interval time.Duration, burst int, rateLimitKey string) gin.HandlerFunc {
	return middleware.GlobalRateLimitMiddlewareWithKeyResolver(func(*gin.Context) (time.Duration, int) {
		return interval, burst
	}, func(c *gin.Context) string {
		return AgentRateLimitBucketKey(c, rateLimitKey)
	})
}

// AgentRateLimitBucketKey scopes a limiter to the authenticated agent.
func AgentRateLimitBucketKey(c *gin.Context, rateLimitKey string) string {
	if agentID, exists := c.Get("agent_id"); exists {
		if id, ok := agentID.(string); ok && id != "" {
			return "agent:" + id + ":" + rateLimitKey
		}
	}
	return "agent:missing:" + rateLimitKey
}
