/******************************************************************************
 *  File: internal/services/hot_path_bench_test.go
 *  Description: Unit tests for hot_path_bench module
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
	"fmt"
	"testing"
	"time"
)

func BenchmarkUsageSettlementCursorBatching(b *testing.B) {
	cursorBase := time.Date(2026, 5, 6, 10, 0, 0, 0, time.UTC)
	updates := make([]settlementCursorUpdate, 256)
	for i := range updates {
		group := i % 4
		cursor := cursorBase.Add(time.Duration(group) * time.Minute)
		elapsed := group + 1
		updates[i] = settlementCursorUpdate{
			SessionID:    fmt.Sprintf("bench-settlement-session-%03d", i),
			Cursor:       cursor,
			SettledUntil: cursor.Add(time.Duration(elapsed) * time.Minute),
			Elapsed:      elapsed,
		}
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		batches := groupSettlementCursorUpdates(updates)
		if len(batches) != 4 {
			b.Fatalf("expected 4 batches, got %d", len(batches))
		}
	}
}
