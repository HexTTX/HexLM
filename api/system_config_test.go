/******************************************************************************
 *  File: api/system_config_test.go
 *  Description: Unit tests for system_config module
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
	"net/http"
	"testing"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

const systemConfigTestSuperAdminID = "system-config-super-admin"

func setupSystemConfigTestEnv(t *testing.T) *gorm.DB {
	t.Helper()

	gin.SetMode(gin.TestMode)

	oldDB := core.DB
	oldLogger := kit.Logger
	oldSugaredLogger := kit.SugaredLogger
	require.NoError(t, kit.InitLogger("", "error", false))
	t.Cleanup(func() {
		if core.DB != nil {
			if sqlDB, err := core.DB.DB(); err == nil {
				require.NoError(t, sqlDB.Close())
			}
		}
		core.DB = oldDB
		kit.Logger = oldLogger
		kit.SugaredLogger = oldSugaredLogger
	})

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.SystemConfig{}, &models.OperationLog{}, &models.User{}))
	core.DB = db
	require.NoError(t, db.Create(&models.User{
		UserID:       systemConfigTestSuperAdminID,
		Username:     "system-config-root",
		PasswordHash: "test-password-hash",
		Role:         models.UserRoleSuperAdmin,
		Status:       models.AdminAccountStatusEnabled,
	}).Error)

	return db
}

func TestGetSystemConfigsMasksStoredCredentialCiphertext(t *testing.T) {
	db := setupSystemConfigTestEnv(t)
	stored := encryptedSystemConfigAPITestValue(t, "smtp-password")
	require.NoError(t, db.Create(&models.SystemConfig{
		ID:        "cfg-email-password",
		Key:       models.ConfigEmailPassword,
		Value:     stored,
		Category:  "email",
		Encrypted: true,
	}).Error)

	resp := invokeJSONHandler(t, GetSystemConfigs, http.MethodGet, "/system/config?category=email", nil, nil)
	require.Equal(t, http.StatusOK, resp.Code)
	require.NotContains(t, resp.Body.String(), "smtp-password")
	require.NotContains(t, resp.Body.String(), stored)

	body := decodeJSONBody(t, resp)
	config := body[models.ConfigEmailPassword].(map[string]any)
	value := config["value"].(string)
	require.Equal(t, "****", value)
}

func TestGetSystemConfigsAlwaysMasksSensitiveCredentialKeys(t *testing.T) {
	db := setupSystemConfigTestEnv(t)
	require.NoError(t, db.Create([]models.SystemConfig{
		{ID: "cfg-short-password", Key: models.ConfigEmailPassword, Value: "abc", Category: "email", Encrypted: true},
		{ID: "cfg-unmarked-secret", Key: models.ConfigSMSSecretKey, Value: "unmarked-secret", Category: "sms", Encrypted: false},
	}).Error)

	emailResp := invokeJSONHandler(t, GetSystemConfigs, http.MethodGet, "/system/config?category=email", nil, nil)
	require.Equal(t, http.StatusOK, emailResp.Code)
	require.NotContains(t, emailResp.Body.String(), "abc")
	emailConfig := decodeJSONBody(t, emailResp)[models.ConfigEmailPassword].(map[string]any)
	require.Equal(t, "****", emailConfig["value"])

	smsResp := invokeJSONHandler(t, GetSystemConfigs, http.MethodGet, "/system/config?category=sms", nil, nil)
	require.Equal(t, http.StatusOK, smsResp.Code)
	require.NotContains(t, smsResp.Body.String(), "unmarked-secret")
	smsConfig := decodeJSONBody(t, smsResp)[models.ConfigSMSSecretKey].(map[string]any)
	require.Equal(t, "****", smsConfig["value"])
}

func encryptedSystemConfigAPITestValue(t *testing.T, plaintext string) string {
	t.Helper()

	ciphertext, err := kit.EncryptKey(plaintext)
	require.NoError(t, err)
	return "enc:v1:" + ciphertext
}
