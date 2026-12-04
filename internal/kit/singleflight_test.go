package kit

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSingleflightDeduplicatesConcurrentCalls(t *testing.T) {
	var sf Singleflight[int]
	var runs atomic.Int32
	gate := make(chan struct{})

	const callers = 8
	var wg sync.WaitGroup
	results := make([]int, callers)
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			v, err := sf.Do("same-key", func() (int, error) {
				runs.Add(1)
				<-gate
				return 42, nil
			})
			require.NoError(t, err)
			results[idx] = v
		}(i)
	}

	// Wait until the leader is inside fn and every follower is parked on the same flightCall.
	require.Eventually(t, func() bool {
		if runs.Load() != 1 {
			return false
		}
		sf.mu.Lock()
		call := sf.calls["same-key"]
		sf.mu.Unlock()
		return call != nil && call.waiters.Load() == callers-1
	}, time.Second, time.Millisecond)
	close(gate)
	wg.Wait()

	require.Equal(t, int32(1), runs.Load())
	for _, v := range results {
		require.Equal(t, 42, v)
	}

	// Subsequent call after completion runs freshly.
	v, err := sf.Do("same-key", func() (int, error) {
		runs.Add(1)
		return 99, nil
	})
	require.NoError(t, err)
	require.Equal(t, 99, v)
	require.Equal(t, int32(2), runs.Load())
}

func TestJitterDurationStaysWithinBounds(t *testing.T) {
	base := 5 * time.Minute
	minBound := time.Duration(float64(base) * 0.9)
	maxBound := time.Duration(float64(base) * 1.1)

	for i := 0; i < 100; i++ {
		got := JitterDuration(base, 0.1)
		require.GreaterOrEqual(t, got, minBound)
		require.LessOrEqual(t, got, maxBound)
	}
	require.Equal(t, base, JitterDuration(base, 0))
	require.Equal(t, time.Duration(0), JitterDuration(0, 0.2))
}
