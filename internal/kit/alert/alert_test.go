/******************************************************************************
 *  File: internal/kit/alert/alert_test.go
 *  Description: Unit tests for alert module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-06-15
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package alert

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"hexlm/internal/kit"
	"hexlm/internal/kit/queue"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// captureSender 记录所有发送的 payload，供断言。
type captureSender struct {
	mu       sync.Mutex
	payloads []Payload
	failWith error // 非 nil 时模拟发送失败
}

func (c *captureSender) Send(p Payload) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.failWith != nil {
		return c.failWith
	}
	c.payloads = append(c.payloads, p)
	return nil
}

func (c *captureSender) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.payloads)
}

// setup 注入 capture sender，返回 capture 和还原函数。
func setup(t *testing.T) (*captureSender, func()) {
	t.Helper()
	c := &captureSender{}
	restore := SetSenderForTest(c)
	return c, func() {
		restore()
	}
}

// waitSend 等待异步 goroutine 把 payload 送进 capture（带超时）。
func waitSend(c *captureSender, want int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if c.count() >= want {
			return true
		}
		time.Sleep(2 * time.Millisecond)
	}
	return c.count() >= want
}

func TestSend_DeliversToWebhook(t *testing.T) {
	c, restore := setup(t)
	defer restore()

	Send(LevelCritical, "test:1", "refund failed", "user money stuck",
		Field{Key: "refund_id", Value: "RF-1"})

	require.True(t, waitSend(c, 1, time.Second), "应异步送达 1 条")
	c.mu.Lock()
	defer c.mu.Unlock()
	require.Len(t, c.payloads, 1)
	require.Equal(t, LevelCritical, c.payloads[0].Level)
	require.Equal(t, "refund failed", c.payloads[0].Title)
	require.Equal(t, "RF-1", c.payloads[0].Fields[0].Value)
	require.NotEmpty(t, c.payloads[0].Timestamp)
}

func TestSend_DedupSuppressesWithinWindow(t *testing.T) {
	c, restore := setup(t)
	defer restore()

	// 同 key 连发 3 次，窗口期内应只送达 1 次
	for i := 0; i < 3; i++ {
		Send(LevelWarning, "same-key", "dup", "msg")
	}
	require.True(t, waitSend(c, 1, time.Second))
	time.Sleep(50 * time.Millisecond) // 等待可能的异步任务
	require.Equal(t, 1, c.count(), "防抖窗口内同 key 应只发 1 次")
}

func TestSend_DifferentKeysNotSuppressed(t *testing.T) {
	c, restore := setup(t)
	defer restore()

	Send(LevelCritical, "key-a", "a", "msg")
	Send(LevelCritical, "key-b", "b", "msg")
	Send(LevelCritical, "key-c", "c", "msg")

	require.True(t, waitSend(c, 3, time.Second), "不同 key 不应被防抖")
	require.Equal(t, 3, c.count())
}

func TestSend_SendFailureDoesNotPanic(t *testing.T) {
	c, restore := setup(t)
	defer restore()
	c.failWith = errMock{}

	// 不应 panic
	require.NotPanics(t, func() {
		Send(LevelCritical, "fail-key", "will fail", "msg")
	})
	WaitForAsyncDeliveriesForTest()
	// 失败时 payload 不进 capture（因为返回了 error）
	require.Equal(t, 0, c.count(), "发送失败的 payload 不应被记录为成功")
}

func TestConfigure_DisabledDegradesToLogOnly(t *testing.T) {
	ResetForTest()
	oldLogger := kit.Logger
	kit.Logger = zap.NewNop()
	defer func() { kit.Logger = oldLogger }()

	// 未 Configure 时，IsEnabled 应为 false
	require.False(t, IsEnabled())

	// Send 不应 panic，应静默降级
	require.NotPanics(t, func() {
		Send(LevelCritical, "no-config-key", "no webhook", "should degrade")
	})
}

func TestConfigure_EnabledSetsSender(t *testing.T) {
	ResetForTest()
	oldLogger := kit.Logger
	kit.Logger = zap.NewNop()
	defer func() {
		ResetForTest()
		kit.Logger = oldLogger
	}()

	Configure(Config{
		Enabled:    true,
		WebhookURL: "https://example.com/hook",
	})
	require.True(t, IsEnabled())
}

func TestMaskedURLRedactsQueryWhenURLHasNoPath(t *testing.T) {
	require.Equal(t, "https://hooks.example.com", maskedURL("https://hooks.example.com?access_token=secret"))
	require.Equal(t, "https://hooks.example.com/...(redacted)", maskedURL("https://hooks.example.com/hook?access_token=secret"))
}

func TestSend_AsyncDoesNotBlock(t *testing.T) {
	oldLogger := kit.Logger
	kit.Logger = zap.NewNop()
	defer func() { kit.Logger = oldLogger }()

	// 用一个慢 sender 验证 Send 本身不阻塞
	slow := &slowSender{onSend: func() { time.Sleep(200 * time.Millisecond) }}
	restoreSlow := SetSenderForTest(slow)
	defer restoreSlow()

	start := time.Now()
	Send(LevelCritical, "slow-key", "slow", "msg")
	elapsed := time.Since(start)

	// Send 应在远小于 200ms 内返回（异步）
	require.Less(t, elapsed, 100*time.Millisecond, "Send 必须异步，不应被慢 sender 阻塞")
}

// --- 辅助 ---

type errMock struct{}

func (errMock) Error() string { return "mock send failure" }

type slowSender struct {
	onSend func()
}

func (s *slowSender) Send(Payload) error {
	s.onSend()
	return nil
}

type captureOutbox struct {
	mu      sync.Mutex
	events  []OutboxEvent
	failErr error
}

func (c *captureOutbox) Enqueue(event OutboxEvent) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.failErr != nil {
		return c.failErr
	}
	c.events = append(c.events, event)
	return nil
}

func (c *captureOutbox) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.events)
}

func waitOutbox(c *captureOutbox, want int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if c.count() >= want {
			return true
		}
		time.Sleep(2 * time.Millisecond)
	}
	return c.count() >= want
}

func TestSend_EnqueuesSystemWebhookOutbox(t *testing.T) {
	c, restore := setup(t)
	defer restore()
	outbox := &captureOutbox{}
	restoreOutbox := SetOutboxForTest(outbox)
	defer restoreOutbox()

	Send(LevelCritical, "outbox-key", "payment failed", "callback failed",
		Field{Key: "order_no", Value: "ORD-1"})

	require.True(t, waitSend(c, 1, time.Second), "legacy sender should still receive alerts")
	require.True(t, waitOutbox(outbox, 1, time.Second), "system webhook outbox should receive alerts")
	outbox.mu.Lock()
	defer outbox.mu.Unlock()
	require.Equal(t, "system.alert", outbox.events[0].Type)
	require.Equal(t, string(LevelCritical), outbox.events[0].Level)
	require.Equal(t, "payment failed", outbox.events[0].Title)
	require.Equal(t, "ORD-1", outbox.events[0].Fields["order_no"])
}

func TestSendEvent_EnqueuesTypedSystemWebhookOutbox(t *testing.T) {
	c, restore := setup(t)
	defer restore()
	outbox := &captureOutbox{}
	restoreOutbox := SetOutboxForTest(outbox)
	defer restoreOutbox()

	SendEvent("payment.verify_failed", LevelWarning, "payment-verify:ORD-1", "payment verify failed", "signature mismatch",
		Field{Key: "order_no", Value: "ORD-1"})

	require.True(t, waitSend(c, 1, time.Second), "legacy sender should still receive typed alerts")
	require.True(t, waitOutbox(outbox, 1, time.Second), "system webhook outbox should receive typed alerts")
	outbox.mu.Lock()
	defer outbox.mu.Unlock()
	require.Equal(t, "payment.verify_failed", outbox.events[0].Type)
	require.Equal(t, string(LevelWarning), outbox.events[0].Level)
	require.Equal(t, "payment verify failed", outbox.events[0].Title)
	require.Equal(t, "ORD-1", outbox.events[0].Fields["order_no"])
}

func TestSend_DedupSuppressesOutboxWithinWindow(t *testing.T) {
	c, restore := setup(t)
	defer restore()
	outbox := &captureOutbox{}
	restoreOutbox := SetOutboxForTest(outbox)
	defer restoreOutbox()

	Send(LevelWarning, "same-outbox-key", "dup", "msg")
	Send(LevelWarning, "same-outbox-key", "dup", "msg")

	require.True(t, waitSend(c, 1, time.Second))
	require.True(t, waitOutbox(outbox, 1, time.Second))
	time.Sleep(50 * time.Millisecond)
	require.Equal(t, 1, c.count())
	require.Equal(t, 1, outbox.count())
}

func TestSend_DedupReservationReleasedAfterOutboxEnqueueFailure(t *testing.T) {
	c, restore := setup(t)
	defer restore()
	outbox := &captureOutbox{failErr: errMock{}}
	restoreOutbox := SetOutboxForTest(outbox)
	defer restoreOutbox()

	Send(LevelWarning, "retry-outbox-key", "first", "msg")
	WaitForAsyncDeliveriesForTest()

	outbox.mu.Lock()
	outbox.failErr = nil
	outbox.mu.Unlock()
	Send(LevelWarning, "retry-outbox-key", "second", "msg")

	require.True(t, waitSend(c, 2, time.Second), "a failed outbox enqueue must not suppress the next alert")
	require.True(t, waitOutbox(outbox, 1, time.Second), "the retry should be enqueued")
}

func TestWaitForAsyncDeliveriesCoordinatesConcurrentScheduling(t *testing.T) {
	deliveryStarted := make(chan struct{})
	deliveryRelease := make(chan struct{})
	runAsyncDelivery(func() {
		close(deliveryStarted)
		<-deliveryRelease
	})
	<-deliveryStarted

	waitDone := make(chan struct{})
	go func() {
		WaitForAsyncDeliveriesForTest()
		close(waitDone)
	}()

	select {
	case <-waitDone:
		t.Fatal("wait returned before the active delivery completed")
	case <-time.After(10 * time.Millisecond):
	}

	close(deliveryRelease)
	select {
	case <-waitDone:
	case <-time.After(time.Second):
		t.Fatal("wait did not return after the active delivery completed")
	}

	runAsyncDelivery(func() {})
	WaitForAsyncDeliveriesForTest()
}

func TestSendEventDeliversThroughGlobalQueueForCustomEventTypes(t *testing.T) {
	c, restore := setup(t)
	defer restore()

	require.NoError(t, queue.Init("memory", nil, 1, 16))
	require.NoError(t, RegisterQueueHandler())
	t.Cleanup(func() {
		_ = queue.Shutdown()
	})

	SendEvent("auth.token_abuse", LevelWarning, "queued:token_abuse", "Token 异常请求", "invalid token",
		Field{Key: "ip", Value: "127.0.0.1"})

	require.True(t, waitSend(c, 1, 2*time.Second), "custom eventType must route to registered alert queue handler")
	c.mu.Lock()
	defer c.mu.Unlock()
	require.Len(t, c.payloads, 1)
	require.Equal(t, "auth.token_abuse", c.payloads[0].EventType)
	require.Equal(t, "Token 异常请求", c.payloads[0].Title)
}

func TestDedupMapPrunesExpiredAndCapsHighCardinalityFlood(t *testing.T) {
	ResetForTest()
	t.Cleanup(ResetForTest)

	// 1. Expired entries are pruned once the dedup window elapses.
	mu.Lock()
	oldTime := time.Now().Add(-2 * time.Minute)
	for i := 0; i < 64; i++ {
		dedup[fmt.Sprintf("expired:%d", i)] = oldTime
	}
	lastDedupPrune = oldTime
	pruneDedupLocked(time.Now(), time.Minute, "fresh:key")
	remainingAfterExpiry := len(dedup)
	mu.Unlock()
	require.Equal(t, 0, remainingAfterExpiry, "expired dedup entries should be pruned")

	// 2. Unexpired flood of > maxDedupEntries unique keys stays strictly bounded.
	mu.Lock()
	now := time.Now()
	for i := 0; i < maxDedupEntries+500; i++ {
		key := fmt.Sprintf("ip:%d", i)
		pruneDedupLocked(now, 15*time.Minute, key)
		dedup[key] = now.Add(time.Duration(i) * time.Microsecond)
		require.LessOrEqual(t, len(dedup), maxDedupEntries, "dedup map size must remain bounded")
	}
	mu.Unlock()
}
