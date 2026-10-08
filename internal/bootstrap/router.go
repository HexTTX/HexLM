/******************************************************************************
 *  File: internal/bootstrap/router.go
 *  Description: Startup bootstrap for router, exposing SetupMiddleware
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

// Package bootstrap 提供路由中间件设置
package bootstrap

import (
	"net/http"

	"hexlm/config"
	"hexlm/internal/kit"
	"hexlm/internal/middleware"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

func configureTrustedProxies(r *gin.Engine) {
	mode := config.GetServerProxyMode()
	proxies := config.GetServerTrustedProxies()
	if (mode != "nginx" && mode != "caddy") || len(proxies) == 0 {
		_ = r.SetTrustedProxies(nil)
		if kit.SugaredLogger != nil {
			kit.SugaredLogger.Infof("[代理] 直连模式：不信任转发头")
		}
		return
	}
	if err := r.SetTrustedProxies(proxies); err != nil {
		_ = r.SetTrustedProxies(nil)
		if kit.SugaredLogger != nil {
			kit.SugaredLogger.Warnf("[代理] 可信代理配置无效，已降级直连模式: %v", err)
		}
		return
	}
	if kit.SugaredLogger != nil {
		kit.SugaredLogger.Infof("[代理] %s 模式：信任代理 %v", mode, proxies)
	}
}

// SetupMiddleware 设置全局中间件
func SetupMiddleware(r *gin.Engine) {
	r.Use(gin.Recovery())
	configureTrustedProxies(r)
	r.Use(middleware.InstallGuard())
	r.Use(middleware.RequestIDMiddleware())
	r.Use(middleware.SecurityHeadersMiddleware())
	r.Use(exceptTerminalFrames(middleware.JSONRequestBodyLimit(middleware.DefaultJSONRequestBodyLimit)))

	// 日志中间件
	if config.IsLoggingEnabled() {
		r.Use(middleware.LoggerMiddleware())
		r.Use(middleware.ErrorLoggerMiddleware())
		r.Use(middleware.SlowRequestMiddleware(config.GetSlowRequestThreshold()))
	}

	// 请求指标统计
	r.Use(middleware.RequestMetrics())

	// CORS
	if config.IsCORSEnabled() {
		corsConfig := cors.DefaultConfig()
		corsOrigins := config.GetCORSOrigins()
		corsConfig.AllowOrigins = corsOrigins
		corsConfig.AllowHeaders = []string{"Origin", "Content-Length", "Content-Type", "Authorization", "X-CSRF-Token"}
		// Browsers reject credentialed CORS responses with a wildcard origin.
		// Keep credentials enabled only for an explicit origin allowlist.
		corsConfig.AllowCredentials = !containsWildcardOrigin(corsOrigins)
		corsConfig.ExposeHeaders = []string{"X-CSRF-Token"}
		r.Use(cors.New(corsConfig))
		if config.GetLoggingLevel() == "debug" && kit.SugaredLogger != nil {
			kit.SugaredLogger.Debugf("[CORS] 已启用，允许源: %v", config.GetCORSOrigins())
		}
	}

	// CSRF
	if config.IsCSRFEnabled() {
		r.Use(middleware.CSRFMiddleware())
		if config.GetLoggingLevel() == "debug" && kit.SugaredLogger != nil {
			kit.SugaredLogger.Debug("[CSRF] 保护已启用")
		}
	}

	// SQLite 轻量部署以快速拒绝写入过载为优先，避免请求堆积等待数据库锁。
	r.Use(middleware.SQLiteWriteAdmissionMiddleware())
}

func containsWildcardOrigin(origins []string) bool {
	for _, origin := range origins {
		if origin == "*" {
			return true
		}
	}
	return false
}

// exceptTerminalFrames skips limit for POST /term: the terminal server reads frames up to its own
// configurable size cap, which may be larger than the global body limit.
func exceptTerminalFrames(limit gin.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Method == http.MethodPost && c.Request.URL.Path == "/term" {
			c.Next()
			return
		}
		limit(c)
	}
}
