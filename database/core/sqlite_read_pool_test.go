package core

import (
	"path/filepath"
	"testing"
	"time"

	"hexlm/config"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestSQLiteReadPoolAllowsConcurrentReadsDuringOpenWriteTransaction(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "split-pool.db")
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
	require.NoError(t, err)
	t.Cleanup(func() { closeDatabase(db) })

	require.NoError(t, configureDatabaseRuntime(db, config.DatabaseConfig{
		Type:                "sqlite",
		Path:                dbPath,
		SQLiteMaxOpenConns:  1,
		SQLiteJournalMode:   "WAL",
		SQLiteBusyTimeoutMS: 2000,
		SQLiteCacheSize:     -4000,
	}))
	_, isSplit := db.Config.ConnPool.(*sqliteReadWritePool)
	require.True(t, isSplit, "file-backed WAL sqlite must attach a split read pool")

	require.NoError(t, db.Exec("CREATE TABLE items (id INTEGER PRIMARY KEY, name TEXT)").Error)
	require.NoError(t, db.Exec("INSERT INTO items (id, name) VALUES (1, 'committed')").Error)

	// Hold the sole writer connection open inside a write transaction.
	tx := db.Begin()
	require.NoError(t, tx.Error)
	require.NoError(t, tx.Exec("INSERT INTO items (id, name) VALUES (2, 'uncommitted')").Error)

	// Without a separate read pool, a SELECT on db would deadlock until tx commits because
	// writer MaxOpenConns is 1. With the read pool, SELECT completes immediately.
	type readResult struct {
		count int64
		err   error
	}
	done := make(chan readResult, 1)
	go func() {
		var count int64
		err := db.Raw("SELECT COUNT(*) FROM items").Scan(&count).Error
		done <- readResult{count: count, err: err}
	}()

	select {
	case res := <-done:
		require.NoError(t, res.err)
		require.Equal(t, int64(1), res.count, "read pool should see committed snapshot without blocking on open writer tx")
	case <-time.After(time.Second):
		_ = tx.Rollback()
		t.Fatal("SELECT blocked behind active write transaction instead of using sqlite read pool")
	}

	require.NoError(t, tx.Commit().Error)

	// Immediately after commit, WAL makes the new row visible to the read pool.
	var afterCommit int64
	require.NoError(t, db.Raw("SELECT COUNT(*) FROM items").Scan(&afterCommit).Error)
	require.Equal(t, int64(2), afterCommit)
}

func TestShouldRouteToSQLiteReadPool(t *testing.T) {
	require.True(t, shouldRouteToSQLiteReadPool("SELECT * FROM end_users WHERE app_id = ?"))
	require.True(t, shouldRouteToSQLiteReadPool("  with cte as (select 1) select * from cte"))
	require.False(t, shouldRouteToSQLiteReadPool("INSERT INTO end_users VALUES (?) RETURNING id"))
	require.False(t, shouldRouteToSQLiteReadPool("SELECT * FROM apps WHERE app_id = ? FOR UPDATE"))
	require.False(t, shouldRouteToSQLiteReadPool("PRAGMA journal_mode"))
	require.False(t, shouldRouteToSQLiteReadPool("UPDATE end_users SET level = 1"))
}
