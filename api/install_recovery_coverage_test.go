/******************************************************************************
 *  File: api/install_recovery_coverage_test.go
 *  Description: Supplementary coverage tests for install_recovery
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-25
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
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/internal/kit"
	"hexlm/internal/kit/kittest"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestSubmitInstallPublishesCompletedSQLiteInstallation(t *testing.T) {
	secretsPath := kittest.IsolateServerSecrets(t)
	gin.SetMode(gin.TestMode)

	dir := t.TempDir()
	previousDB := core.DB
	previousConfig := config.ConfigData
	previousConfigPath := config.ConfigPath
	previousConfigExists := config.ConfigFileExists
	previousInstalled := core.IsRuntimeInstalled()
	previousSecretKey := append([]byte(nil), kit.SecretKey...)
	t.Cleanup(func() {
		core.CloseDatabase()
		core.DB = previousDB
		config.ConfigData = previousConfig
		config.ConfigPath = previousConfigPath
		config.ConfigFileExists = previousConfigExists
		core.SetRuntimeInstalled(previousInstalled)
		kit.SecretKey = previousSecretKey
	})

	config.ConfigData = config.DefaultConfig()
	config.ConfigPath = filepath.Join(dir, "config.yaml")
	config.ConfigFileExists = false
	core.SetRuntimeInstalled(false)

	body, err := json.Marshal(map[string]any{
		"database_type":  "sqlite",
		"sqlite_path":    filepath.Join(dir, "install.db"),
		"admin_username": "installer",
		"admin_password": "SecurePass1!",
		"admin_email":    "installer@example.com",
		"server_port":    9090,
		"redis_enabled":  true,
		"redis_addr":     "127.0.0.1:6379",
		"redis_db":       2,
	})
	require.NoError(t, err)

	router := gin.New()
	router.POST("/api/install/setup", SubmitInstall)
	req := httptest.NewRequest(http.MethodPost, "/api/install/setup", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	var response map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	require.Equal(t, "安装完成", response["message"])
	require.Equal(t, true, response["installed"])
	require.True(t, core.IsRuntimeInstalled())
	require.True(t, core.HasInstallLock())
	require.False(t, core.HasInstallPending())
	require.NotNil(t, core.DB)
	core.SetRuntimeInstalled(false)
	installed, reason := core.DetectInstallStatus()
	require.True(t, installed)
	require.Equal(t, "ok", reason)
	core.SetRuntimeInstalled(true)

	require.NotNil(t, config.ConfigData)
	require.Equal(t, "installer", config.ConfigData.Admin.Username)
	require.Equal(t, "installer@example.com", config.ConfigData.Admin.Email)
	require.Equal(t, filepath.Join(dir, "install.db"), config.ConfigData.Database.Path)
	require.Equal(t, 9090, config.ConfigData.Server.Port)
	require.True(t, config.ConfigData.Redis.Enabled)
	require.Equal(t, "127.0.0.1:6379", config.ConfigData.Redis.Addr)
	require.Equal(t, 2, config.ConfigData.Redis.DB)
	require.NotEmpty(t, kit.SecretKey)

	configBytes, err := os.ReadFile(config.ConfigPath)
	require.NoError(t, err)
	require.Contains(t, string(configBytes), "username: installer")
	require.Contains(t, string(configBytes), "path: "+filepath.Join(dir, "install.db"))

	// The installer leaves a secrets file behind and activates it for the running process.
	installedSecrets, err := kit.ReadServerSecretsFile(secretsPath)
	require.NoError(t, err)
	require.True(t, kit.ServerSecretsLoaded())
	require.NotContains(t, string(configBytes), base64.StdEncoding.EncodeToString(installedSecrets.StorageKey))
}

func TestSubmitInstallKeepsRecoveryStateWhenCompletionMarkerIsInvalid(t *testing.T) {
	kittest.IsolateServerSecrets(t)
	gin.SetMode(gin.TestMode)

	dir := t.TempDir()
	previousDB := core.DB
	previousConfig := config.ConfigData
	previousConfigPath := config.ConfigPath
	previousConfigExists := config.ConfigFileExists
	previousInstalled := core.IsRuntimeInstalled()
	previousSecretKey := append([]byte(nil), kit.SecretKey...)
	t.Cleanup(func() {
		core.CloseDatabase()
		core.DB = previousDB
		config.ConfigData = previousConfig
		config.ConfigPath = previousConfigPath
		config.ConfigFileExists = previousConfigExists
		core.SetRuntimeInstalled(previousInstalled)
		kit.SecretKey = previousSecretKey
	})

	config.ConfigData = config.DefaultConfig()
	config.ConfigPath = filepath.Join(dir, "config.yaml")
	config.ConfigFileExists = false
	core.SetRuntimeInstalled(false)
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "data"), 0750))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "data", "install.lock"), nil, 0600))

	body, err := json.Marshal(map[string]any{
		"database_type":  "sqlite",
		"sqlite_path":    filepath.Join(dir, "install.db"),
		"admin_username": "installer",
		"admin_password": "SecurePass1!",
		"admin_email":    "installer@example.com",
	})
	require.NoError(t, err)

	router := gin.New()
	router.POST("/api/install/setup", SubmitInstall)
	req := httptest.NewRequest(http.MethodPost, "/api/install/setup", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusInternalServerError, rec.Code)
	var response map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	require.Equal(t, installInitializationRetryMessage, response["error"])
	require.True(t, core.HasInstallPending())
	require.False(t, core.HasInstallLock())
	require.False(t, core.IsRuntimeInstalled())
	require.Nil(t, core.DB)
	require.NotEqual(t, "installer", config.ConfigData.Admin.Username)
}
