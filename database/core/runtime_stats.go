/******************************************************************************
 *  File: database/core/runtime_stats.go
 *  Description: Core database for statistics, providing DatabaseRuntimeStats
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-15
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
	"strings"
	"sync/atomic"

	"gorm.io/gorm"
)

var sqliteLockConflictCount int64

// DatabaseRuntimeStats is a read-only snapshot of the shared GORM pool.
type DatabaseRuntimeStats struct {
	Available           bool                   `json:"available"`
	DatabaseType        string                 `json:"database_type"`
	MaxOpenConnections  int                    `json:"max_open_connections"`
	OpenConnections     int                    `json:"open_connections"`
	InUseConnections    int                    `json:"in_use_connections"`
	IdleConnections     int                    `json:"idle_connections"`
	WaitCount           int64                  `json:"wait_count"`
	WaitDurationMS      int64                  `json:"wait_duration_ms"`
	MaxIdleClosed       int64                  `json:"max_idle_closed"`
	MaxIdleTimeClosed   int64                  `json:"max_idle_time_closed"`
	MaxLifetimeClosed   int64                  `json:"max_lifetime_closed"`
	SQLiteLockConflicts int64                  `json:"sqlite_lock_conflicts"`
	SlowQueryStatistics map[string]interface{} `json:"slow_query_statistics"`
}

// GetDatabaseRuntimeStats returns pool and slow-query counters without issuing a query.
func GetDatabaseRuntimeStats() DatabaseRuntimeStats {
	stats := DatabaseRuntimeStats{
		SQLiteLockConflicts: atomic.LoadInt64(&sqliteLockConflictCount),
		SlowQueryStatistics: GetSlowQueryStats(),
	}
	if DB == nil {
		return stats
	}

	sqlDB, err := DB.DB()
	if err != nil {
		return stats
	}

	pool := sqlDB.Stats()
	stats.Available = true
	stats.DatabaseType = DB.Name()
	stats.MaxOpenConnections = pool.MaxOpenConnections
	stats.OpenConnections = pool.OpenConnections
	stats.InUseConnections = pool.InUse
	stats.IdleConnections = pool.Idle
	stats.WaitCount = pool.WaitCount
	stats.WaitDurationMS = pool.WaitDuration.Milliseconds()
	stats.MaxIdleClosed = pool.MaxIdleClosed
	stats.MaxIdleTimeClosed = pool.MaxIdleTimeClosed
	stats.MaxLifetimeClosed = pool.MaxLifetimeClosed
	return stats
}

func recordSQLiteLockConflict(err error) {
	if err == nil {
		return
	}
	message := strings.ToLower(err.Error())
	if strings.Contains(message, "database is locked") ||
		strings.Contains(message, "database table is locked") ||
		strings.Contains(message, "database is busy") {
		atomic.AddInt64(&sqliteLockConflictCount, 1)
	}
}

func registerSQLiteLockConflictCallbacks(db *gorm.DB) error {
	if db == nil {
		return nil
	}

	record := func(tx *gorm.DB) { recordSQLiteLockConflict(tx.Error) }
	if err := db.Callback().Query().After("gorm:query").Register("runtime_stats:sqlite_lock_query", record); err != nil {
		return err
	}
	if err := db.Callback().Create().After("gorm:create").Register("runtime_stats:sqlite_lock_create", record); err != nil {
		return err
	}
	if err := db.Callback().Update().After("gorm:update").Register("runtime_stats:sqlite_lock_update", record); err != nil {
		return err
	}
	if err := db.Callback().Delete().After("gorm:delete").Register("runtime_stats:sqlite_lock_delete", record); err != nil {
		return err
	}
	if err := db.Callback().Row().After("gorm:row").Register("runtime_stats:sqlite_lock_row", record); err != nil {
		return err
	}
	return db.Callback().Raw().After("gorm:raw").Register("runtime_stats:sqlite_lock_raw", record)
}
