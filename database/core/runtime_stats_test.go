/******************************************************************************
 *  File: database/core/runtime_stats_test.go
 *  Description: Unit tests for runtime_stats module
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
	"errors"
	"sync/atomic"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestGetDatabaseRuntimeStatsDegradesWithoutDatabase(t *testing.T) {
	oldDB := DB
	DB = nil
	t.Cleanup(func() { DB = oldDB })

	stats := GetDatabaseRuntimeStats()
	require.False(t, stats.Available)
	require.Empty(t, stats.DatabaseType)
}

func TestGetDatabaseRuntimeStatsReportsPoolAndSlowQuerySnapshot(t *testing.T) {
	oldDB := DB
	db, err := gorm.Open(sqlite.Open("file:runtime-stats?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(7)
	DB = db
	t.Cleanup(func() {
		DB = oldDB
		require.NoError(t, sqlDB.Close())
	})

	stats := GetDatabaseRuntimeStats()
	require.True(t, stats.Available)
	require.Equal(t, "sqlite", stats.DatabaseType)
	require.Equal(t, 7, stats.MaxOpenConnections)
	require.GreaterOrEqual(t, stats.OpenConnections, 0)
}

func TestRecordSQLiteLockConflictCountsOnlyBusyErrors(t *testing.T) {
	previous := atomic.SwapInt64(&sqliteLockConflictCount, 0)
	t.Cleanup(func() { atomic.StoreInt64(&sqliteLockConflictCount, previous) })

	recordSQLiteLockConflict(errors.New("database is locked"))
	recordSQLiteLockConflict(errors.New("database table is locked"))
	recordSQLiteLockConflict(errors.New("validation failed"))

	stats := GetDatabaseRuntimeStats()
	require.Equal(t, int64(2), stats.SQLiteLockConflicts)
}
