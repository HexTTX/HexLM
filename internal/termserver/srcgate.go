package termserver

import (
	"sync"
	"time"
)

// Source gate timing. The threshold is a parameter; the window and the block are fixed.
const (
	srcGateWindow = time.Minute
	srcGateBlock  = 5 * time.Minute
	// srcGateMaxSources bounds the memory the gate takes. Past it, sources it has not seen yet
	// are not tracked until old entries lapse; the rate limit still covers them.
	srcGateMaxSources = 100_000
)

type srcGateEntry struct {
	windowStart  time.Time
	failures     int
	blockedUntil time.Time
}

// srcGate drops a source address for srcGateBlock once it causes the threshold of malformed or
// unverifiable frames within srcGateWindow. It is the one counter that needs no identity, so it
// works before any signature is checked. It keeps its counts in process memory.
//
// Concurrency: Safe for concurrent use; mu guards sources.
type srcGate struct {
	mu      sync.Mutex
	sources map[string]*srcGateEntry // Guarded by mu
}

func newSrcGate() *srcGate {
	return &srcGate{sources: map[string]*srcGateEntry{}}
}

// blocked reports whether source is being dropped and until when.
func (g *srcGate) blocked(source string, now time.Time) (time.Time, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	entry, ok := g.sources[source]
	if !ok || !now.Before(entry.blockedUntil) {
		return time.Time{}, false
	}
	return entry.blockedUntil, true
}

// fail counts one failure against source and starts a block when the count reaches threshold.
func (g *srcGate) fail(source string, now time.Time, threshold int) {
	if threshold < 1 {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	entry, ok := g.sources[source]
	if !ok {
		if len(g.sources) >= srcGateMaxSources {
			g.prune(now)
			if len(g.sources) >= srcGateMaxSources {
				return
			}
		}
		entry = &srcGateEntry{windowStart: now}
		g.sources[source] = entry
	}
	if now.Sub(entry.windowStart) >= srcGateWindow {
		entry.windowStart, entry.failures = now, 0
	}
	entry.failures++
	if entry.failures >= threshold {
		entry.blockedUntil = now.Add(srcGateBlock)
		entry.windowStart, entry.failures = now, 0
	}
}

// prune drops entries whose window and block have both run out; the caller holds mu.
func (g *srcGate) prune(now time.Time) {
	for source, entry := range g.sources {
		if now.Sub(entry.windowStart) >= srcGateWindow && !now.Before(entry.blockedUntil) {
			delete(g.sources, source)
		}
	}
}
