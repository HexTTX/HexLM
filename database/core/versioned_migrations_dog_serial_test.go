package core

import (
	"testing"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func dogSerialMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[67]
	require.EqualValues(t, dogSerialMigrationVersion, migration.Version)
	require.Equal(t, "dog_serial", migration.Name)
	return migration
}

func TestDogSerialMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migration := dogSerialMigrationFor(t, driver)
			require.Contains(t, migration.SQL, "dog_serial VARCHAR(64)")
			require.Contains(t, migration.SQL, "dog_key_ver VARCHAR(16)")
			require.Contains(t, migration.SQL, "idx_credentials_app_dog_serial ON credentials(app_id, dog_serial)")
		})
	}
}

func TestDogSerialMigrationAddsTheColumnsAndTheIndex(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, db.Exec("CREATE TABLE credentials (credential_id VARCHAR(36) PRIMARY KEY, app_id VARCHAR(36) NOT NULL)").Error)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, dogSerialMigrationFor(t, "sqlite")))
	require.True(t, db.Migrator().HasColumn("credentials", "dog_serial"))
	require.True(t, db.Migrator().HasColumn("credentials", "dog_key_ver"))
	require.True(t, db.Migrator().HasIndex("credentials", "idx_credentials_app_dog_serial"))
}

func TestDogSerialMigrationIsANoOpAfterAutoMigrate(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}, &models.Credential{}))
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, dogSerialMigrationFor(t, "sqlite")))
	require.True(t, db.Migrator().HasIndex(&models.Credential{}, "idx_credentials_app_dog_serial"))
}