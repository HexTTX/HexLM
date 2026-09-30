package core

import (
	"testing"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func deviceLabelMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[66]
	require.EqualValues(t, deviceLabelMigrationVersion, migration.Version)
	require.Equal(t, "device_label", migration.Name)
	return migration
}

func TestDeviceLabelMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migration := deviceLabelMigrationFor(t, driver)
			require.Contains(t, migration.SQL, "ALTER TABLE reissue_credentials ADD COLUMN")
			require.Contains(t, migration.SQL, "device_label VARCHAR(64) NOT NULL DEFAULT ''")
		})
	}
}

func TestDeviceLabelMigrationAddsTheColumn(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, db.Exec("CREATE TABLE reissue_credentials (chain_id VARCHAR(36) PRIMARY KEY)").Error)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, deviceLabelMigrationFor(t, "sqlite")))
	require.True(t, db.Migrator().HasColumn("reissue_credentials", "device_label"))
}

func TestDeviceLabelMigrationIsANoOpAfterAutoMigrate(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}, &models.ReissueCredential{}))
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, deviceLabelMigrationFor(t, "sqlite")))
	require.True(t, db.Migrator().HasColumn(&models.ReissueCredential{}, "device_label"))
}
