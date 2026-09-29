package core

import (
	"testing"

	"github.com/stretchr/testify/require"
)

const errorCodeMappingDropMigrationVersion int64 = 61

func errorCodeMappingDropMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[60]
	require.EqualValues(t, errorCodeMappingDropMigrationVersion, migration.Version)
	require.Equal(t, "drop_error_code_mappings", migration.Name)
	return migration
}

func TestErrorCodeMappingDropMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			require.Contains(t, errorCodeMappingDropMigrationFor(t, driver).SQL, "DROP TABLE IF EXISTS error_code_mappings;")
		})
	}
}

// An existing database still holds the table and its rows; running the migration again is harmless.
func TestErrorCodeMappingDropMigrationUpgradesAnExistingDatabase(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, db.Exec("CREATE TABLE error_code_mappings (id INTEGER PRIMARY KEY, app_id VARCHAR(36), original_code INTEGER, mapped_code INTEGER)").Error)
	require.NoError(t, db.Exec("INSERT INTO error_code_mappings (app_id, original_code, mapped_code) VALUES ('line-1', 101, 9001)").Error)

	migration := errorCodeMappingDropMigrationFor(t, "sqlite")
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
	require.False(t, db.Migrator().HasTable("error_code_mappings"))
	require.NoError(t, db.Where("version = ?", migration.Version).Delete(&SchemaMigration{}).Error)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
}

func TestErrorCodeMappingDropMigrationIsANoOpOnANewDatabase(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(append(databaseSchemaModels(), &SchemaMigration{})...))
	require.False(t, db.Migrator().HasTable("error_code_mappings"))
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, errorCodeMappingDropMigrationFor(t, "sqlite")))
}
