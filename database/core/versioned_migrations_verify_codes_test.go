package core

import (
	"testing"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func verifyCodesMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[70]
	require.EqualValues(t, 71, migration.Version)
	require.Equal(t, "verify_codes", migration.Name)
	return migration
}

func TestVerifyCodesMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migration := verifyCodesMigrationFor(t, driver)
			for _, table := range []string{"verify_codes", "code_send_logs"} {
				require.Contains(t, migration.SQL, "CREATE TABLE IF NOT EXISTS "+table)
			}
			for _, index := range []string{"idx_verify_codes_lookup", "idx_code_send_logs_owner_contact", "idx_code_send_logs_owner_created", "idx_code_send_logs_created"} {
				require.Contains(t, migration.SQL, index)
			}
		})
	}
}

func TestVerifyCodesMigrationCreatesTheTables(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, verifyCodesMigrationFor(t, "sqlite")))
	require.True(t, db.Migrator().HasTable("verify_codes"))
	require.True(t, db.Migrator().HasTable("code_send_logs"))
	require.True(t, db.Migrator().HasIndex("code_send_logs", "idx_code_send_logs_owner_contact"))
}

func TestVerifyCodesMigrationIsANoOpAfterAutoMigrate(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}, &models.VerifyCode{}, &models.CodeSendLog{}))
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, verifyCodesMigrationFor(t, "sqlite")))
	require.True(t, db.Migrator().HasIndex(&models.VerifyCode{}, "idx_verify_codes_lookup"))
}
