/******************************************************************************
 *  File: api/public/routes.go
 *  Description: Route registration for the terminal entry, OAuth callback, public documentation and announcement images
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

// Package public owns registration of public documentation, the shop announcement images and the
// terminal entry. Health checks and static frontend serving remain bootstrap concerns.
package public

import (
	"time"

	"hexlm/api"
	"hexlm/internal/middleware"

	"github.com/gin-gonic/gin"
)

// RegisterRoutes registers the terminal protocol entry, the OAuth callback, the payment callback,
// public documentation and the shop announcement images.
func RegisterRoutes(r *gin.Engine) {
	r.POST("/term", api.TermFrame)
	r.GET("/api/oauth/callback/:issuer", middleware.GlobalRateLimitMiddleware(100*time.Millisecond, 30), api.OAuthCallback)
	// Channels send from a few addresses and retry what fails, so the proxy limits this path
	// instead of the per-address limiter here.
	r.POST("/pay/notify/:merchant_config_id", api.PayNotify)
	RegisterDocsRoutes(r)
	RegisterShopAnnouncementRoutes(r)
}

// RegisterShopAnnouncementRoutes serves the QR images of the store announcement, which the
// announcement editor links. The store that showed the announcement is rebuilt later.
func RegisterShopAnnouncementRoutes(r *gin.Engine) {
	shop := r.Group("/api/shop")
	shop.Use(middleware.GlobalRateLimitMiddleware(100*time.Millisecond, 30))
	{
		shop.GET("/announcement/asset/:app_id/:filename", api.GetShopAnnouncementAssetPublic)
	}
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
