package services

import (
	"context"
	"sync"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	loginLogBatcherName      = "login_log_batcher"
	loginLogBatchSize        = 32
	loginLogBatchFlushWindow = 200 * time.Millisecond
	loginLogBatchQueueCap    = 1024
)

type loginLogBatcher struct {
	db       *gorm.DB
	entries  chan models.LoginLog
	stopChan chan struct{}
	done     chan struct{}
	stopOnce sync.Once
}

var (
	loginLogBatcherMu     sync.RWMutex
	activeLoginLogBatcher *loginLogBatcher
)

func newLoginLogBatcher(db *gorm.DB, queueCap int) *loginLogBatcher {
	if queueCap <= 0 {
		queueCap = loginLogBatchQueueCap
	}
	return &loginLogBatcher{
		db:       db,
		entries:  make(chan models.LoginLog, queueCap),
		stopChan: make(chan struct{}),
		done:     make(chan struct{}),
	}
}

// StartLoginLogBatcher launches the background micro-batch writer for terminal login logs.
func StartLoginLogBatcher() {
	batcher := newLoginLogBatcher(nil, loginLogBatchQueueCap)
	if !serviceSchedulerWaits.begin(loginLogBatcherName, batcher.stop) {
		return
	}
	loginLogBatcherMu.Lock()
	activeLoginLogBatcher = batcher
	loginLogBatcherMu.Unlock()
	go func() {
		defer func() {
			loginLogBatcherMu.Lock()
			if activeLoginLogBatcher == batcher {
				activeLoginLogBatcher = nil
			}
			loginLogBatcherMu.Unlock()
			serviceSchedulerWaits.finish(loginLogBatcherName)
		}()
		batcher.run()
	}()
}

// StopLoginLogBatcher signals the micro-batch writer to drain and stop.
func StopLoginLogBatcher() {
	serviceSchedulerWaits.stop(loginLogBatcherName)
}

// WaitLoginLogBatcher waits until all queued login logs have flushed to the database.
func WaitLoginLogBatcher(ctx context.Context) error {
	return serviceSchedulerWaits.wait(loginLogBatcherName, ctx)
}

func (b *loginLogBatcher) stop() {
	b.stopOnce.Do(func() { close(b.stopChan) })
}

func (b *loginLogBatcher) enqueue(entry models.LoginLog) bool {
	select {
	case <-b.stopChan:
		return false
	default:
	}
	select {
	case b.entries <- entry:
		return true
	default:
		return false
	}
}

func (b *loginLogBatcher) run() {
	defer close(b.done)
	ticker := time.NewTicker(loginLogBatchFlushWindow)
	defer ticker.Stop()

	batch := make([]models.LoginLog, 0, loginLogBatchSize)
	flush := func() {
		if len(batch) == 0 {
			return
		}
		b.writeBatch(batch)
		batch = batch[:0]
	}

	for {
		select {
		case entry := <-b.entries:
			batch = append(batch, entry)
			if len(batch) >= loginLogBatchSize {
				flush()
			}
		case <-ticker.C:
			flush()
		case <-b.stopChan:
			for {
				select {
				case entry := <-b.entries:
					batch = append(batch, entry)
					if len(batch) >= loginLogBatchSize {
						flush()
					}
				default:
					flush()
					return
				}
			}
		}
	}
}

func (b *loginLogBatcher) writeBatch(batch []models.LoginLog) {
	conn := b.db
	if conn == nil {
		conn = core.ActiveDB()
	}
	if conn == nil || len(batch) == 0 {
		return
	}
	if err := conn.CreateInBatches(batch, loginLogBatchSize).Error; err != nil && kit.Logger != nil {
		kit.Logger.Warn("batched login log write failed", zap.Int("count", len(batch)), zap.Error(err))
	}
}

func tryEnqueueLoginLog(db *gorm.DB, entry models.LoginLog) bool {
	loginLogBatcherMu.RLock()
	batcher := activeLoginLogBatcher
	loginLogBatcherMu.RUnlock()
	if batcher == nil {
		return false
	}
	// Only batch writes targeting the active runtime DB so isolated unit tests observe immediate writes.
	if db != nil && !isActiveRuntimeDB(db) {
		return false
	}
	return batcher.enqueue(entry)
}
