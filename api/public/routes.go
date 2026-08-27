// Package public owns registration of public documentation and commerce
// routes. Health checks and static frontend serving remain bootstrap concerns.
package public

import (
	"time"

	"hexlm/api"
	"hexlm/internal/middleware"

	"github.com/gin-gonic/gin"
)

// RegisterRoutes registers public documentation, payment callback, and shop
// endpoints while preserving the existing route and middleware order.
func RegisterRoutes(r *gin.Engine) {
	RegisterDocsRoutes(r)
	api.RegisterPaymentCallbackRoutes(r)
	api.RegisterShopRoutes(r)
}

// RegisterDocsRoutes registers the API, SDK, and guide documentation routes.
func RegisterDocsRoutes(r *gin.Engine) {
	docs := r.Group("/api/docs")
	docs.Use(middleware.GlobalRateLimitMiddleware(100*time.Millisecond, 30))
	{
		docs.GET("/api", api.GetApiDocs)
		docs.GET("/sdk", api.GetSdkDocs)
		docs.GET("/guide", api.GetGuideDocs)
	}
}
