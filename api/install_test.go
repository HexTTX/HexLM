/******************************************************************************
 *  File: api/install_test.go
 *  Description: Unit tests for install module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-28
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
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/kit/kittest"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGetInstallStatusReturnsConfiguredDatabasePath(t *testing.T) {
	gin.SetMode(gin.TestMode)

	oldConfig := config.ConfigData
	oldInstalled := core.IsRuntimeInstalled()
	t.Cleanup(func() {
		config.ConfigData = oldConfig
		core.SetRuntimeInstalled(oldInstalled)
	})

	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.Type = "sqlite"
	config.ConfigData.Database.Path = "data/hexlm-dev.db"
	core.SetRuntimeInstalled(false)

	router := gin.New()
	router.GET("/api/install/status", GetInstallStatus)

	req := httptest.NewRequest(http.MethodGet, "/api/install/status", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)

	var response InstallStatusResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	require.Equal(t, "sqlite", response.DatabaseType)
	require.Equal(t, "data/hexlm-dev.db", response.SQLitePath)
}

func TestSubmitInstallRejectsWeakAdminPassword(t *testing.T) {
	kittest.IsolateServerSecrets(t)
	gin.SetMode(gin.TestMode)

	oldConfig := config.ConfigData
	oldInstalled := core.IsRuntimeInstalled()
	t.Cleanup(func() {
		config.ConfigData = oldConfig
		core.SetRuntimeInstalled(oldInstalled)
	})

	config.ConfigData = config.DefaultConfig()
	core.SetRuntimeInstalled(false)

	router := gin.New()
	router.POST("/api/install/setup", SubmitInstall)

	body := map[string]any{
		"database_type":  "sqlite",
		"sqlite_path":    "data/test-install.db",
		"admin_username": "admin",
		"admin_password": "secret123",
	}
	jsonBody, err := json.Marshal(body)
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodPost, "/api/install/setup", bytes.NewReader(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusBadRequest, rec.Code)

	var response map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	require.Contains(t, response["error"], "8-16 位")
}

func TestSubmitInstallAcceptsPostgresDatabaseType(t *testing.T) {
	kittest.IsolateServerSecrets(t)
	gin.SetMode(gin.TestMode)

	oldConfig := config.ConfigData
	oldInstalled := core.IsRuntimeInstalled()
	t.Cleanup(func() {
		config.ConfigData = oldConfig
		core.SetRuntimeInstalled(oldInstalled)
	})

	config.ConfigData = config.DefaultConfig()
	core.SetRuntimeInstalled(false)

	router := gin.New()
	router.POST("/api/install/setup", SubmitInstall)

	body := map[string]any{
		"database_type":  "postgres",
		"postgres_host":  "127.0.0.1",
		"postgres_port":  1,
		"postgres_user":  "hexlm",
		"postgres_db":    "hexlm",
		"admin_username": "admin",
		"admin_password": "secret123",
	}
	jsonBody, err := json.Marshal(body)
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodPost, "/api/install/setup", bytes.NewReader(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusBadRequest, rec.Code)
	var response map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	require.Contains(t, response["error"], "8-16 位")
}

func TestSubmitInstallPersistsProductionSafeMigrationFlagsAndCreatesSuperAdmin(t *testing.T) {
	kittest.IsolateServerSecrets(t)
	gin.SetMode(gin.TestMode)

	dir := t.TempDir()
	oldConfig := config.ConfigData
	oldConfigPath := config.ConfigPath
	oldConfigExists := config.ConfigFileExists
	oldInstalled := core.IsRuntimeInstalled()
	oldDB := core.DB
	oldSecretKey := kit.GetSecretKey()
	t.Cleanup(func() {
		core.CloseDatabase()
		core.DB = oldDB
		config.ConfigData = oldConfig
		config.ConfigPath = oldConfigPath
		config.ConfigFileExists = oldConfigExists
		core.SetRuntimeInstalled(oldInstalled)
		kit.SetSecretKeyBytes(oldSecretKey)
	})

	configPath := filepath.Join(dir, "config.yaml")
	config.ConfigData = config.DefaultConfig()
	config.ConfigPath = configPath
	config.ConfigFileExists = false
	core.SetRuntimeInstalled(false)

	router := gin.New()
	router.POST("/api/install/setup", SubmitInstall)

	body := map[string]any{
		"database_type":  "sqlite",
		"sqlite_path":    "data/installed.db",
		"admin_username": "rootadmin",
		"admin_password": "RootPass123",
		"admin_email":    "root@example.com",
	}
	jsonBody, err := json.Marshal(body)
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodPost, "/api/install/setup", bytes.NewReader(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	// Reload saved config.yaml and verify production-safe migration flags.
	require.NoError(t, config.LoadConfig(configPath))
	require.False(t, config.GetDatabaseAutoMigrate())
	require.False(t, config.GetDatabaseAutoSeed())

	// Initial admin must exist as super_admin even though auto_seed is false.
	var user models.User
	require.NoError(t, core.ActiveDB().Where("username = ?", "rootadmin").First(&user).Error)
	require.Equal(t, models.UserRoleSuperAdmin, user.Role)
}

func TestSubmitInstallPreservesRuntimeListenerAndProxySettings(t *testing.T) {
	kittest.IsolateServerSecrets(t)
	gin.SetMode(gin.TestMode)

	dir := t.TempDir()
	oldConfig := config.ConfigData
	oldConfigPath := config.ConfigPath
	oldConfigExists := config.ConfigFileExists
	oldInstalled := core.IsRuntimeInstalled()
	oldDB := core.DB
	oldSecretKey := kit.GetSecretKey()
	t.Cleanup(func() {
		core.CloseDatabase()
		core.DB = oldDB
		config.ConfigData = oldConfig
		config.ConfigPath = oldConfigPath
		config.ConfigFileExists = oldConfigExists
		core.SetRuntimeInstalled(oldInstalled)
		kit.SetSecretKeyBytes(oldSecretKey)
	})

	configPath := filepath.Join(dir, "config.yaml")
	envSecret := "env-provided-install-jwt-secret-32-bytes"
	t.Setenv("JWT_SECRET", envSecret)
	runtimeCfg := config.DefaultConfig()
	runtimeCfg.Server.Host = "127.0.0.1"
	runtimeCfg.Server.Port = 18080
	runtimeCfg.Server.ProxyMode = "caddy"
	runtimeCfg.Server.TrustedProxies = []string{"127.0.0.1/32", "::1/128"}
	runtimeCfg.RateLimit.MemoryMaxEntries = 65536
	runtimeCfg.Admission.Argon2Pool = 8
	config.ConfigData = runtimeCfg
	config.ConfigPath = configPath
	config.ConfigFileExists = false
	core.SetRuntimeInstalled(false)

	router := gin.New()
	router.POST("/api/install/setup", SubmitInstall)

	body := map[string]any{
		"database_type":  "sqlite",
		"sqlite_path":    "data/installed.db",
		"admin_username": "rootadmin",
		"admin_password": "RootPass123",
		"admin_email":    "root@example.com",
	}
	jsonBody, err := json.Marshal(body)
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodPost, "/api/install/setup", bytes.NewReader(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	// Published runtime config and persisted config.yaml must retain startup listener/proxy config.
	require.Equal(t, "127.0.0.1", config.GetServerHost())
	require.Equal(t, 18080, config.GetServerPort())
	require.Equal(t, "caddy", config.GetServerProxyMode())
	require.Equal(t, []string{"127.0.0.1/32", "::1/128"}, config.GetServerTrustedProxies())

	require.NoError(t, config.LoadConfig(configPath))
	require.Equal(t, "127.0.0.1", config.GetServerHost())
	require.Equal(t, 18080, config.GetServerPort())
	require.Equal(t, "caddy", config.GetServerProxyMode())
	require.Equal(t, []string{"127.0.0.1/32", "::1/128"}, config.GetServerTrustedProxies())
	require.Equal(t, 65536, config.ConfigData.RateLimit.MemoryMaxEntries)
	require.Equal(t, 8, config.ConfigData.Admission.Argon2Pool)
	require.True(t, config.ConfigData.Security.HSTS.Enabled)
	require.Equal(t, envSecret, config.GetJWTSecret())
}

func TestSubmitInstallInvokesPostInstallActivator(t *testing.T) {
	kittest.IsolateServerSecrets(t)
	gin.SetMode(gin.TestMode)

	dir := t.TempDir()
	oldConfig := config.ConfigData
	oldConfigPath := config.ConfigPath
	oldConfigExists := config.ConfigFileExists
	oldInstalled := core.IsRuntimeInstalled()
	oldDB := core.DB
	oldSecretKey := kit.GetSecretKey()
	activated := 0
	SetPostInstallActivator(func() { activated++ })
	t.Cleanup(func() {
		SetPostInstallActivator(nil)
		core.CloseDatabase()
		core.DB = oldDB
		config.ConfigData = oldConfig
		config.ConfigPath = oldConfigPath
		config.ConfigFileExists = oldConfigExists
		core.SetRuntimeInstalled(oldInstalled)
		kit.SetSecretKeyBytes(oldSecretKey)
	})

	configPath := filepath.Join(dir, "config.yaml")
	config.ConfigData = config.DefaultConfig()
	config.ConfigPath = configPath
	config.ConfigFileExists = false
	core.SetRuntimeInstalled(false)

	router := gin.New()
	router.POST("/api/install/setup", SubmitInstall)

	jsonBody, err := json.Marshal(map[string]any{
		"database_type":  "sqlite",
		"sqlite_path":    "data/installed-activator.db",
		"admin_username": "rootadmin",
		"admin_password": "RootPass123",
		"admin_email":    "root@example.com",
	})
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodPost, "/api/install/setup", bytes.NewReader(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, 1, activated, "post-install runtime activator must run once installation completes")
}
