/******************************************************************************
 *  File: config/config_env_test.go
 *  Description: Unit tests for config_env module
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
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

type failingRandomReader struct{}

func (failingRandomReader) Read(_ []byte) (int, error) {
	return 0, errors.New("entropy unavailable")
}

func TestLoadConfigAppliesEnvOverridesWhenConfigFileIsMissing(t *testing.T) {
	previousConfigData := ConfigData
	previousConfigPath := ConfigPath
	previousConfigFileExists := ConfigFileExists
	t.Cleanup(func() {
		ConfigData = previousConfigData
		ConfigPath = previousConfigPath
		ConfigFileExists = previousConfigFileExists
	})

	configPath := filepath.Join(t.TempDir(), "config.yaml")
	t.Setenv("CONFIG_PATH", configPath)
	t.Setenv("DB_TYPE", "mysql")
	t.Setenv("DB_HOST", "mysql")
	t.Setenv("DB_PORT", "3306")
	t.Setenv("DB_USERNAME", "HEXLM")
	t.Setenv("DB_PASSWORD", "secret")
	t.Setenv("DB_NAME", "HEXLM")
	t.Setenv("DB_CHARSET", "utf8mb4")
	t.Setenv("DB_SSL_MODE", "disable")
	t.Setenv("DB_MAX_IDLE_CONNS", "4")
	t.Setenv("DB_MAX_OPEN_CONNS", "10")
	t.Setenv("DB_CONN_MAX_LIFETIME", "1800")
	t.Setenv("DB_CONN_MAX_IDLE_TIME", "300")
	t.Setenv("DB_AUTO_MIGRATE", "false")
	t.Setenv("DB_AUTO_SEED", "false")
	t.Setenv("SERVER_PORT", "18080")

	if err := LoadConfig(GetDefaultConfigPath()); err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}

	if ConfigPath != configPath {
		t.Fatalf("ConfigPath = %q, want %q", ConfigPath, configPath)
	}
	if ConfigFileExists {
		t.Fatal("ConfigFileExists = true, want false")
	}
	if ConfigData.Database.Type != "mysql" {
		t.Fatalf("Database.Type = %q, want mysql", ConfigData.Database.Type)
	}
	if ConfigData.Database.Host != "mysql" {
		t.Fatalf("Database.Host = %q, want mysql", ConfigData.Database.Host)
	}
	if ConfigData.Database.Port != 3306 {
		t.Fatalf("Database.Port = %d, want 3306", ConfigData.Database.Port)
	}
	if ConfigData.Database.Username != "HEXLM" {
		t.Fatalf("Database.Username = %q, want HEXLM", ConfigData.Database.Username)
	}
	if ConfigData.Database.Password != "secret" {
		t.Fatalf("Database.Password = %q, want secret", ConfigData.Database.Password)
	}
	if ConfigData.Database.Name != "HEXLM" {
		t.Fatalf("Database.Name = %q, want HEXLM", ConfigData.Database.Name)
	}
	if ConfigData.Database.Charset != "utf8mb4" {
		t.Fatalf("Database.Charset = %q, want utf8mb4", ConfigData.Database.Charset)
	}
	require.Contains(t, fmt.Sprintf("%+v", ConfigData.Database), "SSLMode:disable")
	require.Equal(t, 4, ConfigData.Database.MaxIdleConns)
	require.Equal(t, 10, ConfigData.Database.MaxOpenConns)
	require.Equal(t, 1800, ConfigData.Database.ConnMaxLifetime)
	require.Equal(t, 300, ConfigData.Database.ConnMaxIdleTime)
	if ConfigData.Database.AutoMigrate {
		t.Fatal("Database.AutoMigrate = true, want false")
	}
	if ConfigData.Database.AutoSeed {
		t.Fatal("Database.AutoSeed = true, want false")
	}
	if ConfigData.Server.Port != 18080 {
		t.Fatalf("Server.Port = %d, want 18080", ConfigData.Server.Port)
	}
}

func TestLoadConfigIgnoresInvalidDatabasePoolEnvOverrides(t *testing.T) {
	previousConfigData := ConfigData
	previousConfigPath := ConfigPath
	previousConfigFileExists := ConfigFileExists
	t.Cleanup(func() {
		ConfigData = previousConfigData
		ConfigPath = previousConfigPath
		ConfigFileExists = previousConfigFileExists
	})

	configPath := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(configPath, []byte(`database:
  type: mysql
  max_idle_conns: 7
  max_open_conns: 17
  conn_max_lifetime: 3600
  conn_max_idle_time: 600
`), 0600))
	t.Setenv("DB_MAX_IDLE_CONNS", "0")
	t.Setenv("DB_MAX_OPEN_CONNS", "-1")
	t.Setenv("DB_CONN_MAX_LIFETIME", "invalid")
	t.Setenv("DB_CONN_MAX_IDLE_TIME", "0")

	require.NoError(t, LoadConfig(configPath))
	require.Equal(t, 7, ConfigData.Database.MaxIdleConns)
	require.Equal(t, 17, ConfigData.Database.MaxOpenConns)
	require.Equal(t, 3600, ConfigData.Database.ConnMaxLifetime)
	require.Equal(t, 600, ConfigData.Database.ConnMaxIdleTime)
}

func TestLoadConfigKeepsBlankJWTSecretInProductionConfig(t *testing.T) {
	previousConfigData := ConfigData
	previousConfigPath := ConfigPath
	previousConfigFileExists := ConfigFileExists
	t.Cleanup(func() {
		ConfigData = previousConfigData
		ConfigPath = previousConfigPath
		ConfigFileExists = previousConfigFileExists
	})

	configPath := filepath.Join(t.TempDir(), "config.yaml")
	content := []byte(`app:
    environment: production
jwt:
    secret: ""
    version: 1
`)
	if err := os.WriteFile(configPath, content, 0644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	if err := LoadConfig(configPath); err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}

	if ConfigData.JWT.Secret != "" {
		t.Fatalf("JWT.Secret = %q, want blank so production preflight can block startup", ConfigData.JWT.Secret)
	}
}

func TestLoadConfigAppliesSecurityPreflightEnvOverrides(t *testing.T) {
	previousConfigData := ConfigData
	previousConfigPath := ConfigPath
	previousConfigFileExists := ConfigFileExists
	t.Cleanup(func() {
		ConfigData = previousConfigData
		ConfigPath = previousConfigPath
		ConfigFileExists = previousConfigFileExists
	})

	configPath := filepath.Join(t.TempDir(), "config.yaml")
	t.Setenv("CONFIG_PATH", configPath)
	t.Setenv("SECURITY_PREFLIGHT_BYPASS", "true")
	t.Setenv("SECURITY_PREFLIGHT_BYPASS_REASON", "release-owner-approved")

	if err := LoadConfig(GetDefaultConfigPath()); err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}

	if !GetSecurityPreflightBypass() {
		t.Fatal("GetSecurityPreflightBypass() = false, want true")
	}
	if GetSecurityPreflightBypassReason() != "release-owner-approved" {
		t.Fatalf("GetSecurityPreflightBypassReason() = %q", GetSecurityPreflightBypassReason())
	}
}

func TestLoadConfigAppliesRedisRequiredEnvOverride(t *testing.T) {
	previousConfigData := ConfigData
	previousConfigPath := ConfigPath
	previousConfigFileExists := ConfigFileExists
	t.Cleanup(func() {
		ConfigData = previousConfigData
		ConfigPath = previousConfigPath
		ConfigFileExists = previousConfigFileExists
	})

	configPath := filepath.Join(t.TempDir(), "config.yaml")
	t.Setenv("CONFIG_PATH", configPath)
	t.Setenv("REDIS_REQUIRED", "true")

	if err := LoadConfig(GetDefaultConfigPath()); err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}

	if !IsRedisRequired() {
		t.Fatal("IsRedisRequired() = false, want true")
	}
}

func TestLoadConfigAppliesAuditLogAndBcryptOverrides(t *testing.T) {
	previousConfigData := ConfigData
	previousConfigPath := ConfigPath
	previousConfigFileExists := ConfigFileExists
	t.Cleanup(func() {
		ConfigData = previousConfigData
		ConfigPath = previousConfigPath
		ConfigFileExists = previousConfigFileExists
	})

	t.Setenv("CONFIG_PATH", filepath.Join(t.TempDir(), "missing.yaml"))
	t.Setenv("AUDIT_LOG_RETENTION_DAYS", "45")
	t.Setenv("AUDIT_LOG_CLEANUP_INTERVAL", "3600")
	t.Setenv("BCRYPT_COST", "12")

	require.NoError(t, LoadConfig(GetDefaultConfigPath()))
	require.Equal(t, 45, GetAuditLogRetentionDays())
	require.Equal(t, 3600, int(GetAuditLogCleanupInterval().Seconds()))
	require.Equal(t, 12, GetBcryptCost())
}

func TestLoadConfigAppliesServerProxyEnvOverrides(t *testing.T) {
	previousConfigData := ConfigData
	previousConfigPath := ConfigPath
	previousConfigFileExists := ConfigFileExists
	t.Cleanup(func() {
		ConfigData = previousConfigData
		ConfigPath = previousConfigPath
		ConfigFileExists = previousConfigFileExists
	})

	t.Setenv("CONFIG_PATH", filepath.Join(t.TempDir(), "missing.yaml"))
	t.Setenv("SERVER_PROXY_MODE", "caddy")
	t.Setenv("SERVER_TRUSTED_PROXIES", "127.0.0.1, ::1, 172.18.0.1")

	require.NoError(t, LoadConfig(GetDefaultConfigPath()))
	require.Equal(t, "caddy", GetServerProxyMode())
	require.Equal(t, []string{"127.0.0.1", "::1", "172.18.0.1"}, GetServerTrustedProxies())
}

func TestLoadConfigClearsTrustedProxiesWithEmptyEnvironmentValue(t *testing.T) {
	previousConfigData := ConfigData
	previousConfigPath := ConfigPath
	previousConfigFileExists := ConfigFileExists
	t.Cleanup(func() {
		ConfigData = previousConfigData
		ConfigPath = previousConfigPath
		ConfigFileExists = previousConfigFileExists
	})

	configPath := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(configPath, []byte("server:\n  trusted_proxies: [127.0.0.1]\n"), 0644))
	t.Setenv("SERVER_TRUSTED_PROXIES", "")

	require.NoError(t, LoadConfig(configPath))
	require.Empty(t, GetServerTrustedProxies())
}

func TestGetLoginRateLimitNormalizesInvalidValues(t *testing.T) {
	previous := ConfigData
	t.Cleanup(func() { ConfigData = previous })
	ConfigData = DefaultConfig()
	ConfigData.RateLimit.Login.Requests = 0
	ConfigData.RateLimit.Login.Burst = -1
	requests, burst := GetLoginRateLimit()
	require.Equal(t, 5, requests)
	require.Equal(t, 10, burst)
}

func TestGenerateRandomSecretPanicsWhenSecureRandomFails(t *testing.T) {
	previousReader := randomSecretReader
	randomSecretReader = failingRandomReader{}
	t.Cleanup(func() {
		randomSecretReader = previousReader
	})

	defer func() {
		if recover() == nil {
			t.Fatal("generateRandomSecret() did not panic when secure random failed")
		}
	}()
	_ = generateRandomSecret()
}
