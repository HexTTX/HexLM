/******************************************************************************
 *  File: internal/services/shop_fulfillment_scheduler.go
 *  Description: Business service for shop / fulfillment / scheduler, providing shopFulfillmentScheduler and related types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-08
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
	"fmt"
	"sync"
	"time"

	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"

	"go.uber.org/zap"
)

const shopFulfillmentSchedulerName = "shop_fulfillment"

type shopFulfillmentScheduler struct {
	service  shopFulfillmentSchedulerService
	process  func(context.Context, time.Time, int) (int, error)
	ctx      context.Context
	cancel   context.CancelFunc
	ticker   *time.Ticker
	stopChan chan struct{}
	stopOnce sync.Once
	registry *schedulerWaitRegistry
}

type shopFulfillmentSchedulerService interface {
	RecoverExpiredClaims(context.Context, time.Time, int) (int64, error)
}

func StartShopFulfillmentScheduler() {
	service := NewProvider(nil).ShopFulfillment()
	ctx, cancel := context.WithCancel(context.Background())
	scheduler := &shopFulfillmentScheduler{
		service:  service,
		process:  NewShopCardFulfillmentService(service.db).ProcessDueTasks,
		ctx:      ctx,
		cancel:   cancel,
		ticker:   time.NewTicker(ShopFulfillmentCheckInterval),
		stopChan: make(chan struct{}),
	}
	if !serviceSchedulerWaits.begin(shopFulfillmentSchedulerName, scheduler.stop) {
		return
	}
	scheduler.registry = serviceSchedulerWaits
	go scheduler.run()
}

func StopShopFulfillmentScheduler() { serviceSchedulerWaits.stop(shopFulfillmentSchedulerName) }

func WaitShopFulfillmentScheduler(ctx context.Context) error {
	return serviceSchedulerWaits.wait(shopFulfillmentSchedulerName, ctx)
}

func (s *shopFulfillmentScheduler) stop() {
	s.stopOnce.Do(func() {
		if s.cancel != nil {
			s.cancel()
		}
		close(s.stopChan)
	})
}

func (s *shopFulfillmentScheduler) context() context.Context {
	if s.ctx != nil {
		return s.ctx
	}
	return context.Background()
}

func (s *shopFulfillmentScheduler) run() {
	registry := s.registry
	if registry == nil {
		registry = serviceSchedulerWaits
	}
	var runErr error
	defer func() { registry.finishWithError(shopFulfillmentSchedulerName, runErr) }()
	defer s.ticker.Stop()
	defer func() {
		if recovered := recover(); recovered != nil {
			runErr = fmt.Errorf("shop fulfillment scheduler panicked: %v", recovered)
			if kit.Logger != nil {
				kit.Logger.Error("shop fulfillment scheduler panicked", zap.Any("panic", recovered))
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
			s.recoverExpiredAt(now.UTC())
			s.processDueAt(now.UTC())
		}
	}
}

func (s *shopFulfillmentScheduler) recoverExpired() {
	s.recoverExpiredAt(time.Now().UTC())
}

func (s *shopFulfillmentScheduler) processDue() {
	s.processDueAt(time.Now().UTC())
}

func (s *shopFulfillmentScheduler) processDueAt(now time.Time) {
	if _, err := s.process(s.context(), now, ShopFulfillmentBatchSize); err != nil && kit.Logger != nil {
		kit.Logger.Error("shop fulfillment processing failed", zap.Error(err))
	}
}

func (s *shopFulfillmentScheduler) recoverExpiredAt(now time.Time) {
	if _, err := s.service.RecoverExpiredClaims(s.context(), now, ShopFulfillmentBatchSize); err != nil && kit.Logger != nil {
		kit.Logger.Error("shop fulfillment lease recovery failed", zap.Error(err))
	}
}
