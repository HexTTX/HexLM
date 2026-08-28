/******************************************************************************
 *  File: internal/middleware/client_config_nonce_store_test.go
 *  Description: Unit tests for client_config_nonce_store module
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

package middleware

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func setupClientConfigNonceStoreTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	oldDB := core.DB
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared&_pragma=busy_timeout(5000)"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.ClientConfigNonce{}))
	core.DB = db
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		core.DB = oldDB
	})
	return db
}

func TestCheckAndStoreClientConfigNonceRejectsDuplicate(t *testing.T) {
	setupClientConfigNonceStoreTestDB(t)
	now := time.Date(2026, time.July, 15, 0, 0, 0, 0, time.UTC)

	stored, err := CheckAndStoreClientConfigNonce(context.Background(), core.DB, "app-nonce-store", "nonce-duplicate", now)
	require.NoError(t, err)
	require.True(t, stored)

	stored, err = CheckAndStoreClientConfigNonce(context.Background(), core.DB, "app-nonce-store", "nonce-duplicate", now)
	require.NoError(t, err)
	require.False(t, stored)
}

func TestCheckAndStoreClientConfigNonceAllowsExpiredHashReuse(t *testing.T) {
	db := setupClientConfigNonceStoreTestDB(t)
	now := time.Date(2026, time.July, 15, 0, 0, 0, 0, time.UTC)

	stored, err := CheckAndStoreClientConfigNonce(context.Background(), core.DB, "app-nonce-expiry", "nonce-expiry", now)
	require.NoError(t, err)
	require.True(t, stored)
	require.NoError(t, db.Model(&models.ClientConfigNonce{}).
		Where("app_id = ?", "app-nonce-expiry").
		Update("expires_at", now.Add(-time.Second)).Error)

	stored, err = CheckAndStoreClientConfigNonce(context.Background(), core.DB, "app-nonce-expiry", "nonce-expiry", now)
	require.NoError(t, err)
	require.True(t, stored)
}

func TestCheckAndStoreClientConfigNonceAllowsOnlyOneConcurrentInsert(t *testing.T) {
	db := setupClientConfigNonceStoreTestDB(t)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(4)

	const attempts = 32
	now := time.Date(2026, time.July, 15, 0, 0, 0, 0, time.UTC)
	results := make(chan bool, attempts)
	errs := make(chan error, attempts)
	start := make(chan struct{})
	var waitGroup sync.WaitGroup
	for range attempts {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			<-start
			stored, err := CheckAndStoreClientConfigNonce(context.Background(), core.DB, "app-nonce-concurrent", "nonce-concurrent", now)
			results <- stored
			errs <- err
		}()
	}
	close(start)
	waitGroup.Wait()
	close(results)
	close(errs)

	successes := 0
	for stored := range results {
		if stored {
			successes++
		}
	}
	for err := range errs {
		require.NoError(t, err)
	}
	require.Equal(t, 1, successes)
}

func TestInsertClientConfigNonceUsesDialectSpecificAtomicSQL(t *testing.T) {
	now := time.Date(2026, time.July, 15, 0, 0, 0, 0, time.UTC)
	record := models.ClientConfigNonce{
		ID:        "nonce-record-id",
		AppID:     "app-dialect",
		NonceHash: "nonce-hash",
		ExpiresAt: now.Add(ClientConfigNonceTTL),
		CreatedAt: now,
	}

	t.Run("mysql uses insert ignore", func(t *testing.T) {
		db, err := gorm.Open(mysql.New(mysql.Config{
			DSN:                       "root:password@tcp(127.0.0.1:1)/hexlm",
			SkipInitializeWithVersion: true,
		}), &gorm.Config{DryRun: true, DisableAutomaticPing: true, SkipDefaultTransaction: true})
		require.NoError(t, err)

		result := insertClientConfigNonce(db, &record)
		require.NoError(t, result.Error)
		require.Contains(t, result.Statement.SQL.String(), "INSERT IGNORE INTO client_config_nonces")
		require.NotContains(t, result.Statement.SQL.String(), "ON CONFLICT")
	})

	t.Run("postgres uses conflict do nothing", func(t *testing.T) {
		sqlDB, err := sql.Open("pgx", "host=127.0.0.1 port=1 user=postgres password=password dbname=hexlm sslmode=disable")
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })

		db, err := gorm.Open(postgres.New(postgres.Config{
			Conn:                 sqlDB,
			PreferSimpleProtocol: true,
		}), &gorm.Config{DryRun: true, DisableAutomaticPing: true, SkipDefaultTransaction: true})
		require.NoError(t, err)

		result := insertClientConfigNonce(db, &record)
		require.NoError(t, result.Error)
		require.Contains(t, result.Statement.SQL.String(), "ON CONFLICT (\"app_id\",\"nonce_hash\") DO NOTHING")
	})

	t.Run("sqlite uses conflict do nothing", func(t *testing.T) {
		db := setupClientConfigNonceStoreTestDB(t)
		result := insertClientConfigNonce(db.Session(&gorm.Session{DryRun: true}), &record)
		require.NoError(t, result.Error)
		require.Contains(t, result.Statement.SQL.String(), "ON CONFLICT (`app_id`,`nonce_hash`) DO NOTHING")
	})
}

func TestCleanupExpiredClientConfigNoncesDrainsMoreThanThreeBatches(t *testing.T) {
	db := setupClientConfigNonceStoreTestDB(t)
	now := time.Date(2026, time.July, 15, 0, 0, 0, 0, time.UTC)
	const batchCount = 4
	records := make([]models.ClientConfigNonce, ClientConfigNonceCleanupBatchSize*batchCount+1)
	for index := range records {
		records[index] = models.ClientConfigNonce{
			AppID:     "app-nonce-cleanup",
			NonceHash: fmt.Sprintf("%064d", index),
			ExpiresAt: now.Add(-time.Minute),
			CreatedAt: now.Add(-2 * time.Minute),
		}
	}
	require.NoError(t, db.CreateInBatches(&records, 100).Error)

	cleanupResult, err := CleanupExpiredClientConfigNonces(context.Background(), core.DB, now)
	require.NoError(t, err)
	require.EqualValues(t, len(records), cleanupResult.Deleted)
	require.Equal(t, batchCount+1, cleanupResult.Batches)
	require.False(t, cleanupResult.Backlog)
	require.Positive(t, cleanupResult.Duration)
	require.LessOrEqual(t, cleanupResult.Duration, ClientConfigNonceCleanupTimeBudget)

	var remaining int64
	require.NoError(t, db.Model(&models.ClientConfigNonce{}).Count(&remaining).Error)
	require.Zero(t, remaining)
}

func TestCleanupExpiredClientConfigNoncesReportsBacklogWhenItsDeadlineExpires(t *testing.T) {
	db := setupClientConfigNonceStoreTestDB(t)
	now := time.Date(2026, time.July, 15, 0, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&models.ClientConfigNonce{
		ID:        "nonce-expired-before-cleanup",
		AppID:     "app-nonce-cleanup-timeout",
		NonceHash: "cleanup-timeout-hash",
		ExpiresAt: now.Add(-time.Minute),
		CreatedAt: now.Add(-2 * time.Minute),
	}).Error)

	result, err := cleanupExpiredClientConfigNonces(context.Background(), db, now, 0)
	require.NoError(t, err)
	require.True(t, result.Backlog)
	require.Zero(t, result.Deleted)
}

func TestClientConfigNonceCleanupLifecycleIsRestartable(t *testing.T) {
	db := setupClientConfigNonceStoreTestDB(t)
	t.Cleanup(func() {
		StopClientConfigNonceCleanupTask()
		_ = WaitClientConfigNonceCleanupTask(context.Background())
	})

	StartClientConfigNonceCleanupTask(db)
	clientConfigNonceCleanupMu.Lock()
	firstTask := clientConfigNonceCleanupTask
	clientConfigNonceCleanupMu.Unlock()
	require.NotNil(t, firstTask)
	StartClientConfigNonceCleanupTask(db)
	clientConfigNonceCleanupMu.Lock()
	require.Same(t, firstTask, clientConfigNonceCleanupTask, "repeated start must retain one worker")
	clientConfigNonceCleanupMu.Unlock()

	StopClientConfigNonceCleanupTask()
	require.NoError(t, WaitClientConfigNonceCleanupTask(nil)) //nolint:staticcheck // verifies nil context normalization

	StartClientConfigNonceCleanupTask(db)
	clientConfigNonceCleanupMu.Lock()
	secondTask := clientConfigNonceCleanupTask
	clientConfigNonceCleanupMu.Unlock()
	require.NotNil(t, secondTask)
	require.NotSame(t, firstTask, secondTask, "a stopped worker must be replaceable")

	StopClientConfigNonceCleanupTask()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	require.NoError(t, WaitClientConfigNonceCleanupTask(ctx))
}
