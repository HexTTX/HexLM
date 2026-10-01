package core

import (
	"testing"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func organizationsMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[74]
	require.EqualValues(t, 75, migration.Version)
	require.Equal(t, "organizations", migration.Name)
	return migration
}

func TestOrganizationsMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migration := organizationsMigrationFor(t, driver)
			for _, table := range []string{"organizations", "seat_grants", "seat_logs"} {
				require.Contains(t, migration.SQL, "CREATE TABLE IF NOT EXISTS "+table)
			}
			for _, index := range []string{"idx_organizations_app_name", "idx_seat_grants_org", "idx_seat_grants_chain", "idx_seat_logs_org", "idx_seat_logs_last"} {
				require.Contains(t, migration.SQL, index)
			}
			require.NotContains(t, migration.SQL, " repeat ", "repeat is reserved in MySQL")
		})
	}
}

func TestOrganizationsMigrationCreatesTheTables(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, organizationsMigrationFor(t, "sqlite")))
	for _, table := range []string{"organizations", "seat_grants", "seat_logs"} {
		require.True(t, db.Migrator().HasTable(table), table)
	}
	require.True(t, db.Migrator().HasIndex("organizations", "idx_organizations_app_name"))
	require.True(t, db.Migrator().HasColumn("seat_logs", "repeat_count"))
}

func TestOrganizationsMigrationIsANoOpAfterAutoMigrate(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}, &models.Organization{}, &models.SeatGrant{}, &models.SeatLog{}))
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, organizationsMigrationFor(t, "sqlite")))
	require.True(t, db.Migrator().HasIndex(&models.SeatLog{}, "idx_seat_logs_chain"))
}
