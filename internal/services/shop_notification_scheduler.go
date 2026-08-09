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
	mailer   *ShopRecoveryMailer
	ticker   *time.Ticker
	stopChan chan struct{}
	stopOnce sync.Once
}

func StartShopNotificationDeliveryScheduler() {
	scheduler := &shopNotificationScheduler{
		service: NewProvider(nil).ShopNotificationDelivery(), mailer: NewShopRecoveryMailer(), ticker: time.NewTicker(ShopNotificationCheckInterval), stopChan: make(chan struct{}),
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
	s.processDue()
	for {
		select {
		case <-s.stopChan:
			return
		case <-s.ticker.C:
			s.processDue()
		}
	}
}

func (s *shopNotificationScheduler) processDue() {
	if _, err := s.service.RecoverExpiredClaims(context.Background(), time.Now().UTC(), ShopNotificationBatchSize); err != nil && kit.Logger != nil {
		kit.Logger.Error("shop notification lease recovery failed")
	}
	events := []string{
		ShopRecoveryNotificationEvent,
		ShopDeliveryNotificationEvent,
		ShopRefundedNotificationEvent,
		ShopRefundFailedNotificationEvent,
	}
	for _, eventType := range events {
		for range ShopNotificationBatchSize {
			processed, err := s.service.ProcessNextByEvent(context.Background(), time.Now().UTC(), eventType, s.mailer.Send)
			if err != nil {
				if kit.Logger != nil {
					kit.Logger.Error("shop notification delivery failed")
				}
				break
			}
			if !processed {
				break
			}
		}
	}
}
