package core

import (
	"testing"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func orgProvidersMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[99]
	require.EqualValues(t, 100, migration.Version)
	require.Equal(t, "org_providers", migration.Name)
	return migration
}

func TestOrgProvidersMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migration := orgProvidersMigrationFor(t, driver)
			require.Contains(t, migration.SQL, "CREATE TABLE IF NOT EXISTS org_providers")
			require.Contains(t, migration.SQL, "idx_org_providers_organization")
			require.Contains(t, migration.SQL, "ALTER TABLE oauth_bindings ADD COLUMN display_name")
		})
	}
}

func TestOrgProvidersMigrationAddsTheTableAndTheName(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, oauthBindingsMigrationFor(t, "sqlite")))
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, orgProvidersMigrationFor(t, "sqlite")))
	require.True(t, db.Migrator().HasTable("org_providers"))
	require.True(t, db.Migrator().HasIndex("org_providers", "idx_org_providers_organization"))
	require.True(t, db.Migrator().HasColumn("oauth_bindings", "display_name"))
}

func TestOrgProvidersMigrationIsANoOpAfterAutoMigrate(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}, &models.OAuthBinding{}, &models.OrgProvider{}))
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, orgProvidersMigrationFor(t, "sqlite")))
	require.True(t, db.Migrator().HasColumn(&models.OAuthBinding{}, "display_name"))
}
