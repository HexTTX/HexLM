package core

import (
	"strings"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

// The tables 000051-000053 create, in migration order.
var ownerSettingsMigrations = []struct {
	version int64
	name    string
	tables  []string
}{
	{51, "line_policy_tables", []string{"signup_policies", "store_policies", "level_policies", "edition_bases", "editions"}},
	{52, "oauth_apps", []string{"oauth_apps"}},
	{53, "sender_configs", []string{"sender_configs"}},
}

var ownerSettingsModels = []any{
	&models.SignupPolicy{}, &models.StorePolicy{}, &models.LevelPolicy{}, &models.EditionBase{}, &models.Edition{},
	&models.OAuthApp{}, &models.SenderConfig{},
}

func ownerSettingsMigrationsFor(t *testing.T, driver string) []VersionedMigration {
	t.Helper()
	migrations, err := LoadVersionedMigrations(driver)
	require.NoError(t, err)
	require.Len(t, migrations, expectedMigrationCount)
	return migrations[50:53]
}

func TestOwnerSettingsMigrationsAreDefinedForAllDrivers(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			for i, migration := range ownerSettingsMigrationsFor(t, driver) {
				want := ownerSettingsMigrations[i]
				require.EqualValues(t, want.version, migration.Version)
				require.Equal(t, want.name, migration.Name)
				for _, table := range want.tables {
					require.Contains(t, migration.SQL, "CREATE TABLE IF NOT EXISTS "+table+" (")
				}
			}
			all := ownerSettingsMigrationsFor(t, driver)
			for _, index := range []string{"idx_editions_app_code", "idx_editions_app_rank", "idx_oauth_apps_owner_issuer", "idx_sender_configs_owner_channel"} {
				found := false
				for _, migration := range all {
					if driver == "mysql" {
						// MySQL has no CREATE INDEX IF NOT EXISTS, so the index sits inside CREATE TABLE.
						found = found || strings.Contains(migration.SQL, "INDEX "+index+" (")
					} else {
						found = found || strings.Contains(migration.SQL, "INDEX IF NOT EXISTS "+index+" ON ")
					}
				}
				require.True(t, found, index)
			}
		})
	}
}

func TestOwnerSettingsMigrationsCreateTablesTheModelsCanUse(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	for _, migration := range ownerSettingsMigrationsFor(t, "sqlite") {
		require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
	}
	// A later AutoMigrate on the migrated tables must not fail.
	require.NoError(t, db.AutoMigrate(ownerSettingsModels...))

	now := time.Now()
	require.NoError(t, db.Create(&models.SignupPolicy{AppID: "line-1", CreatedAt: now, UpdatedAt: now}).Error)
	var signup models.SignupPolicy
	require.NoError(t, db.Take(&signup, "app_id = ?", "line-1").Error)
	require.Equal(t, "wechat,qq", signup.ScanIssuers)

	edition := models.Edition{EditionID: "ed-1", AppID: "line-1", Rank: 1, Code: "pro", Name: "专业版", Kind: "sale", FeatCodes: ""}
	require.NoError(t, db.Create(&edition).Error)
	duplicate := edition
	duplicate.EditionID, duplicate.Rank = "ed-2", 2
	require.Error(t, db.Create(&duplicate).Error, "code is unique within a line")

	app := models.OAuthApp{ID: "oa-1", UserID: "owner", Issuer: "wechat", AppID: "wx1", AppSecret: "sealed", Enabled: false}
	require.NoError(t, db.Create(&app).Error)
	var stored models.OAuthApp
	require.NoError(t, db.Take(&stored, "id = ?", "oa-1").Error)
	require.False(t, stored.Enabled)
	app.ID = "oa-2"
	require.Error(t, db.Create(&app).Error, "one app per owner and issuer")

	require.NoError(t, db.Create(&models.SenderConfig{
		ID: "sc-1", UserID: "owner", Channel: "email", Provider: "smtp", Name: "主邮箱", AccessKey: "", Secret: "sealed", Enabled: true,
	}).Error)
	require.True(t, db.Migrator().HasIndex(&models.SenderConfig{}, "idx_sender_configs_owner_channel"))
}

func TestOwnerSettingsMigrationsAreNoOpsAfterAutoMigrate(t *testing.T) {
	db := setupVersionedMigrationTestDB(t)
	require.NoError(t, db.AutoMigrate(&SchemaMigration{}))
	require.NoError(t, db.AutoMigrate(ownerSettingsModels...))
	require.NoError(t, db.Create(&models.StorePolicy{AppID: "line-1", RefundWindowHours: 48}).Error)

	for _, migration := range ownerSettingsMigrationsFor(t, "sqlite") {
		require.NoError(t, applySQLiteVersionedMigrationForTest(db, migration))
	}
	var store models.StorePolicy
	require.NoError(t, db.Take(&store, "app_id = ?", "line-1").Error)
	require.Equal(t, 48, store.RefundWindowHours)

	var applied int64
	require.NoError(t, db.Model(&SchemaMigration{}).Where("version BETWEEN ? AND ?", 51, 53).Count(&applied).Error)
	require.EqualValues(t, 3, applied)
}
