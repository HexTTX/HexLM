/******************************************************************************
 *  File: internal/biztime/biztime_test.go
 *  Description: Unit tests for biztime module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-22
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package biztime

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestToBizTimePreservesHistoricalShanghaiRules(t *testing.T) {
	// Shanghai observed daylight saving time during this historical period.
	instant := time.Date(1987, 6, 1, 0, 0, 0, 0, time.UTC)

	converted := ToBizTime(instant)

	require.Equal(t, "Asia/Shanghai", converted.Location().String())
	require.Equal(t, 9, converted.Hour())
}
