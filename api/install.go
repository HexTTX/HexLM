/******************************************************************************
 *  File: api/install.go
 *  Description: HTTP API handlers for install, providing InstallStatusResponse and related types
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

package api

import (
	"hexlm/config"
	"hexlm/database/core"
	"hexlm/internal/kit"
	"hexlm/internal/services"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const installInitializationRetryMessage = "系统初始化失败，请重试"

type InstallStatusResponse struct {
	Installed    bool   `json:"installed"`
	Reason       string `json:"reason"`
	DatabaseType string `json:"database_type"`
	SQLitePath   string `json:"sqlite_path,omitempty"`
}

type InstallRequest struct {
	DatabaseType    string `json:"database_type" binding:"required,oneof=sqlite mysql postgres postgresql"`
	SQLitePath      string `json:"sqlite_path"`
	MySQLHost       string `json:"mysql_host"`
	MySQLPort       int    `json:"mysql_port"`
	MySQLUser       string `json:"mysql_user"`
	MySQLPass       string `json:"mysql_pass"`
	MySQLDB         string `json:"mysql_db"`
	PostgresHost    string `json:"postgres_host"`
	PostgresPort    int    `json:"postgres_port"`
	PostgresUser    string `json:"postgres_user"`
	PostgresPass    string `json:"postgres_pass"`
	PostgresDB      string `json:"postgres_db"`
	PostgresSSLMode string `json:"postgres_ssl_mode"`
	AdminUsername   string `json:"admin_username" binding:"required"`
	AdminPassword   string `json:"admin_password" binding:"required"`
	AdminEmail      string `json:"admin_email"`
	// 服务器配置
	ServerPort int `json:"server_port"`
	// Redis 配置
	RedisEnabled  bool   `json:"redis_enabled"`
	RedisAddr     string `json:"redis_addr"`
	RedisPassword string `json:"redis_password"`
	RedisDB       int    `json:"redis_db"`
}

var (
	installMu               sync.Mutex
	postInstallActivationMu sync.RWMutex
	postInstallActivation   func()
)

// SetPostInstallActivator registers a hook invoked after live web installation succeeds so
// database-dependent runtime subsystems can start immediately without a process restart.
func SetPostInstallActivator(fn func()) {
	postInstallActivationMu.Lock()
	postInstallActivation = fn
	postInstallActivationMu.Unlock()
}

func runPostInstallActivation() {
	postInstallActivationMu.RLock()
	fn := postInstallActivation
	postInstallActivationMu.RUnlock()
	if fn != nil {
		fn()
	}
}

func rejectCompletedInstallation(c *gin.Context) bool {
	if core.IsRuntimeInstalled() {
		c.JSON(http.StatusForbidden, gin.H{"error": "系统已完成安装，禁止重复安装"})
		return true
	}
	installed, _ := core.DetectInstallStatus()
	if !installed {
		return false
	}
	core.SetRuntimeInstalled(true)
	c.JSON(http.StatusForbidden, gin.H{"error": "系统已完成安装，禁止重复安装"})
	return true
}

func GetInstallStatus(c *gin.Context) {
	installed, reason := core.DetectInstallStatus()
	core.SetRuntimeInstalled(installed)
	databaseType := config.GetDatabaseType()
	response := InstallStatusResponse{
		Installed:    installed,
		Reason:       reason,
		DatabaseType: databaseType,
	}
	if strings.EqualFold(databaseType, "sqlite") {
		response.SQLitePath = configuredSQLitePath()
	}
	c.JSON(http.StatusOK, response)
}

func configuredSQLitePath() string {
	if cfg := config.Current(); cfg != nil {
		return strings.TrimSpace(cfg.Database.Path)
	}
	return strings.TrimSpace(config.DefaultConfig().Database.Path)
}

func SubmitInstall(c *gin.Context) {
	installMu.Lock()
	defer installMu.Unlock()

	if rejectCompletedInstallation(c) {
		return
	}

	var req InstallRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请检查安装参数是否正确"})
		return
	}

	cfg := config.DefaultConfig()
	// Stamp the running build version so installed config.yaml does not carry a stale default.
	cfg.App.Version = Version
	// Carry forward active listener, reverse-proxy, and runtime budget settings from startup env
	// so self-health probes and trusted-proxy handling stay aligned before the process restarts.
	inheritRuntimeServerSettings(cfg, config.Current())
	cfg.Database.AutoMigrate = false
	cfg.Database.AutoSeed = false
	cfg.Database.Type = req.DatabaseType
	cfg.Admin.Username = strings.TrimSpace(req.AdminUsername)
	cfg.Admin.Password = req.AdminPassword
	cfg.Admin.Email = strings.TrimSpace(req.AdminEmail)
	// Reuse a valid startup JWT_SECRET from the environment (e.g. Docker Compose .env) so the
	// first restart does not silently switch secrets and invalidate active sessions.
	if envSecret := strings.TrimSpace(os.Getenv("JWT_SECRET")); envSecret != "" && kit.ValidateSecretKeyValue(envSecret) == nil {
		cfg.JWT.Secret = envSecret
	} else {
		cfg.JWT.Secret = config.GenerateInstallJWTSecret()
	}
	cfg.JWT.Version = 1

	if cfg.Admin.Username == "" || cfg.Admin.Password == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "管理员账号和密码不能为空"})
		return
	}
	if err := kit.ValidateAccountPassword(cfg.Admin.Password); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if status, message := configureInstallDatabase(cfg, req); message != "" {
		c.JSON(status, gin.H{"error": message})
		return
	}

	configureInstallOptionalSettings(cfg, req)

	if err := core.TestDatabaseConnection(cfg.Database); err != nil {
		kit.Logger.Warn("database connection failed during install", zap.Error(err))
		c.JSON(http.StatusBadRequest, gin.H{"error": "数据库连接失败，请检查配置"})
		return
	}

	if err := kit.ValidateSecretKeyValue(cfg.JWT.Secret); err != nil {
		kit.Logger.Warn("jwt initialization failed during install", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": installInitializationRetryMessage})
		return
	}

	// Seeding already encrypts and hashes, so the secrets must exist before the database does.
	// A file left by an interrupted install is reused; replacing it would orphan that data.
	if err := kit.EnsureServerSecrets(); err != nil {
		kit.Logger.Error("server secrets initialization failed during install", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "服务端秘密文件生成失败，请检查配置目录的写权限"})
		return
	}

	if err := core.CreateInstallPending(); err != nil {
		kit.Logger.Error("failed to create install recovery marker", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": installInitializationRetryMessage})
		return
	}

	// Initialize from staged configuration; ConfigData remains unpublished.
	if err := core.InitDatabaseForInstall(cfg); err != nil {
		kit.Logger.Warn("database initialization failed during install", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "数据库初始化失败，请重试"})
		return
	}

	configPath := config.GetConfigPath()
	if configPath == "" {
		configPath = config.GetDefaultConfigPath()
	}
	if err := config.SaveFullConfigValue(configPath, cfg); err != nil {
		kit.Logger.Error("config file save failed after database init", zap.Error(err))
		core.CloseDatabase()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "配置文件保存失败，请检查文件权限"})
		return
	}

	// The completion marker is the durable commit point. Leave pending in place
	// and avoid publishing runtime state if it cannot be written.
	if err := core.CreateInstallLock(); err != nil {
		kit.Logger.Error("failed to create install completion marker", zap.Error(err))
		core.CloseDatabase()
		c.JSON(http.StatusInternalServerError, gin.H{"error": installInitializationRetryMessage})
		return
	}

	// Both durable stages and the completion marker succeeded; publish runtime
	// configuration only after the recovery boundary is durable.
	if err := config.PublishConfig(cfg, configPath); err != nil {
		kit.Logger.Error("failed to publish installed configuration", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": installInitializationRetryMessage})
		return
	}
	kit.SetSecretKey(cfg.JWT.Secret)
	if err := core.ClearInstallPending(); err != nil {
		kit.Logger.Warn("failed to clear install recovery marker", zap.Error(err))
	}

	installed, _ := core.DetectInstallStatus()
	core.SetRuntimeInstalled(installed)
	// Install mode skips IP region initialization at boot; load it once installation finishes so
	// admin sessions and audit logs resolve locations immediately without requiring a restart.
	if services.GetIPRegionService() == nil {
		if err := services.InitIPRegionService(); err != nil {
			kit.Logger.Warn("ip2region initialization failed after install", zap.Error(err))
		}
	}
	if installed {
		runPostInstallActivation()
	}
	c.JSON(http.StatusOK, gin.H{"message": "安装完成", "installed": installed})
}

func inheritRuntimeServerSettings(cfg, current *config.Config) {
	if cfg == nil || current == nil {
		return
	}
	if host := strings.TrimSpace(current.Server.Host); host != "" {
		cfg.Server.Host = host
	}
	if current.Server.Port > 0 && current.Server.Port <= 65535 {
		cfg.Server.Port = current.Server.Port
	}
	if proxyMode := strings.TrimSpace(current.Server.ProxyMode); proxyMode != "" {
		cfg.Server.ProxyMode = proxyMode
	}
	if len(current.Server.TrustedProxies) > 0 {
		cfg.Server.TrustedProxies = append([]string(nil), current.Server.TrustedProxies...)
	}
	if current.RateLimit.MemoryMaxEntries > 0 {
		cfg.RateLimit.MemoryMaxEntries = current.RateLimit.MemoryMaxEntries
	}
	if current.Admission.Argon2Pool > 0 {
		cfg.Admission.Argon2Pool = current.Admission.Argon2Pool
	}
}

func configureInstallDatabase(cfg *config.Config, req InstallRequest) (int, string) {
	databaseType := config.NormalizeDatabaseType(req.DatabaseType)
	cfg.Database.Type = databaseType
	switch databaseType {
	case "sqlite":
		return configureSQLiteDatabase(cfg, req)
	case "mysql":
		return configureMySQLDatabase(cfg, req)
	case "postgres":
		return configurePostgresDatabase(cfg, req)
	}
	return 0, ""
}

func configureSQLiteDatabase(cfg *config.Config, req InstallRequest) (int, string) {
	path := strings.TrimSpace(req.SQLitePath)
	if path == "" {
		path = configuredSQLitePath()
	}
	if path == "" {
		path = "data/hexlm.db"
	}
	cfg.Database.Path = path
	cfg.Database.Host, cfg.Database.Username, cfg.Database.Password, cfg.Database.Name = "", "", "", ""
	cfg.Database.Port = 0
	resolvedPath := config.ResolvePath(path)
	if dir := filepath.Dir(resolvedPath); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0750); err != nil {
			return http.StatusInternalServerError, "创建数据库目录失败"
		}
	}
	return 0, ""
}

func configureMySQLDatabase(cfg *config.Config, req InstallRequest) (int, string) {
	cfg.Database.Host = strings.TrimSpace(req.MySQLHost)
	cfg.Database.Port = req.MySQLPort
	cfg.Database.Username = strings.TrimSpace(req.MySQLUser)
	cfg.Database.Password = req.MySQLPass
	cfg.Database.Name = strings.TrimSpace(req.MySQLDB)
	cfg.Database.Path = ""
	if cfg.Database.Host == "" || cfg.Database.Username == "" || cfg.Database.Name == "" {
		return http.StatusBadRequest, "MySQL 连接信息不完整"
	}
	if cfg.Database.Port == 0 {
		cfg.Database.Port = 3306
	}
	return 0, ""
}

func configurePostgresDatabase(cfg *config.Config, req InstallRequest) (int, string) {
	cfg.Database.Host = strings.TrimSpace(req.PostgresHost)
	cfg.Database.Port = req.PostgresPort
	cfg.Database.Username = strings.TrimSpace(req.PostgresUser)
	cfg.Database.Password = req.PostgresPass
	cfg.Database.Name = strings.TrimSpace(req.PostgresDB)
	cfg.Database.SSLMode = strings.TrimSpace(req.PostgresSSLMode)
	cfg.Database.Path = ""
	if cfg.Database.Host == "" || cfg.Database.Username == "" || cfg.Database.Name == "" {
		return http.StatusBadRequest, "PostgreSQL 连接信息不完整"
	}
	if cfg.Database.Port == 0 {
		cfg.Database.Port = 5432
	}
	return 0, ""
}

func configureInstallOptionalSettings(cfg *config.Config, req InstallRequest) {
	if req.ServerPort > 0 && req.ServerPort <= 65535 {
		cfg.Server.Port = req.ServerPort
	}
	if !req.RedisEnabled {
		return
	}
	cfg.Redis.Enabled = true
	if req.RedisAddr != "" {
		cfg.Redis.Addr = strings.TrimSpace(req.RedisAddr)
	}
	if req.RedisPassword != "" {
		cfg.Redis.Password = req.RedisPassword
	}
	if req.RedisDB >= 0 {
		cfg.Redis.DB = req.RedisDB
	}
}
