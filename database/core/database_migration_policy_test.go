/******************************************************************************
 *  File: database/core/database_migration_policy_test.go
 *  Description: Unit tests for database_migration_policy module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-14
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package core

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/models"

	"github.com/glebarez/sqlite"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestShouldAutoMigrateAllowsInitialInstallButRespectsInstalledConfig(t *testing.T) {
	previousConfig := config.ConfigData
	previousInstalled := IsRuntimeInstalled()
	t.Cleanup(func() {
		config.ConfigData = previousConfig
		SetRuntimeInstalled(previousInstalled)
	})

	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.AutoMigrate = false

	SetRuntimeInstalled(false)
	require.True(t, shouldAutoMigrate())

	SetRuntimeInstalled(true)
	require.False(t, shouldAutoMigrate())

	config.ConfigData.Database.AutoMigrate = true
	require.True(t, shouldAutoMigrate())
}

func TestRecordAutoMigratedSchemaVersionEstablishesMigrationBaseline(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)

	require.NoError(t, db.AutoMigrate(
		&models.Order{},
		&models.Refund{},
		&models.WebhookDelivery{},
		&models.App{},
		&models.AnnouncementTask{},
		&models.ClientConfigNonce{},
		&models.VerificationCode{},
		&models.AppFileCleanupTask{},
		&models.PromotionUsage{},
		&models.CloudStorage{},
		&models.CloudConfig{},
		&models.CloudConfigKeyReconciliationCase{},
	))

	require.NoError(t, recordAutoMigratedSchemaVersion(db, "sqlite"))
	require.NoError(t, CheckVersionedMigrationStatus(db, "sqlite"))
}

func TestInitializeDatabaseSchemaMakesEmptySQLiteReadyForProductionStartup(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)

	require.NoError(t, InitializeDatabaseSchema(db, "sqlite"))
	require.True(t, db.Migrator().HasTable(&models.User{}))
	require.True(t, db.Migrator().HasColumn(&models.Product{}, "card_usage_type"))
	require.True(t, db.Migrator().HasColumn(&models.Product{}, "unbind_quota"))
	require.True(t, db.Migrator().HasColumn(&models.Order{}, "card_usage_type"))
	require.True(t, db.Migrator().HasColumn(&models.Order{}, "unbind_quota"))
	require.True(t, db.Migrator().HasColumn(&models.SupplyOrder{}, "snapshot_status"))
	require.True(t, db.Migrator().HasColumn(&models.SupplyOrder{}, "snapshot_source"))
	require.NoError(t, requireVersionedMigrationStatus(db, "sqlite"))
}

func TestInitializeDatabaseSchemaEnforcesSchedulerLeaseExpiry(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, InitializeDatabaseSchema(db, "sqlite"))

	require.Error(t, db.Exec(
		"INSERT INTO scheduler_leases (task_name, owner_id, expires_at, updated_at) VALUES (?, ?, NULL, ?)",
		"invalid-task", "invalid-owner", time.Now().UTC(),
	).Error)
}

func TestInitializeDatabaseSchemaAppliesAppVersionUniquenessAfterLegacyDeduplication(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)

	modelsToMigrate := append(databaseSchemaModels(), &SchemaMigration{})
	require.NoError(t, db.AutoMigrate(modelsToMigrate...))
	require.False(t, db.Migrator().HasIndex(&models.AppVersion{}, "idx_app_versions_app_version"))

	now := time.Now().UTC().Truncate(time.Microsecond)
	require.NoError(t, db.Create([]models.AppVersion{
		{
			ID:          "version-legacy-old",
			AppID:       "app-version-legacy",
			UserID:      "owner-version-legacy",
			Version:     "1.0.0",
			VersionKey:  "version-key-legacy-old",
			DownloadURL: "https://example.invalid/legacy.zip",
			FileHash:    "legacy-hash",
			CreatedAt:   now.Add(-time.Hour),
			UpdatedAt:   now.Add(-time.Hour),
		},
		{
			ID:         "version-legacy-new",
			AppID:      "app-version-legacy",
			UserID:     "owner-version-legacy",
			Version:    "1.0.0",
			VersionKey: "version-key-legacy-new",
			CreatedAt:  now,
			UpdatedAt:  now,
		},
	}).Error)

	migrations, err := LoadVersionedMigrations("sqlite")
	require.NoError(t, err)
	for _, migration := range migrations[:38] {
		require.NoError(t, db.Create(&SchemaMigration{
			Version:   migration.Version,
			Name:      migration.Name,
			Checksum:  migration.Checksum,
			AppliedAt: now,
		}).Error)
	}

	require.NoError(t, InitializeDatabaseSchema(db, "sqlite"))

	var versions []models.AppVersion
	require.NoError(t, db.Where("app_id = ? AND version = ?", "app-version-legacy", "1.0.0").Find(&versions).Error)
	require.Len(t, versions, 1)
	require.Equal(t, "version-legacy-new", versions[0].ID)
	require.True(t, db.Migrator().HasIndex(&models.AppVersion{}, "idx_app_versions_app_version"))
	require.NoError(t, requireVersionedMigrationStatus(db, "sqlite"))

	err = db.Create(&models.AppVersion{
		ID:         "version-legacy-duplicate",
		AppID:      "app-version-legacy",
		UserID:     "owner-version-legacy",
		Version:    "1.0.0",
		VersionKey: "version-key-legacy-duplicate",
	}).Error
	require.Error(t, err)
}

func TestInitializeDatabaseSchemaSerializesConcurrentEmptySQLiteRunners(t *testing.T) {
	databasePath := filepath.Join(t.TempDir(), "empty-schema-initialization.db")
	first, err := gorm.Open(sqlite.Open(databasePath), &gorm.Config{})
	require.NoError(t, err)
	second, err := gorm.Open(sqlite.Open(databasePath), &gorm.Config{})
	require.NoError(t, err)

	for _, db := range []*gorm.DB{first, second} {
		sqlDB, dbErr := db.DB()
		require.NoError(t, dbErr)
		sqlDB.SetMaxOpenConns(1)
		t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })
		require.NoError(t, db.Exec("PRAGMA busy_timeout = 5000").Error)
	}

	start := make(chan struct{})
	errs := make(chan error, 2)
	var runners sync.WaitGroup
	for _, db := range []*gorm.DB{first, second} {
		runners.Add(1)
		go func(db *gorm.DB) {
			defer runners.Done()
			<-start
			errs <- InitializeDatabaseSchema(db, "sqlite")
		}(db)
	}
	close(start)
	runners.Wait()
	close(errs)

	for err := range errs {
		require.NoError(t, err)
	}
	require.NoError(t, CheckVersionedMigrationStatus(first, "sqlite"))
}

func TestInitializeDatabaseSchemaMakesEmptyServerReadyForProductionStartup(t *testing.T) {
	tests := []struct {
		name   string
		driver string
		dsnEnv string
		open   func(string) (*gorm.DB, error)
	}{
		{
			name:   "mysql",
			driver: "mysql",
			dsnEnv: "HEXLM_TEST_MYSQL_DSN",
			open: func(dsn string) (*gorm.DB, error) {
				return gorm.Open(mysql.Open(dsn), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
			},
		},
		{
			name:   "postgres",
			driver: "postgres",
			dsnEnv: "HEXLM_TEST_POSTGRES_DSN",
			open: func(dsn string) (*gorm.DB, error) {
				return gorm.Open(postgres.Open(dsn), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dsn := os.Getenv(test.dsnEnv)
			if dsn == "" {
				t.Skipf("set %s to run the server initialization integration test", test.dsnEnv)
			}
			db, err := test.open(dsn)
			require.NoError(t, err)
			sqlDB, err := db.DB()
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })

			require.NoError(t, InitializeDatabaseSchema(db, test.driver))
			require.True(t, db.Migrator().HasTable(&models.User{}))
			require.NoError(t, requireVersionedMigrationStatus(db, test.driver))
		})
	}
}
