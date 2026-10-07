package core

import (
	"testing"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func dataHostMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[101]
	require.EqualValues(t, 102, migration.Version)
	require.Equal(t, "data_host", migration.Name)
	return migration
}

func TestDataHostMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migration := dataHostMigrationFor(t, driver)
			require.Contains(t, migration.SQL, "DROP TABLE IF EXISTS cloud_storage")
			require.Contains(t, migration.SQL, "CREATE TABLE IF NOT EXISTS data_host_cfgs")
			require.Contains(t, migration.SQL, "CREATE TABLE IF NOT EXISTS data_host_objects")
			require.Contains(t, migration.SQL, "idx_data_host_objects_owner_key")
		})
	}
}

func TestDataHostMigrationReplacesTheOldStorageIndex(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}, &legacyCloudStorageRow{}, &models.AppFileCleanupTask{}))
	for _, kind := range []string{"cloud_storage", "cloud_storage_file", models.AppFileCleanupResourceDataHost} {
		require.NoError(t, db.Create(&models.AppFileCleanupTask{AppID: "app-1", ResourceType: kind, ResourceKey: kind, Status: "failed"}).Error)
	}
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, dataHostMigrationFor(t, "sqlite")))
	require.False(t, db.Migrator().HasTable("cloud_storage"))
	require.True(t, db.Migrator().HasIndex("data_host_objects", "idx_data_host_objects_owner_key"))
	var kinds []string
	require.NoError(t, db.Model(&models.AppFileCleanupTask{}).Pluck("resource_type", &kinds).Error)
	require.Equal(t, []string{models.AppFileCleanupResourceDataHost}, kinds, "the old storage tasks go")
}

func TestDataHostMigrationIsANoOpAfterAutoMigrate(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}, &models.DataHostCfg{}, &models.DataHostObject{}))
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, dataHostMigrationFor(t, "sqlite")))
	require.True(t, db.Migrator().HasIndex(&models.DataHostObject{}, "idx_data_host_objects_owner_key"))
}
