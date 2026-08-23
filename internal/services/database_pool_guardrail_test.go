/******************************************************************************
 *  File: internal/services/database_pool_guardrail_test.go
 *  Description: Unit tests for database_pool_guardrail module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-27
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
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"hexlm/database/core"
	"hexlm/internal/kit/alert"
)

type databasePoolAlertCapture struct {
	mu       sync.Mutex
	payloads []alert.Payload
}

func (c *databasePoolAlertCapture) Send(payload alert.Payload) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.payloads = append(c.payloads, payload)
	return nil
}

func (c *databasePoolAlertCapture) first() alert.Payload {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.payloads[0]
}

func (c *databasePoolAlertCapture) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.payloads)
}

func TestDatabasePoolGuardrailWarnsAtUsageThreshold(t *testing.T) {
	guardrail := NewDatabasePoolGuardrail()
	warnings := guardrail.Evaluate(DatabasePoolSnapshot{
		DatabaseType:       "postgres",
		MaxOpenConnections: 10,
		InUseConnections:   8,
	})

	require.Equal(t, []string{"in_use_ratio"}, databasePoolWarningCodes(warnings))
	require.Equal(t, "80%", warnings[0].Threshold)
	require.Equal(t, "80%", warnings[0].Current)
}

func TestDatabasePoolGuardrailRequiresTwoConsecutiveWaitGrowthSamples(t *testing.T) {
	guardrail := NewDatabasePoolGuardrail()
	base := DatabasePoolSnapshot{DatabaseType: "mysql", MaxOpenConnections: 10, InUseConnections: 1}

	require.Empty(t, guardrail.Evaluate(base))
	require.Empty(t, guardrail.Evaluate(DatabasePoolSnapshot{DatabaseType: "mysql", MaxOpenConnections: 10, InUseConnections: 1, WaitCount: 1, WaitDurationMS: 1}))
	require.Equal(t, []string{"wait_growth"}, databasePoolWarningCodes(guardrail.Evaluate(DatabasePoolSnapshot{DatabaseType: "mysql", MaxOpenConnections: 10, InUseConnections: 1, WaitCount: 2, WaitDurationMS: 2})))

	require.Empty(t, guardrail.Evaluate(DatabasePoolSnapshot{DatabaseType: "mysql", MaxOpenConnections: 10, InUseConnections: 1, WaitCount: 2, WaitDurationMS: 2}))
	require.Empty(t, guardrail.Evaluate(DatabasePoolSnapshot{DatabaseType: "mysql", MaxOpenConnections: 10, InUseConnections: 1, WaitCount: 4, WaitDurationMS: 4}))
	require.Equal(t, []string{"wait_growth"}, databasePoolWarningCodes(guardrail.Evaluate(DatabasePoolSnapshot{DatabaseType: "mysql", MaxOpenConnections: 10, InUseConnections: 1, WaitCount: 5, WaitDurationMS: 5})))
}

func TestDatabasePoolGuardrailSkipsSQLiteAndUnlimitedPools(t *testing.T) {
	guardrail := NewDatabasePoolGuardrail()
	require.Empty(t, guardrail.Evaluate(DatabasePoolSnapshot{DatabaseType: "sqlite", MaxOpenConnections: 10, InUseConnections: 10, WaitCount: 3, WaitDurationMS: 3}))
	require.Empty(t, guardrail.Evaluate(DatabasePoolSnapshot{DatabaseType: "mysql", MaxOpenConnections: 0, InUseConnections: 10}))
}

func TestBuildDatabasePoolSnapshotUsesRuntimePoolCounters(t *testing.T) {
	snapshot := BuildDatabasePoolSnapshot(core.DatabaseRuntimeStats{
		MaxOpenConnections: 25,
		InUseConnections:   20,
		WaitCount:          7,
		WaitDurationMS:     42,
	}, "postgres", time.Date(2026, 7, 27, 1, 0, 0, 0, time.UTC))

	require.Equal(t, "postgres", snapshot.DatabaseType)
	require.Equal(t, 25, snapshot.MaxOpenConnections)
	require.Equal(t, 20, snapshot.InUseConnections)
	require.Equal(t, int64(7), snapshot.WaitCount)
	require.Equal(t, int64(42), snapshot.WaitDurationMS)
	require.Equal(t, time.Date(2026, 7, 27, 1, 0, 0, 0, time.UTC), snapshot.CapturedAt)
}

func TestEmitDatabasePoolAlertsSendsRuntimeWarning(t *testing.T) {
	alert.ResetForTest()
	capture := &databasePoolAlertCapture{}
	restoreSender := alert.SetSenderForTest(capture)
	t.Cleanup(func() {
		restoreSender()
		alert.ResetForTest()
	})

	snapshot := DatabasePoolSnapshot{
		DatabaseType:       "mysql",
		MaxOpenConnections: 10,
		InUseConnections:   9,
		WaitCount:          4,
		WaitDurationMS:     18,
		CapturedAt:         time.Date(2026, 7, 27, 1, 0, 0, 0, time.UTC),
	}
	EmitDatabasePoolAlerts(snapshot, []DatabasePoolWarning{{
		Code:      "in_use_ratio",
		Threshold: "80%",
		Current:   "90%",
		Title:     "Database pool usage is near capacity",
		Message:   "The shared database pool is close to its configured connection limit.",
	}})

	require.Eventually(t, func() bool { return capture.count() == 1 }, time.Second, 10*time.Millisecond)
	payload := capture.first()
	require.Equal(t, alert.LevelWarning, payload.Level)
	require.Equal(t, "Database pool usage is near capacity", payload.Title)
	require.Contains(t, payload.Fields, alert.Field{Key: "database_type", Value: "mysql"})
	require.Contains(t, payload.Fields, alert.Field{Key: "max_open_connections", Value: "10"})
	require.Contains(t, payload.Fields, alert.Field{Key: "in_use_connections", Value: "9"})
}

func databasePoolWarningCodes(warnings []DatabasePoolWarning) []string {
	codes := make([]string, 0, len(warnings))
	for _, warning := range warnings {
		codes = append(codes, warning.Code)
	}
	return codes
}
