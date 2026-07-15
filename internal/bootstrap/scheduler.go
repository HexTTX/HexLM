// Package bootstrap 提供定时任务初始化
package bootstrap

import (
	"fmt"
	"hexlm/api"
	"hexlm/config"
	"hexlm/database/core"
	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"
	"hexlm/internal/middleware"
	"hexlm/internal/services"
	"hexlm/payment/wxpay"
	"time"
)

type appScheduler struct {
	name  string
	start func()
}

var appSchedulers = []appScheduler{
	{name: "load_monitor", start: core.StartLoadMonitorTask},
	{name: "session_count", start: core.StartSessionCountTask},
	{name: "sqlite_capacity_guardrail", start: services.StartSQLiteCapacityGuardrailScheduler},
	{name: "usage_settlement", start: services.StartUsageSettlementScheduler},
	{name: "order_timeout", start: services.StartOrderTimeoutScheduler},
	{name: "refund_retry", start: services.StartRefundRetryScheduler},
	{name: "cloud_push", start: services.StartCloudPushScheduler},
	{name: "system_webhook_delivery", start: func() { services.StartSystemWebhookDeliveryScheduler(core.DB) }},
	{name: "client_config_nonce_cleanup", start: func() { middleware.StartClientConfigNonceCleanupTask(core.DB) }},
	{name: "health_check", start: services.StartHealthCheckScheduler},
	{name: "reconciliation", start: services.StartReconciliationScheduler},
	{name: "wxpay_platform_cert", start: func() { wxpay.StartPlatformCertScheduler() }},
}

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
	startAppSchedulers(appSchedulers)

	if config.GetLoggingLevel() == "debug" {
		kit.SugaredLogger.Debug("[任务] 应用调度器已启动")
	}
}

func startAppSchedulers(schedulers []appScheduler) {
	for _, scheduler := range schedulers {
		startAppScheduler(scheduler)
	}
}

func startAppScheduler(scheduler appScheduler) {
	defer func() {
		if r := recover(); r != nil {
			if kit.SugaredLogger != nil {
				kit.SugaredLogger.Errorf("[任务] 应用调度器启动失败: %s: %v", scheduler.name, r)
			}
			alert.SendEvent("system.scheduler_panic", alert.LevelCritical,
				"scheduler_startup_panic:"+scheduler.name,
				"应用调度器启动失败",
				fmt.Sprintf("应用调度器 %s 启动时 panic，已跳过该调度器并继续启动其它调度器: %v", scheduler.name, r),
				alert.Field{Key: "scheduler_name", Value: scheduler.name},
				alert.Field{Key: "panic", Value: fmt.Sprint(r)},
			)
		}
	}()
	scheduler.start()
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
