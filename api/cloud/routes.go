/******************************************************************************
 *  File: api/cloud/routes.go
 *  Description: Route registration for administrative cloud routes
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

// Package cloud owns registration of administrative cloud routes.
package cloud

import (
	"time"

	"hexlm/api"
	"hexlm/internal/middleware"

	"github.com/gin-gonic/gin"
)

const cloudResourceIDPath = "/:id"

// RegisterAdminRoutes registers the cloud function, variable, link, telemetry, push and data hosting
// endpoints under an authenticated admin route group.
func RegisterAdminRoutes(adminAPI *gin.RouterGroup) {
	cloudFunctions := adminAPI.Group("/cloud/functions")
	{
		cloudFunctions.GET("", api.GetCloudFunctions)
		cloudFunctions.PUT("/account", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.SaveCloudFunctionAccount)
		cloudFunctions.POST("/account/rotate", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.RotateCloudFunctionSecret)
		cloudFunctions.POST("/account/test", middleware.GlobalRateLimitMiddleware(5*time.Second, 10), api.TestCloudFunctionAccount)
		cloudFunctions.POST("", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.CreateCloudFunction)
		cloudFunctions.PUT(cloudResourceIDPath, middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateCloudFunction)
		cloudFunctions.DELETE(cloudResourceIDPath, middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.DeleteCloudFunction)
	}

	// Line cloud variables; user keys are the identities' own and have no console route.
	cloudVars := adminAPI.Group("/cloud/vars")
	{
		cloudVars.GET("", api.GetCloudVars)
		cloudVars.GET("/user-keys", api.GetCloudVarUserKeys)
		cloudVars.POST("", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.CreateCloudVar)
		cloudVars.PUT(cloudResourceIDPath, middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateCloudVar)
		cloudVars.DELETE(cloudResourceIDPath, middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.DeleteCloudVar)
	}

	cloudLinks := adminAPI.Group("/cloud/links")
	{
		cloudLinks.GET("", api.GetCloudLinks)
		cloudLinks.POST("", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.CreateCloudLink)
		cloudLinks.PUT(cloudResourceIDPath, middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateCloudLink)
		cloudLinks.DELETE(cloudResourceIDPath, middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.DeleteCloudLink)
	}

	cloudTelemetry := adminAPI.Group("/cloud/telemetry")
	{
		cloudTelemetry.GET("/summary", api.GetTelemetrySummary)
		cloudTelemetry.GET("/events", api.GetTelemetryEvents)
	}

	// In-client messages: the owner's sends and the texts of the scenes the server writes itself.
	cloudPushes := adminAPI.Group("/cloud/pushes")
	{
		cloudPushes.GET("", api.GetPushSends)
		cloudPushes.GET(cloudResourceIDPath, api.GetPushSend)
		cloudPushes.POST("/preview", middleware.GlobalRateLimitMiddleware(time.Second, 20), api.PreviewPushSend)
		cloudPushes.POST("", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.CreatePushSend)
		cloudPushes.POST("/:id/withdraw", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.WithdrawPushSend)
	}
	sceneTexts := adminAPI.Group("/cloud/scene-texts")
	{
		sceneTexts.GET("", api.GetSceneTexts)
		sceneTexts.PUT("/:scene", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.SaveSceneText)
	}

	// Data hosting: the quota and who keeps what; file contents never reach the console.
	dataHost := adminAPI.Group("/cloud/storage")
	{
		dataHost.GET("", api.GetCloudStorage)
		dataHost.PUT("/quota", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.SaveCloudStorageQuota)
		dataHost.DELETE("/quota", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.DisableCloudStorageQuota)
		dataHost.GET("/users/:id/objects", api.GetCloudStorageObjects)
		dataHost.DELETE("/objects/:id", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.DeleteCloudStorageObject)
	}
}
