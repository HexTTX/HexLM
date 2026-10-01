package core

import (
	"testing"

	"github.com/stretchr/testify/require"
)

var unlimitedPointsTables = []string{"products", "orders", "supply_orders"}

func unlimitedPointsDropMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[58]
	require.EqualValues(t, unlimitedPointsDropMigrationVersion, migration.Version)
	require.Equal(t, "drop_unlimited_points", migration.Name)
	return migration
}

func TestUnlimitedPointsDropMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migration := unlimitedPointsDropMigrationFor(t, driver)
			for _, table := range unlimitedPointsTables {
				require.Regexp(t, `ALTER TABLE `+table+` DROP COLUMN (IF EXISTS )?is_unlimited_points;`, migration.SQL)
			}
		})
	}
}

// An existing database still carries the flag that migration 000029 added. The shop models are
// gone, so the tables are made here in the shape the migration saw.
func TestUnlimitedPointsDropMigrationUpgradesAnExistingDatabase(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	for _, table := range unlimitedPointsTables {
		require.NoError(t, db.Exec("CREATE TABLE "+table+" (id TEXT PRIMARY KEY, points_value INTEGER NOT NULL DEFAULT 0, is_unlimited_points BOOLEAN NOT NULL DEFAULT FALSE)").Error)
	}
	require.NoError(t, db.Exec("INSERT INTO products (id, points_value, is_unlimited_points) VALUES ('product-kept', 64, TRUE)").Error)

	migration := unlimitedPointsDropMigrationFor(t, "sqlite")
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
	require.NoError(t, db.Where("version = ?", migration.Version).Delete(&SchemaMigration{}).Error)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))

	for _, table := range unlimitedPointsTables {
		require.False(t, db.Migrator().HasColumn(table, "is_unlimited_points"), table)
	}
	var points int
	require.NoError(t, db.Raw("SELECT points_value FROM products WHERE id = 'product-kept'").Scan(&points).Error)
	require.Equal(t, 64, points)
}

// A new install has none of the three tables; the drop must neither fail nor create them.
func TestUnlimitedPointsDropMigrationIsANoOpOnANewDatabase(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(append(databaseSchemaModels(), &SchemaMigration{})...))

	require.NoError(t, applySQLiteVersionedMigrationForTest(db, unlimitedPointsDropMigrationFor(t, "sqlite")))

	for _, table := range unlimitedPointsTables {
		require.False(t, db.Migrator().HasTable(table), table)
	}
}
