package services

import (
	"context"
	"sync"
	"time"

	"hexlm/internal/kit"

	"go.uber.org/zap"
)

const (
	verifyCodeSchedulerName = "verify_code"
	verifyCodeSweepInterval = 10 * time.Minute
)

type verifyCodeScheduler struct {
	service  *VerifyCodeService
	interval time.Duration
	now      func() time.Time
	stopChan chan struct{}
	done     chan struct{}
	stopOnce sync.Once
}

// StartVerifyCodeScheduler starts the periodic sweep of sign-up and recovery codes: deleting code
// requests and codes past retention, and failing sends a stopped process left queued.
func StartVerifyCodeScheduler() {
	scheduler := &verifyCodeScheduler{
		service: NewVerifyCodeService(nil), interval: verifyCodeSweepInterval, now: time.Now,
		stopChan: make(chan struct{}), done: make(chan struct{}),
	}
	if !serviceSchedulerWaits.begin(verifyCodeSchedulerName, scheduler.stop) {
		if kit.Logger != nil {
			kit.Logger.Warn("verification code scheduler already running")
		}
		return
	}
	go func() {
		defer serviceSchedulerWaits.finish(verifyCodeSchedulerName)
		scheduler.run()
	}()
}

// StopVerifyCodeScheduler requests graceful scheduler shutdown.
func StopVerifyCodeScheduler() {
	serviceSchedulerWaits.stop(verifyCodeSchedulerName)
}

// WaitVerifyCodeScheduler waits for the scheduler to stop.
func WaitVerifyCodeScheduler(ctx context.Context) error {
	return serviceSchedulerWaits.wait(verifyCodeSchedulerName, ctx)
}

func (s *verifyCodeScheduler) run() {
	defer close(s.done)
	s.process()
	ticker := time.NewTicker(s.interval)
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

func (s *verifyCodeScheduler) process() {
	if s.service == nil || s.service.db == nil {
		return
	}
	runAsSchedulerLeaseOwner(s.service.db, verifyCodeSchedulerName, func() {
		if err := s.service.Sweep(s.now()); err != nil && kit.Logger != nil {
			kit.Logger.Warn("verification code sweep failed", zap.Error(err))
		}
	})
}

func (s *verifyCodeScheduler) stop() {
	s.stopOnce.Do(func() { close(s.stopChan) })
}
