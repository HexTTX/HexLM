/******************************************************************************
 *  File: internal/services/subscription_service_test.go
 *  Description: Unit tests for subscription_service module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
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

func TestComputeValidityDaysAndExpiryDate(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)
	from := time.Date(2024, 2, 29, 9, 0, 0, 0, loc)

	require.Equal(t, 10, ComputeValidityDays(10, ValidityDay, &from))
	require.Equal(t, 14, ComputeValidityDays(2, ValidityWeek, &from))
	require.Equal(t, 29, ComputeValidityDays(1, ValidityMonth, &from))
	require.Equal(t, 366, ComputeValidityDays(1, ValidityYear, &from))
	require.Equal(t, 0, ComputeValidityDays(5, ValidityUnit("unknown"), &from))
	require.Equal(t, 0, ComputeValidityDays(-1, ValidityDay, &from))

	require.Equal(t, from.AddDate(0, 0, 10), ComputeExpiryDate(10, ValidityDay, &from))
	require.Equal(t, from.AddDate(0, 0, 14), ComputeExpiryDate(2, ValidityWeek, &from))
	require.Equal(t, from.AddDate(0, 1, 0), ComputeExpiryDate(1, ValidityMonth, &from))
	require.Equal(t, from.AddDate(1, 0, 0), ComputeExpiryDate(1, ValidityYear, &from))
	require.Equal(t, time.Time{}, ComputeExpiryDate(5, ValidityUnit("unknown"), &from))
	require.Equal(t, time.Time{}, ComputeExpiryDate(-1, ValidityDay, &from))
}

func TestComputeValidityDaysUsesCalendarDaysAcrossDST(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)
	from := time.Date(2024, 3, 9, 9, 0, 0, 0, loc)

	require.Equal(t, 31, ComputeValidityDays(1, ValidityMonth, &from))
	require.Equal(t, from.AddDate(0, 1, 0), ComputeExpiryDate(1, ValidityMonth, &from))
}

func TestRemainingDaysUsesCalendarBoundaryAcrossDST(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)
	now := time.Date(2024, 3, 9, 23, 30, 0, 0, loc)
	expiry := time.Date(2024, 3, 10, 0, 15, 0, 0, loc)

	require.Equal(t, 1, remainingDaysAt(expiry, now))
}

func TestValidityLabelsAndUnitParsing(t *testing.T) {
	require.Equal(t, "1 Day", FormatValidityLabel(1, ValidityDay, "en"))
	require.Equal(t, "2 Days", FormatValidityLabel(2, ValidityDay, "en"))
	require.Equal(t, "3周", FormatValidityLabel(3, ValidityWeek, "zh"))
	require.Equal(t, "4", FormatValidityLabel(4, ValidityUnit("unknown"), "zh"))

	require.Equal(t, "Valid for 1 Month", FormatValidityFull(1, ValidityMonth, "en"))
	require.Equal(t, "有效期 1月", FormatValidityFull(1, ValidityMonth, "zh"))

	require.Equal(t, ValidityDay, ParseValidityUnit("days"))
	require.Equal(t, ValidityWeek, ParseValidityUnit("w"))
	require.Equal(t, ValidityMonth, ParseValidityUnit("months"))
	require.Equal(t, ValidityYear, ParseValidityUnit("y"))
	require.Equal(t, ValidityUnit(""), ParseValidityUnit("unexpected"))

	require.True(t, IsValidityUnit("day"))
	require.True(t, IsValidityUnit("weeks"))
	require.True(t, IsValidityUnit("m"))
	require.True(t, IsValidityUnit("years"))
	require.False(t, IsValidityUnit("unexpected"))
}

func TestRemainingTimeAndExpirationHelpers(t *testing.T) {
	require.Equal(t, 0, RemainingDays(time.Now().Add(-time.Minute)))
	require.GreaterOrEqual(t, RemainingDays(time.Now().Add(48*time.Hour)), 1)
	require.Equal(t, "Expired", RemainingTimeFormat(time.Now().Add(-time.Minute), "en"))
	require.Equal(t, "已过期", RemainingTimeFormat(time.Now().Add(-time.Minute), "zh"))

	require.Contains(t, RemainingTimeFormat(time.Now().Add(49*time.Hour), "en"), "days")
	require.Contains(t, RemainingTimeFormat(time.Now().Add(2*time.Hour), "zh"), "小时")
	require.Contains(t, RemainingTimeFormat(time.Now().Add(20*time.Minute), "en"), "minutes")

	require.True(t, IsExpired(time.Now().Add(-time.Second)))
	require.False(t, IsExpired(time.Now().Add(time.Second)))
	require.True(t, WillExpireSoon(time.Now().Add(3*24*time.Hour), 7))
	require.True(t, WillExpireSoon(time.Now().Add(3*24*time.Hour), 0))
	require.False(t, WillExpireSoon(time.Now().Add(10*24*time.Hour), 7))
	require.False(t, WillExpireSoon(time.Now().Add(-time.Hour), 7))
}

func TestExtendExpirySubscriptionStatusAndPlan(t *testing.T) {
	future := time.Now().Add(48 * time.Hour).Truncate(time.Second)
	extendedFromFuture := ExtendExpiry(&future, 1, ValidityWeek)
	require.Equal(t, future.AddDate(0, 0, 7), extendedFromFuture)

	past := time.Now().Add(-48 * time.Hour)
	extendedFromNow := ExtendExpiry(&past, 1, ValidityDay)
	require.WithinDuration(t, time.Now().AddDate(0, 0, 1), extendedFromNow, 2*time.Second)

	status := GetSubscriptionStatus(time.Now().Add(48*time.Hour), "zh")
	require.True(t, status.IsValid)
	require.False(t, status.IsExpired)
	require.True(t, status.IsExpiringSoon)
	require.GreaterOrEqual(t, status.RemainingDays, 1)
	require.Contains(t, status.RemainingText, "天")

	expiredStatus := GetSubscriptionStatus(time.Now().Add(-time.Hour), "en")
	require.False(t, expiredStatus.IsValid)
	require.True(t, expiredStatus.IsExpired)
	require.Equal(t, 0, expiredStatus.RemainingDays)
	require.Equal(t, "Expired", expiredStatus.RemainingText)

	plan := SubscriptionPlan{
		Validity: SubscriptionValidity{Value: 2, Unit: ValidityWeek},
	}
	from := time.Date(2026, 5, 22, 0, 0, 0, 0, time.UTC)
	require.Equal(t, 14, plan.GetValidityDays())
	require.Equal(t, from.AddDate(0, 0, 14), plan.GetExpiryDate(from))
	require.Equal(t, "2 Weeks", plan.GetValidityLabel("en"))
}
