package core

import (
	"testing"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

var appClientKeyColumns = []string{
	"encryption_mode", "secret_key", "obfuscation_key", "sign_key", "sign_key_encrypted",
	"secret_key_encrypted", "obfuscation_key_encrypted", "mlkem_private_key_encrypted",
	"ed_private_key_encrypted", "encrypted_session_key", "mlkem_public_key", "mlkem_private_key",
	"ed_public_key", "ed_private_key", "x25519_public_key", "x25519_private_key",
	"x25519_private_key_encrypted",
}

func appClientKeysDropMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[61]
	require.EqualValues(t, appClientKeysDropMigrationVersion, migration.Version)
	require.Equal(t, "drop_app_client_keys", migration.Name)
	return migration
}

func TestAppClientKeysDropMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migration := appClientKeysDropMigrationFor(t, driver)
			for _, column := range appClientKeyColumns {
				require.Regexp(t, `ALTER TABLE apps DROP COLUMN (IF EXISTS )?`+column+`;`, migration.SQL)
			}
		})
	}
}

// An existing database still carries the columns; running the migration again is harmless.
func TestAppClientKeysDropMigrationUpgradesAnExistingDatabase(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}, &models.App{}))
	for _, column := range appClientKeyColumns {
		require.NoError(t, db.Exec("ALTER TABLE apps ADD COLUMN "+column+" TEXT").Error)
	}
	require.NoError(t, db.Exec("INSERT INTO apps (app_id, user_id, name, secret_key) VALUES ('line-kept', 'owner', 'Kept', 'old')").Error)

	migration := appClientKeysDropMigrationFor(t, "sqlite")
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
	require.NoError(t, db.Where("version = ?", migration.Version).Delete(&SchemaMigration{}).Error)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))

	for _, column := range appClientKeyColumns {
		require.False(t, db.Migrator().HasColumn("apps", column), column)
	}
	var name string
	require.NoError(t, db.Raw("SELECT name FROM apps WHERE app_id = 'line-kept'").Scan(&name).Error)
	require.Equal(t, "Kept", name)
}

func TestAppClientKeysDropMigrationIsANoOpOnANewDatabase(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(append(databaseSchemaModels(), &SchemaMigration{})...))
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, appClientKeysDropMigrationFor(t, "sqlite")))
	require.False(t, db.Migrator().HasColumn("apps", "secret_key"))
}
