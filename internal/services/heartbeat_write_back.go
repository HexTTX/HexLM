package services

import (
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
	db        *gorm.DB
	sessionID string
	token     string
	ip        string
	at        time.Time
}

type heartbeatWriteBack struct {
	mu      sync.Mutex
	pending map[string]pendingHeartbeatWrite
	running bool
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
	if _, exists := buffer.pending[session.SessionID]; !exists && len(buffer.pending) >= heartbeatWriteBackCapacity {
		buffer.mu.Unlock()
		kit.RecordHeartbeatDiagnostic(kit.HeartbeatDiagnosticStageHandler, kit.HeartbeatDiagnosticReasonHandlerPersistenceQueueFull)
		return false
	}
	buffer.pending[session.SessionID] = pendingHeartbeatWrite{db: db, sessionID: session.SessionID, token: session.SessionToken, ip: session.IP, at: at}
	start := !buffer.running
	if start {
		buffer.running = true
	}
	buffer.mu.Unlock()
	if start {
		go buffer.run()
	}
	kit.RecordHeartbeatDiagnostic(kit.HeartbeatDiagnosticStageHandler, kit.HeartbeatDiagnosticReasonHandlerPersistenceEnqueued)
	return true
}

func (b *heartbeatWriteBack) run() {
	defer b.finishRun()
	for {
		write, ok := b.next()
		if !ok {
			return
		}
		if !b.flush(write) {
			if b.complete(write) {
				kit.RecordHeartbeatDiagnostic(kit.HeartbeatDiagnosticStageHandler, kit.HeartbeatDiagnosticReasonHandlerPersistenceFlushDropped)
			}
			continue
		}
		recordHeartbeatPersistedForSessionID(write.sessionID, write.at)
		b.complete(write)
		kit.RecordHeartbeatDiagnostic(kit.HeartbeatDiagnosticStageHandler, kit.HeartbeatDiagnosticReasonHandlerPersistenceFlushOK)
	}
}

func (b *heartbeatWriteBack) flush(write pendingHeartbeatWrite) bool {
	for attempt := 0; attempt < heartbeatWriteBackMaxAttempts; attempt++ {
		release, acquired := kit.TryAcquireSQLiteWriteAdmission()
		if acquired {
			err := write.db.Model(&models.Session{}).Where("session_id = ? AND status = ?", write.sessionID, models.SessionStatusOnline).Updates(map[string]interface{}{
				"last_heartbeat_at": write.at,
				"ip":                write.ip,
			}).Error
			release()
			if err == nil {
				return true
			}
			kit.RecordHeartbeatDiagnostic(kit.HeartbeatDiagnosticStageHandler, kit.HeartbeatDiagnosticReasonHandlerPersistenceFlushError)
		}
		if attempt+1 < heartbeatWriteBackMaxAttempts {
			time.Sleep(heartbeatWriteBackInitialRetryDelay << attempt)
		}
	}
	return false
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
	b.running = false
	start := len(b.pending) > 0
	if start {
		b.running = true
	}
	b.mu.Unlock()
	if start {
		go b.run()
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
