package core

import (
	"testing"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func pushMessagesMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[68]
	require.EqualValues(t, pushMessagesMigrationVersion, migration.Version)
	require.Equal(t, "push_messages", migration.Name)
	return migration
}

func TestPushMessagesMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migration := pushMessagesMigrationFor(t, driver)
			for _, table := range []string{"push_messages", "push_sends", "reach_scene_texts"} {
				require.Contains(t, migration.SQL, "CREATE TABLE IF NOT EXISTS "+table)
			}
			require.Contains(t, migration.SQL, "idx_push_messages_scene")
			require.Contains(t, migration.SQL, "idx_entitlements_expires ON entitlements(expires_at)")
			require.Contains(t, migration.SQL, "idx_entitlements_freeze ON entitlements(freeze_until)")
		})
	}
}

func TestPushMessagesMigrationCreatesTheTablesAndIndexes(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, db.Exec("CREATE TABLE entitlements (entitlement_id VARCHAR(36) PRIMARY KEY, expires_at DATETIME, freeze_until DATETIME)").Error)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, pushMessagesMigrationFor(t, "sqlite")))
	for _, table := range []string{"push_messages", "push_sends", "reach_scene_texts"} {
		require.True(t, db.Migrator().HasTable(table), table)
	}
	require.True(t, db.Migrator().HasIndex("push_messages", "idx_push_messages_scene"))
	require.True(t, db.Migrator().HasIndex("entitlements", "idx_entitlements_expires"))
	require.True(t, db.Migrator().HasIndex("entitlements", "idx_entitlements_freeze"))
}

func TestPushMessagesMigrationIsANoOpAfterAutoMigrate(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}, &models.Entitlement{}, &models.PushMessage{}, &models.PushSend{}, &models.ReachSceneText{}))
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, pushMessagesMigrationFor(t, "sqlite")))
	require.True(t, db.Migrator().HasIndex(&models.PushMessage{}, "idx_push_messages_scene"))
	require.True(t, db.Migrator().HasIndex(&models.Entitlement{}, "idx_entitlements_expires"))
}

func TestPushMessagesMigrationSkipsIndexesAutoMigrateMade(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Entitlement{}))
	require.True(t, skipMigration69Statement(db, "create index idx_entitlements_expires on entitlements(expires_at)"))
	require.True(t, skipMigration69Statement(db, "create index idx_entitlements_freeze on entitlements(freeze_until)"))
	require.False(t, skipMigration69Statement(db, "create table if not exists push_messages ("))
}
