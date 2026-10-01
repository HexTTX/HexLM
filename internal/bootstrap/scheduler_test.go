/******************************************************************************
 *  File: internal/bootstrap/scheduler_test.go
 *  Description: Unit tests for scheduler module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-06-30
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package bootstrap

import (
	"sync"
	"testing"
	"time"

	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type schedulerAlertCapture struct {
	mu       sync.Mutex
	payloads []alert.Payload
}

func (c *schedulerAlertCapture) Send(payload alert.Payload) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.payloads = append(c.payloads, payload)
	return nil
}

func (c *schedulerAlertCapture) waitFor(t *testing.T, want int) []alert.Payload {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		c.mu.Lock()
		got := len(c.payloads)
		payloads := append([]alert.Payload(nil), c.payloads...)
		c.mu.Unlock()
		if got >= want {
			return payloads
		}
		time.Sleep(2 * time.Millisecond)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]alert.Payload(nil), c.payloads...)
}

func setupSchedulerAlertCapture(t *testing.T) *schedulerAlertCapture {
	t.Helper()
	oldLogger := kit.Logger
	oldSugaredLogger := kit.SugaredLogger
	logger := zap.NewNop()
	kit.Logger = logger
	kit.SugaredLogger = logger.Sugar()

	capture := &schedulerAlertCapture{}
	restore := alert.SetSenderForTest(capture)
	t.Cleanup(func() {
		restore()
		alert.ResetForTest()
		kit.Logger = oldLogger
		kit.SugaredLogger = oldSugaredLogger
	})
	return capture
}

func TestStartAppSchedulersIsolatesStartupPanics(t *testing.T) {
	capture := setupSchedulerAlertCapture(t)
	startedAfterPanic := false

	require.NotPanics(t, func() {
		startAppSchedulers([]appScheduler{
			{name: "panic_scheduler", start: func() { panic("startup boom") }},
			{name: "after_panic", start: func() { startedAfterPanic = true }},
		})
	})

	require.True(t, startedAfterPanic)
	payloads := capture.waitFor(t, 1)
	require.Len(t, payloads, 1)
	require.Equal(t, alert.LevelCritical, payloads[0].Level)
	require.Equal(t, "应用调度器启动失败", payloads[0].Title)
	require.Contains(t, payloads[0].Message, "panic_scheduler")
	require.Contains(t, payloads[0].Fields, alert.Field{Key: "scheduler_name", Value: "panic_scheduler"})
	require.Contains(t, payloads[0].Fields, alert.Field{Key: "panic", Value: "startup boom"})
}

func TestAppSchedulersIncludeTheCoreJobs(t *testing.T) {
	names := make(map[string]bool, len(appSchedulers))
	for _, scheduler := range appSchedulers {
		names[scheduler.name] = true
	}

	require.True(t, names["sqlite_capacity_guardrail"])
	require.True(t, names["database_pool_guardrail"])
	require.True(t, names["login_log_retention"])
	require.False(t, names["health_check"], "the channel health probe left with the payment channels")
	require.True(t, names["wxpay_platform_cert"])
	require.True(t, names["pay_sweep"], "started payments are asked about and expired ones closed")
	// The order, fulfillment, notification, refund and reconciliation jobs left with the old
	// commerce model.
	for _, removed := range []string{"order_timeout", "shop_fulfillment", "shop_notification_delivery", "refund_retry", "reconciliation"} {
		require.False(t, names[removed], removed)
	}
}

func TestAppSchedulersDoNotRegisterUnimplementedCloudFunctionTriggers(t *testing.T) {
	for _, scheduler := range appSchedulers {
		require.NotEqual(t, "cloud_function", scheduler.name)
		require.NotContains(t, scheduler.name, "cloud_function")
	}
}
