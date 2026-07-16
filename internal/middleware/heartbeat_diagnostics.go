package middleware

import (
	"sync"
	"time"

	"hexlm/internal/kit"
)

const heartbeatDiagnosticLogInterval = 10 * time.Second

type heartbeatDiagnosticLogKey struct {
	stage  kit.HeartbeatDiagnosticStage
	reason kit.HeartbeatDiagnosticReason
}

type heartbeatDiagnosticLogEntry struct {
	lastLoggedAt time.Time
	suppressed   int64
}

var (
	heartbeatDiagnosticLogMu    sync.Mutex
	heartbeatDiagnosticLogState = make(map[heartbeatDiagnosticLogKey]heartbeatDiagnosticLogEntry)
	heartbeatDiagnosticLogNow   = time.Now
)

func allowHeartbeatDiagnosticWarning(stage kit.HeartbeatDiagnosticStage, reason kit.HeartbeatDiagnosticReason) (bool, int64) {
	if !kit.IsKnownHeartbeatDiagnostic(stage, reason) {
		return false, 0
	}

	heartbeatDiagnosticLogMu.Lock()
	defer heartbeatDiagnosticLogMu.Unlock()

	key := heartbeatDiagnosticLogKey{stage: stage, reason: reason}
	entry := heartbeatDiagnosticLogState[key]
	now := heartbeatDiagnosticLogNow()
	if entry.lastLoggedAt.IsZero() || !now.Before(entry.lastLoggedAt.Add(heartbeatDiagnosticLogInterval)) {
		suppressed := entry.suppressed
		heartbeatDiagnosticLogState[key] = heartbeatDiagnosticLogEntry{lastLoggedAt: now}
		return true, suppressed
	}

	entry.suppressed++
	heartbeatDiagnosticLogState[key] = entry
	return false, 0
}
