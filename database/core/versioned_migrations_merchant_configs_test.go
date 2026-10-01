package core

import (
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func merchantConfigsMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[82]
	require.EqualValues(t, merchantConfigsMigrationVersion, migration.Version)
	require.Equal(t, "merchant_configs", migration.Name)
	return migration
}

// applyMerchantConfigsMigrationTwice runs 000083, forgets it ran and runs it again.
func applyMerchantConfigsMigrationTwice(t *testing.T, db *gorm.DB) {
	t.Helper()
	migration := merchantConfigsMigrationFor(t, "sqlite")
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
	require.NoError(t, db.Where("version = ?", migration.Version).Delete(&SchemaMigration{}).Error)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
}

func requireMerchantConfigsSchema(t *testing.T, db *gorm.DB) {
	t.Helper()
	migrator := db.Migrator()
	require.False(t, migrator.HasTable("payment_channels"))
	require.True(t, migrator.HasColumn("apps", "pay_refs"))
	require.True(t, migrator.HasIndex("merchant_configs", "idx_merchant_configs_number"))
	require.True(t, migrator.HasIndex("merchant_configs", "idx_merchant_configs_owner_wallet"))
	now := time.Date(2026, 10, 2, 12, 0, 0, 0, time.UTC)
	config := func(id string) *models.MerchantConfig {
		return &models.MerchantConfig{
			MerchantConfigID: id, UserID: "owner-1", Name: "A", PayChannel: models.PayChannelWeChat, Wallet: models.WalletWeChat,
			MerchantID: "1900000001", MerchantKey: "k", ChannelKey: "c", Status: models.MerchantStatusEnabled, CreatedAt: now, UpdatedAt: now,
		}
	}
	require.NoError(t, db.Create(config("mc-aaaa-aaaa")).Error)
	require.Error(t, db.Create(config("mc-bbbb-bbbb")).Error, "one config per owner, channel and merchant number")
}

func TestMerchantConfigsMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migration := merchantConfigsMigrationFor(t, driver)
			require.Contains(t, migration.SQL, "DROP TABLE IF EXISTS payment_channels;")
			require.Contains(t, migration.SQL, "CREATE TABLE IF NOT EXISTS merchant_configs (")
			require.Contains(t, migration.SQL, "ALTER TABLE apps ADD COLUMN pay_refs")
			require.Contains(t, migration.SQL, "idx_merchant_configs_number")
		})
	}
}

// An existing database still has the payment channels and lines without pay refs.
func TestMerchantConfigsMigrationReplacesThePaymentChannels(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, db.Exec("CREATE TABLE payment_channels (id TEXT PRIMARY KEY, code TEXT, config TEXT)").Error)
	require.NoError(t, db.Exec("INSERT INTO payment_channels (id, code, config) VALUES ('old', 'wxpay', '{}')").Error)
	require.NoError(t, db.Exec("CREATE TABLE apps (app_id TEXT PRIMARY KEY, user_id TEXT NOT NULL, name TEXT)").Error)
	require.NoError(t, db.Exec("INSERT INTO apps (app_id, user_id, name) VALUES ('line-1', 'owner-1', 'kept')").Error)

	applyMerchantConfigsMigrationTwice(t, db)

	requireMerchantConfigsSchema(t, db)
	var payRefs string
	require.NoError(t, db.Raw("SELECT pay_refs FROM apps WHERE app_id = 'line-1'").Scan(&payRefs).Error)
	require.Empty(t, payRefs, "existing lines start on the defaults")
}

// A new install already has merchant configs and the column from AutoMigrate.
func TestMerchantConfigsMigrationIsANoOpOnANewDatabase(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(append(databaseSchemaModels(), &SchemaMigration{})...))

	applyMerchantConfigsMigrationTwice(t, db)

	requireMerchantConfigsSchema(t, db)
}
