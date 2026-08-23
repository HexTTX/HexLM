/******************************************************************************
 *  File: internal/maintenance/key_rotation_test.go
 *  Description: Unit tests for key_rotation module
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
	"crypto/rand"
	"crypto/rsa"
	"os"
	"path/filepath"
	"testing"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupKeyRotationTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}))
	return db
}

func generateTestRSAKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 1024)
	require.NoError(t, err)
	return key
}

func encryptedFieldsForKey(t *testing.T, key *rsa.PrivateKey, values map[string]string) (string, map[string]string) {
	t.Helper()
	var sessionKey string
	ciphertexts := make(map[string]string, len(values))
	for name, value := range values {
		if sessionKey == "" {
			var encrypted string
			var err error
			sessionKey, encrypted, err = kit.EncryptAppKeyWithKey(value, key)
			require.NoError(t, err)
			ciphertexts[name] = encrypted
			continue
		}
		encrypted, err := kit.EncryptAppKeyWithSessionKeyAndKey(value, sessionKey, key)
		require.NoError(t, err)
		ciphertexts[name] = encrypted
	}
	return sessionKey, ciphertexts
}

func createRotationApp(t *testing.T, db *gorm.DB, appID string, sessionKey string, fields map[string]string) {
	t.Helper()
	app := models.App{AppID: appID, UserID: "owner", Name: appID, Status: "active"}
	require.NoError(t, db.Create(&app).Error)
	values := map[string]any{"encrypted_session_key": sessionKey}
	for field, value := range fields {
		values[field] = value
	}
	require.NoError(t, db.Table("apps").Where("app_id = ?", appID).Updates(values).Error)
}

func TestReEncryptAllAppKeysUsesOneSessionKeyAndAllFields(t *testing.T) {
	db := setupKeyRotationTestDB(t)
	oldKey := generateTestRSAKey(t)
	newKey := generateTestRSAKey(t)
	plaintexts := map[string]string{
		"secret_key_encrypted":         "secret",
		"obfuscation_key_encrypted":    "obfuscation",
		"sign_key_encrypted":           "sign",
		"mlkem_private_key_encrypted":  "mlkem",
		"ed_private_key_encrypted":     "ed",
		"x25519_private_key_encrypted": "x25519",
	}
	sessionKey, encrypted := encryptedFieldsForKey(t, oldKey, plaintexts)
	createRotationApp(t, db, "rotation-app", sessionKey, encrypted)

	require.NoError(t, reEncryptAllAppKeys(db, oldKey, newKey))

	var migrated rotatableAppKeys
	require.NoError(t, db.Table("apps").Where("app_id = ?", "rotation-app").First(&migrated).Error)
	require.NotEqual(t, sessionKey, migrated.EncryptedSessionKey)
	for field, expected := range plaintexts {
		var encryptedValue string
		switch field {
		case "secret_key_encrypted":
			encryptedValue = migrated.SecretKeyEncrypted
		case "obfuscation_key_encrypted":
			encryptedValue = migrated.ObfuscationKeyEncrypted
		case "sign_key_encrypted":
			encryptedValue = migrated.SignKeyEncrypted
		case "mlkem_private_key_encrypted":
			encryptedValue = migrated.MLKEMPrivateKeyEncrypted
		case "ed_private_key_encrypted":
			encryptedValue = migrated.EdPrivateKeyEncrypted
		case "x25519_private_key_encrypted":
			encryptedValue = migrated.X25519PrivateKeyEncrypted
		}
		decrypted, err := kit.DecryptAppKeyWithKey(migrated.EncryptedSessionKey, encryptedValue, newKey)
		require.NoError(t, err, field)
		require.Equal(t, expected, decrypted, field)
	}
}

func TestReEncryptAllAppKeysRollsBackEarlierRowsOnFailure(t *testing.T) {
	db := setupKeyRotationTestDB(t)
	oldKey := generateTestRSAKey(t)
	newKey := generateTestRSAKey(t)
	sessionKey, encrypted := encryptedFieldsForKey(t, oldKey, map[string]string{"secret_key_encrypted": "secret"})
	createRotationApp(t, db, "good-app", sessionKey, encrypted)
	createRotationApp(t, db, "bad-app", "not-a-session-key", map[string]string{"secret_key_encrypted": "bad-ciphertext"})

	var before rotatableAppKeys
	require.NoError(t, db.Table("apps").Where("app_id = ?", "good-app").First(&before).Error)
	require.Error(t, reEncryptAllAppKeys(db, oldKey, newKey))

	var after rotatableAppKeys
	require.NoError(t, db.Table("apps").Where("app_id = ?", "good-app").First(&after).Error)
	require.Equal(t, before.EncryptedSessionKey, after.EncryptedSessionKey)
	require.Equal(t, before.SecretKeyEncrypted, after.SecretKeyEncrypted)
}

func TestRecoverPendingKeyRotationActivatesCommittedStagedKeys(t *testing.T) {
	previousConfig := config.ConfigData
	previousPath := config.ConfigPath
	previousDB := core.DB
	tempDir := t.TempDir()
	config.ConfigData = config.DefaultConfig()
	config.ConfigPath = filepath.Join(tempDir, "config.yaml")
	config.ConfigData.Database.Path = filepath.Join(tempDir, "data", "test.db")
	require.NoError(t, os.MkdirAll(config.GetDataDir(), 0700))
	t.Cleanup(func() {
		config.ConfigData = previousConfig
		config.ConfigPath = previousPath
		core.DB = previousDB
		if previousPath != "" {
			_ = kit.ReloadKeyPair()
		}
	})

	oldKey := generateTestRSAKey(t)
	newKey := generateTestRSAKey(t)
	require.NoError(t, saveKeyPairFiles(config.GetDataDir(), oldKey, &oldKey.PublicKey))
	db := setupKeyRotationTestDB(t)
	core.DB = db
	sessionKey, encrypted := encryptedFieldsForKey(t, newKey, map[string]string{"secret_key_encrypted": "secret"})
	createRotationApp(t, db, "recover-app", sessionKey, encrypted)

	backupDir := filepath.Join(tempDir, "backup")
	stagedDir := filepath.Join(tempDir, "staged")
	require.NoError(t, saveKeyPairFiles(backupDir, oldKey, &oldKey.PublicKey))
	require.NoError(t, saveKeyPairFiles(stagedDir, newKey, &newKey.PublicKey))
	state := keyRotationState{Version: "test", State: "db_committed", BackupDir: backupDir, StagedDir: stagedDir}
	state.State = "prepared"
	require.NoError(t, writeKeyRotationState(state))
	state.State = "reencrypting"
	require.NoError(t, writeKeyRotationState(state))
	state.State = "db_committed"
	require.NoError(t, writeKeyRotationState(state))

	require.NoError(t, recoverPendingKeyRotation())
	active, err := loadPrivateKeyFromFile(config.GetPrivateKeyPath())
	require.NoError(t, err)
	require.Equal(t, 0, active.N.Cmp(newKey.N))
	_, err = os.Stat(rotationStatePath())
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestRotateKeysRequiresConfirmationBeforePreflight(t *testing.T) {
	err := RotateKeys(KeyRotationConfig{Confirm: false})
	require.Error(t, err)
	require.Contains(t, err.Error(), "Confirm=true")
}

func TestKeyRotationStateFileRoundTripAndAbsentFile(t *testing.T) {
	previousConfig := config.ConfigData
	previousPath := config.ConfigPath
	previousDB := core.DB
	tempDir := t.TempDir()
	config.ConfigData = config.DefaultConfig()
	config.ConfigPath = filepath.Join(tempDir, "config.yaml")
	config.ConfigData.Database.Path = filepath.Join(tempDir, "data", "test.db")
	require.NoError(t, os.MkdirAll(config.GetDataDir(), 0700))
	t.Cleanup(func() {
		config.ConfigData = previousConfig
		config.ConfigPath = previousPath
		core.DB = previousDB
	})

	// No state file yet: read yields an empty state without error.
	state, err := readKeyRotationState()
	require.NoError(t, err)
	require.Empty(t, state)

	// Write then read back round-trips the whole struct.
	want := keyRotationState{
		Version:   "v1",
		State:     "prepared",
		BackupDir: filepath.Join(tempDir, "backup"),
		StagedDir: filepath.Join(tempDir, "staged"),
		StartedAt: "2026-08-23T10:00:00Z",
	}
	require.NoError(t, writeKeyRotationState(want))
	got, err := readKeyRotationState()
	require.NoError(t, err)
	require.Equal(t, want, got)

	// A non-IsNotExist read error (state path is a directory) surfaces the error.
	require.NoError(t, os.Remove(rotationStatePath()))
	require.NoError(t, os.MkdirAll(rotationStatePath(), 0700))
	_, err = readKeyRotationState()
	require.Error(t, err)
	require.NoError(t, os.RemoveAll(rotationStatePath()))
}
