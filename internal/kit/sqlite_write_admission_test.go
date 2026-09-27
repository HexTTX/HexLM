/******************************************************************************
 *  File: internal/kit/sqlite_write_admission_test.go
 *  Description: Unit tests for sqlite_write_admission module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-15
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package kit

import (
	"testing"
	"time"

	"hexlm/config"

	"github.com/stretchr/testify/require"
)

func TestTryAcquireSQLiteWriteAdmissionRejectsConcurrentSQLiteWrite(t *testing.T) {
	oldConfig := config.ConfigData
	oldAdmission := sqliteWriteAdmission
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.Type = "sqlite"
	sqliteWriteAdmission = make(chan struct{}, 1)
	t.Cleanup(func() {
		config.ConfigData = oldConfig
		sqliteWriteAdmission = oldAdmission
	})

	release, acquired := TryAcquireSQLiteWriteAdmission()
	require.True(t, acquired)
	defer release()

	_, acquired = TryAcquireSQLiteWriteAdmission()
	require.False(t, acquired)
}

func TestSQLiteWriteAdmissionStatsUseFixedOperationLabels(t *testing.T) {
	oldConfig := config.ConfigData
	oldAdmission := sqliteWriteAdmission
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.Type = "sqlite"
	sqliteWriteAdmission = make(chan struct{}, 1)
	resetSQLiteWriteAdmissionStatsForTest()
	t.Cleanup(func() {
		config.ConfigData = oldConfig
		sqliteWriteAdmission = oldAdmission
		resetSQLiteWriteAdmissionStatsForTest()
	})

	release, acquired := TryAcquireSQLiteWriteAdmissionFor(SQLiteWriteAdmissionOperationUsageSettlement)
	require.True(t, acquired)
	_, acquired = TryAcquireSQLiteWriteAdmissionFor(SQLiteWriteAdmissionOperationWebhookTestPersistence)
	require.False(t, acquired)
	release()

	RecordSQLiteWriteAdmissionTransaction(SQLiteWriteAdmissionOperationWebhookTestPersistence, 3*time.Millisecond)
	unknownRelease, acquired := TryAcquireSQLiteWriteAdmissionFor("request-controlled-operation")
	require.True(t, acquired)
	defer unknownRelease()

	stats := GetSQLiteWriteAdmissionStats()
	require.EqualValues(t, 1, stats.Operations[SQLiteWriteAdmissionOperationUsageSettlement].Acquired)
	require.EqualValues(t, 1, stats.Operations[SQLiteWriteAdmissionOperationWebhookTestPersistence].Rejected)
	require.EqualValues(t, 3000, stats.Operations[SQLiteWriteAdmissionOperationWebhookTestPersistence].TransactionDurationUS)
	require.EqualValues(t, 1, stats.Operations[SQLiteWriteAdmissionOperationUnspecified].Acquired)
	require.NotContains(t, stats.Operations, "request-controlled-operation")
}

func TestSQLiteWriteAdmissionStatsPreserveMicrosecondDurations(t *testing.T) {
	resetSQLiteWriteAdmissionStatsForTest()
	t.Cleanup(resetSQLiteWriteAdmissionStatsForTest)

	recordSQLiteWriteAdmissionHold(SQLiteWriteAdmissionOperationWebhookTestPersistence, 65*time.Microsecond)
	RecordSQLiteWriteAdmissionTransaction(SQLiteWriteAdmissionOperationWebhookTestPersistence, 65*time.Microsecond)

	stats := GetSQLiteWriteAdmissionStats()
	operation := stats.Operations[SQLiteWriteAdmissionOperationWebhookTestPersistence]
	require.EqualValues(t, 65, operation.HoldDurationUS)
	require.EqualValues(t, 65, operation.TransactionDurationUS)
}

func TestSQLiteWriteAdmissionStatsIgnoreNegativeDurations(t *testing.T) {
	resetSQLiteWriteAdmissionStatsForTest()
	t.Cleanup(resetSQLiteWriteAdmissionStatsForTest)

	recordSQLiteWriteAdmissionHold(SQLiteWriteAdmissionOperationWebhookTestPersistence, -time.Microsecond)
	RecordSQLiteWriteAdmissionTransaction(SQLiteWriteAdmissionOperationWebhookTestPersistence, -time.Microsecond)

	operation := GetSQLiteWriteAdmissionStats().Operations[SQLiteWriteAdmissionOperationWebhookTestPersistence]
	require.Zero(t, operation.HoldDurationUS)
	require.Zero(t, operation.TransactionDurationUS)
}

func TestSQLiteWriteAdmissionStatsRecognizeUsageSettlementOperation(t *testing.T) {
	oldConfig := config.ConfigData
	oldAdmission := sqliteWriteAdmission
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.Type = "sqlite"
	sqliteWriteAdmission = make(chan struct{}, 1)
	resetSQLiteWriteAdmissionStatsForTest()
	t.Cleanup(func() {
		config.ConfigData = oldConfig
		sqliteWriteAdmission = oldAdmission
		resetSQLiteWriteAdmissionStatsForTest()
	})

	release, acquired := TryAcquireSQLiteWriteAdmissionFor("usage_settlement")
	require.True(t, acquired)
	_, acquired = TryAcquireSQLiteWriteAdmissionFor("usage_settlement")
	require.False(t, acquired)
	release()

	recordSQLiteWriteAdmissionHold("usage_settlement", 65*time.Microsecond)
	RecordSQLiteWriteAdmissionTransaction("usage_settlement", 65*time.Microsecond)
	unknownRelease, acquired := TryAcquireSQLiteWriteAdmissionFor("usage_settlement:request-controlled")
	require.True(t, acquired)
	unknownRelease()

	stats := GetSQLiteWriteAdmissionStats()
	operation := stats.Operations["usage_settlement"]
	require.EqualValues(t, 1, operation.Acquired)
	require.EqualValues(t, 1, operation.Rejected)
	require.GreaterOrEqual(t, operation.HoldDurationUS, uint64(65))
	require.EqualValues(t, 65, operation.TransactionDurationUS)
	require.EqualValues(t, 1, stats.Operations[SQLiteWriteAdmissionOperationUnspecified].Acquired)
	require.NotContains(t, stats.Operations, "usage_settlement:request-controlled")
}

func resetSQLiteWriteAdmissionStatsForTest() {
	sqliteWriteAdmissionStats.Lock()
	sqliteWriteAdmissionStats.operations = make(map[string]SQLiteWriteAdmissionOperationStats)
	sqliteWriteAdmissionStats.Unlock()
}
