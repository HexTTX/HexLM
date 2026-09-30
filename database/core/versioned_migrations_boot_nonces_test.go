package core

import (
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func bootNoncesMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[64]
	require.EqualValues(t, 65, migration.Version)
	require.Equal(t, "boot_nonces", migration.Name)
	return migration
}

func TestBootNoncesMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migration := bootNoncesMigrationFor(t, driver)
			require.Contains(t, migration.SQL, "CREATE TABLE IF NOT EXISTS boot_nonces (")
			require.Contains(t, migration.SQL, "PRIMARY KEY (app_id, nonce_hash)")
			if driver == "mysql" {
				// MySQL has no CREATE INDEX IF NOT EXISTS, so the index sits inside CREATE TABLE.
				require.Contains(t, migration.SQL, "INDEX idx_boot_nonces_created (created_at)")
			} else {
				require.Contains(t, migration.SQL, "CREATE INDEX IF NOT EXISTS idx_boot_nonces_created ON boot_nonces(created_at)")
			}
		})
	}
}

func TestBootNoncesMigrationCreatesATableTheModelCanUse(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, bootNoncesMigrationFor(t, "sqlite")))
	// A later AutoMigrate on the migrated table must not fail.
	require.NoError(t, db.AutoMigrate(&models.BootNonce{}))

	now := time.Now().UTC()
	require.NoError(t, db.Create(&models.BootNonce{AppID: "line-1", NonceHash: "hash-1", CreatedAt: now}).Error)
	require.Error(t, db.Create(&models.BootNonce{AppID: "line-1", NonceHash: "hash-1", CreatedAt: now}).Error,
		"a nonce passes once per line")
	require.NoError(t, db.Create(&models.BootNonce{AppID: "line-2", NonceHash: "hash-1", CreatedAt: now}).Error)
	require.True(t, db.Migrator().HasIndex("boot_nonces", "idx_boot_nonces_created"))
}

func TestBootNoncesMigrationIsANoOpAfterAutoMigrate(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}, &models.BootNonce{}))
	require.NoError(t, db.Create(&models.BootNonce{AppID: "line-1", NonceHash: "kept", CreatedAt: time.Now()}).Error)

	require.NoError(t, applySQLiteVersionedMigrationForTest(db, bootNoncesMigrationFor(t, "sqlite")))
	var count int64
	require.NoError(t, db.Model(&models.BootNonce{}).Count(&count).Error)
	require.EqualValues(t, 1, count)
}
