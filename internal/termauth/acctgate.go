package termauth

import (
	"strings"
	"sync"
	"time"

	"hexlm/config"
)

// acctGateMaxEntries bounds the memory the gate takes. Past it, keys it has not seen are not
// counted until old ones lapse.
const acctGateMaxEntries = 200_000

type acctCount struct {
	windowStart time.Time
	last        time.Time
	failures    int
}

// acctGate counts wrong passwords per account and source and per account. Past a threshold it
// turns further attempts away for a delay that doubles with every further failure. It runs
// before the slow hash, so a turned-away attempt costs nothing, and it counts unknown names the
// same way, so being turned away says nothing about whether the account exists. It never locks
// an account: sessions rebuilt from a device chain never meet it. Counts live in process memory
// and reset on restart.
//
// Concurrency: Safe for concurrent use; mu guards counts.
type acctGate struct {
	backoff config.PasswordBackoff

	mu     sync.Mutex
	counts map[string]*acctCount // Guarded by mu
}

func newAcctGate(backoff config.PasswordBackoff) *acctGate {
	return &acctGate{backoff: backoff, counts: map[string]*acctCount{}}
}

// idSubject names a known account by its identity, so every login name it has and every
// in-session check count against one bucket.
func idSubject(endUserID string) string {
	return "id:" + endUserID
}

// nameSubject names an unknown login name, compared trimmed and case-folded.
func nameSubject(name string) string {
	return "name:" + strings.ToLower(strings.TrimSpace(name))
}

func acctKeys(appID, subject, source string) (account, accountSource string) {
	account = appID + "\x00" + subject
	return account, account + "\x00" + source
}

// wait returns when the subject may be tried again, and false when it may be tried now.
func (g *acctGate) wait(appID, subject, source string, now time.Time) (time.Time, bool) {
	account, accountSource := acctKeys(appID, subject, source)
	g.mu.Lock()
	defer g.mu.Unlock()
	until := g.until(accountSource, g.backoff.SourceThreshold, now)
	if other := g.until(account, g.backoff.AccountThreshold, now); other.After(until) {
		until = other
	}
	if now.Before(until) {
		return until, true
	}
	return time.Time{}, false
}

// until is the end of the delay a key has run up; the caller holds mu.
func (g *acctGate) until(key string, threshold int, now time.Time) time.Time {
	count, ok := g.counts[key]
	if !ok || now.Sub(count.windowStart) >= g.backoff.Window || count.failures < threshold {
		return time.Time{}
	}
	delay := g.backoff.Base
	for range count.failures - threshold {
		if delay >= g.backoff.Max {
			break
		}
		delay *= 2
	}
	return count.last.Add(min(delay, g.backoff.Max))
}

// fail counts a wrong password or an unknown name.
func (g *acctGate) fail(appID, subject, source string, now time.Time) {
	account, accountSource := acctKeys(appID, subject, source)
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, key := range []string{account, accountSource} {
		count, ok := g.counts[key]
		if !ok {
			if len(g.counts) >= acctGateMaxEntries {
				g.prune(now)
				if len(g.counts) >= acctGateMaxEntries {
					continue
				}
			}
			count = &acctCount{windowStart: now}
			g.counts[key] = count
		}
		if now.Sub(count.windowStart) >= g.backoff.Window {
			count.windowStart, count.failures = now, 0
		}
		count.failures++
		count.last = now
	}
}

// pass clears the count of the account and source after a right password. The account-wide count
// stays: the owner signing in from home must not reset what someone else ran up elsewhere.
func (g *acctGate) pass(appID, subject, source string) {
	_, accountSource := acctKeys(appID, subject, source)
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.counts, accountSource)
}

// clear drops both counts of the account and source: the owner just proved the account through
// its verified contact. Counts other sources ran up stay.
func (g *acctGate) clear(appID, subject, source string) {
	account, accountSource := acctKeys(appID, subject, source)
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.counts, account)
	delete(g.counts, accountSource)
}

// prune drops counts whose window and delay have both run out; the caller holds mu.
func (g *acctGate) prune(now time.Time) {
	for key, count := range g.counts {
		if now.Sub(count.windowStart) >= g.backoff.Window && now.Sub(count.last) >= g.backoff.Max {
			delete(g.counts, key)
		}
	}
}
