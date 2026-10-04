package services

import (
	"context"
	"sync"
	"time"

	"hexlm/internal/kit"

	"go.uber.org/zap"
)

const levelSchedulerName = "user_levels"

// levelSettleEvery is how often the settlement looks for a business day that ended; the work is
// done once per line and day, so the ticks in between cost a read of the line settings.
const levelSettleEvery = 10 * time.Minute

type levelScheduler struct {
	service  *LevelService
	now      func() time.Time
	stopChan chan struct{}
	stopOnce sync.Once
}

// StartLevelScheduler starts the daily user level settlement: soon after a business day ends it
// settles that day on every line that keeps user levels, and catches up on missed days. One
// instance at a time does the work, under the scheduler lease.
//
// Lifecycle: StopLevelScheduler ends it; WaitLevelScheduler waits for it.
func StartLevelScheduler() {
	scheduler := &levelScheduler{service: NewLevelService(nil), now: time.Now, stopChan: make(chan struct{})}
	if !serviceSchedulerWaits.begin(levelSchedulerName, scheduler.stop) {
		if kit.Logger != nil {
			kit.Logger.Warn("user level scheduler already running")
		}
		return
	}
	go func() {
		defer serviceSchedulerWaits.finish(levelSchedulerName)
		scheduler.run()
	}()
}

// StopLevelScheduler requests graceful scheduler shutdown.
func StopLevelScheduler() {
	serviceSchedulerWaits.stop(levelSchedulerName)
}

// WaitLevelScheduler waits for the scheduler to stop.
func WaitLevelScheduler(ctx context.Context) error {
	return serviceSchedulerWaits.wait(levelSchedulerName, ctx)
}

func (s *levelScheduler) run() {
	s.process()
	ticker := time.NewTicker(levelSettleEvery)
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

func (s *levelScheduler) process() {
	if s.service == nil || s.service.db == nil {
		return
	}
	runAsSchedulerLeaseOwner(s.service.db, levelSchedulerName, func() {
		settled, err := s.service.SettleDue(s.now())
		if kit.Logger == nil {
			return
		}
		if err != nil {
			kit.Logger.Warn("user level settlement failed", zap.Error(err))
		} else if settled > 0 {
			kit.Logger.Info("user level days settled", zap.Int("line_days", settled))
		}
	})
}

func (s *levelScheduler) stop() {
	s.stopOnce.Do(func() { close(s.stopChan) })
}
