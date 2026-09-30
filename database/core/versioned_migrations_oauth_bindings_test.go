package core

import (
	"testing"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func oauthBindingsMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[72]
	require.EqualValues(t, 73, migration.Version)
	require.Equal(t, "oauth_bindings", migration.Name)
	return migration
}

func TestOAuthBindingsMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migration := oauthBindingsMigrationFor(t, driver)
			require.Contains(t, migration.SQL, "CREATE TABLE IF NOT EXISTS oauth_bindings")
			for _, index := range []string{"idx_oauth_bindings_subject", "idx_oauth_bindings_user_issuer", "idx_oauth_bindings_owner_issuer"} {
				require.Contains(t, migration.SQL, index)
			}
		})
	}
}

func TestOAuthBindingsMigrationCreatesTheTable(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, oauthBindingsMigrationFor(t, "sqlite")))
	require.True(t, db.Migrator().HasTable("oauth_bindings"))
	require.True(t, db.Migrator().HasIndex("oauth_bindings", "idx_oauth_bindings_subject"))
}

func TestOAuthBindingsMigrationIsANoOpAfterAutoMigrate(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}, &models.OAuthBinding{}))
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, oauthBindingsMigrationFor(t, "sqlite")))
	require.True(t, db.Migrator().HasIndex(&models.OAuthBinding{}, "idx_oauth_bindings_user_issuer"))
}
