// Package bootstrap 提供定时任务初始化
package bootstrap

import (
	"hexmlm/api"
	"hexmlm/config"
	"hexmlm/database/core"
	"hexmlm/internal/kit"
	"hexmlm/internal/middleware"
	"hexmlm/internal/services"
	"hexmlm/payment/wxpay"
	"time"
)

// StartBackgroundTasks 启动所有后台定时任务
func StartBackgroundTasks() {
	// JWT 黑名单清理任务
	startJWTCleanupTask()

	// 状态检查任务
	startStatusCheckTask()

	// Nonce 缓存清理任务
	middleware.StartNonceCleanupTask()

	if config.GetLoggingLevel() == "debug" {
		kit.SugaredLogger.Debug("[任务] 后台任务已启动")
	}
}

// StartAppSchedulers 启动应用相关的定时任务（依赖数据库）
func StartAppSchedulers() {
	core.StartLoadMonitorTask()             // 负载监控
	core.StartSessionCountTask()            // 会话计数
	services.StartOrderTimeoutScheduler()   // 订单超时处理
	services.StartRefundRetryScheduler()    // 退款重试处理
	services.StartCloudPushScheduler()      // 云推送定时发送
	services.StartHealthCheckScheduler()    // 渠道健康检查
	services.StartReconciliationScheduler() // 订单对账
	wxpay.StartPlatformCertScheduler()      // 微信平台证书自动更新

	if config.GetLoggingLevel() == "debug" {
		kit.SugaredLogger.Debug("[任务] 应用调度器已启动")
	}
}

// startJWTCleanupTask JWT 黑名单清理任务
func startJWTCleanupTask() {
	go func() {
		ticker := time.NewTicker(1 * time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			kit.CleanupExpiredTokens()
			kit.SugaredLogger.Debug("[任务] JWT 黑名单清理完成")
		}
	}()
	if config.GetLoggingLevel() == "debug" {
		kit.SugaredLogger.Debug("[任务] JWT 黑名单清理任务已启动")
	}
}

// startStatusCheckTask 状态检查任务
func startStatusCheckTask() {
	go func() {
		ticker := time.NewTicker(1 * time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			api.CheckCardStatus()
			api.CheckUserStatus()
			kit.SugaredLogger.Debug("[任务] 状态检查完成")
		}
	}()
	if config.GetLoggingLevel() == "debug" {
		kit.SugaredLogger.Debug("[任务] 状态检查任务已启动")
	}
}
