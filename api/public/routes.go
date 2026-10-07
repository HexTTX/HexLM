/******************************************************************************
 *  File: api/public/routes.go
 *  Description: Route registration for the terminal entry, OAuth callback, payment callback and public documentation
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

// Package public owns registration of public documentation and the terminal entry. Health checks,
// static frontend serving and the buyer pages remain bootstrap concerns.
package public

import (
	"time"

	"hexlm/api"
	"hexlm/internal/middleware"

	"github.com/gin-gonic/gin"
)

// RegisterRoutes registers the terminal protocol entry, the OAuth callback, the payment callback and
// public documentation.
func RegisterRoutes(r *gin.Engine) {
	r.POST("/term", api.TermFrame)
	r.GET("/api/oauth/callback/:issuer", middleware.GlobalRateLimitMiddleware(100*time.Millisecond, 30), api.OAuthCallback)
	// Channels send from a few addresses and retry what fails, so the proxy limits this path
	// instead of the per-address limiter here.
	r.POST("/pay/notify/:merchant_config_id", api.PayNotify)
	// Hosted files travel here, outside the terminal protocol: the signed address is the whole
	// authorization, and the service caps how many transfers run at once.
	xfer := middleware.GlobalRateLimitMiddleware(100*time.Millisecond, 30)
	r.PUT("/api/xfer/:token", xfer, api.PutDataHostTransfer)
	r.GET("/api/xfer/:token", xfer, api.GetDataHostTransfer)
	RegisterDocsRoutes(r)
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
