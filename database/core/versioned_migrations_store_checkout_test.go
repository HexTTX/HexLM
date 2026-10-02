package core

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

var storeCheckoutColumns = []string{"buyer_email", "pay_entry", "return_ticket", "attempts", "next_attempt_at"}

func storeCheckoutMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[86]
	require.EqualValues(t, storeCheckoutMigrationVersion, migration.Version)
	require.Equal(t, "store_checkout", migration.Name)
	return migration
}

// applyStoreCheckoutMigrationTwice runs 000087, forgets it ran and runs it again.
func applyStoreCheckoutMigrationTwice(t *testing.T, db *gorm.DB) {
	t.Helper()
	migration := storeCheckoutMigrationFor(t, "sqlite")
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
	require.NoError(t, db.Where("version = ?", migration.Version).Delete(&SchemaMigration{}).Error)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
}

func requireStoreCheckoutSchema(t *testing.T, db *gorm.DB) {
	t.Helper()
	for _, column := range storeCheckoutColumns {
		require.True(t, db.Migrator().HasColumn("purchases", column), column)
	}
	require.True(t, db.Migrator().HasIndex("purchases", "idx_purchases_return_ticket"))
	require.True(t, db.Migrator().HasIndex("purchases", "idx_purchases_next_attempt"))
}

func TestStoreCheckoutMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migration := storeCheckoutMigrationFor(t, driver)
			for _, column := range storeCheckoutColumns {
				require.Contains(t, migration.SQL, "ALTER TABLE purchases ADD COLUMN "+column+" ")
			}
			require.Contains(t, migration.SQL, "idx_purchases_return_ticket")
			require.Contains(t, migration.SQL, "idx_purchases_next_attempt")
		})
	}
}

// An existing database has purchases without the checkout columns; a purchase already there gets
// no email, no retries and nothing to pay with.
func TestStoreCheckoutMigrationExtendsAnExistingDatabase(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, db.Exec("CREATE TABLE purchases (purchase_id TEXT PRIMARY KEY, status TEXT NOT NULL)").Error)
	require.NoError(t, db.Exec("INSERT INTO purchases (purchase_id, status) VALUES ('pu-kept', 'Fulfilled')").Error)

	applyStoreCheckoutMigrationTwice(t, db)

	requireStoreCheckoutSchema(t, db)
	var row struct {
		BuyerEmail string
		Attempts   int
		PayEntry   *string
	}
	require.NoError(t, db.Raw("SELECT buyer_email, attempts, pay_entry FROM purchases WHERE purchase_id = 'pu-kept'").Scan(&row).Error)
	require.Empty(t, row.BuyerEmail)
	require.Zero(t, row.Attempts)
	require.Nil(t, row.PayEntry)
}

// A new install already has all of it from AutoMigrate.
func TestStoreCheckoutMigrationIsANoOpOnANewDatabase(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(append(databaseSchemaModels(), &SchemaMigration{})...))

	applyStoreCheckoutMigrationTwice(t, db)

	requireStoreCheckoutSchema(t, db)
}
