package services

import (
	"context"
	"fmt"
	"sync"
	"time"

	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"
)

const shopNotificationSchedulerName = "shop_notification_delivery"

type shopNotificationScheduler struct {
	service  *ShopNotificationDeliveryService
	ticker   *time.Ticker
	stopChan chan struct{}
	stopOnce sync.Once
}

func StartShopNotificationDeliveryScheduler() {
	scheduler := &shopNotificationScheduler{
		service: NewProvider(nil).ShopNotificationDelivery(), ticker: time.NewTicker(ShopNotificationCheckInterval), stopChan: make(chan struct{}),
	}
	if !serviceSchedulerWaits.begin(shopNotificationSchedulerName, scheduler.stop) {
		return
	}
	go scheduler.run()
}

func StopShopNotificationDeliveryScheduler() {
	serviceSchedulerWaits.stop(shopNotificationSchedulerName)
}

func WaitShopNotificationDeliveryScheduler(ctx context.Context) error {
	return serviceSchedulerWaits.wait(shopNotificationSchedulerName, ctx)
}

func (s *shopNotificationScheduler) stop() { s.stopOnce.Do(func() { close(s.stopChan) }) }

func (s *shopNotificationScheduler) run() {
	defer serviceSchedulerWaits.finish(shopNotificationSchedulerName)
	defer s.ticker.Stop()
	defer func() {
		if recovered := recover(); recovered != nil {
			if kit.Logger != nil {
				kit.Logger.Error("shop notification delivery scheduler panicked")
			}
			alert.SendEvent("system.scheduler_panic", alert.LevelCritical,
				"scheduler_panic:"+shopNotificationSchedulerName, "商城通知调度器崩溃",
				fmt.Sprintf("商城通知租约恢复调度器异常停止: %v", recovered),
				alert.Field{Key: "scheduler", Value: shopNotificationSchedulerName}, alert.Field{Key: "panic", Value: fmt.Sprint(recovered)})
		}
	}()
	s.recoverExpired()
	for {
		select {
		case <-s.stopChan:
			return
		case now := <-s.ticker.C:
			if _, err := s.service.RecoverExpiredClaims(context.Background(), now.UTC(), ShopNotificationBatchSize); err != nil && kit.Logger != nil {
				kit.Logger.Error("shop notification lease recovery failed")
			}
		}
	}
}

func (s *shopNotificationScheduler) recoverExpired() {
	if _, err := s.service.RecoverExpiredClaims(context.Background(), time.Now().UTC(), ShopNotificationBatchSize); err != nil && kit.Logger != nil {
		kit.Logger.Error("shop notification lease recovery failed")
	}
}
