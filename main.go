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
	"hexlm/internal/devseed"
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

func shutdownApplication(
	lifecycleShutdown func(context.Context) error,
	serverShutdown func(context.Context) error,
	closeDiagnostics func() error,
	closeIPRegion func(),
	closeDatabase func(),
) (shutdownErr, lifecycleErr, diagnosticsCloseErr error) {
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), shutdownBudget)
	if lifecycleShutdown != nil {
		lifecycleErr = lifecycleShutdown(shutdownCtx)
	}
	shutdownErr = serverShutdown(shutdownCtx)
	cancelShutdown()

	if closeDiagnostics != nil {
		diagnosticsCloseErr = closeDiagnostics()
	}
	if closeIPRegion != nil {
		closeIPRegion()
	}
	closeDatabase()
	return shutdownErr, lifecycleErr, diagnosticsCloseErr
}

const shutdownBudget = 30 * time.Second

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

type runtimeOptions struct {
	rotateKeys        bool
	confirm           bool
	backupPath        string
	keepOld           bool
	dryRun            bool
	verifyKeys        bool
	rollbackKeys      bool
	rollbackPath      string
	migrateKeys       bool
	initSecrets       bool
	seedDemo          bool
	port              string
	portExplicitlySet bool
}

func parseRuntimeOptions() runtimeOptions {
	options := runtimeOptions{}
	flag.BoolVar(&options.rotateKeys, "rotate-keys", false, "执行密钥轮换")
	flag.BoolVar(&options.confirm, "confirm", false, "确认执行密钥轮换")
	flag.StringVar(&options.backupPath, "backup", config.GetKeyBackupDir(), "密钥备份路径")
	flag.BoolVar(&options.keepOld, "keep-old", false, "保留旧密钥备份")
	flag.BoolVar(&options.dryRun, "dry-run", false, "模拟运行密钥轮换")
	flag.BoolVar(&options.verifyKeys, "verify-keys", false, "验证密钥")
	flag.BoolVar(&options.rollbackKeys, "rollback-keys", false, "回滚密钥")
	flag.StringVar(&options.rollbackPath, "rollback-path", "", "回滚备份路径")
	flag.BoolVar(&options.migrateKeys, "migrate-keys", false, "迁移现有密钥到加密存储")
	flag.BoolVar(&options.initSecrets, "init-secrets", false, "生成服务端秘密文件（仅限库里还没有口令哈希和密文的部署）")
	flag.BoolVar(&options.seedDemo, "seed-demo", false, "往已安装、还没有软件线的开发库里写入示例数据")
	flag.StringVar(&options.port, "port", "8080", "服务端口")
	flag.Parse()
	flag.Visit(func(current *flag.Flag) {
		if current.Name == "port" {
			options.portExplicitlySet = true
		}
	})
	return options
}

func runMaintenanceCommands(options runtimeOptions) bool {
	if options.initSecrets {
		runSecretsInit()
		return true
	}
	if options.migrateKeys || options.rotateKeys || options.verifyKeys || options.rollbackKeys {
		// The RSA private key file is sealed with the storage key.
		if err := kit.LoadServerSecrets(); err != nil {
			log.Fatalf("加载服务端秘密失败: %v", err)
		}
	}
	if options.migrateKeys {
		runKeyMigration()
		return true
	}
	if options.rotateKeys {
		runKeyRotation(options)
		return true
	}
	if options.verifyKeys {
		runKeyVerification()
		return true
	}
	if options.rollbackKeys {
		runKeyRollback(options.rollbackPath)
		return true
	}
	return false
}

// runSecretsInit writes a new secrets file for a deployment that never had one. It refuses to
// replace an existing file, because every hash and ciphertext depends on the one already there.
func runSecretsInit() {
	path := config.GetSecretsFilePath()
	if err := kit.InitServerSecretsFile(path); err != nil {
		if errors.Is(err, kit.ErrServerSecretsFileExists) {
			log.Fatalf("秘密文件已存在，拒绝覆盖: %s", path)
		}
		log.Fatalf("生成秘密文件失败: %v", err)
	}
	log.Printf("秘密文件已生成: %s", path)
	log.Println("请把它备份到数据库备份以外的地方；丢失后口令无法验证、密文无法解密")
	os.Exit(0)
}

func runKeyMigration() {
	if err := maintenance.MigrateExistingKeys(); err != nil {
		log.Fatalf("密钥迁移失败: %v", err)
	}
	log.Println("密钥迁移成功完成")
	os.Exit(0)
}

func runKeyRotation(options runtimeOptions) {
	if !options.confirm {
		log.Println("警告: 密钥轮换将重新加密所有应用密钥")
		log.Println("请使用 --confirm 参数确认执行")
		log.Println("示例: main.exe --rotate-keys --confirm")
		os.Exit(1)
	}
	rotation := maintenance.KeyRotationConfig{
		Confirm:    options.confirm,
		BackupPath: options.backupPath,
		KeepOld:    options.keepOld,
		DryRun:     options.dryRun,
	}
	if err := maintenance.RotateKeys(rotation); err != nil {
		log.Fatalf("密钥轮换失败: %v", err)
	}
	log.Println("密钥轮换成功完成")
	os.Exit(0)
}

func runKeyVerification() {
	if err := maintenance.VerifyKeys(); err != nil {
		log.Fatalf("密钥验证失败: %v", err)
	}
	log.Println("密钥验证通过")
	os.Exit(0)
}

func runKeyRollback(rollbackPath string) {
	if rollbackPath == "" {
		log.Println("错误: 回滚需要指定备份路径")
		log.Println("示例: main.exe --rollback-keys --rollback-path data/backups/keys/key_rotation_20250103_150405")
		os.Exit(1)
	}
	if err := maintenance.RollbackKeys(rollbackPath); err != nil {
		log.Fatalf("密钥回滚失败: %v", err)
	}
	log.Println("密钥回滚成功完成")
	os.Exit(0)
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--cloud-function-worker" {
		os.Exit(api.RunCloudFunctionWorker(os.Stdin, os.Stdout))
	}
	options := parseRuntimeOptions()
	if runMaintenanceCommands(options) {
		return
	}
	if err := config.LoadConfig(config.GetDefaultConfigPath()); err != nil {
		log.Fatalf("加载配置文件失败: %v", err)
	}
	if options.seedDemo {
		runDemoSeed()
		return
	}
	runApplication(options)
}

// runDemoSeed fills an installed development database with sample data and exits. It refuses a
// database that already has a software line. HEXLM_DEMO_AGENT_PASSWORD sets the sample agent's
// password; without it the agent gets a random one that is not shown.
func runDemoSeed() {
	_ = bootstrap.InitLogger()
	defer kit.SyncLogger()
	if !bootstrap.CheckInstallStatus() {
		log.Fatalf("系统尚未安装，先完成安装再生成示例数据")
	}
	if err := bootstrap.InitServerSecrets(); err != nil {
		log.Fatalf("加载服务端秘密失败: %v", err)
	}
	if err := bootstrap.InitKeyPair(); err != nil {
		log.Fatalf("初始化 RSA 密钥失败: %v", err)
	}
	if err := bootstrap.InitDatabase(); err != nil {
		log.Fatalf("初始化数据库失败: %v", err)
	}
	summary, err := devseed.Run(context.Background(), core.ActiveDB(), devseed.Options{AgentPassword: os.Getenv("HEXLM_DEMO_AGENT_PASSWORD")})
	if err != nil {
		log.Fatalf("生成示例数据失败: %v", err)
	}
	log.Printf("示例数据已生成（归属 %s）：软件线 %d 条、商品 %d 个、身份 %d 个、卡批次 %d 个、商城订单 %d 张、会话 %d 个",
		summary.Owner, summary.Lines, summary.Products, summary.Identities, summary.CardBatches, summary.ShopOrders, summary.Sessions)
	if summary.AgentPasswordGenerated {
		log.Printf("游商 %s 的口令是随机生成的，需要登录时在后台重置", devseed.DemoAgentUsername)
	}
}

func initializeRuntime(installReady bool, pressureConfig pressuretest.Config, runtimeFailures chan<- error) privatePressureListener {
	if err := bootstrap.InitGinMode(); err != nil {
		kit.SugaredLogger.Fatalf("Gin 运行模式配置无效: %v", err)
	}
	var privateDiagnostics privatePressureListener
	if installReady {
		privateDiagnostics = initializeInstalledRuntime(pressureConfig, runtimeFailures)
	} else {
		initializeInstallMode()
	}
	initializeSharedRuntime()
	return privateDiagnostics
}

func initializeInstalledRuntime(pressureConfig pressuretest.Config, runtimeFailures chan<- error) privatePressureListener {
	if err := bootstrap.InitServerSecrets(); err != nil {
		kit.SugaredLogger.Fatalf("[安全] 服务端秘密加载失败: %v", err)
	}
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
	if report, err := bootstrap.RunStartupSecurityDiagnostics(true); err != nil {
		kit.SugaredLogger.Fatalf("[安全] 生产安全预检失败: %v", err)
	} else if report.Production && !report.PreflightBypassed {
		validateProductionSecret()
	}

	privateDiagnostics, err := startPrivatePressureDiagnostics(
		pressureConfig.DiagnosticsEnabled,
		func() (privatePressureListener, error) {
			return pressuretest.StartDiagnosticsServer(pressureConfig.DiagnosticsToken)
		},
	)
	if err != nil {
		kit.SugaredLogger.Fatalw("[压测] 私有压力诊断 listener 启动失败", "event", "pressure_listener_start_failed")
	}
	watchPrivatePressureListener("diagnostics", privateDiagnostics, func(err error) {
		reportListenerFailure(runtimeFailures, "diagnostics", err)
	})
	if err := bootstrap.RunStartupMigrations(); err != nil {
		kit.SugaredLogger.Fatalf("[安全] 启动迁移失败: %v", err)
	}
	if err := services.NewPaymentLimitService(services.DefaultPaymentLimitConfig, core.ActiveDB()).RebuildCurrentBusinessDayReservations(time.Now()); err != nil {
		kit.SugaredLogger.Fatalf("[支付] 恢复支付限额预占失败: %v", err)
	}
	bootstrap.StartAppSchedulers()
	bootstrap.InitIPRegion()
	return privateDiagnostics
}

func validateProductionSecret() {
	if err := kit.ValidateSecretKey(); err != nil {
		kit.SugaredLogger.Fatalf("JWT 密钥验证失败: %v", err)
	}
	if config.GetLoggingLevel() == "debug" {
		kit.SugaredLogger.Debug("[安全] JWT 密钥验证通过")
	}
}

func initializeInstallMode() {
	kit.SugaredLogger.Warn("[安装] 系统尚未完成初始化，进入安装模式")
	if _, err := bootstrap.RunStartupSecurityDiagnostics(false); err != nil {
		kit.SugaredLogger.Fatalf("[安全] 生产安全预检失败: %v", err)
	}
}

func initializeSharedRuntime() {
	bootstrap.InitCache()
	bootstrap.InitRateLimiter()
	bootstrap.InitAlert()
	if err := bootstrap.InitQueue(); err != nil {
		kit.SugaredLogger.Fatalf("[队列] 初始化失败: %v", err)
	}
	if err := bootstrap.UpdateJWTSecret(); err != nil {
		kit.SugaredLogger.Fatalf("JWT 密钥验证失败: %v", err)
	}
	bootstrap.StartBackgroundTasks()
}

func runApplication(options runtimeOptions) {
	// 初始化日志系统（封装到 bootstrap，行为保持一致）
	_ = bootstrap.InitLogger()
	defer kit.SyncLogger()
	pressureConfig := pressuretest.LoadConfig()
	runtimeFailures := make(chan error, 3)

	installReady := bootstrap.CheckInstallStatus()
	privateDiagnostics := initializeRuntime(installReady, pressureConfig, runtimeFailures)

	registerEmbeddedFrontendFS()

	r := gin.New()
	bootstrap.SetupMiddleware(r)
	bootstrap.RegisterRoutes(r)

	servers, err := configureServers(r, options)
	if err != nil {
		log.Fatalf("无效的 --port 参数: %v", err)
	}
	serveConfiguredServers(servers, runtimeFailures)
	listenerErr := waitForShutdown(runtimeFailures)
	shutdownErr, lifecycleErr, privateListenersCloseErr := shutdownApplicationRuntime(servers, privateDiagnostics)
	reportShutdownResult(listenerErr, shutdownErr, lifecycleErr, privateListenersCloseErr)
}

type serverHandles struct {
	host           string
	port           int
	certFile       string
	keyFile        string
	tlsEnabled     bool
	server         *http.Server
	redirectServer *http.Server
}

func configureServers(handler http.Handler, options runtimeOptions) (serverHandles, error) {
	serverHost := config.GetServerHost()
	if serverHost == "" {
		serverHost = "0.0.0.0"
	}
	serverPort, err := resolveServerPort(config.GetServerPort(), options.port, options.portExplicitlySet)
	if err != nil {
		return serverHandles{}, err
	}
	certFile, keyFile, tlsEnabled := config.GetTLSConfig()
	servers := serverHandles{
		host:       serverHost,
		port:       serverPort,
		certFile:   certFile,
		keyFile:    keyFile,
		tlsEnabled: tlsEnabled,
		server:     newHTTPServer(fmt.Sprintf("%s:%d", serverHost, serverPort), handler),
	}
	if tlsEnabled {
		httpPort := config.GetHTTPPort()
		servers.redirectServer = newHTTPServer(fmt.Sprintf("%s:%d", serverHost, httpPort), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			target, err := httpsRedirectTarget(r)
			if err != nil {
				http.Error(w, "HTTPS redirect is not configured", http.StatusServiceUnavailable)
				return
			}
			http.Redirect(w, r, target, http.StatusPermanentRedirect) // #nosec G710 -- httpsRedirectTarget fixes the host to validated app.public_base_url
		}))
		bootstrap.RegisterAppLifecycle(bootstrap.NewHTTPServerLifecycle("https_redirect_server", servers.redirectServer))
	}
	return servers, nil
}

func serveConfiguredServers(servers serverHandles, failures chan<- error) {
	go func() {
		if api.IsChangelogManageEnabled() {
			kit.SugaredLogger.Infof("[系统] 更新日志编辑: 已启用 (%s)", api.GetChangelogManageFilePath())
		}
		if servers.tlsEnabled {
			serveTLSServers(servers, failures)
			return
		}
		if config.GetLoggingLevel() == "debug" {
			kit.SugaredLogger.Debug("[TLS] 未检测到证书，使用 HTTP 模式")
		}
		kit.SugaredLogger.Infof("[服务器] HTTP 服务启动于 %s:%d", servers.host, servers.port)
		reportListenerFailure(failures, "HTTP", servers.server.ListenAndServe())
	}()
}

func serveTLSServers(servers serverHandles, failures chan<- error) {
	if config.GetLoggingLevel() == "debug" {
		kit.SugaredLogger.Debug("[TLS] 证书检测成功")
		kit.SugaredLogger.Debugf("[TLS] 证书文件: %s", servers.certFile)
		kit.SugaredLogger.Debugf("[TLS] 私钥文件: %s", servers.keyFile)
	}
	if config.GetLoggingLevel() == "debug" {
		kit.SugaredLogger.Debugf("[TLS] 最小版本: TLS %s", config.GetTLSMinVersion())
	}
	go func() {
		httpPort := config.GetHTTPPort()
		if config.GetLoggingLevel() == "debug" {
			kit.SugaredLogger.Debugf("[服务器] HTTP 重定向服务启动于 %s:%d -> HTTPS", servers.host, httpPort)
		}
		reportListenerFailure(failures, "HTTP redirect", servers.redirectServer.ListenAndServe())
	}()
	kit.SugaredLogger.Infof("[服务器] HTTPS 服务启动于 %s:%d", servers.host, servers.port)
	reportListenerFailure(failures, "HTTPS", servers.server.ListenAndServeTLS(servers.certFile, servers.keyFile))
}

func waitForShutdown(failures <-chan error) error {
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(quit)
	_, listenerErr := shutdownTrigger(quit, failures)
	if listenerErr != nil {
		kit.SugaredLogger.Errorw("[服务器] listener 异常停止，开始协调关闭", "event", "listener_serve_failed", "error", listenerErr)
	}
	kit.SugaredLogger.Info("[服务器] 正在关闭服务...")
	return listenerErr
}

func shutdownApplicationRuntime(servers serverHandles, privateDiagnostics privatePressureListener) (error, error, error) {
	return shutdownApplication(
		func(ctx context.Context) error {
			lifecycleErr := bootstrap.StopAppSchedulers(ctx)
			if err := queue.Shutdown(); err != nil {
				kit.SugaredLogger.Warnf("[服务器] 关闭任务队列失败: %v", err)
			}
			return lifecycleErr
		},
		servers.server.Shutdown,
		func() error {
			return closePrivatePressureListener(privateDiagnostics)
		},
		services.CloseIPRegionService,
		closeDatabase,
	)
}

func closeDatabase() {
	db := core.ActiveDB()
	if db == nil {
		return
	}
	sqlDB, err := db.DB()
	if err != nil {
		return
	}
	if err := sqlDB.Close(); err != nil {
		kit.SugaredLogger.Warnf("[服务器] 关闭数据库连接失败: %v", err)
	}
}

func reportShutdownResult(listenerErr error, shutdownErr, lifecycleErr, privateListenersCloseErr error) {
	if shutdownErr != nil {
		kit.SugaredLogger.Warnf("[服务器] 强制关闭: %v", shutdownErr)
	}
	if lifecycleErr != nil {
		kit.SugaredLogger.Warnf("[服务器] 后台任务关闭失败: %v", lifecycleErr)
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
