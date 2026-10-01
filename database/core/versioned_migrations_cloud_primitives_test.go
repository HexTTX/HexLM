package core

import (
	"testing"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func cloudPrimitivesMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[76]
	require.EqualValues(t, 77, migration.Version)
	require.Equal(t, "cloud_primitives", migration.Name)
	return migration
}

func TestCloudPrimitivesMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migration := cloudPrimitivesMigrationFor(t, driver)
			for _, table := range []string{"cloud_var_entries", "link_host_entries", "cred_host_entries", "telemetry_events"} {
				require.Contains(t, migration.SQL, "CREATE TABLE IF NOT EXISTS "+table)
			}
			for _, table := range []string{"user_storage", "cloud_config_key_reconciliation_cases", "cloud_configs"} {
				require.Contains(t, migration.SQL, "DROP TABLE IF EXISTS "+table+";")
			}
		})
	}
}

func TestCloudPrimitivesMigrationReplacesTheOldConfigTables(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	for _, table := range []string{"cloud_configs", "cloud_config_key_reconciliation_cases", "user_storage"} {
		require.NoError(t, db.Exec("CREATE TABLE "+table+" (id VARCHAR(36) PRIMARY KEY)").Error)
	}
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, cloudPrimitivesMigrationFor(t, "sqlite")))
	for _, table := range []string{"cloud_configs", "cloud_config_key_reconciliation_cases", "user_storage"} {
		require.False(t, db.Migrator().HasTable(table), table)
	}
	require.True(t, db.Migrator().HasIndex("cloud_var_entries", "idx_cloud_var_entries_key"))
	require.True(t, db.Migrator().HasIndex("link_host_entries", "idx_link_host_entries_key"))
	require.True(t, db.Migrator().HasIndex("cred_host_entries", "idx_cred_host_entries_key"))
	require.True(t, db.Migrator().HasIndex("telemetry_events", "idx_telemetry_events_app_type"))
}

func cloudVarNotesMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	migration := migrations[77]
	require.EqualValues(t, cloudVarNotesMigrationVersion, migration.Version)
	require.Equal(t, "cloud_var_notes", migration.Name)
	return migration
}

func TestCloudVarNotesMigrationAddsTheColumnOnce(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		require.Contains(t, cloudVarNotesMigrationFor(t, driver).SQL, "ALTER TABLE cloud_var_entries ADD COLUMN note", driver)
	}
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, cloudPrimitivesMigrationFor(t, "sqlite")))
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, cloudVarNotesMigrationFor(t, "sqlite")))
	require.True(t, db.Migrator().HasColumn("cloud_var_entries", "note"))

	again := setupVersionedMigrationTestDB(t)
	require.NoError(t, again.AutoMigrate(&SchemaMigration{}, &models.CloudVarEntry{}))
	require.NoError(t, applySQLiteVersionedMigrationForTest(again, cloudVarNotesMigrationFor(t, "sqlite")), "a column AutoMigrate made is skipped")
}

func TestLinkHostNotesMigrationAddsTheColumnOnce(t *testing.T) {
	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	migration := migrations[78]
	require.EqualValues(t, linkHostNotesMigrationVersion, migration.Version)
	require.Equal(t, "link_host_notes", migration.Name)
	for _, driver := range []string{"mysql", "postgres"} {
		others, err := LoadVersionedMigrations(driver)
		require.NoError(t, err)
		require.Contains(t, others[78].SQL, "ALTER TABLE link_host_entries ADD COLUMN note", driver)
	}
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, cloudPrimitivesMigrationFor(t, "sqlite")))
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
	require.True(t, db.Migrator().HasColumn("link_host_entries", "note"))

	again := setupVersionedMigrationTestDB(t)
	require.NoError(t, again.AutoMigrate(&SchemaMigration{}, &models.LinkHostEntry{}))
	require.NoError(t, applySQLiteVersionedMigrationForTest(again, migration), "a column AutoMigrate made is skipped")
}

func TestCloudPrimitivesMigrationIsANoOpAfterAutoMigrate(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}, &models.CloudVarEntry{}, &models.LinkHostEntry{}, &models.CredHostEntry{}, &models.TelemetryEvent{}))
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, cloudPrimitivesMigrationFor(t, "sqlite")))
	require.True(t, db.Migrator().HasIndex(&models.TelemetryEvent{}, "idx_telemetry_events_ingested"))
	require.True(t, db.Migrator().HasIndex(&models.CloudVarEntry{}, "idx_cloud_var_entries_key"))
}
