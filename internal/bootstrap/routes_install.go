/******************************************************************************
 *  File: internal/bootstrap/routes_install.go
 *  Description: Startup bootstrap for routes install, with helper functions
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
	"hexlm/config"
	"hexlm/internal/middleware"
	"time"

	"github.com/gin-gonic/gin"
)

// registerInstallAndAuthRoutes 注册安装向导与管理员认证相关路由
//
// 路由：
//   - GET  /api/install/status
//   - POST /api/install/setup
//   - /auth/* （登录、刷新、注销、个人信息、验证码、CSRF token）
func registerInstallAndAuthRoutes(r *gin.Engine) {
	r.GET("/api/install/status", middleware.GlobalRateLimitMiddleware(500*time.Millisecond, 10), api.GetInstallStatus)
	r.POST("/api/install/setup", middleware.GlobalRateLimitMiddleware(10*time.Second, 3), api.SubmitInstall)

	auth := r.Group("/auth")
	{
		auth.GET("/captcha-config", middleware.GlobalRateLimitMiddleware(500*time.Millisecond, 10), api.GetLoginCaptchaConfig)
		auth.GET("/captcha", middleware.GlobalRateLimitMiddleware(3*time.Second, 5), api.GetLoginCaptcha)

		// 登录接口限流（根据配置）
		if config.IsRateLimitEnabled() {
			requests, burst := config.GetLoginRateLimit()
			auth.POST("/login", middleware.GlobalRateLimitMiddleware(time.Minute/time.Duration(requests), burst), api.Login)
		} else {
			auth.POST("/login", api.Login)
		}
		auth.GET("/me", api.GetProfile)
		auth.PUT("/me", api.UpdateProfile)
		auth.POST("/refresh", middleware.GlobalRateLimitMiddleware(500*time.Millisecond, 20), api.RefreshToken)
		auth.POST("/logout", api.Logout)
		auth.GET("/csrf-token", middleware.GlobalRateLimitMiddleware(200*time.Millisecond, 20), api.GetCSRFToken)
	}
}
