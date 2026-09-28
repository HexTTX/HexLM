package core

import (
	"testing"
	"time"

	"hexlm/database/models"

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

// An existing database still carries the flag that migration 000029 added.
func TestUnlimitedPointsDropMigrationUpgradesAnExistingDatabase(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}, &models.Product{}, &models.Order{}, &models.SupplyOrder{}))
	for _, table := range unlimitedPointsTables {
		require.NoError(t, db.Exec("ALTER TABLE "+table+" ADD COLUMN is_unlimited_points BOOLEAN NOT NULL DEFAULT FALSE").Error)
	}
	require.NoError(t, db.Create(&models.Product{ProductID: "product-kept", AppID: "line-1", Name: "Coins", Type: models.ProductTypePoints, PointsValue: 64}).Error)
	require.NoError(t, db.Exec("UPDATE products SET is_unlimited_points = TRUE").Error)

	migration := unlimitedPointsDropMigrationFor(t, "sqlite")
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
	require.NoError(t, db.Where("version = ?", migration.Version).Delete(&SchemaMigration{}).Error)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))

	for _, table := range unlimitedPointsTables {
		require.False(t, db.Migrator().HasColumn(table, "is_unlimited_points"), table)
	}
	var product models.Product
	require.NoError(t, db.Take(&product, "product_id = ?", "product-kept").Error)
	require.Equal(t, 64, product.PointsValue)
}

func TestUnlimitedPointsDropMigrationIsANoOpOnANewDatabase(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(append(databaseSchemaModels(), &SchemaMigration{})...))
	require.NoError(t, db.Create(&models.Order{OrderID: "order-new", OrderNo: "ORD-NEW", AppID: "line-1", Status: models.OrderStatusPending, CreatedAt: time.Now()}).Error)

	require.NoError(t, applySQLiteVersionedMigrationForTest(db, unlimitedPointsDropMigrationFor(t, "sqlite")))

	var orders int64
	require.NoError(t, db.Model(&models.Order{}).Count(&orders).Error)
	require.EqualValues(t, 1, orders)
}
