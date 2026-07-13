package core

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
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

func TestGenerateAndVerifyConfigSignature(t *testing.T) {
	cfg := &ClientConfig{
		EncryptionMode: "dynamic",
		ConsultKey:     "consult",
		SignKey:        "sign",
		BillingMode:    "time",
	}

	signature := GenerateConfigSignature(cfg, "secret")
	mac := hmac.New(sha256.New, []byte("secret"))
	_, err := mac.Write([]byte("dynamic|consult|time"))
	require.NoError(t, err)
	expected := hex.EncodeToString(mac.Sum(nil))

	require.Equal(t, expected, signature)
	require.True(t, VerifyConfigSignature(cfg, "secret", signature))
	require.False(t, VerifyConfigSignature(cfg, "other-secret", signature))
	require.Equal(t, "", GenerateConfigSignature(cfg, ""))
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

	byID, err := GetVersionInfoByVersionID("app-version-cache", "v1.2.3")
	require.NoError(t, err)
	require.Equal(t, 10203, byID.VersionCode)
	require.NotEmpty(t, cache.values["version_id:app-version-cache:v1.2.3"])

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
