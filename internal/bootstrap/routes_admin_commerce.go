package bootstrap

import (
	"hexlm/api"
	"hexlm/internal/middleware"
	"time"

	"github.com/gin-gonic/gin"
)

// registerAdminCommerceRoutes registers the commerce routes of the console: the price list and the
// tier feature bundles. Merchant configs live with the other owner credentials under /system.
func registerAdminCommerceRoutes(adminAPI *gin.RouterGroup) {
	prices := adminAPI.Group("/market/prices")
	{
		prices.GET("", api.GetPrices)
		prices.POST("", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.CreatePrice)
		prices.PUT("/:id", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdatePrice)
		prices.DELETE("/:id", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.DeletePrice)
	}

	tierFeatures := adminAPI.Group("/market/tier-features")
	{
		tierFeatures.GET("", api.GetTierFeatures)
		tierFeatures.PUT("", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateTierFeatures)
	}
}
