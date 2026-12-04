package core

import (
	"time"

	"hexlm/config"
	"hexlm/internal/termsession"
)

// SessionOnlineCutoff is the oldest heartbeat that still keeps a terminal session online: twice
// the platform heartbeat interval before now. Every online count and status reads this window.
func SessionOnlineCutoff(now time.Time) time.Time {
	if now.IsZero() {
		now = time.Now()
	}
	return now.Add(-2 * config.GetTerminalHeartbeatInterval())
}

// CountOnlineTerminalSessions counts the sessions in the terminal session store whose last
// heartbeat is inside the online window.
func CountOnlineTerminalSessions(now time.Time) int64 {
	cutoff := SessionOnlineCutoff(now)
	store := termsession.Default()
	if counter, ok := store.(interface {
		CountActiveSince(time.Time, time.Time) int
	}); ok {
		return int64(counter.CountActiveSince(cutoff, now))
	}
	var count int64
	for _, session := range store.List(termsession.Match{}, now) {
		if session.LastSeenAt.After(cutoff) {
			count++
		}
	}
	return count
}
