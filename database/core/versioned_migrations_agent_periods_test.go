package core

import (
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func agentPeriodsMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[91]
	require.EqualValues(t, agentPeriodsMigrationVersion, migration.Version)
	require.Equal(t, "agent_periods", migration.Name)
	return migration
}

// applyAgentPeriodsMigrationTwice runs 000092, forgets it ran and runs it again.
func applyAgentPeriodsMigrationTwice(t *testing.T, db *gorm.DB) {
	t.Helper()
	migration := agentPeriodsMigrationFor(t, "sqlite")
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
	require.NoError(t, db.Where("version = ?", migration.Version).Delete(&SchemaMigration{}).Error)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
}

func requireAgentPeriodsSchema(t *testing.T, db *gorm.DB) {
	t.Helper()
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	period := models.AgentPeriod{PeriodID: "p-1", AgentID: "agent-1", Currency: models.CurrencyCNY, NetGMVMinor: -2990, Grade: 2,
		NextRateBps: 800, LowStreak: 1, PeriodStart: start, CreatedAt: time.Now()}
	require.NoError(t, db.Create(&period).Error)
	var got models.AgentPeriod
	require.NoError(t, db.First(&got, "period_id = ?", period.PeriodID).Error)
	require.EqualValues(t, -2990, got.NetGMVMinor)
	require.Equal(t, 2, got.Grade)
	twin := period
	twin.PeriodID = "p-2"
	require.Error(t, db.Create(&twin).Error, "one row per agent and month")
}

func TestAgentPeriodsMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migration := agentPeriodsMigrationFor(t, driver)
			require.Contains(t, migration.SQL, "CREATE TABLE IF NOT EXISTS agent_periods (")
			require.Contains(t, migration.SQL, "idx_agent_periods_agent_start")
		})
	}
}

func TestAgentPeriodsMigrationUpgradesAnExistingDatabase(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))

	applyAgentPeriodsMigrationTwice(t, db)

	requireAgentPeriodsSchema(t, db)
}

// A new install has the table from AutoMigrate.
func TestAgentPeriodsMigrationIsANoOpOnANewDatabase(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(append(databaseSchemaModels(), &SchemaMigration{})...))

	applyAgentPeriodsMigrationTwice(t, db)

	requireAgentPeriodsSchema(t, db)
}
