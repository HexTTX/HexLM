/******************************************************************************
 *  File: database/core/backup_test.go
 *  Description: Unit tests for backup module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-06-15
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
	"fmt"
	"hexlm/config"
	"hexlm/internal/kit"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// setupTestConfigDir 设置隔离的配置目录，备份会写到其 data/backups 下。
// 同时注入 no-op logger，避免备份函数记日志时触发 nil panic。
func setupTestConfigDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()

	oldConfigData := config.ConfigData
	oldConfigPath := config.ConfigPath
	oldLogger := kit.Logger
	t.Cleanup(func() {
		config.ConfigData = oldConfigData
		config.ConfigPath = oldConfigPath
		kit.Logger = oldLogger
	})

	config.ConfigData = config.DefaultConfig()
	config.ConfigPath = filepath.Join(dir, "config.yaml")
	kit.Logger = zap.NewNop()
	return dir
}

// openSQLiteBackupSource 创建并保持打开的 SQLite 文件数据库，同时把它设为当前活动连接。
func openSQLiteBackupSource(t *testing.T, dir, filename string) (*gorm.DB, string) {
	t.Helper()
	dataDir := filepath.Join(dir, "data")
	require.NoError(t, os.MkdirAll(dataDir, 0755))
	dbPath := filepath.Join(dataDir, filename)
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, sqlDB.Close())
	})

	oldDB := DB
	DB = db
	t.Cleanup(func() {
		DB = oldDB
	})
	return db, dbPath
}

func TestBackupDatabaseBeforeMigration_CreatesBackupForSQLiteFile(t *testing.T) {
	dir := setupTestConfigDir(t)

	// 配置 SQLite 指向配置目录下的文件
	config.ConfigData.Database.Type = "sqlite"
	config.ConfigData.Database.Path = filepath.Join("data", "test.db")
	sourceDB, dbPath := openSQLiteBackupSource(t, dir, "test.db")
	require.NoError(t, sourceDB.Exec(`CREATE TABLE backup_records (id INTEGER PRIMARY KEY, value TEXT NOT NULL)`).Error)
	require.NoError(t, sourceDB.Exec(`INSERT INTO backup_records (value) VALUES (?)`, "snapshot-content").Error)

	BackupDatabaseBeforeMigration()

	backupDir := filepath.Join(dir, "data", "backups")
	entries, err := os.ReadDir(backupDir)
	require.NoError(t, err)

	var backups []os.DirEntry
	for _, e := range entries {
		if !e.IsDir() && len(e.Name()) >= len("pre-migration-") && e.Name()[:len("pre-migration-")] == "pre-migration-" {
			backups = append(backups, e)
		}
	}
	require.Len(t, backups, 1, "应创建一个 pre-migration 备份")

	// 备份应可独立打开并读取源库的已提交数据。
	backupPath := filepath.Join(backupDir, backups[0].Name())
	backupDB, err := gorm.Open(sqlite.Open(backupPath), &gorm.Config{})
	require.NoError(t, err)
	backupSQLDB, err := backupDB.DB()
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, backupSQLDB.Close())
	})
	var recordCount int64
	require.NoError(t, backupDB.Raw("SELECT COUNT(*) FROM backup_records WHERE value = ?", "snapshot-content").Scan(&recordCount).Error)
	require.Equal(t, int64(1), recordCount)

	// 源文件未被改动
	info, err := os.Stat(dbPath)
	require.NoError(t, err)
	require.Greater(t, info.Size(), int64(0))
}

func TestBackupDatabaseBeforeMigration_ResolvesRelativeSQLitePathFromConfigDir(t *testing.T) {
	dir := setupTestConfigDir(t)

	previousWD, err := os.Getwd()
	require.NoError(t, err)
	isolationWD := t.TempDir()
	require.NoError(t, os.Chdir(isolationWD))
	t.Cleanup(func() {
		require.NoError(t, os.Chdir(previousWD))
	})

	config.ConfigData.Database.Type = "sqlite"
	config.ConfigData.Database.Path = filepath.Join("data", "config-dir.db")
	sourceDB, dbPath := openSQLiteBackupSource(t, dir, "config-dir.db")
	require.NoError(t, sourceDB.Exec(`CREATE TABLE path_resolution_records (id INTEGER PRIMARY KEY, value TEXT NOT NULL)`).Error)
	require.NoError(t, sourceDB.Exec(`INSERT INTO path_resolution_records (value) VALUES (?)`, "config-directory").Error)

	dbCfg := config.GetDatabaseConfig()
	require.Equal(t, dbPath, dbCfg.Path)
	dsnPath, _, hasQuery := strings.Cut(sqliteDSN(dbCfg), "?")
	require.True(t, hasQuery)
	require.Equal(t, dbPath, dsnPath)
	require.NoFileExists(t, filepath.Join(isolationWD, "data", "config-dir.db"))

	BackupDatabaseBeforeMigration()

	entries, err := os.ReadDir(filepath.Join(dir, "data", "backups"))
	require.NoError(t, err)
	require.Len(t, entries, 1, "backup must use the database under the configuration directory")
}

func TestDAT001BackupDatabaseBeforeMigrationSnapshotsCommittedWALData(t *testing.T) {
	dir := setupTestConfigDir(t)
	dbPath := filepath.Join(dir, "data", "wal-backup.db")
	require.NoError(t, os.MkdirAll(filepath.Dir(dbPath), 0755))

	sourceDB, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
	require.NoError(t, err)
	sourceSQLDB, err := sourceDB.DB()
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, sourceSQLDB.Close())
	})

	require.NoError(t, sourceDB.Exec("PRAGMA journal_mode = WAL").Error)
	require.NoError(t, sourceDB.Exec("PRAGMA wal_autocheckpoint = 0").Error)
	require.NoError(t, sourceDB.Exec(`CREATE TABLE wal_snapshot_records (id INTEGER PRIMARY KEY, value TEXT NOT NULL)`).Error)
	require.NoError(t, sourceDB.Exec("PRAGMA wal_checkpoint(TRUNCATE)").Error)
	require.NoError(t, sourceDB.Exec(`INSERT INTO wal_snapshot_records (value) VALUES (?)`, "committed-in-wal").Error)

	walInfo, err := os.Stat(dbPath + "-wal")
	require.NoError(t, err)
	require.Greater(t, walInfo.Size(), int64(0), "committed write must remain in the WAL sidecar")

	oldDB := DB
	DB = sourceDB
	t.Cleanup(func() {
		DB = oldDB
	})
	config.ConfigData.Database.Type = "sqlite"
	config.ConfigData.Database.Path = filepath.Join("data", "wal-backup.db")

	BackupDatabaseBeforeMigration()

	backupDir := filepath.Join(dir, "data", "backups")
	entries, err := os.ReadDir(backupDir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	backupPath := filepath.Join(backupDir, entries[0].Name())

	backupDB, err := gorm.Open(sqlite.Open(backupPath), &gorm.Config{})
	require.NoError(t, err)
	backupSQLDB, err := backupDB.DB()
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, backupSQLDB.Close())
	})

	var recordCount int64
	require.NoError(t, backupDB.Raw("SELECT COUNT(*) FROM wal_snapshot_records WHERE value = ?", "committed-in-wal").Scan(&recordCount).Error)
	require.Equal(t, int64(1), recordCount, "an independently opened backup must include committed WAL data")
}

func TestDAT001SQLiteSnapshotFailureDoesNotPublishBackupArtifacts(t *testing.T) {
	dir := setupTestConfigDir(t)
	dbPath := filepath.Join(dir, "data", "snapshot-failure.db")
	require.NoError(t, os.MkdirAll(filepath.Dir(dbPath), 0755))

	sourceDB, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
	require.NoError(t, err)
	sourceSQLDB, err := sourceDB.DB()
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, sourceSQLDB.Close())
	})

	config.ConfigData.Database.Type = "sqlite"
	config.ConfigData.Database.Path = filepath.Join("data", "snapshot-failure.db")

	snapshotCalled := false
	backupSQLiteDatabaseBeforeMigration(sourceDB, func(_ *gorm.DB, tmpPath string) error {
		snapshotCalled = true
		require.NoError(t, os.WriteFile(tmpPath, []byte("partial snapshot"), 0600))
		return fmt.Errorf("forced snapshot failure")
	})
	require.True(t, snapshotCalled)

	backupDir := filepath.Join(dir, "data", "backups")
	entries, err := os.ReadDir(backupDir)
	if os.IsNotExist(err) {
		return
	}
	require.NoError(t, err)
	require.Empty(t, entries, "failed snapshots must leave neither final pre-migration backups nor temporary artifacts")
}

func TestDAT001SQLitePublishFailureDoesNotPublishBackupArtifacts(t *testing.T) {
	dir := setupTestConfigDir(t)
	sourceDB, _ := openSQLiteBackupSource(t, dir, "publish-failure.db")
	config.ConfigData.Database.Type = "sqlite"
	config.ConfigData.Database.Path = filepath.Join("data", "publish-failure.db")

	backupSQLiteDatabaseBeforeMigrationWithPublisher(
		sourceDB,
		func(_ *gorm.DB, tmpPath string) error {
			return os.WriteFile(tmpPath, []byte("complete snapshot"), 0600)
		},
		func(_, _ string) error {
			return fmt.Errorf("forced publish failure")
		},
	)

	backupDir := filepath.Join(dir, "data", "backups")
	entries, err := os.ReadDir(backupDir)
	require.NoError(t, err)
	require.Empty(t, entries, "failed publishes must leave neither final pre-migration backups nor temporary artifacts")
}

func TestDAT001TemporarySnapshotPathsAreUnique(t *testing.T) {
	dir := setupTestConfigDir(t)
	backupDir := filepath.Join(dir, "data", "backups")
	require.NoError(t, os.MkdirAll(backupDir, 0700))

	firstPath, err := newSQLiteSnapshotTempPath(backupDir)
	require.NoError(t, err)
	secondPath, err := newSQLiteSnapshotTempPath(backupDir)
	require.NoError(t, err)
	require.NotEqual(t, firstPath, secondPath)
	require.NoFileExists(t, firstPath)
	require.NoFileExists(t, secondPath)
}

func TestDAT001PublishSQLiteSnapshotDoesNotOverwriteExistingBackup(t *testing.T) {
	dir := setupTestConfigDir(t)
	backupDir := filepath.Join(dir, "data", "backups")
	require.NoError(t, os.MkdirAll(backupDir, 0700))

	tmpPath := filepath.Join(backupDir, ".snapshot.tmp")
	dstPath := filepath.Join(backupDir, "pre-migration-20260720-000000.db")
	require.NoError(t, os.WriteFile(tmpPath, []byte("new snapshot"), 0600))
	require.NoError(t, os.WriteFile(dstPath, []byte("existing recovery point"), 0600))

	require.Error(t, publishSQLiteSnapshot(tmpPath, dstPath))
	data, err := os.ReadFile(dstPath)
	require.NoError(t, err)
	require.Equal(t, "existing recovery point", string(data))
}

func TestBackupDatabaseBeforeMigration_SkipsMemoryDatabase(t *testing.T) {
	setupTestConfigDir(t)
	config.ConfigData.Database.Type = "sqlite"
	config.ConfigData.Database.Path = ":memory:"

	// 不应 panic，不应创建任何备份文件
	BackupDatabaseBeforeMigration()

	backupDir := resolveBackupDir()
	if entries, err := os.ReadDir(backupDir); err == nil {
		require.Equal(t, 0, len(entries), "内存库不应产生备份文件")
	}
}

func TestBackupDatabaseBeforeMigration_SkipsNonExistentFile(t *testing.T) {
	dir := setupTestConfigDir(t)
	config.ConfigData.Database.Type = "sqlite"
	config.ConfigData.Database.Path = filepath.Join("data", "never-existed.db")

	// 全新部署，源文件不存在，不应创建备份目录或文件
	BackupDatabaseBeforeMigration()

	backupDir := filepath.Join(dir, "data", "backups")
	_, err := os.Stat(backupDir)
	require.True(t, os.IsNotExist(err), "源文件不存在时不应创建备份目录")
}

func TestBackupDatabaseBeforeMigration_SkipsMySQL(t *testing.T) {
	setupTestConfigDir(t)
	config.ConfigData.Database.Type = "mysql"
	config.ConfigData.Database.Path = ""

	// MySQL 走外部备份策略，本函数只记日志不操作
	BackupDatabaseBeforeMigration()

	backupDir := resolveBackupDir()
	if entries, err := os.ReadDir(backupDir); err == nil {
		require.Equal(t, 0, len(entries), "MySQL 不应产生本地文件备份")
	}
}

func TestBackupDatabaseBeforeMigration_KeepsOnlyRecentBackups(t *testing.T) {
	dir := setupTestConfigDir(t)
	config.ConfigData.Database.Type = "sqlite"
	config.ConfigData.Database.Path = filepath.Join("data", "test.db")
	sourceDB, _ := openSQLiteBackupSource(t, dir, "test.db")
	require.NoError(t, sourceDB.Exec(`CREATE TABLE retention_records (id INTEGER PRIMARY KEY, value TEXT NOT NULL)`).Error)
	require.NoError(t, sourceDB.Exec(`INSERT INTO retention_records (value) VALUES (?)`, "latest-snapshot").Error)

	backupDir := filepath.Join(dir, "data", "backups")
	require.NoError(t, os.MkdirAll(backupDir, 0755))

	// 预置 preMigrationBackupKeep 个旧备份（通过修改 ModTime 模拟时间先后）
	base := time.Now().Add(-time.Hour)
	for i := 0; i < preMigrationBackupKeep; i++ {
		// 用不同名字避免重名，加序号
		p := filepath.Join(backupDir, fmt.Sprintf("pre-migration-2020010%d-000000.db", i))
		require.NoError(t, os.WriteFile(p, []byte("old"), 0644))
		require.NoError(t, os.Chtimes(p, base, base.Add(time.Duration(i)*time.Minute)))
	}

	BackupDatabaseBeforeMigration()

	// preMigrationBackupKeep 是总数上限：新增本次备份后，旧的会被清理，总数保持在上限
	entries, err := os.ReadDir(backupDir)
	require.NoError(t, err)
	count := 0
	for _, e := range entries {
		if !e.IsDir() && len(e.Name()) >= len("pre-migration-") && e.Name()[:len("pre-migration-")] == "pre-migration-" {
			count++
		}
	}
	require.Equal(t, preMigrationBackupKeep, count, "应保留最近 N 个（新增后清理最旧，总数保持上限）")

	// 本次新增的备份应被保留，被清理的应是时间最早的旧备份。
	var newestBackupPath string
	var newestBackupModTime time.Time
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if len(e.Name()) < len("pre-migration-") || e.Name()[:len("pre-migration-")] != "pre-migration-" {
			continue
		}
		info, err := e.Info()
		require.NoError(t, err)
		if info.ModTime().After(newestBackupModTime) {
			newestBackupModTime = info.ModTime()
			newestBackupPath = filepath.Join(backupDir, e.Name())
		}
	}
	require.NotEmpty(t, newestBackupPath)
	backupDB, err := gorm.Open(sqlite.Open(newestBackupPath), &gorm.Config{})
	require.NoError(t, err)
	backupSQLDB, err := backupDB.DB()
	require.NoError(t, err)
	defer func() {
		require.NoError(t, backupSQLDB.Close())
	}()
	var recordCount int64
	require.NoError(t, backupDB.Raw("SELECT COUNT(*) FROM retention_records WHERE value = ?", "latest-snapshot").Scan(&recordCount).Error)
	require.Equal(t, int64(1), recordCount, "本次新增的备份应被保留")
}

func TestBackupFilename_HasTimestampAndExtension(t *testing.T) {
	name := backupFilename("/data/hexlm.db")
	require.Contains(t, name, "pre-migration-")
	require.Contains(t, name, ".db")
	// 时间戳应为 8 位日期 + 6 位时间
	require.Regexp(t, `pre-migration-\d{8}-\d{6}\.db`, name)
}

func TestIsMemoryDatabase(t *testing.T) {
	require.True(t, isMemoryDatabase(":memory:"))
	require.True(t, isMemoryDatabase("file:test?mode=memory&cache=shared"))
	require.False(t, isMemoryDatabase("/data/hexlm.db"))
	require.False(t, isMemoryDatabase("data/test.db"))
	require.False(t, isMemoryDatabase("file:test.db"))
}
