/******************************************************************************
 *  File: internal/services/app_key_reencryption_service_test.go
 *  Description: Unit tests for app_key_reencryption_service module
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

package services

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupAppKeyReencryptionTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.OperationLog{}))
	return db
}

func setupAppKeyReencryptionKeys(t *testing.T) {
	t.Helper()

	tempDir := t.TempDir()
	previousConfig := config.ConfigData
	previousPath := config.ConfigPath
	config.ConfigData = config.DefaultConfig()
	config.ConfigPath = filepath.Join(tempDir, "config.yaml")
	config.ConfigData.Database.Path = filepath.Join(tempDir, "data", "test.db")
	require.NoError(t, os.MkdirAll(filepath.Dir(config.ConfigData.Database.Path), 0755))
	require.NoError(t, kit.InitKeyPair())
	t.Cleanup(func() {
		config.ConfigData = previousConfig
		config.ConfigPath = previousPath
		_ = kit.ReloadKeyPair()
	})
}

func createEncryptedAppForReencryption(t *testing.T, db *gorm.DB, appID string) models.App {
	t.Helper()

	app := models.App{
		AppID:            appID,
		UserID:           "owner-1",
		Name:             appID,
		SecretKey:        "secret-" + appID,
		ObfuscationKey:   "obfuscation-" + appID,
		SignKey:          "sign-" + appID,
		MLKEMPrivateKey:  "mlkem-" + appID,
		EdPrivateKey:     "ed-" + appID,
		X25519PrivateKey: "x25519-" + appID,
		EncryptionMode:   "dynamic",
		Status:           "active",
	}
	require.NoError(t, db.Create(&app).Error)
	return app
}

func TestSecurityCenterServiceReencryptAppKeysDryRun(t *testing.T) {
	setupAppKeyReencryptionKeys(t)
	db := setupAppKeyReencryptionTestDB(t)
	createEncryptedAppForReencryption(t, db, "app-dry-run")

	var before rawAppKeyRecord
	require.NoError(t, db.Table("apps").Where("app_id = ?", "app-dry-run").Scan(&before).Error)

	result, err := NewSecurityCenterService(db).ReencryptAppKeys(AppKeyReencryptionRequest{DryRun: true})
	require.NoError(t, err)
	require.True(t, result.DryRun)
	require.Equal(t, 1, result.TotalApps)
	require.Equal(t, 1, result.CheckedApps)
	require.Equal(t, 6, result.TotalFields)
	require.Equal(t, 6, result.CheckedFields)
	require.Equal(t, 0, result.FailedFields)
	require.Empty(t, result.Failures)

	var after rawAppKeyRecord
	require.NoError(t, db.Table("apps").Where("app_id = ?", "app-dry-run").Scan(&after).Error)
	require.Equal(t, before.EncryptedSessionKey, after.EncryptedSessionKey)
	require.Equal(t, before.SecretKeyEncrypted, after.SecretKeyEncrypted)
}

func TestSecurityCenterServiceReencryptAppKeysRequiresConfirm(t *testing.T) {
	db := setupAppKeyReencryptionTestDB(t)

	_, err := NewSecurityCenterService(db).ReencryptAppKeys(AppKeyReencryptionRequest{})
	require.ErrorContains(t, err, "必须先确认")
}

func TestSecurityCenterServiceReencryptAppKeysReportsFieldFailure(t *testing.T) {
	setupAppKeyReencryptionKeys(t)
	db := setupAppKeyReencryptionTestDB(t)
	createEncryptedAppForReencryption(t, db, "app-failure")
	require.NoError(t, db.Table("apps").Where("app_id = ?", "app-failure").Update("secret_key_encrypted", base64.StdEncoding.EncodeToString([]byte("bad-ciphertext"))).Error)

	var before rawAppKeyRecord
	require.NoError(t, db.Table("apps").Where("app_id = ?", "app-failure").Scan(&before).Error)

	result, err := NewSecurityCenterService(db).ReencryptAppKeys(AppKeyReencryptionRequest{DryRun: true})
	require.NoError(t, err)
	require.Equal(t, 1, result.FailedFields)
	require.Equal(t, 5, result.CheckedFields)
	require.Len(t, result.Failures, 1)
	require.Equal(t, "secret_key_encrypted", result.Failures[0].Field)
	require.Equal(t, appKeyReencryptionFailureMessage, result.Failures[0].Error)
	require.NotContains(t, result.Failures[0].Error, "bad-ciphertext")

	result, err = NewSecurityCenterService(db).ReencryptAppKeys(AppKeyReencryptionRequest{Confirm: true})
	require.NoError(t, err)
	require.Equal(t, 1, result.FailedFields)
	require.Equal(t, 0, result.ReencryptedFields)

	var after rawAppKeyRecord
	require.NoError(t, db.Table("apps").Where("app_id = ?", "app-failure").Scan(&after).Error)
	require.Equal(t, before.EncryptedSessionKey, after.EncryptedSessionKey)
	require.Equal(t, before.SecretKeyEncrypted, after.SecretKeyEncrypted)

	var log models.OperationLog
	require.NoError(t, db.Where("module = ? AND action = ?", "security_center", appKeyReencryptionAction).First(&log).Error)
	require.Contains(t, log.Detail, `"failure_count":1`)
	require.Contains(t, log.Detail, `"failure_summary":[{"app_id":"app-failure","field":"secret_key_encrypted"}]`)
	require.NotContains(t, log.Detail, "bad-ciphertext")
}

func TestSecurityCenterServiceReencryptAppKeysTruncatesFailureSummary(t *testing.T) {
	setupAppKeyReencryptionKeys(t)
	db := setupAppKeyReencryptionTestDB(t)
	createEncryptedAppForReencryption(t, db, "app-truncated")
	require.NoError(t, db.Table("apps").Where("app_id = ?", "app-truncated").Updates(map[string]interface{}{
		"secret_key_encrypted":         base64.StdEncoding.EncodeToString([]byte("bad-ciphertext-1")),
		"obfuscation_key_encrypted":    base64.StdEncoding.EncodeToString([]byte("bad-ciphertext-2")),
		"sign_key_encrypted":           base64.StdEncoding.EncodeToString([]byte("bad-ciphertext-3")),
		"mlkem_private_key_encrypted":  base64.StdEncoding.EncodeToString([]byte("bad-ciphertext-4")),
		"ed_private_key_encrypted":     base64.StdEncoding.EncodeToString([]byte("bad-ciphertext-5")),
		"x25519_private_key_encrypted": base64.StdEncoding.EncodeToString([]byte("bad-ciphertext-6")),
	}).Error)

	result, err := NewSecurityCenterService(db).ReencryptAppKeys(AppKeyReencryptionRequest{Confirm: true})
	require.NoError(t, err)
	require.Equal(t, 6, result.FailedFields)
	require.Len(t, result.Failures, 6)
	for _, failure := range result.Failures {
		require.Equal(t, appKeyReencryptionFailureMessage, failure.Error)
		require.NotContains(t, failure.Error, "bad-ciphertext")
	}

	var log models.OperationLog
	require.NoError(t, db.Where("module = ? AND action = ?", "security_center", appKeyReencryptionAction).First(&log).Error)
	var detail struct {
		FailureCount   int `json:"failure_count"`
		FailureSummary []struct {
			AppID string `json:"app_id"`
			Field string `json:"field"`
		} `json:"failure_summary"`
		FailureTruncated bool `json:"failure_truncated"`
	}
	require.NoError(t, json.Unmarshal([]byte(log.Detail), &detail))
	require.Equal(t, 6, detail.FailureCount)
	require.Len(t, detail.FailureSummary, 5)
	require.True(t, detail.FailureTruncated)
}

func TestSecurityCenterServiceReencryptAppKeysExecuteSuccessAndAudits(t *testing.T) {
	setupAppKeyReencryptionKeys(t)
	db := setupAppKeyReencryptionTestDB(t)
	createEncryptedAppForReencryption(t, db, "app-execute")

	var before rawAppKeyRecord
	require.NoError(t, db.Table("apps").Where("app_id = ?", "app-execute").Scan(&before).Error)

	result, err := NewSecurityCenterService(db).ReencryptAppKeys(AppKeyReencryptionRequest{
		Confirm:   true,
		UserID:    "admin-1",
		Reason:    "replace compromised key material",
		IP:        "127.0.0.1",
		UserAgent: "test-agent",
	})
	require.NoError(t, err)
	require.False(t, result.DryRun)
	require.Equal(t, 1, result.ReencryptedApps)
	require.Equal(t, 6, result.ReencryptedFields)
	require.Equal(t, 0, result.FailedFields)

	var after rawAppKeyRecord
	require.NoError(t, db.Table("apps").Where("app_id = ?", "app-execute").Scan(&after).Error)
	require.NotEqual(t, before.EncryptedSessionKey, after.EncryptedSessionKey)
	require.NotEqual(t, before.SecretKeyEncrypted, after.SecretKeyEncrypted)

	decrypted, err := kit.DecryptAppKey(after.EncryptedSessionKey, after.SecretKeyEncrypted)
	require.NoError(t, err)
	require.Equal(t, "secret-app-execute", decrypted)

	var log models.OperationLog
	require.NoError(t, db.Where("module = ? AND action = ?", "security_center", appKeyReencryptionAction).First(&log).Error)
	require.Equal(t, "admin-1", log.UserID)
	require.Equal(t, "app_keys", log.TargetID)
	require.True(t, log.Success)
	require.Contains(t, log.Detail, "replace compromised key material")
	require.NotContains(t, log.Detail, "secret-app-execute")
	require.NotContains(t, log.Detail, after.SecretKeyEncrypted)
}
