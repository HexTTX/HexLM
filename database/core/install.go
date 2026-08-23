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
	"sync/atomic"
	"time"
)

var runtimeInstalled atomic.Bool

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
	// 确保 data 目录存在
	installLockPath := getInstallLockPath()
	dir := filepath.Dir(installLockPath)
	if err := os.MkdirAll(dir, 0750); err != nil {
		return fmt.Errorf("创建目录失败: %w", err)
	}

	// 写入安装时间戳
	content := time.Now().Format(time.RFC3339)
	if err := os.WriteFile(installLockPath, []byte(content), 0600); err != nil {
		return fmt.Errorf("创建锁文件失败: %w", err)
	}

	return nil
}

// CreateInstallPending marks an installation that has not reached its commit point.
func CreateInstallPending() error {
	path := getInstallPendingPath()
	if err := os.MkdirAll(filepath.Dir(path), 0750); err != nil {
		return fmt.Errorf("创建安装恢复目录失败: %w", err)
	}
	if err := os.WriteFile(path, []byte(time.Now().Format(time.RFC3339)), 0600); err != nil {
		return fmt.Errorf("创建安装恢复标记失败: %w", err)
	}
	return nil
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
	_, err := os.Stat(getInstallLockPath())
	return err == nil
}

func DetectInstallStatus() (bool, string) {
	// 性能优化：如果内存中已标记为已安装，直接返回
	// 避免每次请求都重新检测数据库连接
	if runtimeInstalled.Load() {
		return true, "ok"
	}
	if HasInstallPending() {
		return false, "安装未完成，请继续安装或恢复"
	}

	// 优先检查安装锁文件（快速路径）
	if HasInstallLock() {
		return true, "ok"
	}

	// 向后兼容：如果没有锁文件，检查配置文件和数据库
	if !config.HasConfigFile() {
		return false, "配置文件不存在"
	}

	dbCfg := config.GetDatabaseConfig()
	resolvedCfg, err := ResolveDatabaseConfig(dbCfg)
	if err != nil {
		return false, "数据库连接失败"
	}
	dbCfg = resolvedCfg
	switch dbCfg.Type {
	case "sqlite":
		if dbCfg.Path == "" {
			return false, "SQLite 数据库路径未配置"
		}
		if _, err := os.Stat(dbCfg.Path); os.IsNotExist(err) {
			return false, "SQLite 数据库文件不存在"
		}
	case "mysql":
		if dbCfg.Host == "" || dbCfg.Name == "" || dbCfg.Username == "" {
			return false, "MySQL 连接配置不完整"
		}
	case "postgres":
		if dbCfg.Host == "" || dbCfg.Name == "" || dbCfg.Username == "" {
			return false, "PostgreSQL 连接配置不完整"
		}
	default:
		return false, "数据库类型不受支持"
	}

	db, err := OpenDatabaseWithConfig(dbCfg)
	if err != nil {
		return false, "数据库连接失败"
	}
	sqlDB, err := db.DB()
	if err != nil {
		return false, "数据库连接失败"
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
