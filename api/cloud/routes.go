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

const (
	cloudStatsPath      = "/stats"
	cloudResourceIDPath = "/:id"
)

// RegisterAdminRoutes registers cloud configuration, function, push, and
// storage endpoints under an authenticated admin route group.
func RegisterAdminRoutes(adminAPI *gin.RouterGroup) {
	cloudConfigs := adminAPI.Group("/cloud/configs")
	{
		cloudConfigs.GET("", api.GetCloudConfigs)
		cloudConfigs.GET(cloudStatsPath, api.GetCloudConfigStats)
		cloudConfigs.GET("/reconciliation-cases", api.GetCloudConfigKeyReconciliationCases)
		cloudConfigs.POST("/reconciliation-cases/resolve", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.ResolveCloudConfigKeyReconciliationCase)
		cloudConfigs.GET(cloudResourceIDPath, api.GetCloudConfig)
		cloudConfigs.POST("", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.CreateCloudConfig)
		cloudConfigs.PUT(cloudResourceIDPath, middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateCloudConfig)
		cloudConfigs.DELETE(cloudResourceIDPath, middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteCloudConfig)
	}

	cloudFunctions := adminAPI.Group("/cloud/functions")
	{
		cloudFunctions.GET("", api.GetCloudFunctions)
		cloudFunctions.GET(cloudStatsPath, api.GetCloudFunctionStats)
		cloudFunctions.GET("/reconciliation-cases", api.GetCloudFunctionTriggerReconciliationCases)
		cloudFunctions.POST("", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.CreateCloudFunction)
		cloudFunctions.PUT(cloudResourceIDPath, middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateCloudFunction)
		cloudFunctions.PUT("/:id/status", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateCloudFunctionStatus)
		cloudFunctions.POST("/:id/run", middleware.GlobalRateLimitMiddleware(5*time.Second, 10), api.RunCloudFunction)
		cloudFunctions.DELETE(cloudResourceIDPath, middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteCloudFunction)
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

	cloudStorage := adminAPI.Group("/cloud/storage")
	{
		cloudStorage.GET("", api.GetCloudStorageFiles)
		cloudStorage.GET(cloudStatsPath, api.GetCloudStorageStats)
		cloudStorage.PUT(cloudResourceIDPath, middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateCloudStorage)
		cloudStorage.POST("/sync", middleware.GlobalRateLimitMiddleware(10*time.Second, 5), api.SyncCloudStorage)
		cloudStorage.DELETE(cloudResourceIDPath, middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteCloudStorageFile)
	}
}
