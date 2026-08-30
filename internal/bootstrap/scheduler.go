/******************************************************************************
 *  File: internal/bootstrap/scheduler.go
 *  Description: Startup bootstrap for scheduler, providing appScheduler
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

// Package bootstrap 提供定时任务初始化
package bootstrap

import (
	"context"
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
	stop  func()
	wait  func(context.Context) error
}

var appSchedulers = []appScheduler{
	{name: "load_monitor", start: core.StartLoadMonitorTask, stop: core.StopLoadMonitorTask, wait: core.WaitLoadMonitorTask},
	{name: "session_count", start: core.StartSessionCountTask, stop: core.StopSessionCountTask, wait: core.WaitSessionCountTask},
	{name: "sqlite_capacity_guardrail", start: services.StartSQLiteCapacityGuardrailScheduler, stop: services.StopSQLiteCapacityGuardrailScheduler, wait: services.WaitSQLiteCapacityGuardrailScheduler},
	{name: "database_pool_guardrail", start: services.StartDatabasePoolGuardrailScheduler, stop: services.StopDatabasePoolGuardrailScheduler, wait: services.WaitDatabasePoolGuardrailScheduler},
	{name: "usage_settlement", start: services.StartUsageSettlementScheduler, stop: services.StopUsageSettlementScheduler, wait: services.WaitUsageSettlementScheduler},
	{name: "order_timeout", start: services.StartOrderTimeoutScheduler, stop: services.StopOrderTimeoutScheduler, wait: services.WaitOrderTimeoutScheduler},
	{name: "shop_fulfillment", start: services.StartShopFulfillmentScheduler, stop: services.StopShopFulfillmentScheduler, wait: services.WaitShopFulfillmentScheduler},
	{name: "shop_notification_delivery", start: services.StartShopNotificationDeliveryScheduler, stop: services.StopShopNotificationDeliveryScheduler, wait: services.WaitShopNotificationDeliveryScheduler},
	{name: "refund_retry", start: services.StartRefundRetryScheduler, stop: services.StopRefundRetryScheduler, wait: services.WaitRefundRetryScheduler},
	{name: "cloud_push", start: services.StartCloudPushScheduler, stop: services.StopCloudPushScheduler, wait: services.WaitCloudPushScheduler},
	{name: "app_file_cleanup", start: services.StartAppFileCleanupScheduler, stop: services.StopAppFileCleanupScheduler, wait: services.WaitAppFileCleanupScheduler},
	{name: "login_log_retention", start: services.StartLoginLogRetentionScheduler, stop: services.StopLoginLogRetentionScheduler, wait: services.WaitLoginLogRetentionScheduler},
	{name: "system_webhook_delivery", start: func() { services.StartSystemWebhookDeliveryScheduler(core.ActiveDB()) }, stop: services.StopSystemWebhookDeliveryScheduler, wait: services.WaitSystemWebhookDeliveryScheduler},
	{name: "client_config_nonce_cleanup", start: func() { middleware.StartClientConfigNonceCleanupTask(core.ActiveDB()) }, stop: middleware.StopClientConfigNonceCleanupTask, wait: middleware.WaitClientConfigNonceCleanupTask},
	{name: "health_check", start: services.StartHealthCheckScheduler, stop: services.StopHealthCheckScheduler, wait: services.WaitHealthCheckScheduler},
	{name: "reconciliation", start: services.StartReconciliationScheduler, stop: services.StopReconciliationScheduler, wait: services.WaitReconciliationScheduler},
	{name: "wxpay_platform_cert", start: func() { wxpay.StartPlatformCertScheduler() }, stop: wxpay.StopPlatformCertScheduler, wait: wxpay.WaitPlatformCertScheduler},
}

var appLifecycleRegistry = NewAppLifecycleRegistry()

func RegisterAppLifecycle(lifecycle AppLifecycle) {
	appLifecycleRegistry.Register(lifecycle)
}

// StartBackgroundTasks 启动所有后台定时任务
func StartBackgroundTasks() {
	// 状态检查任务（依赖数据库，纳入统一生命周期）
	appLifecycleRegistry.Register(newTickerSchedulerLifecycle("status_check", time.Hour, func() {
		api.CheckCardStatus()
		api.CheckUserStatus()
		kit.SugaredLogger.Debug("[任务] 状态检查完成")
	}))
	appLifecycleRegistry.Register(newFunctionLifecycle(
		"nonce_cleanup",
		middleware.StartNonceCleanupTask,
		middleware.StopNonceCleanupTask,
		middleware.WaitNonceCleanupTask,
	))
	appLifecycleRegistry.Register(newFunctionLifecycle(
		"jwt_cleanup",
		kit.StartJWTCleanupTask,
		kit.StopJWTCleanupTask,
		kit.WaitJWTCleanupTask,
	))
	appLifecycleRegistry.Start()

	if config.GetLoggingLevel() == "debug" {
		kit.SugaredLogger.Debug("[任务] 后台任务已启动")
	}
}

// StartAppSchedulers 启动应用相关的定时任务（依赖数据库）
func StartAppSchedulers() {
	for _, scheduler := range appSchedulers {
		scheduler := scheduler
		appLifecycleRegistry.Register(newFunctionLifecycle(scheduler.name, func() {
			startAppScheduler(scheduler)
		}, scheduler.stop, scheduler.wait))
	}
	appLifecycleRegistry.Start()

	if config.GetLoggingLevel() == "debug" {
		kit.SugaredLogger.Debug("[任务] 应用调度器已启动")
	}
}

func StopAppSchedulers(ctx context.Context) error {
	return appLifecycleRegistry.StopAndWait(ctx)
}

func appSchedulerLifecycleNames() []string {
	names := make([]string, 0, len(appSchedulers)+1)
	for _, scheduler := range appSchedulers {
		names = append(names, scheduler.name)
	}
	names = append(names, "status_check")
	return names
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
