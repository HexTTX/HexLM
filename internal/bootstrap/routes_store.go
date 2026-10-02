package bootstrap

import (
	"errors"
	"net/http"
	"time"

	"hexlm/database/core"
	"hexlm/internal/kit"
	"hexlm/internal/middleware"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// frontendIndexHTML reads the console page that also renders the store; registering the frontend
// sets it, and it stays nil when no frontend is served.
var frontendIndexHTML func() ([]byte, error)

// registerStorePages answers a store address before the page loads, as the StoreLink lifecycle
// asks. A retired StoreID moves permanently to its owner's current link, which only the server can
// say with a real 301; an unknown one gets the page with a 404, and a current one gets the page.
func registerStorePages(r *gin.Engine) {
	// Buyers get their own bucket per address, so opening store pages never uses up the console's
	// write limits on a shared network, and a page load that is turned away gets a real 429.
	limit := middleware.GlobalRateLimitMiddlewareWithKeyResolverAndHTTPStatus(func(*gin.Context) (time.Duration, int) {
		return 100 * time.Millisecond, 30
	}, func(c *gin.Context) string { return "store-page:" + c.ClientIP() })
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
}

// serveFrontendPage answers with the console page under the given status, so the page renders
// whatever the address turned out to be.
func serveFrontendPage(c *gin.Context, status int) {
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
	c.Data(status, "text/html; charset=utf-8", data)
}
