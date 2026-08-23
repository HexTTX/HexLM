/******************************************************************************
 *  File: internal/kit/heartbeat_diagnostics_test.go
 *  Description: Unit tests for heartbeat_diagnostics module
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

import (
	"encoding/json"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHeartbeatDiagnosticsRecordsStableStageAndReasonTotals(t *testing.T) {
	resetHeartbeatDiagnosticsForTest()
	t.Cleanup(resetHeartbeatDiagnosticsForTest)

	tests := []struct {
		stage  HeartbeatDiagnosticStage
		reason HeartbeatDiagnosticReason
	}{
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
		{HeartbeatDiagnosticStageHandler, HeartbeatDiagnosticReasonHandlerPersistenceFlushDropped},
		{HeartbeatDiagnosticStageHandler, HeartbeatDiagnosticReasonHandlerPersistenceError},
	}

	for _, test := range tests {
		RecordHeartbeatDiagnostic(test.stage, test.reason)
	}

	snapshot := GetHeartbeatDiagnosticsSnapshot()
	require.EqualValues(t, len(tests), snapshot.Total)
	require.EqualValues(t, 6, snapshot.ByStage[HeartbeatDiagnosticStageClientAuth])
	require.EqualValues(t, 7, snapshot.ByStage[HeartbeatDiagnosticStageSessionAuth])
	require.EqualValues(t, 9, snapshot.ByStage[HeartbeatDiagnosticStageHandler])
	for _, test := range tests {
		require.EqualValues(t, 1, snapshot.ByReason[test.reason])
	}
}

func TestHeartbeatDiagnosticsIgnoresUnknownValuesAndExcludesSensitiveInput(t *testing.T) {
	resetHeartbeatDiagnosticsForTest()
	t.Cleanup(resetHeartbeatDiagnosticsForTest)

	const sensitiveValue = "token=secret nonce=abc signature=xyz version-key=private request-body=plaintext"
	RecordHeartbeatDiagnostic(HeartbeatDiagnosticStage(sensitiveValue), HeartbeatDiagnosticReason(sensitiveValue))

	snapshot := GetHeartbeatDiagnosticsSnapshot()
	require.Zero(t, snapshot.Total)
	require.Empty(t, snapshot.ByStage)
	require.Empty(t, snapshot.ByReason)

	encoded, err := json.Marshal(snapshot)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), sensitiveValue)
	require.NotContains(t, string(encoded), "request_id")
	require.NotContains(t, string(encoded), "session_id")
	require.NotContains(t, string(encoded), "user_id")
}

func TestHeartbeatDiagnosticsIsSafeForConcurrentRecordsAndReset(t *testing.T) {
	resetHeartbeatDiagnosticsForTest()
	t.Cleanup(resetHeartbeatDiagnosticsForTest)

	const workers = 32
	const recordsPerWorker = 250

	var wg sync.WaitGroup
	wg.Add(workers)
	for range workers {
		go func() {
			defer wg.Done()
			for range recordsPerWorker {
				RecordHeartbeatDiagnostic(HeartbeatDiagnosticStageHandler, HeartbeatDiagnosticReasonHandlerRateLimited)
			}
		}()
	}
	wg.Wait()

	snapshot := GetHeartbeatDiagnosticsSnapshot()
	require.EqualValues(t, workers*recordsPerWorker, snapshot.Total)
	require.EqualValues(t, workers*recordsPerWorker, snapshot.ByStage[HeartbeatDiagnosticStageHandler])
	require.EqualValues(t, workers*recordsPerWorker, snapshot.ByReason[HeartbeatDiagnosticReasonHandlerRateLimited])

	resetHeartbeatDiagnosticsForTest()
	snapshot = GetHeartbeatDiagnosticsSnapshot()
	require.Zero(t, snapshot.Total)
	require.Empty(t, snapshot.ByStage)
	require.Empty(t, snapshot.ByReason)
}

func TestHeartbeatDiagnosticsConcurrentSnapshotsRemainConsistent(t *testing.T) {
	resetHeartbeatDiagnosticsForTest()
	t.Cleanup(resetHeartbeatDiagnosticsForTest)

	const writers = 8
	const recordsPerWriter = 10_000

	var wg sync.WaitGroup
	wg.Add(writers + 1)
	for writer := range writers {
		go func(writer int) {
			defer wg.Done()
			for record := 0; record < recordsPerWriter; record++ {
				if writer%2 == 0 {
					RecordHeartbeatDiagnostic(HeartbeatDiagnosticStageClientAuth, HeartbeatDiagnosticReasonClientAuthTimestamp)
					continue
				}
				RecordHeartbeatDiagnostic(HeartbeatDiagnosticStageHandler, HeartbeatDiagnosticReasonHandlerRateLimited)
			}
		}(writer)
	}
	go func() {
		defer wg.Done()
		for range 250 {
			resetHeartbeatDiagnosticsForTest()
		}
	}()

	for range 10_000 {
		snapshot := GetHeartbeatDiagnosticsSnapshot()
		require.EqualValues(t, snapshot.Total, sumHeartbeatDiagnosticTotals(snapshot.ByStage))
		require.EqualValues(t, snapshot.Total, sumHeartbeatDiagnosticTotals(snapshot.ByReason))
	}
	wg.Wait()
}

func sumHeartbeatDiagnosticTotals[T ~string](totals map[T]int64) int64 {
	var sum int64
	for _, total := range totals {
		sum += total
	}
	return sum
}

func resetHeartbeatDiagnosticsForTest() {
	heartbeatDiagnosticMu.Lock()
	defer heartbeatDiagnosticMu.Unlock()

	heartbeatDiagnosticCounters = [heartbeatDiagnosticCounterCount]int64{}
	heartbeatDiagnosticTotal = 0
}
