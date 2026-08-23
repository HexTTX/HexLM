/******************************************************************************
 *  File: internal/bootstrap/routes.go
 *  Description: Startup bootstrap for routes, exposing RegisterRoutes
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

// Package bootstrap 路由注册入口
//
// 实际的路由注册按业务域拆分到 routes_admin.go / routes_agent.go /
// routes_client.go / routes_public.go 几个文件。
package bootstrap

import (
	"github.com/gin-gonic/gin"
)

// RegisterRoutes 注册全部 HTTP 路由
//
// 调用前提：core.DB 已初始化、bootstrap.SetupMiddleware 已注册全局中间件。
func RegisterRoutes(r *gin.Engine) {
	registerInstallAndAuthRoutes(r)
	registerAdminRoutes(r)
	registerAgentRoutes(r)
	registerClientRoutes(r)
	registerMCPRoutes(r)
	registerPublicRoutes(r)
}
