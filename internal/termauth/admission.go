package termauth

import (
	"context"
	mathrand "math/rand/v2"
	"sync"
	"time"

	"hexlm/config"
)

// gate is a counting semaphore that never waits: when it is full the caller is turned away.
type gate struct {
	slots chan struct{}
}

func newGate(capacity int) *gate {
	return &gate{slots: make(chan struct{}, max(capacity, 1))}
}

func (g *gate) enter() (release func(), ok bool) {
	select {
	case g.slots <- struct{}{}:
		var once sync.Once
		return func() { once.Do(func() { <-g.slots }) }, true
	default:
		return nil, false
	}
}

// admission holds the bootstrap caps. They count bootstraps in flight, not per second: the cap
// before decryption with each line's share of it, one cap per path cost, the trial cap on top,
// and the pool the password checks run in.
//
// Concurrency: Safe for concurrent use; mu guards perLine.
type admission struct {
	limits  config.AdmissionLimits
	pool    *gate
	account *gate
	lookup  *gate
	trial   *gate
	// argon2 is waited on rather than refused: only admitted account bootstraps reach it, so
	// the queue is bounded by the account cap.
	argon2 chan struct{}

	mu      sync.Mutex
	perLine map[string]int // Guarded by mu: bootstraps in flight per line before decryption
}

func newAdmission(limits config.AdmissionLimits) *admission {
	return &admission{
		limits:  limits,
		pool:    newGate(limits.PoolCap),
		account: newGate(limits.AdmitCapAccount),
		lookup:  newGate(limits.AdmitCapLookup),
		trial:   newGate(limits.TrialAdmit),
		argon2:  make(chan struct{}, max(limits.Argon2Pool, 1)),
		perLine: map[string]int{},
	}
}

// enterPool takes a slot before decryption, within the line's share.
func (a *admission) enterPool(appID string) (release func(), ok bool) {
	a.mu.Lock()
	if a.perLine[appID] >= a.limits.PerLine {
		a.mu.Unlock()
		return nil, false
	}
	a.perLine[appID]++
	a.mu.Unlock()
	leave := func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.perLine[appID]--; a.perLine[appID] <= 0 {
			delete(a.perLine, appID)
		}
	}
	exit, entered := a.pool.enter()
	if !entered {
		leave()
		return nil, false
	}
	var once sync.Once
	return func() { once.Do(func() { exit(); leave() }) }, true
}

// hash runs a password check inside the password pool, waiting for a slot until ctx ends.
func (a *admission) hash(ctx context.Context, check func() (bool, error)) (bool, error) {
	select {
	case a.argon2 <- struct{}{}:
		defer func() { <-a.argon2 }()
		return check()
	case <-ctx.Done():
		return false, ctx.Err()
	}
}

// retryAt is the moment a turned-away bootstrap is told to come back: the base delay plus a
// random share of the jitter cap, so those turned away in the same second spread out. Trials get
// a shorter base.
func (a *admission) retryAt(now time.Time, trial bool) time.Time {
	base := a.limits.RetryBase
	if trial {
		base = config.TrialAdmissionRetryBase
	}
	spread := time.Duration(0)
	if a.limits.JitterCap > 0 {
		// #nosec G404 -- spreading retries needs no unpredictability.
		spread = time.Duration(mathrand.Int64N(int64(a.limits.JitterCap) + 1))
	}
	return now.Add(base + spread)
}
