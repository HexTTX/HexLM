/******************************************************************************
 *  File: internal/middleware/client_config_nonce_store.go
 *  Description: HTTP middleware for client / configuration / nonce, providing ClientConfigNonceCleanupResult and related types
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
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sync"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

const (
	ClientConfigNonceTTL               = 5 * time.Minute
	ClientConfigNonceCleanupInterval   = 5 * time.Minute
	ClientConfigNonceCleanupBatchSize  = 1000
	ClientConfigNonceCleanupTimeBudget = 2 * time.Second
)

// ClientConfigNonceCleanupResult describes a bounded cleanup run. Backlog is
// true when the run consumed its time budget before confirming the expiry set
// was empty, so operators can distinguish a quiet run from a deferred backlog.
type ClientConfigNonceCleanupResult struct {
	Deleted  int64
	Batches  int
	Backlog  bool
	Duration time.Duration
}

// CheckAndStoreClientConfigNonce atomically consumes a nonce for the public
// client configuration endpoint. A false result means the nonce is replayed.
func CheckAndStoreClientConfigNonce(ctx context.Context, db *gorm.DB, appID, nonce string, now time.Time) (bool, error) {
	if db == nil {
		return false, errors.New("database unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	nonceHash := clientConfigNonceHash(appID, nonce)
	nonceDB := db.WithContext(ctx).Session(&gorm.Session{Logger: logger.Default.LogMode(logger.Silent)})
	record := models.ClientConfigNonce{
		ID:        uuid.NewString(),
		AppID:     appID,
		NonceHash: nonceHash,
		ExpiresAt: now.Add(ClientConfigNonceTTL),
		CreatedAt: now,
	}

	result := insertClientConfigNonce(nonceDB, &record)
	if result.Error != nil {
		return false, result.Error
	}
	if result.RowsAffected == 1 {
		return true, nil
	}

	// A conflict normally means replay. Only an expired conflicting record is
	// removed, then insertion is retried once. This avoids MySQL gap locks for
	// the common no-record case while retaining atomic unique-key arbitration.
	deleteResult := nonceDB.Where("app_id = ? AND nonce_hash = ? AND expires_at <= ?", appID, nonceHash, now).
		Delete(&models.ClientConfigNonce{})
	if deleteResult.Error != nil {
		return false, deleteResult.Error
	}
	if deleteResult.RowsAffected == 0 {
		return false, nil
	}

	result = insertClientConfigNonce(nonceDB, &record)
	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected == 1, nil
}

// insertClientConfigNonce performs the dialect-specific insert that makes the
// affected-row count unambiguous. MySQL's INSERT IGNORE reports one row only
// for a new record, while SQLite and PostgreSQL use ON CONFLICT DO NOTHING.
func insertClientConfigNonce(db *gorm.DB, record *models.ClientConfigNonce) *gorm.DB {
	if db.Name() == "mysql" {
		return db.Exec(
			"INSERT IGNORE INTO client_config_nonces (id, app_id, nonce_hash, expires_at, created_at) VALUES (?, ?, ?, ?, ?)",
			record.ID,
			record.AppID,
			record.NonceHash,
			record.ExpiresAt,
			record.CreatedAt,
		)
	}
	return db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "app_id"}, {Name: "nonce_hash"}},
		DoNothing: true,
	}).Create(record)
}

// CleanupExpiredClientConfigNonces removes expired nonce records until the
// expiry set is empty or its time budget is exhausted. Reuse checks also
// remove their own expired record transactionally.
func CleanupExpiredClientConfigNonces(ctx context.Context, db *gorm.DB, now time.Time) (ClientConfigNonceCleanupResult, error) {
	return cleanupExpiredClientConfigNonces(ctx, db, now, ClientConfigNonceCleanupTimeBudget)
}

func cleanupExpiredClientConfigNonces(ctx context.Context, db *gorm.DB, now time.Time, timeBudget time.Duration) (result ClientConfigNonceCleanupResult, err error) {
	startedAt := time.Now()
	defer func() { result.Duration = time.Since(startedAt) }()

	if db == nil {
		return result, errors.New("database unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	cleanupCtx, cancel := context.WithTimeout(ctx, timeBudget)
	defer cancel()

	for {
		if err := cleanupCtx.Err(); err != nil {
			if ctx.Err() != nil {
				return result, ctx.Err()
			}
			result.Backlog = true
			return result, nil
		}

		var ids []string
		if err := db.WithContext(cleanupCtx).Model(&models.ClientConfigNonce{}).
			Where("expires_at <= ?", now).
			Order("expires_at ASC").
			Limit(ClientConfigNonceCleanupBatchSize).
			Pluck("id", &ids).Error; err != nil {
			return result, err
		}
		if len(ids) == 0 {
			return result, nil
		}

		deleteResult := db.WithContext(cleanupCtx).
			Where("id IN ? AND expires_at <= ?", ids, now).
			Delete(&models.ClientConfigNonce{})
		if deleteResult.Error != nil {
			return result, deleteResult.Error
		}
		result.Deleted += deleteResult.RowsAffected
		result.Batches++
	}
}

func clientConfigNonceHash(appID, nonce string) string {
	sum := sha256.Sum256([]byte(appID + "\x00" + nonce))
	return hex.EncodeToString(sum[:])
}

// StartClientConfigNonceCleanupTask starts time-bounded expiration cleanup after
// the database-backed application schedulers are available.
func StartClientConfigNonceCleanupTask(db *gorm.DB) {
	clientConfigNonceCleanupMu.Lock()
	if clientConfigNonceCleanupTask != nil {
		clientConfigNonceCleanupMu.Unlock()
		return
	}
	task := &clientConfigNonceCleanupControl{stop: make(chan struct{}), done: make(chan struct{})}
	clientConfigNonceCleanupTask = task
	clientConfigNonceCleanupMu.Unlock()

	go func() {
		defer func() {
			clientConfigNonceCleanupMu.Lock()
			close(task.done)
			if clientConfigNonceCleanupTask == task {
				clientConfigNonceCleanupTask = nil
			}
			clientConfigNonceCleanupMu.Unlock()
		}()
		ticker := time.NewTicker(ClientConfigNonceCleanupInterval)
		defer ticker.Stop()
		for {
			select {
			case <-task.stop:
				return
			case <-ticker.C:
				select {
				case <-task.stop:
					return
				default:
				}
				result, err := CleanupExpiredClientConfigNonces(context.Background(), db, time.Now())
				if err != nil {
					kit.Logger.Error("failed to clean expired client configuration nonces", zap.Error(err))
					continue
				}
				if result.Deleted > 0 || result.Backlog {
					kit.Logger.Info("cleaned expired client configuration nonces",
						zap.Int64("deleted", result.Deleted),
						zap.Int("batches", result.Batches),
						zap.Bool("backlog_remaining", result.Backlog),
						zap.Duration("duration", result.Duration),
					)
				}
			}
		}
	}()
}

type clientConfigNonceCleanupControl struct {
	stop     chan struct{}
	done     chan struct{}
	stopOnce sync.Once
}

var (
	clientConfigNonceCleanupMu   sync.Mutex
	clientConfigNonceCleanupTask *clientConfigNonceCleanupControl
)

func StopClientConfigNonceCleanupTask() {
	clientConfigNonceCleanupMu.Lock()
	task := clientConfigNonceCleanupTask
	clientConfigNonceCleanupMu.Unlock()
	if task != nil {
		task.stopOnce.Do(func() { close(task.stop) })
	}
}

func WaitClientConfigNonceCleanupTask(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}

	clientConfigNonceCleanupMu.Lock()
	task := clientConfigNonceCleanupTask
	clientConfigNonceCleanupMu.Unlock()
	if task == nil {
		return nil
	}
	select {
	case <-task.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
