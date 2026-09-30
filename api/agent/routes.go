/******************************************************************************
 *  File: api/agent/routes.go
 *  Description: Route registration for the agent portal API (user profile, cards, supply orders, write rate limiting)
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

const (
	agentLicenseUserIDPath = "/license/users/:id"
	agentCardBatchIDPath   = "/license/cards/:id"
	agentSupplyOrderIDPath = "/supply/orders/:id"
)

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

	agentAPI.GET("/license/users", api.GetAgentEndUsers)
	agentAPI.GET(agentLicenseUserIDPath, api.GetAgentEndUser)
	agentAPI.GET(agentLicenseUserIDPath+"/redemptions", api.GetAgentEndUserRedemptions)
	agentAPI.POST(agentLicenseUserIDPath+"/reset-password", AgentWriteRateLimit("agent.user.reset_password"), api.ResetAgentEndUserPassword)
	agentAPI.POST(agentLicenseUserIDPath+"/set-account", AgentWriteRateLimit("agent.user.set_account"), api.SetAgentEndUserAccount)
	agentAPI.POST(agentLicenseUserIDPath+"/unbind-oauth", AgentWriteRateLimit("agent.user.unbind_oauth"), api.UnbindAgentEndUserOAuth)
	agentAPI.POST(agentLicenseUserIDPath+"/report-lost-dog", AgentWriteRateLimit("agent.user.report_lost_dog"), api.ReportAgentEndUserLostDog)
	agentAPI.POST(agentLicenseUserIDPath+"/swap-dog", AgentWriteRateLimit("agent.user.swap_dog"), api.SwapAgentEndUserDog)

	agentAPI.GET("/license/cards", api.GetAgentCardBatches)
	agentAPI.GET("/license/cards/allowance", api.GetAgentTrialCardAllowance)
	agentAPI.POST("/license/cards/trial", AgentWriteRateLimit("agent.card.issue_trial"), api.IssueAgentTrialCards)
	agentAPI.POST("/license/cards/lookup", AgentRateLimit(3*time.Second, 20, "agent.card.lookup"), api.LookupAgentCard)
	agentAPI.GET(agentCardBatchIDPath, api.GetAgentCardBatch)
	agentAPI.GET(agentCardBatchIDPath+"/cards", api.GetAgentCardBatchCards)

	agentAPI.GET("/products", api.GetAgentProducts)
	agentAPI.GET("/products/stats", api.GetAgentProductStats)
	agentAPI.GET("/supply/orders", api.GetAgentSupplyOrders)
	agentAPI.GET("/supply/orders/stats", api.GetAgentSupplyOrderStats)
	agentAPI.POST("/supply/orders", AgentWriteRateLimit("agent.supply_order.create"), api.CreateAgentSupplyOrder)
	agentAPI.GET(agentSupplyOrderIDPath, api.GetAgentSupplyOrder)
	agentAPI.POST(agentSupplyOrderIDPath+"/codes", AgentWriteRateLimit("agent.supply_order.codes"), api.FetchAgentSupplyOrderCodes)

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
