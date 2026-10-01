package bootstrap

import (
	"hexlm/api"
	"hexlm/internal/middleware"
	"time"

	"github.com/gin-gonic/gin"
)

// registerAdminCommerceRoutes registers the commerce routes of the console. The old products,
// orders and promotions are gone; payment channels stay until merchant configurations replace
// them.
func registerAdminCommerceRoutes(adminAPI *gin.RouterGroup) {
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
