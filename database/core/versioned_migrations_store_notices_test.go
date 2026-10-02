package core

import (
	"testing"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func storeNoticesMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[87]
	require.EqualValues(t, storeNoticesMigrationVersion, migration.Version)
	require.Equal(t, "store_notices", migration.Name)
	return migration
}

// applyStoreNoticesMigrationTwice runs 000088, forgets it ran and runs it again.
func applyStoreNoticesMigrationTwice(t *testing.T, db *gorm.DB) {
	t.Helper()
	migration := storeNoticesMigrationFor(t, "sqlite")
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
	require.NoError(t, db.Where("version = ?", migration.Version).Delete(&SchemaMigration{}).Error)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
}

func requireStoreNoticesSchema(t *testing.T, db *gorm.DB) {
	t.Helper()
	require.False(t, db.Migrator().HasTable("shop_announcements"))
	notice := models.StoreNotice{AppID: "line-1", Enabled: true, Content: "<p>售后</p>", ContactMode: models.StoreNoticeContactLink}
	require.NoError(t, db.Create(&notice).Error)
	var got models.StoreNotice
	require.NoError(t, db.First(&got, "app_id = ?", "line-1").Error)
	require.Equal(t, "<p>售后</p>", got.Content)
	require.Error(t, db.Create(&models.StoreNotice{AppID: "line-1"}).Error, "one notice per line")
}

func TestStoreNoticesMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migration := storeNoticesMigrationFor(t, driver)
			require.Contains(t, migration.SQL, "DROP TABLE IF EXISTS shop_announcements;")
			require.Contains(t, migration.SQL, "CREATE TABLE IF NOT EXISTS store_notices (")
			require.Contains(t, migration.SQL, "contact_value VARCHAR(500) NOT NULL DEFAULT ''")
		})
	}
}

// An existing database has the old announcement table and no store notices.
func TestStoreNoticesMigrationUpgradesAnExistingDatabase(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	for _, statement := range []string{
		"CREATE TABLE shop_announcements (app_id TEXT PRIMARY KEY, content TEXT)",
		"INSERT INTO shop_announcements (app_id, content) VALUES ('line-old', '<p>旧公告</p>')",
	} {
		require.NoError(t, db.Exec(statement).Error)
	}

	applyStoreNoticesMigrationTwice(t, db)

	requireStoreNoticesSchema(t, db)
}

// A new install has the store notices from AutoMigrate and never had the old table.
func TestStoreNoticesMigrationIsANoOpOnANewDatabase(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(append(databaseSchemaModels(), &SchemaMigration{})...))

	applyStoreNoticesMigrationTwice(t, db)

	requireStoreNoticesSchema(t, db)
}
