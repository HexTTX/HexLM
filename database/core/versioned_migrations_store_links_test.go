package core

import (
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func storeLinksMigrationFor(t *testing.T, driver string) VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	migration := migrations[85]
	require.EqualValues(t, storeLinksMigrationVersion, migration.Version)
	require.Equal(t, "store_links", migration.Name)
	return migration
}

// applyStoreLinksMigrationTwice runs 000086, forgets it ran and runs it again.
func applyStoreLinksMigrationTwice(t *testing.T, db *gorm.DB) {
	t.Helper()
	migration := storeLinksMigrationFor(t, "sqlite")
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
	require.NoError(t, db.Where("version = ?", migration.Version).Delete(&SchemaMigration{}).Error)
	require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
}

func requireStoreLinksSchema(t *testing.T, db *gorm.DB) {
	t.Helper()
	migrator := db.Migrator()
	require.False(t, migrator.HasTable("shop_links"))
	require.False(t, migrator.HasColumn("apps", "shop_key"))
	require.False(t, migrator.HasColumn("apps", "legacy_shop_key"))
	require.True(t, migrator.HasIndex("store_links", "idx_store_links_active"))

	now := time.Date(2026, 10, 2, 12, 0, 0, 0, time.UTC)
	key := models.StoreLinkActiveKey("line-1", nil)
	link := func(id string, activeKey *string, status string) *models.StoreLink {
		return &models.StoreLink{StoreID: id, AppID: "line-1", Status: status, ActiveKey: activeKey, CreatedAt: now}
	}
	require.NoError(t, db.Create(link("stCurrent00000001", &key, models.StoreLinkActive)).Error)
	require.Error(t, db.Create(link("stCurrent00000002", &key, models.StoreLinkActive)).Error, "one current link per owner on a line")
	require.NoError(t, db.Create(link("stRetired00000001", nil, models.StoreLinkRetired)).Error)
	require.NoError(t, db.Create(link("stRetired00000002", nil, models.StoreLinkRetired)).Error, "retired links pile up")
}

func TestStoreLinksMigrationIsDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			migration := storeLinksMigrationFor(t, driver)
			require.Contains(t, migration.SQL, "DROP TABLE IF EXISTS shop_links;")
			require.Contains(t, migration.SQL, "ALTER TABLE apps DROP COLUMN shop_key;")
			require.Contains(t, migration.SQL, "ALTER TABLE apps DROP COLUMN legacy_shop_key;")
			require.Contains(t, migration.SQL, "CREATE TABLE IF NOT EXISTS store_links (")
			require.Contains(t, migration.SQL, "idx_store_links_active")
		})
	}
}

// An existing database has the shop keys on lines, with their unique indexes, and the old link table.
func TestStoreLinksMigrationUpgradesAnExistingDatabase(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	for _, statement := range []string{
		"CREATE TABLE apps (app_id TEXT PRIMARY KEY, name TEXT NOT NULL, shop_key TEXT, legacy_shop_key TEXT)",
		"CREATE UNIQUE INDEX idx_apps_shop_key ON apps(shop_key)",
		"CREATE UNIQUE INDEX idx_apps_legacy_shop_key ON apps(legacy_shop_key)",
		"CREATE TABLE shop_links (id TEXT PRIMARY KEY, app_id TEXT NOT NULL)",
		"INSERT INTO apps (app_id, name, shop_key, legacy_shop_key) VALUES ('line-kept', '绘图工坊', 'mora-8567', 'old-key')",
	} {
		require.NoError(t, db.Exec(statement).Error)
	}

	applyStoreLinksMigrationTwice(t, db)

	requireStoreLinksSchema(t, db)
	var name string
	require.NoError(t, db.Raw("SELECT name FROM apps WHERE app_id = 'line-kept'").Scan(&name).Error)
	require.Equal(t, "绘图工坊", name)
}

// A new install has the store links from AutoMigrate and never had the shop keys.
func TestStoreLinksMigrationIsANoOpOnANewDatabase(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(append(databaseSchemaModels(), &SchemaMigration{})...))

	applyStoreLinksMigrationTwice(t, db)

	requireStoreLinksSchema(t, db)
}
