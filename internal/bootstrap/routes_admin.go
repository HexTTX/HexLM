/******************************************************************************
 *  File: internal/bootstrap/routes_admin.go
 *  Description: Startup bootstrap for admin, with helper functions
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
	"hexlm/internal/middleware"
	"time"

	"github.com/gin-gonic/gin"
)

const adminReconciliationCasesPath = "/reconciliation-cases"

// registerAdminRoutes 注册管理后台 /api/v1/* 路由（统一应用管理员认证中间件）
func registerAdminRoutes(r *gin.Engine) {
	adminAPI := r.Group("/api/v1")
	adminAPI.Use(middleware.AdminAuthMiddleware(), middleware.AdminAuthorizationMiddleware())
	adminAPI.GET("/openapi.yaml", api.GetOpenAPIYAML)

	// 应用管理
	appGroup := adminAPI.Group("/apps")
	{
		appGroup.GET("", api.GetApps)
		appGroup.POST("", middleware.GlobalRateLimitMiddleware(1*time.Second, 100), api.CreateApp)
		appGroup.POST("/sort", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.SortApps)
		appGroup.GET("/:id", api.GetAppInfo)
		appGroup.PUT("/:id", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateAppInfo)
		appGroup.PUT("/:id/shop-alias", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateAppShopAlias)
		appGroup.POST("/:id/shop-key/regenerate", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.RegenerateShopKey)
		appGroup.PUT("/:id/status", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateAppStatus)
		appGroup.POST("/:id/regenerate", middleware.GlobalRateLimitMiddleware(10*time.Second, 5), api.RegenerateSecrets)
		appGroup.POST("/:id/secrets", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.GetAppSecrets) // 获取应用密钥（需要验证）
		appGroup.DELETE("/:id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteApp)
		// 应用公告
		appGroup.GET("/:id/announcements", api.GetAppAnnouncements)
		appGroup.GET("/:id/announcements/tasks", api.GetAppAnnouncementTasks)
		// 商城公告（应用级唯一配置，覆盖写）
		appGroup.GET("/:id/shop-announcement", api.GetAppShopAnnouncement)
		appGroup.PUT("/:id/shop-announcement", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateAppShopAnnouncement)
		appGroup.POST("/:id/shop-announcement/qr", middleware.RequestBodyLimit(api.MaxShopAnnouncementQRBodySize), middleware.GlobalRateLimitMiddleware(5*time.Second, 5), api.UploadShopAnnouncementQR)
		// 版本管理
		appGroup.GET("/:id/versions", api.GetVersions)
		appGroup.POST("/:id/versions", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.CreateVersion)
		appGroup.POST("/:id/versions/upload", middleware.RequestBodyLimit(api.MaxVersionUploadBodySize), middleware.GlobalRateLimitMiddleware(20*time.Second, 3), api.UploadVersion)
		appGroup.POST("/versions/sort", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.SortVersions)
		appGroup.GET("/versions/:id", api.GetVersion)
		appGroup.PUT("/versions/:id", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateVersion)
		appGroup.POST("/versions/:id/toggle", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.ToggleVersionStatus)
		appGroup.DELETE("/versions/:id", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.DeleteVersion)
		// 版本文件下载
		adminAPI.GET("/versions/download/:app_id/:filename", api.DownloadVersion)
	}

	// 仪表盘
	dashboard := adminAPI.Group("/dashboard")
	{
		dashboard.GET("/stats", api.GetDashboardStats)
		dashboard.GET("/realtime", api.GetRealtimeStats)
		dashboard.GET("/server-load", api.GetServerLoad)
		dashboard.GET("/trends", api.GetStatsTrends)
		dashboard.GET("/region-distribution", api.GetRegionDistribution)
		dashboard.GET("/user-stats", api.GetUserStats)
		dashboard.GET("/geo-map", api.GetDashboardGeoMap)
		dashboard.GET("/finance-stats", api.GetFinanceStats)
		dashboard.GET("/finance-trends", api.GetFinanceTrends)
	}

	// 授权用户管理
	users := adminAPI.Group("/license/users")
	{
		users.GET("", api.GetLicenseUsers)
		users.GET("/stats", api.GetLicenseUserStats)
		users.GET("/:id", api.GetLicenseUser)
		users.POST("", middleware.GlobalRateLimitMiddleware(6*time.Second, 20), api.CreateLicenseUser)
		users.PUT("/:id", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateLicenseUser)
		users.DELETE("/:id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteLicenseUser)
		users.POST("/batch", middleware.GlobalRateLimitMiddleware(12*time.Second, 10), api.BatchUpdateLicenseUsers)
		users.POST("/:id/unbind", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.UnbindDevice)
		// 管理员密码重置
		users.POST("/:id/reset-password", middleware.GlobalRateLimitMiddleware(5*time.Second, 5), api.AdminResetPassword)
		users.POST("/:id/generate-reset-code", middleware.GlobalRateLimitMiddleware(20*time.Second, 5), api.GenerateResetCode)
		// 用户管理扩展
		users.POST("/:id/freeze", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.FreezeUser)
		users.POST("/:id/unfreeze", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UnfreezeUser)
		users.POST("/:id/add-unbind-quota", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.AddUnbindQuota)
	}

	// 卡密管理
	cards := adminAPI.Group("/license/cards")
	{
		cards.GET("", api.GetCards)
		cards.GET("/stats", api.GetCardStats)
		cards.POST("", middleware.GlobalRateLimitMiddleware(3*time.Second, 40), api.CreateCard)
		cards.POST("/generate", middleware.GlobalRateLimitMiddleware(20*time.Second, 5), api.GenerateCards)
		cards.POST("/batch", middleware.GlobalRateLimitMiddleware(12*time.Second, 10), api.BatchUpdateCards)
		cards.GET("/export", api.ExportCards)
		cards.POST("/:id/reveal", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.RevealShopCardCode)
		cards.PUT("/:id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.UpdateCard)
		cards.DELETE("/:id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteCard)
		cards.POST("/batch-delete", middleware.GlobalRateLimitMiddleware(12*time.Second, 10), api.BatchDeleteCards)
		cards.POST("/batch-delete-by-batch", middleware.GlobalRateLimitMiddleware(12*time.Second, 10), api.BatchDeleteByBatch)
	}

	// 商品管理
	products := adminAPI.Group("/market/products")
	{
		products.GET("", api.GetProducts)
		products.GET("/stats", api.GetProductStats)
		products.GET("/:id", api.GetProduct)
		products.POST("", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.CreateProduct)
		products.PUT("/:id", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateProduct)
		products.PUT("/:id/status", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateProductStatus)
		products.DELETE("/:id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteProduct)
	}

	// 订单管理
	orders := adminAPI.Group("/market/orders")
	{
		orders.GET("", api.GetOrders)
		orders.GET("/stats", api.GetOrderStats)
		orders.GET("/:id", api.GetOrder)
		orders.POST("", middleware.GlobalRateLimitMiddleware(6*time.Second, 20), api.CreateOrder)
		orders.PUT("/:id/status", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateOrderStatus)
		orders.POST("/:id/refund", middleware.GlobalRateLimitMiddleware(5*time.Second, 5), api.RequestOrderRefund)
		orders.POST("/:id/refund/reconcile", middleware.GlobalRateLimitMiddleware(5*time.Second, 5), api.ReconcileOrderRefund)
		orders.POST("/:id/receipt/reconcile", middleware.GlobalRateLimitMiddleware(5*time.Second, 5), api.ReconcileShopOrderReceipt)
		orders.PUT("/:id/remark", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateOrderRemark)
		orders.POST("/:id/deliver", middleware.GlobalRateLimitMiddleware(5*time.Second, 5), api.DeliverOrder)
		orders.POST("/:id/notifications/resend", middleware.GlobalRateLimitMiddleware(5*time.Second, 5), api.ResendShopOrderNotification)
		orders.DELETE("/:id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteOrder)
	}

	// 代理商管理
	agents := adminAPI.Group("/agents")
	{
		agents.GET("", api.GetAgents)
		agents.GET("/stats", api.GetAgentStats)
		agents.GET("/ledger", api.GetAgentLedger)
		agents.GET("/:id", api.GetAgent)
		agents.POST("", middleware.GlobalRateLimitMiddleware(12*time.Second, 10), api.CreateAgent)
		agents.PUT("/:id", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateAgent)
		agents.PUT("/:id/status", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateAgentStatus)
		agents.POST("/:id/recharge", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.RechargeAgent)
		agents.DELETE("/:id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteAgent)

		// 供货订单管理
		supply := agents.Group("/supply")
		{
			supply.GET("", api.GetSupplyOrders)
			supply.GET("/stats", api.GetSupplyOrderStats)
			supply.GET("/:id", api.GetSupplyOrder)
			supply.POST("", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.CreateSupplyOrder)
			supply.POST("/:id/process", middleware.GlobalRateLimitMiddleware(10*time.Second, 5), api.ProcessSupplyOrder)
			supply.POST("/:id/snapshot", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.RepairSupplyOrderSnapshot)
			supply.POST("/:id/cancel", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.CancelSupplyOrder)
			supply.POST("/:id/retry", middleware.GlobalRateLimitMiddleware(5*time.Second, 5), api.RetrySupplyOrder)
			supply.DELETE("/:id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteSupplyOrder)
		}

		// 代理商审计
		audit := agents.Group("/audit")
		{
			audit.GET("", api.GetAgentAuditRecords)
			audit.GET("/stats", api.GetAgentAuditStats)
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
		// 公告任务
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
		sessions.GET("/stats", api.GetSessionStats)
		sessions.POST("/:id/kick", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.KickSession)
		sessions.POST("/kick-user", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.KickUserSessions)
		sessions.POST("/clean", middleware.GlobalRateLimitMiddleware(10*time.Second, 5), api.CleanOfflineSessions)
	}

	// 操作日志
	operationLogs := adminAPI.Group("/logs/operation")
	{
		operationLogs.GET("", api.GetOperationLogs)
	}

	// 客户端错误日志
	scriptErrorLogs := adminAPI.Group("/logs/script-errors")
	{
		scriptErrorLogs.GET("", api.GetScriptErrorLogs)
		scriptErrorLogs.GET("/stats", api.GetScriptErrorLogStats)
	}

	// 激活日志
	activationLogs := adminAPI.Group("/logs/activation")
	{
		activationLogs.GET("", api.GetActivationLogs)
		activationLogs.GET("/stats", api.GetActivationLogStats)
	}

	// 余额明细
	balanceLogs := adminAPI.Group("/logs/balance")
	{
		balanceLogs.GET("", api.GetBalanceLogs)
		balanceLogs.GET("/stats", api.GetBalanceLogStats)
	}

	// 解绑记录
	unbindLogs := adminAPI.Group("/logs/unbind")
	{
		unbindLogs.GET("", api.GetUnbindLogs)
		unbindLogs.GET("/stats", api.GetUnbindLogStats)
		unbindLogs.PUT("/:id/approve", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.ApproveUnbindLog)
		unbindLogs.PUT("/:id/reject", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.RejectUnbindLog)
	}

	// 补偿记录
	compensations := adminAPI.Group("/compensations")
	{
		compensations.GET("", api.GetCompensationRecords)
		compensations.GET("/stats", api.GetCompensationStats)
		compensations.POST("", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.CreateCompensation)
		compensations.PUT("/:id/approve", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.ApproveCompensation)
		compensations.PUT("/:id/reject", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.RejectCompensation)
	}

	// 销售流水
	sales := adminAPI.Group("/sales")
	{
		sales.GET("", api.GetSalesRecords)
		sales.GET("/stats", api.GetSalesStats)
	}

	// 支付渠道
	paymentChannels := adminAPI.Group("/payment/channels")
	{
		paymentChannels.GET("", api.GetPaymentChannels)
		paymentChannels.GET(adminReconciliationCasesPath, api.GetPaymentChannelReconciliationCases)
		paymentChannels.POST("/reconciliation-cases/resolve", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.ResolvePaymentChannelReconciliationCase)
		paymentChannels.GET("/:id", api.GetPaymentChannel)
		paymentChannels.POST("", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.CreatePaymentChannel)
		paymentChannels.PUT("/:id", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdatePaymentChannel)
		paymentChannels.DELETE("/:id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeletePaymentChannel)
		paymentChannels.POST("/sort", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.SortPaymentChannels)
		paymentChannels.POST("/:id/test", middleware.GlobalRateLimitMiddleware(10*time.Second, 5), api.TestPaymentChannel)
		paymentChannels.GET("/:id/certs", api.GetPaymentChannelCertStatus)
		paymentChannels.POST("/:id/certs/refresh", middleware.GlobalRateLimitMiddleware(30*time.Second, 2), api.RefreshPaymentChannelCert)
		paymentChannels.GET("/:id/health", api.CheckChannelHealth)
	}

	// 渠道健康检查（管理端主动刷新）
	adminAPI.POST("/payment/channels/health-check", middleware.GlobalRateLimitMiddleware(20*time.Second, 2), api.CheckAllChannelsHealth)

	// 促销活动
	promotions := adminAPI.Group("/promotions")
	{
		promotions.GET("", api.GetPromotions)
		promotions.GET("/stats", api.GetPromotionStats)
		promotions.GET("/:id", api.GetPromotion)
		promotions.POST("", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.CreatePromotion)
		promotions.PUT("/:id", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdatePromotion)
		promotions.PUT("/:id/status", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdatePromotionStatus)
		promotions.DELETE("/:id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeletePromotion)
	}

	// 云配置
	cloudConfigs := adminAPI.Group("/cloud/configs")
	{
		cloudConfigs.GET("", api.GetCloudConfigs)
		cloudConfigs.GET("/stats", api.GetCloudConfigStats)
		cloudConfigs.GET(adminReconciliationCasesPath, api.GetCloudConfigKeyReconciliationCases)
		cloudConfigs.POST("/reconciliation-cases/resolve", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.ResolveCloudConfigKeyReconciliationCase)
		cloudConfigs.GET("/:id", api.GetCloudConfig)
		cloudConfigs.POST("", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.CreateCloudConfig)
		cloudConfigs.PUT("/:id", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateCloudConfig)
		cloudConfigs.DELETE("/:id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteCloudConfig)
	}

	// 云函数
	cloudFunctions := adminAPI.Group("/cloud/functions")
	{
		cloudFunctions.GET("", api.GetCloudFunctions)
		cloudFunctions.GET("/stats", api.GetCloudFunctionStats)
		cloudFunctions.GET(adminReconciliationCasesPath, api.GetCloudFunctionTriggerReconciliationCases)
		cloudFunctions.POST("", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.CreateCloudFunction)
		cloudFunctions.PUT("/:id", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateCloudFunction)
		cloudFunctions.PUT("/:id/status", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateCloudFunctionStatus)
		cloudFunctions.POST("/:id/run", middleware.GlobalRateLimitMiddleware(5*time.Second, 10), api.RunCloudFunction)
		cloudFunctions.DELETE("/:id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteCloudFunction)
	}

	// 云推送
	cloudPushes := adminAPI.Group("/cloud/pushes")
	{
		cloudPushes.GET("", api.GetCloudPushes)
		cloudPushes.GET("/stats", api.GetCloudPushStats)
		cloudPushes.POST("", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.CreateCloudPush)
		cloudPushes.POST("/:id/send", middleware.GlobalRateLimitMiddleware(10*time.Second, 5), api.SendCloudPush)
		cloudPushes.POST("/:id/cancel", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.CancelCloudPush)
		cloudPushes.POST("/:id/retry", middleware.GlobalRateLimitMiddleware(5*time.Second, 5), api.RetryCloudPush)
		cloudPushes.DELETE("/:id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteCloudPush)
	}

	// 云存储
	cloudStorage := adminAPI.Group("/cloud/storage")
	{
		cloudStorage.GET("", api.GetCloudStorageFiles)
		cloudStorage.GET("/stats", api.GetCloudStorageStats)
		cloudStorage.PUT("/:id", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateCloudStorage)
		cloudStorage.POST("/sync", middleware.GlobalRateLimitMiddleware(10*time.Second, 5), api.SyncCloudStorage)
		cloudStorage.DELETE("/:id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteCloudStorageFile)
	}

	// 系统状态
	system := adminAPI.Group("/system")
	{
		system.GET("/status", api.GetSystemStatus)     // 兼容旧接口
		system.GET("/metrics", api.GetSystemMetrics)   // 高频：CPU/内存/磁盘（建议 3s）
		system.GET("/services", api.GetSystemServices) // 低频：服务状态/延迟（建议 10s）
		system.GET("/about", api.GetSystemAbout)
		system.GET("/security", api.GetSecurityCenterStatus)
		system.PUT("/security", middleware.GlobalRateLimitMiddleware(5*time.Second, 5), api.UpdateSecurityCenter)
		system.POST("/security/jwt", middleware.GlobalRateLimitMiddleware(10*time.Second, 3), api.ExecuteJWTAction)
		system.POST("/security/app-keys/reencrypt", middleware.GlobalRateLimitMiddleware(30*time.Second, 2), api.ExecuteAppKeyReencryption)
		system.GET("/changelog", api.GetSystemChangelog)
		system.POST("/changelog", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.CreateChangelog)
		system.DELETE("/changelog/:id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteChangelog)
		system.GET("/debug", api.GetSystemDebug)
		system.GET("/debug-mode", api.GetDebugMode)
		system.GET("/accounts", api.GetSystemAccounts)
		system.POST("/accounts", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.CreateSystemAccount)
		system.GET("/accounts/:id/audit", api.GetSystemAccountAuditLogs)
		system.GET("/accounts/:id/mcp-tokens", api.GetSystemAccountMCPTokens)
		system.POST("/accounts/:id/mcp-tokens", middleware.GlobalRateLimitMiddleware(5*time.Second, 5), api.CreateSystemAccountMCPToken)
		system.DELETE("/accounts/:id/mcp-tokens/:token_id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.RevokeSystemAccountMCPToken)
		system.GET("/accounts/:id", api.GetSystemAccount)
		system.PUT("/accounts/:id", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateSystemAccount)
		system.DELETE("/accounts/:id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteSystemAccount)
		system.POST("/accounts/:id/reset-password", middleware.GlobalRateLimitMiddleware(10*time.Second, 3), api.ResetSystemAccountPassword)
		system.POST("/accounts/:id/force-password-change", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.SetSystemAccountForcePasswordChange)
		system.POST("/accounts/:id/unlock", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.UnlockSystemAccount)
		system.POST("/accounts/:id/send-verification-email", middleware.GlobalRateLimitMiddleware(20*time.Second, 3), api.SendSystemAccountVerificationEmail)
		system.GET("/accounts/:id/sessions", api.GetSystemAccountSessions)
		system.POST("/accounts/:id/sessions/revoke", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.RevokeSystemAccountSessions)
		system.POST("/accounts/:id/sessions/:session_id/revoke", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.RevokeSystemAccountSession)
		// 系统配置（邮箱/短信）
		system.GET("/configs", api.GetSystemConfigs)
		system.PUT("/configs/:category", middleware.GlobalRateLimitMiddleware(5*time.Second, 5), api.UpdateSystemConfigs)
		system.POST("/configs/test-email", middleware.GlobalRateLimitMiddleware(20*time.Second, 3), api.TestEmail)
		system.POST("/configs/test-sms", middleware.GlobalRateLimitMiddleware(20*time.Second, 3), api.TestSMS)
		// 系统网络钩子
		system.GET("/webhooks", api.GetSystemWebhookChannels)
		system.POST("/webhooks", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.CreateSystemWebhookChannel)
		system.POST("/webhooks/sort", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.SortSystemWebhookChannels)
		system.GET("/webhooks/:id", api.GetSystemWebhookChannel)
		system.PUT("/webhooks/:id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.UpdateSystemWebhookChannel)
		system.POST("/webhooks/:id/test", middleware.GlobalRateLimitMiddleware(10*time.Second, 3), api.TestSystemWebhookChannel)
		system.DELETE("/webhooks/:id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteSystemWebhookChannel)
		system.GET("/webhook-deliveries", api.GetSystemWebhookDeliveries)
		system.POST("/webhook-deliveries/:id/replay", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.ReplaySystemWebhookDelivery)
		system.DELETE("/webhook-deliveries", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteSystemWebhookDeliveries)
		// 状态码映射
		system.GET("/error-code-mappings", api.GetErrorCodeMappings)
		system.POST("/error-code-mappings", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.SaveErrorCodeMapping)
		system.POST("/error-code-mappings/batch", middleware.GlobalRateLimitMiddleware(5*time.Second, 5), api.BatchSaveErrorCodeMappings)
		system.POST("/error-code-mappings/generate", middleware.GlobalRateLimitMiddleware(10*time.Second, 3), api.GenerateRandomMappings)
		system.DELETE("/error-code-mappings", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteErrorCodeMapping)
	}
}
