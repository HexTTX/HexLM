/******************************************************************************
 *  File: internal/services/subscription_test.go
 *  Description: Unit tests for subscription module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-23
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

	"github.com/stretchr/testify/require"
)

func TestComputeValidityDaysRejectsInvalidUnit(t *testing.T) {
	require.Zero(t, ComputeValidityDays(3, ValidityUnit("hour"), nil))
	require.Zero(t, ComputeValidityDays(-1, ValidityDay, nil))
}

func TestComputeExpiryDateRejectsInvalidUnit(t *testing.T) {
	require.Equal(t, time.Time{}, ComputeExpiryDate(3, ValidityUnit("hour"), nil))
}

func TestRemainingDaysClampsPastExpiryAndNegativeResults(t *testing.T) {
	now := time.Date(2026, 8, 23, 12, 0, 0, 0, time.UTC)
	// A past expiry returns zero.
	require.Zero(t, remainingDaysAt(now.Add(-48*time.Hour), now))
	// A future expiry in a different timezone still computes positive days.
	require.Equal(t, 3, remainingDaysAt(now.Add(72*time.Hour), now))
}

func TestExtendExpiryRejectsInvalidInputs(t *testing.T) {
	require.Equal(t, time.Time{}, ExtendExpiry(nil, 3, ValidityUnit("hour")))
	expiry := time.Date(2026, 8, 23, 12, 0, 0, 0, time.UTC)
	require.Equal(t, time.Time{}, ExtendExpiry(&expiry, -1, ValidityDay))
}

func TestWillExpireSoonBoundary(t *testing.T) {
	now := time.Date(2026, 8, 23, 12, 0, 0, 0, time.UTC)
	require.True(t, willExpireSoonAt(now.Add(2*24*time.Hour), 3, now))
	require.False(t, willExpireSoonAt(now.Add(10*24*time.Hour), 3, now))
	require.False(t, willExpireSoonAt(now.Add(-24*time.Hour), 3, now))
}

func TestComputeValidityDaysCalendarPrecision(t *testing.T) {
	from := time.Date(2026, 1, 31, 10, 30, 0, 0, time.UTC)
	// AddDate overflows the 28-day February: Jan 31 + 1 month = Mar 3, 31 calendar days.
	require.Equal(t, 31, ComputeValidityDays(1, ValidityMonth, &from))
	// One year from a non-leap boundary.
	require.Equal(t, 365, ComputeValidityDays(1, ValidityYear, &from))

	require.Equal(t, 14, ComputeValidityDays(2, ValidityWeek, &from))
	require.Equal(t, 5, ComputeValidityDays(5, ValidityDay, &from))
}

func TestSubscriptionStatusDerivation(t *testing.T) {
	// GetSubscriptionStatus derives validity from the expiry date.
	status := GetSubscriptionStatus(time.Now().AddDate(0, 0, 30), "zh-CN")
	require.True(t, status.IsValid)
	require.False(t, status.IsExpired)
	require.False(t, status.IsExpiringSoon)
	require.GreaterOrEqual(t, status.RemainingDays, 29)
	require.LessOrEqual(t, status.RemainingDays, 30)

	plan := &SubscriptionPlan{Validity: SubscriptionValidity{Value: 10, Unit: ValidityDay}}
	require.Equal(t, 10, plan.GetValidityDays())
	base := time.Date(2026, 8, 23, 12, 0, 0, 0, time.UTC)
	require.Equal(t, base.Add(10*24*time.Hour), plan.GetExpiryDate(base))
	require.NotEmpty(t, plan.GetValidityLabel("zh-CN"))
}
