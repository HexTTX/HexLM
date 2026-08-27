// Package cloud owns registration of administrative cloud routes.
package cloud

import (
	"time"

	"hexlm/api"
	"hexlm/internal/middleware"

	"github.com/gin-gonic/gin"
)

// RegisterAdminRoutes registers cloud configuration, function, push, and
// storage endpoints under an authenticated admin route group.
func RegisterAdminRoutes(adminAPI *gin.RouterGroup) {
	cloudConfigs := adminAPI.Group("/cloud/configs")
	{
		cloudConfigs.GET("", api.GetCloudConfigs)
		cloudConfigs.GET("/stats", api.GetCloudConfigStats)
		cloudConfigs.GET("/reconciliation-cases", api.GetCloudConfigKeyReconciliationCases)
		cloudConfigs.POST("/reconciliation-cases/resolve", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.ResolveCloudConfigKeyReconciliationCase)
		cloudConfigs.GET("/:id", api.GetCloudConfig)
		cloudConfigs.POST("", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.CreateCloudConfig)
		cloudConfigs.PUT("/:id", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateCloudConfig)
		cloudConfigs.DELETE("/:id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteCloudConfig)
	}

	cloudFunctions := adminAPI.Group("/cloud/functions")
	{
		cloudFunctions.GET("", api.GetCloudFunctions)
		cloudFunctions.GET("/stats", api.GetCloudFunctionStats)
		cloudFunctions.GET("/reconciliation-cases", api.GetCloudFunctionTriggerReconciliationCases)
		cloudFunctions.POST("", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.CreateCloudFunction)
		cloudFunctions.PUT("/:id", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateCloudFunction)
		cloudFunctions.PUT("/:id/status", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateCloudFunctionStatus)
		cloudFunctions.POST("/:id/run", middleware.GlobalRateLimitMiddleware(5*time.Second, 10), api.RunCloudFunction)
		cloudFunctions.DELETE("/:id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteCloudFunction)
	}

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

	cloudStorage := adminAPI.Group("/cloud/storage")
	{
		cloudStorage.GET("", api.GetCloudStorageFiles)
		cloudStorage.GET("/stats", api.GetCloudStorageStats)
		cloudStorage.PUT("/:id", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateCloudStorage)
		cloudStorage.POST("/sync", middleware.GlobalRateLimitMiddleware(10*time.Second, 5), api.SyncCloudStorage)
		cloudStorage.DELETE("/:id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteCloudStorageFile)
	}
}
