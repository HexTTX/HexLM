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
		dashboard.GET("/finance-stats", api.GetFinanceStats)
		dashboard.GET("/finance-trends", api.GetFinanceTrends)
	}

	// 代理商管理
	agents := adminAPI.Group("/agents")
	{
		agents.GET("", api.GetAgents)
		agents.GET(adminOperationsStatsPath, api.GetAgentStats)
		agents.GET("/ledger", api.GetAgentLedger)
		agents.GET("/:id", api.GetAgent)
		agents.POST("", middleware.GlobalRateLimitMiddleware(12*time.Second, 10), api.CreateAgent)
		agents.PUT("/:id", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateAgent)
		agents.PUT("/:id/status", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateAgentStatus)
		agents.POST("/:id/recharge", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.RechargeAgent)
		agents.DELETE("/:id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteAgent)

		supply := agents.Group("/supply")
		{
			supply.GET("", api.GetSupplyOrders)
			supply.GET(adminOperationsStatsPath, api.GetSupplyOrderStats)
			supply.GET("/:id", api.GetSupplyOrder)
			supply.POST("", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.CreateSupplyOrder)
			supply.POST("/:id/process", middleware.GlobalRateLimitMiddleware(10*time.Second, 5), api.ProcessSupplyOrder)
			supply.POST("/:id/snapshot", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.RepairSupplyOrderSnapshot)
			supply.POST("/:id/cancel", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.CancelSupplyOrder)
			supply.POST("/:id/retry", middleware.GlobalRateLimitMiddleware(5*time.Second, 5), api.RetrySupplyOrder)
			supply.DELETE("/:id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteSupplyOrder)
		}

		audit := agents.Group("/audit")
		{
			audit.GET("", api.GetAgentAuditRecords)
			audit.GET(adminOperationsStatsPath, api.GetAgentAuditStats)
			audit.GET("/:id", api.GetAgentAuditRecord)
			audit.POST("/sync", middleware.GlobalRateLimitMiddleware(10*time.Second, 5), api.SyncAuditRecordStatus)
			audit.GET("/export", api.ExportAgentAuditRecords)
		}
	}

	// 公告管理
	announcements := adminAPI.Group("/announcements")
	{
		announcements.GET("", api.GetAnnouncements)
		announcements.GET("/:id", api.GetAnnouncement)
		announcements.POST("", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.CreateAnnouncement)
		announcements.PUT("/:id", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateAnnouncement)
		announcements.POST("/:id/publish", middleware.GlobalRateLimitMiddleware(5*time.Second, 5), api.PublishAnnouncement)
		announcements.DELETE("/:id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteAnnouncement)
		announcements.POST("/tasks", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.CreateAnnouncementTask)
		announcements.POST("/tasks/:id/:action", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.UpdateAnnouncementTaskStatus)
		announcements.POST("/tasks/:id/retry", middleware.GlobalRateLimitMiddleware(5*time.Second, 5), api.RetryAnnouncementTask)
		announcements.POST("/tasks/:id/send", middleware.GlobalRateLimitMiddleware(5*time.Second, 5), api.SendAnnouncementTask)
		announcements.DELETE("/tasks/:id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteAnnouncementTask)
	}

	// 会话监控
	sessions := adminAPI.Group("/sessions")
	{
		sessions.GET("", api.GetSessions)
		sessions.GET(adminOperationsStatsPath, api.GetSessionStats)
		sessions.POST("/:id/kick", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.KickSession)
		sessions.POST("/kick-user", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.KickUserSessions)
		sessions.POST("/clean", middleware.GlobalRateLimitMiddleware(10*time.Second, 5), api.CleanOfflineSessions)
	}

	registerAdminLogRoutes(adminAPI)

	// 补偿记录
	compensations := adminAPI.Group("/compensations")
	{
		compensations.GET("", api.GetCompensationRecords)
		compensations.GET(adminOperationsStatsPath, api.GetCompensationStats)
		compensations.POST("", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.CreateCompensation)
		compensations.PUT("/:id/approve", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.ApproveCompensation)
		compensations.PUT("/:id/reject", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.RejectCompensation)
	}

	// 销售流水
	sales := adminAPI.Group("/sales")
	{
		sales.GET("", api.GetSalesRecords)
		sales.GET(adminOperationsStatsPath, api.GetSalesStats)
	}
}

func registerAdminLogRoutes(adminAPI *gin.RouterGroup) {
	operationLogs := adminAPI.Group("/logs/operation")
	operationLogs.GET("", api.GetOperationLogs)

	scriptErrorLogs := adminAPI.Group("/logs/script-errors")
	{
		scriptErrorLogs.GET("", api.GetScriptErrorLogs)
		scriptErrorLogs.GET(adminOperationsStatsPath, api.GetScriptErrorLogStats)
	}

	activationLogs := adminAPI.Group("/logs/activation")
	{
		activationLogs.GET("", api.GetActivationLogs)
		activationLogs.GET(adminOperationsStatsPath, api.GetActivationLogStats)
	}

	balanceLogs := adminAPI.Group("/logs/balance")
	{
		balanceLogs.GET("", api.GetBalanceLogs)
		balanceLogs.GET(adminOperationsStatsPath, api.GetBalanceLogStats)
	}

	unbindLogs := adminAPI.Group("/logs/unbind")
	{
		unbindLogs.GET("", api.GetUnbindLogs)
		unbindLogs.GET(adminOperationsStatsPath, api.GetUnbindLogStats)
		unbindLogs.PUT("/:id/approve", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.ApproveUnbindLog)
		unbindLogs.PUT("/:id/reject", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.RejectUnbindLog)
	}
}
