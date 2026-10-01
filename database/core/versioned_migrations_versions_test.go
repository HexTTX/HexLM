package core

import (
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

var versionIndexes = []string{"idx_versions_app_number", "idx_versions_app_code"}

func versionsMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[63]
	require.EqualValues(t, 64, migration.Version)
	require.Equal(t, "versions", migration.Name)
	return migration
}

func TestVersionsMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migration := versionsMigrationFor(t, driver)
			require.Contains(t, migration.SQL, "DROP TABLE IF EXISTS app_versions;")
			require.Contains(t, migration.SQL, "CREATE TABLE IF NOT EXISTS versions (")
			for _, index := range versionIndexes {
				if driver == "mysql" {
					// MySQL has no CREATE INDEX IF NOT EXISTS, so the index sits inside CREATE TABLE.
					require.Regexp(t, `INDEX `+index+` \(`, migration.SQL)
				} else {
					require.Regexp(t, `CREATE (UNIQUE )?INDEX IF NOT EXISTS `+index+` ON `, migration.SQL)
				}
			}
		})
	}
}

// An existing database drops the old table with its rows and gets a versions table the model
// can use; a version number is unique within a platform of one line only.
func TestVersionsMigrationReplacesAppVersions(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, db.Exec("CREATE TABLE app_versions (id VARCHAR(36) PRIMARY KEY, app_id VARCHAR(36), version VARCHAR(50), version_key VARCHAR(64))").Error)
	require.NoError(t, db.Exec("INSERT INTO app_versions (id, app_id, version, version_key) VALUES ('old', 'line-1', '1.0.0', 'key')").Error)

	require.NoError(t, applySQLiteVersionedMigrationForTest(db, versionsMigrationFor(t, "sqlite")))
	require.False(t, db.Migrator().HasTable("app_versions"))
	// A later AutoMigrate on the migrated table must not fail; it brings the indexes of today's model.
	require.NoError(t, db.AutoMigrate(&models.Version{}))
	for _, index := range []string{"idx_versions_app_platform_number", "idx_versions_app_code"} {
		require.True(t, db.Migrator().HasIndex("versions", index), index)
	}

	now := time.Now().UTC()
	version := models.Version{VersionID: "vr-aaaa-bbbb", AppID: "line-1", VersionNumber: "1.0.0", PublicKey: "hlmv1:x",
		PrivateKey: "sealed", VersionCode: 1, CreatedAt: now}
	require.NoError(t, db.Create(&version).Error)
	var stored models.Version
	require.NoError(t, db.Take(&stored, "version_id = ?", version.VersionID).Error)
	require.Equal(t, models.VersionStatusActive, stored.Status)
	require.Equal(t, "all", stored.Platform)
	require.Nil(t, stored.Manifest)

	again := version
	again.VersionID = "vr-cccc-dddd"
	require.Error(t, db.Create(&again).Error, "a version number is unique within a platform of a line")
	again.AppID = "line-2"
	require.NoError(t, db.Create(&again).Error)
}

func TestVersionsMigrationIsANoOpAfterAutoMigrate(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(append(databaseSchemaModels(), &SchemaMigration{})...))
	require.False(t, db.Migrator().HasTable("app_versions"))
	require.NoError(t, db.Create(&models.Version{VersionID: "vr-kept-kept", AppID: "line-1", VersionNumber: "1.0.0",
		PublicKey: "hlmv1:x", PrivateKey: "sealed", VersionCode: 1, CreatedAt: time.Now()}).Error)

	require.NoError(t, applySQLiteVersionedMigrationForTest(db, versionsMigrationFor(t, "sqlite")))
	var count int64
	require.NoError(t, db.Model(&models.Version{}).Count(&count).Error)
	require.EqualValues(t, 1, count)
}
