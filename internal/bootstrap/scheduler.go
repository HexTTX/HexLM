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
	"time"
	"hexlm/config"
	"hexlm/database/core"
	"hexlm/internal/delivery"
	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"
	"hexlm/internal/services"
	"hexlm/payment/wxpay"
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
	{name: "reach", start: services.StartReachScheduler, stop: services.StopReachScheduler, wait: services.WaitReachScheduler},
	{name: "risk", start: services.StartRiskScheduler, stop: services.StopRiskScheduler, wait: services.WaitRiskScheduler},
	{name: "seat_log_retention", start: services.StartSeatLogRetentionScheduler, stop: services.StopSeatLogRetentionScheduler, wait: services.WaitSeatLogRetentionScheduler},
	{name: "telemetry", start: services.StartTelemetryScheduler, stop: services.StopTelemetryScheduler, wait: services.WaitTelemetryScheduler},
	{name: "verify_code", start: services.StartVerifyCodeScheduler, stop: services.StopVerifyCodeScheduler, wait: services.WaitVerifyCodeScheduler},
	{name: "app_file_cleanup", start: services.StartAppFileCleanupScheduler, stop: services.StopAppFileCleanupScheduler, wait: services.WaitAppFileCleanupScheduler},
	{name: "login_log_batcher", start: services.StartLoginLogBatcher, stop: services.StopLoginLogBatcher, wait: services.WaitLoginLogBatcher},
	{name: "login_log_retention", start: services.StartLoginLogRetentionScheduler, stop: services.StopLoginLogRetentionScheduler, wait: services.WaitLoginLogRetentionScheduler},
	{name: "system_webhook_delivery", start: func() { services.StartSystemWebhookDeliveryScheduler(core.ActiveDB()) }, stop: services.StopSystemWebhookDeliveryScheduler, wait: services.WaitSystemWebhookDeliveryScheduler},
	{name: "wxpay_platform_cert", start: func() { wxpay.StartPlatformCertScheduler() }, stop: wxpay.StopPlatformCertScheduler, wait: wxpay.WaitPlatformCertScheduler},
	{name: "pay_sweep", start: services.StartPaySweepScheduler, stop: services.StopPaySweepScheduler, wait: services.WaitPaySweepScheduler},
	{name: "webhook_events", start: services.StartWebhookEventScheduler, stop: services.StopWebhookEventScheduler, wait: services.WaitWebhookEventScheduler},
	{name: "user_levels", start: services.StartLevelScheduler, stop: services.StopLevelScheduler, wait: services.WaitLevelScheduler},
	{name: "jwt_keyring", start: services.StartJWTKeyringScheduler, stop: services.StopJWTKeyringScheduler, wait: services.WaitJWTKeyringScheduler},
	{name: "admin_session_cleanup", start: services.StartAdminSessionCleanupScheduler, stop: services.StopAdminSessionCleanupScheduler, wait: services.WaitAdminSessionCleanupScheduler},
}

var appLifecycleRegistry = NewAppLifecycleRegistry()

func RegisterAppLifecycle(lifecycle AppLifecycle) {
	appLifecycleRegistry.Register(lifecycle)
}

// StartBackgroundTasks 启动所有后台定时任务
func StartBackgroundTasks() {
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

const appSchedulerStartupStagger = 40 * time.Millisecond

// StartAppSchedulers 启动应用相关的定时任务（依赖数据库）
func StartAppSchedulers() {
	// Paid store and in-app purchases are fulfilled from the payment callback and the sweep alike,
	// so the fulfillers are in place before either can run.
	services.RegisterStoreFulfillment(delivery.NewSender().Email)
	services.RegisterInAppFulfillment()
	for idx, scheduler := range appSchedulers {
		idx := idx
		scheduler := scheduler
		appLifecycleRegistry.Register(newFunctionLifecycle(scheduler.name, func() {
			// Stagger initial scheduler kicks slightly so all 18 jobs do not hit SQLite/MySQL
			// on the exact same millisecond during startup.
			if idx > 0 {
				time.Sleep(kit.JitterDuration(appSchedulerStartupStagger, 0.25))
			}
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
	names := make([]string, 0, len(appSchedulers))
	for _, scheduler := range appSchedulers {
		names = append(names, scheduler.name)
	}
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
