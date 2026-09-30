package services

import (
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/biztime"

	"github.com/stretchr/testify/require"
)

func bizDate(year int, month time.Month, day, hour int) time.Time {
	return time.Date(year, month, day, hour, 0, 0, 0, biztime.GetBizLocation())
}

func TestFreeSwitchPeriodsFollowNaturalBoundaries(t *testing.T) {
	app := &models.App{FreeRebindQuota: 2, RebindResetCount: 1, RebindResetUnit: "month"}
	start := bizDate(2026, 10, 1, 0)
	used := &models.Entitlement{RebindFreeUsed: 2, RebindPeriodStart: &start}

	free := FreeSwitchesAt(app, used, 1, bizDate(2026, 10, 20, 9))
	require.Equal(t, 3, free.Quota, "the edition adds to the line's quota")
	require.Equal(t, 2, free.Used)
	require.Equal(t, 1, free.Left())
	require.True(t, free.PeriodStart.Equal(start))

	free = FreeSwitchesAt(app, used, 0, bizDate(2026, 11, 2, 9))
	require.Zero(t, free.Used, "codes left lapse and the count starts over")
	require.True(t, free.PeriodStart.Equal(bizDate(2026, 11, 1, 0)))

	app.RebindResetCount = 2
	free = FreeSwitchesAt(app, used, 0, bizDate(2026, 11, 20, 9))
	require.Equal(t, 2, free.Used, "a two-month period runs on")
	require.Zero(t, free.Left())

	app.RebindResetCount, app.RebindResetUnit = 1, "quarter"
	require.True(t, FreeSwitchesAt(app, &models.Entitlement{}, 0, bizDate(2026, 11, 20, 9)).PeriodStart.Equal(bizDate(2026, 10, 1, 0)))
	app.RebindResetUnit = "year"
	require.True(t, FreeSwitchesAt(app, &models.Entitlement{}, 0, bizDate(2026, 11, 20, 9)).PeriodStart.Equal(bizDate(2026, 1, 1, 0)))
}

func TestTheSwitchIntervalCountsFromTheLastFreeSwitch(t *testing.T) {
	last := bizDate(2026, 10, 3, 10)
	entitlement := &models.Entitlement{RebindLastAt: &last}
	for _, tc := range []struct {
		unit  string
		count int
		next  time.Time
	}{
		{"day", 10, bizDate(2026, 10, 13, 10)},
		{"week", 1, bizDate(2026, 10, 10, 10)},
		{"month", 1, bizDate(2026, 11, 3, 10)},
	} {
		app := &models.App{FreeRebindQuota: 1, RebindResetCount: 1, RebindResetUnit: "year", DeviceSwitchCount: tc.count, DeviceSwitchUnit: tc.unit}
		free := FreeSwitchesAt(app, entitlement, 0, last.Add(time.Hour))
		require.True(t, free.NextAt.Equal(tc.next), "%s: %s", tc.unit, free.NextAt)
		require.True(t, FreeSwitchesAt(app, entitlement, 0, tc.next).NextAt.IsZero(), "%s: free again at the mark", tc.unit)
	}
	app := &models.App{FreeRebindQuota: 1, RebindResetCount: 1, RebindResetUnit: "month", DeviceSwitchCount: 0, DeviceSwitchUnit: "day"}
	require.True(t, FreeSwitchesAt(app, entitlement, 0, last.Add(time.Minute)).NextAt.IsZero(), "0 means no interval")
}
