/******************************************************************************
 *  File: api/security_center_test.go
 *  Description: Unit tests for security_center module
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
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupSecurityCenterAPITest(t *testing.T) *gorm.DB {
	t.Helper()

	gin.SetMode(gin.TestMode)
	tempDir := t.TempDir()
	previousConfig := config.ConfigData
	previousPath := config.ConfigPath
	previousLogger := kit.Logger
	previousSugaredLogger := kit.SugaredLogger
	config.ConfigData = config.DefaultConfig()
	config.ConfigPath = filepath.Join(tempDir, "config.yaml")
	config.ConfigData.Database.Path = filepath.Join(tempDir, "data", "test.db")
	require.NoError(t, os.MkdirAll(filepath.Dir(config.ConfigData.Database.Path), 0755))
	require.NoError(t, kit.InitKeyPair())
	require.NoError(t, kit.InitLogger("", "error", false))
	t.Cleanup(func() {
		config.ConfigData = previousConfig
		config.ConfigPath = previousPath
		kit.Logger = previousLogger
		kit.SugaredLogger = previousSugaredLogger
		_ = kit.ReloadKeyPair()
	})

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.OperationLog{}, &models.SystemConfig{}))
	previousDB := core.DB
	core.DB = db
	t.Cleanup(func() {
		core.DB = previousDB
	})
	return db
}

func performAppKeyReencryptionRequest(body map[string]interface{}) *httptest.ResponseRecorder {
	data, _ := json.Marshal(body)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/system/security/app-keys/reencrypt", bytes.NewReader(data))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Request.Header.Set("User-Agent", "api-test")
	c.Set("user_id", "admin-api")
	ExecuteAppKeyReencryption(c)
	return recorder
}

func performUpdateSecurityCenterRequest(body map[string]interface{}) *httptest.ResponseRecorder {
	data, _ := json.Marshal(body)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/system/security", bytes.NewReader(data))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Request.Header.Set("User-Agent", "api-test")
	c.Set("user_id", "admin-api")
	UpdateSecurityCenter(c)
	return recorder
}

func TestUpdateSecurityCenterSavesRegistrationIPDailyLimit(t *testing.T) {
	db := setupSecurityCenterAPITest(t)

	recorder := performUpdateSecurityCenterRequest(map[string]interface{}{"registration_ip_daily_limit": 12})

	require.Equal(t, http.StatusOK, recorder.Code)
	var limit models.SystemConfig
	require.NoError(t, db.Where("key = ?", models.ConfigRegistrationIPDailyLimit).First(&limit).Error)
	require.Equal(t, "12", limit.Value)
	var log models.OperationLog
	require.NoError(t, db.Where("module = ? AND action = ?", "security_center", "update_config").First(&log).Error)
	require.Equal(t, "admin-api", log.UserID)
	require.True(t, log.Success)

	recorder = performUpdateSecurityCenterRequest(map[string]interface{}{"registration_ip_daily_limit": -1})
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	require.Contains(t, recorder.Body.String(), "每日成功注册上限不能小于 0")
}

func TestUpdateSecurityCenterRollsBackConfigBatchAndSkipsAuditOnWriteFailure(t *testing.T) {
	db := setupSecurityCenterAPITest(t)
	require.NoError(t, db.Create(&models.SystemConfig{
		ID: "cfg-existing", Key: models.ConfigLoginCaptchaEnabled, Value: "false", Category: "security", Encrypted: false,
	}).Error)

	injected := errors.New("injected security config write failure")
	callbackName := "test:fail_security_center_api_middle_write"
	require.NoError(t, db.Callback().Create().Before("gorm:create").Register(callbackName, func(tx *gorm.DB) {
		cfg, ok := tx.Statement.Dest.(*models.SystemConfig)
		if ok && cfg.Key == models.ConfigLoginCaptchaLockEnabled {
			_ = tx.AddError(injected)
		}
	}))
	t.Cleanup(func() {
		require.NoError(t, db.Callback().Create().Remove(callbackName))
	})

	recorder := performUpdateSecurityCenterRequest(map[string]interface{}{
		"captcha_enabled":      true,
		"captcha_lock_enabled": true,
	})
	require.Equal(t, http.StatusInternalServerError, recorder.Code)

	var existing models.SystemConfig
	require.NoError(t, db.Where("key = ?", models.ConfigLoginCaptchaEnabled).First(&existing).Error)
	require.Equal(t, "false", existing.Value)

	var created int64
	require.NoError(t, db.Model(&models.SystemConfig{}).Where("key = ?", models.ConfigLoginCaptchaLockEnabled).Count(&created).Error)
	require.Zero(t, created)

	var logs int64
	require.NoError(t, db.Model(&models.OperationLog{}).Where("module = ? AND action = ?", "security_center", "update_config").Count(&logs).Error)
	require.Zero(t, logs)
}

func TestExecuteAppKeyReencryptionRejectsInvalidJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/system/security/app-keys/reencrypt", bytes.NewBufferString("{"))
	c.Request.Header.Set("Content-Type", "application/json")

	ExecuteAppKeyReencryption(c)

	require.Equal(t, http.StatusBadRequest, recorder.Code)
	require.Contains(t, recorder.Body.String(), "参数错误")
}

func TestExecuteAppKeyReencryptionRequiresConfirmForExecute(t *testing.T) {
	setupSecurityCenterAPITest(t)

	recorder := performAppKeyReencryptionRequest(map[string]interface{}{"dry_run": false})

	require.Equal(t, http.StatusBadRequest, recorder.Code)
	require.Contains(t, recorder.Body.String(), "必须先确认")
}

func TestExecuteAppKeyReencryptionDryRunAndExecute(t *testing.T) {
	db := setupSecurityCenterAPITest(t)
	app := models.App{
		AppID:          "app-api",
		UserID:         "owner-api",
		Name:           "API App",
		SecretKey:      "secret-api",
		ObfuscationKey: "obfuscation-api",
		SignKey:        "sign-api",
		EncryptionMode: "dynamic",
		Status:         "active",
	}
	require.NoError(t, db.Create(&app).Error)

	recorder := performAppKeyReencryptionRequest(map[string]interface{}{"dry_run": true})

	require.Equal(t, http.StatusOK, recorder.Code)
	require.Contains(t, recorder.Body.String(), `"dry_run":true`)
	require.Contains(t, recorder.Body.String(), `"checked_fields":3`)

	recorder = performAppKeyReencryptionRequest(map[string]interface{}{"dry_run": false, "confirm": true})

	require.Equal(t, http.StatusOK, recorder.Code)
	require.Contains(t, recorder.Body.String(), `"dry_run":false`)
	require.Contains(t, recorder.Body.String(), `"reencrypted_fields":3`)

	var log models.OperationLog
	require.NoError(t, db.Where("module = ? AND action = ?", "security_center", "app_key_reencrypt").First(&log).Error)
	require.Equal(t, "admin-api", log.UserID)
	require.True(t, log.Success)
}

func TestExecuteAppKeyReencryptionRedactsFailureDetails(t *testing.T) {
	db := setupSecurityCenterAPITest(t)
	app := models.App{
		AppID:          "app-api-failure",
		UserID:         "owner-api",
		Name:           "API App Failure",
		SecretKey:      "secret-api-failure",
		ObfuscationKey: "obfuscation-api-failure",
		SignKey:        "sign-api-failure",
		EncryptionMode: "dynamic",
		Status:         "active",
	}
	require.NoError(t, db.Create(&app).Error)
	require.NoError(t, db.Table("apps").Where("app_id = ?", "app-api-failure").Update("secret_key_encrypted", "bad-ciphertext").Error)

	recorder := performAppKeyReencryptionRequest(map[string]interface{}{"dry_run": false, "confirm": true})

	require.Equal(t, http.StatusOK, recorder.Code)
	require.Contains(t, recorder.Body.String(), `"error":"密钥重加密失败"`)
	require.NotContains(t, recorder.Body.String(), "bad-ciphertext")
}
