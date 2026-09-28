package core

import (
	"testing"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

const agentGrantedCfgStatement = "ALTER TABLE agents ADD COLUMN granted_cfg TEXT"

func agentGrantedCfgMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[55]
	require.EqualValues(t, agentGrantedCfgMigrationVersion, migration.Version)
	require.Equal(t, "agent_granted_cfg", migration.Name)
	return migration
}

func TestAgentGrantedCfgMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			require.Contains(t, agentGrantedCfgMigrationFor(t, driver).SQL, agentGrantedCfgStatement)
		})
	}
}

func TestAgentGrantedCfgMigrationAddsColumnToLegacyAgents(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, db.Exec(`CREATE TABLE agents (
		agent_id TEXT PRIMARY KEY,
		user_id TEXT NOT NULL,
		name TEXT NOT NULL,
		authorized_apps TEXT
	)`).Error)
	require.NoError(t, db.Exec(`INSERT INTO agents (agent_id, user_id, name, authorized_apps) VALUES (?, ?, ?, ?)`, "legacy-agent", "owner", "Agent", `["line-1"]`).Error)

	migration := agentGrantedCfgMigrationFor(t, "sqlite")
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))

	var row struct {
		GrantedCfg models.StringArray
	}
	require.NoError(t, db.Table("agents").Select("granted_cfg").Where("agent_id = ?", "legacy-agent").Take(&row).Error)
	require.Empty(t, row.GrantedCfg, "an agent from before the column holds no grants")
}

func TestAgentGrantedCfgMigrationSkipsAutoMigratedColumn(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Agent{}))

	migration := agentGrantedCfgMigrationFor(t, "mysql")
	for _, statement := range splitMigrationStatements(migration.SQL) {
		require.True(t, skipAlreadyAppliedMigrationStatement(db, migration, statement), statement)
	}

	emptyDB := setupVersionedMigrationTestDB(t)
	require.True(t, skipAlreadyAppliedMigrationStatement(emptyDB, migration, agentGrantedCfgStatement), "no agents table, nothing to alter")
	require.False(t, skipAlreadyAppliedMigrationStatement(db, migration, "SELECT 1"))
}
