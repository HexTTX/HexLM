/******************************************************************************
 *  File: internal/services/scheduler_lease.go
 *  Description: Business service for scheduler / lease, providing SchedulerLeaseService and related types
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-26
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package services

import (
	"context"
	"sync/atomic"
	"time"

	"hexlm/database/core"
	"hexlm/internal/kit"

	"gorm.io/gorm"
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
	return runAsSchedulerLeaseOwnerContext(db, taskName, func(context.Context) {
		fn()
	})
}

// runAsSchedulerLeaseOwnerContext acquires the DB lease and runs fn with a context that is
// cancelled immediately if background lease renewal fails, preventing stale owners from continuing.
func runAsSchedulerLeaseOwnerContext(db *gorm.DB, taskName string, fn func(context.Context)) bool {
	return runAsSchedulerLeaseOwnerContextWith(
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
	return runAsSchedulerLeaseOwnerContextWith(client, taskName, ownerID, ttl, renewInterval, now, func(context.Context) {
		fn()
	})
}

func runAsSchedulerLeaseOwnerContextWith(client schedulerLeaseClient, taskName, ownerID string, ttl, renewInterval time.Duration, now func() time.Time, fn func(context.Context)) bool {
	renewInterval, ok := validateSchedulerLeaseSettings(client, taskName, ttl, renewInterval)
	if !ok {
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

	leaseCtx, cancelLease := context.WithCancel(context.Background())
	defer cancelLease()

	renewStop := make(chan struct{})
	renewDone := make(chan struct{})
	var renewFailed atomic.Bool
	go runSchedulerLeaseRenewer(schedulerLeaseRenewerState{
		client: client, taskName: taskName, ownerID: ownerID,
		ttl: ttl, renewInterval: renewInterval, now: now,
		renewStop: renewStop, renewDone: renewDone, renewFailed: &renewFailed,
		cancelLease: cancelLease,
	})
	defer releaseSchedulerLease(client, taskName, ownerID, renewStop, renewDone)

	fn(leaseCtx)
	return !renewFailed.Load()
}

// validateSchedulerLeaseSettings 校验租约参数，返回归一化后的续租间隔。
func validateSchedulerLeaseSettings(client schedulerLeaseClient, taskName string, ttl, renewInterval time.Duration) (time.Duration, bool) {
	if ttl <= 0 {
		if kit.SugaredLogger != nil {
			kit.SugaredLogger.Warnf("scheduler lease %s has invalid ttl %s", taskName, ttl)
		}
		return renewInterval, false
	}
	if renewInterval <= 0 {
		renewInterval = ttl / 3
	}
	if renewInterval <= 0 {
		if kit.SugaredLogger != nil {
			kit.SugaredLogger.Warnf("scheduler lease %s has invalid renewal interval", taskName)
		}
		return renewInterval, false
	}
	return renewInterval, true
}

// schedulerLeaseRenewerState 聚合续租 goroutine 所需的全部参数。
type schedulerLeaseRenewerState struct {
	client        schedulerLeaseClient
	taskName      string
	ownerID       string
	ttl           time.Duration
	renewInterval time.Duration
	now           func() time.Time
	renewStop     <-chan struct{}
	renewDone     chan<- struct{}
	renewFailed   *atomic.Bool
	cancelLease   context.CancelFunc
}

// runSchedulerLeaseRenewer 在后台定期续租，直到收到停止信号；续租失败立即取消任务上下文。
func runSchedulerLeaseRenewer(state schedulerLeaseRenewerState) {
	defer close(state.renewDone)
	ticker := time.NewTicker(state.renewInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			if err := state.client.Renew(state.taskName, state.ownerID, state.now(), state.ttl); err != nil {
				state.renewFailed.Store(true)
				if state.cancelLease != nil {
					state.cancelLease()
				}
				if kit.SugaredLogger != nil {
					kit.SugaredLogger.Warnf("scheduler lease %s renewal failed: %v", state.taskName, err)
				}
				return
			}
		case <-state.renewStop:
			return
		}
	}
}

// releaseSchedulerLease 停止续租并释放租约。
func releaseSchedulerLease(client schedulerLeaseClient, taskName, ownerID string, renewStop chan struct{}, renewDone chan struct{}) {
	close(renewStop)
	<-renewDone
	if err := client.Release(taskName, ownerID); err != nil && kit.SugaredLogger != nil {
		kit.SugaredLogger.Warnf("scheduler lease %s release failed: %v", taskName, err)
	}
}
