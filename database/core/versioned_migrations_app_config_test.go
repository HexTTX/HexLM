package core

import (
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

var droppedAppConfigColumns = []string{
	"heartbeat_interval", "adaptive_heartbeat", "min_heartbeat", "max_heartbeat", "bind_device",
	"max_unbinds_daily", "unbind_cost", "unbind_cost_time", "default_unbind_quota", "log_cost",
	"allow_expired_login", "captcha_scenes", "auth_methods", "reset_code_cooldown", "reset_code_daily_limit",
	"reset_fail_lock_minutes", "reset_fail_max_attempts", "reset_daily_limit", "reset_limit_cycle_days",
	"allow_multi_instance", "allow_multi_device", "max_instances", "max_devices", "allow_register",
	"allow_trial", "trial_time", "trial_points", "trial_card_type", "trial_limit_enabled", "trial_limit",
	"market_auto_deliver", "market_stock_alert", "version", "min_version", "force_update",
}

var signupGiftColumns = []string{"gift_enabled", "gift_minutes", "gift_coin"}

func appConfigCleanupMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[59]
	require.EqualValues(t, appConfigCleanupMigrationVersion, migration.Version)
	require.Equal(t, "app_config_cleanup", migration.Name)
	return migration
}

func requireAppConfigCleanedUp(t *testing.T, db interface {
	HasColumn(value interface{}, field string) bool
}) {
	t.Helper()
	for _, column := range droppedAppConfigColumns {
		require.False(t, db.HasColumn("apps", column), column)
	}
	require.True(t, db.HasColumn("apps", "oauth_signup"))
	for _, column := range signupGiftColumns {
		require.True(t, db.HasColumn("signup_policies", column), column)
	}
}

func TestAppConfigCleanupMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migration := appConfigCleanupMigrationFor(t, driver)
			for _, column := range droppedAppConfigColumns {
				require.Regexp(t, `ALTER TABLE apps DROP COLUMN (IF EXISTS )?`+column+`;`, migration.SQL, column)
			}
			require.Regexp(t, `ALTER TABLE apps ADD COLUMN (IF NOT EXISTS )?oauth_signup VARCHAR\(16\) NOT NULL DEFAULT 'bind_only';`, migration.SQL)
			for _, column := range signupGiftColumns {
				require.Regexp(t, `ALTER TABLE signup_policies ADD COLUMN (IF NOT EXISTS )?`+column+` `, migration.SQL, column)
			}
		})
	}
}

// An existing database still has the old app columns and neither of the new homes.
func TestAppConfigCleanupMigrationUpgradesAnExistingDatabase(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, db.Exec(`CREATE TABLE apps (app_id TEXT PRIMARY KEY, name TEXT NOT NULL DEFAULT '')`).Error)
	require.NoError(t, db.Exec(`CREATE TABLE signup_policies (app_id TEXT PRIMARY KEY, signup_mode TEXT NOT NULL DEFAULT 'scan')`).Error)
	for _, column := range droppedAppConfigColumns {
		require.NoError(t, db.Exec("ALTER TABLE apps ADD COLUMN "+column+" TEXT").Error, column)
	}
	require.NoError(t, db.Exec("INSERT INTO apps (app_id, name, allow_register) VALUES ('line-kept', 'Kept', '1')").Error)
	require.NoError(t, db.Exec("INSERT INTO signup_policies (app_id, signup_mode) VALUES ('line-kept', 'mixed')").Error)

	migration := appConfigCleanupMigrationFor(t, "sqlite")
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
	require.NoError(t, db.Where("version = ?", migration.Version).Delete(&SchemaMigration{}).Error)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))

	requireAppConfigCleanedUp(t, db.Migrator())
	var oauthSignup string
	require.NoError(t, db.Raw("SELECT oauth_signup FROM apps WHERE app_id = 'line-kept'").Scan(&oauthSignup).Error)
	require.Equal(t, models.OAuthSignupBindOnly, oauthSignup, "the old switch is not carried over")
	var policy struct {
		SignupMode  string
		GiftEnabled bool
		GiftMinutes int
		GiftCoin    int64
	}
	require.NoError(t, db.Raw("SELECT signup_mode, gift_enabled, gift_minutes, gift_coin FROM signup_policies WHERE app_id = 'line-kept'").Scan(&policy).Error)
	require.Equal(t, "mixed", policy.SignupMode)
	require.False(t, policy.GiftEnabled)
	require.Zero(t, policy.GiftMinutes)
	require.Zero(t, policy.GiftCoin)
}

func TestAppConfigCleanupMigrationIsANoOpOnANewDatabase(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(append(databaseSchemaModels(), &SchemaMigration{})...))
	require.NoError(t, db.Create(&models.SignupPolicy{AppID: "line-new", SignupMode: models.SignupModeScan, GiftEnabled: true, GiftMinutes: 30, GiftCoin: 5, UpdatedAt: time.Now()}).Error)

	require.NoError(t, applySQLiteVersionedMigrationForTest(db, appConfigCleanupMigrationFor(t, "sqlite")))

	requireAppConfigCleanedUp(t, db.Migrator())
	var policy models.SignupPolicy
	require.NoError(t, db.Take(&policy, "app_id = ?", "line-new").Error)
	require.True(t, policy.GiftEnabled)
	require.Equal(t, 30, policy.GiftMinutes)
	require.EqualValues(t, 5, policy.GiftCoin)
}
