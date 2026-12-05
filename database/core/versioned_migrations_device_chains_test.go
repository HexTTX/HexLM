package core

import (
	"strings"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

var deviceChainIndexes = map[string][]string{
	"devices":             {"idx_devices_fingerprint"},
	"reissue_credentials": {"idx_reissue_credentials_key", "idx_reissue_credentials_user_device", "idx_reissue_credentials_app"},
}

func deviceChainsMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[62]
	require.EqualValues(t, 63, migration.Version)
	require.Equal(t, "device_chains", migration.Name)
	return migration
}

func TestDeviceChainsMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migration := deviceChainsMigrationFor(t, driver)
			for table, indexes := range deviceChainIndexes {
				require.Contains(t, migration.SQL, "CREATE TABLE IF NOT EXISTS "+table+" (")
				for _, index := range indexes {
					if driver == "mysql" {
						// MySQL has no CREATE INDEX IF NOT EXISTS, so the index sits inside CREATE TABLE.
						require.Regexp(t, `INDEX `+index+` \(`, migration.SQL)
					} else {
						require.Regexp(t, `CREATE (UNIQUE )?INDEX IF NOT EXISTS `+index+` ON `, migration.SQL)
					}
				}
			}
		})
	}
}

func TestDeviceChainsMigrationCreatesTablesTheModelsCanUse(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, deviceChainsMigrationFor(t, "sqlite")))
	// A later AutoMigrate on the migrated tables must not fail.
	require.NoError(t, db.AutoMigrate(&models.Device{}, &models.ReissueCredential{}))

	now := time.Now().UTC()
	require.NoError(t, db.Create(&models.Device{DeviceID: "device-1", FingerprintHash: "fp-1", FirstSeenAt: now}).Error)
	require.Error(t, db.Create(&models.Device{DeviceID: "device-2", FingerprintHash: "fp-1", FirstSeenAt: now}).Error,
		"a fingerprint belongs to one device")
	chain := models.ReissueCredential{ChainID: "chain-1", EndUserID: "user-1", AppID: "line-1", DeviceID: "device-1",
		ReissueKeyID: "key-1", ReissueKey: "sealed", CreatedAt: now, ExpiresAt: now.Add(time.Hour)}
	require.NoError(t, db.Create(&chain).Error)
	var stored models.ReissueCredential
	require.NoError(t, db.Take(&stored, "chain_id = ?", "chain-1").Error)
	require.EqualValues(t, 1, stored.Generation)
	for table, indexes := range deviceChainIndexes {
		for _, index := range indexes {
			require.True(t, db.Migrator().HasIndex(table, index), index)
		}
	}
}

func TestDeviceChainsMigrationIsANoOpAfterAutoMigrate(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}, &models.Device{}, &models.ReissueCredential{}))
	require.NoError(t, db.Create(&models.Device{DeviceID: "device-kept", FingerprintHash: "fp", FirstSeenAt: time.Now()}).Error)

	require.NoError(t, applySQLiteVersionedMigrationForTest(db, deviceChainsMigrationFor(t, "sqlite")))
	var count int64
	require.NoError(t, db.Model(&models.Device{}).Count(&count).Error)
	require.EqualValues(t, 1, count)
}

func TestReissueAppDeviceIndexMigrationDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migrations, err := LoadVersionedMigrations(driver)
			require.NoError(t, err)
			require.Len(t, migrations, expectedMigrationCount)
			migration := migrations[105]
			require.EqualValues(t, reissueAppDeviceIndexMigrationVersion, migration.Version)
			require.Equal(t, "reissue_credentials_app_device_index", migration.Name)
			require.Contains(t, migration.SQL, "idx_reissue_credentials_app_device")
			require.Contains(t, migration.SQL, "reissue_credentials(app_id, device_id, end_user_id)")
		})
	}
}

func TestReissueAppDeviceIndexMigrationCoversObserveAuthQuery(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, deviceChainsMigrationFor(t, "sqlite")))
	require.False(t, db.Migrator().HasIndex("reissue_credentials", "idx_reissue_credentials_app_device"))

	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migrations[105]))
	require.True(t, db.Migrator().HasIndex("reissue_credentials", "idx_reissue_credentials_app_device"))

	// Idempotency: AutoMigrate and the real migration skipper dispatcher both tolerate the already-present index.
	require.NoError(t, db.AutoMigrate(&models.ReissueCredential{}))
	require.True(t, skipAlreadyAppliedMigrationStatement(db, migrations[105], "CREATE INDEX idx_reissue_credentials_app_device ON reissue_credentials(app_id, device_id, end_user_id)"))
	for version := range recentMigrationStatementSkippers {
		_, wired := migrationStatementSkippers[version]
		require.True(t, wired, "recent migration skipper %d must be registered in migrationStatementSkippers", version)
	}

	// Verify SQLite answers ObserveAuth's link-density query strictly via the covering index.
	type planRow struct {
		Detail string `gorm:"column:detail"`
	}
	var rows []planRow
	require.NoError(t, db.Raw(
		"EXPLAIN QUERY PLAN SELECT COUNT(DISTINCT end_user_id) FROM reissue_credentials WHERE app_id = ? AND device_id = ?",
		"line-1", "device-1",
	).Scan(&rows).Error)
	require.NotEmpty(t, rows)
	matched := false
	for _, row := range rows {
		if strings.Contains(row.Detail, "COVERING INDEX") && strings.Contains(row.Detail, "idx_reissue_credentials_app_device") {
			matched = true
			break
		}
	}
	require.True(t, matched, "expected ObserveAuth query to use covering index, got plan: %+v", rows)
}
