/******************************************************************************
 *  File: internal/services/system_config_service_test.go
 *  Description: Unit tests for system_config_service module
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
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupSystemConfigServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.SystemConfig{}))
	return db
}

func TestSystemConfigServiceListAndMapByCategory(t *testing.T) {
	db := setupSystemConfigServiceTestDB(t)
	service := NewSystemConfigService(db)

	require.NoError(t, db.Create(&models.SystemConfig{ID: "cfg-email-host", Key: models.ConfigEmailSMTPHost, Value: "smtp.example.com", Category: "email"}).Error)
	require.NoError(t, db.Create(&models.SystemConfig{ID: "cfg-sms-template", Key: models.ConfigSMSTemplateID, Value: "tpl-1", Category: "sms"}).Error)

	configs, err := service.ListByCategory("email")
	require.NoError(t, err)
	require.Len(t, configs, 1)
	require.Equal(t, models.ConfigEmailSMTPHost, configs[0].Key)

	mapped := service.MapByCategory("sms")
	require.Equal(t, "tpl-1", mapped[models.ConfigSMSTemplateID])
	require.NotContains(t, mapped, models.ConfigEmailSMTPHost)
}

func TestSystemConfigServiceGetValue(t *testing.T) {
	db := setupSystemConfigServiceTestDB(t)
	service := NewSystemConfigService(db)

	require.NoError(t, db.Create(&models.SystemConfig{ID: "cfg-email-enabled", Key: models.ConfigEmailEnabled, Value: "true", Category: "email"}).Error)

	require.Equal(t, "true", service.GetValue(models.ConfigEmailEnabled))
	require.Equal(t, "", service.GetValue("missing_key"))
}

func TestSystemConfigServiceSaveCategoryConfigs(t *testing.T) {
	db := setupSystemConfigServiceTestDB(t)
	service := NewSystemConfigService(db)
	setSystemConfigTestEnvironment(t, "development", "")

	err := service.SaveCategoryConfigs("email", map[string]string{
		models.ConfigEmailSMTPHost: "smtp.example.com",
		models.ConfigEmailPassword: "secret-password",
		"unsupported_key":          "ignored",
	})
	require.NoError(t, err)

	var host models.SystemConfig
	require.NoError(t, db.Where("key = ?", models.ConfigEmailSMTPHost).First(&host).Error)
	require.Equal(t, "smtp.example.com", host.Value)
	require.False(t, host.Encrypted)

	var password models.SystemConfig
	require.NoError(t, db.Where("key = ?", models.ConfigEmailPassword).First(&password).Error)
	require.True(t, strings.HasPrefix(password.Value, "enc:v1:"))
	require.NotContains(t, password.Value, "secret-password")
	require.True(t, password.Encrypted)
	require.Equal(t, "secret-password", service.MapByCategory("email")[models.ConfigEmailPassword])
	require.Equal(t, "secret-password", service.GetValue(models.ConfigEmailPassword))

	var count int64
	require.NoError(t, db.Model(&models.SystemConfig{}).Where("key = ?", "unsupported_key").Count(&count).Error)
	require.Zero(t, count)
}

func TestSystemConfigServiceSaveCategoryConfigsRollsBackOnSecondWriteFailure(t *testing.T) {
	db := setupSystemConfigServiceTestDB(t)
	serviceDB := db.Session(&gorm.Session{SkipDefaultTransaction: true})
	service := NewSystemConfigService(serviceDB)

	injected := errors.New("injected system config write failure")
	callbackName := "test:fail_system_config_second_write"
	createCount := 0
	require.NoError(t, serviceDB.Callback().Create().Before("gorm:create").Register(callbackName, func(tx *gorm.DB) {
		if _, ok := tx.Statement.Dest.(*models.SystemConfig); !ok {
			return
		}
		createCount++
		if createCount == 2 {
			_ = tx.AddError(injected)
		}
	}))
	t.Cleanup(func() {
		require.NoError(t, serviceDB.Callback().Create().Remove(callbackName))
	})

	err := service.SaveCategoryConfigs("email", map[string]string{
		models.ConfigEmailSMTPHost: "smtp.example.com",
		models.ConfigEmailFromName: "HexLM",
	})
	require.ErrorIs(t, err, injected)

	var count int64
	require.NoError(t, db.Model(&models.SystemConfig{}).Where("category = ?", "email").Count(&count).Error)
	require.Zero(t, count)
}

func TestSystemConfigServiceRejectsUnsafeDeliveryTargetsBeforeWriting(t *testing.T) {
	tests := []struct {
		name       string
		category   string
		values     map[string]string
		checkedKey string
	}{
		{
			name:     "email loopback host",
			category: "email",
			values: map[string]string{
				models.ConfigEmailSMTPHost: "127.0.0.1",
				models.ConfigEmailFromName: "must-not-persist",
			},
			checkedKey: models.ConfigEmailFromName,
		},
		{
			name:     "sms insecure endpoint",
			category: "sms",
			values: map[string]string{
				models.ConfigSMSProvider: "tencent",
				models.ConfigSMSEndpoint: "http://127.0.0.1:8080/sms",
			},
			checkedKey: models.ConfigSMSProvider,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := setupSystemConfigServiceTestDB(t)
			service := NewSystemConfigService(db)

			err := service.SaveCategoryConfigs(tt.category, tt.values)
			require.Error(t, err)

			var count int64
			require.NoError(t, db.Model(&models.SystemConfig{}).Where("key = ?", tt.checkedKey).Count(&count).Error)
			require.Zero(t, count, "unsafe config must not partially persist")
		})
	}
}

func TestSystemDeliveryTargetPolicyHasRuntimeDialGuard(t *testing.T) {
	source, err := os.ReadFile("system_delivery_target.go")
	if err != nil {
		t.Fatal("system delivery target policy must exist")
	}
	contents := string(source)
	for _, required := range []string{"DialContext", "LookupIPAddr", "CheckRedirect"} {
		if !strings.Contains(contents, required) {
			t.Fatalf("system delivery target policy must include %s", required)
		}
	}
}

func TestSystemDeliveryRuntimePolicyRejectsReboundHostsAndRedirectsBeforeDial(t *testing.T) {
	oldLookupIPAddr := systemDeliveryLookupIPAddr
	oldDialContext := systemDeliveryDialContext
	dialed := false
	systemDeliveryLookupIPAddr = func(context.Context, string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.ParseIP("127.0.0.1")}}, nil
	}
	systemDeliveryDialContext = func(context.Context, string, string) (net.Conn, error) {
		dialed = true
		return nil, errors.New("dial must not occur")
	}
	t.Cleanup(func() {
		systemDeliveryLookupIPAddr = oldLookupIPAddr
		systemDeliveryDialContext = oldDialContext
	})

	client := NewSafeSystemDeliveryHTTPClient()
	request, err := http.NewRequest(http.MethodPost, "https://delivery.example.test/send", nil)
	require.NoError(t, err)
	_, err = client.Do(request)
	require.Error(t, err)
	require.False(t, dialed, "DNS-rebound HTTP target must not be dialed")

	_, err = DialSystemDeliveryContext(context.Background(), "tcp", "smtp.example.test:587")
	require.Error(t, err)
	require.False(t, dialed, "DNS-rebound SMTP target must not be dialed")

	redirectURL, err := url.Parse("https://127.0.0.1/redirect")
	require.NoError(t, err)
	require.Error(t, client.CheckRedirect(&http.Request{URL: redirectURL}, nil))
}

func TestSystemConfigServiceSaveCategoryConfigsSkipsMaskedEncryptedValues(t *testing.T) {
	db := setupSystemConfigServiceTestDB(t)
	service := NewSystemConfigService(db)

	require.NoError(t, db.Create(&models.SystemConfig{
		ID:        "cfg-sms-secret",
		Key:       models.ConfigSMSSecretKey,
		Value:     encryptedSystemConfigTestValue(t, "original-secret"),
		Category:  "sms",
		Encrypted: true,
	}).Error)

	err := service.SaveCategoryConfigs("sms", map[string]string{
		models.ConfigSMSSecretKey: "****",
		models.ConfigSMSSignName:  "Hexon",
	})
	require.NoError(t, err)

	require.Equal(t, "original-secret", service.GetValue(models.ConfigSMSSecretKey))
	require.Equal(t, "Hexon", service.GetValue(models.ConfigSMSSignName))
}

func TestSystemConfigServiceSaveRejectsUnreadableExistingCredential(t *testing.T) {
	db := setupSystemConfigServiceTestDB(t)
	service := NewSystemConfigService(db)
	require.NoError(t, db.Create(&models.SystemConfig{
		ID: "cfg-unreadable", Key: models.ConfigSMSSecretKey,
		Value: "enc:v1:not-valid-ciphertext", Category: "sms", Encrypted: true,
	}).Error)

	err := service.SaveCategoryConfigs("sms", map[string]string{
		models.ConfigSMSSignName:  "Hexon",
		models.ConfigSMSSecretKey: "****",
	})
	require.ErrorIs(t, err, ErrSystemConfigCredentialUnavailable)

	var stored models.SystemConfig
	require.ErrorIs(t, db.Where("key = ?", models.ConfigSMSSignName).First(&stored).Error, gorm.ErrRecordNotFound)
}

func TestSystemConfigServiceSavesCredentialThatResemblesLegacyMask(t *testing.T) {
	db := setupSystemConfigServiceTestDB(t)
	service := NewSystemConfigService(db)
	setSystemConfigTestEnvironment(t, "development", "")

	require.NoError(t, service.SaveCategoryConfigs("sms", map[string]string{
		models.ConfigSMSSecretKey: "aa****bb",
	}))

	var stored models.SystemConfig
	require.NoError(t, db.Where("key = ?", models.ConfigSMSSecretKey).First(&stored).Error)
	require.NotEqual(t, "aa****bb", stored.Value)
	require.Equal(t, "aa****bb", service.GetValue(models.ConfigSMSSecretKey))
}

func TestSystemConfigServiceRejectsMalformedAndLegacySensitiveValuesAtRuntime(t *testing.T) {
	db := setupSystemConfigServiceTestDB(t)
	service := NewSystemConfigService(db)

	require.NoError(t, db.Create([]models.SystemConfig{
		{ID: "cfg-malformed", Key: models.ConfigEmailPassword, Value: "enc:v1:not-valid-ciphertext", Category: "email", Encrypted: true},
		{ID: "cfg-legacy", Key: models.ConfigSMSSecretKey, Value: "legacy-plaintext-secret", Category: "sms", Encrypted: true},
	}).Error)

	require.Empty(t, service.GetValue(models.ConfigEmailPassword))
	require.NotContains(t, service.MapByCategory("email"), models.ConfigEmailPassword)
	require.Empty(t, service.GetValue(models.ConfigSMSSecretKey))
	require.NotContains(t, service.MapByCategory("sms"), models.ConfigSMSSecretKey)
}

func TestSystemConfigServiceRejectsSensitiveWritesWithoutProductionMasterSalt(t *testing.T) {
	db := setupSystemConfigServiceTestDB(t)
	service := NewSystemConfigService(db)
	setSystemConfigTestEnvironment(t, "production", "")
	config.ConfigData.Preflight.Bypass = true

	err := service.SaveCategoryConfigs("email", map[string]string{
		models.ConfigEmailPassword: "smtp-password",
	})
	require.Error(t, err)

	var count int64
	require.NoError(t, db.Model(&models.SystemConfig{}).Where("key = ?", models.ConfigEmailPassword).Count(&count).Error)
	require.Zero(t, count)
}

func TestSystemConfigServiceRejectsDefaultAndInvalidProductionMasterSalt(t *testing.T) {
	tests := []struct {
		name       string
		masterSalt string
	}{
		{name: "development default", masterSalt: "HexLm-Dev-Salt-Change-In-Production-2026"},
		{name: "invalid format", masterSalt: "not-base64"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := setupSystemConfigServiceTestDB(t)
			service := NewSystemConfigService(db)
			setSystemConfigTestEnvironment(t, "production", tt.masterSalt)

			err := service.SaveCategoryConfigs("email", map[string]string{
				models.ConfigEmailPassword: "smtp-password",
			})
			require.Error(t, err)

			var count int64
			require.NoError(t, db.Model(&models.SystemConfig{}).Where("key = ?", models.ConfigEmailPassword).Count(&count).Error)
			require.Zero(t, count)
		})
	}
}

func setSystemConfigTestEnvironment(t *testing.T, environment, masterSalt string) {
	t.Helper()

	previousConfig := config.ConfigData
	previousSalt, saltWasSet := os.LookupEnv("HEXLM_MASTER_SALT")
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.App.Environment = environment
	if masterSalt == "" {
		require.NoError(t, os.Unsetenv("HEXLM_MASTER_SALT"))
	} else {
		require.NoError(t, os.Setenv("HEXLM_MASTER_SALT", masterSalt))
	}
	t.Cleanup(func() {
		config.ConfigData = previousConfig
		if saltWasSet {
			require.NoError(t, os.Setenv("HEXLM_MASTER_SALT", previousSalt))
			return
		}
		require.NoError(t, os.Unsetenv("HEXLM_MASTER_SALT"))
	})
}

func encryptedSystemConfigTestValue(t *testing.T, plaintext string) string {
	t.Helper()

	ciphertext, err := kit.EncryptKey(plaintext)
	require.NoError(t, err)
	return "enc:v1:" + ciphertext
}

func TestSystemConfigServiceSaveCategoryConfigsRejectsInvalidCategory(t *testing.T) {
	db := setupSystemConfigServiceTestDB(t)
	service := NewSystemConfigService(db)

	err := service.SaveCategoryConfigs("unknown", map[string]string{
		models.ConfigEmailSMTPHost: "smtp.example.com",
	})
	require.Error(t, err)
	require.True(t, errors.Is(err, ErrInvalidSystemConfigCategory))
}
