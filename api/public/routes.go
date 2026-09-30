/******************************************************************************
 *  File: api/public/routes.go
 *  Description: Route registration for public documentation, commerce, and client config endpoints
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
// endpoints while preserving the existing route and middleware order, and the
// terminal protocol entry.
func RegisterRoutes(r *gin.Engine) {
	r.POST("/term", api.TermFrame)
	r.GET("/api/oauth/callback/:issuer", middleware.GlobalRateLimitMiddleware(100*time.Millisecond, 30), api.OAuthCallback)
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
