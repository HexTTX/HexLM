package core

import (
	"testing"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// purchasesRetiredTables are the old commerce tables 000081 drops.
var purchasesRetiredTables = []string{
	"products", "product_legacy_limit_review_cases", "product_legacy_restriction_migration_audits",
	"orders", "order_audit_logs", "order_fulfillments", "order_fulfillment_reconciliation_cases",
	"order_paid_time_reconciliation_cases", "supply_orders", "promotions", "promotion_usages",
	"sales_records", "balance_logs", "shop_order_accesses", "shop_order_sessions",
	"shop_order_password_failures", "shop_payment_receipts", "shop_notification_deliveries",
	"shop_notification_delivery_sequences", "payment_limit_buckets", "payment_limit_reservations",
	"payment_reconciliation_states", "payment_channel_reconciliation_cases", "refunds",
	"refund_reconciliation_cases", "outbox_tasks",
}

var purchasesRetiredAgentColumns = []string{"balance", "total_sales", "total_orders"}

func purchasesMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[80]
	require.EqualValues(t, purchasesMigrationVersion, migration.Version)
	require.Equal(t, "purchases", migration.Name)
	return migration
}

// applyPurchasesMigrationTwice runs 000081, forgets it ran and runs it again, so every statement
// must also be safe on a schema it already changed.
func applyPurchasesMigrationTwice(t *testing.T, db *gorm.DB) {
	t.Helper()
	migration := purchasesMigrationFor(t, "sqlite")
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
	require.NoError(t, db.Where("version = ?", migration.Version).Delete(&SchemaMigration{}).Error)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
}

func requirePurchasesSchema(t *testing.T, db *gorm.DB) {
	t.Helper()
	migrator := db.Migrator()
	for _, table := range purchasesRetiredTables {
		require.False(t, migrator.HasTable(table), table)
	}
	for _, column := range purchasesRetiredAgentColumns {
		require.False(t, migrator.HasColumn("agents", column), column)
	}
	require.True(t, migrator.HasTable("purchases"))
	for _, index := range []string{
		"idx_purchases_app_display", "idx_purchases_app_purchased", "idx_purchases_end_user",
		"idx_purchases_organization", "idx_purchases_platform_txn", "idx_purchases_sold_by_agent",
		"idx_purchases_buyer_agent", "idx_purchases_status_purchased",
	} {
		require.True(t, migrator.HasIndex("purchases", index), index)
	}
}

func TestPurchasesMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migration := purchasesMigrationFor(t, driver)
			require.Contains(t, migration.SQL, "CREATE TABLE IF NOT EXISTS purchases (")
			for _, table := range purchasesRetiredTables {
				require.Contains(t, migration.SQL, "DROP TABLE IF EXISTS "+table+";", table)
			}
			for _, column := range purchasesRetiredAgentColumns {
				require.Contains(t, migration.SQL, "ALTER TABLE agents DROP COLUMN "+column+";", column)
			}
		})
	}
}

// An existing database has the old commerce tables and the agent balance columns; its agents and
// their other columns stay.
func TestPurchasesMigrationUpgradesAnExistingDatabase(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	for _, table := range purchasesRetiredTables {
		require.NoError(t, db.Exec("CREATE TABLE "+table+" (id TEXT PRIMARY KEY)").Error, table)
	}
	require.NoError(t, db.Exec(`CREATE TABLE agents (
		agent_id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		discount_rate DECIMAL(5,2) DEFAULT 100,
		balance DECIMAL(10,2) DEFAULT 0,
		total_sales DECIMAL(10,2) DEFAULT 0,
		total_orders INTEGER DEFAULT 0
	)`).Error)
	require.NoError(t, db.Exec("INSERT INTO agents (agent_id, name, discount_rate, balance) VALUES ('agent-kept', 'Kept', 80, 500)").Error)

	applyPurchasesMigrationTwice(t, db)

	requirePurchasesSchema(t, db)
	var discount float64
	require.NoError(t, db.Raw("SELECT discount_rate FROM agents WHERE agent_id = 'agent-kept'").Scan(&discount).Error)
	require.EqualValues(t, 80, discount)
}

// A new install already has purchases from AutoMigrate and none of the old tables or columns.
func TestPurchasesMigrationIsANoOpOnANewDatabase(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(append(databaseSchemaModels(), &SchemaMigration{})...))
	purchase := models.Purchase{
		PurchaseID: "pu1111111111111111", DisplayCode: "11111111", AppID: "line-1", Channel: models.PurchaseChannelIssue,
		ItemType: models.ItemTypeTime, ItemCode: models.TimeTierWeek, AmountMinor: 0, Currency: models.CurrencyCNY,
		Status: models.PurchaseStatusFulfilled,
	}
	require.NoError(t, db.Create(&purchase).Error)

	applyPurchasesMigrationTwice(t, db)

	requirePurchasesSchema(t, db)
	var kept int64
	require.NoError(t, db.Model(&models.Purchase{}).Count(&kept).Error)
	require.EqualValues(t, 1, kept)
}
