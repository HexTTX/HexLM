/******************************************************************************
 *  File: internal/kit/heartbeat_diagnostics.go
 *  Description: Shared utilities for heartbeat diagnostics, providing HeartbeatDiagnosticStage and related types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-16
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package kit

import "sync"

// HeartbeatDiagnosticStage identifies the boundary that produced a heartbeat diagnostic.
type HeartbeatDiagnosticStage string

// HeartbeatDiagnosticReason identifies a stable, privacy-preserving diagnostic outcome.
type HeartbeatDiagnosticReason string

const (
	HeartbeatDiagnosticStageClientAuth  HeartbeatDiagnosticStage = "client_auth"
	HeartbeatDiagnosticStageSessionAuth HeartbeatDiagnosticStage = "session_auth"
	HeartbeatDiagnosticStageHeartbeat   HeartbeatDiagnosticStage = "heartbeat"

	// HeartbeatDiagnosticStageHandler names the heartbeat handler boundary.
	HeartbeatDiagnosticStageHandler = HeartbeatDiagnosticStageHeartbeat
)

const (
	HeartbeatDiagnosticReasonClientAuthTimestamp   HeartbeatDiagnosticReason = "timestamp"
	HeartbeatDiagnosticReasonClientAuthNonce       HeartbeatDiagnosticReason = "nonce"
	HeartbeatDiagnosticReasonClientAuthVersion     HeartbeatDiagnosticReason = "version"
	HeartbeatDiagnosticReasonClientAuthPreSign     HeartbeatDiagnosticReason = "pre_sign"
	HeartbeatDiagnosticReasonClientAuthDecrypt     HeartbeatDiagnosticReason = "decrypt"
	HeartbeatDiagnosticReasonClientAuthRequestSign HeartbeatDiagnosticReason = "request_sign"

	HeartbeatDiagnosticReasonSessionAuthInvalidSession HeartbeatDiagnosticReason = "invalid_session"
	HeartbeatDiagnosticReasonSessionAuthExpiredSession HeartbeatDiagnosticReason = "expired_session"
	HeartbeatDiagnosticReasonSessionAuthTimeout        HeartbeatDiagnosticReason = "timeout"
	HeartbeatDiagnosticReasonSessionAuthMaxLifetime    HeartbeatDiagnosticReason = "max_lifetime"
	HeartbeatDiagnosticReasonSessionAuthMissingUser    HeartbeatDiagnosticReason = "missing_user"
	HeartbeatDiagnosticReasonSessionAuthUserStatus     HeartbeatDiagnosticReason = "user_status"
	HeartbeatDiagnosticReasonSessionAuthAppMismatch    HeartbeatDiagnosticReason = "app_mismatch"

	HeartbeatDiagnosticReasonHandlerRateLimited               HeartbeatDiagnosticReason = "rate_limited"
	HeartbeatDiagnosticReasonHandlerCacheRefreshError         HeartbeatDiagnosticReason = "cache_refresh_error"
	HeartbeatDiagnosticReasonHandlerPersistenceDeferred       HeartbeatDiagnosticReason = "persistence_deferred"
	HeartbeatDiagnosticReasonHandlerPersistenceEnqueued       HeartbeatDiagnosticReason = "persistence_enqueued"
	HeartbeatDiagnosticReasonHandlerPersistenceQueueFull      HeartbeatDiagnosticReason = "persistence_queue_full"
	HeartbeatDiagnosticReasonHandlerPersistenceFlushOK        HeartbeatDiagnosticReason = "persistence_flush_success"
	HeartbeatDiagnosticReasonHandlerPersistenceFlushError     HeartbeatDiagnosticReason = "persistence_flush_error"
	HeartbeatDiagnosticReasonHandlerPersistenceFlushCancelled HeartbeatDiagnosticReason = "persistence_flush_cancelled"
	HeartbeatDiagnosticReasonHandlerPersistenceFlushDropped   HeartbeatDiagnosticReason = "persistence_flush_dropped"
	HeartbeatDiagnosticReasonHandlerPersistenceError          HeartbeatDiagnosticReason = "persistence_error"
)

type heartbeatDiagnosticCounter int

const (
	heartbeatDiagnosticCounterClientAuthTimestamp heartbeatDiagnosticCounter = iota
	heartbeatDiagnosticCounterClientAuthNonce
	heartbeatDiagnosticCounterClientAuthVersion
	heartbeatDiagnosticCounterClientAuthPreSign
	heartbeatDiagnosticCounterClientAuthDecrypt
	heartbeatDiagnosticCounterClientAuthRequestSign
	heartbeatDiagnosticCounterSessionAuthInvalidSession
	heartbeatDiagnosticCounterSessionAuthExpiredSession
	heartbeatDiagnosticCounterSessionAuthTimeout
	heartbeatDiagnosticCounterSessionAuthMaxLifetime
	heartbeatDiagnosticCounterSessionAuthMissingUser
	heartbeatDiagnosticCounterSessionAuthUserStatus
	heartbeatDiagnosticCounterSessionAuthAppMismatch
	heartbeatDiagnosticCounterHandlerRateLimited
	heartbeatDiagnosticCounterHandlerCacheRefreshError
	heartbeatDiagnosticCounterHandlerPersistenceDeferred
	heartbeatDiagnosticCounterHandlerPersistenceEnqueued
	heartbeatDiagnosticCounterHandlerPersistenceQueueFull
	heartbeatDiagnosticCounterHandlerPersistenceFlushOK
	heartbeatDiagnosticCounterHandlerPersistenceFlushError
	heartbeatDiagnosticCounterHandlerPersistenceFlushCancelled
	heartbeatDiagnosticCounterHandlerPersistenceFlushDropped
	heartbeatDiagnosticCounterHandlerPersistenceError
	heartbeatDiagnosticCounterCount
)

type heartbeatDiagnosticDefinition struct {
	stage  HeartbeatDiagnosticStage
	reason HeartbeatDiagnosticReason
}

var heartbeatDiagnosticDefinitions = [...]heartbeatDiagnosticDefinition{
	{HeartbeatDiagnosticStageClientAuth, HeartbeatDiagnosticReasonClientAuthTimestamp},
	{HeartbeatDiagnosticStageClientAuth, HeartbeatDiagnosticReasonClientAuthNonce},
	{HeartbeatDiagnosticStageClientAuth, HeartbeatDiagnosticReasonClientAuthVersion},
	{HeartbeatDiagnosticStageClientAuth, HeartbeatDiagnosticReasonClientAuthPreSign},
	{HeartbeatDiagnosticStageClientAuth, HeartbeatDiagnosticReasonClientAuthDecrypt},
	{HeartbeatDiagnosticStageClientAuth, HeartbeatDiagnosticReasonClientAuthRequestSign},
	{HeartbeatDiagnosticStageSessionAuth, HeartbeatDiagnosticReasonSessionAuthInvalidSession},
	{HeartbeatDiagnosticStageSessionAuth, HeartbeatDiagnosticReasonSessionAuthExpiredSession},
	{HeartbeatDiagnosticStageSessionAuth, HeartbeatDiagnosticReasonSessionAuthTimeout},
	{HeartbeatDiagnosticStageSessionAuth, HeartbeatDiagnosticReasonSessionAuthMaxLifetime},
	{HeartbeatDiagnosticStageSessionAuth, HeartbeatDiagnosticReasonSessionAuthMissingUser},
	{HeartbeatDiagnosticStageSessionAuth, HeartbeatDiagnosticReasonSessionAuthUserStatus},
	{HeartbeatDiagnosticStageSessionAuth, HeartbeatDiagnosticReasonSessionAuthAppMismatch},
	{HeartbeatDiagnosticStageHandler, HeartbeatDiagnosticReasonHandlerRateLimited},
	{HeartbeatDiagnosticStageHandler, HeartbeatDiagnosticReasonHandlerCacheRefreshError},
	{HeartbeatDiagnosticStageHandler, HeartbeatDiagnosticReasonHandlerPersistenceDeferred},
	{HeartbeatDiagnosticStageHandler, HeartbeatDiagnosticReasonHandlerPersistenceEnqueued},
	{HeartbeatDiagnosticStageHandler, HeartbeatDiagnosticReasonHandlerPersistenceQueueFull},
	{HeartbeatDiagnosticStageHandler, HeartbeatDiagnosticReasonHandlerPersistenceFlushOK},
	{HeartbeatDiagnosticStageHandler, HeartbeatDiagnosticReasonHandlerPersistenceFlushError},
	{HeartbeatDiagnosticStageHandler, HeartbeatDiagnosticReasonHandlerPersistenceFlushCancelled},
	{HeartbeatDiagnosticStageHandler, HeartbeatDiagnosticReasonHandlerPersistenceFlushDropped},
	{HeartbeatDiagnosticStageHandler, HeartbeatDiagnosticReasonHandlerPersistenceError},
}

var heartbeatDiagnosticMu sync.RWMutex
var heartbeatDiagnosticCounters [heartbeatDiagnosticCounterCount]int64
var heartbeatDiagnosticTotal int64

// HeartbeatDiagnosticsSnapshot is a read-only aggregate with no request-level values.
type HeartbeatDiagnosticsSnapshot struct {
	Total    int64                               `json:"total"`
	ByStage  map[HeartbeatDiagnosticStage]int64  `json:"by_stage"`
	ByReason map[HeartbeatDiagnosticReason]int64 `json:"by_reason"`
}

// RecordHeartbeatDiagnostic increments a predefined heartbeat stage/reason pair.
// Unknown values are ignored so callers cannot create unbounded or sensitive labels.
func RecordHeartbeatDiagnostic(stage HeartbeatDiagnosticStage, reason HeartbeatDiagnosticReason) {
	for counter, definition := range heartbeatDiagnosticDefinitions {
		if definition.stage == stage && definition.reason == reason {
			heartbeatDiagnosticMu.Lock()
			heartbeatDiagnosticCounters[counter]++
			heartbeatDiagnosticTotal++
			heartbeatDiagnosticMu.Unlock()
			return
		}
	}
}

// IsKnownHeartbeatDiagnostic reports whether a stage/reason pair has a fixed diagnostic label.
func IsKnownHeartbeatDiagnostic(stage HeartbeatDiagnosticStage, reason HeartbeatDiagnosticReason) bool {
	for _, definition := range heartbeatDiagnosticDefinitions {
		if definition.stage == stage && definition.reason == reason {
			return true
		}
	}
	return false
}

// GetHeartbeatDiagnosticsSnapshot returns a copy of the aggregated diagnostics.
func GetHeartbeatDiagnosticsSnapshot() HeartbeatDiagnosticsSnapshot {
	heartbeatDiagnosticMu.RLock()
	defer heartbeatDiagnosticMu.RUnlock()

	snapshot := HeartbeatDiagnosticsSnapshot{
		Total:    heartbeatDiagnosticTotal,
		ByStage:  make(map[HeartbeatDiagnosticStage]int64),
		ByReason: make(map[HeartbeatDiagnosticReason]int64),
	}
	for counter, definition := range heartbeatDiagnosticDefinitions {
		count := heartbeatDiagnosticCounters[counter]
		if count == 0 {
			continue
		}
		snapshot.ByStage[definition.stage] += count
		snapshot.ByReason[definition.reason] += count
	}
	return snapshot
}
