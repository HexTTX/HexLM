/******************************************************************************
 *  File: internal/bootstrap/routes_admin_application.go
 *  Description: Route registration for administrative application routes (app versions)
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

const adminVersionByIDPath = "/versions/:id"

func registerAdminApplicationRoutes(adminAPI *gin.RouterGroup) {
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
		appGroup.POST("/:id/secrets", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.GetAppSecrets)
		appGroup.DELETE("/:id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteApp)
		appGroup.GET("/:id/announcements", api.GetAppAnnouncements)
		appGroup.GET("/:id/announcements/tasks", api.GetAppAnnouncementTasks)
		appGroup.GET("/:id/shop-announcement", api.GetAppShopAnnouncement)
		appGroup.PUT("/:id/shop-announcement", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateAppShopAnnouncement)
		appGroup.POST("/:id/shop-announcement/qr", middleware.RequestBodyLimit(api.MaxShopAnnouncementQRBodySize), middleware.GlobalRateLimitMiddleware(5*time.Second, 5), api.UploadShopAnnouncementQR)
		appGroup.GET("/:id/versions", api.GetVersions)
		appGroup.POST("/:id/versions", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.CreateVersion)
		appGroup.POST("/:id/versions/upload", middleware.RequestBodyLimit(api.MaxVersionUploadBodySize), middleware.GlobalRateLimitMiddleware(20*time.Second, 3), api.UploadVersion)
		appGroup.POST("/versions/sort", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.SortVersions)
		appGroup.GET(adminVersionByIDPath, api.GetVersion)
		appGroup.PUT(adminVersionByIDPath, middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateVersion)
		appGroup.POST(adminVersionByIDPath+"/toggle", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.ToggleVersionStatus)
		appGroup.DELETE(adminVersionByIDPath, middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.DeleteVersion)
		adminAPI.GET("/versions/download/:app_id/:filename", api.DownloadVersion)
	}

	// Software line device and session settings (stored only; not yet enforced by the client protocol).
	lines := adminAPI.Group("/lines")
	{
		lines.GET("/:sid", api.GetLineDeviceSession)
		lines.PATCH("/:sid", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateLineDeviceSession)
		lines.GET("/:sid/signup", api.GetLineSignupPolicy)
		lines.PUT("/:sid/signup", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateLineSignupPolicy)
		lines.GET("/:sid/store", api.GetLineStorePolicy)
		lines.PUT("/:sid/store", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateLineStorePolicy)
		lines.GET("/:sid/level", api.GetLineLevelPolicy)
		lines.PUT("/:sid/level", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateLineLevelPolicy)
		lines.GET("/:sid/editions", api.GetLineEditions)
		lines.PUT("/:sid/editions", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateLineEditions)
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
		users.POST("/:id/reset-password", middleware.GlobalRateLimitMiddleware(5*time.Second, 5), api.AdminResetPassword)
		users.POST("/:id/generate-reset-code", middleware.GlobalRateLimitMiddleware(20*time.Second, 5), api.GenerateResetCode)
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
}
