// Package bootstrap 提供应用初始化的可组合函数
// 将 main.go 中的初始化逻辑拆分为可独立调用、可测试的函数
package bootstrap

import (
	"hexlm/config"
	"hexlm/database/core"
	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"
	"hexlm/internal/kit/queue"
	"hexlm/internal/services"
	"log"
	"os"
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

// DefaultConfig 返回默认配置
func DefaultConfig() Config {
	return Config{}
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
func InitGinMode() {
	ginMode := os.Getenv("GIN_MODE")
	if ginMode == "" {
		ginMode = "release"
	}
	gin.SetMode(ginMode)
}

// CheckInstallStatus 检查安装状态
// 返回是否已安装，以及是否需要继续初始化
func CheckInstallStatus() (installed bool) {
	installReady, _ := core.DetectInstallStatus()
	core.SetRuntimeInstalled(installReady)
	return installReady
}

// ValidateSecretKey 验证 JWT 密钥
func ValidateSecretKey() error {
	return kit.ValidateSecretKey()
}

// InitDataDirectories 初始化数据目录
func InitDataDirectories() error {
	return os.MkdirAll(config.GetDataDir(), 0755)
}

// InitKeyPair 初始化 RSA 密钥对
func InitKeyPair() error {
	return kit.InitKeyPair()
}

// InitDatabase 初始化数据库连接
func InitDatabase() error {
	return core.InitDatabase()
}

// InitCache 初始化缓存
func InitCache() {
	// 初始化核心缓存
	core.InitCache()
	kit.SetRateLimiterRedisClient(core.RedisClient, core.RedisEnabled)

	// 初始化全局缓存管理器；Redis 可用时复用 core.RedisClient，不可用时降级内存。
	if err := kit.InitCacheWithRedisClient(core.RedisClient, core.RedisEnabled); err != nil {
		kit.SugaredLogger.Warnf("[缓存] 初始化失败，使用内存缓存: %v", err)
	}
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
	if core.DB != nil {
		alert.ConfigureOutbox(systemWebhookAlertOutbox{
			service: services.NewSystemWebhookService(core.DB),
		})
	}
}

// InitQueue 初始化全局任务队列。
// 根据配置选择驱动（memory / sqlite），注册告警处理器。
func InitQueue() {
	driver := config.GetQueueDriver()
	workers := config.GetQueueWorkers()
	size := config.GetQueueSize()
	if err := queue.Init(driver, core.DB, workers, size); err != nil {
		kit.SugaredLogger.Warnf("[队列] 初始化失败: %v", err)
		return
	}
	// 注册队列处理器，使告警与客户端登录日志发送走队列
	alert.RegisterQueueHandler()
	services.RegisterClientLoginLogQueueHandler()
}

// InitIPRegion 初始化 IP 地区解析服务
func InitIPRegion() {
	if err := services.InitIPRegionService(); err != nil {
		kit.SugaredLogger.Warnf("[IP解析] ip2region 初始化失败: %v", err)
	}
}

// UpdateJWTSecret 更新 JWT 密钥
func UpdateJWTSecret() {
	kit.SecretKey = []byte(config.GetJWTSecret())
}
