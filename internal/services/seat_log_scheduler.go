package services

import (
	"context"
	"sync"
	"time"

	"hexlm/internal/kit"

	"go.uber.org/zap"
)

const seatLogSchedulerName = "seat_log_retention"

// seatLogSweepInterval is how often seat log rows past their retention are deleted.
const seatLogSweepInterval = time.Hour

type seatLogScheduler struct {
	service  *OrganizationService
	now      func() time.Time
	stopChan chan struct{}
	stopOnce sync.Once
}

// StartSeatLogRetentionScheduler starts the hourly pass that deletes seat log rows whose last
// decision is older than log_lifecycle.seat_log_days.
//
// Lifecycle: StopSeatLogRetentionScheduler ends it; WaitSeatLogRetentionScheduler waits for it.
func StartSeatLogRetentionScheduler() {
	scheduler := &seatLogScheduler{service: NewOrganizationService(nil), now: time.Now, stopChan: make(chan struct{})}
	if !serviceSchedulerWaits.begin(seatLogSchedulerName, scheduler.stop) {
		if kit.Logger != nil {
			kit.Logger.Warn("seat log retention scheduler already running")
		}
		return
	}
	go func() {
		defer serviceSchedulerWaits.finish(seatLogSchedulerName)
		scheduler.run()
	}()
}

// StopSeatLogRetentionScheduler requests graceful scheduler shutdown.
func StopSeatLogRetentionScheduler() {
	serviceSchedulerWaits.stop(seatLogSchedulerName)
}

// WaitSeatLogRetentionScheduler waits for the scheduler to stop.
func WaitSeatLogRetentionScheduler(ctx context.Context) error {
	return serviceSchedulerWaits.wait(seatLogSchedulerName, ctx)
}

func (s *seatLogScheduler) run() {
	s.process()
	ticker := time.NewTicker(seatLogSweepInterval)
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

func (s *seatLogScheduler) process() {
	if s.service == nil || s.service.db == nil {
		return
	}
	runAsSchedulerLeaseOwner(s.service.db, seatLogSchedulerName, func() {
		deleted, err := s.service.SweepSeatLogs(s.now())
		if kit.Logger == nil {
			return
		}
		if err != nil {
			kit.Logger.Warn("seat log retention sweep failed", zap.Error(err))
		} else if deleted > 0 {
			kit.Logger.Info("seat log rows past retention deleted", zap.Int64("deleted", deleted))
		}
	})
}

func (s *seatLogScheduler) stop() {
	s.stopOnce.Do(func() { close(s.stopChan) })
}
