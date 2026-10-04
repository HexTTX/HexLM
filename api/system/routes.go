/******************************************************************************
 *  File: api/system/routes.go
 *  Description: Route registration for administrative system routes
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

// Package system owns registration of administrative system routes.
package system

import (
	"time"

	"hexlm/api"
	"hexlm/internal/middleware"

	"github.com/gin-gonic/gin"
)

const (
	systemAccountIDPath = "/accounts/:id"
	alertChannelIDPath  = "/alert-channels/:id"
	webhookLinePath     = "/webhooks/:appId"
)

// RegisterAdminRoutes registers system status, security, account and config endpoints, and the
// signed-in account's alert channels, under an authenticated admin group.
func RegisterAdminRoutes(adminAPI *gin.RouterGroup) {
	system := adminAPI.Group("/system")
	{
		system.GET("/status", api.GetSystemStatus)
		system.GET("/metrics", api.GetSystemMetrics)
		system.GET("/services", api.GetSystemServices)
		system.GET("/about", api.GetSystemAbout)
		system.GET("/security", api.GetSecurityCenterStatus)
		system.PUT("/security", middleware.GlobalRateLimitMiddleware(5*time.Second, 5), api.UpdateSecurityCenter)
		system.POST("/security/jwt", middleware.GlobalRateLimitMiddleware(10*time.Second, 3), api.ExecuteJWTAction)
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
		system.GET(systemAccountIDPath, api.GetSystemAccount)
		system.PUT(systemAccountIDPath, middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateSystemAccount)
		system.DELETE(systemAccountIDPath, middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteSystemAccount)
		system.POST("/accounts/:id/reset-password", middleware.GlobalRateLimitMiddleware(10*time.Second, 3), api.ResetSystemAccountPassword)
		system.POST("/accounts/:id/force-password-change", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.SetSystemAccountForcePasswordChange)
		system.POST("/accounts/:id/unlock", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.UnlockSystemAccount)
		system.POST("/accounts/:id/send-verification-email", middleware.GlobalRateLimitMiddleware(20*time.Second, 3), api.SendSystemAccountVerificationEmail)
		system.GET("/accounts/:id/sessions", api.GetSystemAccountSessions)
		system.POST("/accounts/:id/sessions/revoke", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.RevokeSystemAccountSessions)
		system.POST("/accounts/:id/sessions/:session_id/revoke", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.RevokeSystemAccountSession)
		system.GET("/configs", api.GetSystemConfigs)
		system.GET("/oauth-apps", api.GetOAuthApps)
		system.PUT("/oauth-apps/:issuer", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.UpdateOAuthApp)
		system.DELETE("/oauth-apps/:issuer", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteOAuthApp)
		system.GET("/sender-configs", api.GetSenderConfigs)
		system.POST("/sender-configs", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.CreateSenderConfig)
		system.GET("/sender-configs/:id", api.GetSenderConfig)
		system.PUT("/sender-configs/:id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.UpdateSenderConfig)
		system.DELETE("/sender-configs/:id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteSenderConfig)
		system.POST("/sender-configs/:id/test", middleware.GlobalRateLimitMiddleware(20*time.Second, 3), api.TestSenderConfig)
		system.GET("/merchant-configs", api.GetMerchantConfigs)
		system.POST("/merchant-configs", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.CreateMerchantConfig)
		system.PUT("/merchant-configs/:id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.UpdateMerchantConfig)
		system.DELETE("/merchant-configs/:id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteMerchantConfig)
		system.POST("/merchant-configs/:id/test", middleware.GlobalRateLimitMiddleware(10*time.Second, 5), api.TestMerchantConfig)
		system.GET("/pay-refs", api.GetPayRefs)
		system.PUT("/pay-refs/:sid", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.SetPayRef)
		system.GET("/code-logs", api.GetCodeSendLogs)
		system.GET("/code-logs/stats", api.GetCodeSendLogStats)
		// Outbound events: one endpoint per line, its test, and the events delivered to it.
		system.GET("/webhooks", api.GetWebhookLines)
		system.PUT(webhookLinePath, middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.SaveWebhookConfig)
		system.DELETE(webhookLinePath, middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteWebhookConfig)
		system.POST("/webhooks/:appId/secret", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.RotateWebhookSecret)
		system.POST("/webhooks/:appId/test", middleware.GlobalRateLimitMiddleware(10*time.Second, 3), api.TestWebhookConfig)
		system.GET("/webhook-deliveries", api.GetWebhookDeliveries)
		system.GET("/webhook-deliveries/:eventId", api.GetWebhookDelivery)
		system.POST("/webhook-deliveries/:eventId/redeliver", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.RedeliverWebhookEvent)
	}

	// Alert channels belong to the signed-in operator account: each account reads and edits only
	// its own channels and their deliveries.
	me := adminAPI.Group("/me")
	{
		me.GET("/alert-channels", api.GetSystemWebhookChannels)
		me.POST("/alert-channels", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.CreateSystemWebhookChannel)
		me.POST("/alert-channels/sort", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.SortSystemWebhookChannels)
		me.GET(alertChannelIDPath, api.GetSystemWebhookChannel)
		me.PUT(alertChannelIDPath, middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.UpdateSystemWebhookChannel)
		me.POST("/alert-channels/:id/test", middleware.GlobalRateLimitMiddleware(10*time.Second, 3), api.TestSystemWebhookChannel)
		me.DELETE(alertChannelIDPath, middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteSystemWebhookChannel)
		me.GET("/alert-deliveries", api.GetSystemWebhookDeliveries)
		me.POST("/alert-deliveries/:id/replay", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.ReplaySystemWebhookDelivery)
		me.DELETE("/alert-deliveries", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteSystemWebhookDeliveries)
	}
}
