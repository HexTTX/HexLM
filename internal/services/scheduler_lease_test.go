package services

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"hexlm/database/models"
)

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
