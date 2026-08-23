/******************************************************************************
 *  File: internal/services/sqlite_capacity_guardrail_test.go
 *  Description: Unit tests for sqlite_capacity_guardrail module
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
	"math"
	"os"
	"sync"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit/alert"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type sqliteCapacityAlertCapture struct {
	mu       sync.Mutex
	payloads []alert.Payload
}

func (c *sqliteCapacityAlertCapture) Send(payload alert.Payload) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.payloads = append(c.payloads, payload)
	return nil
}

func (c *sqliteCapacityAlertCapture) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.payloads)
}

func (c *sqliteCapacityAlertCapture) first() alert.Payload {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.payloads) == 0 {
		return alert.Payload{}
	}
	return c.payloads[0]
}

func setupSQLiteCapacityGuardrailTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.Session{}))
	return db
}

func TestBuildSQLiteCapacitySnapshotCountsOnlineAndDueSettlementPressure(t *testing.T) {
	db := setupSQLiteCapacityGuardrailTestDB(t)
	now := time.Date(2026, 7, 8, 9, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&models.App{AppID: "app-time", UserID: "owner", Name: "Time", BillingMode: "time"}).Error)
	require.NoError(t, db.Create(&models.App{AppID: "app-points", UserID: "owner", Name: "Points", BillingMode: "points"}).Error)
	require.NoError(t, db.Create(&models.Session{SessionID: "session-due-online", AppID: "app-time", UserID: "user-1", SessionToken: "token-1", Status: models.SessionStatusOnline, LastHeartbeatAt: now, LastSettledAt: now.Add(-time.Minute)}).Error)
	require.NoError(t, db.Create(&models.Session{SessionID: "session-due-offline", AppID: "app-time", UserID: "user-2", SessionToken: "token-2", Status: models.SessionStatusOffline, LastHeartbeatAt: now, LastSettledAt: now.Add(-time.Minute)}).Error)
	require.NoError(t, db.Create(&models.Session{SessionID: "session-points", AppID: "app-points", UserID: "user-3", SessionToken: "token-3", Status: models.SessionStatusOnline, LastHeartbeatAt: now, LastSettledAt: now.Add(-time.Minute)}).Error)
	require.NoError(t, db.Create(&models.Session{SessionID: "session-not-due", AppID: "app-time", UserID: "user-4", SessionToken: "token-4", Status: models.SessionStatusOnline, LastHeartbeatAt: now, LastSettledAt: now}).Error)

	snapshot, err := BuildSQLiteCapacitySnapshot(db, "sqlite", now)

	require.NoError(t, err)
	require.Equal(t, "sqlite", snapshot.DatabaseType)
	require.Equal(t, int64(3), snapshot.OnlineSessions)
	require.Equal(t, int64(2), snapshot.DueSettlements)
	require.Equal(t, now, snapshot.CapturedAt)
}

func TestEvaluateSQLiteCapacityWarningsOnlyAppliesToSQLite(t *testing.T) {
	thresholds := SQLiteCapacityThresholds{
		OnlineSessionsWarning:             10,
		DueSettlementsWarning:             5,
		MemoryCacheUsageWarningPercentage: 80,
	}
	snapshot := SQLiteCapacitySnapshot{
		DatabaseType:     "sqlite",
		OnlineSessions:   11,
		DueSettlements:   6,
		MemoryCacheStats: core.MemoryCachePressureStats{Enabled: true, UsagePercent: 85, ActiveItems: 85, MaxSize: 100},
	}

	warnings := EvaluateSQLiteCapacityWarnings(snapshot, thresholds)
	require.ElementsMatch(t, []string{"online_sessions", "due_settlements", "memory_cache_usage"}, sqliteCapacityWarningCodes(warnings))

	snapshot.DatabaseType = "mysql"
	require.Empty(t, EvaluateSQLiteCapacityWarnings(snapshot, thresholds))
}

func TestDefaultSQLiteCapacityThresholdsMatchLightModeGuardrails(t *testing.T) {
	thresholds := DefaultSQLiteCapacityThresholds()

	require.Equal(t, int64(800), thresholds.OnlineSessionsWarning)
	require.Equal(t, int64(500), thresholds.DueSettlementsWarning)
	require.Equal(t, float64(80), thresholds.MemoryCacheUsageWarningPercentage)
}

func TestNormalizeSQLiteCapacityThresholdsReplacesInvalidMemoryCachePercentages(t *testing.T) {
	defaults := DefaultSQLiteCapacityThresholds()
	tests := []struct {
		name      string
		threshold float64
		want      float64
	}{
		{name: "NaN", threshold: math.NaN(), want: defaults.MemoryCacheUsageWarningPercentage},
		{name: "positive infinity", threshold: math.Inf(1), want: defaults.MemoryCacheUsageWarningPercentage},
		{name: "negative infinity", threshold: math.Inf(-1), want: defaults.MemoryCacheUsageWarningPercentage},
		{name: "zero", threshold: 0, want: defaults.MemoryCacheUsageWarningPercentage},
		{name: "negative", threshold: -1, want: defaults.MemoryCacheUsageWarningPercentage},
		{name: "valid finite", threshold: 85.5, want: 85.5},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			thresholds := normalizeSQLiteCapacityThresholds(SQLiteCapacityThresholds{
				MemoryCacheUsageWarningPercentage: test.threshold,
			})

			require.Equal(t, test.want, thresholds.MemoryCacheUsageWarningPercentage)
		})
	}
}

func TestSQLiteCapacityGuardrailDocsDescribeThresholds(t *testing.T) {
	doc, err := os.ReadFile("../../docs/SINGLE_NODE_CAPACITY.md")
	require.NoError(t, err)
	content := string(doc)

	require.Contains(t, content, "SQLite light-mode guardrails")
	require.Contains(t, content, "`online_sessions`")
	require.Contains(t, content, "800")
	require.Contains(t, content, "`due_settlements`")
	require.Contains(t, content, "500")
	require.Contains(t, content, "`memory_cache_usage`")
	require.Contains(t, content, "80%")
}

func TestEmitSQLiteCapacityAlertsSendsWarningEvents(t *testing.T) {
	alert.ResetForTest()
	capture := &sqliteCapacityAlertCapture{}
	restoreSender := alert.SetSenderForTest(capture)
	t.Cleanup(func() {
		restoreSender()
		alert.ResetForTest()
	})
	snapshot := SQLiteCapacitySnapshot{DatabaseType: "sqlite", OnlineSessions: 11, DueSettlements: 0, CapturedAt: time.Date(2026, 7, 8, 9, 0, 0, 0, time.UTC)}
	warnings := []SQLiteCapacityWarning{{
		Code:      "online_sessions",
		Threshold: "10",
		Current:   "11",
		Title:     "SQLite online sessions are near capacity",
		Message:   "SQLite mode is carrying too many online sessions for lightweight deployment.",
	}}

	EmitSQLiteCapacityAlerts(snapshot, warnings)

	require.Eventually(t, func() bool { return capture.count() == 1 }, time.Second, 10*time.Millisecond)
	payload := capture.first()
	require.Equal(t, alert.LevelWarning, payload.Level)
	require.Equal(t, "SQLite online sessions are near capacity", payload.Title)
	require.Contains(t, payload.Message, "too many online sessions")
	require.Contains(t, payload.Fields, alert.Field{Key: "database_type", Value: "sqlite"})
	require.Contains(t, payload.Fields, alert.Field{Key: "current", Value: "11"})
	require.Contains(t, payload.Fields, alert.Field{Key: "threshold", Value: "10"})
}

func sqliteCapacityWarningCodes(warnings []SQLiteCapacityWarning) []string {
	codes := make([]string, 0, len(warnings))
	for _, warning := range warnings {
		codes = append(codes, warning.Code)
	}
	return codes
}
