/******************************************************************************
 *  File: internal/services/shop_fulfillment_scheduler_test.go
 *  Description: Unit tests for shop_fulfillment_scheduler module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-22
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
	"errors"
	"testing"
	"time"

	"hexlm/internal/kit"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

type fakeShopFulfillmentSchedulerService struct {
	recoveryErr error
	ctx         context.Context
}

func (f *fakeShopFulfillmentSchedulerService) RecoverExpiredClaims(ctx context.Context, _ time.Time, _ int) (int64, error) {
	f.ctx = ctx
	return 0, f.recoveryErr
}

func TestShopFulfillmentSchedulerWaitReturnsPanicError(t *testing.T) {
	registry := newSchedulerWaitRegistry()
	scheduler := &shopFulfillmentScheduler{
		service:  &fakeShopFulfillmentSchedulerService{},
		process:  func(context.Context, time.Time, int) (int, error) { panic("test scheduler panic") },
		ticker:   time.NewTicker(time.Hour),
		stopChan: make(chan struct{}),
		registry: registry,
	}
	require.True(t, registry.begin(shopFulfillmentSchedulerName, scheduler.stop))
	go scheduler.run()

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	err := registry.wait(shopFulfillmentSchedulerName, ctx)
	require.EqualError(t, err, "shop fulfillment scheduler panicked: test scheduler panic")
}

func TestShopFulfillmentSchedulerLogsRecoveryError(t *testing.T) {
	core, logs := observer.New(zapcore.ErrorLevel)
	previousLogger := kit.Logger
	kit.Logger = zap.New(core)
	t.Cleanup(func() { kit.Logger = previousLogger })

	recoveryErr := errors.New("database unavailable")
	scheduler := &shopFulfillmentScheduler{service: &fakeShopFulfillmentSchedulerService{recoveryErr: recoveryErr}}
	scheduler.recoverExpiredAt(time.Now().UTC())

	entries := logs.FilterMessage("shop fulfillment lease recovery failed").All()
	require.Len(t, entries, 1)
	require.Equal(t, recoveryErr.Error(), entries[0].ContextMap()["error"])
}

func TestShopFulfillmentSchedulerLogsProcessingError(t *testing.T) {
	core, logs := observer.New(zapcore.ErrorLevel)
	previousLogger := kit.Logger
	kit.Logger = zap.New(core)
	t.Cleanup(func() { kit.Logger = previousLogger })

	processingErr := errors.New("fulfillment store unavailable")
	scheduler := &shopFulfillmentScheduler{
		process: func(context.Context, time.Time, int) (int, error) { return 0, processingErr },
	}
	scheduler.processDueAt(time.Now().UTC())

	entries := logs.FilterMessage("shop fulfillment processing failed").All()
	require.Len(t, entries, 1)
	require.Equal(t, processingErr.Error(), entries[0].ContextMap()["error"])
}

func TestShopFulfillmentSchedulerStopCancelsWorkContext(t *testing.T) {
	service := &fakeShopFulfillmentSchedulerService{}
	started := make(chan struct{})
	process := func(ctx context.Context, _ time.Time, _ int) (int, error) {
		close(started)
		<-ctx.Done()
		return 0, ctx.Err()
	}
	ctx, cancel := context.WithCancel(context.Background())
	scheduler := &shopFulfillmentScheduler{service: service, process: process, ctx: ctx, cancel: cancel, stopChan: make(chan struct{})}
	go scheduler.processDueAt(time.Now().UTC())
	<-started
	scheduler.stop()
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("work context was not cancelled")
	}
}
