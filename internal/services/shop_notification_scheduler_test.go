/******************************************************************************
 *  File: internal/services/shop_notification_scheduler_test.go
 *  Description: Unit tests for shop_notification_scheduler module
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
	"sync"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

type fakeShopNotificationSchedulerService struct {
	recoveryErr error
	deliveryErr map[string]error
	started     chan struct{}
	startedOnce sync.Once
}

func (f *fakeShopNotificationSchedulerService) RecoverExpiredClaims(_ context.Context, _ time.Time, _ int) (int64, error) {
	return 0, f.recoveryErr
}

func (f *fakeShopNotificationSchedulerService) ProcessNextByEvent(ctx context.Context, _ time.Time, eventType string, _ ShopNotificationSender) (bool, error) {
	if f.started != nil {
		f.startedOnce.Do(func() { close(f.started) })
		<-ctx.Done()
		return false, ctx.Err()
	}
	if err := f.deliveryErr[eventType]; err != nil {
		return false, err
	}
	return false, nil
}

func TestStartShopNotificationSchedulerDoesNotAllocateTickerOnDuplicateStart(t *testing.T) {
	registry := newSchedulerWaitRegistry()
	service := &fakeShopNotificationSchedulerService{deliveryErr: map[string]error{}}
	first := &shopNotificationScheduler{
		service:  service,
		sender:   func(context.Context, *models.ShopNotificationDelivery) error { return nil },
		stopChan: make(chan struct{}),
	}
	second := &shopNotificationScheduler{
		service:  service,
		sender:   func(context.Context, *models.ShopNotificationDelivery) error { return nil },
		stopChan: make(chan struct{}),
	}

	require.True(t, startShopNotificationScheduler(registry, first, time.Hour))
	require.NotNil(t, first.ticker)
	require.False(t, startShopNotificationScheduler(registry, second, time.Hour))
	require.Nil(t, second.ticker)

	registry.stop(shopNotificationSchedulerName)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	require.NoError(t, registry.wait(shopNotificationSchedulerName, ctx))
}

func TestShopNotificationSchedulerLogsRecoveryAndDeliveryErrors(t *testing.T) {
	core, logs := observer.New(zapcore.ErrorLevel)
	previousLogger := kit.Logger
	kit.Logger = zap.New(core)
	t.Cleanup(func() { kit.Logger = previousLogger })

	recoveryErr := errors.New("database unavailable")
	deliveryErr := errors.New("smtp unavailable")
	scheduler := &shopNotificationScheduler{
		service: &fakeShopNotificationSchedulerService{
			recoveryErr: recoveryErr,
			deliveryErr: map[string]error{ShopRecoveryNotificationEvent: deliveryErr},
		},
		sender: func(context.Context, *models.ShopNotificationDelivery) error { return nil },
	}

	scheduler.processDue()

	recoveryLog := logs.FilterMessage("shop notification lease recovery failed").All()
	require.Len(t, recoveryLog, 1)
	require.Equal(t, recoveryErr.Error(), recoveryLog[0].ContextMap()["error"])

	deliveryLog := logs.FilterMessage("shop notification delivery failed").All()
	require.Len(t, deliveryLog, 1)
	require.Equal(t, ShopRecoveryNotificationEvent, deliveryLog[0].ContextMap()["event_type"])
	require.Equal(t, deliveryErr.Error(), deliveryLog[0].ContextMap()["error"])
}

func TestShopNotificationSchedulerStopCancelsWorkContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	service := &fakeShopNotificationSchedulerService{deliveryErr: map[string]error{}, started: make(chan struct{})}
	scheduler := &shopNotificationScheduler{ctx: ctx, cancel: cancel, service: service, stopChan: make(chan struct{}), sender: func(context.Context, *models.ShopNotificationDelivery) error { return nil }}
	go scheduler.processDue()
	// The production scheduler passes its lifecycle context to every delivery call.
	<-service.started
	scheduler.stop()
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("work context was not cancelled")
	}
}
