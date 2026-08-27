/******************************************************************************
 *  File: main.go
 *  Description: main module for main, providing privatePressureListener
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

package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"hexlm/api"
	"hexlm/config"
	"hexlm/database/core"
	"hexlm/internal/bootstrap"
	"hexlm/internal/kit"
	"hexlm/internal/kit/queue"
	"hexlm/internal/maintenance"
	"hexlm/internal/pressuretest"
	"hexlm/internal/services"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
)

//go:embed all:frontend/dist
var embeddedFrontend embed.FS

func registerEmbeddedFrontendFS() {
	frontendFS, err := fs.Sub(embeddedFrontend, "frontend/dist")
	if err != nil {
		return
	}
	bootstrap.SetEmbeddedFrontendFS(frontendFS)
}

func newHTTPServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       time.Minute,
	}
}

func httpsRedirectTarget(r *http.Request) (string, error) {
	publicBaseURL := config.GetAppPublicBaseURL()
	base, err := url.Parse(publicBaseURL)
	if err != nil || base.Scheme != "https" || base.Host == "" || base.User != nil || base.RawQuery != "" || base.Fragment != "" {
		return "", fmt.Errorf("valid HTTPS app.public_base_url is required for HTTP redirect")
	}

	target := *base
	target.Path = strings.TrimRight(base.Path, "/") + r.URL.Path
	target.RawPath = ""
	target.RawQuery = r.URL.RawQuery
	return target.String(), nil
}

func shutdownServerAndHeartbeatPersistence(
	serverShutdown func(context.Context) error,
	heartbeatDrain func(context.Context) error,
	closeDiagnostics func() error,
	closeDatabase func(),
) (shutdownErr, drainErr, diagnosticsCloseErr error) {
	shutdownErr, _, drainErr, diagnosticsCloseErr = shutdownApplication(
		nil,
		serverShutdown,
		heartbeatDrain,
		closeDiagnostics,
		nil,
		closeDatabase,
	)
	return shutdownErr, drainErr, diagnosticsCloseErr
}

func shutdownApplication(
	lifecycleShutdown func(context.Context) error,
	serverShutdown func(context.Context) error,
	heartbeatDrain func(context.Context) error,
	closeDiagnostics func() error,
	closeIPRegion func(),
	closeDatabase func(),
) (shutdownErr, lifecycleErr, drainErr, diagnosticsCloseErr error) {
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), shutdownBudget)
	if lifecycleShutdown != nil {
		lifecycleErr = lifecycleShutdown(shutdownCtx)
	}
	shutdownErr = serverShutdown(shutdownCtx)
	cancelShutdown()

	drainCtx, cancelDrain := context.WithTimeout(context.Background(), drainBudget)
	drainErr = heartbeatDrain(drainCtx)
	cancelDrain()
	if closeDiagnostics != nil {
		diagnosticsCloseErr = closeDiagnostics()
	}
	if closeIPRegion != nil {
		closeIPRegion()
	}
	closeDatabase()
	return shutdownErr, lifecycleErr, drainErr, diagnosticsCloseErr
}

const (
	shutdownBudget = 30 * time.Second
	drainBudget    = 30 * time.Second
)

func shutdownTrigger(signals <-chan os.Signal, listenerErrors <-chan error) (signal os.Signal, listenerErr error) {
	select {
	case signal = <-signals:
		return signal, nil
	case listenerErr = <-listenerErrors:
		return nil, listenerErr
	}
}

func reportListenerFailure(failures chan<- error, listener string, err error) {
	if err == nil || errors.Is(err, http.ErrServerClosed) {
		return
	}

	select {
	case failures <- fmt.Errorf("%s listener: %w", listener, err):
	default:
	}
}

func resolveServerPort(configPort int, flagPort string, explicitlySet bool) (int, error) {
	if !explicitlySet {
		return configPort, nil
	}

	parsed, err := strconv.Atoi(flagPort)
	if err != nil {
		return 0, fmt.Errorf("port must be a number")
	}
	if parsed < 1 || parsed > 65535 {
		return 0, fmt.Errorf("port must be between 1 and 65535")
	}
	return parsed, nil
}

type privatePressureListener interface {
	Close() error
	ServeErrors() <-chan error
}

func startPrivatePressureDiagnostics(enabled bool, start func() (privatePressureListener, error)) (privatePressureListener, error) {
	if !enabled {
		return nil, nil
	}
	return start()
}

func closePrivatePressureListener(listener privatePressureListener) error {
	if listener == nil {
		return nil
	}
	return listener.Close()
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--cloud-function-worker" {
		os.Exit(api.RunCloudFunctionWorker(os.Stdin, os.Stdout))
	}

	// 解析命令行参数
	rotateKeys := flag.Bool("rotate-keys", false, "执行密钥轮换")
	confirm := flag.Bool("confirm", false, "确认执行密钥轮换")
	backupPath := flag.String("backup", config.GetKeyBackupDir(), "密钥备份路径")
	keepOld := flag.Bool("keep-old", false, "保留旧密钥备份")
	dryRun := flag.Bool("dry-run", false, "模拟运行密钥轮换")
	verifyKeys := flag.Bool("verify-keys", false, "验证密钥")
	rollbackKeys := flag.Bool("rollback-keys", false, "回滚密钥")
	rollbackPath := flag.String("rollback-path", "", "回滚备份路径")
	migrateKeys := flag.Bool("migrate-keys", false, "迁移现有密钥到加密存储")
	port := flag.String("port", "8080", "服务端口")
	flag.Parse()

	// 处理密钥迁移命令
	if *migrateKeys {
		if err := maintenance.MigrateExistingKeys(); err != nil {
			log.Fatalf("密钥迁移失败: %v", err)
		}
		log.Println("密钥迁移成功完成")
		os.Exit(0)
	}

	// 处理密钥轮换命令
	if *rotateKeys {
		if !*confirm {
			log.Println("警告: 密钥轮换将重新加密所有应用密钥")
			log.Println("请使用 --confirm 参数确认执行")
			log.Println("示例: main.exe --rotate-keys --confirm")
			os.Exit(1)
		}

		config := maintenance.KeyRotationConfig{
			Confirm:    *confirm,
			BackupPath: *backupPath,
			KeepOld:    *keepOld,
			DryRun:     *dryRun,
		}

		if err := maintenance.RotateKeys(config); err != nil {
			log.Fatalf("密钥轮换失败: %v", err)
		}
		log.Println("密钥轮换成功完成")
		os.Exit(0)
	}

	// 处理密钥验证命令
	if *verifyKeys {
		if err := maintenance.VerifyKeys(); err != nil {
			log.Fatalf("密钥验证失败: %v", err)
		}
		log.Println("密钥验证通过")
		os.Exit(0)
	}

	// 处理密钥回滚命令
	if *rollbackKeys {
		if *rollbackPath == "" {
			log.Println("错误: 回滚需要指定备份路径")
			log.Println("示例: main.exe --rollback-keys --rollback-path data/backups/keys/key_rotation_20250103_150405")
			os.Exit(1)
		}

		if err := maintenance.RollbackKeys(*rollbackPath); err != nil {
			log.Fatalf("密钥回滚失败: %v", err)
		}
		log.Println("密钥回滚成功完成")
		os.Exit(0)
	}
	// 加载配置文件
	if err := config.LoadConfig(config.GetDefaultConfigPath()); err != nil {
		log.Fatalf("加载配置文件失败: %v", err)
	}

	// 初始化日志系统（封装到 bootstrap，行为保持一致）
	_ = bootstrap.InitLogger()
	defer kit.SyncLogger()
	pressureConfig := pressuretest.LoadConfig()
	var privateDiagnostics privatePressureListener
	runtimeFailures := make(chan error, 3)

	installReady := bootstrap.CheckInstallStatus()

	// 设置 Gin 模式
	if err := bootstrap.InitGinMode(); err != nil {
		kit.SugaredLogger.Fatalf("Gin 运行模式配置无效: %v", err)
	}

	if installReady {
		if err := bootstrap.InitDataDirectories(); err != nil {
			kit.SugaredLogger.Warnf("[数据] 数据目录创建失败: %v", err)
		}

		if err := bootstrap.InitKeyPair(); err != nil {
			kit.SugaredLogger.Warnf("[安全] RSA 密钥初始化失败: %v (将使用内存密钥)", err)
		} else if config.GetAppEnvironment() == "development" {
			kit.SugaredLogger.Debug("[安全] RSA 密钥对初始化完成")
		}

		if err := bootstrap.InitDatabase(); err != nil {
			kit.SugaredLogger.Fatalf("[数据库] 初始化失败: %v", err)
		}
		if report, err := bootstrap.RunStartupSecurityDiagnostics(installReady); err != nil {
			kit.SugaredLogger.Fatalf("[安全] 生产安全预检失败: %v", err)
		} else if report.Production && !report.PreflightBypassed {
			if err := kit.ValidateSecretKey(); err != nil {
				kit.SugaredLogger.Fatalf("JWT 密钥验证失败: %v", err)
			}
			if config.GetLoggingLevel() == "debug" {
				kit.SugaredLogger.Debug("[安全] JWT 密钥验证通过")
			}
		}

		privateDiagnostics, pressureListenerErr := startPrivatePressureDiagnostics(
			pressureConfig.DiagnosticsEnabled,
			func() (privatePressureListener, error) {
				return pressuretest.StartDiagnosticsServer(pressureConfig.DiagnosticsToken)
			},
		)
		if pressureListenerErr != nil {
			kit.SugaredLogger.Fatalw("[压测] 私有压力诊断 listener 启动失败", "event", "pressure_listener_start_failed")
		}
		watchPrivatePressureListener("diagnostics", privateDiagnostics, func(err error) {
			reportListenerFailure(runtimeFailures, "diagnostics", err)
		})

		if err := bootstrap.RunStartupMigrations(); err != nil {
			kit.SugaredLogger.Fatalf("[安全] 启动迁移失败: %v", err)
		}
		if err := services.NewPaymentLimitService(services.DefaultPaymentLimitConfig, core.DB).RebuildCurrentBusinessDayReservations(time.Now()); err != nil {
			kit.SugaredLogger.Fatalf("[支付] 恢复支付限额预占失败: %v", err)
		}

		// 启动应用调度器（仅安装模式下启动，依赖数据库）
		bootstrap.StartAppSchedulers()

		// 初始化 IP 地区解析服务
		bootstrap.InitIPRegion()
	} else {
		kit.SugaredLogger.Warn("[安装] 系统尚未完成初始化，进入安装模式")
		if _, err := bootstrap.RunStartupSecurityDiagnostics(installReady); err != nil {
			kit.SugaredLogger.Fatalf("[安全] 生产安全预检失败: %v", err)
		}
	}

	// 初始化缓存、限流器、JWT 密钥、告警通道
	bootstrap.InitCache()
	bootstrap.InitRateLimiter()
	bootstrap.InitAlert()
	if err := bootstrap.InitQueue(); err != nil {
		kit.SugaredLogger.Fatalf("[队列] 初始化失败: %v", err)
	}
	if err := bootstrap.UpdateJWTSecret(); err != nil {
		kit.SugaredLogger.Fatalf("JWT 密钥验证失败: %v", err)
	}

	// 启动后台任务（JWT 清理、状态检查、Nonce 清理）
	bootstrap.StartBackgroundTasks()

	registerEmbeddedFrontendFS()

	r := gin.New()
	bootstrap.SetupMiddleware(r)
	bootstrap.RegisterRoutes(r)

	// 启动服务器（使用配置文件中的端口）
	// 从配置文件读取 host 和 port，支持外部访问
	serverHost := config.GetServerHost()
	if serverHost == "" {
		serverHost = "0.0.0.0" // 默认监听所有网卡，支持外部访问
	}

	// 确定端口
	portExplicitlySet := false
	flag.Visit(func(current *flag.Flag) {
		if current.Name == "port" {
			portExplicitlySet = true
		}
	})
	serverPort, err := resolveServerPort(config.GetServerPort(), *port, portExplicitlySet)
	if err != nil {
		log.Fatalf("无效的 --port 参数: %v", err)
	}

	// 检查 TLS 配置
	certFile, keyFile, tlsEnabled := config.GetTLSConfig()

	// 创建主服务器
	srv := newHTTPServer(fmt.Sprintf("%s:%d", serverHost, serverPort), r)
	var redirectServer *http.Server
	if tlsEnabled {
		httpPort := config.GetHTTPPort()
		redirectServer = newHTTPServer(fmt.Sprintf("%s:%d", serverHost, httpPort), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			target, err := httpsRedirectTarget(r)
			if err != nil {
				http.Error(w, "HTTPS redirect is not configured", http.StatusServiceUnavailable)
				return
			}
			http.Redirect(w, r, target, http.StatusPermanentRedirect) // #nosec G710 -- httpsRedirectTarget fixes the host to validated app.public_base_url
		}))
		bootstrap.RegisterAppLifecycle(bootstrap.NewHTTPServerLifecycle("https_redirect_server", redirectServer))
	}

	// 启动服务器（非阻塞）
	go func() {
		if api.IsChangelogManageEnabled() {
			kit.SugaredLogger.Infof("[系统] 更新日志编辑: 已启用 (%s)", api.GetChangelogManageFilePath())
		}

		if tlsEnabled {
			// ========== HTTPS 模式 ==========
			if config.GetLoggingLevel() == "debug" {
				kit.SugaredLogger.Debug("[TLS] 证书检测成功")
				kit.SugaredLogger.Debugf("[TLS] 证书文件: %s", certFile)
				kit.SugaredLogger.Debugf("[TLS] 私钥文件: %s", keyFile)
			}

			// 获取 TLS 最小版本
			minVersion := config.GetTLSMinVersion()
			if config.GetLoggingLevel() == "debug" {
				kit.SugaredLogger.Debugf("[TLS] 最小版本: TLS %s", minVersion)
			}

			// 启动 HTTP 到 HTTPS 重定向服务
			go func() {
				httpPort := config.GetHTTPPort()
				if config.GetLoggingLevel() == "debug" {
					kit.SugaredLogger.Debugf("[服务器] HTTP 重定向服务启动于 %s:%d -> HTTPS", serverHost, httpPort)
				}
				reportListenerFailure(runtimeFailures, "HTTP redirect", redirectServer.ListenAndServe())
			}()

			kit.SugaredLogger.Infof("[服务器] HTTPS 服务启动于 %s:%d", serverHost, serverPort)
			reportListenerFailure(runtimeFailures, "HTTPS", srv.ListenAndServeTLS(certFile, keyFile))
		} else {
			// ========== HTTP 模式 ==========
			if config.GetLoggingLevel() == "debug" {
				kit.SugaredLogger.Debug("[TLS] 未检测到证书，使用 HTTP 模式")
			}
			kit.SugaredLogger.Infof("[服务器] HTTP 服务启动于 %s:%d", serverHost, serverPort)
			reportListenerFailure(runtimeFailures, "HTTP", srv.ListenAndServe())
		}
	}()

	// ========== 优雅关闭 ==========
	// 监听系统信号
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(quit)
	_, listenerErr := shutdownTrigger(quit, runtimeFailures)
	if listenerErr != nil {
		kit.SugaredLogger.Errorw("[服务器] listener 异常停止，开始协调关闭", "event", "listener_serve_failed", "error", listenerErr)
	}

	kit.SugaredLogger.Info("[服务器] 正在关闭服务...")

	shutdownErr, lifecycleErr, drainErr, privateListenersCloseErr := shutdownApplication(
		func(ctx context.Context) error {
			lifecycleErr := bootstrap.StopAppSchedulers(ctx)
			if err := queue.Shutdown(); err != nil {
				kit.SugaredLogger.Warnf("[服务器] 关闭任务队列失败: %v", err)
			}
			return lifecycleErr
		},
		srv.Shutdown,
		services.DrainDeferredHeartbeatPersistence,
		func() error {
			return closePrivatePressureListener(privateDiagnostics)
		},
		services.CloseIPRegionService,
		func() {
			if core.DB != nil {
				if sqlDB, err := core.DB.DB(); err == nil {
					if closeErr := sqlDB.Close(); closeErr != nil {
						kit.SugaredLogger.Warnf("[服务器] 关闭数据库连接失败: %v", closeErr)
					}
				}
			}
		},
	)
	if shutdownErr != nil {
		kit.SugaredLogger.Warnf("[服务器] 强制关闭: %v", shutdownErr)
	}
	if lifecycleErr != nil {
		kit.SugaredLogger.Warnf("[服务器] 后台任务关闭失败: %v", lifecycleErr)
	}
	if drainErr != nil {
		kit.SugaredLogger.Warnf("[服务器] 延后心跳回写未在关闭期限内完成: %v", drainErr)
	}
	if privateListenersCloseErr != nil {
		kit.SugaredLogger.Warnw("[压测] 私有压力诊断 listener 关闭失败", "event", "pressure_listener_close_failed")
	}

	kit.SugaredLogger.Info("[服务器] 服务已关闭")
	if listenerErr != nil {
		kit.SyncLogger()
		os.Exit(1)
	}
}

func watchPrivatePressureListener(name string, listener privatePressureListener, onFailure func(error)) {
	if listener == nil {
		return
	}

	kit.SugaredLogger.Infow("[压测] 私有压力诊断 listener 已启动", "event", "pressure_listener_started", "listener", name, "address", "container_loopback")
	go func() {
		if err, ok := <-listener.ServeErrors(); ok && err != nil {
			if onFailure != nil {
				onFailure(err)
				return
			}
			kit.SugaredLogger.Errorw("[压测] 私有压力诊断 listener 异常停止", "event", "pressure_listener_serve_failed", "listener", name, "error", err)
		}
	}()
}
