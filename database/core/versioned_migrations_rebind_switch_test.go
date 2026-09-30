package core

import (
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func rebindSwitchMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[65]
	require.EqualValues(t, rebindSwitchMigrationVersion, migration.Version)
	require.Equal(t, "rebind_switch", migration.Name)
	return migration
}

func TestRebindSwitchMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migration := rebindSwitchMigrationFor(t, driver)
			require.Contains(t, migration.SQL, "ALTER TABLE entitlements ADD COLUMN")
			require.Contains(t, migration.SQL, "rebind_last_at")
			require.Contains(t, migration.SQL, "CREATE TABLE IF NOT EXISTS time_spends (")
			if driver == "mysql" {
				require.Contains(t, migration.SQL, "UNIQUE INDEX idx_time_spends_op (end_user_id, app_id, op_id)")
			} else {
				require.Contains(t, migration.SQL, "CREATE UNIQUE INDEX IF NOT EXISTS idx_time_spends_op ON time_spends(end_user_id, app_id, op_id)")
			}
		})
	}
}

func TestRebindSwitchMigrationGivesTheModelsWhatTheyNeed(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, db.Exec("CREATE TABLE entitlements (entitlement_id VARCHAR(36) PRIMARY KEY)").Error)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, rebindSwitchMigrationFor(t, "sqlite")))
	require.True(t, db.Migrator().HasColumn("entitlements", "rebind_last_at"))

	now := time.Now().UTC()
	owner := "user-1"
	require.NoError(t, db.Create(&models.TimeSpend{SpendID: "spend-1", EndUserID: &owner, AppID: "line-1", OpID: "rebind:1", Seconds: 60, Reason: models.TimeSpendReasonRebind, CreatedAt: now}).Error)
	require.Error(t, db.Create(&models.TimeSpend{SpendID: "spend-2", EndUserID: &owner, AppID: "line-1", OpID: "rebind:1", Seconds: 60, Reason: models.TimeSpendReasonRebind, CreatedAt: now}).Error,
		"one OpID takes time once")
}

func TestRebindSwitchMigrationIsANoOpAfterAutoMigrate(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}, &models.Entitlement{}, &models.TimeSpend{}))
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, rebindSwitchMigrationFor(t, "sqlite")))
	require.True(t, db.Migrator().HasColumn(&models.Entitlement{}, "rebind_last_at"))
}
