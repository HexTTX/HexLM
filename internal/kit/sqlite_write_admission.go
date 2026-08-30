/******************************************************************************
 *  File: internal/kit/sqlite_write_admission.go
 *  Description: Shared utilities for sqlite write admission, providing SQLiteWriteAdmissionOperationStats and related types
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
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"hexlm/config"
)

var sqliteWriteAdmission = make(chan struct{}, 1)
var sqliteWriteAdmissionHolders atomic.Int32

const (
	SQLiteWriteAdmissionOperationUnspecified              = "unspecified"
	SQLiteWriteAdmissionOperationClientCardLogin          = "client_card_login"
	SQLiteWriteAdmissionOperationClientAccountLoginFailed = "client_account_login_failed"
	SQLiteWriteAdmissionOperationClientAccountFinalize    = "client_account_finalize"
	SQLiteWriteAdmissionOperationClientLoginAudit         = "client_login_audit"
	SQLiteWriteAdmissionOperationUsageSettlement          = "usage_settlement"
	SQLiteWriteAdmissionOperationWebhookTestPersistence   = "webhook_test_persistence"
	SQLiteWriteAdmissionOperationAuditLogRetention        = "audit_log_retention"
)

// SQLiteWriteAdmissionOperationStats aggregates only fixed operation labels.
type SQLiteWriteAdmissionOperationStats struct {
	Acquired              uint64 `json:"acquired"`
	Rejected              uint64 `json:"rejected"`
	HoldDurationUS        uint64 `json:"hold_duration_us"`
	TransactionDurationUS uint64 `json:"transaction_duration_us"`
}

// SQLiteWriteAdmissionStats is a copy-safe admission snapshot for authenticated
// administrator diagnostics. It never carries request-controlled values.
type SQLiteWriteAdmissionStats struct {
	Operations map[string]SQLiteWriteAdmissionOperationStats `json:"operations"`
}

var sqliteWriteAdmissionStats = struct {
	sync.Mutex
	operations map[string]SQLiteWriteAdmissionOperationStats
}{operations: make(map[string]SQLiteWriteAdmissionOperationStats)}

// TryAcquireSQLiteWriteAdmission immediately acquires the single SQLite write
// permit. Non-SQLite deployments do not need admission control.
func TryAcquireSQLiteWriteAdmission() (release func(), acquired bool) {
	return TryAcquireSQLiteWriteAdmissionFor(SQLiteWriteAdmissionOperationUnspecified)
}

// TryAcquireSQLiteWriteAdmissionFor immediately acquires the single SQLite
// write permit and records only a fixed operation label.
func TryAcquireSQLiteWriteAdmissionFor(operation string) (release func(), acquired bool) {
	if !strings.EqualFold(config.GetDatabaseType(), "sqlite") {
		return func() {
			// Non-SQLite deployments never acquire a permit, so release is intentionally a no-op.
		}, true
	}

	select {
	case sqliteWriteAdmission <- struct{}{}:
		sqliteWriteAdmissionHolders.Add(1)
		recordSQLiteWriteAdmissionAcquire(operation)
		acquiredAt := time.Now()
		var releaseOnce sync.Once
		return func() {
			releaseOnce.Do(func() {
				<-sqliteWriteAdmission
				sqliteWriteAdmissionHolders.Add(-1)
				recordSQLiteWriteAdmissionHold(operation, time.Since(acquiredAt))
			})
		}, true
	default:
		recordSQLiteWriteAdmissionReject(operation)
		return func() {
			// Rejected acquisitions have no permit to release; this callback is intentionally a no-op.
		}, false
	}
}

// SQLiteWriteAdmissionHeld reports whether the process-wide SQLite write
// permit is currently held. Non-SQLite deployments do not require admission.
func SQLiteWriteAdmissionHeld() bool {
	if !strings.EqualFold(config.GetDatabaseType(), "sqlite") {
		return true
	}
	return sqliteWriteAdmissionHolders.Load() > 0
}

// RecordSQLiteWriteAdmissionTransaction records a bounded aggregate for a
// known operation's mutation transaction.
func RecordSQLiteWriteAdmissionTransaction(operation string, duration time.Duration) {
	operation = normalizeSQLiteWriteAdmissionOperation(operation)
	sqliteWriteAdmissionStats.Lock()
	stats := sqliteWriteAdmissionStats.operations[operation]
	stats.TransactionDurationUS += sqliteWriteAdmissionMicroseconds(duration)
	sqliteWriteAdmissionStats.operations[operation] = stats
	sqliteWriteAdmissionStats.Unlock()
}

// GetSQLiteWriteAdmissionStats returns a copy of the current aggregate.
func GetSQLiteWriteAdmissionStats() SQLiteWriteAdmissionStats {
	sqliteWriteAdmissionStats.Lock()
	defer sqliteWriteAdmissionStats.Unlock()

	operations := make(map[string]SQLiteWriteAdmissionOperationStats, len(sqliteWriteAdmissionStats.operations))
	for operation, stats := range sqliteWriteAdmissionStats.operations {
		operations[operation] = stats
	}
	return SQLiteWriteAdmissionStats{Operations: operations}
}

func recordSQLiteWriteAdmissionAcquire(operation string) {
	updateSQLiteWriteAdmissionStats(operation, func(stats *SQLiteWriteAdmissionOperationStats) {
		stats.Acquired++
	})
}

func recordSQLiteWriteAdmissionReject(operation string) {
	updateSQLiteWriteAdmissionStats(operation, func(stats *SQLiteWriteAdmissionOperationStats) {
		stats.Rejected++
	})
}

func recordSQLiteWriteAdmissionHold(operation string, duration time.Duration) {
	updateSQLiteWriteAdmissionStats(operation, func(stats *SQLiteWriteAdmissionOperationStats) {
		stats.HoldDurationUS += sqliteWriteAdmissionMicroseconds(duration)
	})
}

func sqliteWriteAdmissionMicroseconds(duration time.Duration) uint64 {
	if duration <= 0 {
		return 0
	}
	return uint64(duration.Microseconds()) // #nosec G115 -- non-positive durations return above.
}

func updateSQLiteWriteAdmissionStats(operation string, update func(*SQLiteWriteAdmissionOperationStats)) {
	operation = normalizeSQLiteWriteAdmissionOperation(operation)
	sqliteWriteAdmissionStats.Lock()
	stats := sqliteWriteAdmissionStats.operations[operation]
	update(&stats)
	sqliteWriteAdmissionStats.operations[operation] = stats
	sqliteWriteAdmissionStats.Unlock()
}

func normalizeSQLiteWriteAdmissionOperation(operation string) string {
	switch operation {
	case SQLiteWriteAdmissionOperationClientCardLogin,
		SQLiteWriteAdmissionOperationClientAccountLoginFailed,
		SQLiteWriteAdmissionOperationClientAccountFinalize,
		SQLiteWriteAdmissionOperationClientLoginAudit,
		SQLiteWriteAdmissionOperationUsageSettlement,
		SQLiteWriteAdmissionOperationWebhookTestPersistence,
		SQLiteWriteAdmissionOperationAuditLogRetention:
		return operation
	default:
		return SQLiteWriteAdmissionOperationUnspecified
	}
}
