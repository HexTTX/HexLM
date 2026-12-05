/******************************************************************************
 *  File: internal/kit/queue/sqlite.go
 *  Description: queue module for sqlite, providing SQLiteQueue
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-04
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package queue

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// defaultPollInterval 是 SQLite 驱动轮询 pending 任务的基础间隔。
const defaultPollInterval = 500 * time.Millisecond

const (
	maxSQLitePollInterval = 5 * time.Second
	maxSQLiteRetryBackoff = 30 * time.Second
)

const (
	queueStatusPredicate   = "status = ?"
	queueIDStatusPredicate = "id = ? AND status = ?"
)

// errNoHandler 表示未设置任务处理函数。
var errNoHandler = errors.New("queue: handler not set, call Start first")

// SQLiteQueue 是基于 GORM 的持久化队列驱动。
//   - 任务持久化在 queue_tasks 表中，进程重启后自动恢复
//   - 支持失败重试（根据 Task.MaxRetry）
//   - worker 通过轮询 pending 任务来消费
type SQLiteQueue struct {
	db             *gorm.DB
	pollInterval   time.Duration
	handler        atomic.Value // stores func(Task) error
	stopped        int32
	stopCh         chan struct{}
	wg             sync.WaitGroup
	mu             sync.Mutex
	started        bool
	retryNotBefore map[string]time.Time
}

// NewSQLiteQueue 创建一个基于 GORM 的持久化队列。
func NewSQLiteQueue(db *gorm.DB, pollInterval time.Duration) *SQLiteQueue {
	if pollInterval <= 0 {
		pollInterval = defaultPollInterval
	}
	return &SQLiteQueue{
		db:             db,
		pollInterval:   pollInterval,
		stopCh:         make(chan struct{}),
		retryNotBefore: make(map[string]time.Time),
	}
}

// Enqueue 将任务持久化写入数据库。
func (q *SQLiteQueue) Enqueue(task Task) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if atomic.LoadInt32(&q.stopped) == 1 {
		return errQueueStopped
	}
	payloadStr := ""
	if len(task.Payload) > 0 {
		payloadStr = string(task.Payload)
	}
	taskID := strings.TrimSpace(task.ID)
	if taskID == "" {
		taskID = uuid.NewString()
	}
	createdAt := task.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now()
	}
	record := models.QueueTask{
		ID:         taskID,
		Type:       task.Type,
		Payload:    payloadStr,
		MaxRetry:   task.MaxRetry,
		RetryCount: 0,
		Status:     string(TaskStatusPending),
		CreatedAt:  createdAt,
		UpdatedAt:  createdAt,
	}
	return q.db.Create(&record).Error
}

// Start 启动 n 个 worker goroutine。
func (q *SQLiteQueue) Start(n int, handler func(Task) error) error {
	if handler == nil {
		return errNoHandler
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if atomic.LoadInt32(&q.stopped) == 1 {
		return errQueueStopped
	}
	if q.started {
		return errQueueStarted
	}
	q.started = true
	q.handler.Store(handler)
	if n <= 0 {
		n = 1
	}
	if err := q.recoverProcessing(); err != nil {
		q.started = false
		return fmt.Errorf("queue: recover processing tasks: %w", err)
	}
	for i := 0; i < n; i++ {
		q.wg.Add(1)
		go q.worker()
	}
	return nil
}

// recoverProcessing 恢复启动前遗留的 processing 任务为 pending。
func (q *SQLiteQueue) recoverProcessing() error {
	return q.db.Model(&models.QueueTask{}).
		Where(queueStatusPredicate, string(TaskStatusProcessing)).
		Updates(map[string]interface{}{
			"status":     string(TaskStatusPending),
			"updated_at": time.Now(),
		}).Error
}

func (q *SQLiteQueue) worker() {
	defer q.wg.Done()
	handler := q.handler.Load().(func(Task) error)
	interval := q.pollInterval
	timer := time.NewTimer(interval)
	defer timer.Stop()

	for {
		select {
		case <-q.stopCh:
			return
		case <-timer.C:
			ranWork, earliestWake := q.processBatch(handler)
			interval = nextSQLitePollInterval(q.pollInterval, interval, ranWork)
			sleepFor := interval
			if !ranWork && !earliestWake.IsZero() {
				// Wake up on time when a deferred retry matures without keeping the base 500ms poll loop hot.
				if untilWake := time.Until(earliestWake); untilWake > 0 && untilWake < sleepFor {
					sleepFor = untilWake
				}
			}
			timer.Reset(sleepFor)
		}
	}
}

func nextSQLitePollInterval(base, current time.Duration, hadWork bool) time.Duration {
	if hadWork {
		return base
	}
	if current >= maxSQLitePollInterval {
		return maxSQLitePollInterval
	}
	next := current * 2
	if next > maxSQLitePollInterval {
		return maxSQLitePollInterval
	}
	return next
}

func (q *SQLiteQueue) processBatch(handler func(Task) error) (ranWork bool, earliestWake time.Time) {
	if atomic.LoadInt32(&q.stopped) == 1 {
		return false, time.Time{}
	}
	deferredIDs, earliestWake := q.deferredTaskSnapshot(time.Now())
	tasks, err := q.fetchPendingExcluding(deferredIDs)
	if err != nil {
		log.Printf("[queue] fetch pending tasks: %v", err)
		return false, earliestWake
	}
	for _, record := range tasks {
		if atomic.LoadInt32(&q.stopped) == 1 {
			return false, time.Time{}
		}
		if q.isRetryDeferred(record.ID, time.Now()) {
			continue
		}
		ranWork = true
		if err := q.processOne(record, handler); err != nil {
			log.Printf("[queue] process task %s: %v", record.ID, err)
		}
	}
	_, earliestWake = q.deferredTaskSnapshot(time.Now())
	return ranWork, earliestWake
}

func (q *SQLiteQueue) deferredTaskSnapshot(now time.Time) ([]string, time.Time) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.retryNotBefore) == 0 {
		return nil, time.Time{}
	}
	deferredIDs := make([]string, 0, len(q.retryNotBefore))
	var earliestWake time.Time
	for id, until := range q.retryNotBefore {
		if !now.Before(until) {
			delete(q.retryNotBefore, id)
			continue
		}
		deferredIDs = append(deferredIDs, id)
		if earliestWake.IsZero() || until.Before(earliestWake) {
			earliestWake = until
		}
	}
	return deferredIDs, earliestWake
}

func (q *SQLiteQueue) isRetryDeferred(taskID string, now time.Time) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	until, ok := q.retryNotBefore[taskID]
	if !ok {
		return false
	}
	if now.Before(until) {
		return true
	}
	delete(q.retryNotBefore, taskID)
	return false
}

func (q *SQLiteQueue) nextRetryBackoff(retryCount int) time.Duration {
	if retryCount < 1 {
		retryCount = 1
	}
	delay := q.pollInterval
	for i := 0; i < retryCount; i++ {
		if delay >= maxSQLiteRetryBackoff/2 {
			delay = maxSQLiteRetryBackoff
			break
		}
		delay *= 2
	}
	return kit.JitterDuration(delay, 0.20)
}

func (q *SQLiteQueue) fetchPending() ([]models.QueueTask, error) {
	deferredIDs, _ := q.deferredTaskSnapshot(time.Now())
	return q.fetchPendingExcluding(deferredIDs)
}

func (q *SQLiteQueue) fetchPendingExcluding(deferredIDs []string) ([]models.QueueTask, error) {
	var tasks []models.QueueTask
	query := q.db.Model(&models.QueueTask{}).
		Where(queueStatusPredicate, string(TaskStatusPending))
	if len(deferredIDs) > 0 {
		query = query.Where("id NOT IN ?", deferredIDs)
	}
	err := query.
		Order("created_at ASC").
		Limit(10).
		Find(&tasks).Error
	if err != nil {
		return nil, err
	}
	return tasks, nil
}

func (q *SQLiteQueue) processOne(record models.QueueTask, handler func(Task) error) error {
	task := Task{
		ID:        record.ID,
		Type:      record.Type,
		MaxRetry:  record.MaxRetry,
		CreatedAt: record.CreatedAt,
	}
	if record.Payload != "" {
		task.Payload = json.RawMessage(record.Payload)
	}
	now := time.Now()

	// Claim only a task that is still pending. Other workers may have read the
	// same record before this update, but only one may run its handler.
	claim := q.db.Model(&models.QueueTask{}).Where(queueIDStatusPredicate, record.ID, string(TaskStatusPending)).Updates(map[string]interface{}{
		"status":     string(TaskStatusProcessing),
		"updated_at": now,
	})
	if claim.Error != nil {
		return fmt.Errorf("claim task: %w", claim.Error)
	}
	if claim.RowsAffected == 0 {
		return nil
	}

	err := handler(task)

	q.mu.Lock()
	defer q.mu.Unlock()

	updates := taskOutcomeUpdates(record, err, now)
	if updates["status"] == string(TaskStatusPending) {
		if q.retryNotBefore == nil {
			q.retryNotBefore = make(map[string]time.Time)
		}
		q.retryNotBefore[record.ID] = time.Now().Add(q.nextRetryBackoff(record.RetryCount + 1))
	} else {
		delete(q.retryNotBefore, record.ID)
	}
	result := q.db.Model(&models.QueueTask{}).Where(queueIDStatusPredicate, record.ID, string(TaskStatusProcessing)).Updates(updates)
	if result.Error != nil {
		return fmt.Errorf("persist task outcome: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return fmt.Errorf("task outcome superseded")
	}
	return nil
}

func taskOutcomeUpdates(record models.QueueTask, handlerErr error, now time.Time) map[string]interface{} {
	updates := map[string]interface{}{"updated_at": now}
	if handlerErr == nil {
		updates["status"] = string(TaskStatusDone)
		updates["completed_at"] = now
		return updates
	}
	newRetryCount := record.RetryCount + 1
	updates["retry_count"] = newRetryCount
	updates["last_error"] = handlerErr.Error()
	if newRetryCount <= record.MaxRetry {
		updates["status"] = string(TaskStatusPending)
		return updates
	}
	updates["status"] = string(TaskStatusFailed)
	updates["completed_at"] = now
	return updates
}

// Shutdown 优雅关闭。
func (q *SQLiteQueue) Shutdown() error {
	q.mu.Lock()
	if atomic.LoadInt32(&q.stopped) == 1 {
		q.mu.Unlock()
		q.wg.Wait()
		return nil
	}
	atomic.StoreInt32(&q.stopped, 1)
	close(q.stopCh)
	q.mu.Unlock()
	q.wg.Wait()
	return nil
}

// Len 返回 pending 任务数量。
func (q *SQLiteQueue) Len() int {
	var count int64
	err := q.db.Model(&models.QueueTask{}).
		Where(queueStatusPredicate, string(TaskStatusPending)).
		Count(&count).Error
	if err != nil {
		log.Printf("[queue] Len: %v", err)
		return 0
	}
	return int(count)
}

// compile-time 接口检查
var _ Queue = (*MemoryQueue)(nil)
var _ Queue = (*SQLiteQueue)(nil)
