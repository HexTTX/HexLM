/******************************************************************************
 *  File: database/core/client_config_cache_test.go
 *  Description: Unit tests for client_config_cache module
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

package core

import (
	"encoding/json"
	"testing"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupClientConfigCacheTest(t *testing.T) *testCache {
	t.Helper()
	oldDB := DB
	oldCache := Cache

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.AppVersion{}, &models.Announcement{}))
	DB = db
	cache := &testCache{values: map[string]string{}}
	Cache = cache

	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		DB = oldDB
		Cache = oldCache
	})

	return cache
}

func TestConfigSignatureV1FixedVectorAndCoveredFieldTampering(t *testing.T) {
	cfg := &ClientConfig{
		EncryptionMode: "dynamic",
		ConsultKey:     "X25519-public+/=",
		SignKey:        "legacy-sign-key-is-not-covered",
		BillingMode:    "points",
	}

	const signKey = "v1-fixed-secret"
	const signature = "ce6e828c7d5f8296f893ed9a38a11def16ddf6c2e458a86316b3928a06fee5ee"

	require.Equal(t, signature, GenerateConfigSignature(cfg, signKey))
	require.False(t, VerifyConfigSignature(cfg, "secret", signature))
	require.True(t, VerifyConfigSignature(cfg, signKey, signature))

	for name, mutate := range map[string]func(*ClientConfig){
		"encryption_mode": func(config *ClientConfig) { config.EncryptionMode = "static" },
		"consult_key":     func(config *ClientConfig) { config.ConsultKey = "other-public-key" },
		"billing_mode":    func(config *ClientConfig) { config.BillingMode = "time" },
	} {
		t.Run(name, func(t *testing.T) {
			tampered := *cfg
			mutate(&tampered)
			require.False(t, VerifyConfigSignature(&tampered, signKey, signature))
		})
	}

	withDifferentLegacySignKey := *cfg
	withDifferentLegacySignKey.SignKey = "another-legacy-sign-key"
	require.True(t, VerifyConfigSignature(&withDifferentLegacySignKey, signKey, signature))
	require.Equal(t, "", GenerateConfigSignature(cfg, ""))
	require.True(t, VerifyConfigSignature(cfg, "", ""))
}

func TestGetClientConfigBuildsAndCachesActiveAppConfig(t *testing.T) {
	cache := setupClientConfigCacheTest(t)
	require.NoError(t, DB.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID:             "app-client-config",
		UserID:            "owner",
		Name:              "Client Config",
		Status:            "active",
		EncryptionMode:    "dynamic",
		X25519PublicKey:   "x25519-public",
		HeartbeatInterval: 45,
		LoginMode:         "account,card",
		BillingMode:       "points",
		MinVersion:        "1.2.3",
	}).Error)
	require.NoError(t, DB.Create(&models.Announcement{
		AnnouncementID: "ann-client-config",
		AppID:          "app-client-config",
		Title:          "Notice",
		Content:        "Content",
		Type:           "popup",
		Category:       models.AnnouncementCategorySystem,
		Status:         models.AnnouncementStatusPublished,
		Priority:       10,
	}).Error)

	cfg, err := GetClientConfig("app-client-config")
	require.NoError(t, err)
	require.Equal(t, "dynamic", cfg.EncryptionMode)
	require.Equal(t, "x25519-public", cfg.ConsultKey)
	require.Equal(t, 45, cfg.HeartbeatInterval)
	require.Equal(t, "points", cfg.BillingMode)
	require.Equal(t, 10203, cfg.MinVersionCode)
	require.Len(t, cfg.SystemAnnouncements, 1)
	require.NotEmpty(t, cache.values[ClientConfigCachePrefix+"app-client-config"])

	require.NoError(t, DB.Model(&models.App{}).Where("app_id = ?", "app-client-config").Update("billing_mode", "time").Error)
	cached, err := GetClientConfig("app-client-config")
	require.NoError(t, err)
	require.Equal(t, "points", cached.BillingMode)
}

func TestGetClientConfigKeepsDynamicConsultKeyFromX25519PublicKey(t *testing.T) {
	_ = setupClientConfigCacheTest(t)
	require.NoError(t, DB.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID:           "app-dynamic-config",
		UserID:          "owner",
		Name:            "Dynamic Config",
		Status:          "active",
		EncryptionMode:  "dynamic",
		X25519PublicKey: "dynamic-x25519-public",
	}).Error)

	cfg, err := GetClientConfig("app-dynamic-config")

	require.NoError(t, err)
	require.Equal(t, "dynamic", cfg.EncryptionMode)
	require.Equal(t, "dynamic-x25519-public", cfg.ConsultKey)
}

func TestGetClientConfigRejectsDisabledApp(t *testing.T) {
	_ = setupClientConfigCacheTest(t)
	require.NoError(t, DB.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID:  "app-disabled-config",
		UserID: "owner",
		Name:   "Disabled",
		Status: "disabled",
	}).Error)

	_, err := GetClientConfig("app-disabled-config")

	require.ErrorIs(t, err, ErrAppDisabled)
}

func TestGetClientConfigRejectsUnsupportedEncryptionMode(t *testing.T) {
	cache := setupClientConfigCacheTest(t)
	require.NoError(t, DB.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID:          "app-invalid-config",
		UserID:         "owner",
		Name:           "Invalid Config",
		Status:         "active",
		EncryptionMode: "unsupported",
	}).Error)

	_, err := GetClientConfig("app-invalid-config")
	require.ErrorIs(t, err, ErrAppDisabled)

	cache.values[ClientConfigCachePrefix+"app-invalid-config"] = `{"encryption_mode":"stone"}`
	_, err = GetClientConfig("app-invalid-config")
	require.ErrorIs(t, err, ErrAppDisabled)
	require.Contains(t, cache.deleted, ClientConfigCachePrefix+"app-invalid-config")
}

func TestVersionKeyAndVersionIDCacheRoundTripAndInvalidate(t *testing.T) {
	cache := setupClientConfigCacheTest(t)
	version := models.AppVersion{
		ID:          "version-cache",
		AppID:       "app-version-cache",
		UserID:      "owner",
		Version:     "v1.2.3",
		VersionCode: 10203,
		Status:      "active",
		VersionKey:  "version-secret",
	}
	require.NoError(t, DB.Create(&version).Error)

	byKey, err := GetVersionKeyInfo("app-version-cache", "version-secret")
	require.NoError(t, err)
	require.Equal(t, "v1.2.3", byKey.Version)
	require.Equal(t, "version-secret", byKey.ConfigSignKey)
	require.NotEmpty(t, cache.values[VersionKeyCachePrefix+"app-version-cache:version-secret"])
	require.NotContains(t, cache.values[VersionKeyCachePrefix+"app-version-cache:version-secret"], "version-secret")

	byID, err := GetVersionInfoByVersionID("app-version-cache", "v1.2.3")
	require.NoError(t, err)
	require.Equal(t, 10203, byID.VersionCode)
	require.NotEmpty(t, cache.values["version_id:app-version-cache:v1.2.3"])
	require.NotContains(t, cache.values["version_id:app-version-cache:v1.2.3"], "version-secret")

	InvalidateVersionKeyCache("app-version-cache", "version-secret")
	InvalidateVersionIDCache("app-version-cache", "v1.2.3")
	require.Contains(t, cache.deleted, VersionKeyCachePrefix+"app-version-cache:version-secret")
	require.Contains(t, cache.deleted, "version_id:app-version-cache:v1.2.3")
}

func TestGetClientConfigIgnoresMalformedCachedJSON(t *testing.T) {
	cache := setupClientConfigCacheTest(t)
	cache.values[ClientConfigCachePrefix+"app-malformed-cache"] = `{bad-json`
	require.NoError(t, DB.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID:             "app-malformed-cache",
		UserID:            "owner",
		Name:              "Malformed Cache",
		Status:            "active",
		EncryptionMode:    "plain",
		HeartbeatInterval: 60,
		LoginMode:         "account",
		BillingMode:       "time",
	}).Error)

	cfg, err := GetClientConfig("app-malformed-cache")
	require.NoError(t, err)

	data, err := json.Marshal(cfg)
	require.NoError(t, err)
	require.JSONEq(t, string(data), cache.values[ClientConfigCachePrefix+"app-malformed-cache"])
}
