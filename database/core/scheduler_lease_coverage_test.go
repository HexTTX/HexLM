/******************************************************************************
 *  File: database/core/scheduler_lease_coverage_test.go
 *  Description: Supplementary coverage tests for scheduler_lease
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-26
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package core

import (
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupSchedulerLeaseCoreTest(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.SchedulerLease{}))
	t.Cleanup(func() {
		sqlDB, err := db.DB()
		if err == nil {
			require.NoError(t, sqlDB.Close())
		}
	})
	return db
}

func TestSchedulerLeaseCoreClaimsRenewsAndReleases(t *testing.T) {
	db := setupSchedulerLeaseCoreTest(t)
	now := time.Date(2026, 8, 26, 11, 0, 0, 0, time.UTC)

	claimed, err := AcquireSchedulerLease(db, "reconciliation", "instance-a", now, time.Minute)
	require.NoError(t, err)
	require.True(t, claimed)

	claimed, err = AcquireSchedulerLease(db, "reconciliation", "instance-b", now, time.Minute)
	require.NoError(t, err)
	require.False(t, claimed)

	claimed, err = AcquireSchedulerLease(db, "reconciliation", "instance-b", now.Add(time.Minute), time.Minute)
	require.NoError(t, err)
	require.True(t, claimed)

	require.NoError(t, RenewSchedulerLease(db, "reconciliation", "instance-b", now.Add(90*time.Second), time.Minute))
	require.ErrorIs(t, RenewSchedulerLease(db, "reconciliation", "instance-a", now.Add(90*time.Second), time.Minute), gorm.ErrRecordNotFound)
	require.NoError(t, ReleaseSchedulerLease(db, "reconciliation", "instance-b"))

	claimed, err = AcquireSchedulerLease(db, "reconciliation", "instance-a", now.Add(90*time.Second), time.Minute)
	require.NoError(t, err)
	require.True(t, claimed)
}

func TestSchedulerLeaseCoreReportsDatabaseFailures(t *testing.T) {
	db := setupSchedulerLeaseCoreTest(t)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	_, err = AcquireSchedulerLease(db, "closed", "instance", time.Now(), time.Minute)
	require.Error(t, err)
	require.Error(t, RenewSchedulerLease(db, "closed", "instance", time.Now(), time.Minute))
	require.Error(t, ReleaseSchedulerLease(db, "closed", "instance"))
}

func TestSchedulerLeaseOwnerIDHonorsInstanceOverride(t *testing.T) {
	t.Setenv("HEXLM_INSTANCE_ID", "configured-instance")
	require.Equal(t, "configured-instance", SchedulerLeaseOwnerID())
	t.Setenv("HEXLM_INSTANCE_ID", "")
	require.NotEmpty(t, SchedulerLeaseOwnerID())
}
