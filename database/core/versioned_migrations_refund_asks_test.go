package core

import (
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func refundAsksMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[88]
	require.EqualValues(t, refundAsksMigrationVersion, migration.Version)
	require.Equal(t, "refund_asks", migration.Name)
	return migration
}

// applyRefundAsksMigrationTwice runs 000089, forgets it ran and runs it again.
func applyRefundAsksMigrationTwice(t *testing.T, db *gorm.DB) {
	t.Helper()
	migration := refundAsksMigrationFor(t, "sqlite")
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
	require.NoError(t, db.Where("version = ?", migration.Version).Delete(&SchemaMigration{}).Error)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
}

func requireRefundAsksSchema(t *testing.T, db *gorm.DB) {
	t.Helper()
	number := "rfAAAAAAAAAAAAAAAA"
	ask := models.RefundAsk{AskID: "raAAAAAAAAAAAAAAAA", DisplayCode: "AAAAAAAA", PurchaseID: "puAAAAAAAAAAAAAAAA", AppID: "line-1",
		Origin: models.RefundOriginBuyer, Reason: "买错了", Status: models.RefundAskRefunding, SubmittedAt: time.Now(), OutRefundNo: &number}
	require.NoError(t, db.Create(&ask).Error)
	var got models.RefundAsk
	require.NoError(t, db.First(&got, "ask_id = ?", ask.AskID).Error)
	require.Equal(t, "买错了", got.Reason)
	twin := ask
	twin.AskID = "raBBBBBBBBBBBBBBBB"
	require.Error(t, db.Create(&twin).Error, "one refund number per ask")
}

func TestRefundAsksMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migration := refundAsksMigrationFor(t, driver)
			require.Contains(t, migration.SQL, "CREATE TABLE IF NOT EXISTS refund_asks (")
			require.Contains(t, migration.SQL, "out_refund_no VARCHAR(24)")
			require.Contains(t, migration.SQL, "idx_refund_asks_out_refund_no")
		})
	}
}

func TestRefundAsksMigrationUpgradesAnExistingDatabase(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))

	applyRefundAsksMigrationTwice(t, db)

	requireRefundAsksSchema(t, db)
}

// A new install has the table from AutoMigrate.
func TestRefundAsksMigrationIsANoOpOnANewDatabase(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(append(databaseSchemaModels(), &SchemaMigration{})...))

	applyRefundAsksMigrationTwice(t, db)

	requireRefundAsksSchema(t, db)
}
