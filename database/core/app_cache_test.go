/******************************************************************************
 *  File: database/core/app_cache_test.go
 *  Description: Unit tests for app_cache module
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

package core

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type testCache struct {
	values  map[string]string
	deleted []string
}

func (c *testCache) Get(key string) (string, error) {
	if value, ok := c.values[key]; ok {
		return value, nil
	}
	return "", errors.New("cache miss")
}

func (c *testCache) Set(key string, value string, _ time.Duration) error {
	c.values[key] = value
	return nil
}

func (c *testCache) Delete(key string) error {
	delete(c.values, key)
	c.deleted = append(c.deleted, key)
	return nil
}

func setupAppCacheTest(t *testing.T) *testCache {
	t.Helper()

	oldDB := DB
	oldCache := Cache

	t.Cleanup(func() {
		if DB != nil {
			if sqlDB, err := DB.DB(); err == nil {
				require.NoError(t, sqlDB.Close())
			}
		}
		DB = oldDB
		Cache = oldCache
	})

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}))
	DB = db

	cache := &testCache{values: map[string]string{}}
	Cache = cache
	return cache
}

func TestGetAppConfigDoesNotCachePlaintextSecrets(t *testing.T) {
	cache := setupAppCacheTest(t)

	app := models.App{
		AppID:            "app-cache-static",
		UserID:           "owner",
		Name:             "Cache Static App",
		Status:           "active",
		EncryptionMode:   "static",
		X25519PublicKey:  "public-key",
		X25519PrivateKey: "private-key",
	}
	require.NoError(t, DB.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)

	first, err := GetAppConfig(app.AppID)
	require.NoError(t, err)
	require.Equal(t, "private-key", first.X25519PrivateKey)

	second, err := GetAppConfig(app.AppID)
	require.NoError(t, err)
	require.Equal(t, "private-key", second.X25519PrivateKey)
	require.Empty(t, cache.values[AppCachePrefix+app.AppID])

	encoded, err := encodeAppConfigCacheEntry(&app)
	require.Error(t, err)
	require.Nil(t, encoded)
}

func TestGetAppConfigRefreshesStaticCacheWithoutPrivateKey(t *testing.T) {
	cache := setupAppCacheTest(t)

	app := models.App{
		AppID:            "app-cache-stale-static",
		UserID:           "owner",
		Name:             "Stale Static App",
		Status:           "active",
		EncryptionMode:   "static",
		X25519PublicKey:  "public-key",
		X25519PrivateKey: "private-key",
	}
	require.NoError(t, DB.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)

	stale, err := json.Marshal(models.App{
		AppID:           app.AppID,
		UserID:          app.UserID,
		Name:            app.Name,
		Status:          app.Status,
		EncryptionMode:  app.EncryptionMode,
		X25519PublicKey: app.X25519PublicKey,
	})
	require.NoError(t, err)
	cache.values[AppCachePrefix+app.AppID] = string(stale)

	loaded, err := GetAppConfig(app.AppID)
	require.NoError(t, err)
	require.Equal(t, "private-key", loaded.X25519PrivateKey)
	require.Contains(t, cache.deleted, AppCachePrefix+app.AppID)
}

func TestDecodeCachedAppConfigRejectsLegacyPlaintextSecrets(t *testing.T) {
	loaded, ok := decodeCachedAppConfig(`{"app_id":"legacy","x25519_private_key":"plaintext"}`)
	require.False(t, ok)
	require.Nil(t, loaded)
}
