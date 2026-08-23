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
	"testing"
	"time"

	"hexlm/internal/kit"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"hexlm/database/models"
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
