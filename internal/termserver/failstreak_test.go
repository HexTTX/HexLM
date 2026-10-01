package termserver

import (
	"testing"
	"time"
)

func TestAFailStreakGoesStaleWhenTheSessionFallsQuiet(t *testing.T) {
	streaks := newFailStreaks()
	start := time.UnixMilli(1_790_000_000_000)
	if streaks.fail("s1", start, 3) || streaks.fail("s1", start.Add(time.Minute), 3) {
		t.Fatal("two failures are no streak of three")
	}
	resumed := start.Add(time.Minute + failStreakIdle)
	if streaks.fail("s1", resumed, 3) || streaks.fail("s1", resumed.Add(time.Second), 3) {
		t.Fatal("a failure after a long quiet starts a new streak")
	}
	if !streaks.fail("s1", resumed.Add(2*time.Second), 3) {
		t.Fatal("the third failure in a row completes the streak")
	}
	if streaks.size.Load() != 0 {
		t.Fatalf("a completed streak leaves %d entries", streaks.size.Load())
	}
}

func TestFailStreaksIgnoreAZeroThresholdAndClearCheaply(t *testing.T) {
	streaks := newFailStreaks()
	now := time.UnixMilli(1_790_000_000_000)
	if streaks.fail("s1", now, 0) || streaks.size.Load() != 0 {
		t.Fatal("a zero threshold counts nothing")
	}
	streaks.fail("s1", now, 5)
	streaks.fail("s2", now, 5)
	streaks.clear("s1")
	if streaks.size.Load() != 1 {
		t.Fatalf("clearing one session left %d entries", streaks.size.Load())
	}
	streaks.prune(now.Add(failStreakIdle))
	if streaks.size.Load() != 0 {
		t.Fatal("idle streaks are pruned")
	}
}
