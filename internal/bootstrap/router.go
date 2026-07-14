// Package bootstrap 提供路由中间件设置
package bootstrap

import (
	"hexlm/config"
	"hexlm/internal/kit"
	"hexlm/internal/middleware"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

// SetupMiddleware 设置全局中间件
func SetupMiddleware(r *gin.Engine) {
	r.Use(gin.Recovery())
	r.Use(middleware.InstallGuard())
	r.Use(middleware.RequestIDMiddleware())
	r.Use(middleware.SecurityHeadersMiddleware())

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
		corsConfig.AllowOrigins = config.GetCORSOrigins()
		corsConfig.AllowHeaders = []string{"Origin", "Content-Length", "Content-Type", "Authorization", "X-CSRF-Token"}
		corsConfig.AllowCredentials = true
		corsConfig.ExposeHeaders = []string{"X-CSRF-Token"}
		r.Use(cors.New(corsConfig))
		if config.GetLoggingLevel() == "debug" {
			kit.SugaredLogger.Debugf("[CORS] 已启用，允许源: %v", config.GetCORSOrigins())
		}
	}

	// CSRF
	if config.IsCSRFEnabled() {
		r.Use(middleware.CSRFMiddleware())
		if config.GetLoggingLevel() == "debug" {
			kit.SugaredLogger.Debug("[CSRF] 保护已启用")
		}
	}

	// SQLite 轻量部署以快速拒绝写入过载为优先，避免请求堆积等待数据库锁。
	r.Use(middleware.SQLiteWriteAdmissionMiddleware())
}
