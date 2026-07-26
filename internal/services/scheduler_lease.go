package services

import (
	"time"

	"gorm.io/gorm"
	"hexlm/database/core"
	"hexlm/internal/kit"
)

type SchedulerLeaseService struct{ db *gorm.DB }

const schedulerLeaseTTL = 2 * time.Minute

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

func schedulerLeaseOwnerID() string {
	return core.SchedulerLeaseOwnerID()
}

func runAsSchedulerLeaseOwner(db *gorm.DB, taskName string, fn func()) bool {
	acquired, err := NewSchedulerLeaseService(db).Acquire(taskName, schedulerLeaseOwnerID(), time.Now(), schedulerLeaseTTL)
	if err != nil {
		kit.SugaredLogger.Warnf("scheduler lease %s unavailable: %v", taskName, err)
		return false
	}
	if !acquired {
		return false
	}
	fn()
	return true
}
