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

// payReconInterval is how often a reconciliation pass looks for bill days still to do; each day is
// pulled at most once a calendar day, so most passes only read the run table.
const payReconInterval = time.Hour

// commissionPromoteInterval is how often locked commissions past their guard period are written
// settlable; the pages read the state by the clock, so the write only keeps the table honest.
const commissionPromoteInterval = time.Hour

type paySweepScheduler struct {
	service  *PaymentFlowService
	now      func() time.Time
	stopChan chan struct{}
	stopOnce sync.Once
}

// StartPaySweepScheduler starts a pass each minute that asks the channels about started payments,
// closes the ones whose window has passed, retries failed grants, follows refunds in flight,
// sends due order mails and reminds owners of console orders still unpaid after a day, adding a
// reconciliation pass, the promotion of commissions past their guard period and the close of agents'
// finished months once an hour. Only the instance holding the lease runs a pass.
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
	var lastRecon, lastPromote time.Time
	pass := func() {
		if s.service.db == nil {
			return
		}
		runAsSchedulerLeaseOwnerContext(s.service.db, paySweepSchedulerName, func(leaseCtx context.Context) {
			now := s.now()
			s.service.RunSweepPass(now)
			if leaseCtx.Err() != nil {
				return
			}
			NewRefundService(s.service.db).RunRefundPass(now)
			if leaseCtx.Err() != nil {
				return
			}
			NewStoreCheckoutService(s.service.db).RunOrderMailPass(now)
			if leaseCtx.Err() != nil {
				return
			}
			NewOrderService(s.service.db).RunUnpaidPass(now)
			if leaseCtx.Err() != nil {
				return
			}
			if now.Sub(lastRecon) >= payReconInterval {
				s.service.RunReconcilePass(now)
				lastRecon = now
			}
			if leaseCtx.Err() != nil {
				return
			}
			if now.Sub(lastPromote) >= commissionPromoteInterval {
				NewCommissionService(s.service.db).RunPromotePass(now)
				if leaseCtx.Err() != nil {
					return
				}
				NewGradeService(s.service.db).RunClosePass(now)
				lastPromote = now
			}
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
	} else if result.Paid+result.Closed+result.Retried > 0 {
		kit.Logger.Info("pay sweep settled purchases", zap.Int("paid", result.Paid), zap.Int("closed", result.Closed),
			zap.Int("asked", result.Asked), zap.Int("retried", result.Retried))
	}
}

// RunReconcilePass runs one reconciliation pass; failures are logged rather than returned, and
// days that did not get done are reported per config through the alert channels.
func (s *PaymentFlowService) RunReconcilePass(now time.Time) {
	result, err := s.Reconcile(now)
	if kit.Logger == nil {
		return
	}
	if err != nil {
		kit.Logger.Warn("reconciliation pass failed", zap.Error(err))
	} else if result.Done+result.Failed > 0 {
		kit.Logger.Info("reconciliation pass finished", zap.Int("done", result.Done), zap.Int("failed", result.Failed), zap.Int("cases_opened", result.CasesOpened))
	}
}
