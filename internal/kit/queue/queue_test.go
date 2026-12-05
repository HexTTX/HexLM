/******************************************************************************
 *  File: internal/kit/queue/queue_test.go
 *  Description: Unit tests for queue module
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
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// ========== 内存队列测试 ==========

func TestMemoryQueue_EnqueueDequeue(t *testing.T) {
	q := NewMemoryQueue(10)
	defer func() {
		if err := q.Shutdown(); err != nil {
			t.Error(err)
		}
	}()

	var mu sync.Mutex
	received := make([]Task, 0)

	if err := q.Start(1, func(task Task) error {
		mu.Lock()
		received = append(received, task)
		mu.Unlock()
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	task := Task{ID: "test-1", Type: "test", MaxRetry: 0}
	if err := q.Enqueue(task); err != nil {
		t.Fatal(err)
	}

	time.Sleep(100 * time.Millisecond)

	mu.Lock()
	if len(received) != 1 {
		t.Fatalf("expected 1 task, got %d", len(received))
	}
	if received[0].ID != "test-1" {
		t.Fatalf("expected task ID 'test-1', got '%s'", received[0].ID)
	}
	mu.Unlock()
}

func TestMemoryQueue_EnqueueAfterShutdown(t *testing.T) {
	q := NewMemoryQueue(10)
	if err := q.Shutdown(); err != nil {
		t.Fatal(err)
	}

	err := q.Enqueue(Task{ID: "test", Type: "test"})
	if err != errQueueStopped {
		t.Fatalf("expected errQueueStopped, got %v", err)
	}
}

func TestMemoryQueue_Len(t *testing.T) {
	q := NewMemoryQueue(10)
	defer func() {
		if err := q.Shutdown(); err != nil {
			t.Error(err)
		}
	}()

	length := q.Len()
	if length != 0 {
		t.Fatalf("expected 0, got %d", length)
	}

	if err := q.Enqueue(Task{ID: "test-1", Type: "test"}); err != nil {
		t.Fatal(err)
	}
	if err := q.Enqueue(Task{ID: "test-2", Type: "test"}); err != nil {
		t.Fatal(err)
	}

	length = q.Len()
	if length != 2 {
		t.Fatalf("expected 2, got %d", length)
	}
}

func TestMemoryQueue_ConcurrentSafe(t *testing.T) {
	q := NewMemoryQueue(100)
	defer func() {
		if err := q.Shutdown(); err != nil {
			t.Error(err)
		}
	}()

	var received int32
	if err := q.Start(3, func(task Task) error {
		atomic.AddInt32(&received, 1)
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if err := q.Enqueue(Task{ID: "test", Type: "test"}); err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()

	time.Sleep(200 * time.Millisecond)

	if n := atomic.LoadInt32(&received); n != 50 {
		t.Fatalf("expected 50, got %d", n)
	}
}

func TestMemoryQueue_HandlerErrorDoesNotPanic(t *testing.T) {
	q := NewMemoryQueue(10)
	defer func() {
		if err := q.Shutdown(); err != nil {
			t.Error(err)
		}
	}()

	if err := q.Start(1, func(task Task) error {
		return fmt.Errorf("handler error")
	}); err != nil {
		t.Fatal(err)
	}

	// handler 返回 error 不应 panic
	if err := q.Enqueue(Task{ID: "test", Type: "test"}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
}

func TestMemoryQueue_ShutdownDrainsBufferedTasks(t *testing.T) {
	q := NewMemoryQueue(10)
	started := make(chan struct{})
	release := make(chan struct{})
	var received atomic.Int32
	if err := q.Start(1, func(task Task) error {
		if received.Add(1) == 1 {
			close(started)
			<-release
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if err := q.Enqueue(Task{ID: fmt.Sprintf("drain-%d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	<-started

	shutdownDone := make(chan error, 1)
	go func() { shutdownDone <- q.Shutdown() }()
	select {
	case err := <-shutdownDone:
		t.Fatalf("shutdown returned before in-flight task released: %v", err)
	case <-time.After(20 * time.Millisecond):
	}
	close(release)
	select {
	case err := <-shutdownDone:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("shutdown did not drain buffered tasks")
	}
	if got := received.Load(); got != 3 {
		t.Fatalf("expected all buffered tasks to be processed, got %d", got)
	}
}

func TestMemoryQueue_StartLifecycleAndHandlerPanic(t *testing.T) {
	q := NewMemoryQueue(10)
	if err := q.Shutdown(); err != nil {
		t.Fatal(err)
	}
	if err := q.Start(1, func(Task) error { return nil }); err != errQueueStopped {
		t.Fatalf("expected start after shutdown to fail with errQueueStopped, got %v", err)
	}

	q = NewMemoryQueue(10)
	defer func() { require.NoError(t, q.Shutdown()) }()
	if err := q.Start(1, nil); err == nil {
		t.Fatal("expected nil handler to be rejected")
	}
	processed := make(chan struct{})
	if err := q.Start(1, func(task Task) error {
		if task.ID == "panic" {
			panic("boom")
		}
		close(processed)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := q.Start(1, func(Task) error { return nil }); err != errQueueStarted {
		t.Fatalf("expected duplicate start to fail with errQueueStarted, got %v", err)
	}
	if err := q.Enqueue(Task{ID: "panic"}); err != nil {
		t.Fatal(err)
	}
	if err := q.Enqueue(Task{ID: "after-panic"}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-processed:
	case <-time.After(time.Second):
		t.Fatal("worker did not continue after handler panic")
	}
}

func TestMemoryQueue_ZeroCapacity(t *testing.T) {
	q := NewMemoryQueue(0)
	defer func() {
		if err := q.Shutdown(); err != nil {
			t.Error(err)
		}
	}()

	if q.ch == nil {
		t.Fatal("expected non-nil channel")
	}
}

// ========== SQLite 队列测试 ==========

func setupSQLiteDB(t *testing.T) *gorm.DB {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("failed to open in-memory sqlite: %v", err)
	}
	// 限制为单连接，确保 :memory: 数据库在 worker goroutine 间共享同一实例
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("failed to get underlying sql.DB: %v", err)
	}
	sqlDB.SetMaxOpenConns(1)
	if err := db.AutoMigrate(&models.QueueTask{}); err != nil {
		t.Fatalf("failed to migrate queue_tasks: %v", err)
	}
	return db
}

func TestSQLiteQueue_EnqueueAndProcess(t *testing.T) {
	db := setupSQLiteDB(t)
	q := NewSQLiteQueue(db, 50*time.Millisecond)
	defer func() {
		if err := q.Shutdown(); err != nil {
			t.Error(err)
		}
	}()

	var mu sync.Mutex
	received := make([]Task, 0)

	if err := q.Start(1, func(task Task) error {
		mu.Lock()
		received = append(received, task)
		mu.Unlock()
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	task := Task{ID: "sqlite-test-1", Type: "test", MaxRetry: 0}
	if err := q.Enqueue(task); err != nil {
		t.Fatal(err)
	}

	time.Sleep(300 * time.Millisecond)

	mu.Lock()
	if len(received) != 1 {
		t.Fatalf("expected 1 task, got %d", len(received))
	}
	if received[0].ID != "sqlite-test-1" {
		t.Fatalf("expected task ID 'sqlite-test-1', got '%s'", received[0].ID)
	}
	mu.Unlock()
}

func TestSQLiteQueue_ProcessOneClaimsPendingTaskOnce(t *testing.T) {
	db := setupSQLiteDB(t)
	q := NewSQLiteQueue(db, time.Minute)
	record := models.QueueTask{
		ID:        "sqlite-claim-once",
		Type:      "test",
		Status:    string(TaskStatusPending),
		MaxRetry:  0,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	if err := db.Create(&record).Error; err != nil {
		t.Fatalf("create queue task: %v", err)
	}

	firstRead, err := q.fetchPending()
	if err != nil {
		t.Fatalf("first pending read: %v", err)
	}
	secondRead, err := q.fetchPending()
	if err != nil {
		t.Fatalf("second pending read: %v", err)
	}
	if len(firstRead) != 1 || len(secondRead) != 1 {
		t.Fatalf("expected both reads to see one pending task, got %d and %d", len(firstRead), len(secondRead))
	}

	var handled int32
	handler := func(Task) error {
		atomic.AddInt32(&handled, 1)
		return nil
	}
	require.NoError(t, q.processOne(firstRead[0], handler))
	require.NoError(t, q.processOne(secondRead[0], handler))

	if got := atomic.LoadInt32(&handled); got != 1 {
		t.Fatalf("expected exactly one handler execution, got %d", got)
	}
	var stored models.QueueTask
	if err := db.Where("id = ?", record.ID).First(&stored).Error; err != nil {
		t.Fatalf("load queue task: %v", err)
	}
	if stored.Status != string(TaskStatusDone) {
		t.Fatalf("expected done task, got %s", stored.Status)
	}
}

func TestSQLiteQueue_DoesNotOverwriteSupersededOutcome(t *testing.T) {
	db := setupSQLiteDB(t)
	q := NewSQLiteQueue(db, time.Minute)
	now := time.Now()
	record := models.QueueTask{ID: "sqlite-superseded", Type: "test", Status: string(TaskStatusPending), CreatedAt: now, UpdatedAt: now}
	require.NoError(t, db.Create(&record).Error)

	err := q.processOne(record, func(Task) error {
		return db.Model(&models.QueueTask{}).Where("id = ?", record.ID).Update("status", string(TaskStatusDone)).Error
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "superseded")
	var stored models.QueueTask
	require.NoError(t, db.First(&stored, "id = ?", record.ID).Error)
	require.Equal(t, string(TaskStatusDone), stored.Status)
}

func TestDispatchRejectsUnknownTaskType(t *testing.T) {
	err := Dispatch(Task{ID: "unknown", Type: "queue.unknown"})
	require.Error(t, err)
	require.Contains(t, err.Error(), "no handler registered")
}

func TestSQLiteQueueNextPollIntervalBacksOffOnlyWhenIdle(t *testing.T) {
	base := 10 * time.Millisecond
	for _, testCase := range []struct {
		current time.Duration
		hadWork bool
		want    time.Duration
	}{
		{current: base, hadWork: true, want: base},
		{current: base, hadWork: false, want: 20 * time.Millisecond},
		{current: 20 * time.Millisecond, hadWork: false, want: 40 * time.Millisecond},
		{current: maxSQLitePollInterval, hadWork: false, want: maxSQLitePollInterval},
	} {
		if got := nextSQLitePollInterval(base, testCase.current, testCase.hadWork); got != testCase.want {
			t.Fatalf("next poll interval = %v, want %v", got, testCase.want)
		}
	}
}

func TestSQLiteQueue_Persistence(t *testing.T) {
	db := setupSQLiteDB(t)
	q := NewSQLiteQueue(db, 50*time.Millisecond)

	// 入队一个任务
	task := Task{ID: "persist-1", Type: "test", MaxRetry: 0}
	if err := q.Enqueue(task); err != nil {
		t.Fatal(err)
	}
	if err := q.Shutdown(); err != nil {
		t.Fatal(err)
	}

	// 新建队列实例，确认任务仍在 DB 中
	q2 := NewSQLiteQueue(db, 50*time.Millisecond)

	var processed int32
	if err := q2.Start(1, func(task Task) error {
		atomic.AddInt32(&processed, 1)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := q2.Shutdown(); err != nil {
			t.Error(err)
		}
	}()

	time.Sleep(300 * time.Millisecond)

	if n := atomic.LoadInt32(&processed); n != 1 {
		t.Fatalf("expected 1 persisted task, got %d", n)
	}
}

func TestSQLiteQueue_RetrySuccess(t *testing.T) {
	db := setupSQLiteDB(t)
	q := NewSQLiteQueue(db, 50*time.Millisecond)
	defer func() {
		if err := q.Shutdown(); err != nil {
			t.Error(err)
		}
	}()

	var callCount int32
	if err := q.Start(1, func(task Task) error {
		atomic.AddInt32(&callCount, 1)
		return nil // 第一次就成功
	}); err != nil {
		t.Fatal(err)
	}

	task := Task{ID: "retry-ok", Type: "test", MaxRetry: 2}
	if err := q.Enqueue(task); err != nil {
		t.Fatal(err)
	}

	time.Sleep(300 * time.Millisecond)

	var record models.QueueTask
	if err := db.Where("id = ?", "retry-ok").First(&record).Error; err != nil {
		t.Fatal(err)
	}
	if record.Status != string(TaskStatusDone) {
		t.Fatalf("expected done, got %s", record.Status)
	}
}

func TestSQLiteQueue_RetryThenSuccess(t *testing.T) {
	db := setupSQLiteDB(t)
	q := NewSQLiteQueue(db, 50*time.Millisecond)
	defer func() {
		if err := q.Shutdown(); err != nil {
			t.Error(err)
		}
	}()

	var callCount int32
	if err := q.Start(1, func(task Task) error {
		c := atomic.AddInt32(&callCount, 1)
		if c < 2 {
			return fmt.Errorf("第一次调用失败")
		}
		return nil // 第二次成功
	}); err != nil {
		t.Fatal(err)
	}

	task := Task{ID: "retry-then-ok", Type: "test", MaxRetry: 3}
	if err := q.Enqueue(task); err != nil {
		t.Fatal(err)
	}

	time.Sleep(500 * time.Millisecond)

	var record models.QueueTask
	if err := db.Where("id = ?", "retry-then-ok").First(&record).Error; err != nil {
		t.Fatal(err)
	}
	if record.Status != string(TaskStatusDone) {
		t.Fatalf("expected done after retry, got %s", record.Status)
	}
	if record.RetryCount != 1 {
		t.Fatalf("expected 1 retry, got %d", record.RetryCount)
	}
}

func TestSQLiteQueue_RetryExhausted(t *testing.T) {
	db := setupSQLiteDB(t)
	q := NewSQLiteQueue(db, 50*time.Millisecond)
	defer func() {
		if err := q.Shutdown(); err != nil {
			t.Error(err)
		}
	}()

	if err := q.Start(1, func(task Task) error {
		return fmt.Errorf("always fails") // 总是失败
	}); err != nil {
		t.Fatal(err)
	}

	task := Task{ID: "retry-fail", Type: "test", MaxRetry: 2}
	if err := q.Enqueue(task); err != nil {
		t.Fatal(err)
	}

	time.Sleep(500 * time.Millisecond)

	var record models.QueueTask
	if err := db.Where("id = ?", "retry-fail").First(&record).Error; err != nil {
		t.Fatal(err)
	}
	if record.Status != string(TaskStatusFailed) {
		t.Fatalf("expected failed, got %s", record.Status)
	}
}

func TestSQLiteQueue_RecoverProcessing(t *testing.T) {
	db := setupSQLiteDB(t)

	// 模拟进程崩溃：直接插入一条 processing 状态的任务
	now := time.Now()
	db.Create(&models.QueueTask{
		ID:        "crash-1",
		Type:      "test",
		Status:    string(TaskStatusProcessing),
		MaxRetry:  0,
		CreatedAt: now,
		UpdatedAt: now,
	})

	q := NewSQLiteQueue(db, 50*time.Millisecond)
	defer func() {
		if err := q.Shutdown(); err != nil {
			t.Error(err)
		}
	}()

	var processed int32
	if err := q.Start(1, func(task Task) error {
		atomic.AddInt32(&processed, 1)
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	time.Sleep(300 * time.Millisecond)

	if n := atomic.LoadInt32(&processed); n != 1 {
		t.Fatalf("expected 1 recovered task, got %d", n)
	}
}

func TestSQLiteQueue_Len(t *testing.T) {
	db := setupSQLiteDB(t)
	q := NewSQLiteQueue(db, 100*time.Millisecond)
	defer func() {
		if err := q.Shutdown(); err != nil {
			t.Error(err)
		}
	}()

	length := q.Len()
	if length != 0 {
		t.Fatalf("expected 0, got %d", length)
	}

	if err := q.Enqueue(Task{ID: "len-1", Type: "test"}); err != nil {
		t.Fatal(err)
	}
	if err := q.Enqueue(Task{ID: "len-2", Type: "test"}); err != nil {
		t.Fatal(err)
	}

	length = q.Len()
	if length != 2 {
		t.Fatalf("expected 2, got %d", length)
	}
}

func TestSQLiteQueue_EnqueueAfterShutdown(t *testing.T) {
	db := setupSQLiteDB(t)
	q := NewSQLiteQueue(db, 100*time.Millisecond)
	if err := q.Shutdown(); err != nil {
		t.Fatal(err)
	}

	err := q.Enqueue(Task{ID: "test", Type: "test"})
	if err != errQueueStopped {
		t.Fatalf("expected errQueueStopped, got %v", err)
	}
}

func TestSQLiteQueue_StartLifecycle(t *testing.T) {
	db := setupSQLiteDB(t)
	q := NewSQLiteQueue(db, time.Hour)
	defer func() { require.NoError(t, q.Shutdown()) }()

	if err := q.Start(1, func(Task) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if err := q.Start(1, func(Task) error { return nil }); err != errQueueStarted {
		t.Fatalf("expected duplicate start to fail with errQueueStarted, got %v", err)
	}
}

func TestSQLiteQueue_ShutdownSerializesEnqueue(t *testing.T) {
	db := setupSQLiteDB(t)
	q := NewSQLiteQueue(db, time.Hour)
	if err := q.Enqueue(Task{ID: "before-stop"}); err != nil {
		t.Fatal(err)
	}
	if err := q.Shutdown(); err != nil {
		t.Fatal(err)
	}
	if err := q.Shutdown(); err != nil {
		t.Fatal(err)
	}
	if err := q.Enqueue(Task{ID: "after-stop"}); err != errQueueStopped {
		t.Fatalf("expected errQueueStopped after shutdown, got %v", err)
	}
	var count int64
	if err := db.Model(&models.QueueTask{}).Where("id = ?", "after-stop").Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatal("enqueue after shutdown must not persist a task")
	}
}

// ========== 全局队列测试 ==========

func TestGlobalInit(t *testing.T) {
	// 重置全局状态
	mu.Lock()
	initialized = false
	Global = nil
	mu.Unlock()

	if err := Init("memory", nil, 1, 10); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := Shutdown(); err != nil {
			t.Error(err)
		}
	}()

	if !IsInitialized() {
		t.Fatal("expected initialized=true")
	}

	if Global == nil {
		t.Fatal("expected non-nil global queue")
	}
}

func TestGlobalInitTwice(t *testing.T) {
	mu.Lock()
	initialized = false
	Global = nil
	mu.Unlock()

	if err := Init("memory", nil, 1, 10); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := Shutdown(); err != nil {
			t.Error(err)
		}
	}()

	// 再次 Init 应该无操作
	if err := Init("memory", nil, 1, 10); err != nil {
		t.Fatal(err)
	}
}

func TestGlobalInitInvalidDriver(t *testing.T) {
	mu.Lock()
	initialized = false
	Global = nil
	mu.Unlock()

	err := Init("invalid", nil, 1, 10)
	if err == nil {
		t.Fatal("expected error for invalid driver")
	}
}

func TestRegisterHandler(t *testing.T) {
	// 清理 handler
	handlers.Delete("test-type")
	defer handlers.Delete("test-type")

	var called int32
	if err := RegisterHandler("test-type", func(task Task) error {
		atomic.AddInt32(&called, 1)
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	if err := Dispatch(Task{ID: "handler-1", Type: "test-type"}); err != nil {
		t.Fatal(err)
	}

	if n := atomic.LoadInt32(&called); n != 1 {
		t.Fatalf("expected 1, got %d", n)
	}
}

func TestRegisterHandlerRejectsNilAndDispatchRejectsInvalidValue(t *testing.T) {
	if err := RegisterHandler("nil-type", nil); err == nil {
		t.Fatal("expected nil handler registration to fail")
	}
	handlers.Store("invalid-type", "not-a-handler")
	defer handlers.Delete("invalid-type")
	if err := Dispatch(Task{Type: "invalid-type"}); err == nil {
		t.Fatal("expected invalid handler value to return an error")
	}
}

func TestDispatchUnknownType(t *testing.T) {
	// 未知类型必须失败，避免持久化任务被错误标记为成功。
	err := Dispatch(Task{ID: "unknown", Type: "unknown-type"})
	if err == nil {
		t.Fatal("expected unknown task type to return an error")
	}
}

func TestTaskPayload(t *testing.T) {
	type customPayload struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	}

	payload := customPayload{Key: "test-key", Value: "test-value"}
	data, _ := json.Marshal(payload)

	task := Task{
		ID:      "payload-1",
		Type:    "test",
		Payload: data,
	}

	var decoded customPayload
	if err := json.Unmarshal(task.Payload, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Key != "test-key" || decoded.Value != "test-value" {
		t.Fatalf("unexpected payload: %+v", decoded)
	}
}

func TestSQLiteQueueAutoGeneratesIDForEmptyTaskID(t *testing.T) {
	db := setupSQLiteDB(t)
	q := NewSQLiteQueue(db, 20*time.Millisecond)
	defer func() { require.NoError(t, q.Shutdown()) }()

	// Multiple alerts/tasks enqueued with empty IDs must not collide on queue_tasks.id PK.
	for i := 0; i < 5; i++ {
		require.NoError(t, q.Enqueue(Task{
			ID:       "",
			Type:     "system.alert",
			Payload:  json.RawMessage(fmt.Sprintf(`{"seq":%d}`, i)),
			MaxRetry: 1,
		}))
	}

	var processed atomic.Int32
	seenIDs := sync.Map{}
	require.NoError(t, q.Start(1, func(task Task) error {
		require.NotEmpty(t, task.ID)
		_, dup := seenIDs.LoadOrStore(task.ID, true)
		require.False(t, dup, "generated task IDs must be unique")
		processed.Add(1)
		return nil
	}))

	require.Eventually(t, func() bool {
		return processed.Load() == 5
	}, 2*time.Second, 20*time.Millisecond)
}

func TestSQLiteQueueDeferredTasksDoNotStarveReadyTasks(t *testing.T) {
	db := setupSQLiteDB(t)
	q := NewSQLiteQueue(db, 20*time.Millisecond)

	// Insert 12 older failing tasks (exceeding the LIMIT 10 fetch window) that are deferred in backoff.
	baseTime := time.Now().Add(-time.Minute)
	future := time.Now().Add(time.Minute)
	for i := 0; i < 12; i++ {
		id := fmt.Sprintf("failing-%02d", i)
		require.NoError(t, q.Enqueue(Task{
			ID:        id,
			Type:      "retryable",
			MaxRetry:  3,
			CreatedAt: baseTime.Add(time.Duration(i) * time.Second),
		}))
		q.mu.Lock()
		q.retryNotBefore[id] = future
		q.mu.Unlock()
	}

	// Enqueue a newer ready task after all 12 deferred tasks.
	require.NoError(t, q.Enqueue(Task{
		ID:        "ready-after-deferred",
		Type:      "healthy",
		MaxRetry:  0,
		CreatedAt: time.Now(),
	}))

	var processedReady atomic.Bool
	ranWork, earliestWake := q.processBatch(func(task Task) error {
		if task.ID == "ready-after-deferred" {
			processedReady.Store(true)
			return nil
		}
		return fmt.Errorf("unexpected deferred task %s", task.ID)
	})
	require.True(t, ranWork)
	require.True(t, processedReady.Load(), "ready task must not be starved behind 12 deferred tasks")
	require.False(t, earliestWake.IsZero())

	// When only deferred tasks remain, processBatch reports ranWork=false so the worker backs off instead of busy-looping.
	ranWork, earliestWake = q.processBatch(func(task Task) error {
		return fmt.Errorf("should not run deferred task %s", task.ID)
	})
	require.False(t, ranWork)
	require.False(t, earliestWake.IsZero())
}
