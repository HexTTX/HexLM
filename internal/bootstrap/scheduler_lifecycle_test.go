/******************************************************************************
 *  File: internal/bootstrap/scheduler_lifecycle_test.go
 *  Description: Unit tests for scheduler_lifecycle module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-20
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
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestTickerSchedulerLifecycleStartIsIdempotent(t *testing.T) {
	var workRuns atomic.Int32
	started := make(chan struct{}, 2)
	release := make(chan struct{})
	var releaseOnce sync.Once

	lifecycle := newTickerSchedulerLifecycle("idempotent-ticker", 5*time.Millisecond, func() {
		workRuns.Add(1)
		started <- struct{}{}
		<-release
	})
	t.Cleanup(func() {
		lifecycle.Stop()
		releaseOnce.Do(func() { close(release) })
		waitCtx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		require.NoError(t, lifecycle.Wait(waitCtx))
	})

	lifecycle.Start()
	lifecycle.Start()

	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("ticker lifecycle did not start work")
	}
	require.Equal(t, int32(1), workRuns.Load())
	require.Never(t, func() bool {
		return workRuns.Load() > 1
	}, 50*time.Millisecond, time.Millisecond)
}

func TestTickerSchedulerLifecycleStopPreventsTicksAndWaitsForInFlightWork(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:asy003-lifecycle?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	started := make(chan struct{}, 1)
	release := make(chan struct{})
	var releaseOnce sync.Once
	var workRuns atomic.Int32

	lifecycle := newTickerSchedulerLifecycle("in-flight-ticker", 5*time.Millisecond, func() {
		require.NoError(t, db.Exec("SELECT 1").Error)
		workRuns.Add(1)
		started <- struct{}{}
		<-release
	})
	t.Cleanup(func() {
		lifecycle.Stop()
		releaseOnce.Do(func() { close(release) })
		waitCtx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		require.NoError(t, lifecycle.Wait(waitCtx))
	})

	lifecycle.Start()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("ticker lifecycle did not start in-flight work")
	}

	lifecycle.Stop()
	lifecycle.Stop()

	blockedWaitCtx, cancelBlockedWait := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancelBlockedWait()
	require.ErrorIs(t, lifecycle.Wait(blockedWaitCtx), context.DeadlineExceeded)

	releaseOnce.Do(func() { close(release) })
	completedWaitCtx, cancelCompletedWait := context.WithTimeout(context.Background(), time.Second)
	defer cancelCompletedWait()
	require.NoError(t, lifecycle.Wait(completedWaitCtx))

	runsAfterStop := workRuns.Load()
	time.Sleep(25 * time.Millisecond)
	require.Equal(t, runsAfterStop, workRuns.Load(), "stop must prevent new ticker work")
}

func TestTickerSchedulerLifecycleStopBeforeStartCompletesWithoutWork(t *testing.T) {
	var workRuns atomic.Int32
	lifecycle := newTickerSchedulerLifecycle("stop-before-start", time.Millisecond, func() {
		workRuns.Add(1)
	})
	lifecycle.Stop()
	lifecycle.Start()

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	require.NoError(t, lifecycle.Wait(ctx))
	require.Zero(t, workRuns.Load())
}

func TestAppSchedulerLifecycleInventoryIncludesEveryDatabaseAndNetworkTask(t *testing.T) {
	require.ElementsMatch(t, []string{
		"load_monitor",
		"session_count",
		"sqlite_capacity_guardrail",
		"database_pool_guardrail",
		"usage_settlement",
		"order_timeout",
		"shop_fulfillment",
		"shop_notification_delivery",
		"refund_retry",
		"cloud_push",
		"app_file_cleanup",
		"login_log_retention",
		"system_webhook_delivery",
		"client_config_nonce_cleanup",
		"health_check",
		"reconciliation",
		"wxpay_platform_cert",
		"status_check",
	}, appSchedulerLifecycleNames())
}

func TestAppLifecycleRegistryDoesNotHoldRegistryLockDuringCallbacks(t *testing.T) {
	registry := NewAppLifecycleRegistry()
	lifecycle := &blockingStartLifecycle{
		name:         "blocking",
		startEntered: make(chan struct{}),
		releaseStart: make(chan struct{}),
		stopped:      make(chan struct{}),
	}
	registry.Register(lifecycle)

	startDone := make(chan struct{})
	go func() {
		registry.Start()
		close(startDone)
	}()
	select {
	case <-lifecycle.startEntered:
	case <-time.After(time.Second):
		t.Fatal("registry did not enter lifecycle start")
	}

	shutdownDone := make(chan error, 1)
	go func() {
		shutdownDone <- registry.StopAndWait(context.Background())
	}()
	select {
	case <-lifecycle.stopped:
	case <-time.After(time.Second):
		t.Fatal("registry stop callback was blocked by start callback")
	}
	require.Never(t, func() bool {
		select {
		case <-startDone:
			return true
		default:
			return false
		}
	}, 20*time.Millisecond, time.Millisecond)

	close(lifecycle.releaseStart)
	select {
	case <-startDone:
	case <-time.After(time.Second):
		t.Fatal("registry start did not return")
	}
	require.NoError(t, <-shutdownDone)
}

func TestAppLifecycleRegistryAllowsCallbackReentrancy(t *testing.T) {
	registry := NewAppLifecycleRegistry()
	started := make(chan struct{})
	child := &countingLifecycle{name: "child"}
	parent := &functionLifecycle{
		name: "parent",
		start: func() {
			registry.Register(child)
			close(started)
		},
	}
	registry.Register(parent)
	registry.Start()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("reentrant lifecycle callback did not complete")
	}
	require.Equal(t, int32(1), child.starts.Load())
}

func TestAppLifecycleRegistryDeduplicatesLifecycleNames(t *testing.T) {
	registry := NewAppLifecycleRegistry()
	first := &countingLifecycle{name: "status_check"}
	second := &countingLifecycle{name: "status_check"}
	registry.Register(first)
	registry.Start()
	registry.Register(second)

	require.Equal(t, int32(1), first.starts.Load())
	require.Zero(t, second.starts.Load())
}

type blockingStartLifecycle struct {
	name         string
	startEntered chan struct{}
	releaseStart chan struct{}
	stopped      chan struct{}
}

func (l *blockingStartLifecycle) Name() string { return l.name }
func (l *blockingStartLifecycle) Start() {
	close(l.startEntered)
	<-l.releaseStart
}
func (l *blockingStartLifecycle) Stop() { close(l.stopped) }
func (l *blockingStartLifecycle) Wait(ctx context.Context) error {
	select {
	case <-l.stopped:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

type countingLifecycle struct {
	name   string
	starts atomic.Int32
}

func (l *countingLifecycle) Name() string               { return l.name }
func (l *countingLifecycle) Start()                     { l.starts.Add(1) }
func (l *countingLifecycle) Stop()                      {}
func (l *countingLifecycle) Wait(context.Context) error { return nil }
