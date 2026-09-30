package core

import (
	"testing"

	"github.com/stretchr/testify/require"
)

var legacyReachTables = []string{"cloud_push_receipts", "cloud_pushes", "announcement_receipts", "announcement_tasks", "announcements", "notifications"}

func legacyReachDropMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[69]
	require.EqualValues(t, 70, migration.Version)
	require.Equal(t, "legacy_reach_drop", migration.Name)
	return migration
}

func TestLegacyReachDropIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migration := legacyReachDropMigrationFor(t, driver)
			for _, table := range legacyReachTables {
				require.Contains(t, migration.SQL, "DROP TABLE IF EXISTS "+table+";")
			}
		})
	}
}

func TestLegacyReachDropRemovesTheTablesAndRunsOnANewInstall(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	for _, table := range legacyReachTables[:3] {
		require.NoError(t, db.Exec("CREATE TABLE "+table+" (id VARCHAR(36) PRIMARY KEY)").Error)
	}
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, legacyReachDropMigrationFor(t, "sqlite")))
	for _, table := range legacyReachTables {
		require.False(t, db.Migrator().HasTable(table), table)
	}
}
