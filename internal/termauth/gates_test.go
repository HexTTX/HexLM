package termauth

import (
	"context"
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
