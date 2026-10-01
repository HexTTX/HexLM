package core

import (
	"testing"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func riskSignalsMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[73]
	require.EqualValues(t, riskSignalsMigrationVersion, migration.Version)
	require.Equal(t, "risk_signals", migration.Name)
	return migration
}

func TestRiskSignalsMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migration := riskSignalsMigrationFor(t, driver)
			require.Contains(t, migration.SQL, "CREATE TABLE IF NOT EXISTS risk_signals")
			for _, index := range []string{"idx_risk_signals_app_user", "idx_risk_signals_occurred"} {
				require.Contains(t, migration.SQL, index)
			}
			require.Contains(t, migration.SQL, "idx_enforcement_records_status_expires ON enforcement_records(status, expires_at)")
		})
	}
}

func TestRiskSignalsMigrationCreatesTheTableAndIndex(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, db.Exec("CREATE TABLE enforcement_records (record_id VARCHAR(36) PRIMARY KEY, status VARCHAR(16), expires_at DATETIME)").Error)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, riskSignalsMigrationFor(t, "sqlite")))
	require.True(t, db.Migrator().HasTable("risk_signals"))
	require.True(t, db.Migrator().HasIndex("risk_signals", "idx_risk_signals_app_user"))
	require.True(t, db.Migrator().HasIndex("enforcement_records", "idx_enforcement_records_status_expires"))
}

func TestRiskSignalsMigrationIsANoOpAfterAutoMigrate(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}, &models.EnforcementRecord{}, &models.RiskSignal{}))
	require.True(t, skipMigration74Statement(db, "create index idx_enforcement_records_status_expires on enforcement_records(status, expires_at)"))
	require.False(t, skipMigration74Statement(db, "create table if not exists risk_signals ("))
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, riskSignalsMigrationFor(t, "sqlite")))
	require.True(t, db.Migrator().HasIndex(&models.RiskSignal{}, "idx_risk_signals_occurred"))
}
