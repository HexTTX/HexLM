package core

import (
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

var cardFetchIndexes = []string{"idx_card_fetch_records_user_created", "idx_card_fetch_records_app", "idx_card_fetch_records_agent"}

func cardFetchMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[56]
	require.EqualValues(t, 57, migration.Version)
	require.Equal(t, "card_fetch_records", migration.Name)
	return migration
}

func TestCardFetchMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migration := cardFetchMigrationFor(t, driver)
			require.Contains(t, migration.SQL, "CREATE TABLE IF NOT EXISTS card_fetch_records (")
			for _, index := range cardFetchIndexes {
				if driver == "mysql" {
					// MySQL has no CREATE INDEX IF NOT EXISTS, so the index sits inside CREATE TABLE.
					require.Contains(t, migration.SQL, "INDEX "+index+" (", index)
				} else {
					require.Contains(t, migration.SQL, "CREATE INDEX IF NOT EXISTS "+index+" ON ", index)
				}
			}
			require.NotContains(t, migration.SQL, "code", "no column may hold a card number")
		})
	}
}

func TestCardFetchMigrationCreatesATableTheModelCanUse(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	migration := cardFetchMigrationFor(t, "sqlite")
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
	// A later AutoMigrate on the migrated table must not fail.
	require.NoError(t, db.AutoMigrate(&models.CardFetchRecord{}))

	record := models.CardFetchRecord{
		FetchID: "fetch-1", CreatedAt: time.Now(), UserID: "owner", AppID: "line-1", AgentID: "agent-1", AgentName: "Agent",
		SupplyOrderNo: "SUP-1", PurchaseID: "order-1", ProductName: "Month", CardCount: 3, IP: "127.0.0.1",
	}
	require.NoError(t, db.Create(&record).Error)
	var stored models.CardFetchRecord
	require.NoError(t, db.Take(&stored, "fetch_id = ?", "fetch-1").Error)
	require.Equal(t, 3, stored.CardCount)
	for _, index := range cardFetchIndexes {
		require.True(t, db.Migrator().HasIndex(&models.CardFetchRecord{}, index), index)
	}
}

func TestCardFetchMigrationIsANoOpAfterAutoMigrate(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}, &models.CardFetchRecord{}))
	require.NoError(t, db.Create(&models.CardFetchRecord{FetchID: "fetch-kept", CreatedAt: time.Now(), UserID: "owner", AppID: "line-1", AgentID: "agent-1"}).Error)

	require.NoError(t, applySQLiteVersionedMigrationForTest(db, cardFetchMigrationFor(t, "sqlite")))
	var count int64
	require.NoError(t, db.Model(&models.CardFetchRecord{}).Count(&count).Error)
	require.EqualValues(t, 1, count)
}
