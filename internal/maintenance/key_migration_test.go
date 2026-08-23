/******************************************************************************
 *  File: internal/maintenance/key_migration_test.go
 *  Description: Unit tests for key_migration module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-22
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package maintenance

import (
	"os"
	"path/filepath"
	"testing"

	"hexlm/config"
	"hexlm/internal/kit"

	"github.com/stretchr/testify/require"
)

func setupKeyMigrationKeys(t *testing.T) {
	t.Helper()

	previousConfig := config.ConfigData
	previousPath := config.ConfigPath
	tempDir := t.TempDir()
	config.ConfigData = config.DefaultConfig()
	config.ConfigPath = filepath.Join(tempDir, "config.yaml")
	config.ConfigData.Database.Path = filepath.Join(tempDir, "data", "test.db")
	require.NoError(t, os.MkdirAll(filepath.Dir(config.ConfigData.Database.Path), 0750))
	require.NoError(t, kit.InitKeyPair())
	t.Cleanup(func() {
		config.ConfigData = previousConfig
		config.ConfigPath = previousPath
		if previousPath != "" {
			_ = kit.ReloadKeyPair()
		}
	})
}

func decryptMigratedFields(t *testing.T, app appKeyMigrationData, expected map[string]string) {
	t.Helper()

	fields := map[string]string{
		"SecretKey":       app.SecretKeyEncrypted,
		"ObfuscationKey":  app.ObfuscationKeyEncrypted,
		"MLKEMPrivateKey": app.MLKEMPrivateKeyEncrypted,
		"EdPrivateKey":    app.EdPrivateKeyEncrypted,
	}
	for name, encrypted := range fields {
		if expected[name] == "" {
			continue
		}
		value, err := kit.DecryptAppKey(app.EncryptedSessionKey, encrypted)
		require.NoErrorf(t, err, "%s decrypt", name)
		require.Equal(t, expected[name], value, name)
	}
}

func TestMigrateAppKeyDataEncryptsSecretKeyAndPreservesSessionKey(t *testing.T) {
	setupKeyMigrationKeys(t)

	app := appKeyMigrationData{AppID: "secret-only", SecretKey: "secret-value"}
	require.NoError(t, migrateAppKeyData(&app))

	require.Empty(t, app.SecretKey)
	require.NotEmpty(t, app.SecretKeyEncrypted)
	require.NotEmpty(t, app.EncryptedSessionKey)
	decryptMigratedFields(t, app, map[string]string{"SecretKey": "secret-value"})
}

func TestMigrateAppKeyDataEncryptsEdPrivateKeyAndStoresGeneratedSessionKey(t *testing.T) {
	setupKeyMigrationKeys(t)

	app := appKeyMigrationData{AppID: "ed-only", EdPrivateKey: "ed-private-value"}
	require.NoError(t, migrateAppKeyData(&app))

	require.Empty(t, app.EdPrivateKey)
	require.NotEmpty(t, app.EdPrivateKeyEncrypted)
	require.NotEmpty(t, app.EncryptedSessionKey)
	decryptMigratedFields(t, app, map[string]string{"EdPrivateKey": "ed-private-value"})
}

func TestMigrateAppKeyDataReusesExistingSessionKeyForNewPlaintext(t *testing.T) {
	setupKeyMigrationKeys(t)

	existingSessionKey, existingCiphertext, err := kit.EncryptAppKey("already-encrypted")
	require.NoError(t, err)
	app := appKeyMigrationData{
		AppID:               "existing-session",
		SecretKey:           "new-secret-value",
		SecretKeyEncrypted:  "",
		EncryptedSessionKey: existingSessionKey,
		ObfuscationKey:      "new-obfuscation-value",
	}
	require.NoError(t, migrateAppKeyData(&app))

	require.Equal(t, existingSessionKey, app.EncryptedSessionKey)
	require.NotEqual(t, existingCiphertext, app.SecretKeyEncrypted)
	require.Empty(t, app.SecretKey)
	require.Empty(t, app.ObfuscationKey)
	decryptMigratedFields(t, app, map[string]string{
		"SecretKey":      "new-secret-value",
		"ObfuscationKey": "new-obfuscation-value",
	})
}

func TestMigrateAppKeyDataUsesOneSessionKeyForAllPlaintextFields(t *testing.T) {
	setupKeyMigrationKeys(t)

	app := appKeyMigrationData{
		AppID:           "all-fields",
		SecretKey:       "secret-value",
		ObfuscationKey:  "obfuscation-value",
		MLKEMPrivateKey: "mlkem-value",
		EdPrivateKey:    "ed-value",
	}
	require.NoError(t, migrateAppKeyData(&app))

	require.Empty(t, app.SecretKey)
	require.Empty(t, app.ObfuscationKey)
	require.Empty(t, app.MLKEMPrivateKey)
	require.Empty(t, app.EdPrivateKey)
	require.NotEmpty(t, app.EncryptedSessionKey)
	decryptMigratedFields(t, app, map[string]string{
		"SecretKey":       "secret-value",
		"ObfuscationKey":  "obfuscation-value",
		"MLKEMPrivateKey": "mlkem-value",
		"EdPrivateKey":    "ed-value",
	})
}
