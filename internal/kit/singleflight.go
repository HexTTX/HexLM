package kit

import (
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"time"
)

type flightCall[T any] struct {
	wg      sync.WaitGroup
	waiters atomic.Int32
	val     T
	err     error
}

// Singleflight suppresses duplicate concurrent calls for the same key within a process.
type Singleflight[T any] struct {
	mu    sync.Mutex
	calls map[string]*flightCall[T]
}

// Do executes fn once for concurrent callers sharing key, returning the same result to all of them.
func (g *Singleflight[T]) Do(key string, fn func() (T, error)) (T, error) {
	g.mu.Lock()
	if g.calls == nil {
		g.calls = make(map[string]*flightCall[T])
	}
	if call, ok := g.calls[key]; ok {
		call.waiters.Add(1)
		g.mu.Unlock()
		call.wg.Wait()
		return call.val, call.err
	}
	call := &flightCall[T]{}
	call.wg.Add(1)
	g.calls[key] = call
	g.mu.Unlock()

	defer func() {
		g.mu.Lock()
		delete(g.calls, key)
		g.mu.Unlock()
		call.wg.Done()
	}()

	call.val, call.err = fn()
	return call.val, call.err
}

// JitterDuration applies symmetric +/-fraction jitter (e.g. 0.1 for +/-10%) to base.
// Non-positive durations or non-positive fractions are returned unchanged.
func JitterDuration(base time.Duration, fraction float64) time.Duration {
	if base <= 0 || fraction <= 0 {
		return base
	}
	if fraction > 0.9 {
		fraction = 0.9
	}
	// Map rand.Float64() in [0, 1) symmetrically to [-fraction, +fraction).
	delta := (rand.Float64()*2 - 1) * fraction // #nosec G404 -- non-cryptographic jitter for cache/retry spread
	jittered := time.Duration(float64(base) * (1 + delta))
	if jittered <= 0 {
		return time.Millisecond
	}
	return jittered
}
