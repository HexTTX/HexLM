package services

import (
	"context"
	"fmt"
	"sync"
	"time"

	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"
)

const shopFulfillmentSchedulerName = "shop_fulfillment"

type shopFulfillmentScheduler struct {
	service  *ShopFulfillmentService
	ticker   *time.Ticker
	stopChan chan struct{}
	stopOnce sync.Once
}

func StartShopFulfillmentScheduler() {
	scheduler := &shopFulfillmentScheduler{
		service: NewProvider(nil).ShopFulfillment(), ticker: time.NewTicker(ShopFulfillmentCheckInterval), stopChan: make(chan struct{}),
	}
	if !serviceSchedulerWaits.begin(shopFulfillmentSchedulerName, scheduler.stop) {
		return
	}
	go scheduler.run()
}

func StopShopFulfillmentScheduler() { serviceSchedulerWaits.stop(shopFulfillmentSchedulerName) }

func WaitShopFulfillmentScheduler(ctx context.Context) error {
	return serviceSchedulerWaits.wait(shopFulfillmentSchedulerName, ctx)
}

func (s *shopFulfillmentScheduler) stop() { s.stopOnce.Do(func() { close(s.stopChan) }) }

func (s *shopFulfillmentScheduler) run() {
	defer serviceSchedulerWaits.finish(shopFulfillmentSchedulerName)
	defer s.ticker.Stop()
	defer func() {
		if recovered := recover(); recovered != nil {
			if kit.Logger != nil {
				kit.Logger.Error("shop fulfillment scheduler panicked")
			}
			alert.SendEvent("system.scheduler_panic", alert.LevelCritical,
				"scheduler_panic:"+shopFulfillmentSchedulerName, "商城履约调度器崩溃",
				fmt.Sprintf("商城履约租约恢复调度器异常停止: %v", recovered),
				alert.Field{Key: "scheduler", Value: shopFulfillmentSchedulerName}, alert.Field{Key: "panic", Value: fmt.Sprint(recovered)})
		}
	}()
	s.recoverExpired()
	s.processDue()
	for {
		select {
		case <-s.stopChan:
			return
		case now := <-s.ticker.C:
			if _, err := s.service.RecoverExpiredClaims(context.Background(), now.UTC(), ShopFulfillmentBatchSize); err != nil && kit.Logger != nil {
				kit.Logger.Error("shop fulfillment lease recovery failed")
			}
			s.processDueAt(now.UTC())
		}
	}
}

func (s *shopFulfillmentScheduler) recoverExpired() {
	if _, err := s.service.RecoverExpiredClaims(context.Background(), time.Now().UTC(), ShopFulfillmentBatchSize); err != nil && kit.Logger != nil {
		kit.Logger.Error("shop fulfillment lease recovery failed")
	}
}

func (s *shopFulfillmentScheduler) processDue() {
	s.processDueAt(time.Now().UTC())
}

func (s *shopFulfillmentScheduler) processDueAt(now time.Time) {
	if _, err := NewShopCardFulfillmentService(s.service.db).ProcessDueTasks(context.Background(), now, ShopFulfillmentBatchSize); err != nil && kit.Logger != nil {
		kit.Logger.Error("shop fulfillment processing failed")
	}
}
