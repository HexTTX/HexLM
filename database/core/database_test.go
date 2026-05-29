package core

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestOpenDatabaseWithConfigRejectsUnsupportedType(t *testing.T) {
	_, err := OpenDatabaseWithConfig(config.DatabaseConfig{Type: "postgres"})
	require.Error(t, err)
	require.Contains(t, err.Error(), "unsupported database type")
}

func TestOpenDatabaseWithConfigOpensSQLiteRelativeToConfigDir(t *testing.T) {
	oldConfigData := config.ConfigData
	oldConfigPath := config.ConfigPath
	t.Cleanup(func() {
		config.ConfigData = oldConfigData
		config.ConfigPath = oldConfigPath
	})

	dir := t.TempDir()
	config.ConfigData = config.DefaultConfig()
	config.ConfigPath = filepath.Join(dir, "config.yaml")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "data"), 0755))

	db, err := OpenDatabaseWithConfig(config.DatabaseConfig{Type: "sqlite", Path: filepath.Join("data", "open-test.db")})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	defer sqlDB.Close()

	require.NoError(t, sqlDB.Ping())
	require.FileExists(t, filepath.Join(dir, "data", "open-test.db"))
}

func TestTestDatabaseConnectionPingsSQLite(t *testing.T) {
	err := TestDatabaseConnection(config.DatabaseConfig{Type: "sqlite", Path: filepath.Join(t.TempDir(), "ping.db")})
	require.NoError(t, err)
}

func TestHasAdminUserAndCreateAdminUser(t *testing.T) {
	oldDB := DB
	t.Cleanup(func() { DB = oldDB })

	exists, err := HasAdminUser()
	require.NoError(t, err)
	require.False(t, exists)

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.User{}))
	DB = db
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})

	exists, err = HasAdminUser()
	require.NoError(t, err)
	require.False(t, exists)

	require.NoError(t, CreateAdminUser("admin", "Password123", "admin@example.com"))
	exists, err = HasAdminUser()
	require.NoError(t, err)
	require.True(t, exists)

	var admin models.User
	require.NoError(t, db.Where("username = ?", "admin").First(&admin).Error)
	require.NotEqual(t, "Password123", admin.PasswordHash)
	require.Equal(t, "super_admin", admin.Role)
}

func TestSlowQueryMonitorStats(t *testing.T) {
	InitSlowQueryMonitor(2, time.Minute)
	require.NotNil(t, slowQueryMonitor)

	slowQueryMonitor.RecordQuery()
	slowQueryMonitor.RecordSlowQuery()

	stats := GetSlowQueryStats()
	require.Equal(t, true, stats["enabled"])
	require.Equal(t, int64(2), stats["total_queries"])
	require.Equal(t, int64(1), stats["slow_queries"])
	require.Equal(t, float64(50), stats["slow_rate"])
	require.Equal(t, int64(2), stats["alert_threshold"])
}
