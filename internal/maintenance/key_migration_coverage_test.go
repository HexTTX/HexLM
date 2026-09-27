/******************************************************************************
 *  File: internal/maintenance/key_migration_coverage_test.go
 *  Description: Supplementary coverage tests for key_migration
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-26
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
	"strings"
	"testing"

	"hexlm/internal/kit"

	"github.com/stretchr/testify/require"
)

func TestMigrateAppKeyDataSkipsAlreadyMigratedAndEmptyFields(t *testing.T) {
	setupKeyMigrationKeys(t)
	app := appKeyMigrationData{
		AppID:                    "already-migrated",
		SecretKeyEncrypted:       "ciphertext",
		ObfuscationKeyEncrypted:  "ciphertext-2",
		MLKEMPrivateKeyEncrypted: "ciphertext-3",
		EdPrivateKeyEncrypted:    "ciphertext-4",
		EncryptedSessionKey:      "session-key",
	}
	require.NoError(t, migrateAppKeyData(&app))
	require.Equal(t, "ciphertext", app.SecretKeyEncrypted)
	require.Equal(t, "session-key", app.EncryptedSessionKey)
}

func TestMigrateAppKeyDataReportsInvalidExistingSessionKey(t *testing.T) {
	setupKeyMigrationKeys(t)
	app := appKeyMigrationData{AppID: "invalid-session", SecretKey: "plaintext", EncryptedSessionKey: strings.Repeat("x", 16)}
	err := migrateAppKeyData(&app)
	require.Error(t, err)
	require.Contains(t, err.Error(), "加密 SecretKey 失败")
	require.Equal(t, "plaintext", app.SecretKey)
}

func TestMigrateAppKeyDataCreatesIndependentSessionForNewApplication(t *testing.T) {
	setupKeyMigrationKeys(t)
	app := appKeyMigrationData{AppID: "new-session", SecretKey: "value"}
	require.NoError(t, migrateAppKeyData(&app))
	decrypted, err := kit.DecryptAppKey(app.EncryptedSessionKey, app.SecretKeyEncrypted)
	require.NoError(t, err)
	require.Equal(t, "value", decrypted)
}
