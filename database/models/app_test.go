/******************************************************************************
 *  File: database/models/app_test.go
 *  Description: Unit tests for application model lifecycle hooks
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-24
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package models

import (
	"path/filepath"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"hexlm/config"
	"hexlm/internal/kit"
)

const appModelTestMasterSalt = "app-model-test-master-salt-2026"

func setupAppModelKeyPairStorage(t *testing.T) {
	t.Helper()

	previousConfig := config.ConfigData
	previousPath := config.ConfigPath
	previousConfigFileExists := config.ConfigFileExists
	tempDir := t.TempDir()
	config.ConfigData = config.DefaultConfig()
	config.ConfigPath = filepath.Join(tempDir, "config.yaml")
	config.ConfigData.Database.Path = filepath.Join(tempDir, "data", "test.db")
	t.Setenv("HEXLM_MASTER_SALT", appModelTestMasterSalt)
	kit.ClearMasterKeyCache()
	t.Cleanup(func() {
		config.ConfigData = previousConfig
		config.ConfigPath = previousPath
		config.ConfigFileExists = previousConfigFileExists
		kit.ClearMasterKeyCache()
	})
}

func TestAppBeforeCreateAssignsStablePublicIdentifiers(t *testing.T) {
	app := App{}
	require.NoError(t, app.BeforeCreate(nil))

	require.NotEmpty(t, app.AppID)
	require.NotNil(t, app.ShopKey)
	require.Regexp(t, `^[23456789abcdefghijkmnpqrstuvwxyz]{8}$`, *app.ShopKey)
	require.Equal(t, "apps", app.TableName())
	require.Regexp(t, `^[23456789abcdefghijkmnpqrstuvwxyz]{8}$`, GenerateShopKey())

	existingShopKey := "existing"
	existing := App{AppID: "app-existing", ShopKey: &existingShopKey}
	require.NoError(t, existing.BeforeCreate(nil))
	require.Equal(t, "app-existing", existing.AppID)
	require.Same(t, &existingShopKey, existing.ShopKey)
}

func TestAppLifecycleEncryptsPersistedKeysAndRestoresThemOnRead(t *testing.T) {
	setupAppModelKeyPairStorage(t)

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&App{}))

	app := App{
		UserID:           "owner-app-keys",
		Name:             "Encrypted application",
		SecretKey:        "secret-key",
		ObfuscationKey:   "obfuscation-key",
		SignKey:          "sign-key",
		MLKEMPrivateKey:  "mlkem-private-key",
		EdPrivateKey:     "ed-private-key",
		X25519PrivateKey: "x25519-private-key",
	}
	require.NoError(t, db.Create(&app).Error)

	require.Empty(t, app.SecretKey)
	require.Empty(t, app.ObfuscationKey)
	require.Empty(t, app.SignKey)
	require.Empty(t, app.MLKEMPrivateKey)
	require.Empty(t, app.EdPrivateKey)
	require.Empty(t, app.X25519PrivateKey)
	require.NotEmpty(t, app.EncryptedSessionKey)
	require.NotEmpty(t, app.SecretKeyEncrypted)
	require.NotEmpty(t, app.ObfuscationKeyEncrypted)
	require.NotEmpty(t, app.SignKeyEncrypted)
	require.NotEmpty(t, app.MLKEMPrivateKeyEncrypted)
	require.NotEmpty(t, app.EdPrivateKeyEncrypted)
	require.NotEmpty(t, app.X25519PrivateKeyEncrypted)

	var persisted App
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).First(&persisted, "app_id = ?", app.AppID).Error)
	require.Empty(t, persisted.SecretKey)
	require.Empty(t, persisted.ObfuscationKey)
	require.Empty(t, persisted.SignKey)
	require.Empty(t, persisted.MLKEMPrivateKey)
	require.Empty(t, persisted.EdPrivateKey)
	require.Empty(t, persisted.X25519PrivateKey)

	var restored App
	require.NoError(t, db.First(&restored, "app_id = ?", app.AppID).Error)
	require.Equal(t, "secret-key", restored.SecretKey)
	require.Equal(t, "obfuscation-key", restored.ObfuscationKey)
	require.Equal(t, "sign-key", restored.SignKey)
	require.Equal(t, "mlkem-private-key", restored.MLKEMPrivateKey)
	require.Equal(t, "ed-private-key", restored.EdPrivateKey)
	require.Equal(t, "x25519-private-key", restored.X25519PrivateKey)
}
