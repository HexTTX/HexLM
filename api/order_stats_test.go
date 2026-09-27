/******************************************************************************
 *  File: api/order_stats_test.go
 *  Description: Unit tests for order_stats
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-24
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

	"hexlm/internal/biztime"

	"github.com/stretchr/testify/require"
)

func TestOrderStatsDayStartUsesBusinessMidnight(t *testing.T) {
	now := time.Date(2026, 8, 24, 0, 30, 0, 0, biztime.GetBizLocation())

	require.Equal(t, time.Date(2026, 8, 23, 16, 0, 0, 0, time.UTC), orderStatsDayStart(now))
}
