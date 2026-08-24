package core

import (
	"path/filepath"
	"testing"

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
	require.Nil(t, DB)
}
