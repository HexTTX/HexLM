package bootstrap

import (
	"hexlm/api"
	"hexlm/internal/middleware"
	"time"

	"github.com/gin-gonic/gin"
)

// registerAdminCommerceRoutes registers the commerce routes of the console: the price list, the
// tier feature bundles, the refund asks, the orders with the console's own, the payment cases
// with reconciliation progress and the sales ledger.
// Merchant configs live with the other owner credentials under /system.
func registerAdminCommerceRoutes(adminAPI *gin.RouterGroup) {
	prices := adminAPI.Group("/market/prices")
	{
		prices.GET("", api.GetPrices)
		prices.POST("", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.CreatePrice)
		prices.PUT("/:id", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdatePrice)
		prices.DELETE("/:id", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.DeletePrice)
	}

	// Coupons and limited-time sales of a line (FD 三十六).
	coupons := adminAPI.Group("/market/coupons")
	{
		coupons.GET("", api.GetCoupons)
		coupons.POST("", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.CreateCoupon)
		coupons.PUT("/:id", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateCoupon)
		coupons.POST("/:id/pause", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.PauseCoupon)
		coupons.POST("/:id/resume", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.ResumeCoupon)
		coupons.DELETE("/:id", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.DeleteCoupon)
	}
	sales := adminAPI.Group("/market/sales")
	{
		sales.GET("", api.GetSales)
		sales.POST("", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.CreateSale)
		sales.PUT("/:id", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateSale)
		sales.POST("/:id/end", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.EndSale)
		sales.DELETE("/:id", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.DeleteSale)
	}

	tierFeatures := adminAPI.Group("/market/tier-features")
	{
		tierFeatures.GET("", api.GetTierFeatures)
		tierFeatures.PUT("", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.UpdateTierFeatures)
	}

	// Every refund step that moves money is confirmed with the order number.
	refunds := adminAPI.Group("/market/refunds")
	{
		refunds.GET("", api.GetRefunds)
		refunds.GET("/orders", api.GetRefundOrders)
		refunds.GET("/:id", api.GetRefund)
		refunds.POST("", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.StartRefund)
		refunds.POST("/recorded", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.RecordRefund)
		refunds.POST("/:id/approve", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.ApproveRefund)
		refunds.POST("/:id/reject", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.RejectRefund)
		refunds.POST("/:id/retry", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.RetryRefund)
		refunds.POST("/:id/mark-refunded", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.MarkRefundRefunded)
		refunds.POST("/:id/decline", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.DeclineRefund)
	}

	// Booking an offline payment hands out what the order sold, so it is confirmed with the order
	// number like a refund.
	orders := adminAPI.Group("/market/orders")
	{
		orders.GET("", api.GetOrders)
		orders.GET("/items", api.GetOrderItems)
		orders.GET("/buyers", api.GetOrderBuyers)
		orders.GET("/:id", api.GetOrder)
		orders.POST("", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.CreateOrder)
		orders.POST("/:id/mark-paid", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.MarkOrderPaid)
		orders.POST("/:id/void", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.VoidOrder)
	}

	ledger := adminAPI.Group("/ledger")
	{
		ledger.GET("/pay-cases", api.GetPayCases)
		ledger.POST("/pay-cases/:id/resolve", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.ResolvePayCase)
		ledger.GET("/recon-runs", api.GetReconProgress)
		ledger.GET("/sales", api.GetSalesLedger)
		ledger.GET("/sales/merchants", api.GetSalesLedgerMerchants)
		ledger.GET("/sales/export", middleware.GlobalRateLimitMiddleware(2*time.Second, 10), api.ExportSalesLedger)
		ledger.GET("/revenue", api.GetRevenueBreak)
	}
}
