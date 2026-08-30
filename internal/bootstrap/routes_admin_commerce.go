/******************************************************************************
 *  File: internal/bootstrap/routes_admin_commerce.go
 *  Description: Route registration for administrative commerce routes (products, orders, payments, promotions)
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

const (
	adminReconciliationCasesPath = "/reconciliation-cases"
	adminCommerceStatsPath       = "/stats"
	adminCommerceStatusPath      = "/:id/status"
)

func registerAdminCommerceRoutes(adminAPI *gin.RouterGroup) {
	// 商品管理
	products := adminAPI.Group("/market/products")
	{
		products.GET("", api.GetProducts)
		products.GET(adminCommerceStatsPath, api.GetProductStats)
		products.GET("/:id", api.GetProduct)
		products.POST("", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.CreateProduct)
		products.PUT("/:id", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateProduct)
		products.PUT(adminCommerceStatusPath, middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateProductStatus)
		products.DELETE("/:id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteProduct)
	}

	// 订单管理
	orders := adminAPI.Group("/market/orders")
	{
		orders.GET("", api.GetOrders)
		orders.GET(adminCommerceStatsPath, api.GetOrderStats)
		orders.GET("/:id", api.GetOrder)
		orders.POST("", middleware.GlobalRateLimitMiddleware(6*time.Second, 20), api.CreateOrder)
		orders.PUT("/:id/status", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateOrderStatus)
		orders.POST("/:id/refund", middleware.GlobalRateLimitMiddleware(5*time.Second, 5), api.RequestOrderRefund)
		orders.POST("/:id/refund/reconcile", middleware.GlobalRateLimitMiddleware(5*time.Second, 5), api.ReconcileOrderRefund)
		orders.POST("/:id/receipt/reconcile", middleware.GlobalRateLimitMiddleware(5*time.Second, 5), api.ReconcileShopOrderReceipt)
		orders.PUT("/:id/remark", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateOrderRemark)
		orders.POST("/:id/deliver", middleware.GlobalRateLimitMiddleware(5*time.Second, 5), api.DeliverOrder)
		orders.POST("/:id/notifications/resend", middleware.GlobalRateLimitMiddleware(5*time.Second, 5), api.ResendShopOrderNotification)
		orders.DELETE("/:id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeleteOrder)
	}

	// 支付渠道
	paymentChannels := adminAPI.Group("/payment/channels")
	{
		paymentChannels.GET("", api.GetPaymentChannels)
		paymentChannels.GET(adminReconciliationCasesPath, api.GetPaymentChannelReconciliationCases)
		paymentChannels.POST("/reconciliation-cases/resolve", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.ResolvePaymentChannelReconciliationCase)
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

	// 促销活动
	promotions := adminAPI.Group("/promotions")
	{
		promotions.GET("", api.GetPromotions)
		promotions.GET(adminCommerceStatsPath, api.GetPromotionStats)
		promotions.GET("/:id", api.GetPromotion)
		promotions.POST("", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.CreatePromotion)
		promotions.PUT("/:id", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdatePromotion)
		promotions.PUT(adminCommerceStatusPath, middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdatePromotionStatus)
		promotions.DELETE("/:id", middleware.GlobalRateLimitMiddleware(3*time.Second, 10), api.DeletePromotion)
	}
}
