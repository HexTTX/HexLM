package termauth

import (
	"context"
	"sync"
	"testing"
	"time"

	"hexlm/config"

	"github.com/stretchr/testify/require"
)

func TestPoolCapHoldsEachLineToItsShare(t *testing.T) {
	a := newAdmission(config.AdmissionLimits{PoolCap: 3, PerLine: 2, AdmitCapAccount: 1, AdmitCapLookup: 1, TrialAdmit: 1, Argon2Pool: 1})
	first, ok := a.enterPool("line-a")
	require.True(t, ok)
	second, ok := a.enterPool("line-a")
	require.True(t, ok)
	_, ok = a.enterPool("line-a")
	require.False(t, ok, "one line cannot take more than its share")
	third, ok := a.enterPool("line-b")
	require.True(t, ok)
	_, ok = a.enterPool("line-c")
	require.False(t, ok, "the cap before decryption is shared by every line")

	first()
	first()
	require.Equal(t, 1, a.perLine["line-a"], "a release counts once however often it is called")
	again, ok := a.enterPool("line-c")
	require.True(t, ok)
	for _, release := range []func(){second, third, again} {
		release()
	}
	require.Empty(t, a.perLine)
	require.Empty(t, a.pool.slots)
}

func TestModeGatesTurnAwayInsteadOfWaiting(t *testing.T) {
	a := newAdmission(config.AdmissionLimits{PoolCap: 1, PerLine: 1, AdmitCapAccount: 1, AdmitCapLookup: 1, TrialAdmit: 1, Argon2Pool: 1})
	release, ok := a.account.enter()
	require.True(t, ok)
	_, ok = a.account.enter()
	require.False(t, ok)
	release()
	_, ok = a.account.enter()
	require.True(t, ok)

	// The password pool waits instead, until the request gives up.
	a.argon2 <- struct{}{}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	_, err := a.hash(ctx, func() (bool, error) { return true, nil })
	require.ErrorIs(t, err, context.DeadlineExceeded)
	<-a.argon2
	matched, err := a.hash(context.Background(), func() (bool, error) { return true, nil })
	require.NoError(t, err)
	require.True(t, matched)
	require.Empty(t, a.argon2)
}

func TestRetryTimesSpreadWithinTheJitterCap(t *testing.T) {
	a := newAdmission(config.AdmissionLimits{RetryBase: 2 * time.Second, JitterCap: 3 * time.Second})
	now := time.Unix(1_790_000_000, 0)
	seen := map[time.Time]bool{}
	for range 200 {
		at := a.retryAt(now, false)
		require.False(t, at.Before(now.Add(2*time.Second)))
		require.False(t, at.After(now.Add(5*time.Second)))
		seen[at] = true
		trial := a.retryAt(now, true)
		require.False(t, trial.Before(now.Add(time.Second)))
		require.False(t, trial.After(now.Add(4*time.Second)))
	}
	require.Greater(t, len(seen), 1, "those turned away together are told different times")
}

func TestAccountGateDoublesTheDelayUpToItsCap(t *testing.T) {
	g := newAcctGate(config.PasswordBackoff{Window: 15 * time.Minute, SourceThreshold: 2, AccountThreshold: 4, Base: 30 * time.Second, Max: 100 * time.Second})
	now := time.Unix(1_790_000_000, 0)
	_, blocked := g.wait("line", nameSubject("Alice"), "src-1", now)
	require.False(t, blocked)

	g.fail("line", nameSubject("alice"), "src-1", now)
	_, blocked = g.wait("line", nameSubject("alice"), "src-1", now)
	require.False(t, blocked, "one failure is below the threshold")
	g.fail("line", nameSubject(" ALICE "), "src-1", now)
	until, blocked := g.wait("line", nameSubject("alice"), "src-1", now)
	require.True(t, blocked, "names are compared trimmed and case-folded")
	require.Equal(t, now.Add(30*time.Second), until)
	_, blocked = g.wait("line", nameSubject("alice"), "src-2", now)
	require.False(t, blocked, "another source is below its own threshold")

	later := now.Add(31 * time.Second)
	g.fail("line", nameSubject("alice"), "src-1", later)
	until, _ = g.wait("line", nameSubject("alice"), "src-1", later)
	require.Equal(t, later.Add(60*time.Second), until, "every further failure doubles the delay")
	g.fail("line", nameSubject("alice"), "src-1", later)
	until, _ = g.wait("line", nameSubject("alice"), "src-1", later)
	require.Equal(t, later.Add(100*time.Second), until, "the delay stops at the cap")

	// Four failures on the account: every source now waits, until a quiet window passes.
	until, blocked = g.wait("line", nameSubject("alice"), "src-9", later)
	require.True(t, blocked)
	require.Equal(t, later.Add(30*time.Second), until)
	g.pass("line", nameSubject("alice"), "src-1")
	_, blocked = g.wait("line", nameSubject("alice"), "src-1", later)
	require.True(t, blocked, "a right password clears only its own source's count")
	_, blocked = g.wait("line", nameSubject("alice"), "src-1", now.Add(16*time.Minute))
	require.False(t, blocked, "a count ends with its window")
}

func TestStoredIDRestoresTheHyphens(t *testing.T) {
	require.Equal(t, "Hex-1a2b-3c4d", storedID("Hex1a2b3c4d"))
	require.Equal(t, "vr-8kQm-2xTz", storedID("vr8kQm2xTz"))
	require.Equal(t, "Hex-1a2b-3c4d", storedID("Hex-1a2b-3c4d"))
	require.Equal(t, "short", storedID("short"))
}

func TestModePoolsIsolatePerLineShare(t *testing.T) {
	a := newAdmission(config.AdmissionLimits{PoolCap: 16, PerLine: 8, AdmitCapAccount: 4, AdmitCapLookup: 4, TrialAdmit: 4, Argon2Pool: 4})

	pools := []struct {
		name   string
		enter  func(string) (func(), bool)
		counts map[string]int
		slots  chan struct{}
	}{
		{name: "account", enter: a.enterAccount, counts: a.accountPerLine, slots: a.account.slots},
		{name: "lookup", enter: a.enterLookup, counts: a.lookupPerLine, slots: a.lookup.slots},
		{name: "trial", enter: a.enterTrial, counts: a.trialPerLine, slots: a.trial.slots},
	}

	for _, pool := range pools {
		t.Run(pool.name, func(t *testing.T) {
			a1, ok := pool.enter("line-a")
			require.True(t, ok)
			a2, ok := pool.enter("line-a")
			require.True(t, ok)
			_, ok = pool.enter("line-a")
			require.False(t, ok, "line A must stop at its per-line share (cap/2)")

			// Line B still gets the remaining capacity of the global pool.
			b1, ok := pool.enter("line-b")
			require.True(t, ok)
			b2, ok := pool.enter("line-b")
			require.True(t, ok)
			_, ok = pool.enter("line-c")
			require.False(t, ok, "global cap still enforces total pool ceiling")

			// Double release must only decrement once.
			a1()
			a1()
			require.Equal(t, 1, pool.counts["line-a"])

			c1, ok := pool.enter("line-c")
			require.True(t, ok)
			for _, release := range []func(){a2, b1, b2, c1} {
				release()
			}
			require.Empty(t, pool.counts)
			require.Empty(t, pool.slots)
		})
	}

	// A pool with capacity 1 still admits one in-flight request for a line.
	single := newAdmission(config.AdmissionLimits{PoolCap: 1, PerLine: 1, AdmitCapAccount: 1, AdmitCapLookup: 1, TrialAdmit: 1, Argon2Pool: 1})
	rel, ok := single.enterAccount("line-only")
	require.True(t, ok)
	_, ok = single.enterAccount("line-only")
	require.False(t, ok)
	rel()
}

func TestArgon2PoolCapsConcurrentHashesPerNormalizedSource(t *testing.T) {
	a := newAdmission(config.AdmissionLimits{PoolCap: 16, PerLine: 8, AdmitCapAccount: 8, AdmitCapLookup: 8, TrialAdmit: 4, Argon2Pool: 4})

	started := make(chan struct{}, 2)
	unblock := make(chan struct{})
	var wg sync.WaitGroup

	// Occupy both per-source Argon2 slots (4/2 = 2) using two distinct IPv6 hosts in one /64.
	for _, host := range []string{"2001:db8:abcd:1::1", "2001:db8:abcd:1::2"} {
		wg.Add(1)
		go func(src string) {
			defer wg.Done()
			matched, err := a.hashForSource(context.Background(), src, func() (bool, error) {
				started <- struct{}{}
				<-unblock
				return true, nil
			})
			require.NoError(t, err)
			require.True(t, matched)
		}(host)
	}
	<-started
	<-started

	// A third concurrent request from another host in the same /64 fails fast instead of starving
	// the remaining global Argon2 slots.
	_, err := a.hashForSource(context.Background(), "2001:db8:abcd:1::9999", func() (bool, error) {
		t.Fatal("third concurrent hash from same /64 must not run")
		return false, nil
	})
	require.ErrorIs(t, err, errSourceArgon2Busy)

	// Other sources (a different IPv6 /64 and an IPv4 address) still run concurrently inside the
	// remaining Argon2 slots.
	for _, other := range []string{"2001:db8:abcd:2::1", "198.51.100.9"} {
		matched, err := a.hashForSource(context.Background(), other, func() (bool, error) {
			return true, nil
		})
		require.NoError(t, err)
		require.True(t, matched)
	}

	close(unblock)
	wg.Wait()
	require.Empty(t, a.argon2PerSource)
	require.Empty(t, a.argon2)

	// Once in-flight hashes finish, the original /64 can hash again.
	matched, err := a.hashForSource(context.Background(), "2001:db8:abcd:1::1", func() (bool, error) {
		return true, nil
	})
	require.NoError(t, err)
	require.True(t, matched)
}

func TestAccountGateNormalizesIPv6Slash64(t *testing.T) {
	g := newAcctGate(config.PasswordBackoff{Window: 15 * time.Minute, SourceThreshold: 2, AccountThreshold: 10, Base: 30 * time.Second, Max: 100 * time.Second})
	now := time.Unix(1_790_000_000, 0)

	g.fail("line", nameSubject("alice"), "2001:db8:abcd:1::1", now)
	_, blocked := g.wait("line", nameSubject("alice"), "2001:db8:abcd:1::2", now)
	require.False(t, blocked, "one failure is still below SourceThreshold=2")

	g.fail("line", nameSubject("alice"), "2001:db8:abcd:1::beef", now)
	until, blocked := g.wait("line", nameSubject("alice"), "2001:db8:abcd:1::ffff", now)
	require.True(t, blocked, "distinct IPv6 hosts in the same /64 must share the acctGate counter")
	require.Equal(t, now.Add(30*time.Second), until)

	_, blocked = g.wait("line", nameSubject("alice"), "2001:db8:abcd:2::1", now)
	require.False(t, blocked, "a different /64 must remain unaffected before AccountThreshold")

	g.pass("line", nameSubject("alice"), "2001:db8:abcd:1::42")
	_, blocked = g.wait("line", nameSubject("alice"), "2001:db8:abcd:1::1", now)
	require.False(t, blocked, "passing from another host in the same /64 clears the shared /64 counter")
}
