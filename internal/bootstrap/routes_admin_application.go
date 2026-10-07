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
		appGroup.PUT("/:id/status", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateAppStatus)
		appGroup.DELETE("/:id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteApp)
		appGroup.GET("/:id/versions", api.GetVersions)
		appGroup.POST("/:id/versions", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.PublishVersion)
		appGroup.POST(adminVersionByIDPath+"/revoke", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.RevokeVersion)
		appGroup.DELETE(adminVersionByIDPath, middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.DeleteVersion)
		appGroup.POST(adminVersionByIDPath+"/manifest/check", middleware.GlobalRateLimitMiddleware(time.Second, 20), api.CheckVersionManifest)
		appGroup.POST(adminVersionByIDPath+"/manifest", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.SubmitVersionManifest)
		appGroup.PUT("/:id/code-sign-key", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.SetCodeSignKey)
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
		lines.GET("/:sid/feat-codes", api.GetLineFeatCodes)
		lines.GET("/:sid/store-links", api.GetStoreLinks)
		lines.POST("/:sid/store-links", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.OpenStoreLink)
		lines.POST("/:sid/store-links/:storeId/rotate", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.RotateStoreLink)
		lines.POST("/:sid/store-links/:storeId/retire", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.RetireStoreLink)
		lines.GET("/:sid/store-notice", api.GetStoreNotice)
		lines.PUT("/:sid/store-notice", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.SaveStoreNotice)
		lines.POST("/:sid/store-notice/image", middleware.RequestBodyLimit(api.MaxStoreNoticeImageBodySize), middleware.GlobalRateLimitMiddleware(5*time.Second, 5), api.UploadStoreNoticeImage)
	}

	// 用户档案
	users := adminAPI.Group("/license/users")
	{
		users.GET("", api.GetEndUsers)
		users.POST("", middleware.GlobalRateLimitMiddleware(6*time.Second, 20), api.CreateEndUser)
		users.POST("/dogs", middleware.GlobalRateLimitMiddleware(6*time.Second, 10), api.EnrollEndUserDogs)
		users.GET("/:id", api.GetEndUser)
		users.GET("/:id/redemptions", api.GetEndUserRedemptions)
		users.GET("/:id/enforcements", api.GetEndUserEnforcements)
		users.GET("/:id/level", api.GetEndUserLevel)
		users.POST("/:id/enforcements/:record_id/release", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.ReleaseEndUserEnforcement)
		users.GET("/:id/devices", api.GetEndUserDevices)
		users.POST("/:id/devices/:chain_id/unbind", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UnbindEndUserDevice)
		users.GET("/:id/export", middleware.GlobalRateLimitMiddleware(5*time.Second, 10), api.ExportEndUser)
		users.POST("/:id/reset-password", middleware.GlobalRateLimitMiddleware(5*time.Second, 5), api.ResetEndUserPassword)
		users.POST("/:id/set-account", middleware.GlobalRateLimitMiddleware(5*time.Second, 5), api.SetEndUserAccount)
		users.POST("/:id/unbind-oauth", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UnbindEndUserOAuth)
		users.POST("/:id/hold", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.HoldEndUser)
		users.POST("/:id/release", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.ReleaseEndUser)
		users.POST("/:id/report-lost-dog", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.ReportEndUserLostDog)
		users.POST("/:id/swap-dog", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.SwapEndUserDog)
		users.DELETE("/:id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.EraseEndUser)
	}

	// 申诉处理：受理、裁决、发送结果（FD 11.10）
	appeals := adminAPI.Group("/license/appeals")
	{
		appeals.GET("", api.GetAppeals)
		appeals.GET("/:code", api.GetAppeal)
		appeals.POST("/:code/accept", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.AcceptAppeal)
		appeals.POST("/:code/resolve", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.ResolveAppeal)
		appeals.POST("/:code/reply", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.ReplyAppeal)
	}

	// 卡密管理：按批次列卡，发试用卡，吊销
	cards := adminAPI.Group("/license/cards")
	{
		cards.GET("", api.GetCardBatches)
		cards.GET("/allowance", api.GetTrialCardAllowance)
		cards.POST("/trial", middleware.GlobalRateLimitMiddleware(10*time.Second, 10), api.IssueTrialCards)
		cards.POST("/lookup", middleware.GlobalRateLimitMiddleware(3*time.Second, 20), api.LookupCard)
		cards.POST("/revoke-code", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.RevokeCardByCode)
		cards.GET("/:id", api.GetCardBatch)
		cards.GET("/:id/cards", api.GetCardBatchCards)
		cards.POST("/:id/revoke", middleware.GlobalRateLimitMiddleware(5*time.Second, 5), api.RevokeCardBatch)
		cards.POST("/:id/cards/:card_id/revoke", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.RevokeBatchCard)
	}

	// Enterprise users: organizations, their shared credentials, machine lists and seat trail
	enterprises := adminAPI.Group("/license/enterprises")
	{
		enterprises.GET("", api.GetEnterprises)
		enterprises.POST("", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.CreateEnterprise)
		enterprises.GET("/:id", api.GetEnterprise)
		enterprises.PUT("/:id", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateEnterprise)
		enterprises.POST("/:id/disable", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.DisableEnterprise)
		enterprises.POST("/:id/enable", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.EnableEnterprise)
		enterprises.DELETE("/:id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteEnterprise)
		enterprises.GET("/:id/credentials", api.GetEnterpriseCredentials)
		enterprises.POST("/:id/accounts", middleware.GlobalRateLimitMiddleware(6*time.Second, 20), api.CreateEnterpriseAccount)
		enterprises.POST("/:id/cards", middleware.GlobalRateLimitMiddleware(6*time.Second, 20), api.CreateEnterpriseCard)
		enterprises.POST("/:id/dogs", middleware.GlobalRateLimitMiddleware(6*time.Second, 10), api.EnrollEnterpriseDogs)
		enterprises.POST("/:id/credentials/:end_user_id/reset-password", middleware.GlobalRateLimitMiddleware(5*time.Second, 5), api.ResetEnterprisePassword)
		enterprises.DELETE("/:id/credentials/:end_user_id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.EraseEnterpriseCredential)
		enterprises.GET("/:id/devices", api.GetEnterpriseDevices)
		enterprises.POST("/:id/devices/:chain_id/grant", middleware.GlobalRateLimitMiddleware(2*time.Second, 20), api.GrantEnterpriseDevice)
		enterprises.POST("/:id/devices/:chain_id/ungrant", middleware.GlobalRateLimitMiddleware(2*time.Second, 20), api.UngrantEnterpriseDevice)
		enterprises.DELETE("/:id/devices/:chain_id", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.DropEnterpriseDevice)
		enterprises.GET("/:id/seat-logs", api.GetEnterpriseSeatLogs)
		enterprises.GET("/:id/members", api.GetEnterpriseMembers)
		enterprises.POST("/:id/members/:end_user_id/stop", middleware.GlobalRateLimitMiddleware(2*time.Second, 20), api.StopEnterpriseMember)
		enterprises.POST("/:id/members/:end_user_id/resume", middleware.GlobalRateLimitMiddleware(2*time.Second, 20), api.ResumeEnterpriseMember)
		enterprises.GET("/:id/provider", api.GetEnterpriseProvider)
		enterprises.PUT("/:id/provider", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.SaveEnterpriseProvider)
		enterprises.POST("/:id/provider/rotate", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.RotateEnterpriseProviderSecret)
		enterprises.GET("/:id/credentials/:end_user_id/export", middleware.GlobalRateLimitMiddleware(5*time.Second, 10), api.ExportEnterpriseCredential)
		enterprises.GET("/:id/dashboard/usage", api.GetEnterpriseSeatUsage)
		enterprises.GET("/:id/dashboard/seat-trail", api.GetEnterpriseSeatTrail)
		enterprises.GET("/:id/dashboard/device-trail", api.GetEnterpriseDeviceTrail)
		enterprises.GET("/:id/dashboard/admin-trail", api.GetEnterpriseAdminTrail)
		enterprises.GET("/:id/admins", api.GetEnterpriseAdmins)
		enterprises.POST("/:id/admins", middleware.GlobalRateLimitMiddleware(6*time.Second, 10), api.CreateEnterpriseAdmin)
		enterprises.POST("/:id/admins/:admin_id/reset-password", middleware.GlobalRateLimitMiddleware(5*time.Second, 5), api.ResetEnterpriseAdminPassword)
		enterprises.POST("/:id/admins/:admin_id/disable", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.DisableEnterpriseAdmin)
		enterprises.POST("/:id/admins/:admin_id/enable", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.EnableEnterpriseAdmin)
		enterprises.DELETE("/:id/admins/:admin_id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteEnterpriseAdmin)
	}
}
