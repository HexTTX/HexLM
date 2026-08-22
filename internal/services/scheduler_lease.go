package services

import (
	"sync/atomic"
	"time"

	"gorm.io/gorm"
	"hexlm/database/core"
	"hexlm/internal/kit"
)

type SchedulerLeaseService struct{ db *gorm.DB }

const schedulerLeaseTTL = 2 * time.Minute

type schedulerLeaseClient interface {
	Acquire(taskName, ownerID string, now time.Time, ttl time.Duration) (bool, error)
	Renew(taskName, ownerID string, now time.Time, ttl time.Duration) error
	Release(taskName, ownerID string) error
}

func NewSchedulerLeaseService(db *gorm.DB) *SchedulerLeaseService {
	return &SchedulerLeaseService{db: db}
}

// Acquire claims a task when it is unowned, owned by this instance, or expired.
func (s *SchedulerLeaseService) Acquire(taskName, ownerID string, now time.Time, ttl time.Duration) (bool, error) {
	return core.AcquireSchedulerLease(s.db, taskName, ownerID, now, ttl)
}

func (s *SchedulerLeaseService) Release(taskName, ownerID string) error {
	return core.ReleaseSchedulerLease(s.db, taskName, ownerID)
}

func (s *SchedulerLeaseService) Renew(taskName, ownerID string, now time.Time, ttl time.Duration) error {
	return core.RenewSchedulerLease(s.db, taskName, ownerID, now, ttl)
}

func schedulerLeaseOwnerID() string {
	return core.SchedulerLeaseOwnerID()
}

func runAsSchedulerLeaseOwner(db *gorm.DB, taskName string, fn func()) bool {
	return runAsSchedulerLeaseOwnerWith(
		NewSchedulerLeaseService(db),
		taskName,
		schedulerLeaseOwnerID(),
		schedulerLeaseTTL,
		schedulerLeaseTTL/3,
		time.Now,
		fn,
	)
}

func runAsSchedulerLeaseOwnerWith(client schedulerLeaseClient, taskName, ownerID string, ttl, renewInterval time.Duration, now func() time.Time, fn func()) bool {
	if ttl <= 0 {
		if kit.SugaredLogger != nil {
			kit.SugaredLogger.Warnf("scheduler lease %s has invalid ttl %s", taskName, ttl)
		}
		return false
	}
	if renewInterval <= 0 {
		renewInterval = ttl / 3
	}
	if renewInterval <= 0 {
		if kit.SugaredLogger != nil {
			kit.SugaredLogger.Warnf("scheduler lease %s has invalid renewal interval", taskName)
		}
		return false
	}
	acquired, err := client.Acquire(taskName, ownerID, now(), ttl)
	if err != nil {
		if kit.SugaredLogger != nil {
			kit.SugaredLogger.Warnf("scheduler lease %s unavailable: %v", taskName, err)
		}
		return false
	}
	if !acquired {
		return false
	}
	renewStop := make(chan struct{})
	renewDone := make(chan struct{})
	var renewFailed atomic.Bool
	go func() {
		defer close(renewDone)
		ticker := time.NewTicker(renewInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if err := client.Renew(taskName, ownerID, now(), ttl); err != nil {
					renewFailed.Store(true)
					if kit.SugaredLogger != nil {
						kit.SugaredLogger.Warnf("scheduler lease %s renewal failed: %v", taskName, err)
					}
				}
			case <-renewStop:
				return
			}
		}
	}()
	defer func() {
		close(renewStop)
		<-renewDone
		if err := client.Release(taskName, ownerID); err != nil && kit.SugaredLogger != nil {
			kit.SugaredLogger.Warnf("scheduler lease %s release failed: %v", taskName, err)
		}
	}()
	fn()
	return !renewFailed.Load()
}
