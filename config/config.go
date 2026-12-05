/******************************************************************************
 *  File: config/config.go
 *  Description: Configuration for configuration, providing Config and related types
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

package config

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gopkg.in/yaml.v3"
)

// Config 应用配置
type Config struct {
	Server           ServerConfig           `yaml:"server"`
	Database         DatabaseConfig         `yaml:"database"`
	Redis            RedisConfig            `yaml:"redis"`
	MemoryCache      MemoryCacheConfig      `yaml:"memory_cache"`
	JWT              JWTConfig              `yaml:"jwt"`
	RateLimit        RateLimitConfig        `yaml:"rate_limit"`
	Logging          LoggingConfig          `yaml:"logging"`
	AuditLog         AuditLogConfig         `yaml:"audit_log"`
	CORS             CORSConfig             `yaml:"cors"`
	CSRF             CSRFConfig             `yaml:"csrf"`
	Security         SecurityConfig         `yaml:"security_headers"`
	Preflight        PreflightConfig        `yaml:"security_preflight"`
	App              AppConfig              `yaml:"app"`
	Password         PasswordConfig         `yaml:"password"`
	Admin            AdminConfig            `yaml:"admin"` // 管理员初始配置
	CardIssue        CardIssueConfig        `yaml:"card_issue"`
	StorePayment     StorePaymentConfig     `yaml:"store_payment"`
	Commission       CommissionConfig       `yaml:"commission"`
	StoreRate        StoreRateConfig        `yaml:"store_rate"`
	TerminalSession  TerminalSessionConfig  `yaml:"terminal_session"`
	TerminalProtocol TerminalProtocolConfig `yaml:"terminal_protocol"`
	Risk             RiskConfig             `yaml:"risk"`
	LogLifecycle     LogLifecycleConfig     `yaml:"log_lifecycle"`
	Admission        AdmissionConfig        `yaml:"admission"`
	TerminalAuth     TerminalAuthConfig     `yaml:"terminal_auth"`
	Reach            ReachConfig            `yaml:"reach"`
	PushMessage      PushMessageConfig      `yaml:"push_message"`
	VerifyCode       VerifyCodeConfig       `yaml:"verify_code"`
	CloudVar         CloudVarConfig         `yaml:"cloud_var"`
	LinkHost         LinkHostConfig         `yaml:"link_host"`
	FuncTicket       FuncTicketConfig       `yaml:"func_ticket"`
	DataHost         DataHostConfig         `yaml:"data_host"`
	Presign          PresignConfig          `yaml:"presign"`
	Deployment       DeploymentConfig       `yaml:"deployment"`
	CredHost         CredHostConfig         `yaml:"cred_host"`
	Telemetry        TelemetryConfig        `yaml:"telemetry"`
	EventDelivery    EventDeliveryConfig    `yaml:"event_delivery"`
	Alert            AlertConfig            `yaml:"alert"` // 运维告警通道
	Queue            QueueConfig            `yaml:"queue"` // 任务队列配置
}

// QueueConfig 任务队列配置
type QueueConfig struct {
	Driver  string `yaml:"driver"`  // "memory"（默认）或 "sqlite"
	Workers int    `yaml:"workers"` // worker 数量，默认 5
	Size    int    `yaml:"size"`    // 内存队列缓冲区大小，默认 100
}

// AlertConfig 运维告警配置（webhook 通知，默认关闭）
type AlertConfig struct {
	Enabled     bool   `yaml:"enabled"`      // 总开关
	WebhookURL  string `yaml:"webhook_url"`  // 目标 webhook（钉钉/飞书/企业微信/自建端点）
	Source      string `yaml:"source"`       // 告警来源标识，默认 "hexlm"
	DedupWindow int    `yaml:"dedup_window"` // 防抖窗口（秒），同 key 内只发一次，默认 900（15min）
	SendTimeout int    `yaml:"send_timeout"` // 单次 HTTP 发送超时（秒），默认 5
}

// ServerConfig 服务器配置
type ServerConfig struct {
	Port           int       `yaml:"port"`
	Host           string    `yaml:"host"`
	TLS            TLSConfig `yaml:"tls"`
	ProxyMode      string    `yaml:"proxy_mode"`
	TrustedProxies []string  `yaml:"trusted_proxies"`
	// 运行模式（debug/release）请使用环境变量 GIN_MODE 设置
	// 例如：export GIN_MODE=debug 或 export GIN_MODE=release
}

// TLSConfig TLS配置
type TLSConfig struct {
	Enabled          bool   `yaml:"enabled"`
	MinVersion       string `yaml:"min_version"`        // 最小TLS版本：1.2 或 1.3
	CertFile         string `yaml:"cert_file"`          // 证书文件路径
	KeyFile          string `yaml:"key_file"`           // 私钥文件路径
	AutoDetectDomain string `yaml:"auto_detect_domain"` // 自动检测证书的域名
	HTTPPort         int    `yaml:"http_port"`          // HTTP端口（用于重定向）
}

// DatabaseConfig 数据库配置
type DatabaseConfig struct {
	Type                string `yaml:"type"`
	Path                string `yaml:"path"`
	Host                string `yaml:"host"`
	Port                int    `yaml:"port"`
	Username            string `yaml:"username"`
	Password            string `yaml:"password"`
	Name                string `yaml:"name"`
	Charset             string `yaml:"charset"`
	SSLMode             string `yaml:"ssl_mode"`
	MaxIdleConns        int    `yaml:"max_idle_conns"`
	MaxOpenConns        int    `yaml:"max_open_conns"`
	SQLiteMaxOpenConns  int    `yaml:"sqlite_max_open_conns"`
	SQLiteJournalMode   string `yaml:"sqlite_journal_mode"`
	SQLiteBusyTimeoutMS int    `yaml:"sqlite_busy_timeout_ms"`
	SQLiteCacheSize     int    `yaml:"sqlite_cache_size"`
	ConnMaxLifetime     int    `yaml:"conn_max_lifetime"`
	ConnMaxIdleTime     int    `yaml:"conn_max_idle_time"`
	SlowQueryThreshold  int    `yaml:"slow_query_threshold"` // 慢查询阈值（毫秒）
	SlowQueryAlert      int    `yaml:"slow_query_alert"`     // 慢查询告警阈值（数量）
	SlowQueryWindow     int    `yaml:"slow_query_window"`    // 慢查询告警窗口期（秒）
	// 迁移控制
	AutoMigrate bool `yaml:"auto_migrate"` // 是否自动迁移（生产建议关闭）
	AutoSeed    bool `yaml:"auto_seed"`    // 是否自动种子数据（生产建议关闭）
}

// RedisConfig Redis配置
type RedisConfig struct {
	Enabled           bool   `yaml:"enabled"`
	Required          bool   `yaml:"required"` // 为 true 时生产预检要求 Redis 可连接，不允许内存回退
	Addr              string `yaml:"addr"`
	Password          string `yaml:"password"`
	DB                int    `yaml:"db"`
	DefaultExpiration int    `yaml:"default_expiration"` // 默认缓存过期时间（秒）
	PeakExpiration    int    `yaml:"peak_expiration"`    // 峰值在线人数缓存过期时间（秒）
}

// MemoryCacheConfig 内存缓存配置
type MemoryCacheConfig struct {
	MaxSize         int `yaml:"max_size"`         // 最大缓存项数量
	CleanupInterval int `yaml:"cleanup_interval"` // 清理间隔（秒）
}

// JWTConfig JWT配置
type JWTConfig struct {
	Secret             string `yaml:"secret"`
	Version            int    `yaml:"version"` // JWT secret 版本号
	AccessTokenExpire  int    `yaml:"access_token_expire"`
	RefreshTokenExpire int    `yaml:"refresh_token_expire"`
}

// RateLimitConfig 限流配置
type RateLimitConfig struct {
	Enabled               bool          `yaml:"enabled"`
	Login                 RateLimitItem `yaml:"login"`
	API                   RateLimitItem `yaml:"api"`
	MemoryMaxEntries      int           `yaml:"memory_max_entries"`
	MemoryEntryTTLSeconds int           `yaml:"memory_entry_ttl_seconds"`
	MemoryShards          int           `yaml:"memory_shards"`
}

// RateLimitItem 限流项
type RateLimitItem struct {
	Requests int `yaml:"requests"`
	Burst    int `yaml:"burst"`
}

// LoggingConfig 日志配置
type LoggingConfig struct {
	Enabled              bool   `yaml:"enabled"`
	Level                string `yaml:"level"`
	SlowRequestThreshold int    `yaml:"slow_request_threshold"`
	MaxSize              int    `yaml:"max_size"`    // 日志文件大小限制（MB）
	MaxBackups           int    `yaml:"max_backups"` // 日志备份保留数量
	MaxAge               int    `yaml:"max_age"`     // 日志保留时间（天）
	Compress             bool   `yaml:"compress"`    // 是否压缩旧日志文件
	Dir                  string `yaml:"dir"`         // 日志目录路径
}

// AuditLogConfig controls retention of database-backed authentication audit logs.
type AuditLogConfig struct {
	RetentionDays   int `yaml:"retention_days"`   // 保留天数；0 使用默认值，负数停用清理
	CleanupInterval int `yaml:"cleanup_interval"` // 清理间隔（秒）
}

// CORSConfig CORS配置
type CORSConfig struct {
	Enabled bool     `yaml:"enabled"`
	Origins []string `yaml:"origins"`
}

// CSRFConfig CSRF配置
type CSRFConfig struct {
	Enabled      bool   `yaml:"enabled"`
	SameSite     string `yaml:"same_site"`
	CookieSecure bool   `yaml:"cookie_secure"`
}

// SecurityConfig 安全响应头配置
type SecurityConfig struct {
	CSP  CSPConfig  `yaml:"csp"`
	HSTS HSTSConfig `yaml:"hsts"`
}

// PreflightConfig 生产安全预检配置
type PreflightConfig struct {
	Bypass       bool   `yaml:"bypass"`
	BypassReason string `yaml:"bypass_reason"`
}

// CSPConfig HTTP Content-Security-Policy 配置
type CSPConfig struct {
	Enabled           bool   `yaml:"enabled"`
	Policy            string `yaml:"policy"`
	DevelopmentPolicy string `yaml:"development_policy"`
}

// HSTSConfig HTTP Strict-Transport-Security 配置
type HSTSConfig struct {
	Enabled           bool `yaml:"enabled"`
	MaxAge            int  `yaml:"max_age"`
	IncludeSubDomains bool `yaml:"include_subdomains"`
	Preload           bool `yaml:"preload"`
	Force             bool `yaml:"force"`
}

// AppConfig 应用配置
type AppConfig struct {
	Name          string      `yaml:"name"`
	Version       string      `yaml:"version"`
	Environment   string      `yaml:"environment"`
	PublicBaseURL string      `yaml:"public_base_url"` // 外部公开访问地址，用于支付回调等服务端生成 URL
	IDPrefix      string      `yaml:"id_prefix"`       // 应用 ID 前缀
	Defaults      AppDefaults `yaml:"defaults"`        // 新建应用默认配置
}

// AppDefaults 新建应用默认配置
type AppDefaults struct {
	LoginMode         string `yaml:"login_mode"`          // 默认登录模式
	BillingMode       string `yaml:"billing_mode"`        // 默认计费模式
	Status            string `yaml:"status"`              // 默认状态
	MarketEnabled     bool   `yaml:"market_enabled"`      // 是否启用商城
	MarketAllowRefund bool   `yaml:"market_allow_refund"` // 是否允许退款
	PromotionEnabled  bool   `yaml:"promotion_enabled"`   // 是否启用推广
	AgentEnabled      bool   `yaml:"agent_enabled"`       // 是否启用代理商
	CloudEnabled      bool   `yaml:"cloud_enabled"`       // 是否启用云功能
}

// PasswordConfig 密码安全配置
type PasswordConfig struct {
	MinLength      int  `yaml:"min_length"`      // 密码最小长度
	BcryptCost     int  `yaml:"bcrypt_cost"`     // 新密码 bcrypt cost；0 使用默认值
	RequireUpper   bool `yaml:"require_upper"`   // 是否要求包含大写字母
	RequireLower   bool `yaml:"require_lower"`   // 是否要求包含小写字母
	RequireDigit   bool `yaml:"require_digit"`   // 是否要求包含数字
	RequireSpecial bool `yaml:"require_special"` // 是否要求包含特殊字符

	// KdfMemory is the Argon2id memory per end-user password hash, in MiB; 0 uses the default.
	// Every concurrent password check holds this much, so it must be sized with the login admission cap.
	KdfMemory int `yaml:"kdf_memory"`
	// KdfTime is the Argon2id pass count; 0 uses the default.
	KdfTime int `yaml:"kdf_time"`
}

// CardIssueConfig bounds the free trial cards a line can have outstanding.
type CardIssueConfig struct {
	// TrialCap is how many live trial cards one line may hold at once: not redeemed, not revoked
	// and not past their redemption deadline. It is counted per line; 0 uses the default.
	TrialCap int `yaml:"trial_cap"`
}

// CommissionConfig holds the timing of agent commissions.
type CommissionConfig struct {
	// GuardPeriodDays is how long a commission stays locked after its order is fulfilled, so a
	// refund in that time revokes it before anything is paid out; 0 uses the default.
	GuardPeriodDays int `yaml:"guard_period_days"`
}

// StorePaymentConfig holds the card redemption windows and the online payment timing and cap.
type StorePaymentConfig struct {
	// RedeemTTLPaidDays is how long a paid card stays redeemable after issue; 0 uses the default.
	RedeemTTLPaidDays int `yaml:"redeem_ttl_paid_days"`
	// RedeemTTLTrialDays is how long a trial card stays redeemable after issue; 0 uses the default.
	RedeemTTLTrialDays int `yaml:"redeem_ttl_trial_days"`
	// PayWindowMinutes is how long a payment stays open after the buyer picks a way to pay; the
	// channel's order expires with it. 0 uses the default.
	PayWindowMinutes int `yaml:"pay_window_minutes"`
	// QueryAfterMinutes is how long an open payment waits for its callback before it is asked
	// about; 0 uses the default.
	QueryAfterMinutes int `yaml:"query_after_minutes"`
	// BuyerDayCap is how much one buyer may pay on one line in a day, in yuan. Left out it is the
	// default; 0 means no cap.
	BuyerDayCap *int64 `yaml:"buyer_day_cap"`
}

// TerminalSessionConfig holds the platform-wide terminal session parameters.
type TerminalSessionConfig struct {
	// HeartbeatInterval is how often a terminal sends a keepalive, in seconds. A session with no
	// heartbeat for twice this long counts as offline. 0 uses the default.
	HeartbeatInterval int `yaml:"heartbeat_interval"`
	// SessionTTL is how long a session stays alive after its last heartbeat, in seconds. 0 uses
	// the default.
	SessionTTL int `yaml:"session_ttl"`
	// ReissueTTL is how long a device chain lasts before the terminal must authenticate from
	// scratch again, in seconds, for lines that do not set their own. 0 uses the default.
	ReissueTTL int `yaml:"reissue_ttl"`
	// TTLJitterPercent spreads session, chain and hard expiries by a random 0 to N percent, so
	// sessions opened together after a cold start do not fall due together. 0 uses the default.
	TTLJitterPercent int `yaml:"ttl_jitter_percent"`
	// ReissueReplaySeconds is how long a resent session rebuild gets the first answer again
	// instead of being judged a stolen key. 0 uses the default.
	ReissueReplaySeconds int `yaml:"reissue_replay_seconds"`
}

// AdminConfig 管理员初始配置（首次安装时使用）
type AdminConfig struct {
	Username string `yaml:"username"`
	Password string `yaml:"password"`
	Email    string `yaml:"email"`
}

var (
	ConfigData         *Config
	ConfigPath         string
	ConfigFileExists   bool
	randomSecretReader io.Reader = rand.Reader
	configMu           sync.RWMutex
	jwtPersistenceMu   sync.Mutex
)

// Current returns the active configuration snapshot under a read lock.
// Runtime config updates always publish a freshly cloned *Config via PublishConfig
// or SetCurrent, so callers can safely read fields from the returned snapshot.
func Current() *Config {
	configMu.RLock()
	cfg := ConfigData
	configMu.RUnlock()
	return cfg
}

// CurrentPath returns the active configuration file path under a read lock.
func CurrentPath() string {
	configMu.RLock()
	p := ConfigPath
	configMu.RUnlock()
	return p
}

// SetCurrent atomically replaces the active configuration pointer.
func SetCurrent(cfg *Config) {
	configMu.Lock()
	ConfigData = cfg
	configMu.Unlock()
}

// UpdateDatabaseType replaces the published configuration with a copy whose Database.Type is dbType.
func UpdateDatabaseType(dbType string) {
	configMu.Lock()
	defer configMu.Unlock()
	if ConfigData == nil {
		return
	}
	copied := *ConfigData
	copied.Database.Type = dbType
	ConfigData = &copied
}

func normalizeConfigPath(configPath string) string {
	if configPath == "" {
		return ""
	}

	absPath, err := filepath.Abs(configPath)
	if err != nil {
		return configPath
	}
	return absPath
}

func getFallbackConfigDir() string {
	if exePath, err := os.Executable(); err == nil {
		return filepath.Dir(exePath)
	}
	if wd, err := os.Getwd(); err == nil {
		return wd
	}
	return "."
}

// GetConfigDir 返回当前配置文件所在目录
func GetConfigDir() string {
	cfgPath := CurrentPath()
	if cfgPath != "" {
		return filepath.Dir(cfgPath)
	}
	return getFallbackConfigDir()
}

// GetDefaultConfigPath 返回默认配置文件路径
func GetDefaultConfigPath() string {
	if configPath := os.Getenv("CONFIG_PATH"); configPath != "" {
		return configPath
	}
	return filepath.Join(getFallbackConfigDir(), "config.yaml")
}

// GetExecutableDir 返回当前可执行文件目录
func GetExecutableDir() string {
	return getFallbackConfigDir()
}

// ResolvePath 将相对路径解析为基于配置目录的稳定路径
func ResolvePath(path string) string {
	if path == "" {
		return ""
	}
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(GetConfigDir(), path)
}

// ResolveAssetPath returns a path under the immutable application assets directory.
// Runtime data remains relative to CONFIG_PATH, while assets should stay next to
// the source tree or installed binary.
func ResolveAssetPath(name string) string {
	if name == "" {
		return ""
	}
	if filepath.IsAbs(name) {
		return name
	}

	if assetDir := strings.TrimSpace(os.Getenv("ASSET_DIR")); assetDir != "" {
		candidate, ok := resolveAssetCandidate(assetDir, name)
		if !ok {
			return ""
		}
		return candidate
	}

	candidates := []string{}
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Join(wd, "assets"))
	}
	candidates = append(candidates,
		filepath.Join(GetConfigDir(), "assets"),
		filepath.Join(GetExecutableDir(), "assets"),
	)

	for _, dir := range candidates {
		candidate, ok := resolveAssetCandidate(dir, name)
		if !ok {
			return ""
		}
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}

	if len(candidates) > 0 {
		candidate, ok := resolveAssetCandidate(candidates[0], name)
		if !ok {
			return ""
		}
		return candidate
	}
	candidate, ok := resolveAssetCandidate("assets", name)
	if !ok {
		return ""
	}
	return candidate
}

func resolveAssetCandidate(dir, name string) (string, bool) {
	base := filepath.Clean(dir)
	candidate := filepath.Clean(filepath.Join(base, name)) // #nosec G703 -- containment is checked before the candidate is used.
	relative, err := filepath.Rel(base, candidate)
	if err != nil || filepath.IsAbs(relative) || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", false
	}
	return candidate, true
}

// LoadConfig 加载配置文件
func LoadConfig(configPath string) error {
	normalizedPath := normalizeConfigPath(configPath)

	if _, err := os.Stat(normalizedPath); os.IsNotExist(err) {
		cfg := DefaultConfig()
		applyEnvOverrides(cfg)
		configMu.Lock()
		ConfigPath = normalizedPath
		ConfigData = cfg
		ConfigFileExists = false
		configMu.Unlock()
		return nil
	}

	data, err := os.ReadFile(normalizedPath) // #nosec G304 -- startup configuration path is selected by the local operator
	if err != nil {
		return fmt.Errorf("读取配置文件失败: %w", err)
	}

	loaded := *DefaultConfig()
	if err := yaml.Unmarshal(data, &loaded); err != nil {
		return fmt.Errorf("解析配置文件失败: %w", err)
	}

	cfg := &loaded
	envJWTSecretSet := strings.TrimSpace(os.Getenv("JWT_SECRET")) != ""
	// 应用环境变量覆盖；后续默认密钥处理以最终环境为准。
	applyEnvOverrides(cfg)

	if cfg.JWT.Secret == "" || cfg.JWT.Secret == "HexLm-Secret-Key-Change-Me" {
		if !strings.EqualFold(cfg.App.Environment, "production") {
			newSecret := generateRandomSecret()
			cfg.JWT.Secret = newSecret
			cfg.JWT.Version = 1
			if err := persistJWTConfig(normalizedPath, cfg); err != nil {
				fmt.Printf("警告：已生成新的 JWT 密钥，但保存到配置文件失败: %v\n", err)
			} else {
				fmt.Printf("已自动生成新的 JWT 密钥并保存到配置文件\n")
			}
		}
	} else if cfg.JWT.Version <= 0 {
		cfg.JWT.Version = 1
		// Never write an environment-supplied JWT_SECRET back into config.yaml.
		if !envJWTSecretSet {
			if err := persistJWTConfig(normalizedPath, cfg); err != nil {
				return fmt.Errorf("保存 JWT 密钥版本失败: %w", err)
			}
		}
	}

	configMu.Lock()
	ConfigPath = normalizedPath
	ConfigData = cfg
	ConfigFileExists = true
	configMu.Unlock()

	return nil
}

// applyEnvOverrides 应用环境变量覆盖配置
// 环境变量优先级高于配置文件
func applyEnvOverrides(cfg *Config) {
	applyDatabaseEnvOverrides(cfg)
	applyRedisEnvOverrides(cfg)
	applyAuthEnvOverrides(cfg)
	applyAlertEnvOverrides(cfg)
	applyQueueEnvOverrides(cfg)
	applyServerEnvOverrides(cfg)
	applyLoggingEnvOverrides(cfg)
	applyAuditLogEnvOverrides(cfg)
	applyAppEnvOverrides(cfg)
	applyAdmissionEnvOverrides(cfg)
	applyPreflightEnvOverrides(cfg)
}

func applyDatabaseEnvOverrides(cfg *Config) {
	applyStringEnv("DB_TYPE", &cfg.Database.Type)
	applyStringEnv("DB_PATH", &cfg.Database.Path)
	applyStringEnv("DB_HOST", &cfg.Database.Host)
	applyPortEnv("DB_PORT", &cfg.Database.Port)
	applyStringEnv("DB_USERNAME", &cfg.Database.Username)
	applyStringEnv("DB_PASSWORD", &cfg.Database.Password)
	applyStringEnv("DB_NAME", &cfg.Database.Name)
	applyStringEnv("DB_CHARSET", &cfg.Database.Charset)
	applyStringEnv("DB_SSL_MODE", &cfg.Database.SSLMode)
	applyPositiveIntEnv("DB_MAX_IDLE_CONNS", &cfg.Database.MaxIdleConns)
	applyPositiveIntEnv("DB_MAX_OPEN_CONNS", &cfg.Database.MaxOpenConns)
	applyPositiveIntEnv("DB_CONN_MAX_LIFETIME", &cfg.Database.ConnMaxLifetime)
	applyPositiveIntEnv("DB_CONN_MAX_IDLE_TIME", &cfg.Database.ConnMaxIdleTime)
	applyBoolEnv("DB_AUTO_MIGRATE", &cfg.Database.AutoMigrate)
	applyBoolEnv("DB_AUTO_SEED", &cfg.Database.AutoSeed)
}

func applyRedisEnvOverrides(cfg *Config) {
	applyBoolEnv("REDIS_ENABLED", &cfg.Redis.Enabled)
	applyBoolEnv("REDIS_REQUIRED", &cfg.Redis.Required)
	applyStringEnv("REDIS_ADDR", &cfg.Redis.Addr)
	applyStringEnv("REDIS_PASSWORD", &cfg.Redis.Password)
	applyIntEnv("REDIS_DB", &cfg.Redis.DB)
	applyStringEnv("DEPLOYMENT_SHAPE", &cfg.Deployment.Shape)
}

func applyAuthEnvOverrides(cfg *Config) {
	applyStringEnv("JWT_SECRET", &cfg.JWT.Secret)
	applyIntEnv("JWT_ACCESS_TOKEN_EXPIRE", &cfg.JWT.AccessTokenExpire)
	applyIntEnv("JWT_REFRESH_TOKEN_EXPIRE", &cfg.JWT.RefreshTokenExpire)
	applyIntEnv("BCRYPT_COST", &cfg.Password.BcryptCost)
	applyTransformedStringEnv("CSRF_SAME_SITE", &cfg.CSRF.SameSite, func(value string) string {
		return strings.ToLower(strings.TrimSpace(value))
	})
	applyBoolEnv("CSRF_COOKIE_SECURE", &cfg.CSRF.CookieSecure)
}

func applyAuditLogEnvOverrides(cfg *Config) {
	applyIntEnv("AUDIT_LOG_RETENTION_DAYS", &cfg.AuditLog.RetentionDays)
	applyPositiveIntEnv("AUDIT_LOG_CLEANUP_INTERVAL", &cfg.AuditLog.CleanupInterval)
}

func applyAlertEnvOverrides(cfg *Config) {
	applyBoolEnv("ALERT_ENABLED", &cfg.Alert.Enabled)
	applyStringEnv("ALERT_WEBHOOK_URL", &cfg.Alert.WebhookURL)
	applyStringEnv("ALERT_SOURCE", &cfg.Alert.Source)
	applyIntEnv("ALERT_DEDUP_WINDOW", &cfg.Alert.DedupWindow)
	applyIntEnv("ALERT_SEND_TIMEOUT", &cfg.Alert.SendTimeout)
}

func applyQueueEnvOverrides(cfg *Config) {
	applyStringEnv("QUEUE_DRIVER", &cfg.Queue.Driver)
	applyIntEnv("QUEUE_WORKERS", &cfg.Queue.Workers)
	applyIntEnv("QUEUE_SIZE", &cfg.Queue.Size)
}

func applyServerEnvOverrides(cfg *Config) {
	applyPortEnv("SERVER_PORT", &cfg.Server.Port)
	applyStringEnv("SERVER_HOST", &cfg.Server.Host)
	applyStringEnv("SERVER_PROXY_MODE", &cfg.Server.ProxyMode)
	applyStringSliceEnv("SERVER_TRUSTED_PROXIES", &cfg.Server.TrustedProxies)
}

func applyLoggingEnvOverrides(cfg *Config) {
	applyStringEnv("LOG_LEVEL", &cfg.Logging.Level)
}

func applyAppEnvOverrides(cfg *Config) {
	applyStringEnv("APP_ENV", &cfg.App.Environment)
	applyTransformedStringEnv("APP_PUBLIC_BASE_URL", &cfg.App.PublicBaseURL, func(value string) string {
		return strings.TrimRight(value, "/")
	})
}

func applyAdmissionEnvOverrides(cfg *Config) {
	applyPositiveIntEnv("ADMISSION_ARGON2_POOL", &cfg.Admission.Argon2Pool)
	applyPositiveIntEnv("RATE_LIMIT_MEMORY_MAX_ENTRIES", &cfg.RateLimit.MemoryMaxEntries)
}

func applyPreflightEnvOverrides(cfg *Config) {
	applyBoolEnv("SECURITY_PREFLIGHT_BYPASS", &cfg.Preflight.Bypass)
	applyBoolEnv("PRODUCTION_SECURITY_PREFLIGHT_BYPASS", &cfg.Preflight.Bypass)
	applyStringEnv("SECURITY_PREFLIGHT_BYPASS_REASON", &cfg.Preflight.BypassReason)
	applyStringEnv("PRODUCTION_SECURITY_PREFLIGHT_BYPASS_REASON", &cfg.Preflight.BypassReason)
}

func applyStringEnv(name string, target *string) {
	if value := os.Getenv(name); value != "" {
		*target = value
	}
}

func applyTransformedStringEnv(name string, target *string, transform func(string) string) {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		*target = transform(value)
	}
}

func applyIntEnv(name string, target *int) {
	if value := os.Getenv(name); value != "" {
		if parsed, err := parseInt(value); err == nil {
			*target = parsed
		}
	}
}

func applyPositiveIntEnv(name string, target *int) {
	if value := os.Getenv(name); value != "" {
		if parsed, err := parseInt(value); err == nil && parsed > 0 {
			*target = parsed
		}
	}
}

func applyPortEnv(name string, target *int) {
	if value := os.Getenv(name); value != "" {
		if parsed, err := parsePort(value); err == nil {
			*target = parsed
		}
	}
}

func applyBoolEnv(name string, target *bool) {
	if value := os.Getenv(name); value != "" {
		if parsed, err := parseBool(value); err == nil {
			*target = parsed
		}
	}
}

func applyStringSliceEnv(name string, target *[]string) {
	if value, exists := os.LookupEnv(name); exists {
		*target = splitCommaSeparated(value)
	}
}

// parsePort 解析端口号
func parsePort(s string) (int, error) {
	port, err := strconv.Atoi(s)
	if err != nil {
		return 0, err
	}
	if port < 1 || port > 65535 {
		return 0, fmt.Errorf("invalid port number: %d", port)
	}
	return port, nil
}

// parseInt 解析整数
func parseInt(s string) (int, error) {
	return strconv.Atoi(s)
}

func parseBool(s string) (bool, error) {
	return strconv.ParseBool(s)
}

// generateRandomSecret 生成 32 字节的随机密钥（Base64 编码）
func generateRandomSecret() string {
	b := make([]byte, 32)
	if _, err := io.ReadFull(randomSecretReader, b); err != nil {
		panic(fmt.Sprintf("generate JWT secret: secure random source failed: %v", err))
	}
	return base64.StdEncoding.EncodeToString(b)
}

// GenerateInstallJWTSecret 为安装流程生成 JWT 密钥
func GenerateInstallJWTSecret() string {
	return generateRandomSecret()
}

// saveConfig 保存配置到文件（只更新 JWT secret 和 version 字段，保留注释）
func saveConfig(configPath string) error {
	cfg := Current()
	if cfg == nil {
		return fmt.Errorf("配置未初始化")
	}
	if err := persistJWTConfig(configPath, cfg); err != nil {
		return err
	}

	configMu.Lock()
	ConfigFileExists = true
	configMu.Unlock()
	return nil
}

func cloneConfig(cfg *Config) (*Config, error) {
	if cfg == nil {
		return nil, fmt.Errorf("配置未初始化")
	}
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return nil, fmt.Errorf("序列化配置失败: %w", err)
	}
	var clone Config
	if err := yaml.Unmarshal(data, &clone); err != nil {
		return nil, fmt.Errorf("复制配置失败: %w", err)
	}
	return &clone, nil
}

func persistJWTConfig(configPath string, cfg *Config) error {
	configPath = normalizeConfigPath(configPath)
	if configPath == "" {
		return fmt.Errorf("配置路径未设置")
	}
	data, err := os.ReadFile(configPath) // #nosec G304 -- explicit configuration path is selected by the local operator
	if err != nil {
		if !os.IsNotExist(err) {
			return fmt.Errorf("读取配置文件失败: %w", err)
		}
		data, err = yaml.Marshal(cfg)
		if err != nil {
			return fmt.Errorf("序列化配置失败: %w", err)
		}
	} else {
		var document yaml.Node
		if err := yaml.Unmarshal(data, &document); err != nil {
			return fmt.Errorf("解析配置文件失败: %w", err)
		}
		if err := updateJWTNode(&document, cfg.JWT); err != nil {
			return err
		}
		data, err = yaml.Marshal(&document)
		if err != nil {
			return fmt.Errorf("序列化配置失败: %w", err)
		}
	}
	if err := writeSecretConfigFile(configPath, data); err != nil {
		return fmt.Errorf("写入配置文件失败: %w", err)
	}
	return nil
}

func updateJWTNode(document *yaml.Node, jwtCfg JWTConfig) error {
	if document == nil || len(document.Content) == 0 {
		return fmt.Errorf("配置文件为空")
	}
	root := document.Content[0]
	if root.Kind != yaml.MappingNode {
		return fmt.Errorf("配置根节点必须是映射")
	}
	var jwtNode *yaml.Node
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == "jwt" {
			jwtNode = root.Content[i+1]
			break
		}
	}
	if jwtNode == nil {
		key := &yaml.Node{Kind: yaml.ScalarNode, Value: "jwt"}
		jwtNode = &yaml.Node{Kind: yaml.MappingNode}
		root.Content = append(root.Content, key, jwtNode)
	}
	if jwtNode.Kind != yaml.MappingNode {
		return fmt.Errorf("jwt 配置必须是映射")
	}
	setYAMLMappingScalar(jwtNode, "secret", jwtCfg.Secret)
	setYAMLMappingScalar(jwtNode, "version", strconv.Itoa(jwtCfg.Version))
	return nil
}

func setYAMLMappingScalar(mapping *yaml.Node, name, value string) {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == name {
			mapping.Content[i+1].Kind = yaml.ScalarNode
			mapping.Content[i+1].Tag = "!!str"
			if name == "version" {
				mapping.Content[i+1].Tag = "!!int"
			}
			mapping.Content[i+1].Value = value
			return
		}
	}
	key := &yaml.Node{Kind: yaml.ScalarNode, Value: name}
	val := &yaml.Node{Kind: yaml.ScalarNode, Value: value, Tag: "!!str"}
	if name == "version" {
		val.Tag = "!!int"
	}
	mapping.Content = append(mapping.Content, key, val)
}

// SaveFullConfig 完整写入配置文件
func SaveFullConfig(configPath string) error {
	cfg := Current()
	if cfg == nil {
		return fmt.Errorf("配置未初始化")
	}
	if err := SaveFullConfigValue(configPath, cfg); err != nil {
		return err
	}
	configMu.Lock()
	ConfigPath = normalizeConfigPath(configPath)
	ConfigFileExists = true
	configMu.Unlock()
	return nil
}

// SaveFullConfigValue serializes a staged configuration without publishing it
// as the process-wide runtime configuration.
func SaveFullConfigValue(configPath string, cfg *Config) error {
	if cfg == nil {
		return fmt.Errorf("配置未初始化")
	}

	configPath = normalizeConfigPath(configPath)
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("序列化配置失败: %w", err)
	}

	if err := writeSecretConfigFile(configPath, data); err != nil {
		return fmt.Errorf("写入配置文件失败: %w", err)
	}

	return nil
}

// PublishConfig commits a previously persisted staged configuration to runtime.
func PublishConfig(cfg *Config, configPath string) error {
	if cfg == nil {
		return fmt.Errorf("配置未初始化")
	}
	configMu.Lock()
	ConfigData = cfg
	ConfigPath = normalizeConfigPath(configPath)
	ConfigFileExists = true
	configMu.Unlock()
	return nil
}

func writeSecretConfigFile(configPath string, data []byte) error {
	// #nosec G703 -- configPath is chosen by the local startup/install operator; arbitrary paths are intentionally supported.
	dir := filepath.Dir(configPath)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".hexlm-config-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer func() { _ = os.Remove(tmpPath) }()
	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, configPath); err != nil {
		// Windows cannot rename over an existing file. The target is replaced
		// only after the staged file is complete and closed.
		if removeErr := os.Remove(configPath); removeErr != nil && !os.IsNotExist(removeErr) {
			return err
		}
		if renameErr := os.Rename(tmpPath, configPath); renameErr != nil {
			return renameErr
		}
	}
	if err := os.Chmod(configPath, 0600); err != nil {
		return err
	}
	return nil
}

// DefaultConfig 返回默认配置
func DefaultConfig() *Config {
	defaultBuyerDayCap := int64(DefaultBuyerDayCapYuan)
	return &Config{
		Server:      ServerConfig{Port: 8080, Host: "0.0.0.0", ProxyMode: "direct", TLS: TLSConfig{Enabled: false, MinVersion: "1.2", HTTPPort: 80}},
		Database:    DatabaseConfig{Type: "sqlite", Path: "data/hexlm.db", Host: "", Port: 0, Charset: "utf8mb4", SSLMode: "require", SQLiteMaxOpenConns: 1, SQLiteJournalMode: "WAL", SQLiteBusyTimeoutMS: 5000, SQLiteCacheSize: -20000, SlowQueryThreshold: 500, SlowQueryAlert: 10, SlowQueryWindow: 300, AutoMigrate: false, AutoSeed: false},
		Redis:       RedisConfig{Enabled: false, Required: false, Addr: "localhost:6379", Password: "", DB: 0},
		MemoryCache: MemoryCacheConfig{MaxSize: 10000, CleanupInterval: 60},
		JWT:         JWTConfig{Secret: "", Version: 1, AccessTokenExpire: 7200, RefreshTokenExpire: 604800},
		RateLimit:   RateLimitConfig{Enabled: true, Login: RateLimitItem{Requests: 5, Burst: 10}, MemoryEntryTTLSeconds: 300, MemoryShards: 32},
		Logging:     LoggingConfig{Enabled: true, Level: "info", SlowRequestThreshold: 1000, MaxSize: 100, MaxBackups: 10, MaxAge: 30, Compress: true, Dir: "logs"},
		AuditLog:    AuditLogConfig{RetentionDays: 90, CleanupInterval: 24 * 60 * 60},
		CORS:        CORSConfig{Enabled: true, Origins: []string{"http://localhost:5173", "http://127.0.0.1:5173"}},
		CSRF:        CSRFConfig{Enabled: false, SameSite: "lax", CookieSecure: true},
		Security: SecurityConfig{
			CSP: CSPConfig{
				Enabled:           true,
				Policy:            "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob: https:; font-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'",
				DevelopmentPolicy: "default-src 'self'; script-src 'self' 'unsafe-inline' 'unsafe-eval'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self'; connect-src 'self' ws://localhost:* wss://localhost:* ws://127.0.0.1:* wss://127.0.0.1:*; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'",
			},
			HSTS: HSTSConfig{
				Enabled:           true,
				MaxAge:            31536000,
				IncludeSubDomains: false,
				Preload:           false,
				Force:             false,
			},
		},
		Preflight:  PreflightConfig{Bypass: false, BypassReason: ""},
		App:        AppConfig{Name: "HexLM", Version: "3.8.3", Environment: "production", PublicBaseURL: "", IDPrefix: "Hex", Defaults: AppDefaults{LoginMode: "account,card", BillingMode: "time", Status: "active", MarketEnabled: true, MarketAllowRefund: false, PromotionEnabled: true, AgentEnabled: true, CloudEnabled: true}},
		Password:   PasswordConfig{BcryptCost: 10, KdfMemory: DefaultKdfMemoryMiB, KdfTime: DefaultKdfTime},
		Admin:      AdminConfig{},
		CardIssue:  CardIssueConfig{TrialCap: DefaultTrialCap},
		Commission: CommissionConfig{GuardPeriodDays: DefaultGuardPeriodDays},
		StorePayment: StorePaymentConfig{
			RedeemTTLPaidDays: DefaultRedeemTTLPaidDays, RedeemTTLTrialDays: DefaultRedeemTTLTrialDays,
			PayWindowMinutes: DefaultPayWindowMinutes, QueryAfterMinutes: DefaultQueryAfterMinutes,
			BuyerDayCap: &defaultBuyerDayCap,
		},
		StoreRate: StoreRateConfig{
			OrderPerMinute:         DefaultStoreOrderPerMinute,
			PayPerMinute:           DefaultStorePayPerMinute,
			LookupMissPer10Minutes: DefaultStoreLookupMissPer10Min,
			SharedExitMultiplier:   DefaultStoreSharedExitMultiplier,
		},
		TerminalSession: TerminalSessionConfig{
			HeartbeatInterval:    DefaultTerminalHeartbeatIntervalSeconds,
			SessionTTL:           DefaultTerminalSessionTTLSeconds,
			ReissueTTL:           DefaultTerminalReissueTTLSeconds,
			TTLJitterPercent:     DefaultTerminalTTLJitterPercent,
			ReissueReplaySeconds: DefaultTerminalReissueReplaySeconds,
		},
		TerminalProtocol: TerminalProtocolConfig{
			SourcePerMinute:     DefaultTerminalRatePerMinute,
			SourceBurst:         DefaultTerminalRateBurst,
			SessionPerMinute:    DefaultTerminalRatePerMinute,
			SessionBurst:        DefaultTerminalRateBurst,
			SessionPerMinuteMax: DefaultTerminalSessionRateMax,
			TimeWindowSeconds:   DefaultTerminalTimeWindowSeconds,
			DedupeTTLSeconds:    DefaultTerminalDedupeTTLSeconds,
			SizeCapBytes:        DefaultTerminalSizeCapBytes,
			UnzipCapBytes:       DefaultTerminalUnzipCapBytes,
			BootTimeWindowHours: DefaultTerminalBootWindowHours,
			OpIDTTLHours:        DefaultTerminalOpIDTTLHours,
		},
		Admission: AdmissionConfig{
			AdmitCapAccount:  DefaultAdmitCapAccount,
			AdmitCapLookup:   DefaultAdmitCapLookup,
			TrialAdmit:       DefaultTrialAdmit,
			Argon2Pool:       DefaultArgon2Pool,
			PoolCap:          DefaultAdmissionPoolCap,
			PerLine:          DefaultAdmissionPerLine,
			JitterCapSeconds: DefaultAdmissionJitterSeconds,
			RetryBaseSeconds: DefaultAdmissionRetryBase,
		},
		TerminalAuth: TerminalAuthConfig{
			BackoffWindowSeconds:    DefaultBackoffWindowSeconds,
			BackoffSourceThreshold:  DefaultBackoffSourceThreshold,
			BackoffAccountThreshold: DefaultBackoffAccountThreshold,
			BackoffBaseSeconds:      DefaultBackoffBaseSeconds,
			BackoffMaxSeconds:       DefaultBackoffMaxSeconds,
			MissFloorMS:             DefaultMissFloorMS,
			AuthWindowSeconds:       DefaultAuthWindowSeconds,
		},
		Risk: RiskConfig{
			AnomalyStreak: DefaultRiskAnomalyStreak, SrcGateFactor: DefaultRiskSrcGateFactor, ThrottleFactor: DefaultRiskThrottleFactor,
			NotifyHours: DefaultRiskNotifyHours, ThrottleHours: DefaultRiskThrottleHours,
			RestrictHours: DefaultRiskRestrictHours, DropHours: DefaultRiskDropHours,
			SignalRetentionDays: DefaultRiskSignalRetentionDays, TSkewCapSeconds: DefaultRiskTSkewCapSeconds,
			DeviceCap: DefaultRiskDeviceCap, PatternWindowSeconds: DefaultRiskPatternWindowSeconds,
			TrustDecayDays: DefaultRiskTrustDecayDays, Score: DefaultRiskScore, Signals: DefaultRiskSignals,
		},
		LogLifecycle: LogLifecycleConfig{SeatLogDays: DefaultSeatLogDays},
		Reach: ReachConfig{
			PromoPerDay: DefaultReachPromoPerDay, QuietDays: DefaultReachQuietDays,
			ExpiryLeadHours: DefaultReachExpiryLeadHours, FreezeLeadHours: DefaultReachFreezeLeadHours,
		},
		PushMessage: PushMessageConfig{
			MaxChars: DefaultPushMaxChars, MaxPending: DefaultPushMaxPending,
			ManualTTLDays: DefaultPushManualTTLDays, RetentionDays: DefaultPushRetentionDays,
		},
		VerifyCode: VerifyCodeConfig{DailyCap: DefaultVerifyCodeDailyCap},
		CloudVar: CloudVarConfig{
			MaxUserKeys: DefaultCloudVarMaxUserKeys, MaxUserValueBytes: DefaultCloudVarMaxUserValueBytes,
			MaxLineKeys: DefaultCloudVarMaxLineKeys, MaxLineValueBytes: DefaultCloudVarMaxLineValueBytes,
			MaxKeyChars: DefaultCloudVarMaxKeyChars, MaxFetchKeys: DefaultCloudVarMaxFetchKeys,
		},
		LinkHost: LinkHostConfig{MaxEntries: DefaultLinkHostMaxEntries, MaxURLChars: DefaultLinkHostMaxURLChars},
		FuncTicket: FuncTicketConfig{
			TTLSeconds:         DefaultFuncTicketTTLSeconds,
			RenewBeforeSeconds: DefaultFuncTicketRenewBeforeSeconds,
			MaxFunctions:       DefaultFuncMaxFunctions,
		},
		DataHost: DataHostConfig{
			Root:           DefaultDataHostRoot,
			MaxFileBytes:   DefaultDataHostMaxFileBytes,
			MaxUserBytes:   DefaultDataHostMaxUserBytes,
			MaxUserObjects: DefaultDataHostMaxUserObjects,
			MaxLineBytes:   DefaultDataHostMaxLineBytes,
		},
		Presign: PresignConfig{
			TTLSeconds:   DefaultPresignTTLSeconds,
			MaxTransfers: DefaultPresignMaxTransfers,
		},
		Deployment: DeploymentConfig{
			BreakerThreshold:    DefaultBreakerThreshold,
			BreakerWaitSeconds:  DefaultBreakerWaitSeconds,
			BreakerProbeSeconds: DefaultBreakerProbeSeconds,
		},
		CredHost: CredHostConfig{
			MaxEntries: DefaultCredHostMaxEntries, MaxFields: DefaultCredHostMaxFields,
			MaxNameChars: DefaultCredHostMaxNameChars, MaxEntryBytes: DefaultCredHostMaxEntryBytes,
		},
		Telemetry: TelemetryConfig{
			MaxBatch: DefaultTelemetryMaxBatch, MaxNameChars: DefaultTelemetryMaxNameChars,
			MaxValueChars: DefaultTelemetryMaxValueChars, MaxExtraFields: DefaultTelemetryMaxExtraFields,
			MaxEventTypes: DefaultTelemetryMaxEventTypes, RetentionDays: DefaultTelemetryRetentionDays,
		},
		EventDelivery: EventDeliveryConfig{
			RetryMax: DefaultEventRetryMax, TimeoutSeconds: DefaultEventTimeoutSeconds, QueueCap: DefaultEventQueueCap,
			BreakerFailures: DefaultEventBreakerFailures, BreakerProbeSeconds: DefaultEventBreakerProbeSeconds,
			DoneKeepDays: DefaultEventDoneKeepDays, DeadKeepDays: DefaultEventDeadKeepDays,
		},
		Alert: AlertConfig{Enabled: false, WebhookURL: "", Source: "hexlm", DedupWindow: 900, SendTimeout: 5},
		Queue: QueueConfig{Driver: "memory", Workers: 5, Size: 100},
	}
}

// GetServerPort 获取服务器端口
func GetServerPort() int {
	cfg := Current()
	if cfg != nil {
		return cfg.Server.Port
	}
	return 8080
}

// GetServerHost 获取服务器监听地址
// 默认返回 "0.0.0.0" 以支持外部访问
func GetServerHost() string {
	cfg := Current()
	if cfg != nil && cfg.Server.Host != "" {
		return cfg.Server.Host
	}
	return "0.0.0.0"
}

// GetServerProxyMode returns a supported proxy mode, failing safely to direct.
func GetServerProxyMode() string {
	cfg := Current()
	mode := "direct"
	if cfg != nil {
		mode = strings.ToLower(strings.TrimSpace(cfg.Server.ProxyMode))
	}
	switch mode {
	case "auto", "nginx", "caddy", "direct":
		return mode
	default:
		return "direct"
	}
}

// GetServerTrustedProxies returns a normalized copy of configured proxy CIDRs.
func GetServerTrustedProxies() []string {
	cfg := Current()
	if cfg == nil {
		return nil
	}
	return splitCommaSeparated(strings.Join(cfg.Server.TrustedProxies, ","))
}

func splitCommaSeparated(value string) []string {
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if normalized := strings.TrimSpace(part); normalized != "" {
			result = append(result, normalized)
		}
	}
	return result
}

// GetDatabaseConfig 获取数据库配置
func GetDatabaseConfig() DatabaseConfig {
	cfg := Current()
	var dbConfig DatabaseConfig
	if cfg != nil {
		dbConfig = cfg.Database
	} else {
		dbConfig = DefaultConfig().Database
	}

	dbConfig.Type = NormalizeDatabaseType(dbConfig.Type)
	if dbConfig.Type == "sqlite" {
		dbConfig.Path = ResolvePath(dbConfig.Path)
	}
	return dbConfig
}

// NormalizeDatabaseType 将数据库类型标准化为内部使用的驱动名。
func NormalizeDatabaseType(dbType string) string {
	switch strings.ToLower(strings.TrimSpace(dbType)) {
	case "", "sqlite":
		return "sqlite"
	case "mysql":
		return "mysql"
	case "postgres", "postgresql":
		return "postgres"
	case "auto":
		return "auto"
	default:
		return strings.ToLower(strings.TrimSpace(dbType))
	}
}

// GetDatabaseType 获取数据库类型
func GetDatabaseType() string {
	cfg := Current()
	if cfg != nil && cfg.Database.Type != "" {
		return NormalizeDatabaseType(cfg.Database.Type)
	}
	return "sqlite"
}

// GetDatabasePath 获取数据库路径
func GetDatabasePath() string {
	return GetDatabaseConfig().Path
}

// GetDatabaseCharset 获取数据库字符集
func GetDatabaseCharset() string {
	cfg := Current()
	if cfg != nil && cfg.Database.Charset != "" {
		return cfg.Database.Charset
	}
	return "utf8mb4"
}

// GetDatabaseMaxIdleConns 获取最大空闲连接数
func GetDatabaseMaxIdleConns() int {
	cfg := Current()
	if cfg != nil {
		return cfg.Database.MaxIdleConns
	}
	return 10 // 默认 10，适合中小型应用
}

// GetDatabaseMaxOpenConns 获取最大打开连接数
func GetDatabaseMaxOpenConns() int {
	cfg := Current()
	if cfg != nil {
		return cfg.Database.MaxOpenConns
	}
	return 50 // 默认 50，适合中小型应用
}

// GetDatabaseConnMaxLifetime 获取连接最大生命周期
func GetDatabaseConnMaxLifetime() time.Duration {
	cfg := Current()
	if cfg != nil {
		return time.Duration(cfg.Database.ConnMaxLifetime) * time.Second
	}
	return 2 * time.Hour // 默认 2 小时
}

// GetDatabaseConnMaxIdleTime 获取连接最大空闲时间
func GetDatabaseConnMaxIdleTime() time.Duration {
	cfg := Current()
	if cfg != nil {
		return time.Duration(cfg.Database.ConnMaxIdleTime) * time.Second
	}
	return 10 * time.Minute
}

// GetDatabaseSlowQueryThreshold 获取慢查询阈值（毫秒）
func GetDatabaseSlowQueryThreshold() int {
	cfg := Current()
	if cfg != nil {
		return cfg.Database.SlowQueryThreshold
	}
	return 500 // 默认 500 毫秒
}

// GetDatabaseSlowQueryAlert 获取慢查询告警阈值（数量）
func GetDatabaseSlowQueryAlert() int {
	cfg := Current()
	if cfg != nil {
		return cfg.Database.SlowQueryAlert
	}
	return 10 // 默认 10 个慢查询
}

// GetDatabaseSlowQueryWindow 获取慢查询告警窗口期（秒）
func GetDatabaseSlowQueryWindow() int {
	cfg := Current()
	if cfg != nil {
		return cfg.Database.SlowQueryWindow
	}
	return 300 // 默认 5 分钟（300秒）
}

// GetDatabaseAutoMigrate 获取是否自动迁移（默认关闭，生产环境应通过 dbmigrate 执行）
func GetDatabaseAutoMigrate() bool {
	cfg := Current()
	if cfg != nil {
		return cfg.Database.AutoMigrate
	}
	return false
}

// GetDatabaseAutoSeed 获取是否自动种子数据（默认关闭）
func GetDatabaseAutoSeed() bool {
	cfg := Current()
	if cfg != nil {
		return cfg.Database.AutoSeed
	}
	return false
}

// GetSecurityConfig 获取安全响应头配置
func GetSecurityConfig() SecurityConfig {
	cfg := Current()
	defaults := DefaultConfig().Security
	if cfg == nil {
		return defaults
	}

	security := cfg.Security
	if security.CSP.Policy == "" {
		security.CSP.Policy = defaults.CSP.Policy
	}
	if security.CSP.DevelopmentPolicy == "" {
		security.CSP.DevelopmentPolicy = defaults.CSP.DevelopmentPolicy
	}
	if security.HSTS.MaxAge <= 0 {
		security.HSTS.MaxAge = defaults.HSTS.MaxAge
	}
	return security
}

// GetSecurityPreflightBypass 获取是否显式绕过生产安全预检。
func GetSecurityPreflightBypass() bool {
	cfg := Current()
	if cfg != nil {
		return cfg.Preflight.Bypass
	}
	return false
}

// GetSecurityPreflightBypassReason 获取生产安全预检绕过原因。
func GetSecurityPreflightBypassReason() string {
	cfg := Current()
	if cfg != nil {
		return cfg.Preflight.BypassReason
	}
	return ""
}

// IsRedisEnabled 检查Redis是否启用
func IsRedisEnabled() bool {
	cfg := Current()
	if cfg != nil {
		return cfg.Redis.Enabled
	}
	return false
}

// IsRedisRequired 检查当前部署是否要求 Redis 必须可用。
func IsRedisRequired() bool {
	cfg := Current()
	if cfg != nil {
		return cfg.Redis.Required
	}
	return false
}

// GetRedisAddr 获取Redis地址
func GetRedisAddr() string {
	cfg := Current()
	if cfg != nil {
		return cfg.Redis.Addr
	}
	return "localhost:6379"
}

// GetRedisPassword 获取Redis密码
func GetRedisPassword() string {
	cfg := Current()
	if cfg != nil {
		return cfg.Redis.Password
	}
	return ""
}

// GetRedisDB 获取Redis数据库
func GetRedisDB() int {
	cfg := Current()
	if cfg != nil {
		return cfg.Redis.DB
	}
	return 0
}

// GetMemoryCacheMaxSize 获取内存缓存最大项数
func GetMemoryCacheMaxSize() int {
	cfg := Current()
	if cfg != nil {
		return cfg.MemoryCache.MaxSize
	}
	return 10000 // 默认 10000 项
}

// GetMemoryCacheCleanupInterval 获取内存缓存清理间隔
func GetMemoryCacheCleanupInterval() time.Duration {
	cfg := Current()
	if cfg != nil {
		interval := time.Duration(cfg.MemoryCache.CleanupInterval) * time.Second
		if interval > 0 {
			return interval
		}
	}
	return 1 * time.Minute // 默认 1 分钟
}

// GetAuditLogRetentionDays returns the database authentication-log retention
// window. A negative configured value explicitly disables cleanup; zero uses
// the safe default for backwards-compatible configuration files.
func GetAuditLogRetentionDays() int {
	cfg := Current()
	if cfg != nil {
		if cfg.AuditLog.RetentionDays < 0 {
			return 0
		}
		if cfg.AuditLog.RetentionDays > 0 {
			return cfg.AuditLog.RetentionDays
		}
	}
	return 90
}

// GetAuditLogCleanupInterval returns the database authentication-log cleanup interval.
func GetAuditLogCleanupInterval() time.Duration {
	cfg := Current()
	if cfg != nil && cfg.AuditLog.CleanupInterval > 0 {
		return time.Duration(cfg.AuditLog.CleanupInterval) * time.Second
	}
	return 24 * time.Hour
}

// GetBcryptCost returns the validated cost for newly generated bcrypt hashes.
// Existing hashes carry their own cost and are verified independently.
func GetBcryptCost() int {
	cfg := Current()
	if cfg != nil && cfg.Password.BcryptCost >= bcrypt.MinCost && cfg.Password.BcryptCost <= bcrypt.MaxCost {
		return cfg.Password.BcryptCost
	}
	return bcrypt.DefaultCost
}

// Argon2id defaults and the bounds a configured value must stay within.
const (
	DefaultKdfMemoryMiB = 32
	DefaultKdfTime      = 3
	minKdfMemoryMiB     = 8
	maxKdfMemoryMiB     = 1024
	minKdfTime          = 1
	maxKdfTime          = 10
)

// GetPasswordKdfMemoryKiB returns the Argon2id memory for new end-user password hashes in KiB.
// Out-of-range values fall back to the default rather than producing a weak or unrunnable hash.
func GetPasswordKdfMemoryKiB() uint32 {
	cfg := Current()
	memory := DefaultKdfMemoryMiB
	if cfg != nil && cfg.Password.KdfMemory >= minKdfMemoryMiB && cfg.Password.KdfMemory <= maxKdfMemoryMiB {
		memory = cfg.Password.KdfMemory
	}
	return uint32(memory) * 1024
}

// GetPasswordKdfTime returns the Argon2id pass count for new end-user password hashes.
func GetPasswordKdfTime() uint32 {
	cfg := Current()
	if cfg != nil && cfg.Password.KdfTime >= minKdfTime && cfg.Password.KdfTime <= maxKdfTime {
		return uint32(cfg.Password.KdfTime)
	}
	return DefaultKdfTime
}

// MaxPasswordKdfMemoryKiB caps the memory a stored hash may ask for, so a corrupted row cannot
// make verification allocate without bound.
func MaxPasswordKdfMemoryKiB() uint32 {
	return maxKdfMemoryMiB * 1024
}

// MaxPasswordKdfTime caps the pass count a stored hash may ask for.
func MaxPasswordKdfTime() uint32 {
	return maxKdfTime
}

// Card issue defaults and the bounds a configured value must stay within.
const (
	DefaultTrialCap           = 200
	DefaultRedeemTTLPaidDays  = 90
	DefaultRedeemTTLTrialDays = 7
	maxTrialCap               = 100000
	maxRedeemTTLDays          = 3650
)

// GetTrialCap returns how many live trial cards one line may hold at once.
func GetTrialCap() int {
	cfg := Current()
	if cfg != nil && cfg.CardIssue.TrialCap >= 1 && cfg.CardIssue.TrialCap <= maxTrialCap {
		return cfg.CardIssue.TrialCap
	}
	return DefaultTrialCap
}

// Commission guard period default and bound, in days (PR GuardPeriod).
const (
	DefaultGuardPeriodDays = 30
	maxGuardPeriodDays     = 365
)

// GetCommissionGuardPeriod returns how long a commission stays locked after its order is fulfilled.
func GetCommissionGuardPeriod() time.Duration {
	cfg := Current()
	days := DefaultGuardPeriodDays
	if cfg != nil && cfg.Commission.GuardPeriodDays >= 1 && cfg.Commission.GuardPeriodDays <= maxGuardPeriodDays {
		days = cfg.Commission.GuardPeriodDays
	}
	return time.Duration(days) * 24 * time.Hour
}

// Terminal heartbeat interval bounds, in seconds.
const (
	DefaultTerminalHeartbeatIntervalSeconds = 120
	maxTerminalHeartbeatIntervalSeconds     = 3600
)

// GetTerminalHeartbeatInterval returns the platform heartbeat interval of terminal sessions.
func GetTerminalHeartbeatInterval() time.Duration {
	cfg := Current()
	seconds := DefaultTerminalHeartbeatIntervalSeconds
	if cfg != nil {
		if configured := cfg.TerminalSession.HeartbeatInterval; configured >= 1 && configured <= maxTerminalHeartbeatIntervalSeconds {
			seconds = configured
		}
	}
	return time.Duration(seconds) * time.Second
}

// Terminal session lifetime bounds, in seconds.
const (
	DefaultTerminalSessionTTLSeconds = 360
	maxTerminalSessionTTLSeconds     = 24 * 3600
)

// GetTerminalSessionTTL returns how long a terminal session lives after its last heartbeat.
func GetTerminalSessionTTL() time.Duration {
	cfg := Current()
	seconds := DefaultTerminalSessionTTLSeconds
	if cfg != nil {
		if configured := cfg.TerminalSession.SessionTTL; configured >= 1 && configured <= maxTerminalSessionTTLSeconds {
			seconds = configured
		}
	}
	return time.Duration(seconds) * time.Second
}

// CheckTerminalSessionTiming compares the session lifetime with the heartbeat interval. A
// lifetime no longer than one interval ends live sessions between two heartbeats, which is an
// error; one shorter than two intervals ends them after a single lost heartbeat, which is a
// warning.
func CheckTerminalSessionTiming() (warning string, err error) {
	ttl, beat := GetTerminalSessionTTL(), GetTerminalHeartbeatInterval()
	switch {
	case ttl <= beat:
		return "", fmt.Errorf("terminal_session.session_ttl (%s) must be longer than heartbeat_interval (%s)", ttl, beat)
	case ttl < 2*beat:
		return fmt.Sprintf("terminal_session.session_ttl (%s) is shorter than two heartbeat intervals (%s); one lost heartbeat ends a session", ttl, 2*beat), nil
	}
	return "", nil
}

// Terminal device chain lifetime bounds, in seconds; a line may override the default within them.
const (
	DefaultTerminalReissueTTLSeconds = 30 * 24 * 3600
	MinTerminalReissueTTLSeconds     = 3600
	MaxTerminalReissueTTLSeconds     = 365 * 24 * 3600
)

// GetTerminalReissueTTL returns the platform default lifetime of a terminal device chain.
func GetTerminalReissueTTL() time.Duration {
	cfg := Current()
	seconds := DefaultTerminalReissueTTLSeconds
	if cfg != nil {
		if configured := cfg.TerminalSession.ReissueTTL; configured >= MinTerminalReissueTTLSeconds && configured <= MaxTerminalReissueTTLSeconds {
			seconds = configured
		}
	}
	return time.Duration(seconds) * time.Second
}

// Terminal expiry jitter bounds, in percent of the lifetime.
const (
	DefaultTerminalTTLJitterPercent = 10
	maxTerminalTTLJitterPercent     = 50
)

// GetTerminalTTLJitterPercent returns the largest random share added to terminal expiries.
func GetTerminalTTLJitterPercent() int {
	cfg := Current()
	if cfg != nil {
		if configured := cfg.TerminalSession.TTLJitterPercent; configured >= 1 && configured <= maxTerminalTTLJitterPercent {
			return configured
		}
	}
	return DefaultTerminalTTLJitterPercent
}

// GetRedeemTTL returns how long a newly issued card stays redeemable.
func GetRedeemTTL(trial bool) time.Duration {
	cfg := Current()
	days := DefaultRedeemTTLPaidDays
	configured := 0
	if trial {
		days = DefaultRedeemTTLTrialDays
	}
	if cfg != nil {
		configured = cfg.StorePayment.RedeemTTLPaidDays
		if trial {
			configured = cfg.StorePayment.RedeemTTLTrialDays
		}
	}
	if configured >= 1 && configured <= maxRedeemTTLDays {
		days = configured
	}
	return time.Duration(days) * 24 * time.Hour
}

// Payment timing and cap defaults and the bounds a configured value must stay within.
const (
	DefaultPayWindowMinutes  = 15
	DefaultQueryAfterMinutes = 2
	DefaultBuyerDayCapYuan   = 10000
	maxPayWindowMinutes      = 24 * 60
	maxBuyerDayCapYuan       = 100_000_000
)

// GetPayWindow returns how long a payment stays open after the buyer picks a way to pay.
func GetPayWindow() time.Duration {
	cfg := Current()
	minutes := DefaultPayWindowMinutes
	if cfg != nil {
		if configured := cfg.StorePayment.PayWindowMinutes; configured >= 1 && configured <= maxPayWindowMinutes {
			minutes = configured
		}
	}
	return time.Duration(minutes) * time.Minute
}

// GetQueryAfter returns how long an open payment waits for its callback before it is asked
// about. It is always shorter than the payment window: asking after the window is pointless.
func GetQueryAfter() time.Duration {
	cfg := Current()
	window := GetPayWindow()
	minutes := DefaultQueryAfterMinutes
	if cfg != nil {
		if configured := cfg.StorePayment.QueryAfterMinutes; configured >= 1 {
			minutes = configured
		}
	}
	if after := time.Duration(minutes) * time.Minute; after < window {
		return after
	}
	return window / 2
}

// GetBuyerDayCapMinor returns how much one buyer may pay on one line in a day, in fen; 0 means no cap.
func GetBuyerDayCapMinor() int64 {
	cfg := Current()
	yuan := int64(DefaultBuyerDayCapYuan)
	if cfg != nil && cfg.StorePayment.BuyerDayCap != nil {
		if configured := *cfg.StorePayment.BuyerDayCap; configured >= 0 && configured <= maxBuyerDayCapYuan {
			yuan = configured
		}
	}
	return yuan * 100
}

// GetJWTSecret 获取JWT密钥
func GetJWTSecret() string {
	cfg := Current()
	if cfg != nil {
		return cfg.JWT.Secret
	}
	return "HexLm-Secret-Key-Change-Me"
}

// GetJWTVersion 获取JWT版本号
func GetJWTVersion() int {
	cfg := Current()
	if cfg != nil && cfg.JWT.Version > 0 {
		return cfg.JWT.Version
	}
	return 1
}

// RotateJWTSecret 轮换 JWT 密钥与版本
func RotateJWTSecret() (string, int, error) {
	jwtPersistenceMu.Lock()
	defer jwtPersistenceMu.Unlock()
	configPath := CurrentPath()
	staged, err := cloneConfig(Current())
	if err != nil {
		return "", 0, err
	}
	staged.JWT.Secret = generateRandomSecret()
	staged.JWT.Version = max(staged.JWT.Version, 1) + 1
	if err := persistJWTConfig(configPath, staged); err != nil {
		return "", 0, err
	}
	if err := PublishConfig(staged, configPath); err != nil {
		return "", 0, err
	}
	return staged.JWT.Secret, staged.JWT.Version, nil
}

// AdoptJWT makes secret and version the ones this instance signs and checks with, as another
// instance rotated them; the local configuration file follows.
func AdoptJWT(secret string, version int) error {
	jwtPersistenceMu.Lock()
	defer jwtPersistenceMu.Unlock()
	configPath := CurrentPath()
	staged, err := cloneConfig(Current())
	if err != nil {
		return err
	}
	staged.JWT.Secret = secret
	staged.JWT.Version = version
	if err := persistJWTConfig(configPath, staged); err != nil {
		return err
	}
	return PublishConfig(staged, configPath)
}

// InvalidateJWTs 仅提升版本号使现有令牌失效
func InvalidateJWTs() (int, error) {
	jwtPersistenceMu.Lock()
	defer jwtPersistenceMu.Unlock()
	configPath := CurrentPath()
	staged, err := cloneConfig(Current())
	if err != nil {
		return 0, err
	}
	staged.JWT.Version = max(staged.JWT.Version, 1) + 1
	if err := persistJWTConfig(configPath, staged); err != nil {
		return 0, err
	}
	if err := PublishConfig(staged, configPath); err != nil {
		return 0, err
	}
	return staged.JWT.Version, nil
}

// GetJWTAccessTokenExpire 获取访问令牌过期时间
func GetJWTAccessTokenExpire() time.Duration {
	cfg := Current()
	if cfg != nil {
		return time.Duration(cfg.JWT.AccessTokenExpire) * time.Second
	}
	return 2 * time.Hour
}

// GetJWTRefreshTokenExpire 获取刷新令牌过期时间
func GetJWTRefreshTokenExpire() time.Duration {
	cfg := Current()
	if cfg != nil {
		return time.Duration(cfg.JWT.RefreshTokenExpire) * time.Second
	}
	return 7 * 24 * time.Hour
}

// IsRateLimitEnabled 检查限流是否启用
func IsRateLimitEnabled() bool {
	cfg := Current()
	if cfg != nil {
		return cfg.RateLimit.Enabled
	}
	return true
}

// GetLoginRateLimit 获取登录限流配置
func GetLoginRateLimit() (int, int) {
	cfg := Current()
	requests, burst := 5, 10
	if cfg != nil {
		requests = cfg.RateLimit.Login.Requests
		burst = cfg.RateLimit.Login.Burst
	}
	if requests <= 0 {
		requests = 5
	}
	if burst <= 0 {
		burst = 10
	}
	return requests, burst
}

// GetRateLimitMemorySettings returns the bounded in-memory limiter policy.
// memory_max_entries <= 0 delegates the entry budget to runtime auto sizing.
func GetRateLimitMemorySettings() (maxEntries, entryTTLSeconds, shards int) {
	cfg := Current()
	if cfg != nil {
		return cfg.RateLimit.MemoryMaxEntries,
			cfg.RateLimit.MemoryEntryTTLSeconds,
			cfg.RateLimit.MemoryShards
	}
	return 0, 300, 32
}

// IsLoggingEnabled 检查日志是否启用
func IsLoggingEnabled() bool {
	cfg := Current()
	if cfg != nil {
		return cfg.Logging.Enabled
	}
	return true
}

// GetLoggingLevel 获取日志级别
func GetLoggingLevel() string {
	cfg := Current()
	if cfg != nil && cfg.Logging.Level != "" {
		return cfg.Logging.Level
	}
	return "info"
}

// GetSlowRequestThreshold 获取慢请求阈值
func GetSlowRequestThreshold() time.Duration {
	cfg := Current()
	if cfg != nil {
		return time.Duration(cfg.Logging.SlowRequestThreshold) * time.Millisecond
	}
	return 1 * time.Second
}

// GetLogMaxSize 获取日志文件大小限制（MB）
// ⚠️ 风险点：设置过大会导致单个日志文件过大，影响日志查看和备份
// 💾 磁盘占用估算：100MB × 10（备份数）= 1GB（默认配置）
func GetLogMaxSize() int {
	cfg := Current()
	if cfg != nil {
		return cfg.Logging.MaxSize
	}
	return 100 // 默认 100MB
}

// GetLogMaxBackups 获取日志备份保留数量
// ⚠️ 风险点：设置过多会占用大量磁盘空间
// 📦 磁盘占用估算：100MB × 10（备份数）= 1GB（默认配置）
func GetLogMaxBackups() int {
	cfg := Current()
	if cfg != nil {
		return cfg.Logging.MaxBackups
	}
	return 10 // 默认保留 10 个备份
}

// GetLogMaxAge 获取日志保留时间（天）
// ⚠️ 风险点：设置过短可能导致重要日志丢失，设置过长会占用大量磁盘空间
// 📊 日志保留策略：根据合规要求和磁盘空间调整
//   - 30天：满足一般审计需求
//   - 90天：满足大多数合规要求
//   - 180天：满足严格的合规要求（如金融、医疗行业）
func GetLogMaxAge() int {
	cfg := Current()
	if cfg != nil {
		return cfg.Logging.MaxAge
	}
	return 30 // 默认保留 30 天
}

// GetLogCompress 获取是否压缩旧日志文件
// 💾 空间节省：压缩后文件大小约为原文件的 10-20%
// ⚡ 性能影响：压缩过程会占用少量 CPU，但通常可以忽略
func GetLogCompress() bool {
	cfg := Current()
	if cfg != nil {
		return cfg.Logging.Compress
	}
	return true // 默认启用压缩
}

// GetLogDir 获取日志目录路径
// ⚠️ 风险点：确保程序有读写权限，磁盘空间充足
// 📂 目录权限建议：755（所有者可读写，其他用户可读）
func GetLogDir() string {
	cfg := Current()
	if cfg != nil && cfg.Logging.Dir != "" {
		return ResolvePath(cfg.Logging.Dir)
	}
	return ResolvePath("logs") // 默认 logs 目录
}

// GetDataDir 获取数据目录路径
func GetDataDir() string {
	return filepath.Dir(GetDatabasePath())
}

// GetWebDir 获取前端静态资源目录路径
func GetWebDir() string {
	return ResolvePath("web")
}

// IsCORSEnabled 检查CORS是否启用
func IsCORSEnabled() bool {
	cfg := Current()
	if cfg != nil {
		return cfg.CORS.Enabled
	}
	return true
}

// GetCORSOrigins 获取CORS允许的源
func GetCORSOrigins() []string {
	cfg := Current()
	if cfg != nil {
		return cfg.CORS.Origins
	}
	return []string{"http://localhost:5173", "http://127.0.0.1:5173"}
}

// IsCSRFEnabled 检查CSRF是否启用
func IsCSRFEnabled() bool {
	cfg := Current()
	if cfg != nil {
		return cfg.CSRF.Enabled
	}
	return false // 默认禁用（前后端分离架构）
}

// GetCSRFSameSite 获取 CSRF Cookie SameSite 策略。
func GetCSRFSameSite() string {
	cfg := Current()
	if cfg != nil && cfg.CSRF.SameSite != "" {
		return strings.ToLower(cfg.CSRF.SameSite)
	}
	return "lax"
}

// GetCSRFCookieSecure 获取 CSRF Cookie Secure 设置。
func GetCSRFCookieSecure() bool {
	cfg := Current()
	if cfg != nil {
		return cfg.CSRF.CookieSecure
	}
	return true
}

// GetAppName 获取应用名称
func GetAppName() string {
	cfg := Current()
	if cfg != nil {
		return cfg.App.Name
	}
	return "HexLM"
}

// GetAppVersion 获取应用版本
func GetAppVersion() string {
	cfg := Current()
	if cfg != nil {
		return cfg.App.Version
	}
	return "3.8.3"
}

// GetAppEnvironment 获取应用环境
func GetAppEnvironment() string {
	cfg := Current()
	if cfg != nil {
		return cfg.App.Environment
	}
	return "production"
}

// GetAppPublicBaseURL 获取应用外部公开访问地址。
func GetAppPublicBaseURL() string {
	cfg := Current()
	if cfg != nil {
		return strings.TrimRight(strings.TrimSpace(cfg.App.PublicBaseURL), "/")
	}
	return ""
}

// GetAppIDPrefix 获取应用 ID 前缀
// ⚠️ 重要提示：修改此配置后，需要手动删除数据库中的 apps 记录
// 💡 用途：允许自定义应用 ID 前缀，避免与其他系统冲突
func GetAppIDPrefix() string {
	cfg := Current()
	if cfg != nil && cfg.App.IDPrefix != "" {
		return cfg.App.IDPrefix
	}
	return "Hex" // 默认前缀
}

// ========== 新建应用默认配置 ==========

// GetAppDefaultLoginMode 获取默认登录模式
// account: 账号密码登录
// card: 卡密登录
func GetAppDefaultLoginMode() string {
	cfg := Current()
	if cfg != nil && cfg.App.Defaults.LoginMode != "" {
		return cfg.App.Defaults.LoginMode
	}
	return "account,card" // 默认支持账号和卡密登录
}

// GetAppDefaultBillingMode 获取默认计费模式
// time: 时间计费
// points: 积分计费
func GetAppDefaultBillingMode() string {
	cfg := Current()
	if cfg != nil && cfg.App.Defaults.BillingMode != "" {
		return cfg.App.Defaults.BillingMode
	}
	return "time" // 默认时间计费
}

// GetAppDefaultStatus 获取默认应用状态
// active: 激活
// suspended: 暂停
func GetAppDefaultStatus() string {
	cfg := Current()
	if cfg != nil && cfg.App.Defaults.Status != "" {
		return cfg.App.Defaults.Status
	}
	return "active" // 默认激活状态
}

// GetAppDefaultMarketEnabled 获取是否默认启用商城
func GetAppDefaultMarketEnabled() bool {
	cfg := Current()
	if cfg != nil {
		return cfg.App.Defaults.MarketEnabled
	}
	return true // 默认启用
}

// GetAppDefaultMarketAllowRefund 获取是否默认允许退款
func GetAppDefaultMarketAllowRefund() bool {
	cfg := Current()
	if cfg != nil {
		return cfg.App.Defaults.MarketAllowRefund
	}
	return false // 默认不允许退款
}

// GetAppDefaultPromotionEnabled 获取是否默认启用推广
func GetAppDefaultPromotionEnabled() bool {
	cfg := Current()
	if cfg != nil {
		return cfg.App.Defaults.PromotionEnabled
	}
	return true // 默认启用推广
}

// GetAppDefaultAgentEnabled 获取是否默认启用代理商
func GetAppDefaultAgentEnabled() bool {
	cfg := Current()
	if cfg != nil {
		return cfg.App.Defaults.AgentEnabled
	}
	return true // 默认启用代理商
}

// GetAppDefaultCloudEnabled 获取是否默认启用云功能
func GetAppDefaultCloudEnabled() bool {
	cfg := Current()
	if cfg != nil {
		return cfg.App.Defaults.CloudEnabled
	}
	return true // 默认启用云功能
}

// GetAdminUsername 获取管理员用户名
func GetAdminUsername() string {
	cfg := Current()
	if cfg != nil {
		return cfg.Admin.Username
	}
	return ""
}

// GetAdminPassword 获取管理员密码
func GetAdminPassword() string {
	cfg := Current()
	if cfg != nil {
		return cfg.Admin.Password
	}
	return ""
}

// GetAdminEmail 获取管理员邮箱
func GetAdminEmail() string {
	cfg := Current()
	if cfg != nil {
		return cfg.Admin.Email
	}
	return ""
}

// HasConfigFile 检查配置文件是否存在
func HasConfigFile() bool {
	configMu.RLock()
	exists := ConfigFileExists
	configMu.RUnlock()
	return exists
}

// GetConfigPath 返回当前配置路径
func GetConfigPath() string {
	cfgPath := CurrentPath()
	return cfgPath
}

// SecretsFileEnv overrides where the server secrets file lives.
const SecretsFileEnv = "HEXLM_SECRETS_FILE"

const secretsFileName = "hexlm-secrets.json"

// GetSecretsFilePath returns the server secrets file. By default it sits beside config.yaml, not
// under the data directory, so copying the database directory never copies the secrets with it.
func GetSecretsFilePath() string {
	cfgPath := CurrentPath()
	if path := strings.TrimSpace(os.Getenv(SecretsFileEnv)); path != "" {
		return path
	}
	configPath := cfgPath
	if configPath == "" {
		configPath = GetDefaultConfigPath()
	}
	return filepath.Join(filepath.Dir(configPath), secretsFileName)
}

// GetTLSConfig 获取TLS配置，自动检测证书路径
// 返回: certFile, keyFile, enabled
func GetTLSConfig() (certFile, keyFile string, enabled bool) {
	cfg := Current()
	if cfg == nil {
		return "", "", false
	}

	tls := cfg.Server.TLS
	if !tls.Enabled {
		return "", "", false
	}

	if certFile, keyFile, ok := configuredTLSFiles(tls); ok {
		return certFile, keyFile, true
	}
	if certFile, keyFile, ok := autoDetectedTLSFiles(tls); ok {
		return certFile, keyFile, true
	}
	if certFile, keyFile, ok := commonTLSFiles(); ok {
		return certFile, keyFile, true
	}
	return "", "", false
}

type tlsFilePair struct {
	cert string
	key  string
}

func configuredTLSFiles(tls TLSConfig) (string, string, bool) {
	if tls.CertFile == "" || tls.KeyFile == "" {
		return "", "", false
	}
	certFile := ResolvePath(tls.CertFile)
	keyFile := ResolvePath(tls.KeyFile)
	if !fileExists(certFile) || !fileExists(keyFile) {
		return "", "", false
	}
	return certFile, keyFile, true
}

func autoDetectedTLSFiles(tls TLSConfig) (string, string, bool) {
	if tls.AutoDetectDomain == "" {
		return "", "", false
	}
	pair := tlsFilePair{
		cert: "/etc/letsencrypt/live/" + tls.AutoDetectDomain + "/fullchain.pem",
		key:  "/etc/letsencrypt/live/" + tls.AutoDetectDomain + "/privkey.pem",
	}
	return existingTLSFiles(pair)
}

func commonTLSFiles() (string, string, bool) {
	pairs := []tlsFilePair{
		{cert: "/etc/letsencrypt/live/*/fullchain.pem", key: "/etc/letsencrypt/live/*/privkey.pem"},
		{cert: "/etc/ssl/certs/server.crt", key: "/etc/ssl/private/server.key"},
		{cert: "/etc/ssl/certs/ssl-cert-snakeoil.pem", key: "/etc/ssl/private/ssl-cert-snakeoil.key"},
		{cert: "/etc/pki/tls/certs/server.crt", key: "/etc/pki/tls/private/server.key"},
		{cert: ResolvePath(filepath.Join("certs", "server.crt")), key: ResolvePath(filepath.Join("certs", "server.key"))},
		{cert: ResolvePath(filepath.Join("data", "certs", "server.crt")), key: ResolvePath(filepath.Join("data", "certs", "server.key"))},
	}
	for _, pair := range pairs {
		if certFile, keyFile, ok := existingTLSFiles(pair); ok {
			return certFile, keyFile, true
		}
	}
	return "", "", false
}

func existingTLSFiles(pair tlsFilePair) (string, string, bool) {
	if containsWildcard(pair.cert) {
		certFile, keyFile := findWildcardCert(pair.cert, pair.key)
		return certFile, keyFile, certFile != "" && keyFile != ""
	}
	if !fileExists(pair.cert) || !fileExists(pair.key) {
		return "", "", false
	}
	return pair.cert, pair.key, true
}

// fileExists 检查文件是否存在
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// containsWildcard 检查路径是否包含通配符
func containsWildcard(path string) bool {
	for _, c := range path {
		if c == '*' || c == '?' || c == '[' {
			return true
		}
	}
	return false
}

// findWildcardCert 查找通配符路径中的证书
func findWildcardCert(certPattern, keyPattern string) (cert, key string) {
	// 尝试 Let's Encrypt 目录
	letsEncryptDir := "/etc/letsencrypt/live"
	entries, err := os.ReadDir(letsEncryptDir)
	if err != nil {
		return "", ""
	}

	for _, entry := range entries {
		if entry.IsDir() {
			domain := entry.Name()
			certPath := letsEncryptDir + "/" + domain + "/fullchain.pem"
			keyPath := letsEncryptDir + "/" + domain + "/privkey.pem"
			if fileExists(certPath) && fileExists(keyPath) {
				return certPath, keyPath
			}
		}
	}

	return "", ""
}

// GetTLSMinVersion 获取TLS最小版本
func GetTLSMinVersion() string {
	cfg := Current()
	if cfg != nil && cfg.Server.TLS.MinVersion != "" {
		return cfg.Server.TLS.MinVersion
	}
	return "1.2" // 默认 TLS 1.2
}

// GetHTTPPort 获取HTTP端口（用于重定向）
func GetHTTPPort() int {
	cfg := Current()
	if cfg != nil && cfg.Server.TLS.HTTPPort > 0 {
		return cfg.Server.TLS.HTTPPort
	}
	return 80 // 默认 80
}

// GetAlertEnabled 获取告警通道是否启用
func GetAlertEnabled() bool {
	cfg := Current()
	if cfg != nil {
		return cfg.Alert.Enabled
	}
	return false
}

// GetAlertWebhookURL 获取告警 webhook 地址
func GetAlertWebhookURL() string {
	cfg := Current()
	if cfg != nil {
		return cfg.Alert.WebhookURL
	}
	return ""
}

// GetAlertSource 获取告警来源标识
func GetAlertSource() string {
	cfg := Current()
	if cfg != nil && cfg.Alert.Source != "" {
		return cfg.Alert.Source
	}
	return "hexlm"
}

// GetAlertDedupWindow 获取告警防抖窗口（秒）
func GetAlertDedupWindow() int {
	cfg := Current()
	if cfg != nil && cfg.Alert.DedupWindow > 0 {
		return cfg.Alert.DedupWindow
	}
	return 900 // 默认 15 分钟
}

// GetAlertSendTimeout 获取告警发送超时（秒）
func GetAlertSendTimeout() int {
	cfg := Current()
	if cfg != nil && cfg.Alert.SendTimeout > 0 {
		return cfg.Alert.SendTimeout
	}
	return 5
}

// GetQueueDriver 获取队列驱动类型。
func GetQueueDriver() string {
	cfg := Current()
	if cfg != nil && cfg.Queue.Driver != "" {
		return cfg.Queue.Driver
	}
	return "memory"
}

// GetQueueWorkers 获取队列 worker 数量。
func GetQueueWorkers() int {
	cfg := Current()
	if cfg != nil && cfg.Queue.Workers > 0 {
		return cfg.Queue.Workers
	}
	return 5
}

// GetQueueSize 获取内存队列缓冲区大小。
func GetQueueSize() int {
	cfg := Current()
	if cfg != nil && cfg.Queue.Size > 0 {
		return cfg.Queue.Size
	}
	return 100
}
