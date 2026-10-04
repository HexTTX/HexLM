/******************************************************************************
 *  File: internal/bootstrap/routes_admin_operations.go
 *  Description: Route registration for administrative operations routes (stats, logs)
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-28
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
	"hexlm/internal/middleware"
	"time"

	"github.com/gin-gonic/gin"
)

const adminOperationsStatsPath = "/stats"

func registerAdminOperationsRoutes(adminAPI *gin.RouterGroup) {
	// 仪表盘
	dashboard := adminAPI.Group("/dashboard")
	{
		dashboard.GET(adminOperationsStatsPath, api.GetDashboardStats)
		dashboard.GET("/realtime", api.GetRealtimeStats)
		dashboard.GET("/server-load", api.GetServerLoad)
		dashboard.GET("/trends", api.GetStatsTrends)
		dashboard.GET("/region-distribution", api.GetRegionDistribution)
		dashboard.GET("/user-stats", api.GetUserStats)
		dashboard.GET("/geo-map", api.GetDashboardGeoMap)
	}

	// Agents: accounts, their place in the chain and terms, wholesale, commissions and the owner's
	// program.
	agents := adminAPI.Group("/agents")
	{
		agents.GET("", api.GetAgents)
		agents.GET("/wholesale", api.GetWholesaleOrders)
		agents.POST("/wholesale", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.CreateWholesaleOrder)
		agents.GET("/wholesale/buyers", api.GetWholesaleBuyers)
		agents.GET("/wholesale/items", api.GetWholesaleItems)
		agents.GET("/wholesale/fetches", api.GetWholesaleFetches)
		agents.GET("/commissions", api.GetCommissions)
		agents.GET("/commissions/queue", api.GetCommissionQueue)
		agents.GET("/commissions/summary", api.GetCommissionSummary)
		agents.GET("/commissions/payouts", api.GetCommissionPayouts)
		agents.POST("/commissions/payouts", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.MarkCommissionPayout)
		agents.GET("/grades", api.GetAgentGrades)
		agents.GET("/grades/:id/periods", api.GetAgentGradePeriods)
		agents.GET("/program", api.GetAgentProgram)
		agents.PUT("/program", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateAgentProgram)
		agents.GET("/:id", api.GetAgent)
		agents.POST("", middleware.GlobalRateLimitMiddleware(12*time.Second, 10), api.CreateAgent)
		agents.PUT("/:id", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateAgent)
		agents.PUT("/:id/status", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateAgentStatus)
		agents.DELETE("/:id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteAgent)
	}

	// 会话监控
	sessions := adminAPI.Group("/sessions")
	{
		sessions.GET("", api.GetSessions)
		sessions.POST("/:id/disconnect", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.DisconnectSession)
	}

	registerAdminLogRoutes(adminAPI)
}

func registerAdminLogRoutes(adminAPI *gin.RouterGroup) {
	operationLogs := adminAPI.Group("/logs/operation")
	operationLogs.GET("", api.GetOperationLogs)

	scriptErrorLogs := adminAPI.Group("/logs/script-errors")
	{
		scriptErrorLogs.GET("", api.GetScriptErrorLogs)
		scriptErrorLogs.GET(adminOperationsStatsPath, api.GetScriptErrorLogStats)
	}

}
