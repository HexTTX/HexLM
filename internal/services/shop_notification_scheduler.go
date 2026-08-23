/******************************************************************************
 *  File: internal/services/shop_notification_scheduler.go
 *  Description: Business service for shop / notification / scheduler, providing shopNotificationScheduler and related types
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

const shopNotificationSchedulerName = "shop_notification_delivery"

type shopNotificationScheduler struct {
	service  shopNotificationSchedulerService
	sender   ShopNotificationSender
	ctx      context.Context
	cancel   context.CancelFunc
	ticker   *time.Ticker
	stopChan chan struct{}
	stopOnce sync.Once
	registry *schedulerWaitRegistry
}

type shopNotificationSchedulerService interface {
	RecoverExpiredClaims(context.Context, time.Time, int) (int64, error)
	ProcessNextByEvent(context.Context, time.Time, string, ShopNotificationSender) (bool, error)
}

func StartShopNotificationDeliveryScheduler() {
	ctx, cancel := context.WithCancel(context.Background())
	scheduler := &shopNotificationScheduler{
		service:  NewProvider(nil).ShopNotificationDelivery(),
		sender:   NewShopRecoveryMailer().Send,
		ctx:      ctx,
		cancel:   cancel,
		stopChan: make(chan struct{}),
	}
	startShopNotificationScheduler(serviceSchedulerWaits, scheduler, ShopNotificationCheckInterval)
}

func startShopNotificationScheduler(registry *schedulerWaitRegistry, scheduler *shopNotificationScheduler, interval time.Duration) bool {
	if !registry.begin(shopNotificationSchedulerName, scheduler.stop) {
		if kit.Logger != nil {
			kit.Logger.Warn("shop notification delivery scheduler already running")
		}
		return false
	}
	scheduler.registry = registry
	scheduler.ticker = time.NewTicker(interval)
	go scheduler.run()
	return true
}

func StopShopNotificationDeliveryScheduler() {
	serviceSchedulerWaits.stop(shopNotificationSchedulerName)
}

func WaitShopNotificationDeliveryScheduler(ctx context.Context) error {
	return serviceSchedulerWaits.wait(shopNotificationSchedulerName, ctx)
}

func (s *shopNotificationScheduler) stop() {
	s.stopOnce.Do(func() {
		if s.cancel != nil {
			s.cancel()
		}
		close(s.stopChan)
	})
}

func (s *shopNotificationScheduler) context() context.Context {
	if s.ctx != nil {
		return s.ctx
	}
	return context.Background()
}

func (s *shopNotificationScheduler) run() {
	registry := s.registry
	if registry == nil {
		registry = serviceSchedulerWaits
	}
	defer registry.finish(shopNotificationSchedulerName)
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
	ctx := s.context()
	if _, err := s.service.RecoverExpiredClaims(ctx, time.Now().UTC(), ShopNotificationBatchSize); err != nil && kit.Logger != nil {
		kit.Logger.Error("shop notification lease recovery failed", zap.Error(err))
	}
	events := []string{
		ShopRecoveryNotificationEvent,
		ShopDeliveryNotificationEvent,
		ShopRefundedNotificationEvent,
		ShopRefundFailedNotificationEvent,
	}
	for _, eventType := range events {
		for range ShopNotificationBatchSize {
			processed, err := s.service.ProcessNextByEvent(ctx, time.Now().UTC(), eventType, s.sender)
			if err != nil {
				if kit.Logger != nil {
					kit.Logger.Error("shop notification delivery failed", zap.String("event_type", eventType), zap.Error(err))
				}
				break
			}
			if !processed {
				break
			}
		}
	}
}
