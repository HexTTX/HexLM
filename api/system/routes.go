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
	systemAccountIDPath         = "/accounts/:id"
	systemWebhookIDPath         = "/webhooks/:id"
	systemErrorCodeMappingsPath = "/error-code-mappings"
)

// RegisterAdminRoutes registers system status, security, account, config,
// webhook, and error-code endpoints under an authenticated admin group.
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
		system.GET("/webhooks", api.GetSystemWebhookChannels)
		system.POST("/webhooks", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.CreateSystemWebhookChannel)
		system.POST("/webhooks/sort", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.SortSystemWebhookChannels)
		system.GET(systemWebhookIDPath, api.GetSystemWebhookChannel)
		system.PUT(systemWebhookIDPath, middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.UpdateSystemWebhookChannel)
		system.POST("/webhooks/:id/test", middleware.GlobalRateLimitMiddleware(10*time.Second, 3), api.TestSystemWebhookChannel)
		system.DELETE(systemWebhookIDPath, middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteSystemWebhookChannel)
		system.GET("/webhook-deliveries", api.GetSystemWebhookDeliveries)
		system.POST("/webhook-deliveries/:id/replay", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.ReplaySystemWebhookDelivery)
		system.DELETE("/webhook-deliveries", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteSystemWebhookDeliveries)
		system.GET(systemErrorCodeMappingsPath, api.GetErrorCodeMappings)
		system.POST(systemErrorCodeMappingsPath, middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.SaveErrorCodeMapping)
		system.POST("/error-code-mappings/batch", middleware.GlobalRateLimitMiddleware(5*time.Second, 5), api.BatchSaveErrorCodeMappings)
		system.POST("/error-code-mappings/generate", middleware.GlobalRateLimitMiddleware(10*time.Second, 3), api.GenerateRandomMappings)
		system.DELETE(systemErrorCodeMappingsPath, middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteErrorCodeMapping)
	}
}
