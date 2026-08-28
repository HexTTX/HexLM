/******************************************************************************
 *  File: internal/services/sqlite_lock_bench_test.go
 *  Description: Unit tests for sqlite_lock_bench module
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

package services

import (
	"fmt"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type sqliteLockBenchUser struct {
	ID          uint   `gorm:"primaryKey"`
	UserID      string `gorm:"uniqueIndex;size:64"`
	BalanceTime int
}

func (sqliteLockBenchUser) TableName() string {
	return "lock_bench_users"
}

func setupSQLiteLockBenchDB(b *testing.B, busyTimeoutMS, userCount int) *gorm.DB {
	b.Helper()

	name := strings.NewReplacer("/", "_", "\\", "_", " ", "_").Replace(b.Name())
	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared&_busy_timeout=%d", name, busyTimeoutMS)
	db := openSQLiteLockBenchDB(b, dsn)
	sqlDB, err := db.DB()
	if err != nil {
		b.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(maxInt(2, runtime.GOMAXPROCS(0)))
	sqlDB.SetMaxIdleConns(maxInt(2, runtime.GOMAXPROCS(0)))
	b.Cleanup(func() {
		_ = sqlDB.Close()
	})

	if err := db.AutoMigrate(&sqliteLockBenchUser{}); err != nil {
		b.Fatal(err)
	}
	seedSQLiteLockBenchUsers(b, db, userCount)
	return db
}

func openSQLiteLockBenchDB(b *testing.B, dsn string) *gorm.DB {
	b.Helper()
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		b.Fatal(err)
	}
	return db
}

func seedSQLiteLockBenchUsers(b *testing.B, db *gorm.DB, userCount int) {
	b.Helper()
	for i := 0; i < userCount; i++ {
		user := sqliteLockBenchUser{
			UserID:      sqliteLockBenchUserID(i),
			BalanceTime: b.N + 1000,
		}
		if err := db.Create(&user).Error; err != nil {
			b.Fatal(err)
		}
	}
}

func sqliteLockBenchUserID(index int) string {
	return fmt.Sprintf("sqlite-lock-user-%03d", index)
}

func maxInt(left, right int) int {
	if left > right {
		return left
	}
	return right
}

func benchmarkSQLiteConcurrentBalanceUpdates(b *testing.B, busyTimeoutMS, userCount int) {
	db := setupSQLiteLockBenchDB(b, busyTimeoutMS, userCount)

	var nextUser atomic.Uint64
	var successes atomic.Int64
	var lockErrors atomic.Int64
	var unexpectedErr atomic.Value

	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			if unexpectedErr.Load() != nil {
				continue
			}
			index := int(nextUser.Add(1)-1) % userCount
			userID := sqliteLockBenchUserID(index)
			err := updateSQLiteLockBenchBalance(db, userID)
			if err != nil {
				if isSQLiteLockError(err) {
					lockErrors.Add(1)
					continue
				}
				unexpectedErr.Store(err)
				continue
			}
			successes.Add(1)
		}
	})
	b.StopTimer()

	if err, ok := unexpectedErr.Load().(error); ok {
		b.Fatalf("unexpected sqlite benchmark error: %v", err)
	}

	iterations := float64(b.N)
	if iterations > 0 {
		b.ReportMetric(float64(successes.Load())/iterations*100, "success_pct")
		b.ReportMetric(float64(lockErrors.Load())/iterations*100, "lock_error_pct")
	}
}

func updateSQLiteLockBenchBalance(db *gorm.DB, userID string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		var user sqliteLockBenchUser
		if err := tx.Where("user_id = ?", userID).First(&user).Error; err != nil {
			return err
		}
		return tx.Model(&user).Update("balance_time", gorm.Expr("balance_time - ?", 1)).Error
	})
}

func isSQLiteLockError(err error) bool {
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "database is locked") ||
		strings.Contains(message, "database table is locked") ||
		strings.Contains(message, "database is busy")
}

func BenchmarkSQLiteConcurrentBalanceUpdateSameUserNoWait(b *testing.B) {
	benchmarkSQLiteConcurrentBalanceUpdates(b, 0, 1)
}

func BenchmarkSQLiteConcurrentBalanceUpdateSameUserBusyTimeout(b *testing.B) {
	benchmarkSQLiteConcurrentBalanceUpdates(b, 5000, 1)
}

func BenchmarkSQLiteConcurrentBalanceUpdateShardedUsersBusyTimeout(b *testing.B) {
	benchmarkSQLiteConcurrentBalanceUpdates(b, 5000, maxInt(2, runtime.GOMAXPROCS(0)))
}
