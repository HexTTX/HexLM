package services

import (
	"context"
	"sync"
	"time"

	"hexlm/internal/kit"

	"go.uber.org/zap"
)

const webhookEventSchedulerName = "webhook_events"

// webhookEventTick is how often due events go out; the time scans run every minute and the
// retention sweep every hour, on the same ticks.
const (
	webhookEventTick       = 15 * time.Second
	webhookEventScanEvery  = time.Minute
	webhookEventSweepEvery = time.Hour
)

type webhookEventScheduler struct {
	service   *WebhookEventService
	now       func() time.Time
	stopChan  chan struct{}
	stopOnce  sync.Once
	lastScan  time.Time
	lastSweep time.Time
}

// StartWebhookEventScheduler starts the outbound event worker: it posts due events, queues the
// time events a scan finds and deletes events past their keep time. One instance at a time does
// the work, under the scheduler lease.
//
// Lifecycle: StopWebhookEventScheduler ends it; WaitWebhookEventScheduler waits for it.
func StartWebhookEventScheduler() {
	scheduler := &webhookEventScheduler{service: NewWebhookEventService(nil), now: time.Now, stopChan: make(chan struct{})}
	if !serviceSchedulerWaits.begin(webhookEventSchedulerName, scheduler.stop) {
		if kit.Logger != nil {
			kit.Logger.Warn("webhook event scheduler already running")
		}
		return
	}
	go func() {
		defer serviceSchedulerWaits.finish(webhookEventSchedulerName)
		scheduler.run()
	}()
}

// StopWebhookEventScheduler requests graceful scheduler shutdown.
func StopWebhookEventScheduler() {
	serviceSchedulerWaits.stop(webhookEventSchedulerName)
}

// WaitWebhookEventScheduler waits for the scheduler to stop.
func WaitWebhookEventScheduler(ctx context.Context) error {
	return serviceSchedulerWaits.wait(webhookEventSchedulerName, ctx)
}

func (s *webhookEventScheduler) run() {
	ticker := time.NewTicker(webhookEventTick)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopChan:
			return
		case <-ticker.C:
			s.process()
		}
	}
}

func (s *webhookEventScheduler) process() {
	if s.service == nil || s.service.db == nil {
		return
	}
	runAsSchedulerLeaseOwnerContext(s.service.db, webhookEventSchedulerName, func(leaseCtx context.Context) {
		now := s.now()
		if now.Sub(s.lastScan) >= webhookEventScanEvery {
			s.lastScan = now
			if _, err := s.service.ScanTimeEvents(now); err != nil && kit.Logger != nil {
				kit.Logger.Warn("webhook time event scan failed", zap.Error(err))
			}
		}
		if leaseCtx.Err() != nil {
			return
		}
		if _, err := s.service.DeliverDue(leaseCtx, now); err != nil && kit.Logger != nil {
			kit.Logger.Warn("webhook event delivery failed", zap.Error(err))
		}
		if leaseCtx.Err() != nil {
			return
		}
		if now.Sub(s.lastSweep) >= webhookEventSweepEvery {
			s.lastSweep = now
			if _, err := s.service.SweepDeliveries(now); err != nil && kit.Logger != nil {
				kit.Logger.Warn("webhook event sweep failed", zap.Error(err))
			}
		}
	})
}

func (s *webhookEventScheduler) stop() {
	s.stopOnce.Do(func() { close(s.stopChan) })
}
