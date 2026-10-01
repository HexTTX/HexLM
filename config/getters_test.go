package config

import (
	"path/filepath"
	"testing"
	"time"
)

func TestConfiguredGettersExposeRuntimeValues(t *testing.T) {
	preserveConfigGlobals(t)
	configDir := t.TempDir()
	ConfigPath = filepath.Join(configDir, "config.yaml")
	ConfigFileExists = true
	ConfigData = DefaultConfig()
	ConfigData.Server = ServerConfig{
		Port: 19090, Host: "127.0.0.1", ProxyMode: " NGiNX ",
		TrustedProxies: []string{" 10.0.0.1 ", "", "192.168.0.0/16"},
		TLS:            TLSConfig{Enabled: true, MinVersion: "1.3", CertFile: "cert.pem", KeyFile: "key.pem", HTTPPort: 8081},
	}
	ConfigData.Database = DatabaseConfig{
		Type: " SQLite ", Path: "data/app.db", Charset: "latin1", MaxIdleConns: 3, MaxOpenConns: 9,
		ConnMaxLifetime: 120, ConnMaxIdleTime: 45, SlowQueryThreshold: 700, SlowQueryAlert: 4,
		SlowQueryWindow: 90, AutoMigrate: false, AutoSeed: false,
	}
	ConfigData.Redis = RedisConfig{Enabled: true, Required: true, Addr: "redis:6380", Password: "pw", DB: 4}
	ConfigData.MemoryCache = MemoryCacheConfig{MaxSize: 321, CleanupInterval: 17}
	ConfigData.JWT = JWTConfig{Secret: "runtime-secret", Version: 8, AccessTokenExpire: 61, RefreshTokenExpire: 123}
	ConfigData.RateLimit = RateLimitConfig{Enabled: false, Login: RateLimitItem{Requests: 7, Burst: 11}, MemoryMaxEntries: 222, MemoryEntryTTLSeconds: 333, MemoryShards: 5}
	ConfigData.Logging = LoggingConfig{Enabled: false, Level: "debug", SlowRequestThreshold: 250, MaxSize: 12, MaxBackups: 4, MaxAge: 8, Compress: false, Dir: "runtime-logs"}
	ConfigData.AuditLog = AuditLogConfig{RetentionDays: 17, CleanupInterval: 23}
	ConfigData.CORS = CORSConfig{Enabled: false, Origins: []string{"https://example.test"}}
	ConfigData.CSRF = CSRFConfig{Enabled: true, SameSite: "Strict", CookieSecure: true}
	ConfigData.Preflight = PreflightConfig{Bypass: true, BypassReason: "maintenance"}
	ConfigData.Security.HSTS.MaxAge = 42
	ConfigData.App = AppConfig{
		Name: "Runtime", Version: "9.1.0", Environment: "staging", PublicBaseURL: " https://example.test/// ", IDPrefix: "Run",
		Defaults: AppDefaults{LoginMode: "card", BillingMode: "points", Status: "suspended", MarketEnabled: false, MarketAllowRefund: true, PromotionEnabled: false, AgentEnabled: false, CloudEnabled: false},
	}
	ConfigData.Admin = AdminConfig{Username: "admin", Password: "secret", Email: "admin@example.test"}
	ConfigData.Alert = AlertConfig{Enabled: true, WebhookURL: "https://hooks.example.test", Source: "ops", DedupWindow: 31, SendTimeout: 6}
	ConfigData.Queue = QueueConfig{Driver: "sqlite", Workers: 2, Size: 7}
	ConfigData.Password.BcryptCost = 11

	t.Run("server and database", func(t *testing.T) { assertServerAndDatabaseGetters(t, configDir) })
	t.Run("cache and tokens", assertCacheAndTokenGetters)
	t.Run("logging and paths", func(t *testing.T) { assertLoggingAndPathGetters(t, configDir) })
	t.Run("web and application", assertWebAndApplicationGetters)
	t.Run("metadata and policies", assertMetadataAndPolicyGetters)
	t.Run("TLS files", func(t *testing.T) { assertTLSConfigFiles(t, configDir) })
}

func assertServerAndDatabaseGetters(t *testing.T, configDir string) {
	t.Helper()
	if got := GetServerPort(); got != 19090 {
		t.Fatalf("GetServerPort() = %d", got)
	}
	if got := GetServerHost(); got != "127.0.0.1" {
		t.Fatalf("GetServerHost() = %q", got)
	}
	if got := GetServerProxyMode(); got != "nginx" {
		t.Fatalf("GetServerProxyMode() = %q", got)
	}
	if got := GetServerTrustedProxies(); len(got) != 2 || got[0] != "10.0.0.1" || got[1] != "192.168.0.0/16" {
		t.Fatalf("GetServerTrustedProxies() = %#v", got)
	}

	db := GetDatabaseConfig()
	if db.Type != "sqlite" || db.Path != filepath.Join(configDir, "data", "app.db") || db.Charset != "latin1" || db.MaxIdleConns != 3 || db.MaxOpenConns != 9 {
		t.Fatalf("GetDatabaseConfig() = %#v", db)
	}
	if GetDatabaseType() != "sqlite" || GetDatabasePath() != filepath.Join(configDir, "data", "app.db") || GetDatabaseCharset() != "latin1" || GetDatabaseMaxIdleConns() != 3 || GetDatabaseMaxOpenConns() != 9 {
		t.Fatal("database getters did not expose configured values")
	}
	if GetDatabaseConnMaxLifetime() != 120*time.Second || GetDatabaseConnMaxIdleTime() != 45*time.Second {
		t.Fatal("database duration getters did not expose configured values")
	}
	if GetDatabaseSlowQueryThreshold() != 700 || GetDatabaseSlowQueryAlert() != 4 || GetDatabaseSlowQueryWindow() != 90 || GetDatabaseAutoMigrate() || GetDatabaseAutoSeed() {
		t.Fatal("database policy getters did not expose configured values")
	}
}

func assertCacheAndTokenGetters(t *testing.T) {
	t.Helper()
	if !IsRedisEnabled() || !IsRedisRequired() || GetRedisAddr() != "redis:6380" || GetRedisPassword() != "pw" || GetRedisDB() != 4 || GetMemoryCacheMaxSize() != 321 || GetMemoryCacheCleanupInterval() != 17*time.Second {
		t.Fatal("cache getters did not expose configured values")
	}
	if GetJWTSecret() != "runtime-secret" || GetJWTVersion() != 8 || GetJWTAccessTokenExpire() != 61*time.Second || GetJWTRefreshTokenExpire() != 123*time.Second {
		t.Fatal("JWT getters did not expose configured values")
	}
	if IsRateLimitEnabled() || func() bool { r, b := GetLoginRateLimit(); return r != 7 || b != 11 }() {
		t.Fatal("rate limit getters did not expose configured values")
	}
	if max, ttl, shards := GetRateLimitMemorySettings(); max != 222 || ttl != 333 || shards != 5 {
		t.Fatalf("GetRateLimitMemorySettings() = %d, %d, %d", max, ttl, shards)
	}
	if GetAuditLogRetentionDays() != 17 || GetAuditLogCleanupInterval() != 23*time.Second || GetBcryptCost() != 11 {
		t.Fatal("audit-log and bcrypt getters did not expose configured values")
	}
}

func assertLoggingAndPathGetters(t *testing.T, configDir string) {
	t.Helper()
	if IsLoggingEnabled() || GetLoggingLevel() != "debug" || GetSlowRequestThreshold() != 250*time.Millisecond || GetLogMaxSize() != 12 || GetLogMaxBackups() != 4 || GetLogMaxAge() != 8 || GetLogCompress() || GetLogDir() != filepath.Join(configDir, "runtime-logs") {
		t.Fatal("logging getters did not expose configured values")
	}
	if GetDataDir() != filepath.Join(configDir, "data") || GetWebDir() != filepath.Join(configDir, "web") {
		t.Fatal("runtime path getters did not resolve relative paths")
	}
}

func assertWebAndApplicationGetters(t *testing.T) {
	t.Helper()
	if IsCORSEnabled() || len(GetCORSOrigins()) != 1 || GetCORSOrigins()[0] != "https://example.test" || !IsCSRFEnabled() || GetCSRFSameSite() != "strict" || !GetCSRFCookieSecure() {
		t.Fatal("web security getters did not expose configured values")
	}
	if GetAppName() != "Runtime" || GetAppVersion() != "9.1.0" || GetAppEnvironment() != "staging" || GetAppPublicBaseURL() != "https://example.test" || GetAppIDPrefix() != "Run" {
		t.Fatal("application getters did not expose configured values")
	}
	if GetAppDefaultLoginMode() != "card" || GetAppDefaultBillingMode() != "points" || GetAppDefaultStatus() != "suspended" || GetAppDefaultMarketEnabled() || !GetAppDefaultMarketAllowRefund() || GetAppDefaultPromotionEnabled() || GetAppDefaultAgentEnabled() || GetAppDefaultCloudEnabled() {
		t.Fatal("application defaults getters did not expose configured values")
	}
}

func assertMetadataAndPolicyGetters(t *testing.T) {
	t.Helper()
	if GetAdminUsername() != "admin" || GetAdminPassword() != "secret" || GetAdminEmail() != "admin@example.test" || !HasConfigFile() || GetConfigPath() != ConfigPath {
		t.Fatal("admin and config metadata getters did not expose configured values")
	}
	if GetTLSMinVersion() != "1.3" || GetHTTPPort() != 8081 || !GetSecurityPreflightBypass() || GetSecurityPreflightBypassReason() != "maintenance" || GetAlertEnabled() != true || GetAlertWebhookURL() != "https://hooks.example.test" || GetAlertSource() != "ops" || GetAlertDedupWindow() != 31 || GetAlertSendTimeout() != 6 || GetQueueDriver() != "sqlite" || GetQueueWorkers() != 2 || GetQueueSize() != 7 {
		t.Fatal("security, alert, and queue getters did not expose configured values")
	}
}

func assertTLSConfigFiles(t *testing.T, configDir string) {
	t.Helper()
	certPath := filepath.Join(configDir, "cert.pem")
	keyPath := filepath.Join(configDir, "key.pem")
	if err := writeSecretConfigFile(certPath, []byte("cert")); err != nil {
		t.Fatal(err)
	}
	if err := writeSecretConfigFile(keyPath, []byte("key")); err != nil {
		t.Fatal(err)
	}
	cert, key, enabled := GetTLSConfig()
	if !enabled || cert != certPath || key != keyPath {
		t.Fatalf("GetTLSConfig() = %q, %q, %v", cert, key, enabled)
	}
	ConfigData.Server.TLS.CertFile = "missing.pem"
	ConfigData.Server.TLS.KeyFile = "missing.key"
	if cert, key, enabled := GetTLSConfig(); enabled || cert != "" || key != "" {
		t.Fatalf("GetTLSConfig() missing files = %q, %q, %v", cert, key, enabled)
	}
}

func TestCardIssueGettersFallBackOutsideTheirBounds(t *testing.T) {
	preserveConfigGlobals(t)
	ConfigData = nil
	if GetTrialCap() != DefaultTrialCap || GetRedeemTTL(false) != DefaultRedeemTTLPaidDays*24*time.Hour || GetRedeemTTL(true) != DefaultRedeemTTLTrialDays*24*time.Hour {
		t.Fatal("defaults apply without a configuration")
	}

	ConfigData = DefaultConfig()
	ConfigData.CardIssue.TrialCap = 50
	ConfigData.StorePayment = StorePaymentConfig{RedeemTTLPaidDays: 30, RedeemTTLTrialDays: 3}
	if got := GetTrialCap(); got != 50 {
		t.Fatalf("GetTrialCap() = %d, want 50", got)
	}
	if got := GetRedeemTTL(false); got != 30*24*time.Hour {
		t.Fatalf("GetRedeemTTL(paid) = %s, want 720h", got)
	}
	if got := GetRedeemTTL(true); got != 3*24*time.Hour {
		t.Fatalf("GetRedeemTTL(trial) = %s, want 72h", got)
	}

	ConfigData.CardIssue.TrialCap = -1
	ConfigData.StorePayment = StorePaymentConfig{RedeemTTLPaidDays: 0, RedeemTTLTrialDays: maxRedeemTTLDays + 1}
	if GetTrialCap() != DefaultTrialCap || GetRedeemTTL(false) != DefaultRedeemTTLPaidDays*24*time.Hour || GetRedeemTTL(true) != DefaultRedeemTTLTrialDays*24*time.Hour {
		t.Fatal("out-of-range values fall back to the defaults")
	}
}

func TestTerminalHeartbeatIntervalFallsBackOutsideItsBounds(t *testing.T) {
	preserveConfigGlobals(t)
	ConfigData = nil
	if got := GetTerminalHeartbeatInterval(); got != DefaultTerminalHeartbeatIntervalSeconds*time.Second {
		t.Fatalf("GetTerminalHeartbeatInterval() without a configuration = %s", got)
	}

	ConfigData = DefaultConfig()
	ConfigData.TerminalSession.HeartbeatInterval = 180
	if got := GetTerminalHeartbeatInterval(); got != 3*time.Minute {
		t.Fatalf("GetTerminalHeartbeatInterval() = %s, want 3m", got)
	}

	for _, invalid := range []int{0, -1, maxTerminalHeartbeatIntervalSeconds + 1} {
		ConfigData.TerminalSession.HeartbeatInterval = invalid
		if got := GetTerminalHeartbeatInterval(); got != DefaultTerminalHeartbeatIntervalSeconds*time.Second {
			t.Fatalf("GetTerminalHeartbeatInterval() with %d = %s, want the default", invalid, got)
		}
	}
}

func TestTerminalReissueTTLAndJitterFallBackOutsideTheirBounds(t *testing.T) {
	preserveConfigGlobals(t)
	ConfigData = nil
	if GetTerminalReissueTTL() != DefaultTerminalReissueTTLSeconds*time.Second || GetTerminalTTLJitterPercent() != DefaultTerminalTTLJitterPercent {
		t.Fatal("defaults without a configuration")
	}

	ConfigData = DefaultConfig()
	ConfigData.TerminalSession.ReissueTTL = 7 * 24 * 3600
	ConfigData.TerminalSession.TTLJitterPercent = 25
	if GetTerminalReissueTTL() != 7*24*time.Hour || GetTerminalTTLJitterPercent() != 25 {
		t.Fatal("configured values are not used")
	}

	for _, invalid := range []int{0, -1, MinTerminalReissueTTLSeconds - 1, MaxTerminalReissueTTLSeconds + 1} {
		ConfigData.TerminalSession.ReissueTTL = invalid
		if GetTerminalReissueTTL() != DefaultTerminalReissueTTLSeconds*time.Second {
			t.Fatalf("reissue TTL %d does not fall back to the default", invalid)
		}
	}
	for _, invalid := range []int{0, -5, maxTerminalTTLJitterPercent + 1} {
		ConfigData.TerminalSession.TTLJitterPercent = invalid
		if GetTerminalTTLJitterPercent() != DefaultTerminalTTLJitterPercent {
			t.Fatalf("jitter %d does not fall back to the default", invalid)
		}
	}
}

func TestTerminalSessionTimingFollowsLiveVsTTL(t *testing.T) {
	preserveConfigGlobals(t)
	ConfigData = DefaultConfig()
	if GetTerminalSessionTTL() != DefaultTerminalSessionTTLSeconds*time.Second {
		t.Fatal("default session TTL")
	}
	if warning, err := CheckTerminalSessionTiming(); warning != "" || err != nil {
		t.Fatalf("defaults: %q %v", warning, err)
	}
	ConfigData.TerminalSession.SessionTTL = 200
	if warning, err := CheckTerminalSessionTiming(); warning == "" || err != nil {
		t.Fatalf("under two heartbeats must warn: %q %v", warning, err)
	}
	ConfigData.TerminalSession.SessionTTL = 120
	if _, err := CheckTerminalSessionTiming(); err == nil {
		t.Fatal("a session TTL no longer than the heartbeat must be refused")
	}
	ConfigData.TerminalSession.SessionTTL = maxTerminalSessionTTLSeconds + 1
	if GetTerminalSessionTTL() != DefaultTerminalSessionTTLSeconds*time.Second {
		t.Fatal("out-of-range session TTL falls back to the default")
	}
}

func TestPaymentGettersFallBackAndKeepTheQueryInsideTheWindow(t *testing.T) {
	preserveConfigGlobals(t)
	ConfigData = nil
	if GetPayWindow() != 15*time.Minute || GetQueryAfter() != 2*time.Minute || GetBuyerDayCapMinor() != 1_000_000 {
		t.Fatal("defaults apply without a configuration")
	}

	ConfigData = DefaultConfig()
	zero := int64(0)
	ConfigData.StorePayment = StorePaymentConfig{PayWindowMinutes: 30, QueryAfterMinutes: 5, BuyerDayCap: &zero}
	if GetPayWindow() != 30*time.Minute || GetQueryAfter() != 5*time.Minute {
		t.Fatalf("configured window %s and query %s", GetPayWindow(), GetQueryAfter())
	}
	if GetBuyerDayCapMinor() != 0 {
		t.Fatal("an explicit 0 means no buyer cap")
	}

	ConfigData.StorePayment = StorePaymentConfig{PayWindowMinutes: 4, QueryAfterMinutes: 10}
	if GetQueryAfter() != 2*time.Minute {
		t.Fatalf("a query after the window shrinks to half of it, got %s", GetQueryAfter())
	}
	if GetBuyerDayCapMinor() != 1_000_000 {
		t.Fatal("a buyer cap left out is the default")
	}
	ConfigData.StorePayment = StorePaymentConfig{PayWindowMinutes: maxPayWindowMinutes + 1}
	if GetPayWindow() != 15*time.Minute {
		t.Fatal("an out-of-range window falls back to the default")
	}
}
