package services

import (
	"context"
	"sync"
	"time"

	"hexlm/internal/kit"
)

const reachSchedulerName = "reach"

type reachScheduler struct {
	service  *PushService
	interval time.Duration
	now      func() time.Time
	stopChan chan struct{}
	done     chan struct{}
	stopOnce sync.Once
}

// StartReachScheduler starts the periodic pass over in-client messages: withdrawing the ones whose
// moment has passed, deleting finished ones past retention, and writing the scene reminders due.
func StartReachScheduler() {
	scheduler := &reachScheduler{
		service: NewPushService(nil), interval: reachScanInterval, now: time.Now,
		stopChan: make(chan struct{}), done: make(chan struct{}),
	}
	if !serviceSchedulerWaits.begin(reachSchedulerName, scheduler.stop) {
		if kit.Logger != nil {
			kit.Logger.Warn("in-client message scheduler already running")
		}
		return
	}
	go func() {
		defer serviceSchedulerWaits.finish(reachSchedulerName)
		scheduler.run()
	}()
}

// StopReachScheduler requests graceful scheduler shutdown.
func StopReachScheduler() {
	serviceSchedulerWaits.stop(reachSchedulerName)
}

// WaitReachScheduler waits for the scheduler to stop.
func WaitReachScheduler(ctx context.Context) error {
	return serviceSchedulerWaits.wait(reachSchedulerName, ctx)
}

func (s *reachScheduler) run() {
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

// process runs one pass on the instance that holds the lease, so two instances never write the
// same reminder twice at once; the unique scene key would refuse the second anyway.
func (s *reachScheduler) process() {
	if s.service == nil || s.service.db == nil {
		return
	}
	runAsSchedulerLeaseOwner(s.service.db, reachSchedulerName, func() {
		s.service.RunReachPass(s.now())
	})
}

func (s *reachScheduler) stop() {
	s.stopOnce.Do(func() { close(s.stopChan) })
}
