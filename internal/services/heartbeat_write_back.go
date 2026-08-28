/******************************************************************************
 *  File: internal/services/heartbeat_write_back.go
 *  Description: Business service for heartbeat write back, providing pendingHeartbeatWrite and related types
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-16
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
	"context"
	"sync"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"gorm.io/gorm"
)

const (
	heartbeatWriteBackCapacity          = 4096
	heartbeatWriteBackMaxAttempts       = 5
	heartbeatWriteBackInitialRetryDelay = 25 * time.Millisecond
)

type pendingHeartbeatWrite struct {
	db         *gorm.DB
	sessionID  string
	token      string
	ip         string
	at         time.Time
	enqueuedAt time.Time
}

type HeartbeatWriteBackSnapshot struct {
	PendingCount       int   `json:"pending_count"`
	OldestPendingAgeMS int64 `json:"oldest_pending_age_ms"`
	Running            bool  `json:"running"`
}

type heartbeatWriteBackResult uint8

const (
	heartbeatWriteBackResultFailed heartbeatWriteBackResult = iota
	heartbeatWriteBackResultPersisted
	heartbeatWriteBackResultCancelled
)

type heartbeatWriteBack struct {
	mu       sync.Mutex
	pending  map[string]pendingHeartbeatWrite
	running  bool
	stopping bool
	runDone  chan struct{}
	runCtx   context.Context
	cancel   context.CancelFunc
}

var globalHeartbeatWriteBack = heartbeatWriteBack{
	pending: make(map[string]pendingHeartbeatWrite),
}

func deferHeartbeatPersistence(db *gorm.DB, session *models.Session, at time.Time) bool {
	if db == nil || session == nil || session.SessionID == "" || at.IsZero() {
		return false
	}

	buffer := &globalHeartbeatWriteBack
	buffer.mu.Lock()
	if buffer.stopping {
		buffer.mu.Unlock()
		return false
	}
	if _, exists := buffer.pending[session.SessionID]; !exists && len(buffer.pending) >= heartbeatWriteBackCapacity {
		buffer.mu.Unlock()
		kit.RecordHeartbeatDiagnostic(kit.HeartbeatDiagnosticStageHandler, kit.HeartbeatDiagnosticReasonHandlerPersistenceQueueFull)
		return false
	}
	enqueuedAt := time.Now()
	if current, exists := buffer.pending[session.SessionID]; exists && !current.enqueuedAt.IsZero() {
		enqueuedAt = current.enqueuedAt
	}
	buffer.pending[session.SessionID] = pendingHeartbeatWrite{db: db, sessionID: session.SessionID, token: session.SessionToken, ip: session.IP, at: at, enqueuedAt: enqueuedAt}
	start := !buffer.running
	if start {
		buffer.startRunLocked()
	}
	buffer.mu.Unlock()
	if start {
		go buffer.run()
	}
	kit.RecordHeartbeatDiagnostic(kit.HeartbeatDiagnosticStageHandler, kit.HeartbeatDiagnosticReasonHandlerPersistenceEnqueued)
	return true
}

func GetHeartbeatWriteBackSnapshot(now time.Time) HeartbeatWriteBackSnapshot {
	buffer := &globalHeartbeatWriteBack
	buffer.mu.Lock()
	defer buffer.mu.Unlock()

	snapshot := HeartbeatWriteBackSnapshot{PendingCount: len(buffer.pending), Running: buffer.running}
	for _, write := range buffer.pending {
		age := now.Sub(write.enqueuedAt)
		if !write.enqueuedAt.IsZero() && age > 0 && age.Milliseconds() > snapshot.OldestPendingAgeMS {
			snapshot.OldestPendingAgeMS = age.Milliseconds()
		}
	}
	return snapshot
}

// DrainDeferredHeartbeatPersistence waits for the accepted deferred writes to
// finish before the process closes its database connection. If the deadline
// expires, it cancels retries and waits for the worker to exit before returning.
func DrainDeferredHeartbeatPersistence(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}

	buffer := &globalHeartbeatWriteBack
	for {
		buffer.mu.Lock()
		if !buffer.running && len(buffer.pending) == 0 {
			buffer.mu.Unlock()
			return nil
		}
		done := buffer.runDone
		buffer.mu.Unlock()

		select {
		case <-done:
			continue
		case <-ctx.Done():
			buffer.stop()
			return ctx.Err()
		}
	}
}

func (b *heartbeatWriteBack) run() {
	defer b.finishRun()
	for {
		write, ok := b.next()
		if !ok {
			return
		}
		switch b.flush(write) {
		case heartbeatWriteBackResultPersisted:
			recordHeartbeatPersistedForSessionID(write.sessionID, write.at)
			b.complete(write)
			kit.RecordHeartbeatDiagnostic(kit.HeartbeatDiagnosticStageHandler, kit.HeartbeatDiagnosticReasonHandlerPersistenceFlushOK)
		case heartbeatWriteBackResultCancelled:
			b.complete(write)
			kit.RecordHeartbeatDiagnostic(kit.HeartbeatDiagnosticStageHandler, kit.HeartbeatDiagnosticReasonHandlerPersistenceFlushCancelled)
		default:
			if b.complete(write) {
				kit.RecordHeartbeatDiagnostic(kit.HeartbeatDiagnosticStageHandler, kit.HeartbeatDiagnosticReasonHandlerPersistenceFlushDropped)
			}
		}
	}
}

func (b *heartbeatWriteBack) flush(write pendingHeartbeatWrite) heartbeatWriteBackResult {
	for attempt := 0; attempt < heartbeatWriteBackMaxAttempts; attempt++ {
		result := b.flushAttempt(write)
		if result != heartbeatWriteBackResultFailed {
			return result
		}
		if attempt+1 < heartbeatWriteBackMaxAttempts {
			if !b.waitForRetry(heartbeatWriteBackInitialRetryDelay << attempt) {
				return heartbeatWriteBackResultFailed
			}
		}
	}
	return heartbeatWriteBackResultFailed
}

func (b *heartbeatWriteBack) flushAttempt(write pendingHeartbeatWrite) heartbeatWriteBackResult {
	if !b.isPending(write) {
		return heartbeatWriteBackResultCancelled
	}
	ctx, stopping := b.currentRunContext()
	if stopping {
		return heartbeatWriteBackResultFailed
	}
	release, acquired := kit.TryAcquireSQLiteWriteAdmission()
	if !acquired {
		return heartbeatWriteBackResultFailed
	}
	result := write.db.WithContext(ctx).Model(&models.Session{}).
		Where("session_id = ? AND status = ? AND last_heartbeat_at <= ?", write.sessionID, models.SessionStatusOnline, write.at).
		Updates(map[string]interface{}{"last_heartbeat_at": write.at, "ip": write.ip})
	release()
	if result.Error == nil && result.RowsAffected == 1 {
		return heartbeatWriteBackResultPersisted
	}
	if result.Error == nil {
		return heartbeatWriteBackResultCancelled
	}
	kit.RecordHeartbeatDiagnostic(kit.HeartbeatDiagnosticStageHandler, kit.HeartbeatDiagnosticReasonHandlerPersistenceFlushError)
	return heartbeatWriteBackResultFailed
}

func (b *heartbeatWriteBack) isPending(write pendingHeartbeatWrite) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	current, ok := b.pending[write.sessionID]
	return ok && current.at.Equal(write.at)
}

func discardDeferredHeartbeatPersistence(token string) {
	if token == "" {
		return
	}
	buffer := &globalHeartbeatWriteBack
	buffer.mu.Lock()
	defer buffer.mu.Unlock()
	for sessionID, write := range buffer.pending {
		if write.token == token {
			delete(buffer.pending, sessionID)
		}
	}
}

func (b *heartbeatWriteBack) finishRun() {
	b.mu.Lock()
	done := b.runDone
	b.running = false
	start := !b.stopping && len(b.pending) > 0
	if start {
		b.startRunLocked()
	}
	b.mu.Unlock()
	close(done)
	if start {
		go b.run()
	}
}

func (b *heartbeatWriteBack) startRunLocked() {
	b.running = true
	b.runDone = make(chan struct{})
	b.runCtx, b.cancel = context.WithCancel(context.Background())
}

func (b *heartbeatWriteBack) stop() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.stopping {
		return
	}
	b.stopping = true
	if b.cancel != nil {
		b.cancel()
	}
}

func (b *heartbeatWriteBack) currentRunContext() (context.Context, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.runCtx, b.stopping
}

func (b *heartbeatWriteBack) waitForRetry(delay time.Duration) bool {
	b.mu.Lock()
	ctx := b.runCtx
	stopping := b.stopping
	b.mu.Unlock()
	if stopping {
		return false
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		return false
	}
}

func (b *heartbeatWriteBack) next() (pendingHeartbeatWrite, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, write := range b.pending {
		return write, true
	}
	return pendingHeartbeatWrite{}, false
}

func (b *heartbeatWriteBack) complete(write pendingHeartbeatWrite) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if current, ok := b.pending[write.sessionID]; ok && current.at.Equal(write.at) {
		delete(b.pending, write.sessionID)
		return true
	}
	return false
}
