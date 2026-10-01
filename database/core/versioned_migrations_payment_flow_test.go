package core

import (
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func paymentFlowMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[83]
	require.EqualValues(t, paymentFlowMigrationVersion, migration.Version)
	require.Equal(t, "payment_flow", migration.Name)
	return migration
}

// applyPaymentFlowMigrationTwice runs 000084, forgets it ran and runs it again.
func applyPaymentFlowMigrationTwice(t *testing.T, db *gorm.DB) {
	t.Helper()
	migration := paymentFlowMigrationFor(t, "sqlite")
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
	require.NoError(t, db.Where("version = ?", migration.Version).Delete(&SchemaMigration{}).Error)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
}

func requirePaymentFlowSchema(t *testing.T, db *gorm.DB) {
	t.Helper()
	migrator := db.Migrator()
	for _, column := range []string{"out_trade_no", "pay_started_at", "paid_at", "cap_state"} {
		require.True(t, migrator.HasColumn("purchases", column), column)
	}
	require.True(t, migrator.HasIndex("purchases", "idx_purchases_out_trade_no"))
	require.True(t, migrator.HasIndex("pay_cases", "idx_pay_cases_key"))
	require.True(t, migrator.HasTable("pay_cap_buckets"))
	now := time.Date(2026, 10, 2, 12, 0, 0, 0, time.UTC)
	payCase := func(id string) *models.PayCase {
		return &models.PayCase{
			PayCaseID: id, UserID: "owner-1", MerchantConfigID: "mc-aaaa-aaaa", Kind: models.PayCaseClosedButPaid,
			FoundBy: models.PayCaseFoundByCallback, Status: models.PayCaseStatusOpen, OutTradeNo: "pt1", PlatformTxnID: "4200001", FoundAt: now,
		}
	}
	require.NoError(t, db.Create(payCase("case-a")).Error)
	require.Error(t, db.Create(payCase("case-b")).Error, "one case per config, kind, order number and transaction")
	bucket := func() *models.PayCapBucket {
		return &models.PayCapBucket{BizDate: "2026-10-02", Scope: models.PayCapScopeMerchant, ScopeKey: "mc-aaaa-aaaa", HeldMinor: 100, UpdatedAt: now}
	}
	require.NoError(t, db.Create(bucket()).Error)
	require.Error(t, db.Create(bucket()).Error, "one bucket per day, scope and key")
}

func TestPaymentFlowMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migration := paymentFlowMigrationFor(t, driver)
			require.Contains(t, migration.SQL, "ALTER TABLE purchases ADD COLUMN out_trade_no")
			require.Contains(t, migration.SQL, "idx_purchases_out_trade_no")
			require.Contains(t, migration.SQL, "CREATE TABLE IF NOT EXISTS pay_cases (")
			require.Contains(t, migration.SQL, "CREATE TABLE IF NOT EXISTS pay_cap_buckets (")
		})
	}
}

// An existing database has purchases without the payment flow columns.
func TestPaymentFlowMigrationExtendsAnExistingDatabase(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, db.Exec("CREATE TABLE purchases (purchase_id TEXT PRIMARY KEY, status TEXT NOT NULL)").Error)
	require.NoError(t, db.Exec("INSERT INTO purchases (purchase_id, status) VALUES ('pu-kept', 'Fulfilled')").Error)

	applyPaymentFlowMigrationTwice(t, db)

	requirePaymentFlowSchema(t, db)
	var capState string
	require.NoError(t, db.Raw("SELECT cap_state FROM purchases WHERE purchase_id = 'pu-kept'").Scan(&capState).Error)
	require.Empty(t, capState, "an old purchase never counted against a cap")
}

// A new install already has all of it from AutoMigrate.
func TestPaymentFlowMigrationIsANoOpOnANewDatabase(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(append(databaseSchemaModels(), &SchemaMigration{})...))

	applyPaymentFlowMigrationTwice(t, db)

	requirePaymentFlowSchema(t, db)
}

func reconRunsMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	migration := migrations[84]
	require.EqualValues(t, reconRunsMigrationVersion, migration.Version)
	require.Equal(t, "recon_runs", migration.Name)
	return migration
}

func TestReconRunsMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migration := reconRunsMigrationFor(t, driver)
			require.Contains(t, migration.SQL, "CREATE TABLE IF NOT EXISTS recon_runs (")
			require.Contains(t, migration.SQL, "PRIMARY KEY (merchant_config_id, bill_date)")
		})
	}
}

// Both an existing database and a new install end up with one row per config and bill day.
func TestReconRunsMigrationCreatesTheTableOnce(t *testing.T) {
	for name, schema := range map[string][]any{"existing": {&SchemaMigration{}}, "new install": append(databaseSchemaModels(), &SchemaMigration{})} {
		t.Run(name, func(t *testing.T) {
			db := setupVersionedMigrationTestDB(t)
			require.NoError(t, db.AutoMigrate(schema...))
			migration := reconRunsMigrationFor(t, "sqlite")
			require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
			require.NoError(t, db.Where("version = ?", migration.Version).Delete(&SchemaMigration{}).Error)
			require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))

			run := func() *models.ReconRun {
				return &models.ReconRun{MerchantConfigID: "mc-aaaa-aaaa", BillDate: "2026-10-01", Status: models.ReconStatusDone, UpdatedAt: time.Now()}
			}
			require.NoError(t, db.Create(run()).Error)
			require.Error(t, db.Create(run()).Error, "one row per config and bill day")
		})
	}
}
