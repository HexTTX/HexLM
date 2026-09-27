/******************************************************************************
 *  File: api/date_filters_test.go
 *  Description: Unit tests for date_filters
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

package api

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestParseAPIQueryDateRangeUsesExclusiveNextMidnight(t *testing.T) {
	start, end, err := parseAPIQueryDateRange("2026-05-10", "2026-05-11")
	require.NoError(t, err)
	require.Equal(t, time.Date(2026, 5, 10, 0, 0, 0, 0, time.UTC), *start)
	require.Equal(t, time.Date(2026, 5, 12, 0, 0, 0, 0, time.UTC), *end)
}

func TestParseAPIQueryDateRangeRejectsMalformedAndReversedValues(t *testing.T) {
	for _, test := range []struct {
		name, startDate, endDate, message string
	}{
		{name: "malformed start", startDate: "2026-13-01", message: "start_date 格式无效"},
		{name: "malformed end", endDate: "2026-02-31", message: "end_date 格式无效"},
		{name: "reversed", startDate: "2026-05-12", endDate: "2026-05-11", message: "日期范围无效"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, _, err := parseAPIQueryDateRange(test.startDate, test.endDate)
			require.EqualError(t, err, test.message)
		})
	}
}
