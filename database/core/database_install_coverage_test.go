/******************************************************************************
 *  File: database/core/database_install_coverage_test.go
 *  Description: Supplementary coverage tests for database_install
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-24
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
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestInitDatabaseForInstallRejectsNilConfig(t *testing.T) {
	err := InitDatabaseForInstall(nil)
	require.EqualError(t, err, "staged configuration is nil")
}

func TestInitDatabaseForInstallUsesStagedConfigWithoutPublishingIt(t *testing.T) {
	dir := t.TempDir()
	previousDB := DB
	previousConfig := config.ConfigData
	previousConfigPath := config.ConfigPath
	previousConfigExists := config.ConfigFileExists
	previousInstalled := IsRuntimeInstalled()
	previousMonitor := slowQueryMonitor
	t.Cleanup(func() {
		CloseDatabase()
		DB = previousDB
		config.ConfigData = previousConfig
		config.ConfigPath = previousConfigPath
		config.ConfigFileExists = previousConfigExists
		SetRuntimeInstalled(previousInstalled)
		slowQueryMonitor = previousMonitor
	})

	published := config.DefaultConfig()
	config.ConfigData = published
	config.ConfigPath = filepath.Join(dir, "published.yaml")
	config.ConfigFileExists = true
	SetRuntimeInstalled(false)

	staged := config.DefaultConfig()
	staged.Database.Path = filepath.Join(dir, "staged-install.db")
	staged.Database.AutoSeed = false

	require.NoError(t, InitDatabaseForInstall(staged))
	require.Same(t, published, config.ConfigData)
	require.NotNil(t, DB)
	require.True(t, DB.Migrator().HasTable(&models.User{}))

	sqlDB, err := DB.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Ping())
}

func TestInitDatabaseForInstallFailureRestoresConfigAndClosesConnection(t *testing.T) {
	previousDB := DB
	previousConfig := config.ConfigData
	t.Cleanup(func() {
		CloseDatabase()
		DB = previousDB
		config.ConfigData = previousConfig
	})

	activeDB, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	DB = activeDB

	published := config.DefaultConfig()
	config.ConfigData = published
	staged := config.DefaultConfig()
	staged.Database.Type = "unsupported"

	err = InitDatabaseForInstall(staged)
	require.Error(t, err)
	require.Same(t, published, config.ConfigData)
	require.Same(t, activeDB, DB)
	activeSQLDB, err := activeDB.DB()
	require.NoError(t, err)
	require.NoError(t, activeSQLDB.Ping())
}

func TestInitDatabaseFailureKeepsPublishedConnectionAndClosesStagedHandle(t *testing.T) {
	testDir := t.TempDir()
	previousDB := DB
	previousConfig := config.ConfigData
	previousConfigPath := config.ConfigPath
	previousConfigExists := config.ConfigFileExists
	previousInstalled := IsRuntimeInstalled()
	previousMonitor := slowQueryMonitor
	previousInitializer := initializeDatabaseSchema
	t.Cleanup(func() {
		initializeDatabaseSchema = previousInitializer
		CloseDatabase()
		DB = previousDB
		config.ConfigData = previousConfig
		config.ConfigPath = previousConfigPath
		config.ConfigFileExists = previousConfigExists
		SetRuntimeInstalled(previousInstalled)
		slowQueryMonitor = previousMonitor
	})

	activeDB, err := gorm.Open(sqlite.Open("file:"+t.Name()+"-active?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	activeSQLDB, err := activeDB.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = activeSQLDB.Close() })
	DB = activeDB

	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.Path = filepath.Join(testDir, "staged.db")
	config.ConfigData.Database.AutoSeed = false
	config.ConfigPath = filepath.Join(testDir, "config.yaml")
	config.ConfigFileExists = true
	SetRuntimeInstalled(false)
	publishedMonitor := newSlowQueryMonitor(17, time.Minute)
	slowQueryMonitor = publishedMonitor

	var stagedSQLDB *sql.DB
	initializeDatabaseSchema = func(db *gorm.DB, driver string) error {
		var dbErr error
		stagedSQLDB, dbErr = db.DB()
		require.NoError(t, dbErr)
		return errors.New("injected schema failure")
	}

	err = InitDatabase()
	require.ErrorContains(t, err, "injected schema failure")
	require.Same(t, activeDB, DB)
	require.Same(t, publishedMonitor, slowQueryMonitor)
	require.NoError(t, activeSQLDB.Ping())
	require.NotNil(t, stagedSQLDB)
	require.Error(t, stagedSQLDB.Ping())

	initializeDatabaseSchema = previousInitializer
	require.NoError(t, InitDatabase())
	require.NotSame(t, activeDB, DB)
	require.NotSame(t, publishedMonitor, slowQueryMonitor)
	require.NoError(t, activeSQLDB.Ping())
	require.True(t, DB.Migrator().HasTable(&models.User{}))
}
