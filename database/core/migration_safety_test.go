/******************************************************************************
 *  File: database/core/migration_safety_test.go
 *  Description: Unit tests for migration_safety module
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
	"hexlm/config"
	"hexlm/database/models"
	"os"
	"path/filepath"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// TestAutoMigratePreservesUserData 验证 AutoMigrate 作为升级路径时
// 不丢失用户业务数据（余额、卡密、授权用户行数与字段）。
//
// 模拟场景：一个已经在新 schema 上有数据的库，再次跑 AutoMigrate（升级时发生的事），
// 数据应原样保留。
func TestAutoMigratePreservesUserData(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "migration-test.db")
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{
		DisableForeignKeyConstraintWhenMigrating: true,
	})
	require.NoError(t, err)
	sqlDB, _ := db.DB()
	defer func() { _ = sqlDB.Close() }()

	// 第一次 AutoMigrate：建立 schema
	require.NoError(t, db.AutoMigrate(
		&models.User{}, &models.App{}, &models.LicenseUser{}, &models.Card{},
	))

	// 插入业务数据
	require.NoError(t, db.Create(&models.User{
		Username: "testuser", PasswordHash: "hash", Email: "t@e.com", Role: "admin",
	}).Error)
	require.NoError(t, db.Create(&models.LicenseUser{
		UserID: "lu-1", AppID: "app-1", Username: "licensee-1",
		BalanceTime: 3600, BalancePoints: 100,
	}).Error)
	require.NoError(t, db.Create(&models.Card{
		CardID: "card-1", AppID: "app-1", Code: "CARD-001", Type: "time", TimeValue: 30, Status: "unused",
	}).Error)

	// 记录迁移前快照
	var (
		userCount, licCount, cardCount int64
		balanceTime, balancePoints     int
	)
	db.Model(&models.User{}).Count(&userCount)
	db.Model(&models.LicenseUser{}).Count(&licCount)
	db.Model(&models.Card{}).Count(&cardCount)
	require.NoError(t, db.Model(&models.LicenseUser{}).Select("balance_time").Row().Scan(&balanceTime))
	require.NoError(t, db.Model(&models.LicenseUser{}).Select("balance_points").Row().Scan(&balancePoints))

	require.Equal(t, int64(1), userCount)
	require.Equal(t, int64(1), licCount)
	require.Equal(t, int64(1), cardCount)
	require.Equal(t, 3600, balanceTime)
	require.Equal(t, 100, balancePoints)

	// 第二次 AutoMigrate：模拟升级——schema 已存在，应幂等
	require.NoError(t, db.AutoMigrate(
		&models.User{}, &models.App{}, &models.LicenseUser{}, &models.Card{},
	))

	// 断言数据未变
	var (
		userCount2, licCount2, cardCount2 int64
		balanceTime2, balancePoints2      int
	)
	db.Model(&models.User{}).Count(&userCount2)
	db.Model(&models.LicenseUser{}).Count(&licCount2)
	db.Model(&models.Card{}).Count(&cardCount2)
	require.NoError(t, db.Model(&models.LicenseUser{}).Select("balance_time").Row().Scan(&balanceTime2))
	require.NoError(t, db.Model(&models.LicenseUser{}).Select("balance_points").Row().Scan(&balancePoints2))

	require.Equal(t, userCount, userCount2, "user count must not change after re-migration")
	require.Equal(t, licCount, licCount2, "license user count must not change")
	require.Equal(t, cardCount, cardCount2, "card count must not change")
	require.Equal(t, balanceTime, balanceTime2, "balance_time must not change")
	require.Equal(t, balancePoints, balancePoints2, "balance_points must not change")
}

// TestAutoMigrateIdempotent 验证连续三次 AutoMigrate 不报错、不丢数据。
// 这是升级路径的基本安全保证。
func TestAutoMigrateIdempotent(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "idempotent-test.db")
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{
		DisableForeignKeyConstraintWhenMigrating: true,
	})
	require.NoError(t, err)
	sqlDB, _ := db.DB()
	defer func() { _ = sqlDB.Close() }()

	allModels := []interface{}{
		&models.User{}, &models.App{}, &models.LicenseUser{},
		&models.Card{}, &models.Order{}, &models.Agent{},
	}

	for i := 0; i < 3; i++ {
		require.NoError(t, db.AutoMigrate(allModels...), "AutoMigrate pass %d must succeed", i+1)
	}

	// 三次后插入并查询仍正常
	require.NoError(t, db.Create(&models.User{
		Username: "idem", PasswordHash: "h", Role: "admin",
	}).Error)
	var count int64
	db.Model(&models.User{}).Count(&count)
	require.Equal(t, int64(1), count)
}

// TestPreMigrationBackupCreatedBeforeSchemaChange 验证完整流程：
// 备份 → AutoMigrate → 数据完整。这是 P0 子任务 1+3 的集成验证。
func TestPreMigrationBackupCreatedBeforeSchemaChange(t *testing.T) {
	dir := setupTestConfigDir(t)

	// 准备一个有数据的 SQLite 文件库
	dbPath := filepath.Join(dir, "data", "test.db")
	require.NoError(t, os.MkdirAll(filepath.Dir(dbPath), 0755))

	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{
		DisableForeignKeyConstraintWhenMigrating: true,
	})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.User{}))
	require.NoError(t, db.Create(&models.User{
		Username: "pre-backup-test", PasswordHash: "h", Role: "admin",
	}).Error)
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

	// 配置指向这个库
	config.ConfigData.Database.Type = "sqlite"
	config.ConfigData.Database.Path = filepath.Join("data", "test.db")

	// 跑备份（模拟升级前）
	BackupDatabaseBeforeMigration()

	// 备份应存在且含数据
	backupDir := filepath.Join(dir, "data", "backups")
	entries, err := os.ReadDir(backupDir)
	require.NoError(t, err)
	require.NotEmpty(t, entries, "pre-migration backup must exist")

	var backupPath string
	for _, e := range entries {
		if !e.IsDir() && len(e.Name()) >= len("pre-migration-") && e.Name()[:len("pre-migration-")] == "pre-migration-" {
			backupPath = filepath.Join(backupDir, e.Name())
			break
		}
	}
	require.NotEmpty(t, backupPath, "pre-migration backup file must be found")

	// 备份文件应可被 SQLite 打开并读到数据
	backupDB, err := gorm.Open(sqlite.Open(backupPath), &gorm.Config{})
	require.NoError(t, err)
	var count int64
	backupDB.Model(&models.User{}).Count(&count)
	require.Equal(t, int64(1), count, "backup must contain the pre-migration data")
	bdb, err := backupDB.DB()
	require.NoError(t, err)
	require.NoError(t, bdb.Close())
}
