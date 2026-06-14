package core

import (
	"fmt"
	"hexlm/config"
	"hexlm/internal/kit"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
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

// writeDummyDB 在配置目录下创建一个假的 SQLite 文件并返回其路径
func writeDummyDB(t *testing.T, dir, content string) string {
	t.Helper()
	dataDir := filepath.Join(dir, "data")
	require.NoError(t, os.MkdirAll(dataDir, 0755))
	dbPath := filepath.Join(dataDir, "test.db")
	require.NoError(t, os.WriteFile(dbPath, []byte(content), 0644))
	return dbPath
}

func TestBackupDatabaseBeforeMigration_CreatesBackupForSQLiteFile(t *testing.T) {
	dir := setupTestConfigDir(t)

	// 配置 SQLite 指向配置目录下的文件
	config.ConfigData.Database.Type = "sqlite"
	config.ConfigData.Database.Path = filepath.Join("data", "test.db")
	dbPath := writeDummyDB(t, dir, "dummy-db-content")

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

	// 备份内容应与源一致
	backupPath := filepath.Join(backupDir, backups[0].Name())
	got, err := os.ReadFile(backupPath)
	require.NoError(t, err)
	require.Equal(t, "dummy-db-content", string(got))

	// 源文件未被改动
	src, err := os.ReadFile(dbPath)
	require.NoError(t, err)
	require.Equal(t, "dummy-db-content", string(src))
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
	writeDummyDB(t, dir, "content")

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

	// 本次新增的备份（内容为 "content"）应被保留，被清理的应是时间最早的旧备份
	keptNew := false
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if len(e.Name()) < len("pre-migration-") || e.Name()[:len("pre-migration-")] != "pre-migration-" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(backupDir, e.Name()))
		require.NoError(t, err)
		if string(data) == "content" {
			keptNew = true
		}
	}
	require.True(t, keptNew, "本次新增的备份应被保留")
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
