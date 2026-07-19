package bootstrap

import (
	"hexlm/api"
	"hexlm/internal/middleware"
	"time"

	"github.com/gin-gonic/gin"
)

// registerAgentRoutes 注册代理商门户 /api/v1/agent/* 路由（代理商认证中间件）
func registerAgentRoutes(r *gin.Engine) {
	agentAPI := r.Group("/api/v1/agent")
	agentAPI.Use(middleware.AgentAuthMiddleware())

	agentAPI.GET("/apps", api.GetAgentApps)
	agentAPI.GET("/dashboard/stats", api.GetAgentDashboardStats)
	agentAPI.GET("/dashboard/trends", api.GetAgentStatsTrends)
	agentAPI.GET("/dashboard/region-distribution", api.GetAgentRegionDistribution)
	agentAPI.GET("/dashboard/user-stats", api.GetAgentUserStats)
	agentAPI.GET("/dashboard/geo-map", api.GetDashboardGeoMap)

	// 用户管理
	agentAPI.GET("/license/users", api.GetAgentLicenseUsers)
	agentAPI.POST("/license/users", middleware.GlobalRateLimitMiddleware(6*time.Second, 20), api.CreateAgentLicenseUser)
	agentAPI.POST("/license/users/batch", middleware.GlobalRateLimitMiddleware(12*time.Second, 10), api.BatchUpdateAgentLicenseUsers)
	agentAPI.GET("/license/users/:id", api.GetAgentLicenseUser)
	agentAPI.PUT("/license/users/:id", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateAgentLicenseUser)
	agentAPI.DELETE("/license/users/:id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteAgentLicenseUser)
	agentAPI.POST("/license/users/:id/unbind", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.UnbindAgentLicenseUser)
	agentAPI.POST("/license/users/:id/reset-password", middleware.GlobalRateLimitMiddleware(5*time.Second, 5), api.ResetAgentLicenseUserPassword)
	agentAPI.POST("/license/users/:id/generate-reset-code", middleware.GlobalRateLimitMiddleware(20*time.Second, 5), api.GenerateAgentLicenseUserResetCode)

	// 卡密管理
	agentAPI.GET("/cards", api.GetAgentCards)
	agentAPI.GET("/cards/stats", api.GetAgentCardStats)
	agentAPI.POST("/cards", middleware.GlobalRateLimitMiddleware(3*time.Second, 40), api.CreateAgentCard)
	agentAPI.POST("/cards/batch", middleware.GlobalRateLimitMiddleware(20*time.Second, 5), api.BatchCreateAgentCards)
	agentAPI.DELETE("/cards/:id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteAgentCard)
	agentAPI.PUT("/cards/:id/status", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateAgentCardStatus)

	// 产品和订单
	agentAPI.GET("/products", api.GetAgentProducts)
	agentAPI.GET("/products/stats", api.GetAgentProductStats)
	agentAPI.GET("/supply/orders", api.GetAgentSupplyOrders)
	agentAPI.GET("/supply/orders/stats", api.GetAgentSupplyOrderStats)
	agentAPI.POST("/supply/orders", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.CreateAgentSupplyOrder)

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
