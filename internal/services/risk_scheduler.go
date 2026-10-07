package services

import (
	"context"
	"hexlm/config"
	"sync"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

const riskSchedulerName = "risk"

const (
	// riskStepDownInterval is how often running enforcement is checked for records that ran out.
	riskStepDownInterval = time.Minute
	// riskSignalSweepInterval is how often signals past their retention are deleted.
	riskSignalSweepInterval = time.Hour
	// signalQueueSize bounds the signals waiting for the background writer.
	signalQueueSize = 1024
	// signalWriteBatch is how many queued signals one insert takes.
	signalWriteBatch = 100
)

// signalQueue hands risk signals to a background writer so a request does not wait on the insert.
// A signal it cannot take is written by the caller instead: signals are evidence and none is
// dropped.
//
// Concurrency: Safe for concurrent use. mu is held for reading while a signal is offered and for
// writing while the writer starts or stops, so after a stop no signal can slip into a queue that
// nobody drains any more.
type signalQueue struct {
	mu      sync.RWMutex
	running bool // Guarded by mu
	queue   chan models.RiskSignal
}

var riskSignals = &signalQueue{queue: make(chan models.RiskSignal, signalQueueSize)}

// offer queues a signal and reports whether it did.
func (q *signalQueue) offer(signal models.RiskSignal) bool {
	q.mu.RLock()
	defer q.mu.RUnlock()
	if !q.running {
		return false
	}
	select {
	case q.queue <- signal:
		return true
	default:
		return false
	}
}

func (q *signalQueue) setRunning(running bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.running = running
}

// take returns up to limit queued signals without waiting.
func (q *signalQueue) take(limit int) []models.RiskSignal {
	var batch []models.RiskSignal
	for len(batch) < limit {
		select {
		case signal := <-q.queue:
			batch = append(batch, signal)
		default:
			return batch
		}
	}
	return batch
}

// writeSignals inserts one batch of signals.
func writeSignals(db *gorm.DB, batch []models.RiskSignal) {
	if len(batch) == 0 || db == nil {
		return
	}
	if err := db.CreateInBatches(batch, signalWriteBatch).Error; err != nil && kit.Logger != nil {
		kit.Logger.Warn("risk signals could not be written", zap.Int("count", len(batch)), zap.Error(err))
	}
}

type riskScheduler struct {
	service  *RiskService
	now      func() time.Time
	stopChan chan struct{}
	stopOnce sync.Once
}

// StartRiskScheduler starts the background work of risk handling: the signal writer, and a pass
// each minute that steps down enforcement whose time ran out, deleting signals past their
// retention once an hour.
//
// Lifecycle: StopRiskScheduler ends both loops; the writer first writes every signal still queued.
func StartRiskScheduler() {
	scheduler := &riskScheduler{service: NewRiskService(nil), now: time.Now, stopChan: make(chan struct{})}
	if !serviceSchedulerWaits.begin(riskSchedulerName, scheduler.stop) {
		if kit.Logger != nil {
			kit.Logger.Warn("risk scheduler already running")
		}
		return
	}
	riskSignals.setRunning(true)
	var loops sync.WaitGroup
	loops.Add(2)
	go func() {
		defer loops.Done()
		scheduler.writeLoop()
	}()
	go func() {
		defer loops.Done()
		scheduler.passLoop()
	}()
	go func() {
		loops.Wait()
		serviceSchedulerWaits.finish(riskSchedulerName)
	}()
}

// StopRiskScheduler requests graceful scheduler shutdown.
func StopRiskScheduler() {
	serviceSchedulerWaits.stop(riskSchedulerName)
}

// WaitRiskScheduler waits for the scheduler to stop.
func WaitRiskScheduler(ctx context.Context) error {
	return serviceSchedulerWaits.wait(riskSchedulerName, ctx)
}

func (s *riskScheduler) writeLoop() {
	for {
		select {
		case <-s.stopChan:
			riskSignals.setRunning(false)
			for batch := riskSignals.take(signalWriteBatch); len(batch) > 0; batch = riskSignals.take(signalWriteBatch) {
				writeSignals(s.service.db, batch)
			}
			return
		case signal := <-riskSignals.queue:
			writeSignals(s.service.db, append([]models.RiskSignal{signal}, riskSignals.take(signalWriteBatch-1)...))
		}
	}
}

func (s *riskScheduler) passLoop() {
	var lastSweep, lastScore time.Time
	pass := func() {
		if s.service.db == nil {
			return
		}
		runAsSchedulerLeaseOwner(s.service.db, riskSchedulerName, func() {
			now := s.now()
			sweep := now.Sub(lastSweep) >= riskSignalSweepInterval
			s.service.RunRiskPass(now, sweep)
			if sweep {
				lastSweep = now
			}
			if now.Sub(lastScore) >= time.Duration(config.GetRiskScore().CycleSeconds)*time.Second {
				s.service.runScoreCycle(now)
				lastScore = now
			}
		})
	}
	pass()
	ticker := time.NewTicker(riskStepDownInterval)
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

func (s *riskScheduler) stop() {
	s.stopOnce.Do(func() { close(s.stopChan) })
}

// RunRiskPass steps down the enforcement that ran out and, when sweep is set, deletes the signals
// past their retention; the scheduler calls it, and failures are logged rather than returned.
func (s *RiskService) RunRiskPass(now time.Time, sweep bool) {
	result, err := s.StepDown(now)
	if kit.Logger != nil {
		if err != nil {
			kit.Logger.Warn("enforcement step-down failed", zap.Error(err))
		} else if result.SteppedDown+result.Expired > 0 {
			kit.Logger.Info("enforcement stepped down", zap.Int("stepped_down", result.SteppedDown), zap.Int("expired", result.Expired))
		}
	}
	if !sweep {
		return
	}
	deleted, err := s.SweepSignals(now)
	if err != nil && kit.Logger != nil {
		kit.Logger.Warn("risk signal retention sweep failed", zap.Error(err))
	} else if deleted > 0 && kit.Logger != nil {
		kit.Logger.Info("risk signals past retention deleted", zap.Int64("deleted", deleted))
	}
}

// runScoreCycle runs one score cycle for the scheduler, logging what it did or why it failed.
func (s *RiskService) runScoreCycle(now time.Time) {
	written, err := s.RunScoreCycle(now)
	if kit.Logger == nil {
		return
	}
	if err != nil {
		kit.Logger.Warn("trust score cycle failed", zap.Error(err))
	} else if written > 0 {
		kit.Logger.Info("trust score enforcement written", zap.Int("records", written))
	}
}
