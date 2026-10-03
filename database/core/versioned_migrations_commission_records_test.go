package core

import (
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func commissionRecordsMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[90]
	require.EqualValues(t, commissionRecordsMigrationVersion, migration.Version)
	require.Equal(t, "commission_records", migration.Name)
	return migration
}

// applyCommissionRecordsMigrationTwice runs 000091, forgets it ran and runs it again.
func applyCommissionRecordsMigrationTwice(t *testing.T, db *gorm.DB) {
	t.Helper()
	migration := commissionRecordsMigrationFor(t, "sqlite")
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
	require.NoError(t, db.Where("version = ?", migration.Version).Delete(&SchemaMigration{}).Error)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
}

func requireCommissionRecordsSchema(t *testing.T, db *gorm.DB) {
	t.Helper()
	for _, index := range []string{"idx_commission_records_app_accrued", "idx_commission_records_purchase",
		"idx_commission_records_agent_status", "idx_commission_records_status_accrued", "idx_commission_records_payout_ref"} {
		require.True(t, db.Migrator().HasIndex("commission_records", index), index)
	}
	record := models.CommissionRecord{CommissionID: "c-1", AppID: "line-1", PurchaseID: "puAAAAAAAAAAAAAAAA", AgentID: "agent-1",
		Tier: models.CommissionTierSeller, AmountMinor: -120, Status: models.CommissionSettlable, AccruedAt: time.Now()}
	require.NoError(t, db.Create(&record).Error)
	var got models.CommissionRecord
	require.NoError(t, db.First(&got, "commission_id = ?", record.CommissionID).Error)
	require.EqualValues(t, -120, got.AmountMinor, "a clawback is a negative row")
	require.Nil(t, got.SettledAt)
	require.Empty(t, got.PayoutRef)
}

func TestCommissionRecordsMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migration := commissionRecordsMigrationFor(t, driver)
			require.Contains(t, migration.SQL, "CREATE TABLE IF NOT EXISTS commission_records (")
			require.Contains(t, migration.SQL, "payout_ref VARCHAR(64) NOT NULL DEFAULT ''")
			require.Contains(t, migration.SQL, "idx_commission_records_agent_status")
		})
	}
}

func TestCommissionRecordsMigrationUpgradesAnExistingDatabase(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))

	applyCommissionRecordsMigrationTwice(t, db)

	requireCommissionRecordsSchema(t, db)
}

// A new install has the table from AutoMigrate.
func TestCommissionRecordsMigrationIsANoOpOnANewDatabase(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(append(databaseSchemaModels(), &SchemaMigration{})...))

	applyCommissionRecordsMigrationTwice(t, db)

	requireCommissionRecordsSchema(t, db)
}
