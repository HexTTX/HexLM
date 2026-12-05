/******************************************************************************
 *  File: database/core/database_test.go
 *  Description: Unit tests for database module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-30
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
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"

	"github.com/glebarez/sqlite"
	mysqldriver "github.com/go-sql-driver/mysql"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

type slowQueryAlertCapture struct {
	mu       sync.Mutex
	payloads []alert.Payload
}

func (c *slowQueryAlertCapture) Send(payload alert.Payload) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.payloads = append(c.payloads, payload)
	return nil
}

func (c *slowQueryAlertCapture) waitFor(t *testing.T, want int) []alert.Payload {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		c.mu.Lock()
		got := len(c.payloads)
		payloads := append([]alert.Payload(nil), c.payloads...)
		c.mu.Unlock()
		if got >= want {
			return payloads
		}
		time.Sleep(2 * time.Millisecond)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]alert.Payload(nil), c.payloads...)
}

func setupSlowQueryAlertCapture(t *testing.T) *slowQueryAlertCapture {
	t.Helper()
	oldLogger := kit.Logger
	kit.Logger = zap.NewNop()
	capture := &slowQueryAlertCapture{}
	restore := alert.SetSenderForTest(capture)
	t.Cleanup(func() {
		restore()
		alert.ResetForTest()
		kit.Logger = oldLogger
	})
	return capture
}

func TestOpenDatabaseWithConfigRecognizesPostgres(t *testing.T) {
	_, err := OpenDatabaseWithConfig(config.DatabaseConfig{
		Type:     "postgres",
		Host:     "127.0.0.1",
		Port:     1,
		Username: "hexlm",
		Password: "secret",
		Name:     "hexlm",
	})
	require.Error(t, err)
	require.NotContains(t, err.Error(), "unsupported database type")
}

func TestOpenDatabaseWithConfigNormalizesDatabaseType(t *testing.T) {
	_, err := OpenDatabaseWithConfig(config.DatabaseConfig{
		Type:     " POSTGRESQL ",
		Host:     "127.0.0.1",
		Port:     1,
		Username: "hexlm",
		Name:     "hexlm",
	})
	require.Error(t, err)
	require.NotContains(t, err.Error(), "unsupported database type")
}

func TestResolveDatabaseConfigAutoRejectsUnreachableServerCandidates(t *testing.T) {
	cfg := config.DatabaseConfig{
		Type:     "auto",
		Host:     "127.0.0.1",
		Port:     1,
		Username: "hexlm",
		Name:     "hexlm",
		Path:     filepath.Join(t.TempDir(), "auto.db"),
	}

	_, err := ResolveDatabaseConfig(cfg)
	require.Error(t, err)
	require.Contains(t, err.Error(), "auto database detection")
	require.NoFileExists(t, cfg.Path)
}

func TestOpenDatabaseWithConfigAutoRejectsUnreachableServerCandidates(t *testing.T) {
	_, err := OpenDatabaseWithConfig(config.DatabaseConfig{
		Type:     "auto",
		Host:     "127.0.0.1",
		Port:     1,
		Username: "hexlm",
		Name:     "hexlm",
		Path:     filepath.Join(t.TempDir(), "auto-open.db"),
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "auto database detection")
}

func TestDetectInstallStatusRecognizesPostgresConfig(t *testing.T) {
	oldConfigData := config.ConfigData
	oldConfigPath := config.ConfigPath
	oldConfigExists := config.ConfigFileExists
	oldInstalled := IsRuntimeInstalled()
	t.Cleanup(func() {
		config.ConfigData = oldConfigData
		config.ConfigPath = oldConfigPath
		config.ConfigFileExists = oldConfigExists
		SetRuntimeInstalled(oldInstalled)
	})

	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database = config.DatabaseConfig{
		Type:     "postgresql",
		Host:     "127.0.0.1",
		Port:     1,
		Username: "hexlm",
		Name:     "hexlm",
	}
	config.ConfigPath = filepath.Join(t.TempDir(), "config.yaml")
	config.ConfigFileExists = true
	SetRuntimeInstalled(false)

	installed, reason := DetectInstallStatus()
	require.False(t, installed)
	require.NotEqual(t, "数据库类型不受支持", reason)
}

func TestInstallPendingMarkerForcesRecoveryStatus(t *testing.T) {
	oldConfigData := config.ConfigData
	oldConfigPath := config.ConfigPath
	oldConfigExists := config.ConfigFileExists
	oldInstalled := IsRuntimeInstalled()
	t.Cleanup(func() {
		_ = ClearInstallPending()
		config.ConfigData = oldConfigData
		config.ConfigPath = oldConfigPath
		config.ConfigFileExists = oldConfigExists
		SetRuntimeInstalled(oldInstalled)
	})

	config.ConfigData = config.DefaultConfig()
	config.ConfigPath = filepath.Join(t.TempDir(), "config.yaml")
	config.ConfigFileExists = false
	SetRuntimeInstalled(false)
	require.NoError(t, CreateInstallPending())

	installed, reason := DetectInstallStatus()
	require.False(t, installed)
	require.Contains(t, reason, "安装未完成")
	require.True(t, HasInstallPending())
	require.NoError(t, ClearInstallPending())
	require.False(t, HasInstallPending())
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
	defer func() { _ = sqlDB.Close() }()

	require.NoError(t, sqlDB.Ping())
	require.FileExists(t, filepath.Join(dir, "data", "open-test.db"))
}

func TestTestDatabaseConnectionPingsSQLite(t *testing.T) {
	err := TestDatabaseConnection(config.DatabaseConfig{Type: "sqlite", Path: filepath.Join(t.TempDir(), "ping.db")})
	require.NoError(t, err)
}

func TestConfigureDatabasePoolUsesSQLiteDefaults(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	defer func() { _ = sqlDB.Close() }()

	configureDatabasePool(sqlDB, config.DatabaseConfig{Type: "sqlite", MaxIdleConns: 10, MaxOpenConns: 50})

	stats := sqlDB.Stats()
	require.Equal(t, 1, stats.MaxOpenConnections)
}

func TestDatabasePoolSettingsUsesServerProfileWhenUnset(t *testing.T) {
	settings := databasePoolSettings(config.DatabaseConfig{Type: "mysql"})

	require.Equal(t, 10, settings.maxIdleConns)
	require.Equal(t, 25, settings.maxOpenConns)
	require.Equal(t, 30*time.Minute, settings.connMaxLifetime)
	require.Equal(t, 5*time.Minute, settings.connMaxIdleTime)
}

func TestServerDatabasePoolProfileUsesSharedDefaults(t *testing.T) {
	settings := serverDatabasePoolProfile()

	require.Equal(t, 10, settings.maxIdleConns)
	require.Equal(t, 25, settings.maxOpenConns)
	require.Equal(t, 30*time.Minute, settings.connMaxLifetime)
	require.Equal(t, 5*time.Minute, settings.connMaxIdleTime)
}

func TestDatabasePoolSettingsUsesServerProfileFromDefaultConfig(t *testing.T) {
	dbCfg := config.DefaultConfig().Database
	dbCfg.Type = "mysql"

	settings := databasePoolSettings(dbCfg)
	require.Equal(t, 10, settings.maxIdleConns)
	require.Equal(t, 25, settings.maxOpenConns)
	require.Equal(t, 30*time.Minute, settings.connMaxLifetime)
	require.Equal(t, 5*time.Minute, settings.connMaxIdleTime)
}

func TestDatabasePoolSettingsKeepsExplicitServerValues(t *testing.T) {
	settings := databasePoolSettings(config.DatabaseConfig{
		Type:            "mysql",
		MaxIdleConns:    16,
		MaxOpenConns:    64,
		ConnMaxLifetime: 7200,
		ConnMaxIdleTime: 600,
	})

	require.Equal(t, 16, settings.maxIdleConns)
	require.Equal(t, 64, settings.maxOpenConns)
	require.Equal(t, 2*time.Hour, settings.connMaxLifetime)
	require.Equal(t, 10*time.Minute, settings.connMaxIdleTime)
}

func TestDatabasePoolSettingsUsesPostgresServerProfile(t *testing.T) {
	settings := databasePoolSettings(config.DatabaseConfig{Type: "postgres"})

	require.Equal(t, 25, settings.maxOpenConns)
	require.Equal(t, 30*time.Minute, settings.connMaxLifetime)

	_, err := OpenDatabaseWithConfig(config.DatabaseConfig{
		Type: "postgres",
		Host: "127.0.0.1",
		Port: 1,
		Name: "hexlm",
	})
	require.Error(t, err)
	require.NotContains(t, err.Error(), "unsupported database type")
}

func TestConfigureDatabasePoolAllowsSQLiteOverride(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	defer func() { _ = sqlDB.Close() }()

	configureDatabasePool(sqlDB, config.DatabaseConfig{Type: "sqlite", SQLiteMaxOpenConns: 2})

	stats := sqlDB.Stats()
	require.Equal(t, 2, stats.MaxOpenConnections)
}

func TestConfigureDatabaseRuntimeAppliesSQLiteSettings(t *testing.T) {
	previousLockConflicts := atomic.SwapInt64(&sqliteLockConflictCount, 0)
	t.Cleanup(func() { atomic.StoreInt64(&sqliteLockConflictCount, previousLockConflicts) })

	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "runtime.db")), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	defer closeDatabase(db)

	require.NoError(t, configureDatabaseRuntime(db, config.DatabaseConfig{
		Type:                "sqlite",
		SQLiteMaxOpenConns:  1,
		SQLiteJournalMode:   "WAL",
		SQLiteBusyTimeoutMS: 3000,
		SQLiteCacheSize:     -20000,
	}))

	require.Equal(t, 1, sqlDB.Stats().MaxOpenConnections)
	var busyTimeout int
	require.NoError(t, db.Raw("PRAGMA busy_timeout").Scan(&busyTimeout).Error)
	require.Equal(t, 3000, busyTimeout)
	var synchronous int
	require.NoError(t, db.Raw("PRAGMA synchronous").Scan(&synchronous).Error)
	require.Equal(t, 1, synchronous)
	require.NoError(t, MaintainSQLiteStorage(db, 64))

	queryCallback := db.Callback().Query().Get("runtime_stats:sqlite_lock_query")
	require.NotNil(t, queryCallback)
	queryCallback(&gorm.DB{Error: errors.New("database is locked")})
	require.Equal(t, int64(1), atomic.LoadInt64(&sqliteLockConflictCount))
	require.NotNil(t, db.Callback().Create().Get("runtime_stats:sqlite_lock_create"))
	require.NotNil(t, db.Callback().Update().Get("runtime_stats:sqlite_lock_update"))
	require.NotNil(t, db.Callback().Delete().Get("runtime_stats:sqlite_lock_delete"))
	require.NotNil(t, db.Callback().Row().Get("runtime_stats:sqlite_lock_row"))
	require.NotNil(t, db.Callback().Raw().Get("runtime_stats:sqlite_lock_raw"))
}

func TestConfigureDatabaseObservabilityInitializesSlowQueryMonitor(t *testing.T) {
	oldConfigData := config.ConfigData
	oldMonitor := slowQueryMonitor
	t.Cleanup(func() {
		config.ConfigData = oldConfigData
		slowQueryMonitor = oldMonitor
	})

	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.SlowQueryThreshold = 0
	config.ConfigData.Database.SlowQueryAlert = 100
	config.ConfigData.Database.SlowQueryWindow = 60

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	defer func() { _ = sqlDB.Close() }()

	require.NoError(t, configureDatabaseObservability(db))

	require.NotNil(t, slowQueryMonitor)
	require.Equal(t, int64(100), slowQueryMonitor.alertThreshold)
	require.Equal(t, time.Minute, slowQueryMonitor.windowDuration)
	require.NotNil(t, db.Callback().Query().Get("slow_query:start"))
	require.NotNil(t, db.Callback().Query().Get("slow_query:end"))
}

func TestRegisterSlowQueryCallbacksRegistersBothCallbacks(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	defer func() { _ = sqlDB.Close() }()

	require.NoError(t, registerSlowQueryCallbacks(db, time.Millisecond))
	require.NotNil(t, db.Callback().Query().Get("slow_query:start"))
	require.NotNil(t, db.Callback().Query().Get("slow_query:end"))
}

func TestSlowQueryEndCallbackCountsThresholdExceededQuery(t *testing.T) {
	oldMonitor := slowQueryMonitor
	t.Cleanup(func() { slowQueryMonitor = oldMonitor })
	setupSlowQueryAlertCapture(t)
	InitSlowQueryMonitor(100, time.Minute)

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	defer func() { _ = sqlDB.Close() }()

	require.NoError(t, registerSlowQueryCallbacks(db, 0))
	queryDB := db.InstanceSet("query_start_time", time.Now().Add(-time.Millisecond))
	queryDB.Statement.SQL.WriteString("SELECT 1")
	queryDB.Statement.RowsAffected = 1

	endCallback := db.Callback().Query().Get("slow_query:end")
	require.NotNil(t, endCallback)
	endCallback(queryDB)

	stats := GetSlowQueryStats()
	require.Equal(t, int64(1), stats["slow_queries"])
	require.Equal(t, int64(2), stats["total_queries"])
}

func TestApplySQLiteRuntimeSettingsAppliesPragmas(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "pragma.db")), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	defer func() { _ = sqlDB.Close() }()

	require.NoError(t, applySQLiteRuntimeSettings(db, config.DatabaseConfig{
		Type:                "sqlite",
		SQLiteJournalMode:   "WAL",
		SQLiteBusyTimeoutMS: 3000,
		SQLiteCacheSize:     -20000,
	}))

	var journalMode string
	require.NoError(t, db.Raw("PRAGMA journal_mode").Scan(&journalMode).Error)
	require.Equal(t, "wal", strings.ToLower(journalMode))

	var busyTimeout int
	require.NoError(t, db.Raw("PRAGMA busy_timeout").Scan(&busyTimeout).Error)
	require.Equal(t, 3000, busyTimeout)
	var synchronous int
	require.NoError(t, db.Raw("PRAGMA synchronous").Scan(&synchronous).Error)
	require.Equal(t, 1, synchronous)
	require.NoError(t, MaintainSQLiteStorage(db, 64))

	var cacheSize int
	require.NoError(t, db.Raw("PRAGMA cache_size").Scan(&cacheSize).Error)
	require.Equal(t, -20000, cacheSize)
}

func TestSQLiteDSNIncludesPerConnectionPragmas(t *testing.T) {
	dsn := sqliteDSN(config.DatabaseConfig{
		Type:                "sqlite",
		Path:                filepath.Join(t.TempDir(), "runtime.db"),
		SQLiteJournalMode:   "WAL",
		SQLiteBusyTimeoutMS: 3000,
		SQLiteCacheSize:     -20000,
	})

	require.Contains(t, dsn, "_pragma=busy_timeout")
	require.Contains(t, dsn, "_pragma=cache_size")
	require.Contains(t, dsn, "_pragma=journal_mode")
}

func TestMySQLDSNPreservesSpecialConfigurationValues(t *testing.T) {
	cfg := config.DatabaseConfig{
		Type:     "mysql",
		Host:     "2001:db8::1",
		Port:     3306,
		Username: "admin-user",
		Password: "p@ss:/?word",
		Name:     "tenant/database?archive",
		Charset:  "utf8mb4",
	}

	parsed, err := mysqldriver.ParseDSN(mysqlDSN(cfg))
	require.NoError(t, err)
	require.Equal(t, cfg.Username, parsed.User)
	require.Equal(t, cfg.Password, parsed.Passwd)
	require.Equal(t, "[2001:db8::1]:3306", parsed.Addr)
	require.Equal(t, cfg.Name, parsed.DBName)
	require.Equal(t, cfg.Charset, parsed.Params["charset"])
	require.True(t, parsed.ParseTime)
	require.Equal(t, time.Local, parsed.Loc)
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

func TestSlowQueryMonitorSendsAlertWhenThresholdReached(t *testing.T) {
	capture := setupSlowQueryAlertCapture(t)
	InitSlowQueryMonitor(2, time.Minute)

	slowQueryMonitor.RecordSlowQuery()
	slowQueryMonitor.RecordSlowQuery()

	payloads := capture.waitFor(t, 1)
	require.Len(t, payloads, 1)
	require.Equal(t, alert.LevelWarning, payloads[0].Level)
	require.Equal(t, "数据库慢查询超过阈值", payloads[0].Title)
	require.Contains(t, payloads[0].Message, "检测到 2 条慢查询")
	require.Contains(t, payloads[0].Fields, alert.Field{Key: "slow_queries", Value: "2"})
	require.Contains(t, payloads[0].Fields, alert.Field{Key: "threshold", Value: "2"})
	require.Contains(t, payloads[0].Fields, alert.Field{Key: "slow_rate", Value: "100.00"})
}

func TestSlowQueryMonitorPreservesConcurrentIncrementsDuringReset(t *testing.T) {
	setupSlowQueryAlertCapture(t)
	InitSlowQueryMonitor(2, time.Minute)

	hookCalled := false
	slowQueryBeforeResetHook = func() {
		if hookCalled {
			return
		}
		hookCalled = true
		atomic.AddInt64(&slowQueryMonitor.slowQueries, 1)
		atomic.AddInt64(&slowQueryMonitor.totalQueries, 1)
	}
	t.Cleanup(func() {
		slowQueryBeforeResetHook = nil
	})

	slowQueryMonitor.RecordSlowQuery()
	slowQueryMonitor.RecordSlowQuery()

	stats := GetSlowQueryStats()
	require.True(t, hookCalled)
	require.Equal(t, int64(1), stats["slow_queries"])
	require.Equal(t, int64(1), stats["total_queries"])
}
