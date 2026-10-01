package core

import (
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func pricingMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[81]
	require.EqualValues(t, 82, migration.Version)
	require.Equal(t, "pricing", migration.Name)
	return migration
}

// applyPricingMigrationTwice runs 000082, forgets it ran and runs it again.
func applyPricingMigrationTwice(t *testing.T, db *gorm.DB) {
	t.Helper()
	migration := pricingMigrationFor(t, "sqlite")
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
	require.NoError(t, db.Where("version = ?", migration.Version).Delete(&SchemaMigration{}).Error)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
}

func requirePricingSchema(t *testing.T, db *gorm.DB) {
	t.Helper()
	migrator := db.Migrator()
	require.True(t, migrator.HasIndex("prices", "idx_prices_key"))
	require.True(t, migrator.HasIndex("tier_feature_maps", "idx_tier_feature_maps_tier"))
	now := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	price := func(id string) *models.Pricing {
		return &models.Pricing{
			PriceID: id, AppID: "line-1", ItemType: models.ItemTypeTime, ItemCode: models.TimeTierMonth,
			AmountMinor: 2990, Currency: models.CurrencyCNY, CreatedAt: now, UpdatedAt: now,
		}
	}
	require.NoError(t, db.Create(price("price-a")).Error)
	require.Error(t, db.Create(price("price-b")).Error, "one row per item of a line")
	tier := func(id string) *models.TierFeatureMap {
		return &models.TierFeatureMap{MapID: id, AppID: "line-1", Tier: models.TimeTierMonth, FeatCodes: "vip", UpdatedAt: now}
	}
	require.NoError(t, db.Create(tier("map-a")).Error)
	require.Error(t, db.Create(tier("map-b")).Error, "one bundle per tier of a line")
}

func TestPricingMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migration := pricingMigrationFor(t, driver)
			require.Contains(t, migration.SQL, "CREATE TABLE IF NOT EXISTS prices (")
			require.Contains(t, migration.SQL, "CREATE TABLE IF NOT EXISTS tier_feature_maps (")
			require.Contains(t, migration.SQL, "idx_prices_key")
			require.Contains(t, migration.SQL, "idx_tier_feature_maps_tier")
		})
	}
}

func TestPricingMigrationCreatesTheTablesOnAnExistingDatabase(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))

	applyPricingMigrationTwice(t, db)

	requirePricingSchema(t, db)
}

// A new install already has both tables from AutoMigrate; the migration leaves them alone.
func TestPricingMigrationIsANoOpOnANewDatabase(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(append(databaseSchemaModels(), &SchemaMigration{})...))

	applyPricingMigrationTwice(t, db)

	requirePricingSchema(t, db)
}
