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

func TestInitDatabaseBlocksProductionAutoMigrateBeforeRunningDDL(t *testing.T) {
	dir := t.TempDir()
	previousDB := DB
	previousConfig := config.ConfigData
	previousConfigPath := config.ConfigPath
	previousInstalled := IsRuntimeInstalled()
	previousInitializer := initializeDatabaseSchema
	t.Cleanup(func() {
		initializeDatabaseSchema = previousInitializer
		CloseDatabase()
		DB = previousDB
		config.ConfigData = previousConfig
		config.ConfigPath = previousConfigPath
		SetRuntimeInstalled(previousInstalled)
	})

	schemaCalled := false
	initializeDatabaseSchema = func(db *gorm.DB, driver string) error {
		schemaCalled = true
		return InitializeDatabaseSchema(db, driver)
	}

	cfg := config.DefaultConfig()
	cfg.App.Environment = "production"
	cfg.Database.Type = "sqlite"
	cfg.Database.Path = filepath.Join(dir, "prod.db")
	cfg.Database.AutoMigrate = true
	config.ConfigData = cfg
	config.ConfigPath = filepath.Join(dir, "config.yaml")
	SetRuntimeInstalled(true)

	err := InitDatabase()
	require.Error(t, err)
	require.Contains(t, err.Error(), "production auto_migrate is disabled")
	require.False(t, schemaCalled, "production gate must block before AutoMigrate executes")

	// Development mode still permits startup AutoMigrate when explicitly enabled.
	cfg.App.Environment = "development"
	require.NoError(t, InitDatabase())
	require.True(t, schemaCalled)
	CloseDatabase()

	// Production mode with explicit preflight bypass and reason allows emergency override.
	schemaCalled = false
	cfg.App.Environment = "production"
	cfg.Preflight.Bypass = true
	cfg.Preflight.BypassReason = "emergency schema recovery"
	require.NoError(t, InitDatabase())
	require.True(t, schemaCalled)
}

func TestRecordAutoMigratedSchemaVersionEstablishesMigrationBaseline(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)

	require.NoError(t, db.AutoMigrate(
		&models.Purchase{},
		&models.RedeemCode{},
		&models.AlertDelivery{},
		&models.App{},
		&models.AppFileCleanupTask{},
		&models.DataHostObject{},
	))

	require.NoError(t, recordAutoMigratedSchemaVersion(db, "sqlite"))
	require.NoError(t, CheckVersionedMigrationStatus(db, "sqlite"))
}

func TestInitializeDatabaseSchemaMakesEmptySQLiteReadyForProductionStartup(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)

	require.NoError(t, InitializeDatabaseSchema(db, "sqlite"))
	require.True(t, db.Migrator().HasTable(&models.User{}))
	require.True(t, db.Migrator().HasColumn(&models.Purchase{}, "display_code"))
	// Replaying the old commerce migrations on a new install must not leave their tables behind.
	for _, table := range []string{"products", "orders", "supply_orders", "refunds", "promotions", "shop_order_accesses"} {
		require.False(t, db.Migrator().HasTable(table), table)
	}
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
