package core

import (
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func agentTermsMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[89]
	require.EqualValues(t, agentTermsMigrationVersion, migration.Version)
	require.Equal(t, "agent_terms", migration.Name)
	return migration
}

// applyAgentTermsMigrationTwice runs 000090, forgets it ran and runs it again.
func applyAgentTermsMigrationTwice(t *testing.T, db *gorm.DB) {
	t.Helper()
	migration := agentTermsMigrationFor(t, "sqlite")
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
	require.NoError(t, db.Where("version = ?", migration.Version).Delete(&SchemaMigration{}).Error)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
}

func requireAgentTermsSchema(t *testing.T, db *gorm.DB) {
	t.Helper()
	for _, column := range []string{"level", "discount_rate", "commission_rate"} {
		require.False(t, db.Migrator().HasColumn("agents", column), column)
	}
	require.True(t, db.Migrator().HasColumn("agents", "kind"))
	require.True(t, db.Migrator().HasColumn("agents", "parent_agent_id"))
	require.True(t, db.Migrator().HasIndex("agents", "idx_agents_parent_agent_id"))

	upline := "agent-up"
	agent := models.Agent{AgentID: "agent-1", Name: "星河数码", UserID: "owner-1", Username: "xinghe", ParentAgentID: &upline}
	require.NoError(t, db.Create(&agent).Error)
	var got models.Agent
	require.NoError(t, db.First(&got, "agent_id = ?", agent.AgentID).Error)
	require.Equal(t, models.AgentKindPromoter, got.Kind, "an agent starts as a promoter")
	require.Equal(t, "agent-up", *got.ParentAgentID)

	discount := int64(8000)
	terms := models.AgentTerms{AgentID: agent.AgentID, RateLadder: models.AgentRateLadder{
		{ThresholdMinor: 0, RateBps: 500}, {ThresholdMinor: 500000, RateBps: 800, KeepMinor: 300000},
	}, WholesaleDiscountBps: &discount, UpdatedBy: "owner-1", UpdatedAt: time.Now()}
	require.NoError(t, db.Create(&terms).Error)
	var gotTerms models.AgentTerms
	require.NoError(t, db.First(&gotTerms, "agent_id = ?", agent.AgentID).Error)
	require.Equal(t, terms.RateLadder, gotTerms.RateLadder)
	require.EqualValues(t, 8000, *gotTerms.WholesaleDiscountBps)
	require.Nil(t, gotTerms.WholesaleMinQty)

	program := models.AgentProgram{UserID: "owner-1", Currency: models.CurrencyCNY, ZeroStreakLimit: 3, RenewWindowDays: 90, UpdatedAt: time.Now()}
	require.NoError(t, db.Create(&program).Error)
}

func TestAgentTermsMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migration := agentTermsMigrationFor(t, driver)
			require.Contains(t, migration.SQL, "ALTER TABLE agents ADD COLUMN kind VARCHAR(16) NOT NULL DEFAULT 'Promoter';")
			require.Contains(t, migration.SQL, "ALTER TABLE agents DROP COLUMN commission_rate;")
			require.Contains(t, migration.SQL, "CREATE TABLE IF NOT EXISTS agent_terms (")
			require.Contains(t, migration.SQL, "CREATE TABLE IF NOT EXISTS agent_programs (")
		})
	}
}

// An existing install still has the old columns and none of the new ones.
func TestAgentTermsMigrationUpgradesAnExistingDatabase(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, db.Exec(`CREATE TABLE agents (
		agent_id VARCHAR(36) PRIMARY KEY, created_at DATETIME, updated_at DATETIME, deleted_at DATETIME,
		name VARCHAR(64) NOT NULL, contact VARCHAR(64), phone VARCHAR(20), email VARCHAR(100),
		level VARCHAR(20) DEFAULT 'bronze', status VARCHAR(20) DEFAULT 'pending',
		discount_rate DECIMAL(5,2) DEFAULT 100, commission_rate DECIMAL(5,2) DEFAULT 0,
		authorized_apps TEXT, granted_cfg TEXT, last_active DATETIME, user_id VARCHAR(36) NOT NULL,
		username VARCHAR(64), password_hash VARCHAR(128), remark VARCHAR(500))`).Error)

	applyAgentTermsMigrationTwice(t, db)

	requireAgentTermsSchema(t, db)
}

// A new install has everything from AutoMigrate.
func TestAgentTermsMigrationIsANoOpOnANewDatabase(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(append(databaseSchemaModels(), &SchemaMigration{})...))

	applyAgentTermsMigrationTwice(t, db)

	requireAgentTermsSchema(t, db)
}
