/******************************************************************************
 *  File: database/core/install.go
 *  Description: Core database for install, exposing SetRuntimeInstalled, IsRuntimeInstalled, CreateInstallLock
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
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
	"hexlm/database/models"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var (
	runtimeInstalled atomic.Bool
	installMarkerMu  sync.Mutex
)

const databaseConnectionFailureMessage = "数据库连接失败"

func getInstallLockPath() string {
	return config.ResolvePath(filepath.Join("data", "install.lock"))
}

func getInstallPendingPath() string {
	return config.ResolvePath(filepath.Join("data", "install.pending"))
}

func SetRuntimeInstalled(installed bool) {
	runtimeInstalled.Store(installed)
}

func IsRuntimeInstalled() bool {
	return runtimeInstalled.Load()
}

// CreateInstallLock 创建安装锁文件
func CreateInstallLock() error {
	if err := createInstallMarker(getInstallLockPath()); err != nil {
		return fmt.Errorf("创建锁文件失败: %w", err)
	}
	return nil
}

// CreateInstallPending marks an installation that has not reached its commit point.
func CreateInstallPending() error {
	if err := createInstallMarker(getInstallPendingPath()); err != nil {
		return fmt.Errorf("创建安装恢复标记失败: %w", err)
	}
	return nil
}

func createInstallMarker(path string) error {
	installMarkerMu.Lock()
	defer installMarkerMu.Unlock()

	if _, err := os.Stat(path); err == nil {
		if isValidInstallMarker(path) {
			return nil
		}
		return fmt.Errorf("已有无效安装标记: %s", path)
	} else if !os.IsNotExist(err) {
		return err
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0750); err != nil {
		return err
	}

	tmp, err := os.CreateTemp(dir, ".install-marker-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer func() { _ = os.Remove(tmpPath) }()

	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.WriteString(time.Now().Format(time.RFC3339)); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		if isValidInstallMarker(path) {
			return nil
		}
		return err
	}
	return nil
}

func isValidInstallMarker(path string) bool {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	cleanPath := filepath.Clean(path)
	root, err := os.OpenRoot(filepath.Dir(cleanPath))
	if err != nil {
		return false
	}
	defer func() { _ = root.Close() }()
	contents, err := root.ReadFile(filepath.Base(cleanPath))
	if err != nil {
		return false
	}
	_, err = time.Parse(time.RFC3339, strings.TrimSpace(string(contents)))
	return err == nil
}

func ClearInstallPending() error {
	if err := os.Remove(getInstallPendingPath()); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("清理安装恢复标记失败: %w", err)
	}
	return nil
}

func HasInstallPending() bool {
	_, err := os.Stat(getInstallPendingPath())
	return err == nil
}

// HasInstallLock 检查安装锁文件是否存在
func HasInstallLock() bool {
	return isValidInstallMarker(getInstallLockPath())
}

func DetectInstallStatus() (bool, string) {
	// The completed marker is durable proof that installation crossed its
	// commit point. A stale pending marker is safe to ignore after this point.
	if HasInstallLock() {
		return true, "ok"
	}
	if HasInstallPending() {
		return false, "安装未完成，请继续安装或恢复"
	}
	if runtimeInstalled.Load() {
		return true, "ok"
	}

	// 向后兼容：如果没有锁文件，检查配置文件和数据库
	if !config.HasConfigFile() {
		return false, "配置文件不存在"
	}

	dbCfg := config.GetDatabaseConfig()
	resolvedCfg, err := ResolveDatabaseConfig(dbCfg)
	if err != nil {
		return false, databaseConnectionFailureMessage
	}
	dbCfg = resolvedCfg
	if ok, message := validateInstallDatabaseConfig(dbCfg); !ok {
		return false, message
	}

	db, err := OpenDatabaseWithConfig(dbCfg)
	if err != nil {
		return false, databaseConnectionFailureMessage
	}
	sqlDB, err := db.DB()
	if err != nil {
		return false, databaseConnectionFailureMessage
	}
	defer func() { _ = sqlDB.Close() }()

	if !db.Migrator().HasTable(&models.User{}) {
		return false, "管理员表不存在"
	}

	var count int64
	if err := db.Model(&models.User{}).Count(&count).Error; err != nil {
		return false, "读取管理员状态失败"
	}
	if count == 0 {
		return false, "尚未创建管理员账号"
	}

	return true, "ok"
}

func validateInstallDatabaseConfig(dbCfg config.DatabaseConfig) (bool, string) {
	switch dbCfg.Type {
	case "sqlite":
		if dbCfg.Path == "" {
			return false, "SQLite 数据库路径未配置"
		}
		if _, err := os.Stat(dbCfg.Path); os.IsNotExist(err) {
			return false, "SQLite 数据库文件不存在"
		}
	case "mysql":
		if !databaseConnectionFieldsPresent(dbCfg) {
			return false, "MySQL 连接配置不完整"
		}
	case "postgres":
		if !databaseConnectionFieldsPresent(dbCfg) {
			return false, "PostgreSQL 连接配置不完整"
		}
	default:
		return false, "数据库类型不受支持"
	}
	return true, ""
}

func databaseConnectionFieldsPresent(dbCfg config.DatabaseConfig) bool {
	return dbCfg.Host != "" && dbCfg.Name != "" && dbCfg.Username != ""
}
