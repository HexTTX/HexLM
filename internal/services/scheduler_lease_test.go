/******************************************************************************
 *  File: internal/services/scheduler_lease_test.go
 *  Description: Unit tests for scheduler_lease module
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
	"sync"
	"testing"
	"time"

	"hexlm/internal/kit"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

type recordingSchedulerLeaseClient struct {
	renewed  chan struct{}
	released chan struct{}
}

type failingRenewSchedulerLeaseClient struct {
	released chan struct{}
}

func (c *failingRenewSchedulerLeaseClient) Acquire(string, string, time.Time, time.Duration) (bool, error) {
	return true, nil
}

func (c *failingRenewSchedulerLeaseClient) Renew(string, string, time.Time, time.Duration) error {
	return gorm.ErrRecordNotFound
}

func (c *failingRenewSchedulerLeaseClient) Release(string, string) error {
	close(c.released)
	return nil
}

func (c *recordingSchedulerLeaseClient) Acquire(string, string, time.Time, time.Duration) (bool, error) {
	return true, nil
}

func (c *recordingSchedulerLeaseClient) Renew(string, string, time.Time, time.Duration) error {
	select {
	case c.renewed <- struct{}{}:
	default:
	}
	return nil
}

func (c *recordingSchedulerLeaseClient) Release(string, string) error {
	close(c.released)
	return nil
}

func TestSchedulerLeaseAllowsOnlyOneOwnerAndReclaimsExpiredLease(t *testing.T) {
	db := setupSystemWebhookServiceTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.SchedulerLease{}))
	service := NewSchedulerLeaseService(db)
	now := time.Date(2026, 7, 26, 20, 0, 0, 0, time.UTC)

	first, err := service.Acquire("channel_health", "instance-a", now, time.Minute)
	require.NoError(t, err)
	require.True(t, first)

	second, err := service.Acquire("channel_health", "instance-b", now, time.Minute)
	require.NoError(t, err)
	require.False(t, second)

	reclaimed, err := service.Acquire("channel_health", "instance-b", now.Add(time.Minute), time.Minute)
	require.NoError(t, err)
	require.True(t, reclaimed)

	require.NoError(t, service.Release("channel_health", "instance-b"))
	releasedOwner, err := service.Acquire("channel_health", "instance-a", now.Add(time.Minute), time.Minute)
	require.NoError(t, err)
	require.True(t, releasedOwner)
}

func TestSchedulerLeaseReclaimsLegacyNullableExpiryExactlyOnce(t *testing.T) {
	db := setupSystemWebhookServiceTestDB(t)
	require.NoError(t, db.Exec(`CREATE TABLE scheduler_leases (
		task_name TEXT PRIMARY KEY,
		owner_id TEXT NOT NULL,
		expires_at DATETIME,
		updated_at DATETIME NOT NULL
	)`).Error)

	now := time.Date(2026, 8, 25, 12, 0, 0, 0, time.UTC)
	require.NoError(t, db.Exec(
		"INSERT INTO scheduler_leases (task_name, owner_id, expires_at, updated_at) VALUES (?, ?, NULL, ?)",
		"channel_health", "legacy-instance", now.Add(-time.Hour),
	).Error)

	service := NewSchedulerLeaseService(db)
	claimed, err := service.Acquire("channel_health", "instance-a", now, time.Minute)
	require.NoError(t, err)
	require.True(t, claimed)

	claimedByOther, err := service.Acquire("channel_health", "instance-b", now, time.Minute)
	require.NoError(t, err)
	require.False(t, claimedByOther)

	var lease models.SchedulerLease
	require.NoError(t, db.First(&lease, "task_name = ?", "channel_health").Error)
	require.Equal(t, "instance-a", lease.OwnerID)
	require.Equal(t, now.Add(time.Minute), lease.ExpiresAt)
}

func TestSchedulerLeaseConcurrentOwnersReclaimLegacyNullableExpiryOnlyOnce(t *testing.T) {
	db := setupSystemWebhookServiceTestDB(t)
	require.NoError(t, db.Exec(`CREATE TABLE scheduler_leases (
		task_name TEXT PRIMARY KEY,
		owner_id TEXT NOT NULL,
		expires_at DATETIME,
		updated_at DATETIME NOT NULL
	)`).Error)

	now := time.Date(2026, 8, 25, 12, 0, 0, 0, time.UTC)
	require.NoError(t, db.Exec(
		"INSERT INTO scheduler_leases (task_name, owner_id, expires_at, updated_at) VALUES (?, ?, NULL, ?)",
		"reconciliation", "legacy-instance", now.Add(-time.Hour),
	).Error)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)

	owners := []string{"instance-a", "instance-b", "instance-c", "instance-d"}
	start := make(chan struct{})
	results := make(chan bool, len(owners))
	errs := make(chan error, len(owners))
	service := NewSchedulerLeaseService(db)
	var workers sync.WaitGroup
	for _, ownerID := range owners {
		workers.Add(1)
		go func(ownerID string) {
			defer workers.Done()
			<-start
			acquired, err := service.Acquire("reconciliation", ownerID, now, time.Minute)
			if err != nil {
				errs <- err
				return
			}
			results <- acquired
		}(ownerID)
	}

	close(start)
	workers.Wait()
	close(results)
	close(errs)
	require.Empty(t, errs)

	claims := 0
	for acquired := range results {
		if acquired {
			claims++
		}
	}
	require.Equal(t, 1, claims)
}

func TestSchedulerLeaseRenewKeepsActiveOwnerAfterOriginalTTL(t *testing.T) {
	db := setupSystemWebhookServiceTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.SchedulerLease{}))
	service := NewSchedulerLeaseService(db)
	now := time.Date(2026, 7, 27, 0, 0, 0, 0, time.UTC)

	acquired, err := service.Acquire("channel_health", "instance-a", now, time.Minute)
	require.NoError(t, err)
	require.True(t, acquired)
	require.NoError(t, service.Renew("channel_health", "instance-a", now.Add(30*time.Second), time.Minute))

	reclaimed, err := service.Acquire("channel_health", "instance-b", now.Add(80*time.Second), time.Minute)
	require.NoError(t, err)
	require.False(t, reclaimed)
}

func TestSchedulerLeaseRenewDoesNotReviveAnExpiredLease(t *testing.T) {
	db := setupSystemWebhookServiceTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.SchedulerLease{}))
	service := NewSchedulerLeaseService(db)
	now := time.Date(2026, 7, 27, 0, 0, 0, 0, time.UTC)

	acquired, err := service.Acquire("channel_health", "instance-a", now, time.Minute)
	require.NoError(t, err)
	require.True(t, acquired)
	require.ErrorIs(t, service.Renew("channel_health", "instance-a", now.Add(time.Minute), time.Minute), gorm.ErrRecordNotFound)
}

func TestRunAsSchedulerLeaseOwnerSkipsExternalWorkOwnedByAnotherInstance(t *testing.T) {
	db := setupSystemWebhookServiceTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.SchedulerLease{}))
	service := NewSchedulerLeaseService(db)
	now := time.Now()
	acquired, err := service.Acquire("reconciliation", "other-instance", now, time.Minute)
	require.NoError(t, err)
	require.True(t, acquired)

	runs := 0
	require.False(t, runAsSchedulerLeaseOwner(db, "reconciliation", func() { runs++ }))
	require.Zero(t, runs)
}

func TestRunAsSchedulerLeaseOwnerRenewsBeforeReleasing(t *testing.T) {
	client := &recordingSchedulerLeaseClient{
		renewed:  make(chan struct{}, 1),
		released: make(chan struct{}),
	}
	started := make(chan struct{})
	finish := make(chan struct{})
	done := make(chan bool, 1)

	go func() {
		done <- runAsSchedulerLeaseOwnerWith(client, "channel_health", "instance-a", time.Minute, time.Millisecond, time.Now, func() {
			close(started)
			<-finish
		})
	}()

	<-started
	select {
	case <-client.renewed:
	case <-time.After(time.Second):
		t.Fatal("scheduler lease was not renewed while work was active")
	}
	select {
	case <-client.released:
		t.Fatal("scheduler lease released before work completed")
	default:
	}

	close(finish)
	require.True(t, <-done)
	select {
	case <-client.released:
	case <-time.After(time.Second):
		t.Fatal("scheduler lease was not released after work completed")
	}
}

func TestRunAsSchedulerLeaseOwnerReportsRenewalLoss(t *testing.T) {
	client := &failingRenewSchedulerLeaseClient{released: make(chan struct{})}
	started := make(chan struct{})
	finish := make(chan struct{})
	done := make(chan bool, 1)

	go func() {
		done <- runAsSchedulerLeaseOwnerWith(client, "channel_health", "instance-a", time.Minute, time.Millisecond, time.Now, func() {
			close(started)
			<-finish
		})
	}()

	<-started
	time.Sleep(5 * time.Millisecond)
	close(finish)
	require.False(t, <-done)
	select {
	case <-client.released:
	case <-time.After(time.Second):
		t.Fatal("scheduler lease was not released after renewal loss")
	}
}

func TestRunAsSchedulerLeaseOwnerRejectsNonPositiveTTL(t *testing.T) {
	client := &recordingSchedulerLeaseClient{
		renewed:  make(chan struct{}, 1),
		released: make(chan struct{}),
	}
	runs := 0

	require.False(t, runAsSchedulerLeaseOwnerWith(client, "channel_health", "instance-a", 0, 0, time.Now, func() {
		runs++
	}))
	require.Zero(t, runs)
	select {
	case <-client.released:
		t.Fatal("scheduler lease was released despite an invalid TTL")
	default:
	}
}

func TestValidateSchedulerLeaseSettingsDefaultsRenewalInterval(t *testing.T) {
	client := &recordingSchedulerLeaseClient{
		renewed:  make(chan struct{}, 1),
		released: make(chan struct{}),
	}

	// ttl 为正但续签间隔非正时回退到 ttl/3。
	interval, ok := validateSchedulerLeaseSettings(client, "channel_health", 9*time.Minute, 0)
	require.True(t, ok)
	require.Equal(t, 3*time.Minute, interval)

	// 续签间隔回退后仍非正时拒绝。
	_, ok = validateSchedulerLeaseSettings(client, "channel_health", time.Nanosecond, 0)
	require.False(t, ok)

	// 显式合法的续签间隔保持不变。
	interval, ok = validateSchedulerLeaseSettings(client, "channel_health", time.Minute, 15*time.Second)
	require.True(t, ok)
	require.Equal(t, 15*time.Second, interval)
}

type acquiringFailingSchedulerLeaseClient struct{ released chan struct{} }

func (c *acquiringFailingSchedulerLeaseClient) Acquire(string, string, time.Time, time.Duration) (bool, error) {
	return false, gorm.ErrRecordNotFound
}

func (c *acquiringFailingSchedulerLeaseClient) Renew(string, string, time.Time, time.Duration) error {
	return nil
}

func (c *acquiringFailingSchedulerLeaseClient) Release(string, string) error {
	close(c.released)
	return nil
}

func TestRunAsSchedulerLeaseOwnerSkipsOnAcquireError(t *testing.T) {
	client := &acquiringFailingSchedulerLeaseClient{released: make(chan struct{})}
	runs := 0

	require.False(t, runAsSchedulerLeaseOwnerWith(client, "channel_health", "instance-a", time.Minute, time.Second, time.Now, func() {
		runs++
	}))
	require.Zero(t, runs)
	select {
	case <-client.released:
		t.Fatal("scheduler lease was released despite an acquire failure")
	default:
	}
}

type releasingFailingSchedulerLeaseClient struct {
	renewed  chan struct{}
	released chan struct{}
}

func (c *releasingFailingSchedulerLeaseClient) Acquire(string, string, time.Time, time.Duration) (bool, error) {
	return true, nil
}

func (c *releasingFailingSchedulerLeaseClient) Renew(string, string, time.Time, time.Duration) error {
	select {
	case c.renewed <- struct{}{}:
	default:
	}
	return nil
}

func (c *releasingFailingSchedulerLeaseClient) Release(string, string) error {
	close(c.released)
	return gorm.ErrRecordNotFound
}

func TestRunAsSchedulerLeaseOwnerToleratesReleaseFailure(t *testing.T) {
	previousLogger := kit.SugaredLogger
	kit.SugaredLogger = zap.NewNop().Sugar()
	t.Cleanup(func() { kit.SugaredLogger = previousLogger })

	client := &releasingFailingSchedulerLeaseClient{
		renewed:  make(chan struct{}, 1),
		released: make(chan struct{}),
	}

	require.True(t, runAsSchedulerLeaseOwnerWith(client, "channel_health", "instance-a", time.Minute, time.Second, time.Now, func() {}))
	select {
	case <-client.released:
	case <-time.After(time.Second):
		t.Fatal("scheduler lease was not released")
	}
}

func TestRunAsSchedulerLeaseOwnerContextCancelsTaskOnRenewFailure(t *testing.T) {
	previousLogger := kit.SugaredLogger
	kit.SugaredLogger = zap.NewNop().Sugar()
	t.Cleanup(func() { kit.SugaredLogger = previousLogger })

	client := &failingRenewSchedulerLeaseClient{released: make(chan struct{})}
	cancelled := false
	ok := runAsSchedulerLeaseOwnerContextWith(client, "webhook_events", "instance-a", 100*time.Millisecond, 10*time.Millisecond, time.Now, func(ctx context.Context) {
		select {
		case <-ctx.Done():
			cancelled = true
		case <-time.After(time.Second):
			t.Fatal("lease context was not cancelled after renewal failure")
		}
	})
	require.False(t, ok)
	require.True(t, cancelled)
}
