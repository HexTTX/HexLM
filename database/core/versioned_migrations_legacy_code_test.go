package core

import (
	"testing"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

var legacyCodeTables = []string{"verification_code_delivery_locks", "verification_codes", "email_logs", "sms_logs", "register_logs", "device_blacklist"}

var legacyCodeSettingKeys = []string{"challenge_scenes", "registration_ip_daily_limit"}

func legacyCodeDropMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[71]
	require.EqualValues(t, legacyCodeDropMigrationVersion, migration.Version)
	require.Equal(t, "legacy_code_drop", migration.Name)
	return migration
}

func TestLegacyCodeDropIsDefinedForAllDrivers(t *testing.T) {
	// MySQL reserves KEY, so only its statement quotes the column.
	keyColumns := map[string]string{"sqlite": "key", "mysql": "`key`", "postgres": "key"}
	for driver, keyColumn := range keyColumns {
		t.Run(driver, func(t *testing.T) {
			migration := legacyCodeDropMigrationFor(t, driver)
			for _, table := range legacyCodeTables {
				require.Contains(t, migration.SQL, "DROP TABLE IF EXISTS "+table+";")
			}
			require.Contains(t, migration.SQL, "DELETE FROM system_configs WHERE "+keyColumn+" IN ('challenge_scenes', 'registration_ip_daily_limit');")
		})
	}
}

func TestLegacyCodeDropRemovesTheTablesAndStaleSettings(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}, &models.SystemConfig{}))
	// Only three tables exist: a new install lacks most of them, so every drop must tolerate that.
	for _, table := range legacyCodeTables[:3] {
		require.NoError(t, db.Exec("CREATE TABLE "+table+" (id VARCHAR(36) PRIMARY KEY)").Error)
	}
	for _, key := range append([]string{models.ConfigEmailEnabled}, legacyCodeSettingKeys...) {
		require.NoError(t, db.Create(&models.SystemConfig{ID: key, Key: key, Value: "true"}).Error)
	}

	require.NoError(t, applySQLiteVersionedMigrationForTest(db, legacyCodeDropMigrationFor(t, "sqlite")))

	for _, table := range legacyCodeTables {
		require.False(t, db.Migrator().HasTable(table), table)
	}
	var keys []string
	require.NoError(t, db.Model(&models.SystemConfig{}).Pluck("key", &keys).Error)
	require.Equal(t, []string{models.ConfigEmailEnabled}, keys)
}

func TestLegacyCodeDropRunsWithoutSystemConfigs(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))

	require.NoError(t, applySQLiteVersionedMigrationForTest(db, legacyCodeDropMigrationFor(t, "sqlite")))

	var applied int64
	require.NoError(t, db.Model(&SchemaMigration{}).Where("version = ?", legacyCodeDropMigrationVersion).Count(&applied).Error)
	require.EqualValues(t, 1, applied)
}
