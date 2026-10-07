package bootstrap

import (
	"time"

	"hexlm/api"
	"hexlm/internal/middleware"

	"github.com/gin-gonic/gin"
)

// registerOrgRoutes registers the enterprise admin portal under /api/v1/org. Every route works on the
// signed-in account's own organization, so no path names one.
func registerOrgRoutes(r *gin.Engine) {
	org := r.Group("/api/v1/org", middleware.OrgAdminAuthMiddleware())
	enterprise := org.Group("/enterprise")
	{
		enterprise.GET("", api.GetPortalEnterprise)
		enterprise.GET("/credentials", api.GetPortalEnterpriseCredentials)
		enterprise.POST("/credentials/:end_user_id/reset-password", middleware.GlobalRateLimitMiddleware(5*time.Second, 5), api.ResetPortalEnterprisePassword)
		enterprise.GET("/devices", api.GetPortalEnterpriseDevices)
		enterprise.POST("/devices/:chain_id/grant", middleware.GlobalRateLimitMiddleware(2*time.Second, 20), api.GrantPortalEnterpriseDevice)
		enterprise.POST("/devices/:chain_id/ungrant", middleware.GlobalRateLimitMiddleware(2*time.Second, 20), api.UngrantPortalEnterpriseDevice)
		enterprise.DELETE("/devices/:chain_id", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.DropPortalEnterpriseDevice)
		enterprise.GET("/seat-logs", api.GetPortalEnterpriseSeatLogs)
		enterprise.GET("/members", api.GetPortalEnterpriseMembers)
		enterprise.POST("/members/:end_user_id/stop", middleware.GlobalRateLimitMiddleware(2*time.Second, 20), api.StopPortalEnterpriseMember)
		enterprise.POST("/members/:end_user_id/resume", middleware.GlobalRateLimitMiddleware(2*time.Second, 20), api.ResumePortalEnterpriseMember)
		enterprise.GET("/provider", api.GetPortalEnterpriseProvider)
		enterprise.POST("/provider/rotate", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.RotatePortalEnterpriseProviderSecret)
		enterprise.GET("/credentials/:end_user_id/export", middleware.GlobalRateLimitMiddleware(5*time.Second, 10), api.ExportPortalCredential)
		enterprise.GET("/dashboard/usage", api.GetPortalSeatUsage)
		enterprise.GET("/dashboard/seat-trail", api.GetPortalSeatTrail)
		enterprise.GET("/dashboard/device-trail", api.GetPortalDeviceTrail)
		enterprise.GET("/dashboard/admin-trail", api.GetPortalAdminTrail)
		enterprise.GET("/logs", api.GetPortalEnterpriseLogs)
	}
}
