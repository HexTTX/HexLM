/******************************************************************************
 *  File: internal/bootstrap/bootstrap.go
 *  Description: Startup bootstrap for bootstrap, providing Config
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

// Package bootstrap 提供应用初始化的可组合函数
// 将 main.go 中的初始化逻辑拆分为可独立调用、可测试的函数
package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"hexlm/config"
	"hexlm/database/core"
	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"
	"hexlm/internal/kit/queue"
	"hexlm/internal/services"
	"hexlm/internal/termsession"
	"log"
	"os"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// Config 初始化配置
type Config struct {
	// 跳过某些初始化步骤（用于测试）
	SkipDatabase  bool
	SkipCache     bool
	SkipScheduler bool
}

// InitLogger 初始化日志系统
func InitLogger() error {
	logLevel := config.GetLoggingLevel()
	if logLevel == "" {
		logLevel = "info"
		if config.GetAppEnvironment() == "development" {
			logLevel = "debug"
		}
	}
	if err := kit.InitLogger(config.GetLogDir(), logLevel, config.GetAppEnvironment() == "development"); err != nil {
		log.Printf("警告: 日志初始化失败: %v (将继续使用标准日志)", err)
		return nil // 日志初始化失败不阻止启动
	}

	if config.GetLoggingLevel() == "debug" {
		kit.SugaredLogger.Debugf("[应用] 启动 %s v%s (%s)",
			config.GetAppName(), config.GetAppVersion(), config.GetAppEnvironment())
	}
	return nil
}

// InitGinMode 设置 Gin 运行模式
func InitGinMode() error {
	ginMode := os.Getenv("GIN_MODE")
	if ginMode == "" {
		ginMode = "release"
	}
	if ginMode != gin.DebugMode && ginMode != gin.ReleaseMode {
		return fmt.Errorf("invalid GIN_MODE %q (expected %q or %q)", ginMode, gin.DebugMode, gin.ReleaseMode)
	}
	gin.SetMode(ginMode)
	return nil
}

// CheckInstallStatus 检查安装状态
// 返回是否已安装，以及是否需要继续初始化
func CheckInstallStatus() (installed bool) {
	installReady, _ := core.DetectInstallStatus()
	core.SetRuntimeInstalled(installReady)
	return installReady
}

// InitDataDirectories 初始化数据目录
func InitDataDirectories() error {
	return os.MkdirAll(config.GetDataDir(), 0750)
}

// InitServerSecrets activates the install-time secrets file; startup stops if it is missing.
func InitServerSecrets() error {
	return kit.LoadServerSecrets()
}

// InitDatabase 初始化数据库连接
func InitDatabase() error {
	return core.InitDatabase()
}

// InitCache builds the shared backend that the cache, rate buckets, sessions and gates use, and
// raises CircuitBreakTrip whenever its breaker moves. A multi-instance configuration without Redis
// does not start.
func InitCache() error {
	if err := config.CheckDeploymentShape(); err != nil {
		return err
	}
	core.SharedEvents = raiseCircuitBreakTrip
	core.InitCache()
	// Terminal sessions and seats follow the same backend, so every instance sees the same ones.
	termsession.SetDefault(termsession.NewSharedStore(kit.Shared()))
	return nil
}

// raiseCircuitBreakTrip tells the operators that shared state stopped, fell back to memory or came back.
func raiseCircuitBreakTrip(event kit.SharedEvent) {
	titles := map[string]string{
		kit.SharedEventOpened:    "Redis 连不上，共享状态暂停",
		kit.SharedEventFallback:  "Redis 迟迟不回，单机已切到内存",
		kit.SharedEventRecovered: "Redis 恢复，共享状态重新可用",
	}
	level := alert.LevelCritical
	if event.Kind == kit.SharedEventRecovered {
		level = alert.LevelWarning
	}
	message := ""
	if event.Err != nil {
		message = event.Err.Error()
	}
	alert.SendEvent("system.circuit_break_trip", level, "circuit_break_trip:"+event.Kind, titles[event.Kind], message,
		alert.Field{Key: "dependency", Value: "cache"},
		alert.Field{Key: "shape", Value: event.Shape},
		alert.Field{Key: "instance_id", Value: config.GetInstanceID()},
	)
}

// WatchDataHostRoot checks that this instance sees the data hosting directory the other instances
// share, and checks again whenever Redis comes back; a mismatch stops data hosting here and raises
// an alert.
func WatchDataHostRoot() {
	checkDataHostRoot()
	kit.Shared().OnRecovered(checkDataHostRoot)
}

func checkDataHostRoot() {
	root := config.GetDataHostRoot()
	check, err := services.CheckDataHostRoot(context.Background(), kit.Shared(), root)
	if err != nil {
		if !errors.Is(err, kit.ErrSharedUnavailable) {
			kit.SugaredLogger.Warnf("[数据托管] 共享目录核对失败: %v", err)
		}
		return
	}
	if !check.Split {
		return
	}
	alert.SendEvent("system.data_host_split", alert.LevelCritical, "data_host_split",
		"托管目录跟其他实例不是同一个，这台已停掉数据托管", "",
		alert.Field{Key: "instance_id", Value: config.GetInstanceID()},
		alert.Field{Key: "root", Value: root},
		alert.Field{Key: "local_id", Value: check.LocalID},
		alert.Field{Key: "shared_id", Value: check.SharedID},
	)
}

// InitRateLimiter 初始化限流器
func InitRateLimiter() {
	maxEntries, entryTTLSeconds, shards := config.GetRateLimitMemorySettings()
	memorySettings := kit.ConfigureRateLimiterMemoryStore(maxEntries, entryTTLSeconds, shards)
	kit.SugaredLogger.Infof("[限流] 内存状态预算: %d 条目, TTL=%s, 分片=%d, 检测内存=%d MiB",
		memorySettings.MaxEntries,
		memorySettings.EntryTTL,
		memorySettings.Shards,
		memorySettings.DetectedMemoryBytes/(1024*1024),
	)

	rateLimitEnabled := true
	rateLimitAlgorithm := "token_bucket"
	rateLimitCapacity := int64(100)
	rateLimitRate := 10.0
	rateLimitWindowSize := 1 * time.Minute
	kit.InitRateLimiter(rateLimitEnabled, rateLimitAlgorithm, rateLimitCapacity, rateLimitRate, rateLimitWindowSize)
}

// InitAlert 初始化运维告警通道。
// 从配置注入；未配置 webhook 时自动降级为只记日志，对现有部署零破坏。
func InitAlert() {
	alert.Configure(alert.Config{
		Enabled:     config.GetAlertEnabled(),
		WebhookURL:  config.GetAlertWebhookURL(),
		Source:      config.GetAlertSource(),
		DedupWindow: time.Duration(config.GetAlertDedupWindow()) * time.Second,
		SendTimeout: time.Duration(config.GetAlertSendTimeout()) * time.Second,
	})
	db := core.ActiveDB()
	if db != nil {
		alert.ConfigureOutbox(systemWebhookAlertOutbox{
			service: services.NewSystemWebhookService(db),
		})
	}
}

// InitQueue 初始化全局任务队列。
// 根据配置选择驱动（memory / sqlite），先注册处理器再启动 worker，避免积压任务竞态。
func InitQueue() error {
	driver := config.GetQueueDriver()
	workers := config.GetQueueWorkers()
	size := config.GetQueueSize()
	db := core.ActiveDB()

	// Register handlers before starting workers so recovered SQLite tasks never hit a missing handler.
	if err := alert.RegisterQueueHandler(); err != nil {
		return fmt.Errorf("register alert queue handler: %w", err)
	}
	if driver == "sqlite" && db == nil && !core.IsRuntimeInstalled() {
		// Install mode starts without a database; defer SQLite queue startup until installation completes.
		return nil
	}
	if err := queue.Init(driver, db, workers, size); err != nil {
		return fmt.Errorf("queue initialization failed: %w", err)
	}
	return nil
}

var (
	postInstallActivationMu sync.Mutex
	postInstallActivated    bool
)

// ActivateInstalledRuntime finishes starting database-backed subsystems (alert outbox, deferred
// SQLite queue, and app schedulers) after a live web installation completes without requiring a restart.
func ActivateInstalledRuntime() error {
	postInstallActivationMu.Lock()
	if postInstallActivated {
		postInstallActivationMu.Unlock()
		return nil
	}
	postInstallActivated = true
	postInstallActivationMu.Unlock()

	InitAlert()
	var queueErr error
	if !queue.IsInitialized() {
		if err := InitQueue(); err != nil {
			queueErr = err
			if kit.SugaredLogger != nil {
				kit.SugaredLogger.Warnf("[队列] 安装后初始化失败: %v", err)
			}
		}
	}
	StartAppSchedulers()
	return queueErr
}

func resetPostInstallActivationForTest() {
	postInstallActivationMu.Lock()
	postInstallActivated = false
	postInstallActivationMu.Unlock()
}

// InitIPRegion 初始化 IP 地区解析服务
func InitIPRegion() {
	if err := services.InitIPRegionService(); err != nil {
		kit.SugaredLogger.Warnf("[IP解析] ip2region 初始化失败: %v", err)
	}
}

// UpdateJWTSecret updates the process-wide JWT key only after configuration validation.
func UpdateJWTSecret() error {
	return kit.ValidateSecretKey()
}
