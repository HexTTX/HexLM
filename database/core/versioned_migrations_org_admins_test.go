package core

import (
	"testing"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func orgAdminAccountsMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[75]
	require.EqualValues(t, orgAdminAccountsMigrationVersion, migration.Version)
	require.Equal(t, "org_admin_accounts", migration.Name)
	return migration
}

func TestOrgAdminAccountsMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migration := orgAdminAccountsMigrationFor(t, driver)
			require.Contains(t, migration.SQL, "ALTER TABLE users ADD COLUMN")
			require.Contains(t, migration.SQL, "organization_id VARCHAR(36)")
			require.Contains(t, migration.SQL, "idx_users_organization")
		})
	}
}

func TestOrgAdminAccountsMigrationAddsTheColumn(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, db.Exec("CREATE TABLE users (user_id VARCHAR(36) PRIMARY KEY, username VARCHAR(50) NOT NULL)").Error)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, orgAdminAccountsMigrationFor(t, "sqlite")))
	require.True(t, db.Migrator().HasColumn("users", "organization_id"))
	require.True(t, db.Migrator().HasIndex("users", "idx_users_organization"))
}

func TestOrgAdminAccountsMigrationIsANoOpAfterAutoMigrate(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}, &models.User{}))
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, orgAdminAccountsMigrationFor(t, "sqlite")))
	require.True(t, db.Migrator().HasIndex(&models.User{}, "idx_users_organization"))
}
