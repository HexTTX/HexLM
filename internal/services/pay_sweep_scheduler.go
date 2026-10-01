package services

import (
	"context"
	"sync"
	"time"

	"hexlm/internal/kit"

	"go.uber.org/zap"
)

const paySweepSchedulerName = "pay_sweep"

// paySweepInterval is how often started payments are asked about and expired ones closed.
const paySweepInterval = time.Minute

type paySweepScheduler struct {
	service  *PaymentFlowService
	now      func() time.Time
	stopChan chan struct{}
	stopOnce sync.Once
}

// StartPaySweepScheduler starts a pass each minute that asks the channels about started payments
// and closes the ones whose window has passed. Only the instance holding the lease runs a pass.
//
// Lifecycle: StopPaySweepScheduler ends the loop after the pass in progress.
func StartPaySweepScheduler() {
	scheduler := &paySweepScheduler{service: NewPaymentFlowService(nil), now: time.Now, stopChan: make(chan struct{})}
	if !serviceSchedulerWaits.begin(paySweepSchedulerName, scheduler.stop) {
		if kit.Logger != nil {
			kit.Logger.Warn("pay sweep scheduler already running")
		}
		return
	}
	go func() {
		defer serviceSchedulerWaits.finish(paySweepSchedulerName)
		scheduler.loop()
	}()
}

// StopPaySweepScheduler requests graceful scheduler shutdown.
func StopPaySweepScheduler() {
	serviceSchedulerWaits.stop(paySweepSchedulerName)
}

// WaitPaySweepScheduler waits for the scheduler to stop.
func WaitPaySweepScheduler(ctx context.Context) error {
	return serviceSchedulerWaits.wait(paySweepSchedulerName, ctx)
}

func (s *paySweepScheduler) loop() {
	pass := func() {
		if s.service.db == nil {
			return
		}
		runAsSchedulerLeaseOwner(s.service.db, paySweepSchedulerName, func() {
			s.service.RunSweepPass(s.now())
		})
	}
	pass()
	ticker := time.NewTicker(paySweepInterval)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopChan:
			return
		case <-ticker.C:
			pass()
		}
	}
}

func (s *paySweepScheduler) stop() {
	s.stopOnce.Do(func() { close(s.stopChan) })
}

// RunSweepPass runs one sweep; the scheduler calls it, and failures are logged rather than returned.
func (s *PaymentFlowService) RunSweepPass(now time.Time) {
	result, err := s.Sweep(now)
	if kit.Logger == nil {
		return
	}
	if err != nil {
		kit.Logger.Warn("pay sweep failed", zap.Error(err))
	} else if result.Paid+result.Closed > 0 {
		kit.Logger.Info("pay sweep settled purchases", zap.Int("paid", result.Paid), zap.Int("closed", result.Closed), zap.Int("asked", result.Asked))
	}
}
