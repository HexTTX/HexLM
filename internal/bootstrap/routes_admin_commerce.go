package bootstrap

import (
	"hexlm/api"
	"hexlm/internal/middleware"
	"time"

	"github.com/gin-gonic/gin"
)

// registerAdminCommerceRoutes registers the commerce routes of the console: the price list, the
// tier feature bundles and the payment channels, which stay until merchant configurations
// replace them.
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

	paymentChannels := adminAPI.Group("/payment/channels")
	{
		paymentChannels.GET("", api.GetPaymentChannels)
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
	adminAPI.POST("/payment/channels/health-check", middleware.GlobalRateLimitMiddleware(20*time.Second, 2), api.CheckAllChannelsHealth)
}
