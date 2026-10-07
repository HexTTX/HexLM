package core

import (
	"testing"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func funcCredentialsMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[100]
	require.EqualValues(t, 101, migration.Version)
	require.Equal(t, "func_credentials", migration.Name)
	return migration
}

func TestFuncCredentialsMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migration := funcCredentialsMigrationFor(t, driver)
			require.Contains(t, migration.SQL, "DROP TABLE IF EXISTS cloud_functions")
			require.Contains(t, migration.SQL, "DROP TABLE IF EXISTS cloud_function_trigger_reconciliation_cases")
			require.Contains(t, migration.SQL, "CREATE TABLE IF NOT EXISTS func_accounts")
			require.Contains(t, migration.SQL, "idx_func_credentials_app_function")
		})
	}
}

func TestFuncCredentialsMigrationReplacesTheOldSandboxTables(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, db.Exec("CREATE TABLE cloud_functions (id VARCHAR(36) PRIMARY KEY)").Error)
	require.NoError(t, db.Exec("CREATE TABLE cloud_function_trigger_reconciliation_cases (cloud_function_id VARCHAR(36) PRIMARY KEY)").Error)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, funcCredentialsMigrationFor(t, "sqlite")))
	require.False(t, db.Migrator().HasTable("cloud_functions"))
	require.False(t, db.Migrator().HasTable("cloud_function_trigger_reconciliation_cases"))
	require.True(t, db.Migrator().HasTable("func_accounts"))
	require.True(t, db.Migrator().HasIndex("func_credentials", "idx_func_credentials_app_function"))
}

func TestFuncCredentialsMigrationIsANoOpAfterAutoMigrate(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}, &models.FuncAccount{}, &models.FuncCredential{}))
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, funcCredentialsMigrationFor(t, "sqlite")))
	require.True(t, db.Migrator().HasIndex(&models.FuncCredential{}, "idx_func_credentials_app_function"))
}
