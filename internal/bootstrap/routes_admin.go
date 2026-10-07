/******************************************************************************
 *  File: internal/bootstrap/routes_admin.go
 *  Description: Startup bootstrap for admin, with helper functions
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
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

	"github.com/gin-gonic/gin"
)

// registerAdminRoutes 注册管理后台 /api/v1/* 路由（统一应用管理员认证中间件）
func registerAdminRoutes(r *gin.Engine) {
	adminAPI := r.Group("/api/v1")
	adminAPI.Use(middleware.AdminAuthMiddleware(), middleware.AdminAuthorizationMiddleware())
	adminAPI.GET("/openapi.yaml", api.GetOpenAPIYAML)
	// The developer docs are for the console's own accounts, not the public.
	adminAPI.GET("/docs/api", api.GetApiDocs)
	adminAPI.GET("/docs/sdk", api.GetSdkDocs)
	adminAPI.GET("/docs/guide", api.GetGuideDocs)

	registerAdminApplicationRoutes(adminAPI)
	registerAdminCommerceRoutes(adminAPI)
	registerAdminOperationsRoutes(adminAPI)
	registerAdminCloudRoutes(adminAPI)
	registerAdminSystemRoutes(adminAPI)
}
