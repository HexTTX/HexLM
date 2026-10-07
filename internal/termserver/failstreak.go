package termserver

import (
	"context"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// failStreakIdle is how long a streak waits for its next failure before it is forgotten.
	// A session that sends nothing that long has gone quiet; forgetting only ever lowers a count.
	failStreakIdle = 30 * time.Minute
	// failStreakMaxSessions bounds the memory the counter takes. Past it, sessions it has not seen
	// yet are not counted until old entries lapse; the source gate still covers their frames.
	failStreakMaxSessions = 100_000
)

type failStreakEntry struct {
	count    int
	lastFail time.Time
}

// failStreaks counts, per session, the frames in a row that carried the session but failed its
// signature or could not be read. Any request of the session that goes through clears the count.
// With Redis the counts are shared by every instance, as the sessions are; without it they stay in
// process memory.
//
// Concurrency: Safe for concurrent use; mu guards sessions, and size lets the clear on every
// successful request skip the lock while no streak is running.
type failStreaks struct {
	mu       sync.Mutex
	sessions map[string]*failStreakEntry // Guarded by mu
	size     atomic.Int64                // Mirrors len(sessions)
}

func newFailStreaks() *failStreaks {
	return &failStreaks{sessions: map[string]*failStreakEntry{}}
}

// fail counts one failed frame of a session and reports whether the count reached threshold; the
// count starts over then, so the next judgment needs a whole new streak.
func (f *failStreaks) fail(sessionID string, now time.Time, threshold int) bool {
	if threshold < 1 || sessionID == "" {
		return false
	}
	if backend, ok := sharedRedis(); ok {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		n, err := backend.Incr(ctx, "fs:"+sessionID, failStreakIdle)
		if err != nil || n < int64(threshold) {
			return false
		}
		_ = backend.Forget(ctx, "fs:"+sessionID)
		return true
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	entry, ok := f.sessions[sessionID]
	if ok && now.Sub(entry.lastFail) >= failStreakIdle {
		entry.count = 0
	}
	if !ok {
		if len(f.sessions) >= failStreakMaxSessions {
			f.prune(now)
			if len(f.sessions) >= failStreakMaxSessions {
				return false
			}
		}
		entry = &failStreakEntry{}
		f.sessions[sessionID] = entry
		f.size.Store(int64(len(f.sessions)))
	}
	entry.count++
	entry.lastFail = now
	if entry.count < threshold {
		return false
	}
	f.drop(sessionID)
	return true
}

// clear ends the streak of a session that sent a request that went through.
func (f *failStreaks) clear(sessionID string) {
	if backend, ok := sharedRedis(); ok {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = backend.Forget(ctx, "fs:"+sessionID)
		return
	}
	if f.size.Load() == 0 {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.drop(sessionID)
}

// drop removes one entry; the caller holds mu.
func (f *failStreaks) drop(sessionID string) {
	delete(f.sessions, sessionID)
	f.size.Store(int64(len(f.sessions)))
}

// prune drops streaks that went idle; the caller holds mu.
func (f *failStreaks) prune(now time.Time) {
	for id, entry := range f.sessions {
		if now.Sub(entry.lastFail) >= failStreakIdle {
			delete(f.sessions, id)
		}
	}
	f.size.Store(int64(len(f.sessions)))
}
