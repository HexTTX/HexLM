package services

import (
	"context"
	"errors"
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
}

func (f *fakeShopNotificationSchedulerService) RecoverExpiredClaims(context.Context, time.Time, int) (int64, error) {
	return 0, f.recoveryErr
}

func (f *fakeShopNotificationSchedulerService) ProcessNextByEvent(_ context.Context, _ time.Time, eventType string, _ ShopNotificationSender) (bool, error) {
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
