package core

import (
	"errors"
	"fmt"
	"hexlm/config"
	"hexlm/internal/kit"
	"io"
	"os"
	"path/filepath"
	"time"

	"go.uber.org/zap"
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
//   - SQLite 直接拷贝文件；MySQL 记录提示，依赖外部备份策略（见 docs/RELEASE.md）。
//   - 跳过内存数据库（测试场景）和空路径。
func BackupDatabaseBeforeMigration() {
	dbCfg := config.GetDatabaseConfig()

	// 仅 SQLite 文件库做物理拷贝；内存库、空路径、MySQL 走不同策略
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

	dstPath := filepath.Join(backupDir, backupFilename(srcPath))
	if err := copyFile(srcPath, dstPath); err != nil {
		kit.Logger.Warn("pre-migration backup failed",
			zap.String("src", srcPath),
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

// copyFile 拷贝单个文件，目标已存在则覆盖
func copyFile(src, dst string) error {
	srcFile, err := os.Open(src) // #nosec G304 -- database backup source is derived from configured database paths
	if err != nil {
		return fmt.Errorf("open source: %w", err)
	}
	defer func() { _ = srcFile.Close() }()

	// 同目录下先写临时文件再 rename，避免写一半被当成完整备份
	tmp := dst + ".tmp"
	dstFile, err := os.Create(tmp) // #nosec G304 -- database backup destination is derived from the configured backup root
	if err != nil {
		return fmt.Errorf("create temp: %w", err)
	}

	if _, err := io.Copy(dstFile, srcFile); err != nil {
		if closeErr := dstFile.Close(); closeErr != nil {
			_ = os.Remove(tmp)
			return fmt.Errorf("copy: %w", errors.Join(err, fmt.Errorf("close temp: %w", closeErr)))
		}
		_ = os.Remove(tmp)
		return fmt.Errorf("copy: %w", err)
	}
	if err := dstFile.Close(); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("close temp: %w", err)
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("rename: %w", err)
	}
	return nil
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
		if e.IsDir() {
			continue
		}
		name := e.Name()
		// 只清理本机制生成的备份，不碰用户手动放的 .bak 等文件
		if len(name) < len("pre-migration-") || name[:len("pre-migration-")] != "pre-migration-" {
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
	for i := 0; i < len(backups); i++ {
		for j := i + 1; j < len(backups); j++ {
			if backups[j].mod.After(backups[i].mod) {
				backups[i], backups[j] = backups[j], backups[i]
			}
		}
	}
	for _, b := range backups[preMigrationBackupKeep:] {
		if err := os.Remove(b.path); err != nil {
			kit.Logger.Warn("pre-migration backup prune failed",
				zap.String("file", b.path),
				zap.Error(err),
			)
		}
	}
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
