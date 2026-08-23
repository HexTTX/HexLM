/******************************************************************************
 *  File: internal/services/production_runtime_validation_test.go
 *  Description: Unit tests for production_runtime_validation module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-08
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

	"hexlm/database/core"

	"github.com/stretchr/testify/require"
)

func TestProductionRuntimeValidationSQLiteCapacityGuardrailMatrix(t *testing.T) {
	thresholds := SQLiteCapacityThresholds{
		OnlineSessionsWarning:             800,
		DueSettlementsWarning:             500,
		MemoryCacheUsageWarningPercentage: 80,
	}

	cases := []struct {
		name      string
		snapshot  SQLiteCapacitySnapshot
		wantCodes []string
	}{
		{
			name: "below-thresholds",
			snapshot: SQLiteCapacitySnapshot{
				DatabaseType:     "sqlite",
				OnlineSessions:   799,
				DueSettlements:   499,
				MemoryCacheStats: core.MemoryCachePressureStats{Enabled: true, UsagePercent: 79.9},
			},
			wantCodes: nil,
		},
		{
			name: "at-thresholds",
			snapshot: SQLiteCapacitySnapshot{
				DatabaseType:     "sqlite",
				OnlineSessions:   800,
				DueSettlements:   500,
				MemoryCacheStats: core.MemoryCachePressureStats{Enabled: true, UsagePercent: 80},
			},
			wantCodes: []string{"online_sessions", "due_settlements", "memory_cache_usage"},
		},
		{
			name: "server-database-skips-sqlite-guardrails",
			snapshot: SQLiteCapacitySnapshot{
				DatabaseType:     "mysql",
				OnlineSessions:   800,
				DueSettlements:   500,
				MemoryCacheStats: core.MemoryCachePressureStats{Enabled: true, UsagePercent: 80},
			},
			wantCodes: nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			warnings := EvaluateSQLiteCapacityWarnings(tc.snapshot, thresholds)

			require.ElementsMatch(t, tc.wantCodes, sqliteCapacityWarningCodes(warnings))
		})
	}
}

func BenchmarkSQLiteCapacityWarningEvaluation(b *testing.B) {
	thresholds := DefaultSQLiteCapacityThresholds()
	snapshot := SQLiteCapacitySnapshot{
		DatabaseType:     "sqlite",
		OnlineSessions:   thresholds.OnlineSessionsWarning,
		DueSettlements:   thresholds.DueSettlementsWarning,
		MemoryCacheStats: core.MemoryCachePressureStats{Enabled: true, UsagePercent: thresholds.MemoryCacheUsageWarningPercentage},
	}

	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = EvaluateSQLiteCapacityWarnings(snapshot, thresholds)
	}
}
