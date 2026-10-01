package core

import (
	"testing"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func releaseFeedMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[79]
	require.EqualValues(t, releaseFeedMigrationVersion, migration.Version)
	require.Equal(t, "release_feed", migration.Name)
	return migration
}

func TestReleaseFeedMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		sql := releaseFeedMigrationFor(t, driver).SQL
		for _, statement := range []string{
			"ALTER TABLE apps ADD COLUMN code_sign_key", "ALTER TABLE versions ADD COLUMN code_sign_fp",
			"ALTER TABLE versions ADD COLUMN min_version_code", "ALTER TABLE versions DROP COLUMN min_version;",
			"idx_versions_app_platform_number",
		} {
			require.Contains(t, sql, statement, driver)
		}
	}
}

func TestReleaseFeedMigrationMovesVersionNumbersToPlatforms(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, db.Exec("CREATE TABLE apps (app_id VARCHAR(36) PRIMARY KEY)").Error)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, versionsMigrationFor(t, "sqlite")))
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, releaseFeedMigrationFor(t, "sqlite")))
	require.True(t, db.Migrator().HasColumn("apps", "code_sign_key"))
	require.True(t, db.Migrator().HasColumn("versions", "code_sign_fp"))
	require.True(t, db.Migrator().HasColumn("versions", "min_version_code"))
	require.False(t, db.Migrator().HasColumn("versions", "min_version"))
	require.False(t, db.Migrator().HasIndex("versions", "idx_versions_app_number"))
	require.True(t, db.Migrator().HasIndex("versions", "idx_versions_app_platform_number"))

	again := setupVersionedMigrationTestDB(t)
	require.NoError(t, again.AutoMigrate(&SchemaMigration{}, &models.App{}, &models.Version{}))
	require.NoError(t, applySQLiteVersionedMigrationForTest(again, releaseFeedMigrationFor(t, "sqlite")), "what AutoMigrate made is skipped")
	require.True(t, again.Migrator().HasIndex("versions", "idx_versions_app_platform_number"))
}
