/******************************************************************************
 *  File: database/core/backup.go
 *  Description: Core database for backup, exposing BackupDatabaseBeforeMigration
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
	"errors"
	"fmt"
	"hexlm/config"
	"hexlm/internal/kit"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// 备份保留策略
const (
	// preMigrationBackupDir 存放升级前自动备份的子目录（相对于配置目录）
	preMigrationBackupDir = "data/backups"
	// preMigrationBackupKeep 保留最近 N 个自动备份，超出按时间倒序清理
	preMigrationBackupKeep = 10
)

// BackupDatabaseBeforeMigration 在 schema 变更（AutoMigrate / 版本化迁移）之前
// 对数据库做一次快照备份。
//
// 设计原则：
//   - 备份在任何 schema 变更之前完成，保证可回滚到升级前状态。
//   - 备份失败只记录警告，不阻塞启动（避免磁盘满等故障导致服务起不来）。
//   - SQLite 使用活动连接创建一致性快照；MySQL 记录提示，依赖外部备份策略（见 docs/RELEASE.md）。
//   - 跳过内存数据库（测试场景）和空路径。
func BackupDatabaseBeforeMigration() {
	backupDatabaseBeforeMigration(DB)
}

// BackupDatabaseBeforeMigrationForDB takes a pre-migration snapshot using the provided handle,
// allowing standalone tools such as dbmigrate to back up SQLite before applying migrations.
func BackupDatabaseBeforeMigrationForDB(db *gorm.DB) {
	backupDatabaseBeforeMigration(db)
}

func backupDatabaseBeforeMigration(db *gorm.DB) {
	backupSQLiteDatabaseBeforeMigration(db, snapshotSQLiteDatabase)
}

// backupSQLiteDatabaseBeforeMigration 通过活动 SQLite 连接创建独立快照。
// snapshot 参数用于隔离 SQLite 命令，方便覆盖失败路径的回归测试。
func backupSQLiteDatabaseBeforeMigration(db *gorm.DB, snapshot func(*gorm.DB, string) error) {
	backupSQLiteDatabaseBeforeMigrationWithPublisher(db, snapshot, publishSQLiteSnapshot)
}

// backupSQLiteDatabaseBeforeMigrationWithPublisher 创建快照并原子发布为可恢复备份。
func backupSQLiteDatabaseBeforeMigrationWithPublisher(db *gorm.DB, snapshot func(*gorm.DB, string) error, publish func(string, string) error) {
	dbCfg := config.GetDatabaseConfig()

	// 仅 SQLite 文件库创建快照；内存库、空路径、MySQL 走不同策略。
	if dbCfg.Type != "sqlite" && dbCfg.Type != "" {
		kit.Logger.Info("pre-migration backup skipped for non-sqlite database",
			zap.String("type", dbCfg.Type),
			zap.String("note", "rely on external backup strategy (see docs/RELEASE.md)"),
		)
		return
	}

	srcPath := dbCfg.Path
	if srcPath == "" {
		return
	}
	// 跳过内存数据库（测试用 :memory: 或 cache=shared）
	if isMemoryDatabase(srcPath) {
		return
	}
	backupSQLiteSnapshotFile(db, srcPath, snapshot, publish)
}

func backupSQLiteSnapshotFile(db *gorm.DB, srcPath string, snapshot func(*gorm.DB, string) error, publish func(string, string) error) {
	if db == nil {
		kit.Logger.Warn("pre-migration backup skipped: active sqlite connection is unavailable",
			zap.String("path", srcPath),
		)
		return
	}
	if snapshot == nil {
		kit.Logger.Warn("pre-migration backup skipped: sqlite snapshot function is unavailable",
			zap.String("path", srcPath),
		)
		return
	}
	if publish == nil {
		kit.Logger.Warn("pre-migration backup skipped: sqlite backup publisher is unavailable",
			zap.String("path", srcPath),
		)
		return
	}

	// 源文件不存在说明是全新部署，无需备份
	if _, err := os.Stat(srcPath); err != nil {
		if os.IsNotExist(err) {
			kit.Logger.Debug("pre-migration backup skipped: database file does not exist yet",
				zap.String("path", srcPath),
			)
			return
		}
		kit.Logger.Warn("pre-migration backup: cannot stat database file",
			zap.String("path", srcPath),
			zap.Error(err),
		)
		return
	}

	backupDir := resolveBackupDir()
	if err := os.MkdirAll(backupDir, 0700); err != nil {
		kit.Logger.Warn("pre-migration backup: cannot create backup directory",
			zap.String("dir", backupDir),
			zap.Error(err),
		)
		return
	}

	tmpPath, err := newSQLiteSnapshotTempPath(backupDir)
	if err != nil {
		kit.Logger.Warn("pre-migration backup: cannot allocate temporary snapshot path",
			zap.String("dir", backupDir),
			zap.Error(err),
		)
		return
	}
	dstPath := filepath.Join(backupDir, backupFilename(srcPath))
	defer func() {
		if err := os.Remove(tmpPath); err != nil && !os.IsNotExist(err) {
			kit.Logger.Warn("pre-migration backup: cannot remove temporary snapshot",
				zap.String("tmp", tmpPath),
				zap.Error(err),
			)
		}
	}()

	if err := snapshot(db, tmpPath); err != nil {
		kit.Logger.Warn("pre-migration backup failed",
			zap.String("src", srcPath),
			zap.String("dst", dstPath),
			zap.Error(err),
		)
		return
	}
	if err := publish(tmpPath, dstPath); err != nil {
		kit.Logger.Warn("pre-migration backup publish failed",
			zap.String("tmp", tmpPath),
			zap.String("dst", dstPath),
			zap.Error(err),
		)
		return
	}

	kit.Logger.Info("pre-migration backup created",
		zap.String("src", srcPath),
		zap.String("backup", dstPath),
	)

	pruneOldBackups(backupDir)
}

// snapshotSQLiteDatabase creates a standalone SQLite database from the active connection.
func snapshotSQLiteDatabase(db *gorm.DB, dstPath string) error {
	return db.Exec("VACUUM INTO ?", dstPath).Error
}

// newSQLiteSnapshotTempPath reserves a unique name without leaving the file in place.
// VACUUM INTO requires its output path not to exist.
func newSQLiteSnapshotTempPath(dir string) (string, error) {
	tmpFile, err := os.CreateTemp(dir, ".pre-migration-*.tmp")
	if err != nil {
		return "", fmt.Errorf("create temporary snapshot path: %w", err)
	}
	tmpPath := tmpFile.Name()
	if err := tmpFile.Close(); err != nil {
		if removeErr := os.Remove(tmpPath); removeErr != nil && !os.IsNotExist(removeErr) {
			return "", fmt.Errorf("close temporary snapshot placeholder: %w", errors.Join(err, fmt.Errorf("remove temporary snapshot placeholder: %w", removeErr)))
		}
		return "", fmt.Errorf("close temporary snapshot placeholder: %w", err)
	}
	if err := os.Remove(tmpPath); err != nil {
		return "", fmt.Errorf("remove temporary snapshot placeholder: %w", err)
	}
	return tmpPath, nil
}

// publishSQLiteSnapshot makes a completed snapshot visible without replacing an existing backup.
// Both paths are in the backup directory, so the hard link is a single-filesystem operation.
func publishSQLiteSnapshot(tmpPath, dstPath string) error {
	if err := os.Link(tmpPath, dstPath); err != nil {
		return fmt.Errorf("link snapshot: %w", err)
	}
	return nil
}

// backupFilename 生成备份文件名，保留源文件扩展名。
// 例：data/hexlm.db -> pre-migration-20260615-050230.db
func backupFilename(srcPath string) string {
	ext := filepath.Ext(srcPath)
	stamp := time.Now().Format("20060102-150405")
	return fmt.Sprintf("pre-migration-%s%s", stamp, ext)
}

// resolveBackupDir 解析备份目录的绝对路径（相对于配置目录）
func resolveBackupDir() string {
	return config.ResolvePath(preMigrationBackupDir)
}

// pruneOldBackups 清理过期备份，仅删除本机制生成的 pre-migration-* 文件，
// 按 ModTime 倒序保留最近 preMigrationBackupKeep 个。
func pruneOldBackups(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}

	type backupEntry struct {
		path string
		mod  time.Time
	}
	var backups []backupEntry
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !isManagedBackupName(name) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		backups = append(backups, backupEntry{
			path: filepath.Join(dir, name),
			mod:  info.ModTime(),
		})
	}

	if len(backups) <= preMigrationBackupKeep {
		return
	}

	// 按 ModTime 倒序，删除超出保留数的旧备份
	sort.SliceStable(backups, func(i, j int) bool { return backups[i].mod.After(backups[j].mod) })
	for _, b := range backups[preMigrationBackupKeep:] {
		if err := os.Remove(b.path); err != nil {
			kit.Logger.Warn("pre-migration backup prune failed",
				zap.String("file", b.path),
				zap.Error(err),
			)
		}
	}
}

func isManagedBackupName(name string) bool {
	return strings.HasPrefix(name, "pre-migration-") && !strings.HasSuffix(name, ".tmp")
}

// isMemoryDatabase 判断是否为内存数据库（测试场景）
func isMemoryDatabase(path string) bool {
	// :memory: 或 file:xxx?mode=memory 形式
	if path == ":memory:" {
		return true
	}
	if len(path) > 5 && path[:5] == "file:" {
		// 简单检查 query 中的 mode=memory
		return containsSubstring(path, "mode=memory")
	}
	return false
}

// containsSubstring 简单子串包含，避免引入 strings 包到这个小函数
func containsSubstring(s, sub string) bool {
	if len(sub) == 0 {
		return true
	}
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
