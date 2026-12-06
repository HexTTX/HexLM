/******************************************************************************
 *  File: internal/kit/rate_limiter_runtime_test.go
 *  Description: Unit tests for rate_limiter_runtime module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-22
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package kit

import (
	"context"
	"math"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSlidingWindowLimiterRejectsInvalidAndFullConfigurations(t *testing.T) {
	invalidWindow := NewSlidingWindowLimiter(0, 1)
	allowed, err := invalidWindow.Allow(context.Background(), "ip:198.51.100.81")
	require.NoError(t, err)
	require.False(t, allowed)

	invalidCapacity := NewSlidingWindowLimiter(time.Minute, -1)
	allowed, err = invalidCapacity.Allow(context.Background(), "ip:198.51.100.82")
	require.NoError(t, err)
	require.False(t, allowed)

	full := NewSlidingWindowLimiter(time.Minute, 1)
	full.maxWindows = 0
	require.NotPanics(t, func() {
		allowed, err = full.Allow(context.Background(), "ip:198.51.100.83")
	})
	require.NoError(t, err)
	require.False(t, allowed)
}

func TestSlidingWindowLimiterCleanupUsesConfiguredWindow(t *testing.T) {
	limiter := NewSlidingWindowLimiter(time.Second, 1)
	now := time.Now()

	limiter.mu.Lock()
	limiter.windows["expired"] = &slidingWindow{requests: []time.Time{now.Add(-2 * time.Second)}}
	limiter.windows["fresh"] = &slidingWindow{requests: []time.Time{now.Add(-500 * time.Millisecond)}}
	limiter.cleanupLocked()
	_, expiredExists := limiter.windows["expired"]
	_, freshExists := limiter.windows["fresh"]
	limiter.mu.Unlock()

	require.False(t, expiredExists)
	require.True(t, freshExists)
}

func TestRateLimitUserMultiplierSaturatesAtNumericBounds(t *testing.T) {
	require.Equal(t, int64(math.MaxInt64), doubleRateLimitCapacity(math.MaxInt64))
	require.Equal(t, int64(math.MinInt64), doubleRateLimitCapacity(math.MinInt64))
	require.Equal(t, math.MaxFloat64, doubleRateLimitRate(math.MaxFloat64))
	require.Equal(t, -math.MaxFloat64, doubleRateLimitRate(-math.MaxFloat64))
	require.Equal(t, float64(0), doubleRateLimitRate(math.NaN()))
}

func TestAllowWithLimitRejectsInvalidParameters(t *testing.T) {
	manager := NewRateLimitManager(RateLimitConfig{Enabled: true, Algorithm: "token_bucket", Capacity: 1, Rate: 1})

	allowed, err := manager.AllowWithLimit(context.Background(), "ip:198.51.100.84", 0, 1)
	require.Error(t, err)
	require.False(t, allowed)

	allowed, err = manager.AllowWithLimit(context.Background(), "ip:198.51.100.84", time.Second, 0)
	require.Error(t, err)
	require.False(t, allowed)
}

func TestAllowWithLimitCreatesCustomLimitersConcurrently(t *testing.T) {
	resetCustomLimitersForTest(t)
	manager := NewRateLimitManager(RateLimitConfig{Enabled: true, Algorithm: "token_bucket", Capacity: 1, Rate: 1})

	const workers = 64
	start := make(chan struct{})
	var group sync.WaitGroup
	for index := 0; index < workers; index++ {
		group.Add(1)
		go func(index int) {
			defer group.Done()
			<-start
			allowed, err := manager.AllowWithLimit(context.Background(), "ip:198.51.100.85", time.Duration(index+1)*time.Millisecond, 1)
			if err != nil || !allowed {
				t.Errorf("AllowWithLimit() = (%t, %v), want (true, nil)", allowed, err)
			}
		}(index)
	}
	close(start)
	group.Wait()

	customLimitersMu.Lock()
	count := customLimitersCount
	customLimitersMu.Unlock()
	require.Equal(t, workers, count)
}

func TestAllowWithScopedLimitIsolatesRoutesSharingParameters(t *testing.T) {
	resetCustomLimitersForTest(t)
	manager := NewRateLimitManager(RateLimitConfig{Enabled: true, Algorithm: "token_bucket", Capacity: 1, Rate: 1})
	ctx := context.Background()

	// Drain route A's burst of 10 with identical (2s, 10) parameters.
	for range 10 {
		allowed, err := manager.AllowWithScopedLimit(ctx, "POST:/api/route-a", "198.51.100.88", 2*time.Second, 10)
		require.NoError(t, err)
		require.True(t, allowed)
	}
	allowed, err := manager.AllowWithScopedLimit(ctx, "POST:/api/route-a", "198.51.100.88", 2*time.Second, 10)
	require.NoError(t, err)
	require.False(t, allowed)

	// Route B with the same (2s, 10) limit and same client key must retain its full burst.
	for range 10 {
		allowed, err = manager.AllowWithScopedLimit(ctx, "POST:/api/route-b", "198.51.100.88", 2*time.Second, 10)
		require.NoError(t, err)
		require.True(t, allowed)
	}
	allowed, err = manager.AllowWithScopedLimit(ctx, "POST:/api/route-b", "198.51.100.88", 2*time.Second, 10)
	require.NoError(t, err)
	require.False(t, allowed)

	// Scoped limits reuse the underlying (rate, burst) limiter instance rather than consuming
	// separate MaxCustomLimiters slots per route.
	customLimitersMu.Lock()
	count := customLimitersCount
	customLimitersMu.Unlock()
	require.Equal(t, 1, count)
}

func TestAllowByIPNormalizesIPv6Slash64(t *testing.T) {
	manager := NewRateLimitManager(RateLimitConfig{Enabled: true, Algorithm: "token_bucket", Capacity: 1, Rate: 0.0001})
	ctx := context.Background()

	allowed, err := manager.AllowByIP(ctx, "2001:db8:abcd:1::1")
	require.NoError(t, err)
	require.True(t, allowed)

	allowed, err = manager.AllowByIP(ctx, "2001:db8:abcd:1::2")
	require.NoError(t, err)
	require.False(t, allowed, "distinct IPv6 hosts in the same /64 must share the IP bucket")

	allowed, err = manager.AllowByIP(ctx, "2001:db8:abcd:2::1")
	require.NoError(t, err)
	require.True(t, allowed, "a different /64 must keep its own bucket")
}

func TestAllowAllRollsBackEarlierReservationsWhenLaterWindowRejects(t *testing.T) {
	resetCustomLimitersForTest(t)
	manager := NewRateLimitManager(RateLimitConfig{Enabled: true, Algorithm: "token_bucket", Capacity: 1, Rate: 1})
	ctx := context.Background()
	first := RateLimitWindow{Key: "batch:first", Interval: 17 * time.Hour, Burst: 1}
	later := RateLimitWindow{Key: "batch:later", Interval: 19 * time.Hour, Burst: 1}

	allowed, err := manager.AllowWithLimit(ctx, later.Key, later.Interval, later.Burst)
	require.NoError(t, err)
	require.True(t, allowed)

	allowed, err = manager.AllowAll(ctx, []RateLimitWindow{first, later})
	require.NoError(t, err)
	require.False(t, allowed)

	allowed, err = manager.AllowWithLimit(ctx, first.Key, first.Interval, first.Burst)
	require.NoError(t, err)
	require.True(t, allowed, "the first window must be available after the batch rolls back")
}

func TestAllowAllRollbackRefundsSingleTokenInsteadOfResettingBucket(t *testing.T) {
	resetCustomLimitersForTest(t)
	manager := NewRateLimitManager(RateLimitConfig{Enabled: true, Algorithm: "token_bucket", Capacity: 3, Rate: 1})
	ctx := context.Background()
	first := RateLimitWindow{Key: "batch:refund-first", Interval: 24 * time.Hour, Burst: 3}
	later := RateLimitWindow{Key: "batch:refund-later", Interval: 24 * time.Hour, Burst: 1}

	// Exhaust 2 of 3 tokens on first and the sole token on later.
	for range 2 {
		allowed, err := manager.AllowWithLimit(ctx, first.Key, first.Interval, first.Burst)
		require.NoError(t, err)
		require.True(t, allowed)
	}
	allowed, err := manager.AllowWithLimit(ctx, later.Key, later.Interval, later.Burst)
	require.NoError(t, err)
	require.True(t, allowed)

	// Failing AllowAll must refund only the 1 token reserved by this call, leaving 1 token (not 3).
	allowed, err = manager.AllowAll(ctx, []RateLimitWindow{first, later})
	require.NoError(t, err)
	require.False(t, allowed)

	allowed, err = manager.AllowWithLimit(ctx, first.Key, first.Interval, first.Burst)
	require.NoError(t, err)
	require.True(t, allowed, "the single remaining token must still be available")

	allowed, err = manager.AllowWithLimit(ctx, first.Key, first.Interval, first.Burst)
	require.NoError(t, err)
	require.False(t, allowed, "rollback must not reset the bucket back to full burst capacity")
}

func TestGlobalRateLimiterPublishesAtomically(t *testing.T) {
	previous := CurrentRateLimiter()
	t.Cleanup(func() { SetGlobalRateLimiter(previous) })
	SetGlobalRateLimiter(NewDisabledRateLimiter())

	const workers = 32
	var group sync.WaitGroup
	for range workers {
		group.Add(1)
		go func() {
			defer group.Done()
			for range 128 {
				SetGlobalRateLimiter(NewDisabledRateLimiter())
				if CurrentRateLimiter() == nil {
					t.Error("CurrentRateLimiter() returned nil after publication")
				}
			}
		}()
	}
	group.Wait()
}

func resetCustomLimitersForTest(t *testing.T) {
	t.Helper()
	reset := func() {
		customLimitersMu.Lock()
		customLimiters.Range(func(key, value any) bool {
			customLimiters.Delete(key)
			return true
		})
		customLimitersCount = 0
		customLimitersMu.Unlock()
	}
	reset()
	t.Cleanup(reset)
}
