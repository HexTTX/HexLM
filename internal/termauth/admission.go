package termauth

import (
	"context"
	"errors"
	mathrand "math/rand/v2"
	"sync"
	"time"

	"hexlm/config"
	"hexlm/internal/kit"
)

// errSourceArgon2Busy reports that one normalized client source already holds its share of
// concurrent Argon2 slots and must retry rather than starving other sources.
var errSourceArgon2Busy = errors.New("source argon2 concurrency cap reached")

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

// perLineShare caps a single line (or source) to at most half of a shared pool whenever the pool
// has more than one slot, preventing one noisy tenant or IP from starving peers.
func perLineShare(capacity int) int {
	if capacity <= 1 {
		return 1
	}
	return max(capacity/2, 1)
}

// admission holds the bootstrap caps. They count bootstraps in flight, not per second: the cap
// before decryption with each line's share of it, one cap per path cost (each with a per-line
// share), the trial cap on top, and the password pool (with a per-source share).
//
// Concurrency: Safe for concurrent use; mu guards the per-line and per-source counters.
type admission struct {
	limits  config.AdmissionLimits
	pool    *gate
	account *gate
	lookup  *gate
	trial   *gate
	// argon2 is waited on rather than refused: only admitted account bootstraps reach it, so
	// the queue is bounded by the account cap.
	argon2 chan struct{}

	mu              sync.Mutex
	perLine         map[string]int // Guarded by mu: bootstraps in flight per line before decryption
	accountPerLine  map[string]int // Guarded by mu: account bootstraps in flight per line
	lookupPerLine   map[string]int // Guarded by mu: lookup bootstraps in flight per line
	trialPerLine    map[string]int // Guarded by mu: trial bootstraps in flight per line
	argon2PerSource map[string]int // Guarded by mu: Argon2 hashes in flight per normalized source
}

func newAdmission(limits config.AdmissionLimits) *admission {
	return &admission{
		limits:          limits,
		pool:            newGate(limits.PoolCap),
		account:         newGate(limits.AdmitCapAccount),
		lookup:          newGate(limits.AdmitCapLookup),
		trial:           newGate(limits.TrialAdmit),
		argon2:          make(chan struct{}, max(limits.Argon2Pool, 1)),
		perLine:         map[string]int{},
		accountPerLine:  map[string]int{},
		lookupPerLine:   map[string]int{},
		trialPerLine:    map[string]int{},
		argon2PerSource: map[string]int{},
	}
}

func (a *admission) enterForLine(g *gate, counts map[string]int, lineCap int, appID string) (release func(), ok bool) {
	if appID == "" {
		return g.enter()
	}
	a.mu.Lock()
	if counts[appID] >= lineCap {
		a.mu.Unlock()
		return nil, false
	}
	counts[appID]++
	a.mu.Unlock()
	leave := func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		if counts[appID]--; counts[appID] <= 0 {
			delete(counts, appID)
		}
	}
	exit, entered := g.enter()
	if !entered {
		leave()
		return nil, false
	}
	var once sync.Once
	return func() { once.Do(func() { exit(); leave() }) }, true
}

// enterPool takes a slot before decryption, within the line's share.
func (a *admission) enterPool(appID string) (release func(), ok bool) {
	return a.enterForLine(a.pool, a.perLine, a.limits.PerLine, appID)
}

// enterAccount takes a slot in the account pool within the line's share.
func (a *admission) enterAccount(appID string) (release func(), ok bool) {
	return a.enterForLine(a.account, a.accountPerLine, perLineShare(cap(a.account.slots)), appID)
}

// enterLookup takes a slot in the lookup pool within the line's share.
func (a *admission) enterLookup(appID string) (release func(), ok bool) {
	return a.enterForLine(a.lookup, a.lookupPerLine, perLineShare(cap(a.lookup.slots)), appID)
}

// enterTrial takes a slot in the trial pool within the line's share.
func (a *admission) enterTrial(appID string) (release func(), ok bool) {
	return a.enterForLine(a.trial, a.trialPerLine, perLineShare(cap(a.trial.slots)), appID)
}

// enterArgon2Source reserves one per-source Argon2 concurrency slot for source (normalized to
// IPv4 or IPv6 /64). Failing fast here keeps a single source from queuing across the entire pool.
func (a *admission) enterArgon2Source(source string) (release func(), ok bool) {
	normalized := kit.NormalizeClientSource(source)
	if normalized == "" {
		return func() {}, true
	}
	sourceCap := perLineShare(cap(a.argon2))
	a.mu.Lock()
	if a.argon2PerSource[normalized] >= sourceCap {
		a.mu.Unlock()
		return nil, false
	}
	a.argon2PerSource[normalized]++
	a.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			a.mu.Lock()
			defer a.mu.Unlock()
			if a.argon2PerSource[normalized]--; a.argon2PerSource[normalized] <= 0 {
				delete(a.argon2PerSource, normalized)
			}
		})
	}, true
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

// hashForSource runs a password check inside the password pool while bounding concurrent hashes
// per normalized client source. Excess concurrency from one source returns errSourceArgon2Busy.
func (a *admission) hashForSource(ctx context.Context, source string, check func() (bool, error)) (bool, error) {
	release, ok := a.enterArgon2Source(source)
	if !ok {
		return false, errSourceArgon2Busy
	}
	defer release()
	return a.hash(ctx, check)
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
