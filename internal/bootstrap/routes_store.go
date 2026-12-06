package bootstrap

import (
	"errors"
	"net/http"
	"time"

	"hexlm/api"
	"hexlm/database/core"
	"hexlm/internal/kit"
	"hexlm/internal/middleware"
	"hexlm/internal/services"
	"hexlm/internal/storeguard"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// frontendIndexHTML reads the console page that also renders the store; registering the frontend
// sets it, and it stays nil when no frontend is served.
var frontendIndexHTML func() ([]byte, error)

// registerStorePages answers the buyer side: the store and order addresses before their pages
// load, the way back from a mobile payment, and the store's own API. A retired StoreID moves
// permanently to its owner's current link, which only the server can say with a real 301; an
// unknown store or order gets the page with a 404.
func registerStorePages(r *gin.Engine) {
	// Buyers get their own bucket per address, so opening store pages never uses up the console's
	// write limits on a shared network, and a request that is turned away gets a real 429 in the
	// store's error shape. The bucket refills a request every 100ms.
	limit := middleware.GlobalRateLimitMiddlewareWithRejection(func(*gin.Context) (time.Duration, int) {
		return 100 * time.Millisecond, 30
	}, func(c *gin.Context) string { return "store-page:" + kit.NormalizeClientSource(c.ClientIP()) }, func(c *gin.Context, _ string) {
		api.RespondStoreRateLimited(c, time.Now().Add(time.Second))
	})

	r.GET("/store/:storeId", limit, func(c *gin.Context) {
		target, err := services.NewStoreLinkService(core.ActiveDB()).Resolve(c.Param("storeId"))
		switch {
		case err == nil && target.RedirectTo != "":
			location := "/store/" + target.RedirectTo
			if c.Request.URL.RawQuery != "" {
				location += "?" + c.Request.URL.RawQuery
			}
			c.Redirect(http.StatusMovedPermanently, location)
		case err == nil:
			serveFrontendPage(c, http.StatusOK)
		case errors.Is(err, services.ErrStoreLinkNotFound):
			serveFrontendPage(c, http.StatusNotFound)
		default:
			kit.Logger.Error("读取专属链接失败", zap.String("store_id", c.Param("storeId")), zap.Error(err))
			serveFrontendPage(c, http.StatusServiceUnavailable)
		}
	})

	// The order page address is the buyer's key to the cards, so its answers keep it private.
	// Lookups that find nothing count against the source; past half of that limit the page
	// leaves the lookup to the order API, which can ask the buyer a question.
	r.GET("/order/:purchaseId", limit, func(c *gin.Context) {
		guard, ctx, ip, purchaseID := storeguard.Default(), c.Request.Context(), c.ClientIP(), c.Param("purchaseId")
		switch guard.OrderPage(ctx, ip, purchaseID) {
		case storeguard.PageShow, storeguard.PageDefer:
			serveOrderPage(c, http.StatusOK)
			return
		case storeguard.PageFull:
			serveOrderPage(c, http.StatusTooManyRequests)
			return
		}
		found, err := services.NewStoreCheckoutService(core.ActiveDB()).OrderExists(purchaseID)
		switch {
		case err != nil:
			kit.Logger.Error("读取订单失败", zap.Error(err))
			serveOrderPage(c, http.StatusServiceUnavailable)
		case found:
			guard.Found(ctx, ip, purchaseID)
			serveOrderPage(c, http.StatusOK)
		default:
			guard.Missed(ctx, ip)
			serveOrderPage(c, http.StatusNotFound)
		}
	})

	// A mobile payment comes back with a ticket instead of the order address.
	// Tickets cannot be guessed, so no question is asked, but misses count like order lookups.
	r.GET("/pay/back/:ticket", limit, func(c *gin.Context) {
		guard, ctx, ip := storeguard.Default(), c.Request.Context(), c.ClientIP()
		if !guard.Ticket(ctx, ip).Passed() {
			serveOrderPage(c, http.StatusTooManyRequests)
			return
		}
		purchaseID, err := services.NewStoreCheckoutService(core.ActiveDB()).ReturnedOrder(c.Param("ticket"), time.Now())
		switch {
		case err == nil:
			guard.Found(ctx, ip, purchaseID)
			setOrderPrivacyHeaders(c)
			c.Redirect(http.StatusFound, "/order/"+purchaseID)
		case errors.Is(err, services.ErrReturnTicketInvalid):
			guard.Missed(ctx, ip)
			serveOrderPage(c, http.StatusNotFound)
		default:
			kit.Logger.Error("读取付款回跳失败", zap.Error(err))
			serveOrderPage(c, http.StatusServiceUnavailable)
		}
	})

	r.GET("/api/store/:storeId", limit, api.GetStoreView)
	r.GET("/api/store/:storeId/notice", limit, api.GetPublicStoreNotice)
	r.GET("/api/store/notice-image/:name", limit, api.GetStoreNoticeImage)
	r.POST("/api/store/:storeId/quote", limit, api.QuoteStoreOrder)
	r.POST("/api/store/:storeId/orders", limit, api.CreateStoreOrder)
	r.GET("/api/order/:purchaseId", limit, api.GetStoreOrder)
	r.POST("/api/order/:purchaseId/pay", limit, api.PayStoreOrder)
	r.POST("/api/order/:purchaseId/refund", limit, api.AskStoreRefund)
}

// setOrderPrivacyHeaders sets the three headers an order address needs: no disk cache, no
// referrer to carry the address away, no indexing.
func setOrderPrivacyHeaders(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Referrer-Policy", "no-referrer")
	c.Header("X-Robots-Tag", "noindex")
}

// serveFrontendPage answers with the console page under the given status, so the page renders
// whatever the address turned out to be.
func serveFrontendPage(c *gin.Context, status int) {
	writeFrontendPage(c, status, false)
}

// serveOrderPage is serveFrontendPage for an address that carries an order.
func serveOrderPage(c *gin.Context, status int) {
	writeFrontendPage(c, status, true)
}

func writeFrontendPage(c *gin.Context, status int, private bool) {
	if frontendIndexHTML == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": publicNotFoundMessage})
		return
	}
	data, err := frontendIndexHTML()
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": publicNotFoundMessage})
		return
	}
	setFrontendIndexCacheHeaders(c)
	if private {
		setOrderPrivacyHeaders(c)
	}
	c.Data(status, "text/html; charset=utf-8", data)
}
