/******************************************************************************
 *  File: config/config_test.go
 *  Description: Unit tests for config module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-30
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
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func preserveConfigGlobals(t *testing.T) {
	t.Helper()
	oldData := ConfigData
	oldPath := ConfigPath
	oldExists := ConfigFileExists
	t.Cleanup(func() {
		ConfigData = oldData
		ConfigPath = oldPath
		ConfigFileExists = oldExists
	})
}

func TestSaveFullConfigLoadConfigAndPathGetters(t *testing.T) {
	preserveConfigGlobals(t)

	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.yaml")
	cfg := DefaultConfig()
	cfg.App.Environment = "production"
	cfg.JWT.Secret = "0123456789abcdef0123456789abcdef"
	cfg.JWT.Version = 3
	cfg.Server.Port = 18081
	cfg.Database.Path = filepath.Join("data", "test.db")
	cfg.Database.AutoMigrate = false
	cfg.Database.AutoSeed = false
	cfg.Logging.Dir = "logs"
	ConfigData = cfg

	require.NoError(t, SaveFullConfig(configPath))
	require.True(t, ConfigFileExists)
	require.Equal(t, configPath, ConfigPath)

	require.NoError(t, LoadConfig(configPath))

	require.Equal(t, 18081, GetServerPort())
	require.Equal(t, "production", GetAppEnvironment())
	require.Equal(t, "0123456789abcdef0123456789abcdef", GetJWTSecret())
	require.Equal(t, 3, GetJWTVersion())
	require.Equal(t, filepath.Join(dir, "data", "test.db"), GetDatabasePath())
	require.Equal(t, filepath.Join(dir, "logs"), GetLogDir())
	require.False(t, GetDatabaseAutoMigrate())
	require.False(t, GetDatabaseAutoSeed())
}

func TestConfigWritersUseOwnerOnlyPermissions(t *testing.T) {
	preserveConfigGlobals(t)

	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.yaml")
	ConfigData = DefaultConfig()
	ConfigData.JWT.Secret = "0123456789abcdef0123456789abcdef"
	require.NoError(t, SaveFullConfig(configPath))
	assertConfigFilePermissions(t, configPath)

	require.NoError(t, os.Chmod(configPath, 0644))
	require.NoError(t, saveConfig(configPath))
	assertConfigFilePermissions(t, configPath)

	require.NoError(t, os.Chmod(configPath, 0644))
	require.NoError(t, SaveFullConfig(configPath))
	assertConfigFilePermissions(t, configPath)
}

func TestSaveFullConfigValueDoesNotPublishStagedConfig(t *testing.T) {
	preserveConfigGlobals(t)

	old := DefaultConfig()
	old.App.Name = "published"
	ConfigData = old
	ConfigPath = filepath.Join(t.TempDir(), "old.yaml")
	ConfigFileExists = true
	staged := DefaultConfig()
	staged.App.Name = "staged"
	path := filepath.Join(t.TempDir(), "staged.yaml")

	require.NoError(t, SaveFullConfigValue(path, staged))
	require.Same(t, old, ConfigData)
	require.Equal(t, filepath.Join(filepath.Dir(ConfigPath), "old.yaml"), ConfigPath)
	require.True(t, ConfigFileExists)

	loaded := DefaultConfig()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.NoError(t, yaml.Unmarshal(data, loaded))
	require.Equal(t, "staged", loaded.App.Name)
}

func assertConfigFilePermissions(t *testing.T, path string) {
	t.Helper()
	info, err := os.Stat(path)
	require.NoError(t, err)
	if runtime.GOOS != "windows" {
		require.Equal(t, os.FileMode(0600), info.Mode().Perm())
	}
}

func TestResolveAssetPathPrefersAssetDirAndExistingWorkingAsset(t *testing.T) {
	preserveConfigGlobals(t)

	assetDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(assetDir, "known.json"), []byte("{}"), 0644))
	t.Setenv("ASSET_DIR", assetDir)

	require.Equal(t, filepath.Join(assetDir, "known.json"), ResolveAssetPath("known.json"))
	require.Equal(t, "", ResolveAssetPath(""))

	absolute := filepath.Join(assetDir, "absolute.json")
	require.Equal(t, absolute, ResolveAssetPath(absolute))
}

func TestResolveAssetPathRejectsTraversal(t *testing.T) {
	preserveConfigGlobals(t)

	t.Setenv("ASSET_DIR", t.TempDir())

	require.Empty(t, ResolveAssetPath(filepath.Join("..", "outside.json")))
	require.Empty(t, ResolveAssetPath(filepath.Join("nested", "..", "..", "outside.json")))
}

func TestRotateAndInvalidateJWTsPersistVersion(t *testing.T) {
	preserveConfigGlobals(t)

	configPath := filepath.Join(t.TempDir(), "config.yaml")
	ConfigData = DefaultConfig()
	ConfigData.App.Environment = "production"
	ConfigData.JWT.Secret = "0123456789abcdef0123456789abcdef"
	ConfigData.JWT.Version = 7
	ConfigPath = configPath
	require.NoError(t, SaveFullConfig(configPath))

	secret, version, err := RotateJWTSecret()
	require.NoError(t, err)
	require.NotEmpty(t, secret)
	require.NotEqual(t, "0123456789abcdef0123456789abcdef", secret)
	require.Equal(t, 8, version)

	version, err = InvalidateJWTs()
	require.NoError(t, err)
	require.Equal(t, 9, version)

	content, err := os.ReadFile(configPath)
	require.NoError(t, err)
	require.Contains(t, string(content), "version: 9")
}

func TestJWTMutationFailureLeavesRuntimeAndDiskUnchanged(t *testing.T) {
	preserveConfigGlobals(t)

	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.yaml")
	ConfigData = DefaultConfig()
	ConfigData.JWT.Secret = "0123456789abcdef0123456789abcdef"
	ConfigData.JWT.Version = 4
	ConfigPath = configPath
	require.NoError(t, SaveFullConfig(configPath))
	original := *ConfigData
	originalDisk, err := os.ReadFile(configPath)
	require.NoError(t, err)

	// A directory cannot be replaced by the atomic config writer.
	ConfigPath = dir
	if _, _, err := RotateJWTSecret(); err == nil {
		t.Fatal("expected rotation persistence failure")
	}
	require.Equal(t, original.JWT, ConfigData.JWT)
	currentDisk, err := os.ReadFile(configPath)
	require.NoError(t, err)
	require.Equal(t, string(originalDisk), string(currentDisk))
}

func TestSaveConfigUpdatesOnlyRootJWTMapping(t *testing.T) {
	preserveConfigGlobals(t)

	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.yaml")
	content := "jwt:\n  secret: old-secret # preserve this comment\n  version: 2\napp:\n  secret: unrelated\n  version: 99\n"
	require.NoError(t, os.WriteFile(configPath, []byte(content), 0600))
	ConfigData = DefaultConfig()
	ConfigData.JWT.Secret = "new-secret"
	ConfigData.JWT.Version = 3
	require.NoError(t, saveConfig(configPath))
	updated, err := os.ReadFile(configPath)
	require.NoError(t, err)
	text := string(updated)
	require.Contains(t, text, "secret: new-secret")
	require.Contains(t, text, "version: 3")
	require.Contains(t, text, "secret: unrelated")
	require.Contains(t, text, "version: 99")
	var loaded Config
	require.NoError(t, yaml.Unmarshal(updated, &loaded))
	require.Equal(t, "new-secret", loaded.JWT.Secret)
	require.Equal(t, 3, loaded.JWT.Version)
}

func TestGenerateInstallJWTSecretIsRandomBase64Sized(t *testing.T) {
	first := GenerateInstallJWTSecret()
	second := GenerateInstallJWTSecret()

	require.NotEmpty(t, first)
	require.NotEqual(t, first, second)
	require.GreaterOrEqual(t, len(first), 32)
	require.False(t, strings.Contains(first, "\n"))
}

func TestDefaultFallbackGettersReturnStableValues(t *testing.T) {
	preserveConfigGlobals(t)
	ConfigData = nil
	ConfigPath = ""
	ConfigFileExists = false

	require.Equal(t, 8080, GetServerPort())
	require.Equal(t, "0.0.0.0", GetServerHost())
	require.Equal(t, "", GetAppPublicBaseURL())
	require.Equal(t, "sqlite", GetDatabaseType())
	require.Equal(t, "utf8mb4", GetDatabaseCharset())
	require.Equal(t, 10, GetDatabaseMaxIdleConns())
	require.Equal(t, 50, GetDatabaseMaxOpenConns())
	require.Equal(t, 2*time.Hour, GetDatabaseConnMaxLifetime())
	require.Equal(t, 10*time.Minute, GetDatabaseConnMaxIdleTime())
	require.Equal(t, "HexLm-Secret-Key-Change-Me", GetJWTSecret())
	require.Equal(t, 1, GetJWTVersion())
	require.False(t, IsRedisRequired())
	require.True(t, IsRateLimitEnabled())
	require.Equal(t, 2*time.Hour, GetJWTAccessTokenExpire())
	require.Equal(t, 7*24*time.Hour, GetJWTRefreshTokenExpire())
}

func TestMemoryCacheCleanupIntervalFallsBackForNonPositiveValues(t *testing.T) {
	preserveConfigGlobals(t)

	for _, configured := range []int{0, -1} {
		ConfigData = DefaultConfig()
		ConfigData.MemoryCache.CleanupInterval = configured

		require.Equal(t, time.Minute, GetMemoryCacheCleanupInterval())
	}
}

func TestNormalizeDatabaseTypeAcceptsAliasesAndWhitespace(t *testing.T) {
	tests := map[string]string{
		" MYSQL ":    "mysql",
		"PostgreSQL": "postgres",
		"postgresql": "postgres",
		"":           "sqlite",
		" SQLite ":   "sqlite",
		" AUTO ":     "auto",
	}
	for input, want := range tests {
		require.Equal(t, want, NormalizeDatabaseType(input), input)
	}
}

func TestDefaultConfigSQLiteRuntimeGuardrails(t *testing.T) {
	cfg := DefaultConfig()

	require.Equal(t, "sqlite", cfg.Database.Type)
	require.False(t, cfg.Redis.Required, "SQLite 轻量模式默认允许内存缓存回退")
	require.Equal(t, 1, cfg.Database.SQLiteMaxOpenConns, "SQLite 轻量部署应使用单连接，避免并发读写争用")
	require.Equal(t, "WAL", cfg.Database.SQLiteJournalMode)
	require.GreaterOrEqual(t, cfg.Database.SQLiteBusyTimeoutMS, 5000)
	require.LessOrEqual(t, cfg.Database.SQLiteCacheSize, -20000, "SQLite cache_size 负数表示 KiB")
}

func TestIntegerParsersRequireCompleteInput(t *testing.T) {
	for _, input := range []string{"8080x", "12.5", "", " 8080"} {
		if value, err := parseInt(input); err == nil {
			t.Fatalf("parseInt accepted %q as %d", input, value)
		}
	}
	for _, input := range []string{"8080x", "0", "65536", "-1"} {
		if value, err := parsePort(input); err == nil {
			t.Fatalf("parsePort accepted %q as %d", input, value)
		}
	}
	if value, err := parsePort("65535"); err != nil || value != 65535 {
		t.Fatalf("parsePort rejected max valid port: %d, %v", value, err)
	}
}

func TestDefaultConfigRateLimitMemoryUsesAutomaticBudget(t *testing.T) {
	cfg := DefaultConfig()

	require.Equal(t, 0, cfg.RateLimit.MemoryMaxEntries, "0 表示按容器或系统内存自动计算")
	require.Equal(t, 300, cfg.RateLimit.MemoryEntryTTLSeconds)
	require.Equal(t, 32, cfg.RateLimit.MemoryShards)
}

func TestDefaultConfigEnablesProductionCSP(t *testing.T) {
	cfg := DefaultConfig()

	require.True(t, cfg.Security.CSP.Enabled)
	require.True(t, cfg.Security.HSTS.Enabled)
	require.True(t, cfg.CSRF.CookieSecure)
	require.NotContains(t, cfg.Security.CSP.Policy, "'unsafe-eval'")
	require.Contains(t, cfg.Security.CSP.Policy, "img-src 'self' data: blob: https:")
	require.Equal(t, DefaultStoreOrderPerMinute, cfg.StoreRate.OrderPerMinute)
	require.Equal(t, DefaultFuncTicketTTLSeconds, cfg.FuncTicket.TTLSeconds)
	require.Equal(t, DefaultDataHostRoot, cfg.DataHost.Root)
	require.Equal(t, DefaultPresignTTLSeconds, cfg.Presign.TTLSeconds)
	require.Equal(t, DefaultBreakerThreshold, cfg.Deployment.BreakerThreshold)
	require.Equal(t, DefaultPayWindowMinutes, cfg.StorePayment.PayWindowMinutes)
	require.Equal(t, DefaultRiskDeviceCap, cfg.Risk.DeviceCap)
}

func TestAppPublicBaseURLCanBeLoadedFromEnv(t *testing.T) {
	preserveConfigGlobals(t)
	t.Setenv("APP_PUBLIC_BASE_URL", " https://hexmlm.example.com/ ")

	require.NoError(t, LoadConfig(filepath.Join(t.TempDir(), "missing.yaml")))

	require.Equal(t, "https://hexmlm.example.com", GetAppPublicBaseURL())
}

func TestConfigConcurrentPublishAndReadRace(t *testing.T) {
	preserveConfigGlobals(t)
	cfgPath := filepath.Join(t.TempDir(), "config.yaml")
	initial := DefaultConfig()
	initial.JWT.Secret = "initial-secret-value-32-bytes-long"
	initial.JWT.Version = 1
	require.NoError(t, SaveFullConfigValue(cfgPath, initial))
	require.NoError(t, PublishConfig(initial, cfgPath))

	var wg sync.WaitGroup
	stop := make(chan struct{})
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
					_ = GetJWTSecret()
					_ = GetJWTVersion()
					_ = GetServerPort()
					_ = GetDatabaseConfig()
					_ = GetAppPublicBaseURL()
				}
			}
		}()
	}

	for v := 2; v <= 15; v++ {
		require.NoError(t, AdoptJWT("rotated-secret-value-32-bytes-long", v))
	}
	close(stop)
	wg.Wait()
	require.Equal(t, 15, GetJWTVersion())
}

func TestDefaultConfigDisablesAutoMigrateAndAutoSeedForProduction(t *testing.T) {
	preserveConfigGlobals(t)

	cfg := DefaultConfig()
	require.Equal(t, "production", cfg.App.Environment)
	require.False(t, cfg.Database.AutoMigrate)
	require.False(t, cfg.Database.AutoSeed)

	ConfigData = nil
	require.False(t, GetDatabaseAutoMigrate())
	require.False(t, GetDatabaseAutoSeed())
	require.True(t, GetCSRFCookieSecure(), "nil ConfigData fallback must match DefaultConfig().CSRF.CookieSecure")
}

func TestLoadConfigPartialFilePreservesSafeDefaultsAndRespectsExplicitValues(t *testing.T) {
	preserveConfigGlobals(t)

	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.yaml")
	partial := []byte(`database:
  type: sqlite
jwt:
  secret: "0123456789abcdef0123456789abcdef"
cors:
  enabled: false
`)
	require.NoError(t, os.WriteFile(configPath, partial, 0600))

	require.NoError(t, LoadConfig(configPath))
	require.Equal(t, "production", GetAppEnvironment())
	require.Equal(t, 8080, GetServerPort())
	require.Equal(t, 2*time.Hour, GetJWTAccessTokenExpire())
	require.Equal(t, 7*24*time.Hour, GetJWTRefreshTokenExpire())
	require.Equal(t, 1, GetJWTVersion())
	require.True(t, IsRateLimitEnabled())
	require.True(t, IsLoggingEnabled())
	require.True(t, GetSecurityConfig().CSP.Enabled)
	require.True(t, GetSecurityConfig().HSTS.Enabled)
	require.True(t, GetCSRFCookieSecure())
	// Explicit false in YAML must still override the default true.
	require.False(t, IsCORSEnabled())
}

func TestInvalidateJWTsFirstCallAdvancesBeyondVersionOne(t *testing.T) {
	preserveConfigGlobals(t)

	cfg := DefaultConfig()
	require.Equal(t, 1, cfg.JWT.Version)

	configPath := filepath.Join(t.TempDir(), "config.yaml")
	cfg.JWT.Secret = "0123456789abcdef0123456789abcdef"
	cfg.JWT.Version = 0 // even a legacy zero version must advance to 2 on first invalidation
	ConfigData = cfg
	ConfigPath = configPath

	version, err := InvalidateJWTs()
	require.NoError(t, err)
	require.Equal(t, 2, version)
	require.Equal(t, 2, GetJWTVersion())
}

func TestLoadConfigDoesNotPersistEnvJWTSecretToDisk(t *testing.T) {
	preserveConfigGlobals(t)

	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.yaml")
	originalYAML := "app:\n  environment: production\njwt:\n  version: 0\n"
	require.NoError(t, os.WriteFile(configPath, []byte(originalYAML), 0600))
	envSecret := "env-secret-must-never-be-written-to-disk"
	t.Setenv("JWT_SECRET", envSecret)

	require.NoError(t, LoadConfig(configPath))
	require.Equal(t, envSecret, GetJWTSecret())
	require.Equal(t, 1, GetJWTVersion())

	onDisk, err := os.ReadFile(configPath)
	require.NoError(t, err)
	require.NotContains(t, string(onDisk), envSecret, "env JWT_SECRET must not be written back into config.yaml")
	require.Equal(t, originalYAML, string(onDisk))
}

func TestHasConfigFileConcurrentAccessIsRaceFree(t *testing.T) {
	preserveConfigGlobals(t)

	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(configPath, []byte("jwt:\n  secret: \"0123456789abcdef0123456789abcdef\"\n"), 0600))

	var wg sync.WaitGroup
	stop := make(chan struct{})
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
					_ = HasConfigFile()
				}
			}
		}()
	}

	for range 10 {
		require.NoError(t, LoadConfig(configPath))
	}
	close(stop)
	wg.Wait()
	require.True(t, HasConfigFile())
}
